package validation

import (
	"strconv"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const MaxPreviewRestartPlanServices = 8

func PreviewRestartPlanServiceNames(names []string) error {
	return previewBlueprintDraftChecked(func(checker *previewBlueprintChecker) {
		servicesPath := []string{"services"}
		if checker.overCap(servicesPath, len(names), MaxPreviewRestartPlanServices) {
			return
		}
		seen := map[string]bool{}
		for index, name := range names {
			namePath := previewBlueprintPath(servicesPath, strconv.Itoa(index), "name")
			if !previewBlueprintServiceName.MatchString(name) {
				checker.add(namePath, "Invalid service name")
			}
			if seen[name] {
				checker.add(namePath, "Service names must be unique")
			}
			seen[name] = true
		}
	})
}

func PreviewRestartPlanServiceHealth(health v1.PreviewBlueprintServiceHealthV1) error {
	return previewBlueprintDraftChecked(func(checker *previewBlueprintChecker) {
		checker.serviceHealth([]string{"health"}, health)
	})
}

func PreviewRestartPlanHealthChecks(checks []v1.PreviewBlueprintHealthCheckV1) error {
	return previewBlueprintDraftChecked(func(checker *previewBlueprintChecker) {
		checksPath := []string{"health_checks"}
		checker.healthChecks(checksPath, checks)
		seen := map[string]bool{}
		for index, check := range checks {
			if seen[check.ID] {
				checker.add(previewBlueprintPath(checksPath, strconv.Itoa(index), "id"), "Health check ids must be unique")
			}
			seen[check.ID] = true
		}
	})
}
