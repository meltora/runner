package browsermask

const alphabet = 256

type literalMatcher struct {
	fold     *[alphabet]byte
	root     [alphabet]int32
	edges    map[int64]int32
	failures []int32
	longest  []int32
	depths   []int32
}

type trieEdge struct {
	value byte
	child int32
}

func edgeKey(node int32, value byte) int64 {
	return int64(node)*alphabet + int64(value)
}

func (matcher *literalMatcher) child(node int32, value byte) (int32, bool) {
	if node == 0 {
		next := matcher.root[value]
		return next, next > 0
	}
	next, ok := matcher.edges[edgeKey(node, value)]
	return next, ok
}

func (matcher *literalMatcher) step(state int32, value byte) int32 {
	current := state
	for {
		if next, ok := matcher.child(current, value); ok {
			return next
		}
		if current == 0 {
			return 0
		}
		current = matcher.failures[current]
	}
}

func newLiteralMatcher(patterns [][]byte, fold *[alphabet]byte) *literalMatcher {
	matcher := &literalMatcher{fold: fold, edges: map[int64]int32{}}
	depths := []int32{0}
	terminal := []bool{false}
	children := [][]trieEdge{nil}
	for _, pattern := range patterns {
		if len(pattern) == 0 {
			continue
		}
		node := int32(0)
		for _, raw := range pattern {
			value := fold[raw]
			next, ok := matcher.child(node, value)
			if !ok {
				next = checkedInt32(len(depths))
				depths = append(depths, depths[node]+1)
				terminal = append(terminal, false)
				children = append(children, nil)
				children[node] = append(children[node], trieEdge{value: value, child: next})
				if node == 0 {
					matcher.root[value] = next
				} else {
					matcher.edges[edgeKey(node, value)] = next
				}
			}
			node = next
		}
		terminal[node] = true
	}
	if len(depths) == 1 {
		return nil
	}
	matcher.failures = make([]int32, len(depths))
	matcher.longest = make([]int32, len(depths))
	matcher.depths = depths
	queue := []int32{0}
	for head := 0; head < len(queue); head++ {
		node := queue[head]
		for _, edge := range children[node] {
			if node != 0 {
				matcher.failures[edge.child] = matcher.step(matcher.failures[node], edge.value)
			}
			if terminal[edge.child] {
				matcher.longest[edge.child] = depths[edge.child]
			} else {
				matcher.longest[edge.child] = matcher.longest[matcher.failures[edge.child]]
			}
			queue = append(queue, edge.child)
		}
	}
	return matcher
}

func (matcher *literalMatcher) unfinishedFrom(input []byte) int {
	state := int32(0)
	for _, raw := range input {
		state = matcher.step(state, matcher.fold[raw])
	}
	return len(input) - int(matcher.depths[state])
}

func (matcher *literalMatcher) scan(input []byte, onMatch func(lastIndex, length int)) {
	state := int32(0)
	for index, raw := range input {
		state = matcher.step(state, matcher.fold[raw])
		if matched := matcher.longest[state]; matched > 0 {
			onMatch(index, int(matched))
		}
	}
}
