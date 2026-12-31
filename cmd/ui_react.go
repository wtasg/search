//go:build react_ui

package cmd

import (
	"embed"
	"io/fs"

	"github.com/wtasg/search/internal/webui"
)

//go:embed all:react_dist
var reactWebAssets embed.FS

type reactUIProvider struct{}

func (reactUIProvider) Name() string { return "react" }

func (reactUIProvider) FS() (fs.FS, error) {
	return fs.Sub(reactWebAssets, "react_dist")
}

func registerOptionalUIs(reg *webui.Registry) {
	reg.Register(reactUIProvider{})
}
