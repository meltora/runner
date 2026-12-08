//go:build !linux

package assistantbrowser

import "github.com/example/app-runner/internal/cdp"

func runnerCanWrite(string) bool {
	return true
}

func LaunchChromium(LaunchSpec, func(cdp.Event)) (BrowserProcess, error) {
	return nil, ErrUnsupportedHost
}
