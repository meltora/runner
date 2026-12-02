package capability

import (
	"context"
	"maps"
)

func (d *Detector) WithDockerProviderCLIs(versions map[string]string) *Detector {
	configured := *d
	configured.dockerProviderCLIs = maps.Clone(versions)
	if configured.dockerProviderCLIs == nil {
		configured.dockerProviderCLIs = map[string]string{}
	}
	return &configured
}

func (d *Detector) providerInstalled(name string) bool {
	if d.dockerProviderCLIs != nil {
		_, verified := d.dockerProviderCLIs[name]
		return verified
	}
	_, err := d.LookPath(d.providerBinary(name))
	return err == nil
}

func (d *Detector) providerPresence(ctx context.Context, name string) (bool, string) {
	if d.dockerProviderCLIs != nil {
		version, verified := d.dockerProviderCLIs[name]
		return verified, providerVersion(name, version, d.providerBinary(name))
	}
	binary := d.providerBinary(name)
	resolved, err := d.LookPath(binary)
	if err != nil {
		return false, ""
	}
	out, err := d.cachedProviderVersion(ctx, name, binary, resolved)
	if err != nil {
		return true, ""
	}
	return true, providerVersion(name, out, append([]string{binary, resolved}, d.providerEnvironmentValues(name)...)...)
}

func (d *Detector) providerAuthReady(name string) (bool, bool) {
	subscription := d.subscriptionConfigured(name)
	if source, ok := d.providerAPIKeys[name]; ok {
		return apiKeyResolvable(source), subscription
	}
	return subscription, subscription
}
