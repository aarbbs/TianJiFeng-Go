package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const logLimit = 256 * 1024

type eventLog struct{ dir, lastDate string }

func logDirectory() string {
	root, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "TianJiFeng-Go", "logs")
}

// Keep today plus two prior calendar dates. Only our dated log names are
// eligible for deletion. Never log media paths, raw replies or device IDs.
func (l *eventLog) record(t time.Time, event string) {
	if l.dir == "" {
		return
	}
	today := t.Format(time.DateOnly)
	if today != l.lastDate {
		if os.MkdirAll(l.dir, 0700) != nil {
			return
		}
		files, err := os.ReadDir(l.dir)
		if err != nil {
			return
		}
		cutoff := t.AddDate(0, 0, -2).Format(time.DateOnly)
		for _, file := range files {
			name := file.Name()
			if !file.Type().IsRegular() || !strings.HasPrefix(name, "events-") || !strings.HasSuffix(name, ".log") {
				continue
			}
			day := strings.TrimSuffix(strings.TrimPrefix(name, "events-"), ".log")
			if _, err := time.Parse(time.DateOnly, day); err == nil && (day < cutoff || day > today) {
				os.Remove(filepath.Join(l.dir, name))
			}
		}
		l.lastDate = today
	}
	if event == "" {
		return
	}
	line := fmt.Sprintf("%s  %s\n", t.Format(time.TimeOnly), event)
	f, err := os.OpenFile(filepath.Join(l.dir, "events-"+today+".log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err == nil && info.Mode().IsRegular() && info.Size()+int64(len(line)) <= logLimit {
		f.WriteString(line)
	}
}
