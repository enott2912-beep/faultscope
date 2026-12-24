package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/enott2912-beep/faultscope/internal/exitcode"
)

type FileSource struct {
	path     string
	openPath string
}

func NewFileSource(path string) *FileSource {
	return &FileSource{path: path}
}

func NewResolvedFileSource(name, canonicalPath string) *FileSource {
	return &FileSource{path: name, openPath: canonicalPath}
}

func (s *FileSource) Name() string {
	return s.path
}

func (s *FileSource) Open(ctx context.Context) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	target := s.path
	open := os.Open
	if s.openPath != "" {
		target = s.openPath
		open = openNoFollow
	}

	f, err := open(target)
	if err != nil {
		wrapped := fmt.Errorf("open file %q: %w", s.path, err)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			return nil, exitcode.WrapUsage(wrapped)
		}
		return nil, wrapped
	}

	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("stat file %q: %w", s.path, err)
	}

	if info.IsDir() {
		_ = f.Close()
		return nil, fmt.Errorf("%w: %s", ErrIsDirectory, s.path)
	}

	if !isSupportedLocalFile(s.path) {
		_ = f.Close()
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedFileExtension, s.path)
	}

	return f, nil
}
