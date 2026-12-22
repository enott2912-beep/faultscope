package source_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/source"
)

func readAsConsumer(r io.Reader) (string, error) {
	scanner := bufio.NewScanner(r)
	var b strings.Builder
	for scanner.Scan() {
		b.WriteString(scanner.Text())
		b.WriteByte('\n')
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return b.String(), nil
}

func TestFileSource(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "access.log")
	txtPath := filepath.Join(tmpDir, "access.txt")
	csvPath := filepath.Join(tmpDir, "access.csv")
	wantContent := "127.0.0.1 - - [01/Mar/2025:10:00:00 +0000] \"GET /health HTTP/1.1\" 200 12\n"
	if err := os.WriteFile(logPath, []byte(wantContent), 0o644); err != nil {
		t.Fatalf("write log fixture: %v", err)
	}
	if err := os.WriteFile(txtPath, []byte(wantContent), 0o644); err != nil {
		t.Fatalf("write txt fixture: %v", err)
	}
	if err := os.WriteFile(csvPath, []byte("a,b\n"), 0o644); err != nil {
		t.Fatalf("write csv fixture: %v", err)
	}

	t.Run("reads regular .log file through io.Reader", func(t *testing.T) {
		t.Parallel()

		src := source.NewFileSource(logPath)
		rc, err := src.Open(context.Background())
		if err != nil {
			t.Fatalf("Open() unexpected error: %v", err)
		}
		defer func() { _ = rc.Close() }()

		got, err := readAsConsumer(rc)
		if err != nil {
			t.Fatalf("read stream: %v", err)
		}
		if got != wantContent {
			t.Fatalf("content = %q, want %q", got, wantContent)
		}
	})

	t.Run("reads regular .txt file through io.Reader", func(t *testing.T) {
		t.Parallel()

		src := source.NewFileSource(txtPath)
		rc, err := src.Open(context.Background())
		if err != nil {
			t.Fatalf("Open() unexpected error: %v", err)
		}
		defer func() { _ = rc.Close() }()

		got, err := readAsConsumer(rc)
		if err != nil {
			t.Fatalf("read stream: %v", err)
		}
		if got != wantContent {
			t.Fatalf("content = %q, want %q", got, wantContent)
		}
	})

	t.Run("unsupported file extension returns ErrUnsupportedFileExtension", func(t *testing.T) {
		t.Parallel()

		src := source.NewFileSource(csvPath)
		rc, err := src.Open(context.Background())
		if err == nil {
			_ = rc.Close()
			t.Fatal("Open() expected error for unsupported extension, got nil")
		}
		if !errors.Is(err, source.ErrUnsupportedFileExtension) {
			t.Fatalf("Open() error = %v, want %v", err, source.ErrUnsupportedFileExtension)
		}
	})

	t.Run("missing file returns os.ErrNotExist", func(t *testing.T) {
		t.Parallel()

		src := source.NewFileSource(filepath.Join(tmpDir, "missing.log"))
		rc, err := src.Open(context.Background())
		if err == nil {
			_ = rc.Close()
			t.Fatal("Open() expected error for missing file, got nil")
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Open() error = %v, want os.ErrNotExist", err)
		}
	})

	t.Run("directory path returns ErrIsDirectory", func(t *testing.T) {
		t.Parallel()

		src := source.NewFileSource(tmpDir)
		rc, err := src.Open(context.Background())
		if err == nil {
			_ = rc.Close()
			t.Fatal("Open() expected error for directory, got nil")
		}
		if !errors.Is(err, source.ErrIsDirectory) {
			t.Fatalf("Open() error = %v, want %v", err, source.ErrIsDirectory)
		}
	})

	t.Run("canceled context fails early", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		src := source.NewFileSource(logPath)
		rc, err := src.Open(ctx)
		if err == nil {
			_ = rc.Close()
			t.Fatal("Open() expected context.Canceled, got nil")
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Open() error = %v, want context.Canceled", err)
		}
	})
}

func TestExpandGlob(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	nestedDir := filepath.Join(tmpDir, "2025", "03")
	fakeLogDir := filepath.Join(tmpDir, "dir_matching.log")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	if err := os.MkdirAll(fakeLogDir, 0o755); err != nil {
		t.Fatalf("mkdir fakeLogDir: %v", err)
	}

	files := map[string]string{
		filepath.Join(tmpDir, "b.txt"):     "line-b\n",
		filepath.Join(tmpDir, "a.log"):     "line-a\n",
		filepath.Join(tmpDir, "notes.csv"): "ignore\n",
		filepath.Join(nestedDir, "c.log"):  "line-c\n",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	t.Run("wildcard glob matches supported .log and .txt files in sorted order and skips others", func(t *testing.T) {
		t.Parallel()

		sources, err := source.ExpandGlob(filepath.Join(tmpDir, "*"))
		if err != nil {
			t.Fatalf("ExpandGlob() unexpected error: %v", err)
		}
		if len(sources) != 2 {
			t.Fatalf("len(sources) = %d, want 2", len(sources))
		}
		if sources[0].Name() != filepath.Join(tmpDir, "a.log") || sources[1].Name() != filepath.Join(tmpDir, "b.txt") {
			t.Fatalf("unexpected order: %q, %q", sources[0].Name(), sources[1].Name())
		}
	})

	t.Run("recursive ** glob finds nested .log and .txt files", func(t *testing.T) {
		t.Parallel()

		sources, err := source.ExpandGlob(filepath.Join(tmpDir, "**", "*"))
		if err != nil {
			t.Fatalf("ExpandGlob() unexpected error: %v", err)
		}
		if len(sources) != 3 {
			t.Fatalf("len(sources) = %d, want 3", len(sources))
		}
	})

	t.Run("no matches returns ErrNoGlobMatches", func(t *testing.T) {
		t.Parallel()

		_, err := source.ExpandGlob(filepath.Join(tmpDir, "*.parquet"))
		if !errors.Is(err, source.ErrNoGlobMatches) {
			t.Fatalf("ExpandGlob() error = %v, want %v", err, source.ErrNoGlobMatches)
		}
	})

	t.Run("malformed glob returns ErrInvalidGlobPattern", func(t *testing.T) {
		t.Parallel()

		_, err := source.ExpandGlob(filepath.Join(tmpDir, "[unclosed"))
		if !errors.Is(err, source.ErrInvalidGlobPattern) {
			t.Fatalf("ExpandGlob() error = %v, want %v", err, source.ErrInvalidGlobPattern)
		}
	})
}

func TestHTTPSource(t *testing.T) {
	t.Parallel()

	wantBody := "10.0.0.1 - - [02/Mar/2025:12:00:00 +0000] \"POST /api/login HTTP/1.1\" 500 84\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/access.log":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(wantBody))
		case "/missing.log":
			http.Error(w, "not found", http.StatusNotFound)
		default:
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)

	t.Run("200 OK streams response body through io.Reader", func(t *testing.T) {
		t.Parallel()

		src := source.NewHTTPSource(srv.URL+"/access.log", srv.Client())
		rc, err := src.Open(context.Background())
		if err != nil {
			t.Fatalf("Open() unexpected error: %v", err)
		}
		defer func() { _ = rc.Close() }()

		got, err := readAsConsumer(rc)
		if err != nil {
			t.Fatalf("readAsConsumer() error: %v", err)
		}
		if got != wantBody {
			t.Fatalf("body = %q, want %q", got, wantBody)
		}
	})

	t.Run("404 Not Found returns ErrUnexpectedHTTPStatus", func(t *testing.T) {
		t.Parallel()

		src := source.NewHTTPSource(srv.URL+"/missing.log", srv.Client())
		rc, err := src.Open(context.Background())
		if err == nil {
			_ = rc.Close()
			t.Fatal("Open() expected error for 404, got nil")
		}
		if !errors.Is(err, source.ErrUnexpectedHTTPStatus) {
			t.Fatalf("Open() error = %v, want %v", err, source.ErrUnexpectedHTTPStatus)
		}
	})

	t.Run("500 Internal Server Error returns ErrUnexpectedHTTPStatus", func(t *testing.T) {
		t.Parallel()

		src := source.NewHTTPSource(srv.URL+"/boom", srv.Client())
		rc, err := src.Open(context.Background())
		if err == nil {
			_ = rc.Close()
			t.Fatal("Open() expected error for 500, got nil")
		}
		if !errors.Is(err, source.ErrUnexpectedHTTPStatus) {
			t.Fatalf("Open() error = %v, want %v", err, source.ErrUnexpectedHTTPStatus)
		}
	})

	t.Run("canceled context returns error", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		src := source.NewHTTPSource(srv.URL+"/access.log", srv.Client())
		rc, err := src.Open(ctx)
		if err == nil {
			_ = rc.Close()
			t.Fatal("Open() expected error for canceled context, got nil")
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Open() error = %v, want context.Canceled", err)
		}
	})
}

func TestResolve(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	singleFile := filepath.Join(tmpDir, "one.log")
	bracketFile := filepath.Join(tmpDir, "literal[1].log")
	if err := os.WriteFile(singleFile, []byte("1\n"), 0o644); err != nil {
		t.Fatalf("write singleFile: %v", err)
	}
	if err := os.WriteFile(bracketFile, []byte("2\n"), 0o644); err != nil {
		t.Fatalf("write bracketFile: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("remote\n"))
	}))
	t.Cleanup(srv.Close)

	tests := []struct {
		name      string
		rawPath   string
		wantCount int
		wantErr   error
	}{
		{
			name:      "resolves local file",
			rawPath:   singleFile,
			wantCount: 1,
		},
		{
			name:      "resolves existing file with bracket in name literally",
			rawPath:   bracketFile,
			wantCount: 1,
		},
		{
			name:      "resolves glob pattern to multiple files",
			rawPath:   filepath.Join(tmpDir, "*.log"),
			wantCount: 2,
		},
		{
			name:      "resolves HTTP URL",
			rawPath:   srv.URL + "/logs.txt",
			wantCount: 1,
		},
		{
			name:    "rejects unsupported URI scheme",
			rawPath: "ftp://example.com/access.log",
			wantErr: source.ErrUnsupportedScheme,
		},
		{
			name:    "rejects HTTP URL without host",
			rawPath: "http:///missing-host",
			wantErr: source.ErrInvalidURL,
		},
		{
			name:    "rejects empty source path",
			rawPath: "   ",
			wantErr: source.ErrEmptySourcePath,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := source.Resolve(tc.rawPath, source.WithHTTPClient(srv.Client()))
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Resolve() error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve() unexpected error: %v", err)
			}
			if len(got) != tc.wantCount {
				t.Fatalf("len(Resolve()) = %d, want %d", len(got), tc.wantCount)
			}
		})
	}
}
