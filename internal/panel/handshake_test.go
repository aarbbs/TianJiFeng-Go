package panel

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"testing/iotest"
)

type testPort struct {
	io.Reader
	bytes.Buffer
}

func (p *testPort) Read(b []byte) (int, error) { return p.Reader.Read(b) }

func infoPacket(version string) []byte {
	payload := []byte(`{"cmd":"info","data":{"model":"TXW818-ST7701S-4.0inch","width":480,"height":480,"version":"` + version + `"}}`)
	frame := append([]byte{0x55, 0xaa, byte(len(payload) + 7), 0, 6}, payload...)
	var check uint16
	for _, b := range frame {
		check += uint16(b)
	}
	return binary.LittleEndian.AppendUint16(frame, check)
}

func TestPanelHandshake(t *testing.T) {
	if !bytes.Equal(command(cmdLive), []byte{0x55, 0xaa, 7, 0, 17, 0x17, 1}) {
		t.Fatal("bad live command")
	}
	valid := infoPacket("3.2")
	corrupt := bytes.Clone(valid)
	corrupt[5]++
	for _, tc := range []struct {
		name  string
		reply []byte
		ok    bool
	}{
		{"fragmented", valid, true}, {"unsupported", infoPacket("2.1"), false},
		{"invalid checksum", corrupt, false}, {"unplug", valid[:20], false},
		{"excessive length", []byte{0x55, 0xaa, 0xff, 0xff}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &testPort{Reader: iotest.OneByteReader(bytes.NewReader(tc.reply))}
			err := handshake(p)
			if (err == nil) != tc.ok {
				t.Fatal(err)
			}
			if !bytes.Equal(p.Bytes(), []byte{0x55, 0xaa, 7, 0, 6, 12, 1}) {
				t.Fatalf("unexpected write %x", p.Bytes())
			}
		})
	}
}

type partialWrite struct{}

func (partialWrite) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestShortWrite(t *testing.T) {
	if !errors.Is(WritePacket(partialWrite{}, command(cmdInfo)), io.ErrShortWrite) {
		t.Fatal("partial write ignored")
	}
}
