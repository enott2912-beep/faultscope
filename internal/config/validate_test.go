package config_test

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/enott2912-beep/faultscope/internal/config"
)

func TestValidate(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	existingOutput := filepath.Join(tmpDir, "existing.json")
	if err := os.WriteFile(existingOutput, []byte("{}"), 0o644); err != nil {
		t.Fatalf("create existing output fixture: %v", err)
	}

	fileAsDir := filepath.Join(tmpDir, "not_a_dir")
	if err := os.WriteFile(fileAsDir, []byte("x"), 0o644); err != nil {
		t.Fatalf("create file-as-dir fixture: %v", err)
	}

	tests := []struct {
		name    string
		cfg     config.Config
		wantErr error
	}{
		{
			name: "valid configuration (json with full date range)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
				From:   "2025-03-01",
				To:     "2025-03-10",
			},
			wantErr: nil,
		},
		{
			name: "valid configuration (markdown .md without dates)",
			cfg: config.Config{
				Path:   "./logs/*.log",
				Format: config.FormatMarkdown,
				Output: filepath.Join(tmpDir, "report.md"),
			},
			wantErr: nil,
		},
		{
			name: "valid configuration (markdown case-insensitive .MD ext)",
			cfg: config.Config{
				Path:   "https://example.com/access.log",
				Format: config.FormatMarkdown,
				Output: filepath.Join(tmpDir, "report.MD"),
			},
			wantErr: nil,
		},
		{
			name: "mismatched extension (.markdown rejected when strictly .md required)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatMarkdown,
				Output: filepath.Join(tmpDir, "report.markdown"),
			},
			wantErr: config.ErrExtensionMismatch,
		},
		{
			name: "missing --path",
			cfg: config.Config{
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
			},
			wantErr: config.ErrEmptyPath,
		},
		{
			name: "whitespace-only --path",
			cfg: config.Config{
				Path:   "   ",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
			},
			wantErr: config.ErrEmptyPath,
		},
		{
			name: "missing --output",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
			},
			wantErr: config.ErrEmptyOutput,
		},
		{
			name: "unsupported format (xml)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: "xml",
				Output: filepath.Join(tmpDir, "report.xml"),
			},
			wantErr: config.ErrUnsupportedFormat,
		},
		{
			name: "missing format (empty)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: "",
				Output: filepath.Join(tmpDir, "report.json"),
			},
			wantErr: config.ErrUnsupportedFormat,
		},
		{
			name: "mismatched extension (json format with .md file)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.md"),
			},
			wantErr: config.ErrExtensionMismatch,
		},
		{
			name: "mismatched extension (markdown format with .json file)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatMarkdown,
				Output: filepath.Join(tmpDir, "report.json"),
			},
			wantErr: config.ErrExtensionMismatch,
		},
		{
			name: "missing file extension",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report"),
			},
			wantErr: config.ErrExtensionMismatch,
		},
		{
			name: "dotfile without basename (.json)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, ".json"),
			},
			wantErr: config.ErrExtensionMismatch,
		},
		{
			name: "output file already exists",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: existingOutput,
			},
			wantErr: config.ErrOutputAlreadyExists,
		},
		{
			name: "output parent directory does not exist",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "missing_dir", "report.json"),
			},
			wantErr: config.ErrOutputDirNotFound,
		},
		{
			name: "output parent path is a file instead of directory",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(fileAsDir, "report.json"),
			},
			wantErr: config.ErrOutputDirNotFound,
		},
		{
			name: "invalid --from date format",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
				From:   "01-03-2025",
			},
			wantErr: config.ErrInvalidDate,
		},
		{
			name: "invalid --to date format",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
				To:     "2025/03/10",
			},
			wantErr: config.ErrInvalidDate,
		},
		{
			name: "non-existent calendar date",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
				From:   "2025-02-30",
			},
			wantErr: config.ErrInvalidDate,
		},
		{
			name: "from equals to (single-day inclusive range)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
				From:   "2025-03-10",
				To:     "2025-03-10",
			},
			wantErr: nil,
		},
		{
			name: "from greater than to (from > to)",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
				From:   "2025-03-15",
				To:     "2025-03-10",
			},
			wantErr: config.ErrInvalidDateRange,
		},
		{
			name: "only --from provided",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
				From:   "2025-03-01",
			},
			wantErr: nil,
		},
		{
			name: "only --to provided",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.json"),
				To:     "2025-03-10",
			},
			wantErr: nil,
		},
		{
			name: "valid --tui without output",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatMarkdown,
				TUI:    true,
			},
			wantErr: nil,
		},
		{
			name: "valid --tui with output and matching format",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "tui-report.json"),
				From:   "2025-03-01",
				To:     "2025-03-05",
				TUI:    true,
			},
			wantErr: nil,
		},
		{
			name: "invalid --tui missing path",
			cfg: config.Config{
				TUI: true,
			},
			wantErr: config.ErrEmptyPath,
		},
		{
			name: "invalid --tui unsupported format without output",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: "xml",
				TUI:    true,
			},
			wantErr: config.ErrUnsupportedFormat,
		},
		{
			name: "valid --tui whitespace-only output treated as absent",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatMarkdown,
				Output: "   ",
				TUI:    true,
			},
			wantErr: nil,
		},
		{
			name: "invalid --tui bad date format",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatMarkdown,
				From:   "2025/03/01",
				TUI:    true,
			},
			wantErr: config.ErrInvalidDate,
		},
		{
			name: "invalid --tui mismatched output extension",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: filepath.Join(tmpDir, "report.md"),
				TUI:    true,
			},
			wantErr: config.ErrExtensionMismatch,
		},
		{
			name: "invalid --tui existing output file",
			cfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.FormatJSON,
				Output: existingOutput,
				TUI:    true,
			},
			wantErr: config.ErrOutputAlreadyExists,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := config.Validate(tc.cfg)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("Validate() unexpected error: %v", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("Validate() expected error %v, got nil", tc.wantErr)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Validate() error = %v, want errors.Is(_, %v)", err, tc.wantErr)
			}
		})
	}
}

func TestParseArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		wantCfg    config.Config
		wantErr    error
		wantAnyErr bool
	}{
		{
			name: "long flags",
			args: []string{
				"--path", "./logs/access.log",
				"--format", "json",
				"--output", "report.json",
				"--from", "2025-03-01",
				"--to", "2025-03-10",
			},
			wantCfg: config.Config{
				Path:   "./logs/access.log",
				Format: "json",
				Output: "report.json",
				From:   "2025-03-01",
				To:     "2025-03-10",
			},
		},
		{
			name: "short flags",
			args: []string{
				"-p", "./logs/access.log",
				"-f", "markdown",
				"-o", "report.md",
			},
			wantCfg: config.Config{
				Path:   "./logs/access.log",
				Format: "markdown",
				Output: "report.md",
			},
		},
		{
			name: "omitted format uses default markdown",
			args: []string{
				"-p", "./logs/access.log",
				"-o", "report.md",
			},
			wantCfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.DefaultFormat,
				Output: "report.md",
			},
		},
		{
			name: "tui flag with path only",
			args: []string{
				"--tui",
				"-p", "./logs/access.log",
			},
			wantCfg: config.Config{
				Path:   "./logs/access.log",
				Format: config.DefaultFormat,
				TUI:    true,
			},
		},
		{
			name: "tui flag combined with output and date filters",
			args: []string{
				"--tui",
				"-p", "./logs/access.log",
				"-f", "json",
				"-o", "report.json",
				"--from", "2025-03-01",
				"--to", "2025-03-05",
			},
			wantCfg: config.Config{
				Path:   "./logs/access.log",
				Format: "json",
				Output: "report.json",
				From:   "2025-03-01",
				To:     "2025-03-05",
				TUI:    true,
			},
		},
		{
			name:    "help flag returns flag.ErrHelp",
			args:    []string{"--help"},
			wantErr: flag.ErrHelp,
		},
		{
			name:       "unknown flag returns error",
			args:       []string{"--unknown", "value"},
			wantAnyErr: true,
		},
		{
			name:    "unexpected positional argument returns ErrUnexpectedArgs",
			args:    []string{"-p", "a.log", "-f", "json", "-o", "out.json", "extra_arg"},
			wantErr: config.ErrUnexpectedArgs,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var usageBuf bytes.Buffer
			got, err := config.ParseArgs(tc.args, &usageBuf)

			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("ParseArgs() error = %v, want %v", err, tc.wantErr)
				}
				if errors.Is(tc.wantErr, flag.ErrHelp) && !strings.Contains(usageBuf.String(), "Usage: faultscope") {
					t.Fatalf("expected usage text on --help, got %q", usageBuf.String())
				}
				return
			}

			if tc.wantAnyErr {
				if err == nil {
					t.Fatal("ParseArgs() expected an error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("ParseArgs() unexpected error: %v", err)
			}
			if got != tc.wantCfg {
				t.Fatalf("ParseArgs() = %+v, want %+v", got, tc.wantCfg)
			}
		})
	}
}
