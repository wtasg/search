//go:build !react_ui

package cmd

import (
	"github.com/wtasg/search/internal/webui"
)

func registerOptionalUIs(_ *webui.Registry) {}
