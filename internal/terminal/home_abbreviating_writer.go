package terminal

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
)

// HomeAbbreviatingWriter shows paths under the home folder as ~/…, which keeps messages short and readable.
// Only text followed by a path separator is replaced, so a sibling such as /home/dev-old is left alone.
type HomeAbbreviatingWriter struct {
	writer io.Writer
	prefix []byte
}

// NewHomeAbbreviatingWriter writes to writer, abbreviating home.
func NewHomeAbbreviatingWriter(writer io.Writer, home string) *HomeAbbreviatingWriter {
	return &HomeAbbreviatingWriter{writer: writer, prefix: []byte(filepath.Clean(home) + string(filepath.Separator))}
}

// Write writes p with the home folder abbreviated; it reports len(p) so callers see their own byte count.
func (abbreviating *HomeAbbreviatingWriter) Write(p []byte) (int, error) {
	if _, err := abbreviating.writer.Write(bytes.ReplaceAll(p, abbreviating.prefix, []byte("~"+string(filepath.Separator)))); err != nil {
		return 0, fmt.Errorf("write output: %w", err)
	}
	return len(p), nil
}
