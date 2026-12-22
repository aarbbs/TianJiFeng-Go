// Command icon regenerates the MyGo app icon from the tray artwork.
package main

import (
	"log"
	"os"

	"tianjifeng/internal/brand"
)

func main() {
	if err := os.MkdirAll("resources", 0755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("resources/icon.png", brand.PNG(512), 0644); err != nil {
		log.Fatal(err)
	}
}
