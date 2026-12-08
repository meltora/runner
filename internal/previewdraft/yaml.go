package previewdraft

import (
	"slices"

	v1 "github.com/example/app-runner/api/runner/v1"
	"gopkg.in/yaml.v3"
)

const maxYAMLAliases = 100

var yamlCoreTags = []string{"", "!!str", "!!int", "!!float", "!!bool", "!!null", "!!map", "!!seq", "!!merge", "!!binary", "!!timestamp"}

func decodeYAML(raw []byte) (*yaml.Node, error) {
	if len(raw) > v1.PreviewBlueprintDraftLimitsV1().MaxFileBytes {
		return nil, ErrLimit
	}
	var document yaml.Node
	if err := yaml.Unmarshal(raw, &document); err != nil {
		return nil, errMalformed
	}
	aliases := 0
	if err := checkYAMLNode(&document, 0, &aliases); err != nil {
		return nil, err
	}
	if len(document.Content) == 0 {
		return nil, nil
	}
	return document.Content[0], nil
}

func checkYAMLNode(node *yaml.Node, depth int, aliases *int) error {
	if depth > maxDocumentDepth || !slices.Contains(yamlCoreTags, node.Tag) {
		return ErrLimit
	}
	if node.Kind == yaml.AliasNode {
		*aliases++
		if *aliases > maxYAMLAliases {
			return ErrLimit
		}
		return nil
	}
	for _, child := range node.Content {
		if err := checkYAMLNode(child, depth+1, aliases); err != nil {
			return err
		}
	}
	return nil
}

func yamlMapValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index+1 < len(node.Content); index += 2 {
		if node.Content[index].Kind == yaml.ScalarNode && node.Content[index].Value == key {
			return node.Content[index+1]
		}
	}
	return nil
}
