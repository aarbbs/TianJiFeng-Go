package deviceart

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"time"

	"tianjifeng/internal/panel"
)

type Stage int

const (
	Checking Stage = iota
	Requesting
	Sending
	Restarting
)

var errTarget = errors.New("屏幕已变化，请重新检测并确认端口")
var errReply = errors.New("屏幕应答无效，已停止且不会重试")
var errTimeout = errors.New("等待屏幕应答超时，请勿重复写入")
var errTransfer = errors.New("串口传输中断，请检查连接，勿反复写入")

func sum(b []byte) (v uint16) {
	for _, x := range b {
		v += uint16(x)
	}
	return
}
func packet(cmd byte, length int) []byte {
	b := []byte{85, 170, 7, 0, cmd}
	if length != 0 {
		b[2] = 11
		b = binary.LittleEndian.AppendUint32(b, uint32(length))
	}
	return binary.LittleEndian.AppendUint16(b, sum(b))
}

func ack(r io.Reader, id byte, timeout time.Duration) error {
	var b [8]byte
	deadline := time.Now().Add(timeout)
	for n := 0; n < len(b); {
		if !time.Now().Before(deadline) {
			return errTimeout
		}
		count, err := r.Read(b[n:])
		if err != nil {
			return errTransfer
		}
		n += count
		if count == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	if b[0] != 85 || b[1] != 170 || b[2] != 8 || b[3] != 0 || b[4] != id || sum(b[:6]) != binary.LittleEndian.Uint16(b[6:]) {
		return errReply
	}
	switch b[5] {
	case 0:
		return nil
	case 2, 3, 4:
		return errors.New("屏幕报告存储空间不足")
	case 1, 5, 6, 7:
		return errors.New("屏幕拒绝操作或保存失败")
	}
	return errReply
}

func Target(preferred string) (panel.Device, error) {
	devices, err := panel.Discover()
	if err != nil {
		return panel.Device{}, errTarget
	}
	return panel.Choose(devices, preferred, "")
}

// Run is called exclusively by the session worker while live mode is stopped.
// A nil clip means an explicit, separately confirmed soft restart.
func Run(ctx context.Context, target panel.Device, c *Clip, progress func(Stage)) error {
	progress(Checking)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	current, err := Target(target.Port)
	if err != nil || current != target || target.ID == "" {
		return errTarget
	}
	// Connect performs a fresh model, firmware and size handshake on the
	// exclusive handle. Recheck the PnP identity after opening it.
	port, err := panel.Connect(current.Port)
	if err != nil {
		return err
	}
	defer port.Close()
	rw, ok := port.(io.ReadWriter)
	current, err = Target(target.Port)
	if !ok || err != nil || current != target {
		return errTarget
	}
	return transmit(ctx, rw, c, progress, time.Sleep)
}

func quiet(rw io.ReadWriter) bool {
	q, ok := rw.(interface{ Quiet() bool })
	return ok && q.Quiet()
}

func transmit(ctx context.Context, rw io.ReadWriter, c *Clip, progress func(Stage), wait func(time.Duration)) error {
	write := func(data []byte) error {
		if panel.WritePacket(rw, data) != nil {
			return errTransfer
		}
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !quiet(rw) {
		return errReply
	}
	if c != nil {
		if len(c.data) == 0 || len(c.data) > MaxBytes || c.slot != Startup && c.slot != Standby || len(c.frames) == 0 || len(c.frames) > 5 || c.slot == Startup && len(c.frames) != 1 {
			return errEncoding
		}
		if err := write([]byte{255, 217, 255, 217}); err != nil {
			return err
		}
		wait(80 * time.Millisecond)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Sending the length may already erase the slot. Never cancel between
		// the header and payload, retry a timeout, or reset after a failed ACK.
		if !quiet(rw) {
			return errReply
		}
		progress(Requesting)
		id := byte(c.slot)
		if err := write(packet(id, len(c.data))); err != nil {
			return err
		}
		if err := ack(rw, id, 3*time.Second); err != nil {
			return err
		}
		if !quiet(rw) {
			return errReply
		}
		progress(Sending)
		if err := write(c.data); err != nil {
			return err
		}
		if err := ack(rw, id, 8*time.Second); err != nil {
			return err
		}
		wait(500 * time.Millisecond)
		if !quiet(rw) {
			return errReply
		}
	}
	progress(Restarting)
	if err := write(packet(1, 0)); err != nil {
		return err
	}
	return ack(rw, 1, 3*time.Second)
}
