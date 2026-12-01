package legacyenv

import (
	"fmt"
	"io"
	"os"
	"sync"
)

const (
	Prefix       = "MELTORA_RUNNER_"
	LegacyPrefix = "OUR_RUNNER_"
)

func Name(suffix string) string { return Prefix + suffix }

func LegacyName(suffix string) string { return LegacyPrefix + suffix }

type Source struct {
	getenv   func(string) string
	warnings io.Writer
	mu       sync.Mutex
	warned   map[string]bool
}

func NewSource(getenv func(string) string, warnings io.Writer) *Source {
	return &Source{getenv: getenv, warnings: warnings, warned: map[string]bool{}}
}

var process = NewSource(os.Getenv, os.Stderr)

func Lookup(suffix string) (string, error) { return process.Lookup(suffix) }

func (s *Source) Lookup(suffix string) (string, error) {
	name, legacy := Name(suffix), LegacyName(suffix)
	value, legacyValue := s.getenv(name), s.getenv(legacy)
	switch {
	case value != "" && legacyValue != "" && value != legacyValue:
		return "", fmt.Errorf("set only %s; %s is deprecated and differs", name, legacy)
	case value != "":
		return value, nil
	case legacyValue != "":
		s.warnOnce(name, legacy)
		return legacyValue, nil
	}
	return "", nil
}

func (s *Source) warnOnce(name, legacy string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.warned[legacy] {
		return
	}
	s.warned[legacy] = true
	fmt.Fprintf(s.warnings, "%s is deprecated; use %s\n", legacy, name)
}
