# Testing

## Principles

- **Test business behaviour.** Given an input, assert the business result: which skills are in the hub, which links exist, what `ls` reports. Do not assert which private functions were called.
- Drive the subject only through **exported methods**. Refactoring internals must not break tests.
- Do not test cobra, Bubble Tea, git or the standard library themselves.
- **Table-driven tests with `t.Run`**, one case per input/output pair. Cover the happy path and the edge and error cases.

## Where the weight goes

| Level | What | Dependencies |
| :--- | :--- | :--- |
| **Use case** (`usecase_test.go`) — most tests live here | Every flow in `DESIGN.md`: adopt real dir vs symlink vs git repo, import, link / unlink, name collisions, rollback | Proxies / repositories → **mock**. Filesystem → **real, under `t.TempDir()`**. Internal components → **real instances** |
| **Domain model** (`domain_test.go`) | Frontmatter normalisation, link planning, detection rules | None — pure input/output |
| **CLI** (`cli_test.go`) | Flag parsing, `--json` shape, exit codes | Use case built with mocks; output captured from an injected writer |
| **End-to-end** (`test/`) | Build the binary and run real commands against a temp `$HOME` populated from `testdata/` | Real everything except network (use a local bare git repo instead of GitHub) |

## Mocking

- **Only interfaces are mocked, and only with `github.com/stretchr/testify/mock`.**
- **No hand-written fakes.** No `fakeRegistryRepository`, no in-memory stand-ins with their own logic. A hand-written mock is acceptable only if it embeds `mock.Mock` and every method body is just `m.Called(...)`.
- Mocks sit only at the outermost boundary: git, network, the registry file, clock.
- The registry is mocked in `hub`'s own tests. Features built on top of `hub` (`adoption`, `gitimport`, `inventory`, CLI, TUI) drive the real library, so their tests use the real `registrystore.RegistryRepository` on a file under `t.TempDir()` — the registry is part of the library state those flows read back.
- The filesystem is **not** mocked. It is the domain of this tool; tests run against a real temporary directory tree so symlinks, moves and permissions behave for real.

## Filesystem tests

- Every test that touches the filesystem builds its own root: `home := t.TempDir()`, and passes it to the code as the home directory.
- **Never** read or write the real `$HOME`. See [filesystem-safety.md](filesystem-safety.md).
- Populate fixtures by copying from `testdata/` into the temp root; never modify `testdata/` in place.
- Assert final state on disk (`os.Lstat`, `os.Readlink`), not intermediate steps.
- Use golden files (`testdata/golden/*.txt`, updated with `go test ./... -update`) for `ls` and report output.

## Tools and layout

- Assertions: `testify/assert` and `testify/require` (`require` when the test cannot continue).
- Tests are in the **same package** as the code (to use the unexported interfaces and their mocks). They still only call exported methods.
- Each `t.Run` creates its own mocks and its own temp directory.
- `make test` runs `go test -race ./...`.

## Template

```go
package adoption

func TestAdoptionUseCase_Adopt(t *testing.T) {
	tests := []struct {
		name           string
		arrange        func(t *testing.T, home string)
		request        AdoptionRequest
		expectedError  error
		assertOnDisk   func(t *testing.T, home string)
	}{
		{
			name: "moves a real Claude skill directory into the hub and links it back",
			arrange: func(t *testing.T, home string) {
				copyFixture(t, "testdata/skills/plain", filepath.Join(home, ".claude/skills/my-notes"))
			},
			request: AdoptionRequest{SkillName: "my-notes"},
			assertOnDisk: func(t *testing.T, home string) {
				target, err := os.Readlink(filepath.Join(home, ".claude/skills/my-notes"))
				require.NoError(t, err)
				assert.Equal(t, filepath.Join(home, ".skills/my-notes"), target)
			},
		},
		{
			name:          "fails when no provider has the skill",
			request:       AdoptionRequest{SkillName: "missing"},
			expectedError: ErrSkillNotFound,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			home := t.TempDir()
			if testCase.arrange != nil {
				testCase.arrange(t, home)
			}
			registry := new(MockRegistryRepository)
			registry.On("Save", mock.Anything, mock.Anything).Return(nil).Maybe()
			useCase := NewAdoptionUseCase(provider.NewCatalog(home), registry)

			_, err := useCase.Adopt(context.Background(), testCase.request)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			testCase.assertOnDisk(t, home)
			registry.AssertExpectations(t)
		})
	}
}
```
