// Package relay runs a plugin's automatic action on behalf of an assistant whose calls and answers differ from
// Claude Code's: it translates the assistant's call into the form the plugin author wrote for, runs the author's
// command, and translates the result back. It runs only when an assistant invokes it, never while the library is
// being managed.
package relay
