package runner

import (
	"embed"
	"fmt"
	"runtime"
)

//go:embed assets/*
var assets embed.FS

var (
	runnerBin []byte
	gocoonBin []byte
)

func init() {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	target := runtime.GOOS + "-" + runtime.GOARCH
	runnerBin, _ = assets.ReadFile(fmt.Sprintf("assets/gocoon-runner-%s%s", target, ext))
	gocoonBin, _ = assets.ReadFile(fmt.Sprintf("assets/gocoon-%s%s", target, ext))
}
