package winpath

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

func ProgramFile(relative string) string {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFilesX64, 0)
	if err != nil {
		return ""
	}
	return filepath.Join(root, relative)
}
