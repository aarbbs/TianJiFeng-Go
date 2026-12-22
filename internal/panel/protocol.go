package panel

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"time"
)

const (
	Model   = "TXW818-ST7701S-4.0inch"
	Side    = 480
	MaxJPEG = 80 * 1024
	cmdInfo = 0x06
	cmdLive = 0x11
)

func sum16(data []byte) uint16 {
	var sum uint16
	for _, v := range data {
		sum += uint16(v)
	}
	return sum
}

func command(id byte) []byte {
	p := []byte{0x55, 0xaa, 7, 0, id}
	return binary.LittleEndian.AppendUint16(p, sum16(p))
}

// The synchronous writer consumes a packet before the next frame is encoded,
// so the rotation scratchpad and compressed bytes can both be reused.
type Encoder struct {
	buf bytes.Buffer
}

// Live frames have a 32-bit payload length, unlike the 16-bit command length.
func (e *Encoder) EncodeJPEG(img image.Image, quality int) ([]byte, error) {
	if img.Bounds().Dx() != Side || img.Bounds().Dy() != Side {
		return nil, errors.New("图像尺寸与屏幕不一致")
	}
	buf := &e.buf
	for q := max(30, min(95, quality)); q >= 10; q -= 12 {
		buf.Reset()
		buf.Write([]byte{0, 0, 0, 0})
		if err := jpeg.Encode(buf, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, err
		}
		data := buf.Bytes()
		if len(data)-4 <= MaxJPEG {
			binary.LittleEndian.PutUint32(data, uint32(len(data)-4))
			return binary.LittleEndian.AppendUint16(data, sum16(data)), nil
		}
	}
	return nil, errors.New("画面超过屏幕帧大小限制")
}

func WritePacket(w io.Writer, data []byte) error {
	n, err := w.Write(data)
	if err != nil {
		return err
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

type panelInfo struct {
	Model, Version string
	Width, Height  int
}

// Require the device's own info reply before sending any live command.
// Fragments can arrive in multiple USB transfers.
func VerifyPanel(raw []byte) error {
	if len(raw) < 7 || raw[0] != 0x55 || raw[1] != 0xaa || raw[4] != cmdInfo ||
		int(binary.LittleEndian.Uint16(raw[2:])) != len(raw) ||
		binary.LittleEndian.Uint16(raw[len(raw)-2:]) != sum16(raw[:len(raw)-2]) {
		return errors.New("屏幕响应校验失败")
	}
	var reply struct {
		Cmd    string
		Status *int
		Data   panelInfo
	}
	if json.Unmarshal(raw[5:len(raw)-2], &reply) != nil || reply.Cmd != "info" || (reply.Status != nil && *reply.Status != 200) {
		return errors.New("未收到有效的屏幕信息")
	}
	p := reply.Data
	if p.Model != Model || p.Version != "3.2" || p.Width != Side || p.Height != Side {
		return errors.New("仅支持承影 4 寸屏，固件 3.2")
	}
	return nil
}

func handshake(port io.ReadWriter) error {
	if err := WritePacket(port, command(cmdInfo)); err != nil {
		return err
	}
	var reply [4096]byte
	n := 0
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		count, err := port.Read(reply[n:])
		n += count
		if n >= 4 {
			size := int(binary.LittleEndian.Uint16(reply[2:4]))
			if size < 7 || size > len(reply) {
				return errors.New("屏幕响应长度异常")
			}
			if n >= size {
				if err := VerifyPanel(reply[:size]); err != nil {
					return err
				}
				return nil
			}
		}
		if err != nil {
			return err
		}
	}
	return errors.New("屏幕响应超时")
}

func LiveCommand() []byte { return command(cmdLive) }
