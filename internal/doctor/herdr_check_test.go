package doctor

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/herdrservice"
)

func packagedHerdrState() herdrservice.State {
	return herdrservice.State{
		UnitInstalled: true, UnitActive: true, GroupExists: true, GroupID: 990, SocketPath: herdrservice.SocketPath,
		Socket:       herdrservice.SocketStatus{Present: true, IsSocket: true, Mode: fs.ModeSocket | 0o660, UID: 991, GID: 990},
		ClientSocket: herdrservice.SocketStatus{Present: true, IsSocket: true, Mode: fs.ModeSocket | 0o660, UID: 991, GID: 990},
	}
}

func reportedHerdrChecks(t *testing.T, supervisor string, state herdrservice.State) map[string]Check {
	t.Helper()
	return reportedHerdrChecksWith(t, Options{Supervisor: supervisor}, state)
}

func reportedHerdrChecksWith(t *testing.T, opts Options, state herdrservice.State) map[string]Check {
	t.Helper()
	deps := setupDependencies()
	deps.Herdr = func() herdrservice.State { return state }
	opts.ConfigurationLoaded, opts.Provider, opts.Isolation = true, "claude", "docker"
	report := RunWithDependencies(context.Background(), opts, deps)
	checks := map[string]Check{}
	for _, check := range report.Checks {
		if strings.HasPrefix(check.Name, "herdr-") {
			checks[check.Name] = check
		}
	}
	return checks
}

func TestHerdrChecksReportAHealthyPackagedService(t *testing.T) {
	checks := reportedHerdrChecks(t, "herdr", packagedHerdrState())
	for _, name := range []string{"herdr-service", "herdr-socket", "herdr-client-socket", "herdr-viewers-group"} {
		if checks[name].Status != OK {
			t.Fatalf("%s = %+v", name, checks[name])
		}
	}
	if client := checks["herdr-client-socket"].Detail; !strings.Contains(client, herdrservice.ClientSocketPath) || !strings.Contains(client, "0660") {
		t.Fatalf("client socket detail = %s", client)
	}
	socket := checks["herdr-socket"].Detail
	for _, text := range []string{herdrservice.SocketPath, "0660", "type into job terminals"} {
		if !strings.Contains(socket, text) {
			t.Fatalf("socket detail lacks %q: %s", text, socket)
		}
	}
}

func TestHerdrChecksAreHiddenWhenHerdrIsNotInUse(t *testing.T) {
	for _, supervisor := range []string{"auto", "direct", "tmux", ""} {
		if checks := reportedHerdrChecks(t, supervisor, herdrservice.State{SocketPath: "/home/x/.config/herdr/herdr.sock"}); len(checks) != 0 {
			t.Fatalf("%q: %v", supervisor, checks)
		}
	}
	deps := setupDependencies()
	report := RunWithDependencies(context.Background(), Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", Supervisor: "herdr"}, deps)
	for _, check := range report.Checks {
		if strings.HasPrefix(check.Name, "herdr-") {
			t.Fatalf("herdr check without a probe: %+v", check)
		}
	}
}

func TestHerdrChecksFindProblems(t *testing.T) {
	for name, test := range map[string]struct {
		supervisor string
		change     func(*herdrservice.State)
		check      string
		status     Status
		detail     string
	}{
		"service stopped":         {"herdr", func(s *herdrservice.State) { s.UnitActive = false }, "herdr-service", Fail, "journalctl -u meltora-runner-herdr.service"},
		"service stopped (auto)":  {"auto", func(s *herdrservice.State) { s.UnitActive = false }, "herdr-service", Warn, "journalctl"},
		"socket missing":          {"herdr", func(s *herdrservice.State) { s.Socket = herdrservice.SocketStatus{} }, "herdr-socket", Fail, "will not start"},
		"socket missing (auto)":   {"auto", func(s *herdrservice.State) { s.Socket = herdrservice.SocketStatus{} }, "herdr-socket", Warn, "falls back"},
		"not a socket":            {"herdr", func(s *herdrservice.State) { s.Socket.IsSocket = false; s.Socket.Mode = 0o660 }, "herdr-socket", Fail, "not a Unix socket"},
		"open to everyone":        {"herdr", func(s *herdrservice.State) { s.Socket.Mode = fs.ModeSocket | 0o777 }, "herdr-socket", Fail, "every user"},
		"owner only":              {"herdr", func(s *herdrservice.State) { s.Socket.Mode = fs.ModeSocket | 0o600 }, "herdr-socket", Fail, "viewers cannot attach"},
		"group read only":         {"auto", func(s *herdrservice.State) { s.Socket.Mode = fs.ModeSocket | 0o640 }, "herdr-socket", Fail, "viewers cannot attach"},
		"wrong group":             {"herdr", func(s *herdrservice.State) { s.Socket.GID = 991 }, "herdr-socket", Fail, herdrservice.ViewersGroup},
		"group gone, socket set":  {"herdr", func(s *herdrservice.State) { s.GroupExists, s.GroupID = false, -1 }, "herdr-socket", Fail, herdrservice.ViewersGroup},
		"group missing":           {"herdr", func(s *herdrservice.State) { s.GroupExists = false }, "herdr-viewers-group", Fail, herdrservice.ViewersGroup},
		"client socket missing":   {"herdr", func(s *herdrservice.State) { s.ClientSocket = herdrservice.SocketStatus{} }, "herdr-client-socket", Warn, "viewers cannot attach"},
		"client not a socket":     {"herdr", func(s *herdrservice.State) { s.ClientSocket.IsSocket = false; s.ClientSocket.Mode = 0o660 }, "herdr-client-socket", Fail, "not a Unix socket"},
		"client open to everyone": {"herdr", func(s *herdrservice.State) { s.ClientSocket.Mode = fs.ModeSocket | 0o666 }, "herdr-client-socket", Fail, "every user"},
		"client owner only":       {"auto", func(s *herdrservice.State) { s.ClientSocket.Mode = fs.ModeSocket | 0o600 }, "herdr-client-socket", Fail, "viewers cannot attach"},
		"client wrong group":      {"herdr", func(s *herdrservice.State) { s.ClientSocket.GID = 991 }, "herdr-client-socket", Fail, herdrservice.ViewersGroup},
		"client group gone":       {"herdr", func(s *herdrservice.State) { s.GroupExists, s.GroupID = false, -1 }, "herdr-client-socket", Fail, herdrservice.ViewersGroup},
		"manual herdr no unit": {"herdr", func(s *herdrservice.State) {
			s.UnitInstalled, s.UnitActive, s.GroupExists, s.SocketPath = false, false, false, "/home/x/.config/herdr/herdr.sock"
		}, "herdr-service", Skip, "not installed"},
	} {
		t.Run(name, func(t *testing.T) {
			state := packagedHerdrState()
			test.change(&state)
			check := reportedHerdrChecks(t, test.supervisor, state)[test.check]
			if check.Status != test.status || !strings.Contains(check.Detail, test.detail) {
				t.Fatalf("%s = %+v", test.check, check)
			}
		})
	}
}

func TestHerdrChecksWarnWhenAnAPIKeyRunnerWouldUseHerdr(t *testing.T) {
	manual := herdrservice.State{SocketPath: "/home/x/.config/herdr/herdr.sock", GroupID: -1, Socket: herdrservice.SocketStatus{Present: true, IsSocket: true, Mode: fs.ModeSocket | 0o600}}
	for name, test := range map[string]struct {
		supervisor string
		state      herdrservice.State
		warned     bool
	}{
		"explicit herdr":                        {"herdr", packagedHerdrState(), true},
		"auto with the service":                 {"auto", packagedHerdrState(), true},
		"empty with the service":                {"", packagedHerdrState(), true},
		"auto with a manual herdr":              {"", manual, true},
		"auto without a socket":                 {"", herdrservice.State{UnitInstalled: true, GroupExists: true, GroupID: 990, SocketPath: herdrservice.SocketPath}, false},
		"auto with a file that is not a socket": {"auto", herdrservice.State{SocketPath: "/home/x/.config/herdr/herdr.sock", GroupID: -1, Socket: herdrservice.SocketStatus{Present: true, Mode: 0o600}}, false},
		"direct":                                {"direct", packagedHerdrState(), false},
		"tmux":                                  {"tmux", packagedHerdrState(), false},
	} {
		t.Run(name, func(t *testing.T) {
			check, ok := reportedHerdrChecksWith(t, Options{Supervisor: test.supervisor, ProviderAPIKeys: true}, test.state)["herdr-api-key"]
			if ok != test.warned {
				t.Fatalf("warned = %v: %+v", ok, check)
			}
			if ok && (check.Status != Warn || !strings.Contains(check.Detail, "--supervisor direct") || !strings.Contains(check.Detail, "--remove-herdr")) {
				t.Fatalf("check = %+v", check)
			}
		})
	}
	if _, ok := reportedHerdrChecks(t, "herdr", packagedHerdrState())["herdr-api-key"]; ok {
		t.Fatal("warned without an API key")
	}
}

func TestHerdrChecksWithoutTheUnitSkipTheGroupAndCheckTheConfiguredSocket(t *testing.T) {
	state := herdrservice.State{SocketPath: "/home/x/.config/herdr/herdr.sock", Socket: herdrservice.SocketStatus{Present: true, IsSocket: true, Mode: fs.ModeSocket | 0o600}}
	checks := reportedHerdrChecks(t, "herdr", state)
	for _, name := range []string{"herdr-viewers-group", "herdr-client-socket"} {
		if _, ok := checks[name]; ok {
			t.Fatalf("%s without the packaged unit: %v", name, checks)
		}
	}
	if checks["herdr-socket"].Status != OK || !strings.Contains(checks["herdr-socket"].Detail, "/home/x/.config/herdr/herdr.sock") {
		t.Fatalf("socket = %+v", checks["herdr-socket"])
	}
}
