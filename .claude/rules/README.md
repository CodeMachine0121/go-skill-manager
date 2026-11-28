# Rules

Implementation rules for this repository: how to structure, name, style and test code.
They contain no product knowledge — that lives in [`DESIGN.md`](../../DESIGN.md).

Adapted from a language-agnostic rule set (`claude-rules`) and specialised for a Go CLI.
Rules that do not apply here (ORM persistence, background jobs, frontend, layered/onion) were intentionally left out.

| File | Covers |
| :--- | :--- |
| [architecture.md](architecture.md) | Directory layout, feature packages, dependency direction, composition root, what gets an interface, no statics in models |
| [naming.md](naming.md) | Role suffixes, model suffixes (`Domain` / `Dto` / `Vo` / `Request`), interface naming, `Proxy` for external resources, file names |
| [code-style.md](code-style.md) | Explicit types, declare-and-assign, behaviour on objects, no helper packages, error handling |
| [testing.md](testing.md) | Test only business behaviour, mock only interfaces with `testify/mock`, real filesystem in a temp `$HOME` |
| [filesystem-safety.md](filesystem-safety.md) | Rules for touching the user's home directory: managed links only, journaled moves, never run against the real `$HOME` in tests |

When a rule collides with reality, **change the rule in the same commit** as the code. Code and rules must not drift.
