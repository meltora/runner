package doctor

import (
	"context"
	"fmt"
	"strings"

	"github.com/example/app-runner/internal/isolation"
)

var ensureJobImage = isolation.EnsureJobImage

func checkJobImagePull(ctx context.Context, opts Options) (Check, error) {
	c := Check{Name: "job-image-pull", Status: Skip}
	if opts.Isolation != "docker" || opts.JobImage == "" {
		c.Detail = "the job image is pulled only under docker isolation with a configured job_image"
		return c, nil
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(opts.JobImage)), placeholderJobImageRegistry) {
		c.Detail = "job_image is the registry.example.com placeholder; see the job-image check"
		return c, nil
	}
	progress := func(message string) {
		if opts.Progress != nil {
			_, _ = fmt.Fprintln(opts.Progress, message)
		}
	}
	pulled, err := ensureJobImage(ctx, opts.JobImage, progress)
	if err != nil {
		c.Status, c.Detail = Fail, err.Error()
		return c, err
	}
	c.Status, c.Detail = OK, "the job image "+opts.JobImage+" is already on this host"
	if pulled {
		c.Detail = "pulled the job image " + opts.JobImage + "; the probes below run it without pulling"
	}
	return c, nil
}
