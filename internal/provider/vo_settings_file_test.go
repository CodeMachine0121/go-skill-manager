package provider

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSettingsFileVo_With(t *testing.T) {
	developerFile := "{\n    \"permissions\": {\"allow\": [\"Bash(make check && make test)\"]},\n    \"model\": \"opus\",\n    \"env\": {\"A\": \"<b>\"}\n}\n"
	tests := []struct {
		name     string
		content  string
		key      string
		value    string
		expected string
	}{
		{name: "adds a member after the developer's, in their indentation", content: developerFile, key: "hooks", value: `{"Stop":[{"hooks":[{"command":"a && b"}]}]}`,
			expected: "{\n    \"permissions\": {\"allow\": [\"Bash(make check && make test)\"]},\n    \"model\": \"opus\",\n    \"env\": {\"A\": \"<b>\"},\n" +
				"    \"hooks\": {\n        \"Stop\": [\n            {\n                \"hooks\": [\n                    {\n                        \"command\": \"a && b\"\n" +
				"                    }\n                ]\n            }\n        ]\n    }\n}\n"},
		{name: "replaces only the member's value", content: "{\n  \"b\": 1,\n  \"hooks\": {\"x\": 1},\n  \"a\": \"&&\"\n}\n", key: "hooks", value: `{"y":2}`,
			expected: "{\n  \"b\": 1,\n  \"hooks\": {\n    \"y\": 2\n  },\n  \"a\": \"&&\"\n}\n"},
		{name: "an equal value leaves the file as written", content: "{\"hooks\":{ \"x\" : 1 },\"a\":\"\\u0026\"}", key: "hooks", value: `{"x":1}`,
			expected: "{\"hooks\":{ \"x\" : 1 },\"a\":\"\\u0026\"}"},
		{name: "removes a middle member", content: "{\n  \"a\": 1,\n  \"hooks\": {},\n  \"b\": 2\n}\n", key: "hooks",
			expected: "{\n  \"a\": 1,\n  \"b\": 2\n}\n"},
		{name: "removes the first member", content: "{\n  \"hooks\": {},\n  \"b\": 2\n}\n", key: "hooks",
			expected: "{\n  \"b\": 2\n}\n"},
		{name: "removes the only member", content: "{\n  \"hooks\": {}\n}\n", key: "hooks", expected: "{}\n"},
		{name: "removing a missing member changes nothing", content: "{ \"a\" : 1 }", key: "hooks", expected: "{ \"a\" : 1 }"},
		{name: "adds to an empty object", content: "{}\n", key: "hooks", value: `{"x":1}`, expected: "{\n  \"hooks\": {\n    \"x\": 1\n  }\n}\n"},
		{name: "starts an empty file", content: "", key: "hooks", value: `{"x":1}`, expected: "{\n  \"hooks\": {\n    \"x\": 1\n  }\n}\n"},
		{name: "an empty file stays empty without the member", content: "", key: "hooks", expected: ""},
		{name: "keeps numbers as written", content: "{}", key: "hooks", value: `{"timeout":1.50}`, expected: "{\n  \"hooks\": {\n    \"timeout\": 1.50\n  }\n}"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var value json.RawMessage
			if testCase.value != "" {
				value = json.RawMessage(testCase.value)
			}

			content, err := settingsFileVo{content: []byte(testCase.content)}.With(testCase.key, value)

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, string(content))
			if testCase.expected != "" {
				assert.True(t, json.Valid(content))
			}
		})
	}
}

func TestSettingsFileVo_WithSettingsThatAreNotAnObject(t *testing.T) {
	_, err := settingsFileVo{content: []byte("[1, 2]")}.With("hooks", json.RawMessage(`{}`))

	assert.ErrorIs(t, err, ErrSettingsUnreadable)
}
