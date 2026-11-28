package gitimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewReferenceVo(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expected      ReferenceVo
		expectedError error
	}{
		{
			name:     "owner/repo shorthand",
			input:    "vercel-labs/agent-skills",
			expected: ReferenceVo{URL: "https://github.com/vercel-labs/agent-skills.git", Owner: "vercel-labs", Repository: "agent-skills"},
		},
		{
			name:     "web address",
			input:    "https://github.com/vercel-labs/agent-skills",
			expected: ReferenceVo{URL: "https://github.com/vercel-labs/agent-skills.git", Owner: "vercel-labs", Repository: "agent-skills"},
		},
		{
			name:     "web address of a branch and sub-folder",
			input:    "https://github.com/o/r/tree/main/skills",
			expected: ReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r", Ref: "main", Subpath: "skills"},
		},
		{
			name:     "web address of a branch",
			input:    "https://github.com/o/r/tree/dev/",
			expected: ReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r", Ref: "dev"},
		},
		{
			name:     "git clone URL",
			input:    "https://github.com/o/r.git",
			expected: ReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r"},
		},
		{
			name:     "ssh address",
			input:    "git@github.com:o/r.git",
			expected: ReferenceVo{URL: "git@github.com:o/r.git", Owner: "o", Repository: "r"},
		},
		{
			name:     "local file URL",
			input:    "file:///srv/git/team/skills.git",
			expected: ReferenceVo{URL: "file:///srv/git/team/skills.git", Owner: "team", Repository: "skills"},
		},
		{name: "not a reference", input: "just words here", expectedError: ErrInvalidReference},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			reference, err := NewReferenceVo(testCase.input)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, testCase.expected, reference)
		})
	}
}

func TestReferenceVo_Names(t *testing.T) {
	reference := ReferenceVo{Owner: "vercel-labs", Repository: "agent-skills"}

	assert.Equal(t, "vercel-labs/agent-skills", reference.DisplayName())
	assert.Equal(t, "vercel-labs__agent-skills", reference.CacheKey())
}
