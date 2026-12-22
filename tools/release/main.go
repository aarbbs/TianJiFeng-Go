// Command release builds the native Windows app and packages only the public files.
// Run from the repository root with go run ./tools/release.
package main

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/updates"
)

const (
	exe     = "bin/windows-amd64/TianJiFeng-Go.exe"
	notices = "third_party/THIRD_PARTY_NOTICES.txt"
)

func main() {
	repo := flag.String("repo", "", "GitHub releases repository (owner/name)")
	pub := flag.String("public-key", "", "path to the MyGo update public key")
	flag.Parse()
	if err := release(*repo, *pub); err != nil {
		log.Fatal(err)
	}
}

func release(repo, publicPath string) error {
	if repo != "" && !updates.Configured(repo) {
		return fmt.Errorf("invalid -repo, expected owner/name")
	}
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		return err
	}
	var config struct{ Version string }
	if err := json.Unmarshal(data, &config); err != nil {
		return err
	}
	if config.Version != prefs.Version {
		return fmt.Errorf("mygo.json version %q differs from prefs.Version %q", config.Version, prefs.Version)
	}

	dir := ""
	if publicPath != "" {
		if repo == "" || strings.TrimSpace(os.Getenv("MYGO_UPDATER_PRIVATE_KEY")) == "" {
			return fmt.Errorf("signed releases need -repo and MYGO_UPDATER_PRIVATE_KEY")
		}
		pub, err := os.ReadFile(publicPath)
		if err != nil {
			return err
		}
		dir, err = os.MkdirTemp("", "tianjifeng-release-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if err = stageSigned(dir, data, repo, strings.TrimSpace(string(pub))); err != nil {
			return err
		}
	}
	output, err := filepath.Abs("bin")
	if err != nil {
		return err
	}
	cmd := buildCommand(dir, output, repo)
	if err := cmd.Run(); err != nil {
		return err
	}
	if err := verify(exe); err != nil {
		return err
	}

	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	base := "TianJiFeng-Go_" + prefs.Version + "_x64"
	installer := "bin/windows-amd64/tianjifeng-go-setup-" + prefs.Version + "-amd64.exe"
	if _, err := os.Stat(installer); err != nil {
		return fmt.Errorf("NSIS installer unavailable: %w", err)
	}
	type artifact struct{ src, name string }
	files := []artifact{
		{exe, base + ".exe"}, {installer, base + "-setup.exe"},
	}
	if publicPath != "" {
		for _, name := range []string{"update-windows-amd64.json", "tianjifeng-go-" + prefs.Version + "-windows-amd64.tar.gz"} {
			files = append(files, artifact{filepath.Join(filepath.Dir(exe), name), name})
		}
	}
	var sums strings.Builder
	for _, artifact := range files {
		sum := sha256.New()
		err := publish(artifact.name, func(out io.Writer) error {
			f, err := os.Open(artifact.src)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(io.MultiWriter(out, sum), f)
			return err
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sum.Sum(nil), artifact.name)
	}
	fmt.Print(sums.String())
	return publish("SHA256SUMS", func(w io.Writer) error {
		_, err := io.WriteString(w, sums.String())
		return err
	})
}

func buildCommand(dir, out, repo string) *exec.Cmd {
	cmd := exec.Command("go", "tool", "mygo", "build", "-platform", "windows/amd64", "-o", out)
	cmd.Dir = dir
	ldflags := ""
	if repo != "" {
		ldflags = "-X tianjifeng/internal/updates.Repository=" + repo
	}
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-tags=mygo_nowebview -buildvcs=false", "MYGO_INSPECTOR=0", "MYGO_LDFLAGS="+ldflags)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd
}

// A signed build gets a private staging directory. Never edit the checkout's
// mygo.json or put the signing key in any project or output file.
func stageSigned(dir string, data []byte, repo, public string) error {
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	cfg["updates"] = map[string]any{"github": repo, "publicKey": public, "deltas": 0}
	cfgData, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "mygo.json"), cfgData, 0600); err != nil {
		return err
	}
	for _, name := range []string{"cmd", "internal", "locales", "third_party", "resources"} {
		if err = os.CopyFS(filepath.Join(dir, name), os.DirFS(name)); err != nil {
			return err
		}
	}
	for _, name := range []string{"go.mod", "go.sum", "CHANGELOG.md"} {
		b, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			return err
		}
	}
	return nil
}

// Check the actual executable, including the runtime dependencies linked by MyGo.
func verify(path string) error {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return err
	}
	build := map[string]string{}
	for _, setting := range info.Settings {
		build[setting.Key] = setting.Value
	}
	if build["GOOS"] != "windows" || build["GOARCH"] != "amd64" || build["CGO_ENABLED"] != "0" || !strings.Contains(","+build["-tags"]+",", ",mygo_nowebview,") {
		return fmt.Errorf("unexpected build settings in %s", path)
	}
	licenses, err := os.ReadFile(notices)
	if err != nil {
		return err
	}
	licenses = bytes.ReplaceAll(licenses, []byte("\r\n"), []byte("\n"))
	for _, dep := range info.Deps {
		if dep.Replace != nil || !bytes.Contains(licenses, []byte("\n"+dep.Path+" "+dep.Version+"\n")) {
			return fmt.Errorf("review %s for %s %s", notices, dep.Path, dep.Version)
		}
	}
	return nil
}

func publish(name string, write func(io.Writer) error) error {
	f, err := os.CreateTemp("dist", ".release-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join("dist", name))
}
