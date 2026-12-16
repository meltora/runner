package assistantbrowser

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"

	v1 "github.com/example/app-runner/api/runner/v1"
)

var screenshotScales = []float64{1, 0.75, 0.5, 0.35, 0.25}

const maxFullPagePixels = float64(v1.AssistantBrowserViewportWidth * v1.AssistantBrowserViewportHeight * 3)

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

var errInvalidPNG = errors.New("assistant browser: invalid png")

type screenshotFrame struct {
	x          float64
	y          float64
	height     int
	fullPage   bool
	scale      float64
	byteBudget int
}

type layoutMetrics struct {
	CSSContentSize struct {
		Height float64 `json:"height"`
	} `json:"cssContentSize"`
	CSSVisualViewport struct {
		PageX float64 `json:"pageX"`
		PageY float64 `json:"pageY"`
	} `json:"cssVisualViewport"`
}

func (r *actionRun) screenshot() actionOutput {
	var metrics layoutMetrics
	if r.call("Page.getLayoutMetrics", map[string]any{}, &metrics) != nil {
		return actionOutput{failure: failurePageCrashed}
	}
	budget := min(r.s.limits.maxScreenshotBytes, v1.AssistantBrowserMaxScreenshotBytes)
	viewport := screenshotFrame{x: metrics.CSSVisualViewport.PageX, y: metrics.CSSVisualViewport.PageY, height: v1.AssistantBrowserViewportHeight, byteBudget: budget}
	frames := make([]screenshotFrame, 0, len(screenshotScales)+1)
	if fullPage := r.op.Action.FullPage; fullPage != nil && *fullPage {
		height := r.fullPageHeight(metrics)
		for _, scale := range fullPageScales(height) {
			frames = append(frames, screenshotFrame{height: height, fullPage: true, scale: scale, byteBudget: budget})
		}
		viewport.scale = screenshotScales[len(screenshotScales)-1]
		frames = append(frames, viewport)
	} else {
		for _, scale := range screenshotScales {
			viewport.scale = scale
			frames = append(frames, viewport)
		}
	}
	for _, frame := range frames {
		shot, fits, err := r.capture(frame)
		if err != nil {
			return actionOutput{failure: failurePageCrashed}
		}
		if fits {
			return actionOutput{screenshot: shot}
		}
	}
	return actionOutput{failure: failurePageCrashed}
}

func fullPageScales(height int) []float64 {
	smallest := screenshotScales[len(screenshotScales)-1]
	scales := make([]float64, 0, len(screenshotScales))
	for _, scale := range screenshotScales {
		pixels := float64(v1.AssistantBrowserViewportWidth) * scale * float64(height) * scale
		if pixels <= maxFullPagePixels || scale == smallest {
			scales = append(scales, scale)
		}
	}
	return scales
}

func (r *actionRun) fullPageHeight(metrics layoutMetrics) int {
	height := int(math.Ceil(metrics.CSSContentSize.Height))
	limit := min(r.s.limits.maxFullPageHeight, v1.AssistantBrowserMaxFullPageHeight)
	return min(max(height, 1), limit)
}

func (r *actionRun) capture(frame screenshotFrame) (*v1.AssistantBrowserScreenshot, bool, error) {
	clip := map[string]any{"x": frame.x, "y": frame.y, "width": v1.AssistantBrowserViewportWidth, "height": frame.height, "scale": frame.scale}
	params := map[string]any{"format": "png", "clip": clip, "captureBeyondViewport": frame.fullPage}
	var captured struct {
		Data string `json:"data"`
	}
	if err := r.call("Page.captureScreenshot", params, &captured); err != nil {
		return nil, false, err
	}
	data, err := base64.StdEncoding.DecodeString(captured.Data)
	if err != nil {
		return nil, false, err
	}
	width, height, err := pngDimensions(data)
	if err != nil {
		return nil, false, err
	}
	if width > v1.AssistantBrowserViewportWidth || height > frameHeightLimit(frame) {
		return nil, false, errInvalidPNG
	}
	if len(data) > frame.byteBudget {
		return nil, false, nil
	}
	digest := sha256.Sum256(data)
	return &v1.AssistantBrowserScreenshot{
		MediaType:  "image/png",
		DataBase64: base64.StdEncoding.EncodeToString(data),
		Width:      width,
		Height:     height,
		SHA256:     hex.EncodeToString(digest[:]),
	}, true, nil
}

func frameHeightLimit(frame screenshotFrame) int {
	if frame.fullPage {
		return v1.AssistantBrowserMaxFullPageHeight
	}
	return v1.AssistantBrowserViewportHeight
}

func pngDimensions(data []byte) (int, int, error) {
	if len(data) < 24 || !bytes.Equal(data[:8], pngSignature) || string(data[12:16]) != "IHDR" {
		return 0, 0, errInvalidPNG
	}
	width := binary.BigEndian.Uint32(data[16:20])
	height := binary.BigEndian.Uint32(data[20:24])
	if width == 0 || height == 0 || width > math.MaxInt32 || height > math.MaxInt32 {
		return 0, 0, errInvalidPNG
	}
	return int(width), int(height), nil
}
