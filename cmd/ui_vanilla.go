package cmd

import (
	"embed"
	"io/fs"

	"github.com/wtasg/search/internal/webui"
)

//go:embed all:web
var webAssets embed.FS

type vanillaUIProvider struct{}

func (vanillaUIProvider) Name() string { return webui.DefaultUIName }

func (vanillaUIProvider) FS() (fs.FS, error) {
	return fs.Sub(webAssets, "web")
}
