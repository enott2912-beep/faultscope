package mcp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/enott2912-beep/faultscope/internal/source"
)

var ErrPathNotAllowed = errors.New("path is outside allowed roots")

type pathPolicy struct {
	roots []string
}

func newPathPolicy(rawRoots []string) (*pathPolicy, error) {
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

	return &pathPolicy{roots: roots}, nil
}

func (p *pathPolicy) validateSpec(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("path is required")
	}

	if scheme, ok := extractURIScheme(raw); ok {
		switch scheme {
		case "http", "https":
			return nil
		default:
			return fmt.Errorf("unsupported source scheme: expected http or https, got %q", scheme)
		}
	}

	base := raw
	if hasGlobMeta(raw) {
		base = globBaseDir(raw)
	}

	absBase, err := filepath.Abs(base)
	if err != nil {
		return fmt.Errorf("resolve source path %q: %w", raw, err)
	}
	realBase, err := resolvePathAllowMissing(absBase)
	if err != nil {
		return fmt.Errorf("resolve source path %q: %w", raw, err)
	}
	if !p.contains(realBase) {
		return fmt.Errorf("%w: %q", ErrPathNotAllowed, raw)
	}
	return nil
}

func (p *pathPolicy) checkResolved(sources []source.Source) error {
	for _, src := range sources {
		name := src.Name()
		if scheme, ok := extractURIScheme(name); ok && (scheme == "http" || scheme == "https") {
			continue
		}
		abs, err := filepath.Abs(name)
		if err != nil {
			return fmt.Errorf("resolve source path %q: %w", name, err)
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return fmt.Errorf("resolve source path %q: %w", name, err)
		}
		if !p.contains(real) {
			return fmt.Errorf("%w: %q", ErrPathNotAllowed, name)
		}
	}
	return nil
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

func globBaseDir(pattern string) string {
	vol := filepath.VolumeName(pattern)
	rest := strings.TrimPrefix(pattern, vol)
	slash := filepath.ToSlash(rest)
	isAbs := strings.HasPrefix(slash, "/")
	parts := strings.Split(strings.TrimPrefix(slash, "/"), "/")

	idx := len(parts)
	for i, part := range parts {
		if hasGlobMeta(part) {
			idx = i
			break
		}
	}

	joined := filepath.FromSlash(strings.Join(parts[:idx], "/"))
	if isAbs {
		return vol + string(filepath.Separator) + joined
	}
	if joined == "" {
		return "."
	}
	return filepath.Join(vol, joined)
}

func hasGlobMeta(p string) bool {
	return strings.ContainsAny(p, "*?[")
}

func extractURIScheme(raw string) (string, bool) {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return "", false
	}
	candidate := raw[:idx]
	for i := 0; i < len(candidate); i++ {
		ch := candidate[i]
		isAlpha := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		isExtra := ch == '+' || ch == '-' || ch == '.'
		if i == 0 && !isAlpha {
			return "", false
		}
		if !isAlpha && !isDigit && !isExtra {
			return "", false
		}
	}
	return strings.ToLower(candidate), true
}
