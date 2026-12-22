package main

import (
	"os"

	"tianjifeng/internal/app"
	"tianjifeng/internal/sensors"
	_ "tianjifeng/locales"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == sensors.KernelFlag {
		if len(os.Args) == 3 {
			sensors.RunKernelReader(os.Args[2])
		}
		return
	}
	app.Run()
}
