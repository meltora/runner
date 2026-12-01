package doctor

import (
	"github.com/example/app-runner/internal/isolation"
)

var runnerHelperExecutable func() (string, error)

func checkRunnerHelper(opts Options, mapping isolation.UserMapping, mappingErr error) Check {
	c := Check{Name: "job-runner-helper"}
	if opts.Isolation == "" || opts.JobImage == "" {
		c.Status, c.Detail = Warn, "runner helper not tested; run doctor --config FILE before production use"
		return c
	}
	if opts.Isolation != "docker" {
		c.Status, c.Detail = Warn, "direct isolation is development-only"
		return c
	}
	if mappingErr != nil {
		c.Status, c.Detail = Fail, "job user mapping: "+mappingErr.Error()
		return c
	}
	if !mapping.RequiresOwnershipHandOff() {
		c.Status, c.Detail = Skip, "the runner helper runs in jobs only with a rootless Docker daemon"
		return c
	}
	ownership := isolation.DockerOwnership{Mapping: mapping, Executable: runnerHelperExecutable}
	if err := ownership.VerifyHelperExecutable(); err != nil {
		c.Status, c.Detail = Fail, err.Error()
		return c
	}
	c.Status, c.Detail = OK, "the job user can run the runner helper"
	return c
}
