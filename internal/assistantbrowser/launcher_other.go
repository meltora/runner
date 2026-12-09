//go:build !linux

package assistantbrowser

import (
	"os"

	"github.com/example/app-runner/internal/cdp"
)

func runnerControls(string, os.FileInfo) bool {
	return true
}

func LaunchChromium(LaunchSpec, func(cdp.Event)) (BrowserProcess, error) {
	return nil, ErrUnsupportedHost
}
