package jobproxy

import (
	"context"
	"io"
	"net/netip"

	"github.com/example/app-runner/internal/previewhost"
)

type Engine interface {
	ImagePresent(ctx context.Context, image string) (bool, error)
	ImportImage(ctx context.Context, tag string, tar io.Reader, changes []string) error
	CreateNetwork(ctx context.Context, spec previewhost.NetworkSpec) error
	ListNetworks(ctx context.Context, labels map[string]string) ([]previewhost.NetworkSummary, error)
	NetworkInternal(ctx context.Context, name string) (bool, error)
	NetworkSubnets(ctx context.Context, name string) ([]netip.Prefix, error)
	RemoveNetwork(ctx context.Context, name string) error
	RunDetached(ctx context.Context, spec previewhost.ContainerSpec) error
	RunOnce(ctx context.Context, spec previewhost.ContainerSpec) (string, error)
	ConnectNetwork(ctx context.Context, network, container, alias string) error
	Running(ctx context.Context, container string) (bool, error)
	ContainerAddress(ctx context.Context, container, network string) (netip.Addr, error)
	Remove(ctx context.Context, objects previewhost.Objects) error
}

var _ Engine = previewhost.DockerCLI{}
