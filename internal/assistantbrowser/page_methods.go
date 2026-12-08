package assistantbrowser

import (
	"fmt"

	"github.com/example/app-runner/internal/cdp"
)

var pageMethods = map[string]struct{}{
	"Accessibility.getFullAXTree": {},
	"DOM.describeNode":            {},
	"DOM.focus":                   {},
	"DOM.resolveNode":             {},
	"DOM.scrollIntoViewIfNeeded":  {},
	"Input.dispatchKeyEvent":      {},
	"Input.dispatchMouseEvent":    {},
	"Input.insertText":            {},
	"Page.captureScreenshot":      {},
	"Page.getLayoutMetrics":       {},
	"Page.navigate":               {},
	"Runtime.callFunctionOn":      {},
}

func checkPageMethod(method string) error {
	if _, ok := pageMethods[method]; !ok {
		return fmt.Errorf("%w: %s is not a page action method", cdp.ErrMethodNotAllowed, method)
	}
	return nil
}
