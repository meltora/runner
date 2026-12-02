package daemon

import "github.com/example/app-runner/internal/provider"

func (d *Daemon) dockerProviderCLIVersions() map[string]string {
	versions := map[string]string{}
	for _, name := range []string{"codex", "claude", "opencode"} {
		adapter, err := provider.For(name)
		if err != nil {
			continue
		}
		if _, probed := adapter.(provider.CLIOptionContract); !probed {
			versions[name] = ""
			continue
		}
		if version, verified := d.verifiedProviderCLIs[providerCLIKey{provider: name, image: d.cfg.JobImage}]; verified {
			versions[name] = version
		}
	}
	return versions
}
