package source_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/source"
)

func TestResolvedFileSourceOpensCanonicalPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	realPath := filepath.Join(dir, "real.log")
	if err := os.WriteFile(realPath, []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write real file: %v", err)
	}

	src := source.NewResolvedFileSource("logs/access.log", realPath)
	if src.Name() != "logs/access.log" {
		t.Errorf("Name() = %q, want display name preserved", src.Name())
	}

	rc, err := src.Open(context.Background())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	data, err := io.ReadAll(rc)
	closeErr := rc.Close()
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if closeErr != nil {
		t.Fatalf("Close() error = %v", closeErr)
	}
	if string(data) != "hello\n" {
		t.Errorf("content = %q, want hello", data)
	}
}

func TestResolvedFileSourceRejectsSymlinkSwap(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("O_NOFOLLOW is not available on Windows")
	}

	dir := t.TempDir()
	outsideDir := t.TempDir()
	realPath := filepath.Join(dir, "real.log")
	secretPath := filepath.Join(outsideDir, "secret.log")
	if err := os.WriteFile(realPath, []byte("safe\n"), 0o644); err != nil {
		t.Fatalf("write real file: %v", err)
	}
	if err := os.WriteFile(secretPath, []byte("secret\n"), 0o644); err != nil {
		t.Fatalf("write secret file: %v", err)
	}

	src := source.NewResolvedFileSource(realPath, realPath)

	if err := os.Remove(realPath); err != nil {
		t.Fatalf("remove real file: %v", err)
	}
	if err := os.Symlink(secretPath, realPath); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	rc, err := src.Open(context.Background())
	if err == nil {
		_ = rc.Close()
		t.Fatal("Open() followed a swapped symlink, want error")
	}
}
