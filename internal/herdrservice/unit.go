package herdrservice

import (
	_ "embed"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

const (
	UnitName         = "meltora-runner-herdr.service"
	UnitPath         = "/etc/systemd/system/" + UnitName
	DropInDir        = "/etc/systemd/system/meltora-runner.service.d"
	DropInPath       = DropInDir + "/herdr.conf"
	SocketDir        = "/run/meltora-runner-herdr"
	SocketPath       = SocketDir + "/herdr.sock"
	ClientSocketPath = SocketDir + "/herdr-client.sock"
	ConfigPath       = "/etc/meltora-runner-herdr.toml"
	ViewersGroup     = "meltora-runner-viewers"
)

//go:embed meltora-runner-herdr.service
var unitTemplate string

//go:embed herdr.conf
var dropInTemplate string

//go:embed herdr.toml
var configTemplate string

func Config() string {
	return configTemplate
}

var safeBinaryPath = regexp.MustCompile(`^/[A-Za-z0-9._/+-]+$`)

func Unit(binary string, uid int) (string, error) {
	if err := validateBinaryPath(binary); err != nil {
		return "", err
	}
	if uid <= 0 {
		return "", fmt.Errorf("the runner user id %d is not a service account", uid)
	}
	rendered := strings.ReplaceAll(unitTemplate, "{{HERDR_BINARY}}", binary)
	return strings.ReplaceAll(rendered, "{{RUNNER_UID}}", strconv.Itoa(uid)), nil
}

func DropIn() string {
	return dropInTemplate
}

func validateBinaryPath(binary string) error {
	if !path.IsAbs(binary) {
		return fmt.Errorf("the herdr path %q is not absolute", binary)
	}
	if !safeBinaryPath.MatchString(binary) {
		return fmt.Errorf("the herdr path %q has characters a systemd unit cannot hold safely; use a path with letters, digits, '.', '_', '+', '-' and '/'", binary)
	}
	if path.Clean(binary) != binary || binary == "/" {
		return fmt.Errorf("the herdr path %q is not a clean file path", binary)
	}
	return nil
}
