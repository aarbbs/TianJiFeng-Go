package sensors

import (
	"errors"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"tianjifeng/internal/winpath"
)

// These are the only hardware queries the helper accepts. The UI cannot
// supply function names, addresses, module bytes or paths.
type metric uint8

const (
	zenTemperature metric = iota
	zenEnergyUnit
	zenEnergy
	intelTarget
	intelPackage
	intelEnergyUnit
	intelEnergy
)

type pawnDevice struct {
	dll                windows.Handle
	executor           windows.Handle
	execute, closeProc uintptr
	cpu                cpuModule
	meter              energyMeter
}

func openPawn() (*pawnDevice, error) {
	cpu := currentModule()
	blob, err := cpu.read()
	if err != nil {
		return nil, err
	}
	return loadSensor(cpu, blob)
}

func loadSensor(cpu cpuModule, blob []byte) (*pawnDevice, error) {
	if cpu.name == "" || !matches(blob, cpu.hash) {
		return nil, windows.ERROR_INVALID_DATA
	}
	if !driverReady() {
		return nil, errors.New("需要 PawnIO 2.2 或更新的驱动")
	}
	path := winpath.ProgramFile(`PawnIO\PawnIOLib.dll`)
	if path == "" {
		return nil, windows.ERROR_PATH_NOT_FOUND
	}
	lib, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return nil, err
	}
	d := &pawnDevice{dll: lib, cpu: cpu}
	ok := false
	defer func() {
		if !ok {
			d.close()
		}
	}()
	var open, load, version uintptr
	for name, addr := range map[string]*uintptr{"pawnio_version": &version, "pawnio_open": &open, "pawnio_close": &d.closeProc, "pawnio_load": &load, "pawnio_execute": &d.execute} {
		if *addr, err = windows.GetProcAddress(lib, name); err != nil {
			return nil, err
		}
	}
	var v uint32
	if hr, _, _ := syscall.SyscallN(version, uintptr(unsafe.Pointer(&v))); int32(hr) < 0 || v>>16 != 2 {
		return nil, errors.New("不兼容的 PawnIO 库接口")
	}
	if hr, _, _ := syscall.SyscallN(open, uintptr(unsafe.Pointer(&d.executor))); int32(hr) < 0 || d.executor == 0 {
		return nil, windows.ERROR_DEVICE_NOT_AVAILABLE
	}
	if hr, _, _ := syscall.SyscallN(load, uintptr(d.executor), uintptr(unsafe.Pointer(&blob[0])), uintptr(len(blob))); int32(hr) < 0 {
		return nil, windows.ERROR_INVALID_DATA
	}
	ok = true
	return d, nil
}

func (d *pawnDevice) close() {
	if d.executor != 0 {
		syscall.SyscallN(d.closeProc, uintptr(d.executor))
	}
	windows.FreeLibrary(d.dll)
}

func (d *pawnDevice) read(k metric) (uint32, bool) {
	codes := [...]uint64{0x59800, 0xc0010299, 0xc001029b, 0x1a2, 0x1b1, 0x606, 0x611}
	if int(k) >= len(codes) || (k >= intelTarget) != d.cpu.intel {
		return 0, false
	}
	command := "ioctl_read_msr"
	if k == zenTemperature {
		command = "ioctl_read_smn"
		// The official AMD module requires sharing the PCI mutex with other
		// monitors. Ownership and release must stay on the same Windows thread.
		mutex, err := windows.CreateMutexEx(nil, windows.StringToUTF16Ptr(`Global\Access_PCI`), 0, windows.SYNCHRONIZE|windows.MUTEX_MODIFY_STATE)
		if mutex == 0 || (err != nil && err != windows.ERROR_ALREADY_EXISTS) {
			return 0, false
		}
		defer windows.CloseHandle(mutex)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		wait, err := windows.WaitForSingleObject(mutex, 20)
		if err != nil || (wait != windows.WAIT_OBJECT_0 && wait != windows.WAIT_ABANDONED) {
			return 0, false
		}
		defer windows.ReleaseMutex(mutex)
	}
	name, _ := windows.BytePtrFromString(command)
	var count uintptr
	var value uint64
	input := codes[k]
	hr, _, _ := syscall.SyscallN(d.execute, uintptr(d.executor), uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(&input)), 1, uintptr(unsafe.Pointer(&value)), 1, uintptr(unsafe.Pointer(&count)))
	return uint32(value), int32(hr) >= 0 && count == 1
}

func zenDegrees(raw uint32) int {
	if raw == 0 || raw == math.MaxUint32 {
		return missing
	}
	eighths := int(raw >> 21)
	if raw&(1<<19) != 0 || raw&0x30000 == 0x30000 {
		eighths -= 49 * 8
	}
	if eighths <= 0 || eighths > 125*8 {
		return missing
	}
	return (eighths + 4) / 8
}
func intelDegrees(target, status uint32) int {
	limit := int(target >> 16 & 255)
	v := limit - int(status>>16&127)
	if status>>31 == 0 || status == math.MaxUint32 || limit < 50 || limit > 125 || v <= 0 {
		return missing
	}
	return v
}

type energyMeter struct {
	time     time.Time
	previous uint32
}

func (m *energyMeter) watts(now time.Time, unit, counter uint32, cpu cpuModule) int {
	elapsed := now.Sub(m.time).Seconds()
	delta := counter - m.previous // Energy counters wrap at 32 bits.
	m.time, m.previous = now, counter
	exp := int(unit >> 8 & 31)
	if elapsed < 0.2 || elapsed > 8 || exp == 0 || exp > 24 {
		return missing
	}
	scale := math.Ldexp(1, -exp)
	if cpu.intel {
		switch cpu.model {
		case 0x37, 0x4a, 0x4d, 0x5a, 0x4c:
			scale = 1e-6 / scale
		}
	}
	w := float64(delta) * scale / elapsed
	if w > 1500 {
		return missing
	}
	return int(w + 0.5)
}

func (d *pawnDevice) sample() (int, int) {
	temp, power := missing, missing
	unit, energy := zenEnergyUnit, zenEnergy
	if d.cpu.intel {
		unit, energy = intelEnergyUnit, intelEnergy
		target, a := d.read(intelTarget)
		status, b := d.read(intelPackage)
		if a && b {
			temp = intelDegrees(target, status)
		}
	} else if v, ok := d.read(zenTemperature); ok {
		temp = zenDegrees(v)
	}
	u, a := d.read(unit)
	count, b := d.read(energy)
	if a && b {
		power = d.meter.watts(time.Now(), u, count, d.cpu)
	}
	return temp, power
}
