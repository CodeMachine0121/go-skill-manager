package skill

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// TypedInputPhrase replaces argument placeholders when a slash command becomes a skill.
const TypedInputPhrase = "the text the user wrote with the request"

// GeneratedNameSeparator joins a bundle name and a command name into a generated skill name.
const GeneratedNameSeparator = "--"

var (
	placeholderPattern = regexp.MustCompile(`\$ARGUMENTS(\[\d+\])?|\$[0-9]|\$[A-Z][A-Z0-9_]*`)
	nameCleanupPattern = regexp.MustCompile(`[^a-z0-9]+`)
)

// CommandDomain is a slash command from an assistant bundle.
type CommandDomain struct {
	name     string
	content  []byte
	document DocumentDomain
}

// NewCommandDomain parses a slash-command file named name (without extension).
func NewCommandDomain(name string, content []byte) (CommandDomain, error) {
	document, err := NewDocumentDomain(content)
	if err != nil {
		return CommandDomain{}, fmt.Errorf("command %s: %w", name, err)
	}
	return CommandDomain{name: name, content: content, document: document}, nil
}

// Fingerprint identifies the command's exact content, so a skill made from it can tell when it changed.
func (command CommandDomain) Fingerprint() string {
	sum := sha256.Sum256(command.content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// NewCommandFileDomain reads the slash-command file at path; the command is named after the file.
func NewCommandFileDomain(path string) (CommandDomain, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return CommandDomain{}, fmt.Errorf("read slash command %s: %w", path, err)
	}
	return NewCommandDomain(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), content)
}

// Description returns the command's stated description, or its first line of text.
func (command CommandDomain) Description() string {
	if command.document.Description() != "" {
		return command.document.Description()
	}
	for _, line := range strings.Split(command.document.body, "\n") {
		trimmed := strings.TrimSpace(strings.TrimLeft(line, "# "))
		if trimmed != "" {
			return trimmed
		}
	}
	return "Run the " + command.name + " command"
}

// GeneratedName returns the skill name this command becomes inside bundle.
func (command CommandDomain) GeneratedName(bundle string) string {
	return sanitizeName(bundle) + GeneratedNameSeparator + sanitizeName(command.name)
}

// ToDocument turns the command into a skill document inside bundle.
func (command CommandDomain) ToDocument(bundle string) (DocumentDomain, error) {
	name, err := NewNameVo(command.GeneratedName(bundle))
	if err != nil {
		return DocumentDomain{}, err
	}
	frontmatter := "name: " + name.String() + "\ndescription: " + strconv.Quote(command.Description()) + "\n"
	body := command.document.body
	if placeholderPattern.MatchString(body) {
		body = "Act on " + TypedInputPhrase + ".\n\n" + placeholderPattern.ReplaceAllString(body, TypedInputPhrase)
	}
	var content bytes.Buffer
	content.WriteString(frontmatterDelimiter + "\n")
	content.WriteString(frontmatter)
	content.WriteString(frontmatterDelimiter + "\n")
	content.WriteString(body)
	return NewDocumentDomain(content.Bytes())
}

func sanitizeName(value string) string {
	return strings.Trim(nameCleanupPattern.ReplaceAllString(strings.ToLower(value), "-"), "-")
}
