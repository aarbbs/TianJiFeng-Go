package sensors

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

const KernelFlag = "--read-cpu-sensors"

func pipeName(id string) *uint16 { return windows.StringToUTF16Ptr(`\\.\pipe\TianJiFeng-CPU-` + id) }

// Auto-reset events carry no payload. Only the sample cadence is controlled
// by the UI process. Readings still flow through the one-way pipe.
type sampleEvents struct{ request, ready, stop windows.Handle }

func newSampleEvents(id string, reader bool) (sampleEvents, error) {
	event := func(suffix string, access uint32) (windows.Handle, error) {
		name := windows.StringToUTF16Ptr(`Local\TianJiFeng-CPU-` + id + suffix)
		if reader {
			return windows.OpenEvent(access, false, name)
		}
		return windows.CreateEvent(nil, 0, 0, name)
	}
	var e sampleEvents
	var err error
	e.request, err = event("-request", windows.SYNCHRONIZE)
	if err == nil {
		e.ready, err = event("-ready", windows.EVENT_MODIFY_STATE)
	}
	if err == nil {
		e.stop, err = event("-stop", windows.SYNCHRONIZE)
	}
	if err != nil {
		e.close()
	}
	return e, err
}

func (e *sampleEvents) close() {
	if e.request != 0 {
		windows.CloseHandle(e.request)
	}
	if e.ready != 0 {
		windows.CloseHandle(e.ready)
	}
	if e.stop != 0 {
		windows.CloseHandle(e.stop)
	}
	*e = sampleEvents{}
}

// KernelSession runs only for an explicit request from the sensors page.
// The pipe carries readings in one direction; the reader has no control API.
type KernelSession struct {
	direct         *pawnDevice
	mu             sync.Mutex
	pipe           windows.Handle
	events         sampleEvents
	connected      bool
	started, last  time.Time
	degrees, watts int
}

func (k *KernelSession) Start(ctx context.Context) error {
	k.Stop()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		device, err := openPawn()
		if err != nil {
			return errors.New("无法打开 PawnIO，请检查驱动与模块")
		}
		k.mu.Lock()
		defer k.mu.Unlock()
		if ctx.Err() != nil {
			device.close()
			return ctx.Err()
		}
		k.direct = device
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	id := hex.EncodeToString(nonce[:])
	h, err := windows.CreateNamedPipe(pipeName(id), windows.PIPE_ACCESS_INBOUND|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_MESSAGE|windows.PIPE_READMODE_MESSAGE|windows.PIPE_NOWAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 0, 256, 0, nil)
	if err != nil {
		return errors.New("无法创建采集通道")
	}
	events, err := newSampleEvents(id, false)
	if err != nil {
		windows.CloseHandle(h)
		return errors.New("无法创建采集通道")
	}
	err = windows.ShellExecute(0, windows.StringToUTF16Ptr("runas"), windows.StringToUTF16Ptr(exe),
		windows.StringToUTF16Ptr(KernelFlag+" "+id), nil, windows.SW_HIDE)
	k.mu.Lock()
	defer k.mu.Unlock()
	if err != nil || ctx.Err() != nil {
		windows.CloseHandle(h)
		windows.SetEvent(events.stop)
		events.close()
		return errors.New("未获得本次采集授权")
	}
	k.events = events
	k.pipe, k.started, k.last, k.connected = h, time.Now(), time.Time{}, false
	return nil
}

func (k *KernelSession) stop() {
	if k.direct != nil {
		k.direct.close()
		k.direct = nil
	}
	if k.pipe != 0 {
		windows.CloseHandle(k.pipe)
		k.pipe = 0
	}
	if k.events.stop != 0 {
		windows.SetEvent(k.events.stop)
		k.events.close()
	}
}
func (k *KernelSession) Stop() { k.mu.Lock(); defer k.mu.Unlock(); k.stop() }

func (k *KernelSession) apply(s *Sample) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.direct != nil {
		k.degrees, k.watts = k.direct.sample()
		k.publish(s)
		return
	}
	if k.pipe == 0 {
		s.KernelInfo = "请授权本次采集。关闭程序或切换来源时结束授权。"
		return
	}
	if !k.connected {
		err := windows.ConnectNamedPipe(k.pipe, nil)
		k.connected = err == nil || err == windows.ERROR_PIPE_CONNECTED
	}
	if k.connected {
		if k.events.request != 0 {
			windows.SetEvent(k.events.request)
			// Keep a stalled driver off the UI and serial threads. The pipe
			// remains nonblocking even if the helper exits during a sample.
			windows.WaitForSingleObject(k.events.ready, 100)
		}
		for range 32 {
			var data [16]byte
			var n uint32
			err := windows.ReadFile(k.pipe, data[:], &n, nil)
			if err == windows.ERROR_NO_DATA || err == windows.ERROR_PIPE_LISTENING {
				break
			}
			if err != nil || n != 16 {
				k.stop()
				break
			}
			temp := int(int32(binary.LittleEndian.Uint32(data[:])))
			watts := int(int32(binary.LittleEndian.Uint32(data[4:])))
			if temp < missing || temp > 125 || watts < missing || watts > 1500 {
				k.stop()
				break
			}
			k.degrees, k.watts = temp, watts
			k.last = time.UnixMilli(int64(binary.LittleEndian.Uint64(data[8:])))
		}
	}
	switch {
	case k.pipe == 0 || k.last.IsZero() && time.Since(k.started) > 10*time.Second:
		k.stop()
		s.KernelInfo = "采集进程已结束。请检查 PawnIO 2.2 或更高版本、模块和驱动状态。"
	case k.last.IsZero():
		s.KernelInfo = "正在等待 CPU 传感器…"
	case time.Since(k.last) > 4*time.Second || time.Until(k.last) > time.Second:
		s.KernelInfo = "采集暂时中断，请重新授权。"
	default:
		k.publish(s)
	}
}

func (k *KernelSession) publish(s *Sample) {
	s.KernelActive = true
	s.CPUTemp, s.CPUWatts = k.degrees, k.watts
	if k.degrees >= 0 {
		s.TemperatureSource = "PawnIO"
	} else {
		s.KernelInfo = "传感器暂未提供有效的 CPU 温度。"
	}
	if k.degrees >= 0 || k.watts >= 0 {
		s.Source += " + PawnIO"
	}
}

// The short-lived elevated process can only send the two fixed telemetry
// values to another instance of this executable, never load user-selected DLLs.
func RunKernelReader(id string) {
	if len(id) != 32 {
		return
	}
	if _, err := hex.DecodeString(id); err != nil {
		return
	}
	pipe, err := windows.CreateFile(pipeName(id), windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(pipe)
	var pid uint32
	if windows.GetNamedPipeServerProcessId(pipe, &pid) != nil {
		return
	}
	parent, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return
	}
	defer windows.CloseHandle(parent)
	exe, err := os.Executable()
	buf := make([]uint16, 32768)
	length := uint32(len(buf))
	if err != nil || windows.QueryFullProcessImageName(parent, 0, &buf[0], &length) != nil || !strings.EqualFold(exe, windows.UTF16ToString(buf[:length])) {
		return
	}
	events, err := newSampleEvents(id, true)
	if err != nil {
		return
	}
	defer events.close()
	device, err := openPawn()
	if err != nil {
		return
	}
	defer device.close()
	serveSamples(parent, pipe, events, device.sample)
}

func serveSamples(parent, pipe windows.Handle, events sampleEvents, sample func() (int, int)) {
	wait := []windows.Handle{parent, events.stop, events.request}
	for {
		if result, err := windows.WaitForMultipleObjects(wait, false, windows.INFINITE); err != nil || result != windows.WAIT_OBJECT_0+2 {
			return
		}
		degrees, watts := sample()
		var data [16]byte
		binary.LittleEndian.PutUint32(data[:], uint32(degrees))
		binary.LittleEndian.PutUint32(data[4:], uint32(watts))
		binary.LittleEndian.PutUint64(data[8:], uint64(time.Now().UnixMilli()))
		var n uint32
		if windows.WriteFile(pipe, data[:], &n, nil) != nil || n != 16 {
			return
		}
		if windows.SetEvent(events.ready) != nil {
			return
		}
	}
}
