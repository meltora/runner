package isolation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func ImageLabels(ctx context.Context, ref string) (map[string]string, error) {
	if err := validateContainerImage(ref); err != nil {
		return nil, err
	}
	output, err := runImageInspect(ctx, []string{"image", "inspect", "--format", "{{json .Config.Labels}}", "--", ref})
	if err != nil {
		return nil, fmt.Errorf("inspect image labels: %w", err)
	}
	var labels map[string]string
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(output))), &labels); err != nil {
		return nil, fmt.Errorf("decode image labels: %w", err)
	}
	return labels, nil
}
