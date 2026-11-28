package skill

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewNameVo(t *testing.T) {
	tests := []struct {
		name          string
		value         string
		expectedError error
	}{
		{name: "lowercase words joined by hyphens", value: "my-notes"},
		{name: "digits are allowed", value: "pdf2"},
		{name: "generated bundle command names use a double hyphen", value: "sdd-skills--review"},
		{name: "64 characters is the limit", value: strings.Repeat("a", 64)},
		{name: "65 characters is too long", value: strings.Repeat("a", 65), expectedError: ErrInvalidName},
		{name: "capitals and spaces are refused", value: "My Notes", expectedError: ErrInvalidName},
		{name: "a leading hyphen is refused", value: "-notes", expectedError: ErrInvalidName},
		{name: "a trailing hyphen is refused", value: "notes-", expectedError: ErrInvalidName},
		{name: "an empty name is refused", value: "", expectedError: ErrInvalidName},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			name, err := NewNameVo(testCase.value)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, testCase.value, name.String())
		})
	}
}
