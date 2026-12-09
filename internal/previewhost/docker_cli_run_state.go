package previewhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const stopGraceSeconds = 10

var ErrContainerMissing = errors.New("container does not exist")

type ContainerState struct {
	ID      string
	Labels  map[string]string
	Running bool
}

func (cli DockerCLI) InspectContainer(ctx context.Context, name string) (ContainerState, error) {
	if !dockerObjectNamePattern.MatchString(name) {
		return ContainerState{}, errors.New("container inspect requires a valid container name")
	}
	output, err := cli.run(ctx, "container", "inspect", "--format",
		`[{{json .Id}},{{json .Config.Labels}},{{json .State.Running}}]`, name)
	if err != nil {
		if ctx.Err() == nil && dockerOnlySoft(output, containerMissing(name)) {
			return ContainerState{}, ErrContainerMissing
		}
		return ContainerState{}, fmt.Errorf("inspect container: %w", err)
	}
	return parseContainerState(output)
}

func parseContainerState(output string) (ContainerState, error) {
	var fields []json.RawMessage
	if err := decodeInspectField(strings.TrimSpace(output), &fields); err != nil || len(fields) != 3 {
		return ContainerState{}, errors.New("docker returned an invalid container inspection")
	}
	var state ContainerState
	if err := decodeInspectField(string(fields[0]), &state.ID); err != nil || !dockerContainerIDPattern.MatchString(state.ID) {
		return ContainerState{}, errors.New("docker returned an invalid container identifier")
	}
	if err := decodeInspectField(string(fields[1]), &state.Labels); err != nil {
		return ContainerState{}, errors.New("docker returned invalid container labels")
	}
	if err := decodeInspectField(string(fields[2]), &state.Running); err != nil {
		return ContainerState{}, errors.New("docker returned an invalid container run state")
	}
	return state, nil
}

func decodeInspectField(field string, target any) error {
	decoder := json.NewDecoder(bytes.NewReader([]byte(field)))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("docker inspect field has trailing data")
	}
	return nil
}

func (cli DockerCLI) StopContainer(ctx context.Context, id string) error {
	if !dockerContainerIDPattern.MatchString(id) {
		return errors.New("container stop requires a container identifier")
	}
	if _, err := cli.run(ctx, "stop", "--time", strconv.Itoa(stopGraceSeconds), id); err != nil {
		return fmt.Errorf("stop container: %w", err)
	}
	return nil
}

func (cli DockerCLI) StartContainer(ctx context.Context, id string) error {
	if !dockerContainerIDPattern.MatchString(id) {
		return errors.New("container start requires a container identifier")
	}
	if _, err := cli.run(ctx, "start", id); err != nil {
		return fmt.Errorf("start container: %w", err)
	}
	return nil
}
