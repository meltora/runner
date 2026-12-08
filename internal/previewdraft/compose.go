package previewdraft

import (
	"strings"

	"gopkg.in/yaml.v3"
)

type composeService struct {
	Name  string
	Image string
	Build bool
	Ports []int
}

func parseCompose(raw []byte) ([]composeService, error) {
	root, err := decodeYAML(raw)
	if err != nil {
		return nil, err
	}
	services := yamlResolve(yamlMapValue(yamlResolve(root), "services"))
	if services == nil || services.Kind != yaml.MappingNode {
		return nil, nil
	}
	var parsed []composeService
	for index := 0; index+1 < len(services.Content); index += 2 {
		key, value := services.Content[index], yamlResolve(services.Content[index+1])
		if key.Kind != yaml.ScalarNode || value == nil || value.Kind != yaml.MappingNode {
			continue
		}
		service := composeService{Name: key.Value, Build: yamlMapValue(value, "build") != nil}
		if image := yamlResolve(yamlMapValue(value, "image")); image != nil && image.Kind == yaml.ScalarNode {
			service.Image = image.Value
		}
		service.Ports = composePorts(yamlResolve(yamlMapValue(value, "ports")))
		parsed = append(parsed, service)
	}
	return parsed, nil
}

func yamlResolve(node *yaml.Node) *yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

func composePorts(node *yaml.Node) []int {
	if node == nil || node.Kind != yaml.SequenceNode {
		return nil
	}
	var ports []int
	for _, item := range node.Content {
		item = yamlResolve(item)
		if item == nil {
			continue
		}
		port := 0
		switch item.Kind {
		case yaml.ScalarNode:
			port = composeShortPort(item.Value)
		case yaml.MappingNode:
			port = composeLongPort(item)
		}
		if port != 0 {
			ports = append(ports, port)
		}
	}
	return ports
}

func composeShortPort(value string) int {
	value, protocol, _ := strings.Cut(value, "/")
	if protocol != "" && protocol != "tcp" {
		return 0
	}
	return appPort(value[strings.LastIndex(value, ":")+1:])
}

func composeLongPort(node *yaml.Node) int {
	target := yamlResolve(yamlMapValue(node, "target"))
	protocol := yamlResolve(yamlMapValue(node, "protocol"))
	if target == nil || target.Kind != yaml.ScalarNode || (protocol != nil && protocol.Value != "tcp") {
		return 0
	}
	return appPort(target.Value)
}
