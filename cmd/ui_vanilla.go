package cmd

import (
	"embed"
	"io/fs"
)

//go:embed all:web
var webAssets embed.FS

type vanillaUIProvider struct{}

func (vanillaUIProvider) Name() string { return "vanilla" }

func (vanillaUIProvider) FS() (fs.FS, error) {
	return fs.Sub(webAssets, "web")
}
