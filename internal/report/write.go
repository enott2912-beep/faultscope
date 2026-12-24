package report

import (
	"errors"
	"fmt"
	"os"

	"github.com/enott2912-beep/faultscope/internal/exitcode"
)

var ErrOutputExists = exitcode.Usage("output file already exists")

func WriteFile(path string, data []byte) (err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%w: %s", ErrOutputExists, path)
		}
		return fmt.Errorf("create output file %q: %w", path, err)
	}

	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(path)
		}
	}()

	if _, err = f.Write(data); err != nil {
		return fmt.Errorf("write output file %q: %w", path, err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("close output file %q: %w", path, err)
	}
	return nil
}
