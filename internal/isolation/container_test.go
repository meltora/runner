package isolation

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContainerNameIsOpaqueAndStable(t *testing.T) {
	first := ContainerName("runner-1", "attempt-1")
	second := ContainerName("runner-1", "attempt-1")
	if first != second || len(first) != len("our-runner-")+24 {
		t.Fatalf("container name = %q, second = %q", first, second)
	}
	if first == ContainerName("runner-1", "attempt-2") {
		t.Fatal("different attempts received the same container name")
	}
}

func installFakeDocker(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "docker")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nset -eu\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestContainerCleanupValidatesDockerOutput(t *testing.T) {
	installFakeDocker(t, `
if [ "$1" = ps ]; then
  echo 0123456789abcdef0123456789abcdef
  exit 0
fi
if [ "$1" = rm ]; then exit 0; fi
exit 1`)
	if err := RemoveRunnerContainers(context.Background(), "runner-1"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveJobContainer(context.Background(), "runner-1", "attempt-1"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveRunnerContainers(context.Background(), ""); err == nil {
		t.Fatal("empty runner ID accepted")
	}

	installFakeDocker(t, `if [ "$1" = ps ]; then echo not-a-container-id; exit 0; fi; exit 0`)
	if err := RemoveRunnerContainers(context.Background(), "runner-1"); err == nil {
		t.Fatal("invalid Docker container ID accepted")
	}
}

const (
	attemptOneContainer   = "1111111111111111111111111111111111111111111111111111111111111111"
	attemptOneTask        = "2222222222222222222222222222222222222222222222222222222222222222"
	attemptTwoContainer   = "3333333333333333333333333333333333333333333333333333333333333333"
	unlabelledContainer   = "4444444444444444444444444444444444444444444444444444444444444444"
	lookalikeContainer    = "5555555555555555555555555555555555555555555555555555555555555555"
	attemptContainerListy = attemptOneContainer + "\tattempt-1\n" +
		attemptOneTask + "\tattempt-1-task-0123abcd\n" +
		attemptTwoContainer + "\tattempt-2\n" +
		unlabelledContainer + "\t\n" +
		lookalikeContainer + "\tattempt-10\n"
)

func TestAttemptContainerSelection(t *testing.T) {
	got, err := selectContainers(attemptContainerListy, attemptOwns("attempt-1"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != attemptOneContainer+","+attemptOneTask {
		t.Fatalf("attempt-1 containers = %v", got)
	}
	for _, bad := range []string{"not-hex\tattempt-1\n", "0123\tattempt-1\n", attemptOneContainer + "\n"} {
		if _, err := selectContainers(bad, attemptOwns("attempt-1")); err == nil {
			t.Fatalf("invalid docker listing %q accepted", bad)
		}
	}
}

func TestAttemptContainerCleanupRemovesOnlyThatAttempt(t *testing.T) {
	removed := filepath.Join(t.TempDir(), "removed")
	installFakeDocker(t, `
FAKE_DOCKER_REMOVED='`+removed+`'
if [ "$1" = ps ]; then
  printf '`+strings.ReplaceAll(attemptContainerListy, "\t", `\t`)+`'
  exit 0
fi
if [ "$1" = rm ]; then shift 2; echo "$@" >> "$FAKE_DOCKER_REMOVED"; exit 0; fi
exit 1`)
	if err := RemoveAttemptContainers(context.Background(), "runner-1", "attempt-1"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(removed)
	if err != nil {
		t.Fatal(err)
	}
	want := attemptOneContainer + " " + attemptOneTask + "\n"
	if string(raw) != want {
		t.Fatalf("removed = %q, want %q", raw, want)
	}
	if err := RemoveAttemptContainers(context.Background(), "runner-1", ""); err == nil {
		t.Fatal("empty attempt accepted")
	}
	if err := RemoveAttemptContainers(context.Background(), "", "attempt-1"); err == nil {
		t.Fatal("empty runner accepted")
	}
}

func TestContainerPIDReadsTheRunningProcess(t *testing.T) {
	installFakeDocker(t, `
if [ "$1" = inspect ] && [ "$4" = our-runner-live ]; then echo 4242; exit 0; fi
if [ "$1" = inspect ] && [ "$4" = our-runner-stopped ]; then echo 0; exit 0; fi
exit 1`)
	if pid, err := ContainerPID(context.Background(), "our-runner-live"); err != nil || pid != 4242 {
		t.Fatalf("ContainerPID = %d, %v", pid, err)
	}
	for _, name := range []string{"our-runner-stopped", "our-runner-missing", "", "-f", "a b"} {
		if _, err := ContainerPID(context.Background(), name); err == nil {
			t.Fatalf("ContainerPID(%q) succeeded", name)
		}
	}
}

func TestRestrictedNetworkLabels(t *testing.T) {
	const networkID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	installFakeDocker(t, `echo '{"Id":"`+networkID+`","Name":"runner-egress","Driver":"bridge","Scope":"local","Internal":false,"Attachable":false,"Ingress":false,"Labels":{"com.ourplatform.egress-enforced":"true","com.ourplatform.egress-policy":"policy-v1"}}'`)
	attestation, err := AttestDockerNetwork(context.Background(), "runner-egress", "policy-v1")
	if err != nil {
		t.Fatal(err)
	}
	if attestation.ID != networkID || attestation.Name != "runner-egress" || attestation.PolicyID != "policy-v1" {
		t.Fatalf("attestation = %+v", attestation)
	}
	if err := VerifyDockerNetworkAttestation(context.Background(), attestation); err != nil {
		t.Fatal(err)
	}
	if err := VerifyDockerNetwork(context.Background(), "", "policy-v1"); err == nil {
		t.Fatal("empty network accepted")
	}
	if err := VerifyDockerNetwork(context.Background(), "runner-egress", "other"); err == nil {
		t.Fatal("mismatched policy accepted")
	}
	installFakeDocker(t, `echo not-json`)
	if err := VerifyDockerNetwork(context.Background(), "runner-egress", "policy-v1"); err == nil {
		t.Fatal("malformed Docker labels accepted")
	}
}

func TestRestrictedNetworkAttestationRejectsReplacementAndWeakTopology(t *testing.T) {
	expected := DockerNetworkAttestation{
		ID: strings.Repeat("a", 64), Name: "runner-egress", PolicyID: "policy-v1",
		Driver: "bridge", Scope: "local",
	}
	installFakeDocker(t, `echo '{"Id":"`+strings.Repeat("b", 64)+`","Name":"runner-egress","Driver":"bridge","Scope":"local","Internal":false,"Attachable":false,"Ingress":false,"Labels":{"com.ourplatform.egress-enforced":"true","com.ourplatform.egress-policy":"policy-v1"}}'`)
	if err := VerifyDockerNetworkAttestation(context.Background(), expected); err == nil {
		t.Fatal("same-name replacement network was accepted")
	}

	installFakeDocker(t, `echo '{"Id":"`+strings.Repeat("a", 64)+`","Name":"runner-egress","Driver":"bridge","Scope":"swarm","Internal":false,"Attachable":true,"Ingress":true,"Labels":{"com.ourplatform.egress-enforced":"true","com.ourplatform.egress-policy":"policy-v1"}}'`)
	if _, err := AttestDockerNetwork(context.Background(), "runner-egress", "policy-v1"); err == nil {
		t.Fatal("swarm/attachable/ingress network was accepted for consultation")
	}
}

func TestDockerEnvironmentUsesAllowlist(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/docker.sock")
	t.Setenv("RUNNER_PRIVATE_SECRET", "do-not-forward")
	env := strings.Join(DockerEnvironment(), "\n")
	if !strings.Contains(env, "DOCKER_HOST=unix:///tmp/docker.sock") {
		t.Fatalf("Docker host missing from %q", env)
	}
	if strings.Contains(env, "RUNNER_PRIVATE_SECRET") {
		t.Fatalf("secret leaked into Docker environment: %q", env)
	}
}
