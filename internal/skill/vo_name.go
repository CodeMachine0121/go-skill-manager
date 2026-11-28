package skill

import (
	"fmt"
	"regexp"
)

const maximumNameLength = 64

var namePattern = regexp.MustCompile(`^[a-z0-9]+(-+[a-z0-9]+)*$`)

// NameVo is a skill name that satisfies the naming rule shared by all assistants.
type NameVo struct {
	value string
}

// NewNameVo validates value and returns it as a NameVo.
func NewNameVo(value string) (NameVo, error) {
	if len(value) == 0 || len(value) > maximumNameLength || !namePattern.MatchString(value) {
		return NameVo{}, fmt.Errorf("%q: %w", value, ErrInvalidName)
	}
	return NameVo{value: value}, nil
}

// String returns the name.
func (name NameVo) String() string {
	return name.value
}
