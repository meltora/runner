//go:build !linux

package pty

import (
	"errors"
	"os"
)

var errUnsupported = errors.New("the setup-token sign-in helper runs only on Linux")

func Open() (*os.File, *os.File, error) {
	return nil, nil, errUnsupported
}

func Size(*os.File) (uint16, uint16, error) {
	return 0, 0, errUnsupported
}

func SetSize(*os.File, uint16, uint16) error {
	return errUnsupported
}

func MakeRaw(*os.File) (func() error, error) {
	return nil, errUnsupported
}
