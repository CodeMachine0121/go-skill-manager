package skill

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const frontmatterDelimiter = "---"

var (
	nameLinePattern = regexp.MustCompile(`(?m)^name:.*$`)
	foreignTools    = map[string]string{
		"Bash":                 "Claude Code",
		"AskUserQuestion":      "Claude Code",
		"TodoWrite":            "Claude Code",
		"WebFetch":             "Claude Code",
		"NotebookEdit":         "Claude Code",
		"apply_patch":          "Codex",
		"exec_command":         "Codex",
		"request_user_input":   "Codex",
		"spawn_agent":          "Codex",
		"update_plan":          "Codex",
		"run_command":          "Antigravity",
		"write_to_file":        "Antigravity",
		"replace_file_content": "Antigravity",
		"view_file":            "Antigravity",
		"ask_question":         "Antigravity",
		"invoke_subagent":      "Antigravity",
	}
	toolWordPattern = regexp.MustCompile(`[A-Za-z_]+`)
)

// DocumentDomain is a parsed SKILL.md: YAML frontmatter plus a markdown body.
type DocumentDomain struct {
	frontmatter    string
	hasFrontmatter bool
	body           string
	name           string
	description    string
}

type frontmatterFields struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// NewDocumentDomain parses the content of a SKILL.md file.
func NewDocumentDomain(content []byte) (DocumentDomain, error) {
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	if !strings.HasPrefix(text, frontmatterDelimiter+"\n") {
		return DocumentDomain{body: text}, nil
	}
	rest := text[len(frontmatterDelimiter)+1:]
	closing := strings.Index(rest, "\n"+frontmatterDelimiter)
	frontmatter := ""
	body := ""
	switch {
	case strings.HasPrefix(rest, frontmatterDelimiter):
		body = strings.TrimPrefix(rest[len(frontmatterDelimiter):], "\n")
	case closing >= 0:
		frontmatter = rest[:closing+1]
		body = strings.TrimPrefix(rest[closing+1+len(frontmatterDelimiter):], "\n")
	default:
		return DocumentDomain{}, fmt.Errorf("unterminated frontmatter: %w", ErrInvalidDocument)
	}
	var fields frontmatterFields
	if err := yaml.Unmarshal([]byte(frontmatter), &fields); err != nil {
		return DocumentDomain{}, fmt.Errorf("%s: %w", err.Error(), ErrInvalidDocument)
	}
	return DocumentDomain{
		frontmatter:    frontmatter,
		hasFrontmatter: true,
		body:           body,
		name:           strings.TrimSpace(fields.Name),
		description:    strings.TrimSpace(fields.Description),
	}, nil
}

// Name returns the name stated in the frontmatter, or "" when none is stated.
func (document DocumentDomain) Name() string {
	return document.name
}

// HasStatedName reports whether the frontmatter states a name.
func (document DocumentDomain) HasStatedName() bool {
	return document.name != ""
}

// Description returns the description stated in the frontmatter.
func (document DocumentDomain) Description() string {
	return document.description
}

// WithName returns a copy whose frontmatter states name, keeping every other line as it was.
func (document DocumentDomain) WithName(name NameVo) DocumentDomain {
	line := "name: " + name.String()
	updated := document
	updated.name = name.String()
	updated.hasFrontmatter = true
	if nameLinePattern.MatchString(document.frontmatter) {
		updated.frontmatter = nameLinePattern.ReplaceAllLiteralString(document.frontmatter, line)
		return updated
	}
	updated.frontmatter = line + "\n" + document.frontmatter
	return updated
}

// MentionedForeignTools lists assistant-specific tool names the body mentions, as "Tool (Assistant)".
func (document DocumentDomain) MentionedForeignTools() []string {
	seen := map[string]bool{}
	for _, word := range toolWordPattern.FindAllString(document.body, -1) {
		if assistant, found := foreignTools[word]; found {
			seen[word+" ("+assistant+")"] = true
		}
	}
	mentions := make([]string, 0, len(seen))
	for mention := range seen {
		mentions = append(mentions, mention)
	}
	sort.Strings(mentions)
	return mentions
}

// Bytes renders the document back to SKILL.md content.
func (document DocumentDomain) Bytes() []byte {
	if !document.hasFrontmatter {
		return []byte(document.body)
	}
	var buffer bytes.Buffer
	buffer.WriteString(frontmatterDelimiter + "\n")
	buffer.WriteString(document.frontmatter)
	buffer.WriteString(frontmatterDelimiter + "\n")
	buffer.WriteString(document.body)
	return buffer.Bytes()
}
