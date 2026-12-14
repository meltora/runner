package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/example/app-runner/internal/assistantbrowser"
)

type AssistantBrowserProbe func(context.Context, Options) (string, error)

func probeAssistantBrowser(ctx context.Context, opts Options) (string, error) {
	return assistantbrowser.Probe(ctx, assistantbrowser.ProbeConfig{
		ChromiumPath: opts.AssistantBrowserChromiumPath,
		ProfileRoot:  filepath.Join(opts.StateDir, assistantbrowser.ProfileRootName),
		TempRoot:     os.TempDir(),
	})
}

func assistantBrowserProbeOrDefault(probe AssistantBrowserProbe) AssistantBrowserProbe {
	if probe == nil {
		return probeAssistantBrowser
	}
	return probe
}

type RunnerServiceNamespaces func() (string, bool)

func assistantBrowserCheck(ctx context.Context, opts Options, probe AssistantBrowserProbe, namespaces RunnerServiceNamespaces) Check {
	if !opts.AssistantBrowserEnabled {
		return Check{Name: "assistant-browser", Status: Skip, Detail: "disabled: assistant_browser.enabled is not set"}
	}
	if namespaces != nil {
		if value, loaded := namespaces(); loaded && !runnerServiceAllowsBrowserSandbox(value) {
			return Check{Name: "assistant-browser", Status: Fail, Detail: "the meltora-runner service blocks the user, pid and net namespaces the Chromium sandbox needs (RestrictNamespaces), so the browser is not offered to the app; reinstall this runner version to update its unit, then restart it"}
		}
	}
	version, err := probe(ctx, opts)
	if err != nil {
		step := "unknown"
		var probeErr *assistantbrowser.ProbeError
		if errors.As(err, &probeErr) {
			step = probeErr.Step
		}
		return Check{Name: "assistant-browser", Status: Fail, Detail: "probe failed at step " + step + "; the browser is not offered to the app"}
	}
	return Check{Name: "assistant-browser", Status: OK, Detail: fmt.Sprintf("Chromium %s launched with the sandbox on; at most %d sessions at once; offered to the app", version, opts.AssistantBrowserMaxSessions)}
}
