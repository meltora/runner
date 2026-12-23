package noderuntime

import (
	"errors"
	"strconv"
	"strings"
)

type version [3]int

var errUnreadableRange = errors.New("unreadable version range")

type comparator struct {
	op string
	v  version
}

type partial struct {
	parts []int
}

func parsePartial(text string) (partial, error) {
	text = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(text), "v"), "V")
	if text == "" || text == "*" || text == "x" || text == "X" {
		return partial{}, nil
	}
	if i := strings.IndexAny(text, "-+"); i >= 0 {
		text = text[:i]
	}
	fields := strings.Split(text, ".")
	if len(fields) > 3 {
		return partial{}, errUnreadableRange
	}
	var out partial
	for _, field := range fields {
		if field == "*" || field == "x" || field == "X" {
			break
		}
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 || n > 1_000_000 {
			return partial{}, errUnreadableRange
		}
		out.parts = append(out.parts, n)
	}
	return out, nil
}

func (p partial) floor() version {
	var v version
	copy(v[:], p.parts)
	return v
}

func (p partial) ceiling() (version, bool) {
	switch len(p.parts) {
	case 0:
		return version{}, false
	case 1:
		return version{p.parts[0] + 1, 0, 0}, true
	case 2:
		return version{p.parts[0], p.parts[1] + 1, 0}, true
	default:
		return version{p.parts[0], p.parts[1], p.parts[2] + 1}, true
	}
}

func compare(a, b version) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func (c comparator) matches(v version) bool {
	d := compare(v, c.v)
	switch c.op {
	case ">=":
		return d >= 0
	case ">":
		return d > 0
	case "<=":
		return d <= 0
	case "<":
		return d < 0
	default:
		return d == 0
	}
}

func rangeOf(p partial) []comparator {
	out := []comparator{{op: ">=", v: p.floor()}}
	if upper, ok := p.ceiling(); ok {
		out = append(out, comparator{op: "<", v: upper})
	}
	return out
}

func caretOf(p partial) []comparator {
	floor := p.floor()
	var upper version
	switch {
	case len(p.parts) == 0:
		return []comparator{{op: ">=", v: version{}}}
	case floor[0] > 0 || len(p.parts) == 1:
		upper = version{floor[0] + 1, 0, 0}
	case floor[1] > 0 || len(p.parts) == 2:
		upper = version{0, floor[1] + 1, 0}
	default:
		upper = version{0, 0, floor[2] + 1}
	}
	return []comparator{{op: ">=", v: floor}, {op: "<", v: upper}}
}

func tildeOf(p partial) []comparator {
	floor := p.floor()
	switch len(p.parts) {
	case 0:
		return []comparator{{op: ">=", v: version{}}}
	case 1:
		return []comparator{{op: ">=", v: floor}, {op: "<", v: version{floor[0] + 1, 0, 0}}}
	default:
		return []comparator{{op: ">=", v: floor}, {op: "<", v: version{floor[0], floor[1] + 1, 0}}}
	}
}

func boundOf(op string, p partial) []comparator {
	switch op {
	case ">=":
		return []comparator{{op: ">=", v: p.floor()}}
	case "<":
		return []comparator{{op: "<", v: p.floor()}}
	case ">":
		if upper, ok := p.ceiling(); ok {
			return []comparator{{op: ">=", v: upper}}
		}
		return []comparator{{op: "<", v: version{}}}
	case "<=":
		if upper, ok := p.ceiling(); ok {
			return []comparator{{op: "<", v: upper}}
		}
		return []comparator{{op: ">=", v: version{}}}
	}
	return rangeOf(p)
}

func parseComparator(token string) ([]comparator, error) {
	for _, op := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
		if !strings.HasPrefix(token, op) {
			continue
		}
		p, err := parsePartial(strings.TrimPrefix(token, op))
		if err != nil {
			return nil, err
		}
		switch op {
		case "^":
			return caretOf(p), nil
		case "~":
			return tildeOf(p), nil
		case "=":
			return rangeOf(p), nil
		}
		return boundOf(op, p), nil
	}
	p, err := parsePartial(token)
	if err != nil {
		return nil, err
	}
	return rangeOf(p), nil
}

func parseSet(text string) ([]comparator, error) {
	fields := strings.Fields(text)
	if len(fields) == 3 && fields[1] == "-" {
		low, err := parsePartial(fields[0])
		if err != nil {
			return nil, err
		}
		high, err := parsePartial(fields[2])
		if err != nil {
			return nil, err
		}
		return append([]comparator{{op: ">=", v: low.floor()}}, boundOf("<=", high)...), nil
	}
	var out []comparator
	for i := 0; i < len(fields); i++ {
		token := fields[i]
		if strings.Trim(token, "<>=^~") == "" && i+1 < len(fields) {
			token += fields[i+1]
			i++
		}
		parsed, err := parseComparator(token)
		if err != nil {
			return nil, err
		}
		out = append(out, parsed...)
	}
	if len(out) == 0 {
		return []comparator{{op: ">=", v: version{}}}, nil
	}
	return out, nil
}

type versionRange [][]comparator

func parseRange(text string) (versionRange, error) {
	if len(text) > 256 {
		return nil, errUnreadableRange
	}
	var out versionRange
	for _, set := range strings.Split(text, "||") {
		parsed, err := parseSet(set)
		if err != nil {
			return nil, err
		}
		out = append(out, parsed)
	}
	return out, nil
}

func (r versionRange) satisfiedBy(v version) bool {
	for _, set := range r {
		ok := true
		for _, c := range set {
			if !c.matches(v) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
