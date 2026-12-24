package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

const (
	FormatJSON     = "json"
	FormatMarkdown = "markdown"
	DefaultFormat  = FormatMarkdown
	DateLayout     = "2006-01-02"
)

var ErrUnexpectedArgs = errors.New("unexpected positional arguments")

type Config struct {
	Path   string
	Format string
	Output string
	From   string
	To     string
	TUI    bool
}

func (c Config) HasOutput() bool {
	return strings.TrimSpace(c.Output) != ""
}

func ParseArgs(args []string, usageOut io.Writer) (Config, error) {
	var cfg Config

	fs := flag.NewFlagSet("faultscope", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	fs.StringVar(&cfg.Path, "path", "", "Log source: file path, glob pattern, or HTTP(S) URL (required)")
	fs.StringVar(&cfg.Path, "p", "", "Shorthand for --path")

	fs.StringVar(&cfg.Format, "format", DefaultFormat, "Output report format: json or markdown (default: markdown)")
	fs.StringVar(&cfg.Format, "f", DefaultFormat, "Shorthand for --format")

	fs.StringVar(&cfg.Output, "output", "", "Destination file path for the generated report (required)")
	fs.StringVar(&cfg.Output, "o", "", "Shorthand for --output")

	fs.StringVar(&cfg.From, "from", "", "Start date filter in YYYY-MM-DD format (optional)")
	fs.StringVar(&cfg.To, "to", "", "End date filter in YYYY-MM-DD format (optional)")
	fs.BoolVar(&cfg.TUI, "tui", false, "Launch interactive TUI dashboard")

	fs.Usage = func() {
		out := fs.Output()
		_, _ = fmt.Fprintln(out, "Usage: faultscope --path <source> [--format <json|markdown>] --output <file> [--from YYYY-MM-DD] [--to YYYY-MM-DD] [--tui]")
		_, _ = fmt.Fprintln(out, "\nFlags:")
		_, _ = fmt.Fprintln(out, "  -p, --path string     Log source: local .log/.txt file, glob pattern, or HTTP(S) URL (required)")
		_, _ = fmt.Fprintln(out, "  -f, --format string   Report format: json or markdown (default \"markdown\")")
		_, _ = fmt.Fprintln(out, "  -o, --output string   Output report file path (required unless --tui is set)")
		_, _ = fmt.Fprintln(out, "      --from string     Start date in YYYY-MM-DD format (optional)")
		_, _ = fmt.Fprintln(out, "      --to string       End date in YYYY-MM-DD format (optional)")
		_, _ = fmt.Fprintln(out, "      --tui             Launch interactive TUI dashboard")
		_, _ = fmt.Fprintln(out, "  -h, --help            Show this help message")
		_, _ = fmt.Fprintln(out, "\nSubcommands:")
		_, _ = fmt.Fprintln(out, "  mcp                   Start the Model Context Protocol server over stdio")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if usageOut != nil {
				fs.SetOutput(usageOut)
				fs.Usage()
			}
			return Config{}, flag.ErrHelp
		}
		return Config{}, err
	}

	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("%w: %v", ErrUnexpectedArgs, fs.Args())
	}

	return cfg, nil
}
