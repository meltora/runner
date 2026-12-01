package updater

import "testing"

func TestDefaultsUseTheMeltoraLayout(t *testing.T) {
	for name, got := range map[string]string{
		"/opt/meltora-runner/versions":             DefaultVersionsDir,
		"/var/lib/meltora-runner-updater":          DefaultStateDir,
		"/opt/meltora-runner/current":              DefaultCurrentLink,
		"/opt/meltora-runner/previous":             DefaultPreviousLink,
		"/opt/meltora-runner/updater-current":      DefaultUpdaterCurrentLink,
		"/run/meltora-runner-updater/control.sock": DefaultSocketPath,
		"meltora-runner.service":                   DefaultRunnerService,
		"/etc/meltora-runner/update-trust.json":    DefaultTrustFile,
		"meltora-runner":                           DefaultRunnerUser,
		"meltora-runner meltora-runner-updater":    requiredBinaries[0] + " " + requiredBinaries[1],
	} {
		if got != name {
			t.Errorf("default = %q, want %q", got, name)
		}
	}
}
