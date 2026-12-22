//go:build previewcheck

package app

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

// Desktop smoke test. Built separately and exits on its own.
func init() {
	previewCheck = true
	mygo.App.WhenReady(func() {
		go func() {
			for range 5 {
				time.Sleep(5 * time.Second)
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				fmt.Fprintf(os.Stderr, "Heap %.1f MiB, runtime %.1f MiB, GC %d\n", float64(m.HeapAlloc)/1048576, float64(m.Sys-m.HeapReleased)/1048576, m.NumGC)
			}
			mygo.App.Quit()
		}()
	})
}
