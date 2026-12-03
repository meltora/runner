package doctor

import (
	"fmt"

	"github.com/example/app-runner/internal/herdrservice"
	"github.com/example/app-runner/internal/supervisor"
)

func systemHerdrState() herdrservice.State {
	return herdrservice.SystemProbe().Read(supervisor.NewHerdr("").SocketPath)
}

func herdrChecks(opts Options, deps Dependencies) []Check {
	if deps.Herdr == nil {
		return nil
	}
	state := deps.Herdr()
	required := opts.Supervisor == "herdr"
	var checks []Check
	if state.UnitInstalled || required {
		checks = append(checks, herdrServiceCheck(state, required), herdrSocketCheck(state, required))
	}
	if state.UnitInstalled {
		checks = append(checks, herdrClientSocketCheck(state), herdrGroupCheck(state))
	}
	if opts.ProviderAPIKeys && resolvesToHerdr(opts.Supervisor, state) {
		checks = append(checks, Check{Name: "herdr-api-key", Status: Warn, Detail: "this runner uses a provider API key, but its supervisor resolves to herdr, so jobs that need the key fail; run sudo meltora-runner configure --supervisor direct, or remove herdr with sudo meltora-runner configure --remove-herdr"})
	}
	return checks
}

func resolvesToHerdr(supervisor string, state herdrservice.State) bool {
	switch supervisor {
	case "herdr":
		return true
	case "", "auto":
		return state.Socket.Present && state.Socket.IsSocket
	}
	return false
}

func herdrServiceCheck(state herdrservice.State, required bool) Check {
	check := Check{Name: "herdr-service"}
	switch {
	case !state.UnitInstalled:
		check.Status, check.Detail = Skip, fmt.Sprintf("%s is not installed; the runner uses the herdr server at %s", herdrservice.UnitName, state.SocketPath)
	case state.UnitActive:
		check.Status, check.Detail = OK, herdrservice.UnitName+" is running"
	default:
		check.Status = Warn
		if required {
			check.Status = Fail
		}
		check.Detail = fmt.Sprintf("%s is not running; see: sudo journalctl -u %s -n 50", herdrservice.UnitName, herdrservice.UnitName)
	}
	return check
}

func herdrSocketCheck(state herdrservice.State, required bool) Check {
	check := Check{Name: "herdr-socket"}
	socket := state.Socket
	switch {
	case !socket.Present && required:
		check.Status, check.Detail = Fail, fmt.Sprintf("no herdr socket at %s; the runner will not start with supervisor: herdr", state.SocketPath)
	case !socket.Present:
		check.Status, check.Detail = Warn, fmt.Sprintf("no herdr socket at %s; the runner falls back to tmux or direct", state.SocketPath)
	default:
		check.Status, check.Detail = socketAccessCheck(state, state.SocketPath, socket)
	}
	return check
}

func herdrClientSocketCheck(state herdrservice.State) Check {
	check := Check{Name: "herdr-client-socket"}
	if !state.ClientSocket.Present {
		check.Status, check.Detail = Warn, fmt.Sprintf("no herdr client socket at %s, so viewers cannot attach; restart %s", herdrservice.ClientSocketPath, herdrservice.UnitName)
		return check
	}
	check.Status, check.Detail = socketAccessCheck(state, herdrservice.ClientSocketPath, state.ClientSocket)
	return check
}

func socketAccessCheck(state herdrservice.State, path string, socket herdrservice.SocketStatus) (Status, string) {
	switch {
	case !socket.IsSocket:
		return Fail, fmt.Sprintf("%s is not a Unix socket", path)
	case socket.Mode.Perm()&0o007 != 0:
		return Fail, fmt.Sprintf("%s has mode %04o, so every user on this computer can type into job terminals; restart %s", path, socket.Mode.Perm(), herdrservice.UnitName)
	case state.UnitInstalled && socket.Mode.Perm()&0o060 != 0o060:
		return Fail, fmt.Sprintf("%s has mode %04o, so viewers cannot attach; restart %s, which opens the socket to the %s group", path, socket.Mode.Perm(), herdrservice.UnitName, herdrservice.ViewersGroup)
	case state.UnitInstalled && (!state.GroupExists || socket.GID != state.GroupID):
		return Fail, fmt.Sprintf("%s belongs to group gid %d, not to the %s group, so viewers cannot attach; restart %s", path, socket.GID, herdrservice.ViewersGroup, herdrservice.UnitName)
	}
	return OK, fmt.Sprintf("%s, mode %04o, owner uid %d, group gid %d; whoever can open it can type into job terminals, the same as running commands as the runner user", path, socket.Mode.Perm(), socket.UID, socket.GID)
}

func herdrGroupCheck(state herdrservice.State) Check {
	if !state.GroupExists {
		return Check{Name: "herdr-viewers-group", Status: Fail, Detail: fmt.Sprintf("the %s group is missing, so %s cannot start; run sudo meltora-runner configure --remove-herdr, then sudo meltora-runner configure", herdrservice.ViewersGroup, herdrservice.UnitName)}
	}
	return Check{Name: "herdr-viewers-group", Status: OK, Detail: fmt.Sprintf("the %s group exists; add a person with sudo usermod -aG %s <user>", herdrservice.ViewersGroup, herdrservice.ViewersGroup)}
}
