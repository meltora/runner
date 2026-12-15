package jobproxy

import (
	"crypto/sha256"
	"encoding/hex"
)

const (
	LabelJobProxy     = "com.ourplatform.job-proxy"
	LabelJobProxyRole = "com.ourplatform.job-proxy-role"
	roleInternal      = "internal"
	roleEdge          = "edge"
	ProxyAlias        = "meltora-provider-proxy"
)

type Names struct {
	Internal  string
	Edge      string
	Container string
	Probe     string
}

func NamesFor(runnerID string) Names {
	digest := sha256.Sum256([]byte(runnerID))
	prefix := "meltora-job-proxy-" + hex.EncodeToString(digest[:])[:12]
	return Names{Internal: prefix + "-jobs", Edge: prefix + "-edge", Container: prefix, Probe: prefix + "-probe"}
}

func InstallNamesFor(runnerID, attemptID string) Names {
	digest := sha256.Sum256([]byte(runnerID + "\x00" + attemptID))
	prefix := "meltora-install-proxy-" + hex.EncodeToString(digest[:])[:12]
	return Names{Internal: prefix + "-jobs", Edge: prefix + "-edge", Container: prefix, Probe: prefix + "-probe"}
}

func networkLabels(runnerID, role string) map[string]string {
	return map[string]string{LabelJobProxy: runnerID, LabelJobProxyRole: role}
}

func containerLabels(runnerID string) map[string]string {
	return map[string]string{LabelJobProxy: runnerID}
}
