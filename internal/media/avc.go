package media

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A long, compact fast-start MP4 can fit in memory as a file, even when
// thousands of individual 480px frames would exceed the loop budget.
func inspectMP4(path string, frameLimit time.Duration) (offset time.Duration, buffered []byte) {
	if !strings.EqualFold(filepath.Ext(path), ".mp4") {
		return 0, nil
	}
	f, e := os.Open(path)
	if e != nil {
		return 0, nil
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return 0, nil
	}
	data, fastStart := movieHeader(f, info.Size())
	if data == nil {
		return 0, nil
	}
	offset = avcStart(f, data)
	if offset == 0 && fastStart && frameLimit > 0 && info.Size() <= LoopBudget && movieDuration(data) > frameLimit {
		buf := make([]byte, info.Size())
		if _, e = f.ReadAt(buf, 0); e == nil {
			return 0, buf
		}
	}
	return offset, nil
}

func movieHeader(f io.ReaderAt, length int64) ([]byte, bool) {
	var head [16]byte
	var pos int64
	fastStart := true
	for range 128 {
		if _, e := f.ReadAt(head[:], pos); e != nil {
			return nil, false
		}
		size, header := int64(be(head[:])), int64(8)
		if size == 1 {
			size = int64(binary.BigEndian.Uint64(head[8:]))
			header = 16
		}
		if size < header || size > length-pos {
			return nil, false
		}
		switch string(head[4:8]) {
		case "mdat":
			fastStart = false
		case "moov":
			if size > 8<<20 {
				return nil, false
			}
			data := make([]byte, size-header)
			if _, e := f.ReadAt(data, pos+header); e != nil {
				return nil, false
			}
			return data, fastStart
		}
		pos += size
	}
	return nil, false
}

func movieDuration(moov []byte) time.Duration {
	h := box(moov, "mvhd")
	if len(h) < 20 || h[0] != 0 {
		return 0
	}
	scale, ticks := be(h[12:]), be(h[16:])
	if scale == 0 || ticks == 0xffffffff {
		return 0
	}
	return time.Duration(ticks) * time.Second / time.Duration(scale)
}

func be(b []byte) int { return int(binary.BigEndian.Uint32(b)) }

func box(data []byte, name string) []byte {
	for len(data) >= 8 {
		n := be(data)
		if n < 8 || n > len(data) {
			break
		}
		if string(data[4:8]) == name {
			return data[8:n]
		}
		data = data[n:]
	}
	return nil
}
func entries(st []byte, name string, width int) []byte {
	b := box(st, name)
	if len(b) < 8 || be(b[4:]) > (len(b)-8)/width {
		return nil
	}
	return b[8 : 8+be(b[4:])*width]
}

// Some DVR captures contain data from the end of the ring buffer in
// the first samples. Their AVCC sample sizes look normal but the payload
// begins mid-slice and contains unrelated Annex B frames. Only seek if
// this specific damage is present and a subsequent IDR is confirmed.
func avcStart(f io.ReaderAt, moov []byte) time.Duration {
	mdia := box(box(moov, "trak"), "mdia")
	header := box(mdia, "mdhd")
	st := box(box(mdia, "minf"), "stbl")
	desc := box(st, "stsd")
	if len(header) < 20 || header[0] != 0 || len(desc) < 16 || string(desc[12:16]) != "avc1" {
		return 0
	}
	scale := be(header[12:])
	if scale == 0 {
		return 0
	}
	sizes := box(st, "stsz")
	if len(sizes) < 12 || be(sizes[4:]) != 0 || be(sizes[8:]) > (len(sizes)-12)/4 {
		return 0
	}
	count := be(sizes[8:])
	sizes = sizes[12:]
	chunks := entries(st, "co64", 8)
	stride := 8
	if len(chunks) == 0 {
		chunks = entries(st, "stco", 4)
		stride = 4
	}
	syncs := entries(st, "stss", 4)
	mapping := entries(st, "stsc", 12)
	times := entries(st, "stts", 8)
	if len(mapping) < 12 || be(mapping) != 1 || len(syncs) < 8 || be(syncs) != 1 {
		return 0
	}
	var sample, bad int
	for chunk := 1; len(chunks) >= stride && sample < count && sample < 120000; chunk++ {
		off := int64(be(chunks))
		if stride == 8 {
			off = int64(binary.BigEndian.Uint64(chunks))
		}
		if off < 0 {
			return 0
		}
		chunks = chunks[stride:]
		if len(mapping) >= 24 && be(mapping[12:]) == chunk {
			mapping = mapping[12:]
		}
		for range min(be(mapping[4:]), count-sample) {
			n := be(sizes[4*sample:])
			if n < 6 || n > 64<<20 || off > 1<<52 {
				return 0
			}
			if len(syncs) < 4 || bad > 1024 {
				return 0
			}
			if sample+1 == be(syncs) {
				syncs = syncs[4:]
				var b [6]byte
				if _, err := f.ReadAt(b[:], off); err != nil || be(b[:]) != n-4 {
					return 0
				}
				if b[4]&0x9f == 5 && b[5]&0x80 != 0 {
					if bad < 2 {
						return 0
					}
					// Verify two following P pictures in the same chunk. A random
					// damaged byte can occasionally look like an IDR.
					if sample+2 < count && validFollowers(f, sizes[4*(sample+1):], off+int64(n)) {
						return sampleTime(times, sample, scale)
					}
				} else if sample == 0 {
					prefix := make([]byte, min(n-4, 256<<10))
					if _, err := f.ReadAt(prefix, off+4); err != nil || !bytes.Contains(prefix, []byte{0, 0, 0, 1, 0x61}) {
						return 0
					}
				}
				bad++
			}
			sample++
			off += int64(n)
		}
	}
	return 0
}

func validFollowers(f io.ReaderAt, sizes []byte, off int64) bool {
	var b [6]byte
	for range 2 {
		n := be(sizes)
		if _, err := f.ReadAt(b[:], off); err != nil || n < 6 || be(b[:]) != n-4 || b[4]&0x9f != 1 || b[5]&0x80 == 0 {
			return false
		}
		off += int64(n)
		sizes = sizes[4:]
	}
	return true
}
func sampleTime(times []byte, sample, scale int) time.Duration {
	var ticks int64
	for len(times) >= 8 && sample > 0 {
		count := min(sample, be(times))
		ticks += int64(count) * int64(be(times[4:]))
		if ticks > int64(scale)*3600 {
			return 0
		}
		sample -= count
		times = times[8:]
	}
	if sample != 0 {
		return 0
	}
	return time.Duration(ticks*1000/int64(scale)+1) * time.Millisecond
}
