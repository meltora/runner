package previewhost

const (
	GatewayUser        = gatewayUser
	GatewayMemoryMB    = gatewayMemoryMB
	GatewayMemoryLimit = gatewayMemoryLimit
	GatewayCPUs        = gatewayCPUs
	GatewayPidsLimit   = gatewayPidsLimit
	GatewayEgressPort  = gatewayEgressPort
	GatewayEntrypoint  = "/" + gatewayBinary
	JobPreviewAlias    = jobPreviewAlias
)

func SelfExecutable() (string, error) {
	return defaultSelfExecutable()
}
