package media

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"tianjifeng/internal/panel"
	"tianjifeng/internal/prefs"
)

type CacheState uint8

const (
	CacheOff CacheState = iota
	CacheBuilding
	CacheReady
	CacheUnavailable

	maxVideoBytes = 128 << 20
	maxCacheBytes = 512 << 20
)

func videoCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(dir) {
		return ""
	}
	return filepath.Join(dir, "TianJiFeng-Go", "video-cache")
}

// Only pixels and timing belong in the cache key. Rotation, brightness,
// overlays, JPEG quality and repeat mode remain live player settings.
func videoCachePath(dir string, m prefs.Media, info os.FileInfo) string {
	id := fmt.Sprintf("v1\x00%s\x00%d/%d/%d/%d/%d", filepath.Clean(m.File),
		info.Size(), info.ModTime().UnixNano(), panel.Side, m.Fit, m.FPS())
	return filepath.Join(dir, fmt.Sprintf("v1-%x.mp4", sha256.Sum256([]byte(id))))
}

type videoMeta struct {
	Bytes   int64
	Skipped time.Duration
	SHA256  string
}

func cacheDigest(path string, size int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if n, err := io.Copy(h, io.LimitReader(f, size+1)); err != nil || n != size {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func loadVideo(path string) (videoMeta, bool) {
	var meta videoMeta
	info, err := os.Lstat(path + ".json")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024 {
		return meta, false
	}
	data, err := os.ReadFile(path + ".json")
	if err != nil || json.Unmarshal(data, &meta) != nil || meta.Bytes <= 0 || meta.Bytes > maxVideoBytes ||
		meta.Skipped < 0 || meta.Skipped > time.Hour || len(meta.SHA256) != 64 {
		return meta, false
	}
	info, err = os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != meta.Bytes || cacheDigest(path, meta.Bytes) != meta.SHA256 {
		return meta, false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return meta, true
}

func removeVideo(path string) {
	_ = os.Remove(path + ".json")
	_ = os.Remove(path)
}

var videoName = regexp.MustCompile(`^v1-[a-f0-9]{64}\.mp4$`)

func pruneVideos(dir, keep string, limit int64) {
	items, _ := os.ReadDir(dir)
	var clips []os.FileInfo
	var total int64
	for _, item := range items {
		name := item.Name()
		if !item.Type().IsRegular() {
			continue
		}
		if strings.HasPrefix(name, ".building-") && strings.HasSuffix(name, ".tmp") {
			if info, err := item.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
				_ = os.Remove(filepath.Join(dir, name))
			}
			continue
		}
		if !videoName.MatchString(name) {
			continue
		}
		if info, err := item.Info(); err == nil {
			total += info.Size()
			clips = append(clips, info)
		}
	}
	slices.SortFunc(clips, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, clip := range clips {
		if total <= limit {
			break
		}
		if path := filepath.Join(dir, clip.Name()); path != keep {
			removeVideo(path)
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				total -= clip.Size()
			}
		}
	}
}

// Publish only after FFmpeg has finalized the MP4 and the source identity
// still matches. The small manifest is the commit marker for the pair.
func publishVideo(tmp, path string, m prefs.Media, skipped time.Duration, frames int) (videoMeta, bool) {
	meta := videoMeta{Skipped: skipped}
	src, err := os.Stat(m.File)
	dir := filepath.Dir(path)
	if err != nil || videoCachePath(dir, m, src) != path {
		return meta, false
	}
	info, err := os.Lstat(tmp)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() >= maxVideoBytes {
		return meta, false
	}
	meta.Bytes = info.Size()
	// FFmpeg's output size limit can finish one branch before the other.
	// Never publish a truncated loop even if the command exited normally.
	f, err := os.Open(tmp)
	if err != nil {
		return meta, false
	}
	moov, fastStart := movieHeader(f, meta.Bytes)
	f.Close()
	mdia := box(box(moov, "trak"), "mdia")
	st := box(box(mdia, "minf"), "stbl")
	desc, sizes := box(st, "stsd"), box(st, "stsz")
	if !fastStart || frames == 0 || len(sizes) < 12 || be(sizes[8:]) != frames ||
		len(desc) < 44 || string(desc[12:16]) != "avc1" || be(desc[40:]) != panel.Side<<16|panel.Side {
		return meta, false
	}
	meta.SHA256 = cacheDigest(tmp, meta.Bytes)
	if meta.SHA256 == "" {
		return meta, false
	}
	manifest, err := os.CreateTemp(dir, ".building-*.tmp")
	if err != nil {
		return meta, false
	}
	defer os.Remove(manifest.Name())
	err = json.NewEncoder(manifest).Encode(meta)
	if closeErr := manifest.Close(); err != nil || closeErr != nil {
		return meta, false
	}
	if os.Rename(tmp, path) != nil {
		return meta, false
	}
	if os.Rename(manifest.Name(), path+".json") != nil {
		removeVideo(path)
		return meta, false
	}
	pruneVideos(dir, path, maxCacheBytes)
	return meta, true
}

// Use a single FFmpeg decoder for the first pass. The display branch is
// paced by the existing pipe, so building the MP4 cannot run ahead of playback.
func (d decoder) playVideo(ctx context.Context, m prefs.Media, bin string, info os.FileInfo, push func(Frame) bool) (CacheState, error) {
	path := videoCachePath(d.cacheDir, m, info)
	direct := func() (CacheState, error) {
		return CacheUnavailable, d.decodeFFmpeg(ctx, m, bin, true, info.Size(), func(f Frame) bool {
			f.Cache = CacheUnavailable
			return push(f)
		})
	}
	cached := func(meta videoMeta) error {
		clip := m
		clip.File, clip.Fit = path, 2
		return d.decodeFFmpeg(ctx, clip, bin, true, meta.Bytes, func(f Frame) bool {
			f.Cache, f.Skipped = CacheReady, meta.Skipped
			return push(f)
		})
	}
	playCached := func(meta videoMeta) (CacheState, error) {
		// A transient FFmpeg launch failure does not invalidate a verified file.
		if err := cached(meta); err != nil && ctx.Err() == nil {
			return direct()
		}
		return CacheReady, nil
	}
	if meta, ok := loadVideo(path); ok {
		return playCached(meta)
	}
	if os.MkdirAll(d.cacheDir, 0700) != nil {
		return direct()
	}
	tmp, err := os.CreateTemp(d.cacheDir, ".building-*.tmp")
	if err != nil {
		return direct()
	}
	name := tmp.Name()
	defer os.Remove(name)
	if tmp.Close() != nil {
		return direct()
	}
	input := ffmpegInput{bin: bin, video: true, accel: info.Size() > LoopBudget, saveTo: name}
	input.offset, _ = inspectMP4(m.File, 0)
	p := playback{push: push}
	period := time.Second / time.Duration(m.FPS())
	var loop loopCache
	if !m.Once && info.Size() <= LoopBudget {
		loop.remaining = LoopBudget
	}
	frames := 0
	emit := func(f Frame) bool {
		frames++
		loop.add(f.Image, period)
		f.Cache = CacheBuilding
		return p.show(ctx, f, period)
	}
	err = d.runFFmpeg(ctx, m, input, emit)
	if ctx.Err() != nil {
		return CacheOff, nil
	}
	if err != nil {
		// Unsupported encoders, denied cache writes and full disks must
		// never prevent playback of a file that decodes normally.
		_ = os.Remove(name)
		return direct()
	}
	meta, ok := publishVideo(name, path, m, input.offset, frames)
	state := CacheUnavailable
	if ok {
		state = CacheReady
	} else {
		_ = os.Remove(name)
	}
	if m.Once {
		return state, nil
	}
	if len(loop.frames) != 0 {
		p.push = func(f Frame) bool {
			f.Cache = state
			return push(f)
		}
		return state, loop.replay(ctx, &p, d.pool, input.offset)
	}
	if !ok {
		return direct()
	}
	return playCached(meta)
}
