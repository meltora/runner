package herdrservice

import (
	"io/fs"
	"testing"
)

func TestProbeUsesThePackagedSocketOnceTheUnitIsInstalled(t *testing.T) {
	probe := Probe{
		Inspect: fakeInspector(map[string]FileStatus{
			UnitPath:         {Mode: 0o644},
			SocketPath:       {Mode: fs.ModeSocket | 0o660, UID: 991, GID: 990},
			ClientSocketPath: {Mode: fs.ModeSocket | 0o600, UID: 991, GID: 990},
		}),
		Active: func(unit string) bool { return unit == UnitName },
		Group: func(name string) (int, bool) {
			if name == ViewersGroup {
				return 990, true
			}
			return 0, false
		},
	}
	state := probe.Read("/home/runner/.config/herdr/herdr.sock")
	want := State{UnitInstalled: true, UnitActive: true, GroupExists: true, GroupID: 990, SocketPath: SocketPath, Socket: SocketStatus{Present: true, IsSocket: true, Mode: fs.ModeSocket | 0o660, UID: 991, GID: 990}, ClientSocket: SocketStatus{Present: true, IsSocket: true, Mode: fs.ModeSocket | 0o600, UID: 991, GID: 990}}
	if state != want {
		t.Fatalf("state = %+v", state)
	}
}

func TestProbeFallsBackToTheConfiguredSocketWithoutTheUnit(t *testing.T) {
	probe := Probe{
		Inspect: fakeInspector(map[string]FileStatus{"/tmp/h.sock": {Mode: 0o600}, "/tmp/h-client.sock": {Mode: fs.ModeSocket | 0o600}, ClientSocketPath: {Mode: fs.ModeSocket | 0o600}}),
		Active:  func(string) bool { t.Fatal("asked whether an uninstalled unit is active"); return false },
		Group:   func(string) (int, bool) { return 0, false },
	}
	state := probe.Read("/tmp/h.sock")
	want := State{SocketPath: "/tmp/h.sock", GroupID: -1, Socket: SocketStatus{Present: true, Mode: 0o600}}
	if state != want {
		t.Fatalf("state = %+v", state)
	}
	state = probe.Read("/tmp/missing.sock")
	if state.Socket.Present || state.SocketPath != "/tmp/missing.sock" {
		t.Fatalf("state = %+v", state)
	}
}
