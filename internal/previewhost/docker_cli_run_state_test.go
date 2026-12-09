package previewhost

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
)

var testContainerID = strings.Repeat("c", 64)

func TestDockerCLIInspectContainer(t *testing.T) {
	log := installFakeDocker(t, `case "$*" in
*missing*) echo "Error response from daemon: No such container: our-preview-missing" >&2; exit 1 ;;
*broken*) echo "Cannot connect to the Docker daemon" >&2; exit 1 ;;
*badid*) printf '["not-an-id",{},false]\n' ;;
*garbled*) printf '["`+testContainerID+`",{},"yes"]\n' ;;
*) printf '["`+testContainerID+`",{"com.ourplatform.preview-host":"runner-1","com.ourplatform.preview-id":"preview-1"},true]\n' ;;
esac`)
	cli := DockerCLI{TempDir: privateDir(t)}
	state, err := cli.InspectContainer(context.Background(), "our-preview-0123456789ab-app")
	if err != nil {
		t.Fatal(err)
	}
	if state.ID != testContainerID || !state.Running || !maps.Equal(state.Labels, PreviewLabels(testRunnerID, testPreviewID)) {
		t.Fatalf("state = %+v", state)
	}
	if calls := readCalls(t, log); calls[0] !=
		"container inspect --format [{{json .Id}},{{json .Config.Labels}},{{json .State.Running}}] our-preview-0123456789ab-app" {
		t.Fatalf("calls = %v", calls)
	}
	if _, err := cli.InspectContainer(context.Background(), "our-preview-missing"); !errors.Is(err, ErrContainerMissing) {
		t.Fatalf("missing container err = %v", err)
	}
	if _, err := cli.InspectContainer(context.Background(), "our-preview-broken"); err == nil || errors.Is(err, ErrContainerMissing) {
		t.Fatalf("docker failure err = %v", err)
	}
	if _, err := cli.InspectContainer(context.Background(), "our-preview-badid"); err == nil {
		t.Fatal("invalid container id accepted")
	}
	if _, err := cli.InspectContainer(context.Background(), "our-preview-garbled"); err == nil {
		t.Fatal("invalid container run state accepted")
	}
	if _, err := cli.InspectContainer(context.Background(), "bad name"); err == nil {
		t.Fatal("invalid container name accepted")
	}
}

func TestDockerCLIStopAndStartUseOnlyTheContainerID(t *testing.T) {
	log := installFakeDocker(t, `case "$*" in
*`+strings.Repeat("d", 64)+`*) echo "Cannot connect to the Docker daemon" >&2; exit 1 ;;
esac`)
	cli := DockerCLI{TempDir: privateDir(t)}
	if err := cli.StopContainer(context.Background(), testContainerID); err != nil {
		t.Fatal(err)
	}
	if err := cli.StartContainer(context.Background(), testContainerID); err != nil {
		t.Fatal(err)
	}
	if calls := readCalls(t, log); !slices.Equal(calls, []string{
		"stop --time 10 " + testContainerID, "start " + testContainerID,
	}) {
		t.Fatalf("calls = %v", calls)
	}
	failing := strings.Repeat("d", 64)
	if err := cli.StopContainer(context.Background(), failing); err == nil {
		t.Fatal("failed stop reported success")
	}
	if err := cli.StartContainer(context.Background(), failing); err == nil {
		t.Fatal("failed start reported success")
	}
	for _, bad := range []string{"", "our-preview-0123456789ab-app", "--all", strings.Repeat("c", 63) + "Z"} {
		if cli.StopContainer(context.Background(), bad) == nil || cli.StartContainer(context.Background(), bad) == nil {
			t.Fatalf("container reference %q accepted", bad)
		}
	}
	if calls := readCalls(t, log); len(calls) != 4 {
		t.Fatalf("invalid references reached docker: %v", calls)
	}
}
