package previewhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

func (cli DockerCLI) NetworkInternal(ctx context.Context, name string) (bool, error) {
	if !dockerObjectNamePattern.MatchString(name) {
		return false, errors.New("network inspection requires a valid network name")
	}
	output, err := cli.run(ctx, "network", "inspect", "--format", "{{json .Internal}}", name)
	if err != nil {
		return false, fmt.Errorf("inspect network: %w: %s", err, strings.TrimSpace(output))
	}
	var internal bool
	if json.Unmarshal([]byte(strings.TrimSpace(output)), &internal) != nil {
		return false, errors.New("docker returned an invalid network inspection")
	}
	return internal, nil
}

func (cli DockerCLI) ContainerAddress(ctx context.Context, container, network string) (netip.Addr, error) {
	if !dockerObjectNamePattern.MatchString(container) || !dockerObjectNamePattern.MatchString(network) {
		return netip.Addr{}, errors.New("container address requires valid container and network names")
	}
	format := `{{json (index .NetworkSettings.Networks "` + network + `").IPAddress}}`
	output, err := cli.run(ctx, "container", "inspect", "--format", format, container)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("inspect container address: %w: %s", err, strings.TrimSpace(output))
	}
	var text string
	if json.Unmarshal([]byte(strings.TrimSpace(output)), &text) != nil {
		return netip.Addr{}, errors.New("docker returned an invalid container address")
	}
	address, err := netip.ParseAddr(text)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("container %s has no address on network %s", container, network)
	}
	return address.Unmap(), nil
}
