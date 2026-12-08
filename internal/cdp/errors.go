package cdp

import (
	"errors"
	"strconv"
)

var (
	ErrMethodNotAllowed = errors.New("cdp: method not allowed")
	ErrMessageTooLarge  = errors.New("cdp: message too large")
	ErrProtocol         = errors.New("cdp: malformed message")
	ErrClosed           = errors.New("cdp: connection closed")
	ErrEventOverflow    = errors.New("cdp: event queue overflow")
)

type Error struct {
	Code int
}

func (e *Error) Error() string {
	return "cdp: protocol error " + strconv.Itoa(e.Code)
}
