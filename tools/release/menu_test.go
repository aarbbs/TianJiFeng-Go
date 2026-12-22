package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBuildMenu(t *testing.T) {
	for input, want := range map[string]string{
		"\r\n": "portable", "2\n": "standard", "3\n": "signed", "4\n": "offline",
		"typo\n5\n": "check", "standard\n": "standard", "0\n": "", "": "",
	} {
		got, err := chooseMode(strings.NewReader(input), io.Discard)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v, want %q", input, got, err, want)
		}
	}
}

func TestBuildModes(t *testing.T) {
	t.Setenv("MYGO_UPDATER_PRIVATE_KEY", "test-only")
	for _, tc := range []struct {
		mode, repo, wantRepo  string
		signed, skipInstaller bool
	}{
		{"", "", "", false, false},
		{"", "owner/project", "owner/project", false, false},
		{"portable", "", defaultRepo, false, true},
		{"standard", "", defaultRepo, false, false},
		{"standard", "owner/project", "owner/project", false, false},
		{"signed", "", defaultRepo, true, false},
		{"offline", "", "", false, false},
	} {
		o := options{mode: tc.mode, repo: tc.repo}
		if err := o.resolve(); err != nil {
			t.Fatal(err)
		}
		if o.repo != tc.wantRepo || (o.publicKey == defaultPublicKey) != tc.signed {
			t.Errorf("unexpected mode %+v", o)
		}
		cmd := o.buildCommand("", "bin", "")
		if slices.Contains(cmd.Args, "-skip-installer") != tc.skipInstaller {
			t.Error(cmd.Args)
		}
		flags := "MYGO_LDFLAGS="
		if tc.wantRepo != "" {
			flags += "-X tianjifeng/internal/updates.Repository=" + tc.wantRepo
		}
		if !slices.Contains(cmd.Environ(), flags) || !slices.Contains(cmd.Environ(), "MYGO_UPDATER_PRIVATE_KEY=") {
			t.Errorf("unexpected build environment for %s", tc.mode)
		}
	}
	for _, o := range []options{
		{mode: "../bad"}, {mode: "unknown"}, {mode: "offline", repo: "owner/project"},
		{mode: "check", publicKey: "test.pub"}, {mode: "standard", mirror: "https://example.org"},
		{mode: "portable", publicKey: "test.pub"}, {mode: "signed", mirror: "http://example.org"},
	} {
		if o.resolve() == nil {
			t.Errorf("accepted %+v", o)
		}
	}
}

func TestSignedKeySource(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("MYGO_UPDATER_PRIVATE_KEY", "")
	o := options{mode: "signed", mirror: "https://downloads.example.org"}
	if err := o.resolve(); err != nil {
		t.Fatal(err)
	}
	if _, err := o.signingKey(); err == nil {
		t.Fatal("missing private key should stop build")
	}
	dir := filepath.Join(root, "TianJiFeng-ReleaseKeys")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mygo-update.key"), []byte("test-data\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if key, err := o.signingKey(); err != nil || key != "test-data" {
		t.Fatal("local key unavailable")
	}
	o.repo = "other/project"
	if _, err := o.signingKey(); err == nil {
		t.Fatal("custom repository used local release key")
	}
	t.Setenv("MYGO_UPDATER_PRIVATE_KEY", "test-env")
	if key, err := o.signingKey(); err != nil || key != "test-env" {
		t.Fatal("environment key unavailable")
	}
}
