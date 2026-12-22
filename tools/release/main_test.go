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
	pub := decode(string(read("tools/release/mygo-update.pub")))
	body := read("dist/update-windows-amd64.json")
	var m struct {
		Version, URL, Signature, Signature2 string
		Size                                int64
	}
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	name := "tianjifeng-go-" + prefs.Version + "-windows-amd64.tar.gz"
	archive := read("dist/" + name)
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
	if os.Getenv("TJF_LIVE_RELEASE") != "1" {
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
		if release(r, "") == nil {
			t.Error(r)
		}
	}
}

// Exercise the actual MyGo packager without NSIS, network, a production
// key, modifying the user's installation, or running the resulting exe.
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
	cmd := buildCommand(dir, out, repo)
	cmd.Args = append(cmd.Args, "-skip-installer")
	if err = cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err = verify(filepath.Join(dir, exe)); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(out, "windows-amd64")
	b, err := os.ReadFile(filepath.Join(sub, "update-windows-amd64.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ URL, Version, Signature, Signature2 string }
	if err = json.Unmarshal(b, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != prefs.Version || manifest.Signature2 == "" || !strings.HasPrefix(manifest.URL, "https://github.com/"+repo+"/releases/download/v"+prefs.Version+"/") {
		t.Fatal("unexpected update metadata", string(b))
	}
	archive, err := os.ReadFile(filepath.Join(sub, "tianjifeng-go-"+prefs.Version+"-windows-amd64.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archive)
	sig, err := enc.DecodeString(manifest.Signature)
	if err != nil || !ed25519.Verify(pub, digest[:], sig) {
		t.Fatal("signature mismatch")
	}
}
