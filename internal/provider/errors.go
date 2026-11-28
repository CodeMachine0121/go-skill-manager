package provider

import "errors"

// ErrUnknownAssistant means a value is not one of the supported assistants.
var ErrUnknownAssistant = errors.New("unknown assistant: use claude, codex or antigravity")
