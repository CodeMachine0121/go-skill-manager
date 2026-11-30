package relay

import (
	"errors"
	"fmt"
)

// ErrUnreadableCall means the assistant's call is not valid JSON.
var ErrUnreadableCall = errors.New("the assistant's call cannot be read")

// ErrUnsupportedAssistant means the assistant does not need the relay.
var ErrUnsupportedAssistant = errors.New("this assistant does not use the relay")

// ExitError makes the process end with Code without printing anything more.
type ExitError struct {
	Code int
}

func (err ExitError) Error() string {
	return fmt.Sprintf("exit status %d", err.Code)
}
