package panel

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const usbPrefix = `USB\VID_33C3&PID_7796\`

var portName = regexp.MustCompile(`^COM[1-9][0-9]{0,3}$`)

// Use present devices only. An old PortName in the registry can be reused by
// another device after unplugging the display.
func Discover() ([]Device, error) {
	ports, err := windows.GUIDFromString("{4d36e978-e325-11ce-bfc1-08002be10318}")
	if err != nil {
		return nil, err
	}
	set, err := windows.SetupDiGetClassDevsEx(&ports, "USB", 0, windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return nil, err
	}
	defer set.Close()
	var result []Device
	for i := 0; ; i++ {
		dev, err := set.EnumDeviceInfo(i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			break
		}
		if err != nil {
			return nil, err
		}
		id, err := set.DeviceInstanceID(dev)
		if err != nil || !strings.HasPrefix(strings.ToUpper(id), usbPrefix) {
			continue
		}
		h, err := set.OpenDevRegKey(dev, windows.DICS_FLAG_GLOBAL, 0, windows.DIREG_DEV, windows.KEY_QUERY_VALUE)
		if err != nil {
			return nil, err
		}
		k := registry.Key(h)
		port, _, err := k.GetStringValue("PortName")
		k.Close()
		if err != nil {
			return nil, err
		}
		if !portName.MatchString(port) {
			return nil, errors.New("串口名称无效")
		}
		result = append(result, Device{Port: port, ID: id})
	}
	slices.SortFunc(result, func(a, b Device) int { return strings.Compare(a.Port, b.Port) })
	return result, nil
}

type serialPort struct{ h windows.Handle }

func (p serialPort) Read(b []byte) (int, error) {
	var n uint32
	err := windows.ReadFile(p.h, b, &n, nil)
	return int(n), err
}

func (p serialPort) Write(b []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(p.h, b, &n, nil)
	return int(n), err
}

// Quiet verifies that the preceding command left no stray data. A queued
// duplicate acknowledgement must not be mistaken for file completion.
func (p serialPort) Quiet() bool {
	var flags uint32
	var status windows.ComStat
	return windows.ClearCommError(p.h, &flags, &status) == nil && flags == 0 && status.CBInQue == 0
}

func (p serialPort) Close() error { return windows.CloseHandle(p.h) }

func Connect(name string) (io.WriteCloser, error) {
	if !portName.MatchString(name) {
		return nil, errors.New("串口无效")
	}
	path := windows.StringToUTF16Ptr(`\\.\` + name)
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("%s 打开失败，请先退出原版并检查连接", name)
	}
	port := serialPort{h}
	ok := false
	defer func() {
		if !ok {
			port.Close()
		}
	}()
	var state windows.DCB
	state.DCBlength = uint32(unsafe.Sizeof(state))
	if err = windows.GetCommState(h, &state); err != nil {
		return nil, err
	}
	// Binary mode, DTR and RTS enabled, 2 Mbaud 8N1.
	state.BaudRate, state.ByteSize, state.Parity, state.StopBits, state.Flags = 2000000, 8, 0, 0, 0x1011
	if err = windows.SetCommState(h, &state); err != nil {
		return nil, err
	}
	err = windows.SetCommTimeouts(h, &windows.CommTimeouts{
		ReadIntervalTimeout: 20, ReadTotalTimeoutConstant: 250, WriteTotalTimeoutConstant: 1400,
	})
	if err != nil {
		return nil, err
	}
	if err = handshake(port); err != nil {
		return nil, err
	}
	ok = true
	return port, nil
}

type Device struct{ Port, ID string }

func Detect() (string, error) {
	devices, err := Discover()
	if err != nil {
		return "", err
	}
	d, err := Choose(devices, "", "")
	return d.Port, err
}

func Choose(devs []Device, preferred, identity string) (Device, error) {
	if len(devs) == 0 {
		return Device{}, errors.New("未检测到兼容屏幕")
	}
	if identity != "" {
		for _, d := range devs {
			if d.ID == identity {
				return d, nil
			}
		}
		return Device{}, errors.New("等待原设备重新连接")
	}
	if preferred != "" {
		for _, d := range devs {
			if d.Port == preferred {
				return d, nil
			}
		}
		return Device{}, errors.New("所选端口已断开，请重新选择")
	}
	if len(devs) > 1 {
		return Device{}, errors.New("已检测到多个端口，请选择一块屏幕")
	}
	return devs[0], nil
}

func ValidPort(port string) bool { return portName.MatchString(port) }
