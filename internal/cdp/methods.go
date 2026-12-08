package cdp

import "slices"

var allowedMethods = map[string]struct{}{
	"Accessibility.getFullAXTree":        {},
	"Browser.close":                      {},
	"Browser.getVersion":                 {},
	"Browser.resetPermissions":           {},
	"Browser.setDownloadBehavior":        {},
	"DOM.describeNode":                   {},
	"DOM.focus":                          {},
	"DOM.getBoxModel":                    {},
	"DOM.resolveNode":                    {},
	"DOM.scrollIntoViewIfNeeded":         {},
	"Emulation.setDeviceMetricsOverride": {},
	"Fetch.continueRequest":              {},
	"Fetch.enable":                       {},
	"Fetch.failRequest":                  {},
	"Input.dispatchKeyEvent":             {},
	"Input.dispatchMouseEvent":           {},
	"Input.insertText":                   {},
	"Log.enable":                         {},
	"Network.enable":                     {},
	"Page.captureScreenshot":             {},
	"Page.enable":                        {},
	"Page.getLayoutMetrics":              {},
	"Page.handleJavaScriptDialog":        {},
	"Page.navigate":                      {},
	"Page.setDownloadBehavior":           {},
	"Page.setLifecycleEventsEnabled":     {},
	"Runtime.callFunctionOn":             {},
	"Runtime.enable":                     {},
	"Target.attachToTarget":              {},
	"Target.closeTarget":                 {},
	"Target.createTarget":                {},
	"Target.setAutoAttach":               {},
	"Target.setDiscoverTargets":          {},
}

func AllowedMethods() []string {
	methods := make([]string, 0, len(allowedMethods))
	for method := range allowedMethods {
		methods = append(methods, method)
	}
	slices.Sort(methods)
	return methods
}

func methodAllowed(method string) bool {
	_, ok := allowedMethods[method]
	return ok
}
