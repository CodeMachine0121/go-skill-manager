package gitimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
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
			expected: ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: "https://github.com/vercel-labs/agent-skills.git", Owner: "vercel-labs", Repository: "agent-skills"}},
		},
		{
			name:     "web address",
			input:    "https://github.com/vercel-labs/agent-skills",
			expected: ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: "https://github.com/vercel-labs/agent-skills.git", Owner: "vercel-labs", Repository: "agent-skills"}},
		},
		{
			name:     "web address of a branch and sub-folder",
			input:    "https://github.com/o/r/tree/main/skills",
			expected: ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r", Ref: "main", Subpath: "skills"}},
		},
		{
			name:     "web address of a branch",
			input:    "https://github.com/o/r/tree/dev/",
			expected: ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r", Ref: "dev"}},
		},
		{
			name:     "git clone URL",
			input:    "https://github.com/o/r.git",
			expected: ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r"}},
		},
		{
			name:     "ssh address",
			input:    "git@github.com:o/r.git",
			expected: ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: "git@github.com:o/r.git", Owner: "o", Repository: "r"}},
		},
		{
			name:     "local file URL",
			input:    "file:///srv/git/team/skills.git",
			expected: ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: "file:///srv/git/team/skills.git", Owner: "team", Repository: "skills"}},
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
	reference := ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{Owner: "vercel-labs", Repository: "agent-skills"}}

	assert.Equal(t, "vercel-labs/agent-skills", reference.DisplayName())
	assert.Equal(t, "vercel-labs__agent-skills", reference.CacheKey())
}

func TestReferenceVo_CacheKey(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		ref      string
		expected string
	}{
		{name: "GitHub keeps the name it always had", input: "vercel-labs/agent-skills", expected: "vercel-labs__agent-skills"},
		{name: "a GitHub address", input: "https://github.com/vercel-labs/agent-skills", expected: "vercel-labs__agent-skills"},
		{name: "another host is part of the name", input: "https://gitlab.com/vercel-labs/agent-skills", expected: "gitlab.com__vercel-labs__agent-skills"},
		{name: "an ssh address of another host", input: "git@gitlab.com:vercel-labs/agent-skills.git", expected: "gitlab.com__vercel-labs__agent-skills"},
		{name: "a pinned ref is part of the name", input: "vercel-labs/agent-skills", ref: "release/v1", expected: "vercel-labs__agent-skills@release_v1"},
		{name: "a ref in a web address", input: "https://github.com/vercel-labs/agent-skills/tree/v2/skills", expected: "vercel-labs__agent-skills@v2"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			reference, err := NewReferenceVo(testCase.input)
			require.NoError(t, err)
			if testCase.ref != "" {
				reference.Ref = testCase.ref
			}

			assert.Equal(t, testCase.expected, reference.CacheKey())
			assert.Equal(t, "vercel-labs__agent-skills", reference.LegacyCacheKey())
		})
	}
}

func TestReferenceVo_SameRepository(t *testing.T) {
	tests := []struct {
		name     string
		left     string
		right    string
		expected bool
	}{
		{name: "web address and ssh address", left: "https://github.com/owner/repo.git", right: "git@github.com:owner/repo.git", expected: true},
		{name: "letter case and trailing .git", left: "https://github.com/Owner/Repo", right: "https://github.com/owner/repo.git", expected: true},
		{name: "a user in the address", left: "https://user@github.com/owner/repo.git", right: "https://github.com/owner/repo", expected: true},
		{name: "another scheme", left: "http://github.com/owner/repo", right: "https://github.com/owner/repo", expected: true},
		{name: "another repository", left: "https://github.com/owner/repo", right: "https://github.com/owner/other", expected: false},
		{name: "another host", left: "https://github.com/owner/repo", right: "https://gitlab.com/owner/repo", expected: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: testCase.left}}.SameRepository(ReferenceVo{RepositoryReferenceVo: hub.RepositoryReferenceVo{URL: testCase.right}}))
		})
	}
}

func TestBundlePlaceVo(t *testing.T) {
	tests := []struct {
		name             string
		place            BundlePlaceVo
		expectedKey      string
		expectedDescribe string
		expectedVersion  string
	}{
		{name: "a repository", place: NewBundlePlaceVo("https://github.com/bob/tdd.git", "", ""),
			expectedKey: "bob__tdd", expectedDescribe: "bob/tdd", expectedVersion: "the latest version"},
		{name: "a folder at a tag", place: NewBundlePlaceVo("https://github.com/bob/tdd.git", "release/v1", "plugins/tdd"),
			expectedKey: "bob__tdd@release_v1", expectedDescribe: "bob/tdd (plugins/tdd) @ release/v1", expectedVersion: "release/v1"},
		{name: "a commit", place: NewBundlePlaceVo("https://github.com/bob/tdd.git", "0123456789abcdef0123456789abcdef01234567", ""),
			expectedKey: "bob__tdd@0123456789abcdef0123456789abcdef01234567", expectedDescribe: "bob/tdd @ 0123456", expectedVersion: "0123456"},
		{name: "an address this tool cannot parse", place: NewBundlePlaceVo("ftp://host/x/tool.git", "", ""),
			expectedKey: "host__repository__tool", expectedDescribe: "repository/tool", expectedVersion: "the latest version"},
		{name: "the marketplace itself", place: BundlePlaceVo{Folder: "/cache/m", URL: "https://github.com/a/m.git"},
			expectedKey: "a__m", expectedDescribe: "this repository", expectedVersion: "the latest version"},
		{name: "a folder of the marketplace", place: BundlePlaceVo{Folder: "/cache/m/plugins/a", URL: "https://github.com/a/m.git", Subpath: "plugins/a"},
			expectedKey: "a__m", expectedDescribe: "plugins/a in this repository", expectedVersion: "the latest version"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expectedKey, testCase.place.CacheKey())
			assert.Equal(t, testCase.expectedDescribe, testCase.place.Describe())
			assert.Equal(t, testCase.expectedVersion, testCase.place.Version())
		})
	}
}
