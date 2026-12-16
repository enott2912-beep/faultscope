package source

import (
	"context"
	"fmt"
	"io"
	"os"
)

type FileSource struct {
	path string
}

func NewFileSource(path string) *FileSource {
	return &FileSource{path: path}
}

func (s *FileSource) Name() string {
	return s.path
}

func (s *FileSource) Open(ctx context.Context) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	f, err := os.Open(s.path)
	if err != nil {
		return nil, fmt.Errorf("open file %q: %w", s.path, err)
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
