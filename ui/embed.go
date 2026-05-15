package ui

import (
	"embed"
	"io/fs"
	"log"
)

//go:embed html
var embeddedFiles embed.FS

var Files = mustSubFS(embeddedFiles, "html")

func mustSubFS(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		log.Fatalf("create UI filesystem: %s", err)
	}
	return sub
}
