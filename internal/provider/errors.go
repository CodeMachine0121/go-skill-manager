package provider

import "errors"

// ErrUnknownAssistant means a value is not one of the supported assistants.
var ErrUnknownAssistant = errors.New("unknown assistant: use claude, codex or antigravity")

// ErrAutomaticActionsUnreadable means a plugin's hooks file is not valid.
var ErrAutomaticActionsUnreadable = errors.New("automatic actions cannot be read")

// ErrSettingsUnreadable means an assistant's settings file is not in a form the library can change safely.
var ErrSettingsUnreadable = errors.New("its settings cannot be read")
