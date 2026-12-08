package assistantbrowser

import (
	"context"
	"errors"

	"github.com/example/app-runner/internal/cdp"
)

var ErrUnsupportedHost = errors.New("assistant browser: host is not supported")

type BrowserProcess interface {
	Call(ctx context.Context, sessionID, method string, params, result any) error
	Exited() <-chan struct{}
	Kill()
}

type Launcher func(spec LaunchSpec, onEvent func(cdp.Event)) (BrowserProcess, error)
