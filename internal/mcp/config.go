package mcp

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	defaultTimeout        = 60 * time.Second
	defaultMaxSourceBytes = 100 << 20
)

type Config struct {
	AllowedRoots      []string
	Timeout           time.Duration
	MaxSourceBytes    int64
	AllowHTTP         bool
	AllowPrivateHosts bool
}

type stringList []string

func (s *stringList) String() string {
	return strings.Join(*s, ",")
}

func (s *stringList) Set(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("allow-root must not be empty")
	}
	*s = append(*s, value)
	return nil
}

func ParseArgs(args []string, usageOut io.Writer) (Config, error) {
	var roots stringList
	cfg := Config{
		Timeout:        defaultTimeout,
		MaxSourceBytes: defaultMaxSourceBytes,
	}

	fs := flag.NewFlagSet("faultscope mcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	fs.Var(&roots, "allow-root", "Directory allowed as a log source root (repeatable; default: current directory)")
	fs.DurationVar(&cfg.Timeout, "timeout", defaultTimeout, "Maximum duration for a single tool call")
	fs.Int64Var(&cfg.MaxSourceBytes, "max-source-bytes", defaultMaxSourceBytes, "Maximum bytes read from a single log source")
	fs.BoolVar(&cfg.AllowHTTP, "allow-http", false, "Allow HTTP(S) log sources that resolve to public addresses")
	fs.BoolVar(&cfg.AllowPrivateHosts, "allow-private-hosts", false, "Allow loopback and private-network HTTP(S) hosts (requires --allow-http)")

	fs.Usage = func() {
		out := fs.Output()
		_, _ = fmt.Fprintln(out, "Usage: faultscope mcp [--allow-root <dir>]... [--timeout <duration>] [--max-source-bytes <bytes>] [--allow-http] [--allow-private-hosts]")
		_, _ = fmt.Fprintln(out, "\nStart a Model Context Protocol server over stdio.")
		_, _ = fmt.Fprintln(out, "\nFlags:")
		fs.PrintDefaults()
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
		return Config{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	if cfg.Timeout <= 0 {
		return Config{}, errors.New("timeout must be positive")
	}
	if cfg.MaxSourceBytes <= 0 {
		return Config{}, errors.New("max-source-bytes must be positive")
	}
	if cfg.AllowPrivateHosts && !cfg.AllowHTTP {
		return Config{}, errors.New("allow-private-hosts requires allow-http")
	}

	cfg.AllowedRoots = []string(roots)
	return cfg, nil
}
