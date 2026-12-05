package herdrservice

import (
	"context"
	"io/fs"
	"os/exec"
	"os/user"
	"strconv"
	"time"
)

type SocketStatus struct {
	Present  bool
	IsSocket bool
	Mode     fs.FileMode
	UID      int
	GID      int
}

type State struct {
	UnitInstalled bool
	UnitActive    bool
	GroupExists   bool
	GroupID       int
	SocketPath    string
	Socket        SocketStatus
	ClientSocket  SocketStatus
}

type Probe struct {
	Inspect Inspector
	Active  func(unit string) bool
	Group   func(name string) (int, bool)
}

func SystemProbe() Probe {
	return Probe{Inspect: SystemInspector, Active: systemdUnitActive, Group: lookupGroup}
}

func (p Probe) Read(fallbackSocket string) State {
	state := State{SocketPath: fallbackSocket, GroupID: -1}
	if _, err := p.Inspect(UnitPath); err == nil {
		state.UnitInstalled = true
		state.SocketPath = SocketPath
		state.UnitActive = p.Active(UnitName)
	}
	if gid, ok := p.Group(ViewersGroup); ok {
		state.GroupExists, state.GroupID = true, gid
	}
	state.Socket = p.socketStatus(state.SocketPath)
	if state.UnitInstalled {
		state.ClientSocket = p.socketStatus(ClientSocketPath)
	}
	return state
}

func (p Probe) socketStatus(path string) SocketStatus {
	status, err := p.Inspect(path)
	if err != nil {
		return SocketStatus{}
	}
	return SocketStatus{Present: true, IsSocket: status.Mode&fs.ModeSocket != 0, Mode: status.Mode, UID: status.UID, GID: status.GID}
}

func systemdUnitActive(unit string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", unit).Run() == nil // #nosec G204 -- fixed systemctl program with internally chosen unit names and no shell
}

func lookupGroup(name string) (int, bool) {
	group, err := user.LookupGroup(name)
	if err != nil {
		return 0, false
	}
	gid, err := strconv.Atoi(group.Gid)
	if err != nil {
		return 0, false
	}
	return gid, true
}
