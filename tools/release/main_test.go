package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/updates"
)

// Opt in with the GitHub repository name. Verify immutable release files
// without installing anything or reading the private signing key.
func TestReleaseFiles(t *testing.T) {
	repo := os.Getenv("TJF_VERIFY_RELEASE")
	if repo == "" {
		t.Skip("set TJF_VERIFY_RELEASE to owner/repo")
	}
	t.Chdir("../..")
	dist := os.Getenv("TJF_RELEASE_DIR")
	if dist == "" {
		dist = "dist"
	}
	pub, err := os.ReadFile(defaultPublicKey)
	if err != nil {
		t.Fatal(err)
	}
	checkReleaseFiles(t, repo, dist, string(pub), os.Getenv("TJF_LIVE_RELEASE") == "1")
}

func checkReleaseFiles(t *testing.T, repo, dist, publicKey string, live bool) {
	t.Helper()
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	decode := func(s string) []byte {
		t.Helper()
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	pub := decode(publicKey)
	body := read(filepath.Join(dist, "update-windows-amd64.json"))
	var m struct {
		Version, URL, Signature, Signature2 string
		Size                                int64
	}
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	name := "tianjifeng-go-" + prefs.Version + "-windows-amd64.tar.gz"
	archive := read(filepath.Join(dist, name))
	if !updates.Configured(repo) || m.Version != prefs.Version || m.URL != "https://github.com/"+repo+"/releases/download/v"+prefs.Version+"/"+name || m.Size != int64(len(archive)) {
		t.Fatal("release metadata mismatch")
	}
	var cfg struct{ Identifier string }
	if err := json.Unmarshal(read("mygo.json"), &cfg); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archive)
	statement := fmt.Sprintf("mygo-update-file-2\napp %s\nkind archive\ntarget windows-amd64\nversion %s\nfrom \nsha256 %x\n", cfg.Identifier, m.Version, digest)
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, digest[:], decode(m.Signature)) || !ed25519.Verify(pub, []byte(statement), decode(m.Signature2)) {
		t.Fatal("signature mismatch")
	}
	if !live {
		return
	}
	src := updates.Source{Repo: repo}
	manifest, err := src.Manifest(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer manifest.Close()
	if b, err := io.ReadAll(manifest); err != nil || !bytes.Equal(b, body) {
		t.Fatal("remote manifest mismatch", err)
	}
	r, err := src.Open(t.Context(), m.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := sha256.New()
	if n, err := io.Copy(h, io.LimitReader(r, m.Size+1)); err != nil || n != m.Size || !bytes.Equal(h.Sum(nil), digest[:]) {
		t.Fatal("remote archive mismatch", err)
	}
}

func TestInvalidRepo(t *testing.T) {
	for _, r := range []string{"owner/../test", "test/abc -foo", "https://example.com/test"} {
		if err := (&options{repo: r}).resolve(); err == nil {
			t.Error(r)
		}
	}
}

// Use throwaway keys and a temporary output tree. Only the installer
// variant needs NSIS. Neither variant runs the generated binaries.
func TestSignedBuild(t *testing.T) {
	if os.Getenv("TJF_SIGNED_TEST") == "" {
		t.Skip("optional release integration")
	}
	t.Chdir("../..")
	dir := t.TempDir()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.StdEncoding
	t.Setenv("MYGO_UPDATER_PRIVATE_KEY", enc.EncodeToString(priv))
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	const repo = "example/test-release"
	if err = stageSigned(dir, data, repo, enc.EncodeToString(pub)); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "bin")
	o := options{mode: "signed", repo: repo, publicKey: "test.pub"}
	if err = o.resolve(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TJF_SIGNED_TEST") == "installer" {
		t.Chdir(dir)
		if err := os.WriteFile(o.publicKey, []byte(enc.EncodeToString(pub)), 0600); err != nil {
			t.Fatal(err)
		}
		if err := release(o); err != nil {
			t.Fatal(err)
		}
		dist := filepath.Join("dist", o.mode)
		checkReleaseFiles(t, repo, dist, enc.EncodeToString(pub), false)
		base := "TianJiFeng-Go_" + prefs.Version + "_x64"
		for _, name := range []string{base + ".exe", base + "-setup.exe", "SHA256SUMS"} {
			if info, err := os.Stat(filepath.Join(dist, name)); err != nil || info.Size() == 0 {
				t.Fatalf("missing %s: %v", name, err)
			}
		}
		return
	}
	key, err := o.signingKey()
	if err != nil {
		t.Fatal(err)
	}
	cmd := o.buildCommand(dir, out, key)
	cmd.Args = append(cmd.Args, "-skip-installer")
	if err = cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err = verify(filepath.Join(out, exe)); err != nil {
		t.Fatal(err)
	}
	checkReleaseFiles(t, repo, filepath.Join(out, "windows-amd64"), enc.EncodeToString(pub), false)
}
