package browsermask

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func identityFold() *[256]byte {
	var fold [256]byte
	for index := range fold {
		fold[index] = byte(index)
	}
	return &fold
}

func literalMatches(patterns []string, text string, fold *[256]byte) [][2]int {
	encoded := make([][]byte, len(patterns))
	for index, pattern := range patterns {
		encoded[index] = []byte(pattern)
	}
	matcher := newLiteralMatcher(encoded, fold)
	found := [][2]int{}
	if matcher != nil {
		matcher.scan([]byte(text), func(lastIndex, length int) {
			found = append(found, [2]int{lastIndex, length})
		})
	}
	return found
}

func TestLiteralMatcherHasNothingToMatchWithoutANonEmptyPattern(t *testing.T) {
	if newLiteralMatcher(nil, identityFold()) != nil {
		t.Fatal("matcher built without patterns")
	}
	if newLiteralMatcher([][]byte{{}}, identityFold()) != nil {
		t.Fatal("matcher built from an empty pattern")
	}
}

func TestLiteralMatcherReportsTheLongestPatternEndingAtEachPosition(t *testing.T) {
	got := literalMatches([]string{"he", "she", "his", "hers"}, "ushers", identityFold())
	if want := [][2]int{{3, 3}, {5, 4}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("matches = %v, want %v", got, want)
	}
	got = literalMatches([]string{"aa"}, "aaaa", identityFold())
	if want := [][2]int{{1, 2}, {2, 2}, {3, 2}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("matches = %v, want %v", got, want)
	}
}

func TestLiteralMatcherReportsAShorterPatternReachedThroughAFailureLink(t *testing.T) {
	got := literalMatches([]string{"abcx", "bc"}, "abcy", identityFold())
	if want := [][2]int{{2, 2}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("matches = %v, want %v", got, want)
	}
}

func TestLiteralMatcherTreatsEveryByteLiterallyAndOnlyWithinTheGivenLength(t *testing.T) {
	matcher := newLiteralMatcher([][]byte{[]byte(".*")}, identityFold())
	found := []int{}
	matcher.scan([]byte("a.*b.*")[:4], func(lastIndex, _ int) {
		found = append(found, lastIndex)
	})
	if !reflect.DeepEqual(found, []int{2}) {
		t.Fatalf("matches = %v", found)
	}
}

func TestLiteralMatcherAppliesTheFoldToPatternsAndTextAlike(t *testing.T) {
	fold := identityFold()
	fold['+'] = ' '
	if got, want := literalMatches([]string{"a b"}, "a+b a b", fold), [][2]int{{2, 3}, {6, 3}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("matches = %v, want %v", got, want)
	}
	if got, want := literalMatches([]string{"a+b"}, "a b", fold), [][2]int{{2, 3}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("matches = %v, want %v", got, want)
	}
}

func TestLiteralMatcherStaysLinearOnAPrefixFlood(t *testing.T) {
	patterns := make([]string, 80)
	for index := range patterns {
		patterns[index] = strings.Repeat("p", 1000) + fmt.Sprint(index)
	}
	started := time.Now()
	if got := literalMatches(patterns, strings.Repeat("p", 500_000), identityFold()); len(got) != 0 {
		t.Fatalf("matches = %v", got)
	}
	if elapsed := time.Since(started); elapsed > costBound(time.Second) {
		t.Fatalf("prefix flood took %v", elapsed)
	}
}
