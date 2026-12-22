package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/updates"
)

const (
	defaultRepo      = "aarbbs/TianJiFeng-Go"
	defaultPublicKey = "tools/release/mygo-update.pub"
)

type options struct {
	mode, repo, publicKey, mirror string
}

var modes = []struct{ name, title, detail string }{
	{"portable", "快速编译", "只生成免安装版，含 Star 提醒和版本检查（默认）"},
	{"standard", "常规打包", "生成免安装版和安装包，含 Star 提醒和版本检查"},
	{"signed", "签名打包", "额外生成签名更新包和清单，安装版支持应用内更新"},
	{"offline", "本地打包", "生成免安装版和安装包，关闭版本检查和 Star 提醒"},
	{"check", "项目检查", "验证依赖，运行 go vet 和全量测试"},
}

func printModes(out io.Writer) {
	fmt.Fprintf(out, "\n  天极风 Go  v%s    Windows x64\n\n", prefs.Version)
	for i, m := range modes {
		fmt.Fprintf(out, "  [%d]  %s   %-10s %s\n", i+1, m.title, m.name, m.detail)
	}
	fmt.Fprintln(out, "  [0]  退出")
	fmt.Fprintf(out, "\n  默认仓库  %s\n  输出目录  dist\\<模式名>    只在本机生成文件\n\n", defaultRepo)
}

func chooseMode(in io.Reader, out io.Writer) (string, error) {
	printModes(out)
	scanner := bufio.NewScanner(in)
	for {
		fmt.Fprint(out, "  请选择 [1] > ")
		if !scanner.Scan() {
			return "", scanner.Err()
		}
		answer := strings.TrimSpace(scanner.Text())
		switch answer {
		case "":
			return modes[0].name, nil
		case "0":
			return "", nil
		}
		for i, m := range modes {
			if answer == fmt.Sprint(i+1) || answer == m.name {
				return m.name, nil
			}
		}
		fmt.Fprintf(out, "  请输入 0 到 %d 之间的数字。\n", len(modes))
	}
}

// With no mode, keep the existing go run ./tools/release flags and CI output.
func (o *options) resolve() error {
	switch o.mode {
	case "":
	case "portable", "standard", "signed":
		if o.repo == "" {
			o.repo = defaultRepo
		}
		if o.mode == "signed" && o.publicKey == "" {
			o.publicKey = defaultPublicKey
		}
	case "offline", "check":
		if o.repo != "" {
			return fmt.Errorf("%s 模式不使用 -repo", o.mode)
		}
	default:
		return fmt.Errorf("未知模式 %q，请运行 build.cmd help 查看可选项", o.mode)
	}
	if o.repo != "" && !updates.Configured(o.repo) {
		return fmt.Errorf("无效的仓库名称，请使用 -repo OWNER/REPO")
	}
	if o.mode != "" && o.mode != "signed" && o.publicKey != "" {
		return fmt.Errorf("请使用 signed 模式指定 -public-key")
	}
	if o.publicKey != "" && o.repo == "" {
		return fmt.Errorf("签名打包需要指定 -repo OWNER/REPO")
	}
	if o.mirror != "" && (!updates.ValidPrefix(o.mirror) || o.publicKey == "") {
		return fmt.Errorf("-mirror 仅适用于签名打包，请提供 HTTPS 镜像根地址")
	}
	return nil
}

func (o options) signingKey() (string, error) {
	if key := strings.TrimSpace(os.Getenv("MYGO_UPDATER_PRIVATE_KEY")); key != "" {
		return key, nil
	}
	// Only an explicit signed build for this project may use the local key.
	if o.mode != "signed" || o.repo != defaultRepo || o.publicKey != defaultPublicKey {
		return "", fmt.Errorf("签名打包需要在环境变量 MYGO_UPDATER_PRIVATE_KEY 中提供配套私钥")
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, "TianJiFeng-ReleaseKeys", "mygo-update.key")
	data, err := os.ReadFile(path)
	if err != nil || len(strings.TrimSpace(string(data))) == 0 {
		return "", fmt.Errorf("无法读取签名私钥 %s，请检查文件或设置 MYGO_UPDATER_PRIVATE_KEY。普通打包请选择 standard", path)
	}
	return strings.TrimSpace(string(data)), nil
}

func checkProject() error {
	for _, args := range [][]string{{"mod", "verify"}, {"vet", "./..."}, {"test", "-count=1", "./..."}} {
		fmt.Println("go", strings.Join(args, " "))
		cmd := exec.Command("go", args...)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-tags=mygo_nowebview", "MYGO_UPDATER_PRIVATE_KEY=")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	fmt.Println("项目检查通过。")
	return nil
}
