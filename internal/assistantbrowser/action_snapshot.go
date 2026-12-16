package assistantbrowser

import (
	"strconv"
	"strings"
)

const maxSnapshotRefs = 999999

type axValue struct {
	Value any `json:"value"`
}

type axProperty struct {
	Name  string  `json:"name"`
	Value axValue `json:"value"`
}

type axNode struct {
	NodeID           string       `json:"nodeId"`
	ParentID         string       `json:"parentId"`
	Ignored          bool         `json:"ignored"`
	Role             *axValue     `json:"role"`
	Name             *axValue     `json:"name"`
	Value            *axValue     `json:"value"`
	Properties       []axProperty `json:"properties"`
	ChildIDs         []string     `json:"childIds"`
	BackendDOMNodeID int          `json:"backendDOMNodeId"`
}

type snapshotFrame struct {
	id    string
	depth int
}

type snapshotRenderer struct {
	nodes    map[string]axNode
	bound    int
	secret   func(backendNodeID int) bool
	builder  strings.Builder
	refs     map[string]int
	lastRef  int
	cut      bool
	rendered map[string]bool
}

var snapshotProperties = []string{"checked", "selected", "expanded", "pressed", "disabled", "required", "level"}

var silentRoles = map[string]bool{"none": true, "generic": true, "LineBreak": true}

func renderSnapshot(nodes []axNode, bound int, secret func(int) bool, lastRef int) (capturedText, map[string]int, int) {
	renderer := &snapshotRenderer{nodes: map[string]axNode{}, bound: bound, secret: secret, refs: map[string]int{}, lastRef: lastRef, rendered: map[string]bool{}}
	var roots []string
	for _, node := range nodes {
		renderer.nodes[node.NodeID] = node
	}
	for _, node := range nodes {
		if _, hasParent := renderer.nodes[node.ParentID]; node.ParentID == "" || !hasParent {
			roots = append(roots, node.NodeID)
		}
	}
	stack := make([]snapshotFrame, 0, len(roots))
	for index := len(roots) - 1; index >= 0; index-- {
		stack = append(stack, snapshotFrame{id: roots[index]})
	}
	for len(stack) > 0 && !renderer.cut {
		frame := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node, ok := renderer.nodes[frame.id]
		if !ok || renderer.rendered[frame.id] {
			continue
		}
		renderer.rendered[frame.id] = true
		depth := frame.depth
		if renderer.render(node, depth) {
			depth++
		}
		for index := len(node.ChildIDs) - 1; index >= 0; index-- {
			stack = append(stack, snapshotFrame{id: node.ChildIDs[index], depth: depth})
		}
	}
	text := strings.TrimSuffix(renderer.builder.String(), "\n")
	return capturedText{text: text, cut: renderer.cut}, renderer.refs, renderer.lastRef
}

func nextRef(last int) int {
	if last >= maxSnapshotRefs {
		return 1
	}
	return last + 1
}

func (r *snapshotRenderer) repeatsParentText(node axNode, role, name string) bool {
	if role != "StaticText" || name == "" {
		return false
	}
	parent, ok := r.nodes[node.ParentID]
	return ok && axText(parent.Name) == name
}

func (r *snapshotRenderer) render(node axNode, depth int) bool {
	role := axText(node.Role)
	name := axText(node.Name)
	if node.Ignored || role == "" || role == "InlineTextBox" || (silentRoles[role] && name == "") || r.repeatsParentText(node, role, name) {
		return false
	}
	var line strings.Builder
	line.WriteString(strings.Repeat("  ", depth))
	line.WriteString("- ")
	line.WriteString(role)
	if name != "" {
		line.WriteString(` "` + name + `"`)
	}
	ref := ""
	if node.BackendDOMNodeID > 0 && len(r.refs) < maxSnapshotRefs {
		r.lastRef = nextRef(r.lastRef)
		ref = "e" + strconv.Itoa(r.lastRef)
		line.WriteString(" [ref=" + ref + "]")
	}
	for _, property := range node.Properties {
		line.WriteString(propertyText(property))
	}
	if value := axText(node.Value); value != "" && !r.secret(node.BackendDOMNodeID) {
		line.WriteString(": " + value)
	}
	line.WriteString("\n")
	if r.builder.Len()+line.Len() > r.bound {
		r.builder.WriteString(truncateUTF8(line.String(), r.bound-r.builder.Len()))
		r.cut = true
		return true
	}
	r.builder.WriteString(line.String())
	if ref != "" {
		r.refs[ref] = node.BackendDOMNodeID
	}
	return true
}

func propertyText(property axProperty) string {
	for _, name := range snapshotProperties {
		if property.Name != name {
			continue
		}
		switch value := property.Value.Value.(type) {
		case bool:
			if value {
				return " [" + name + "]"
			}
		case string:
			if value != "" && value != "false" {
				return " [" + name + "=" + snapshotText(value) + "]"
			}
		case float64:
			return " [" + name + "=" + strconv.FormatFloat(value, 'f', -1, 64) + "]"
		}
	}
	return ""
}

func axText(value *axValue) string {
	if value == nil {
		return ""
	}
	switch typed := value.Value.(type) {
	case string:
		return snapshotText(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	}
	return ""
}

func snapshotText(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r <= 0x1f || r == 0x7f {
			return ' '
		}
		return r
	}, text))
}
