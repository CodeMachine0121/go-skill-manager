package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// settingsFileVo is an assistant's settings file as the developer wrote it. Setting or removing one top-level member
// rewrites only that member: every other byte, the order of the other members, their indentation and their escaping
// stay exactly as they were.
type settingsFileVo struct {
	content []byte
}

// settingsMemberVo is where one top-level member sits in the file.
type settingsMemberVo struct {
	key string
	// start is the member's key's opening quote; valueStart and valueEnd bound its value.
	start, valueStart, valueEnd int
	indent                      string
}

// With returns the file with member key set to value, or removed when value is nil. A value equal to the member's
// current one leaves the file untouched.
func (file settingsFileVo) With(key string, value json.RawMessage) ([]byte, error) {
	if len(bytes.TrimSpace(file.content)) == 0 {
		if value == nil {
			return file.content, nil
		}
		return []byte("{\n" + file.member(key, value, "  ", "  ") + "\n}\n"), nil
	}
	members, open, closing, err := file.members()
	if err != nil {
		return nil, err
	}
	unit := "  "
	if len(members) > 0 && members[0].indent != "" {
		unit = members[0].indent
	}
	position := -1
	for index, member := range members {
		if member.key == key {
			position = index
		}
	}
	content := file.content
	switch {
	case position >= 0 && value != nil:
		member := members[position]
		if canonicalFingerprint(content[member.valueStart:member.valueEnd]) == canonicalFingerprint(value) {
			return content, nil
		}
		return splice(content, member.valueStart, member.valueEnd, file.encoded(value, member.indent, unit)), nil
	case position >= 0 && len(members) == 1:
		return splice(content, open+1, closing, ""), nil
	case position > 0:
		return splice(content, members[position-1].valueEnd, members[position].valueEnd, ""), nil
	case position == 0:
		return splice(content, members[0].start, members[1].start, ""), nil
	case value == nil:
		return content, nil
	case len(members) == 0:
		return splice(content, open+1, closing, "\n"+file.member(key, value, unit, unit)+"\n"), nil
	default:
		last := members[len(members)-1]
		return splice(content, last.valueEnd, last.valueEnd, ",\n"+file.member(key, value, last.indent, unit)), nil
	}
}

// members finds the top-level members, the object's opening brace and its closing brace.
func (file settingsFileVo) members() ([]settingsMemberVo, int, int, error) {
	decoder := json.NewDecoder(bytes.NewReader(file.content))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, 0, 0, fmt.Errorf("%w: the settings are not a JSON object", ErrSettingsUnreadable)
	}
	open := bytes.IndexByte(file.content, '{')
	members := []settingsMemberVo{}
	for decoder.More() {
		before := int(decoder.InputOffset())
		token, err := decoder.Token()
		if err != nil {
			return nil, 0, 0, fmt.Errorf("%w: %w", ErrSettingsUnreadable, err)
		}
		key, _ := token.(string)
		start := before + bytes.IndexByte(file.content[before:], '"')
		afterKey := int(decoder.InputOffset())
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, 0, 0, fmt.Errorf("%w: %w", ErrSettingsUnreadable, err)
		}
		valueEnd := int(decoder.InputOffset())
		colon := afterKey + bytes.IndexByte(file.content[afterKey:], ':')
		valueStart := colon + 1 + len(file.content[colon+1:]) - len(bytes.TrimLeft(file.content[colon+1:], " \t\r\n"))
		lineStart := bytes.LastIndexByte(file.content[:start], '\n') + 1
		indent := string(file.content[lineStart:start])
		if strings.TrimSpace(indent) != "" {
			indent = ""
		}
		members = append(members, settingsMemberVo{key: key, start: start, valueStart: valueStart, valueEnd: valueEnd, indent: indent})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, 0, 0, fmt.Errorf("%w: %w", ErrSettingsUnreadable, err)
	}
	closing := int(decoder.InputOffset()) - 1
	return members, open, closing, nil
}

// member writes `"key": value` at indent.
func (file settingsFileVo) member(key string, value json.RawMessage, indent, unit string) string {
	name, _ := json.Marshal(key)
	return indent + string(name) + ": " + file.encoded(value, indent, unit)
}

// encoded indents value to sit at indent, writing &, < and > as they are rather than in JSON's HTML-safe escapes;
// numbers keep the form they were written in.
func (file settingsFileVo) encoded(value json.RawMessage, indent, unit string) string {
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return string(value)
	}
	buffer := &bytes.Buffer{}
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent(indent, unit)
	_ = encoder.Encode(decoded)
	return strings.TrimSuffix(buffer.String(), "\n")
}

// splice replaces content[from:to] with text.
func splice(content []byte, from, to int, text string) []byte {
	result := make([]byte, 0, len(content)+len(text))
	result = append(result, content[:from]...)
	result = append(result, text...)
	return append(result, content[to:]...)
}
