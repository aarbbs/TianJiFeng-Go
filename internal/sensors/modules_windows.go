package sensors

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"tianjifeng/internal/prefs"
	"tianjifeng/internal/winpath"
)

// Optional official signed sensors. The release and the individual module
// are both pinned. No module, installer or privileged driver is bundled.
const (
	modulesURL  = "https://github.com/namazso/PawnIO.Modules/releases/download/0.2.12/release_0_2_12.zip"
	modulesHash = "09698897ce19b92f1043a2e322cfcf0b1fe823e0b576971b178a65244fb0af9d"
	maxModule   = 64 << 10
)

type cpuModule struct {
	name, hash string
	intel      bool
	model      int
}

func moduleFor(vendor, id string) cpuModule {
	var family, model int
	var arch string
	if _, err := fmt.Sscanf(id, "%s Family %d Model %d", &arch, &family, &model); err != nil {
		return cpuModule{}
	}
	switch {
	case vendor == "AuthenticAMD" && (family == 25 || family == 26):
		return cpuModule{"AMDFamily17.bin", "dae74615761b78bdf064dfb3e136252ddcc6fc727d88f14738d0e5800d427a91", false, model}
	case vendor == "GenuineIntel" && family == 6:
		return cpuModule{"IntelMSR.bin", "30a5a302283de1e080dfee99e686eca91d7e53e911095cb91a320fb961f1ce12", true, model}
	}
	return cpuModule{}
}

func currentModule() cpuModule {
	if runtime.GOARCH != "amd64" || !singlePackage() {
		return cpuModule{}
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return cpuModule{}
	}
	defer k.Close()
	vendor, _, _ := k.GetStringValue("VendorIdentifier")
	id, _, _ := k.GetStringValue("Identifier")
	return moduleFor(vendor, id)
}

func singlePackage() bool {
	proc := kernel.NewProc("GetLogicalProcessorInformationEx")
	if proc.Find() != nil {
		return false
	}
	var n uint32
	const packageRelation = 3
	proc.Call(packageRelation, 0, uintptr(unsafe.Pointer(&n)))
	if n < 8 || n > 1<<20 {
		return false
	}
	buf := make([]byte, n)
	ok, _, _ := proc.Call(packageRelation, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	return ok != 0 && binary.LittleEndian.Uint32(buf) == packageRelation && binary.LittleEndian.Uint32(buf[4:]) == n
}

// PawnIOLib 2.2.0 still reports a 2.0 API. Check the driver file's
// version resource independently of the library's compatibility number.
func driverReady() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\PawnIO`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	path, _, err := k.GetStringValue("ImagePath")
	if err != nil {
		return false
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return false
	}
	path = strings.ToLower(strings.Trim(path, "\""))
	path = strings.Replace(path, `\systemroot\system32\`, strings.ToLower(sys)+`\`, 1)
	path = strings.TrimPrefix(path, `\??\`)
	rel, err := filepath.Rel(sys, path)
	if err != nil || !filepath.IsLocal(rel) || !strings.EqualFold(filepath.Base(rel), "pawnio.sys") {
		return false
	}
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 || size > 1<<20 {
		return false
	}
	data := make([]byte, size)
	p := unsafe.Pointer(&data[0])
	if windows.GetFileVersionInfo(path, 0, size, p) != nil {
		return false
	}
	var ver *windows.VS_FIXEDFILEINFO
	var n uint32
	return windows.VerQueryValue(p, `\`, unsafe.Pointer(&ver), &n) == nil && ver != nil && uintptr(n) >= unsafe.Sizeof(*ver) &&
		ver.Signature == 0xfeef04bd && ver.FileVersionMS >= 2<<16|2
}

func (m cpuModule) path() string {
	if p := prefs.Path(); p != "" && m.name != "" {
		return filepath.Join(filepath.Dir(p), "tools", "pawnio-0.2.12", m.name)
	}
	return ""
}
func matches(b []byte, hash string) bool { return fmt.Sprintf("%x", sha256.Sum256(b)) == hash }
func (m cpuModule) read() ([]byte, error) {
	f, err := os.Open(m.path())
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxModule+1))
	if err != nil || len(data) > maxModule || !matches(data, m.hash) {
		return nil, errors.New("模块校验失败")
	}
	return data, nil
}

type KernelSupport struct {
	Supported, Driver, Module bool
}

func InspectKernel() KernelSupport {
	m := currentModule()
	_, err := m.read()
	fi, e := os.Stat(winpath.ProgramFile(`PawnIO\PawnIOLib.dll`))
	return KernelSupport{m.name != "", e == nil && fi.Mode().IsRegular() && driverReady(), err == nil}
}

func extractModule(m cpuModule, raw []byte) ([]byte, error) {
	if !matches(raw, modulesHash) {
		return nil, errors.New("官方模块包校验失败")
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err == nil {
		for _, entry := range z.File {
			if entry.Name != m.name || entry.UncompressedSize64 > maxModule {
				continue
			}
			f, e := entry.Open()
			if e != nil {
				break
			}
			data, e := io.ReadAll(io.LimitReader(f, maxModule+1))
			f.Close()
			if e == nil && matches(data, m.hash) {
				return data, nil
			}
		}
	}
	return nil, errors.New("未找到匹配的签名模块")
}

// Called only by the explicit download button. Drivers are managed by the user.
func DownloadModule(ctx context.Context) error {
	m := currentModule()
	if m.path() == "" {
		return errors.New("处理器不受支持")
	}
	c := http.Client{Timeout: 45 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 4 || req.URL.Scheme != "https" || !(host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modulesURL, nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return errors.New("无法下载模块，请检查 GitHub 连接")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("模块下载失败")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return errors.New("模块包读取失败")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return storeModule(m, raw)
}

// The file picker allows offline setup, with the same pins as a download.
func ImportModule(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return errors.New("无法打开模块包")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 4<<20))
	if err != nil {
		return errors.New("模块包读取失败")
	}
	return storeModule(currentModule(), raw)
}

func storeModule(m cpuModule, raw []byte) error {
	if m.path() == "" {
		return errors.New("处理器不受支持")
	}
	data, err := extractModule(m, raw)
	if err != nil {
		return err
	}
	dir := filepath.Dir(m.path())
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".module-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), m.path())
}
