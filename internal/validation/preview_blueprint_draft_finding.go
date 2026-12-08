package validation

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const previewBlueprintDraftMaxFindingTextBytes = 256

var (
	previewBlueprintDraftAppFieldPointer     = regexp.MustCompile(`^/app/(?:image|working_directory|install|build|migrate|seed|start|port|health_checks)$`)
	previewBlueprintDraftServiceFieldPointer = regexp.MustCompile(`^/services/[0-7](?:/(?:name|role|image))?$`)
	previewBlueprintDraftEnvFieldPointer     = regexp.MustCompile(`^/(?:app|services/[0-7])/env/[A-Z_][A-Z0-9_]{0,127}$`)
	previewBlueprintDraftImageFieldPointer   = regexp.MustCompile(`^/(?:app|services/[0-7])/image$`)
	previewBlueprintDraftUnpinnedReference   = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?::[0-9]{1,5})?(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?$`)
	previewBlueprintDraftFindingKinds        = []string{"detected", "default_value", "unpinned_image", "needs_human", "secret_value_not_copied"}
)

func PreviewBlueprintDraftFieldPointer(value string) bool {
	return previewBlueprintDraftAppFieldPointer.MatchString(value) || previewBlueprintDraftServiceFieldPointer.MatchString(value) || previewBlueprintDraftEnvFieldPointer.MatchString(value)
}

func PreviewBlueprintDraftSourcePath(value string) bool {
	if len(value) > previewBlueprintDraftMaxFindingTextBytes || previewBlueprintControlCharacter.MatchString(value) || !utf8.ValidString(value) || strings.Contains(value, `\`) {
		return false
	}
	segments := strings.Split(value, "/")
	return slices.Contains(PreviewBlueprintDraftSourceFileNames, segments[len(segments)-1]) && PreviewBlueprintDraftSourceDirectory(segments[:len(segments)-1])
}

func PreviewBlueprintDraftUnpinnedReference(value string) bool {
	return len(value) <= previewBlueprintDraftMaxFindingTextBytes && previewBlueprintDraftUnpinnedReference.MatchString(value) && !previewBlueprintIsPrivateRegistry(value)
}

func ParsePreviewBlueprintDraftFinding(raw []byte) (v1.PreviewBlueprintDraftFinding, error) {
	value, err := v1.DecodePreviewBlueprintDraftJSON(raw)
	if err != nil {
		return v1.PreviewBlueprintDraftFinding{}, err
	}
	return previewBlueprintDraftFindingTree(value)
}

func PreviewBlueprintDraftFindings(findings []v1.PreviewBlueprintDraftFinding) error {
	if findings == nil {
		findings = []v1.PreviewBlueprintDraftFinding{}
	}
	value, err := previewBlueprintDraftReencode(findings)
	if err != nil {
		return err
	}
	_, err = previewBlueprintDraftFindingsTree(value)
	return err
}

func previewBlueprintDraftFindingsTree(value any) ([]v1.PreviewBlueprintDraftFinding, error) {
	items, err := previewBlueprintDraftArray(value, "findings", v1.PreviewBlueprintDraftMaxFindings)
	if err != nil {
		return nil, err
	}
	findings := make([]v1.PreviewBlueprintDraftFinding, 0, len(items))
	for _, item := range items {
		finding, err := previewBlueprintDraftFindingTree(item)
		if err != nil {
			return nil, err
		}
		findings = append(findings, finding)
	}
	return findings, nil
}

func previewBlueprintDraftFindingTree(value any) (v1.PreviewBlueprintDraftFinding, error) {
	object, err := previewBlueprintDraftObject(value, "finding", []string{"field", "kind"}, "source_path", "reference", "generator")
	if err != nil {
		return v1.PreviewBlueprintDraftFinding{}, err
	}
	var finding v1.PreviewBlueprintDraftFinding
	targets := map[string]*string{"field": &finding.Field, "kind": &finding.Kind, "source_path": &finding.SourcePath, "reference": &finding.Reference, "generator": &finding.Generator}
	for key, target := range targets {
		item, present := object[key]
		if !present {
			continue
		}
		if *target, err = previewBlueprintDraftString(item, key); err != nil {
			return v1.PreviewBlueprintDraftFinding{}, err
		}
	}
	_, hasSource := object["source_path"]
	_, hasReference := object["reference"]
	_, hasGenerator := object["generator"]
	if !PreviewBlueprintDraftFieldPointer(finding.Field) {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("finding field must be an allowlisted draft pointer")
	}
	if !slices.Contains(previewBlueprintDraftFindingKinds, finding.Kind) {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("invalid finding kind")
	}
	if hasSource && !PreviewBlueprintDraftSourcePath(finding.SourcePath) {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("finding source path must be an allowlisted setup file")
	}
	if hasReference && !PreviewBlueprintDraftUnpinnedReference(finding.Reference) {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("finding reference must be a public unpinned image reference")
	}
	if hasGenerator && !slices.Contains(previewBlueprintDraftGenerators, finding.Generator) {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("invalid finding generator")
	}
	unpinned := finding.Kind == "unpinned_image"
	if unpinned != hasReference {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("only an unpinned_image finding carries a reference")
	}
	if unpinned && !previewBlueprintDraftImageFieldPointer.MatchString(finding.Field) {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("an unpinned_image finding must point at an image")
	}
	envField := previewBlueprintDraftEnvFieldPointer.MatchString(finding.Field)
	if finding.Kind == "secret_value_not_copied" && !envField {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("a secret_value_not_copied finding must point at an env key")
	}
	if hasGenerator && !envField {
		return v1.PreviewBlueprintDraftFinding{}, errors.New("only an env finding carries a generator")
	}
	for _, text := range []string{finding.Field, finding.SourcePath, finding.Reference} {
		if previewBlueprintDraftSegmentsLookLikeCredential(text) {
			return v1.PreviewBlueprintDraftFinding{}, errPreviewBlueprintDraftCredential
		}
	}
	return finding, nil
}

func previewBlueprintDraftSegmentsLookLikeCredential(value string) bool {
	return slices.ContainsFunc(strings.Split(value, "/"), LooksLikePreviewBlueprintLiveCredential)
}

func PreviewBlueprintDraftOutputConsistency(draft v1.PreviewBlueprintDraftV1, findings []v1.PreviewBlueprintDraftFinding) error {
	for _, finding := range findings {
		present, env, err := previewBlueprintDraftPointerTarget(draft, finding.Field)
		if err != nil {
			return err
		}
		switch finding.Kind {
		case "detected", "default_value":
			if !present {
				return errors.New("finding points at a field the draft does not set")
			}
		case "secret_value_not_copied":
			if !present || env == nil {
				return errors.New("secret finding must point at an env key the draft sets")
			}
		case "needs_human", "unpinned_image":
			if present {
				return errors.New("finding asks for a field the draft already sets")
			}
		}
		if finding.Generator != "" && (env == nil || env.Kind != "generated" || env.Generator != finding.Generator) {
			return errors.New("finding generator differs from the draft env value")
		}
	}
	return nil
}

func previewBlueprintDraftPointerTarget(draft v1.PreviewBlueprintDraftV1, pointer string) (bool, *v1.PreviewBlueprintDraftEnvValue, error) {
	segments := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	if segments[0] == "services" {
		index, err := strconv.Atoi(segments[1])
		if err != nil || index >= len(draft.Services) {
			return false, nil, errors.New("finding points past the drafted services")
		}
		service := draft.Services[index]
		switch {
		case len(segments) == 2, segments[2] == "name", segments[2] == "role":
			return true, nil, nil
		case segments[2] == "image":
			return service.Image != "", nil, nil
		}
		return previewBlueprintDraftEnvTarget(service.Env, segments[3])
	}
	if draft.App == nil {
		return false, nil, nil
	}
	app := draft.App
	switch segments[1] {
	case "image":
		return app.Image != "", nil, nil
	case "working_directory":
		return app.WorkingDirectory != "", nil, nil
	case "install":
		return len(app.Install) > 0, nil, nil
	case "build":
		return len(app.Build) > 0, nil, nil
	case "migrate":
		return len(app.Migrate) > 0, nil, nil
	case "seed":
		return len(app.Seed) > 0, nil, nil
	case "start":
		return app.Start != "", nil, nil
	case "port":
		return app.Port != 0, nil, nil
	case "health_checks":
		return len(app.HealthChecks) > 0, nil, nil
	}
	return previewBlueprintDraftEnvTarget(app.Env, segments[2])
}

func previewBlueprintDraftEnvTarget(env map[string]v1.PreviewBlueprintDraftEnvValue, key string) (bool, *v1.PreviewBlueprintDraftEnvValue, error) {
	value, present := env[key]
	if !present {
		return false, nil, nil
	}
	return true, &value, nil
}
