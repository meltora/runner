package doctor

import "strings"

const placeholderJobImageRegistry = "registry.example.com/"

func checkPlaceholderJobImage(opts Options) (Check, bool) {
	if opts.Isolation != "docker" || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(opts.JobImage)), placeholderJobImageRegistry) {
		return Check{}, false
	}
	where := "the runner configuration"
	if opts.ConfigPath != "" {
		where = opts.ConfigPath
	}
	detail := "job_image " + opts.JobImage + " is the registry.example.com placeholder, so no job can start; " +
		"set job_image in " + where + " to the pinned job image of your meltora-runner release (its job-image.txt release asset), " +
		"or rerun the installer to replace the placeholder: sudo sh packaging/install.sh --job-image <ref> from the release archive, " +
		"or MELTORA_RUNNER_JOB_IMAGE=<ref> with the release install.sh; then run sudo systemctl restart meltora-runner"
	return Check{Name: "job-image", Status: Fail, Detail: detail}, true
}
