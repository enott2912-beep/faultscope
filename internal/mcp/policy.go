package mcp

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/enott2912-beep/faultscope/internal/source"
)

var ErrPathNotAllowed = errors.New("path is outside allowed roots")

type pathPolicy struct {
	roots      []string
	allowHTTP  bool
	httpClient *http.Client
}

func newPathPolicy(rawRoots []string, allowHTTP, allowPrivateHosts bool) (*pathPolicy, error) {
	if len(rawRoots) == 0 {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("determine working directory: %w", err)
		}
		rawRoots = []string{cwd}
	}

	roots := make([]string, 0, len(rawRoots))
	for _, raw := range rawRoots {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return nil, errors.New("allowed root path is empty")
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return nil, fmt.Errorf("resolve allowed root %q: %w", raw, err)
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("allowed root %q does not exist", raw)
			}
			return nil, fmt.Errorf("resolve allowed root %q: %w", raw, err)
		}
		info, err := os.Stat(real)
		if err != nil {
			return nil, fmt.Errorf("stat allowed root %q: %w", raw, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("allowed root %q is not a directory", raw)
		}
		if !slices.Contains(roots, real) {
			roots = append(roots, real)
		}
	}

	policy := &pathPolicy{roots: roots, allowHTTP: allowHTTP}
	if allowHTTP {
		policy.httpClient = newGuardedHTTPClient(allowPrivateHosts)
	}
	return policy, nil
}

func (p *pathPolicy) Resolve(raw string) ([]source.Source, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("path is required")
	}

	if scheme, ok := source.ExtractURIScheme(raw); ok {
		switch scheme {
		case "http", "https":
			if !p.allowHTTP {
				return nil, ErrHTTPNotAllowed
			}
			sources, err := source.Resolve(raw, source.WithHTTPClient(p.httpClient))
			if err != nil {
				return nil, fmt.Errorf("failed to resolve log source: %w", err)
			}
			return sources, nil
		default:
			return nil, fmt.Errorf("unsupported source scheme: expected http or https, got %q", scheme)
		}
	}

	base := raw
	if source.HasGlobMeta(raw) {
		base = source.GlobBaseDir(raw)
	}

	absBase, err := filepath.Abs(base)
	if err != nil {
		return nil, fmt.Errorf("resolve source path %q: %w", raw, err)
	}
	realBase, err := resolvePathAllowMissing(absBase)
	if err != nil {
		return nil, fmt.Errorf("resolve source path %q: %w", raw, err)
	}
	if !p.contains(realBase) {
		return nil, fmt.Errorf("%w: %q", ErrPathNotAllowed, raw)
	}

	resolved, err := source.Resolve(raw)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve log source: %w", err)
	}

	sources := make([]source.Source, 0, len(resolved))
	for _, src := range resolved {
		name := src.Name()
		abs, err := filepath.Abs(name)
		if err != nil {
			return nil, fmt.Errorf("resolve source path %q: %w", name, err)
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, fmt.Errorf("resolve source path %q: %w", name, err)
		}
		if !p.contains(real) {
			return nil, fmt.Errorf("%w: %q", ErrPathNotAllowed, name)
		}
		sources = append(sources, source.NewResolvedFileSource(name, real))
	}
	return sources, nil
}

func (p *pathPolicy) contains(real string) bool {
	real = filepath.Clean(real)
	for _, root := range p.roots {
		rel, err := filepath.Rel(root, real)
		if err != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

func resolvePathAllowMissing(abs string) (string, error) {
	current := filepath.Clean(abs)
	var suffix []string
	for {
		real, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				real = filepath.Join(real, suffix[i])
			}
			return filepath.Clean(real), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return filepath.Clean(abs), nil
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}
