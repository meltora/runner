package capability

import (
	"context"
	"runtime"
	"slices"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func TestAssistantBrowserFieldsFollowTheReadinessGate(t *testing.T) {
	cases := []struct {
		name        string
		maxSessions int
		goos        string
		want        int
	}{
		{name: "not ready", maxSessions: 0, goos: "linux"},
		{name: "ready with one session", maxSessions: 1, goos: "linux", want: 1},
		{name: "ready with four sessions", maxSessions: 4, goos: "linux", want: 4},
		{name: "above the protocol maximum", maxSessions: 5, goos: "linux"},
		{name: "negative", maxSessions: -1, goos: "linux"},
		{name: "darwin", maxSessions: 1, goos: "darwin"},
		{name: "windows", maxSessions: 1, goos: "windows"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := v1.CapabilityManifest{}
			withAssistantBrowser(&m, tc.maxSessions, tc.goos)
			if tc.want == 0 {
				if m.AssistantBrowserTransportVersion != 0 || m.AssistantBrowserEngines != nil || m.AssistantBrowserMaxSessions != 0 {
					t.Fatalf("advertised %+v", m)
				}
				return
			}
			if m.AssistantBrowserTransportVersion != v1.AssistantBrowserTransportVersion || !slices.Equal(m.AssistantBrowserEngines, []string{v1.AssistantBrowserEngineChromium}) || m.AssistantBrowserMaxSessions != tc.want {
				t.Fatalf("manifest %+v", m)
			}
			if err := v1.ValidateAssistantBrowserCapability(m); err != nil {
				t.Fatalf("validate: %v", err)
			}
		})
	}
}

func TestCollectAdvertisesTheAssistantBrowserOnlyWhenReady(t *testing.T) {
	d := fakeDetector()
	off := d.Collect(context.Background())
	if off.AssistantBrowserTransportVersion != 0 || off.AssistantBrowserEngines != nil || off.AssistantBrowserMaxSessions != 0 {
		t.Fatalf("advertised by default: %+v", off)
	}
	d.AssistantBrowserMaxSessions = 2
	on := d.Collect(context.Background())
	if runtime.GOOS != "linux" {
		if on.AssistantBrowserMaxSessions != 0 {
			t.Fatalf("advertised off linux: %+v", on)
		}
		return
	}
	if on.AssistantBrowserTransportVersion != 1 || on.AssistantBrowserMaxSessions != 2 || !slices.Equal(on.AssistantBrowserEngines, []string{"chromium"}) {
		t.Fatalf("manifest %+v", on)
	}
}
