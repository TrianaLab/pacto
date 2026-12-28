// Package boundio reads a body whole within a bound and says when it is
// larger, never truncating it in silence.
package boundio

import (
	"errors"
	"fmt"
	"io"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// ErrTooLarge is the error ReadAll wraps when r holds more than max bytes.
var ErrTooLarge = errors.New("larger than its bound")

// ReadAll reads r to EOF, at most max bytes. A reader with more is
// ErrTooLarge. It asks r for one byte past max, so a reader that checks its
// content at EOF (an OCI layer's digest-verifying reader of size max) always
// reaches that check.
func ReadAll(r io.Reader, maxBytes int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxBytes {
		return nil, fmt.Errorf("%w of %s", ErrTooLarge, words.Count(maxBytes, "byte", "bytes"))
	}
	return b, nil
}
