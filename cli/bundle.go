//go:build workbundle

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:dist/skills/work all:dist/skills/tutor
var bundle embed.FS

func init() {
	workFiles, _ = fs.Sub(bundle, "dist/skills/work")
	tutorFiles, _ = fs.Sub(bundle, "dist/skills/tutor")
}
