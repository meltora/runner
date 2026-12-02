package previewhost

import (
	"context"
	"net/netip"
	"slices"
	"testing"
)

func TestDockerCLINetworkInternal(t *testing.T) {
	log := installFakeDocker(t, `case "$*" in
*jobs-internal*) echo true ;;
*) echo false ;;
esac`)
	cli := DockerCLI{TempDir: privateDir(t)}
	internal, err := cli.NetworkInternal(context.Background(), "proxy-jobs-internal")
	if err != nil || !internal {
		t.Fatalf("internal = %v err = %v", internal, err)
	}
	edge, err := cli.NetworkInternal(context.Background(), "proxy-edge")
	if err != nil || edge {
		t.Fatalf("edge internal = %v err = %v", edge, err)
	}
	if calls := readCalls(t, log); !slices.Equal(calls, []string{
		"network inspect --format {{json .Internal}} proxy-jobs-internal", "network inspect --format {{json .Internal}} proxy-edge",
	}) {
		t.Fatalf("calls = %v", calls)
	}
	if _, err := cli.NetworkInternal(context.Background(), "bad name"); err == nil {
		t.Fatal("invalid network name accepted")
	}
}

func TestDockerCLIContainerAddress(t *testing.T) {
	log := installFakeDocker(t, `case "$*" in
*proxy-jobs*) echo '"10.9.0.2"' ;;
*) echo '""' ;;
esac`)
	cli := DockerCLI{TempDir: privateDir(t)}
	address, err := cli.ContainerAddress(context.Background(), "proxy", "proxy-jobs")
	if err != nil || address != netip.MustParseAddr("10.9.0.2") {
		t.Fatalf("address = %v err = %v", address, err)
	}
	if calls := readCalls(t, log); calls[0] != `container inspect --format {{json (index .NetworkSettings.Networks "proxy-jobs").IPAddress}} proxy` {
		t.Fatalf("calls = %v", calls)
	}
	if _, err := cli.ContainerAddress(context.Background(), "proxy", "other"); err == nil {
		t.Fatal("empty address accepted")
	}
}
