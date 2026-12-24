package source

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

func ExpandGlob(pattern string) ([]Source, error) {
	if err := validateGlobSyntax(pattern); err != nil {
		return nil, err
	}

	var (
		matchedPaths []string
		err          error
	)

	if strings.Contains(filepath.ToSlash(pattern), "**") {
		matchedPaths, err = expandRecursiveGlob(pattern)
	} else {
		matchedPaths, err = expandStandardGlob(pattern)
	}
	if err != nil {
		return nil, err
	}

	var files []string
	for _, p := range matchedPaths {
		info, statErr := os.Stat(p)
		if statErr != nil || info.IsDir() || !isSupportedLocalFile(p) {
			continue
		}
		files = append(files, p)
	}

	slices.Sort(files)
	files = slices.Compact(files)

	if len(files) == 0 {
		return nil, fmt.Errorf("%w: %q", ErrNoGlobMatches, pattern)
	}

	sources := make([]Source, 0, len(files))
	for _, f := range files {
		sources = append(sources, NewFileSource(f))
	}
	return sources, nil
}

func GlobBaseDir(pattern string) string {
	vol := filepath.VolumeName(pattern)
	rest := strings.TrimPrefix(pattern, vol)
	slash := filepath.ToSlash(rest)
	isAbs := strings.HasPrefix(slash, "/")
	parts := strings.Split(strings.TrimPrefix(slash, "/"), "/")

	idx := len(parts)
	for i, part := range parts {
		if HasGlobMeta(part) {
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

func validateGlobSyntax(pattern string) error {
	slashPattern := filepath.ToSlash(pattern)
	for _, seg := range strings.Split(slashPattern, "/") {
		if seg == "" || seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("%w: %q: %w", ErrInvalidGlobPattern, pattern, err)
		}
	}
	return nil
}

func expandStandardGlob(pattern string) ([]string, error) {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", ErrInvalidGlobPattern, pattern, err)
	}
	return matches, nil
}

func expandRecursiveGlob(pattern string) ([]string, error) {
	cleaned := filepath.Clean(pattern)
	slashPattern := filepath.ToSlash(cleaned)
	isAbs := strings.HasPrefix(slashPattern, "/")

	rawSegments := strings.Split(strings.TrimPrefix(slashPattern, "/"), "/")

	splitIdx := len(rawSegments)
	for i, seg := range rawSegments {
		if HasGlobMeta(seg) {
			splitIdx = i
			break
		}
	}

	baseDir := "."
	if splitIdx > 0 {
		joined := filepath.FromSlash(strings.Join(rawSegments[:splitIdx], "/"))
		if isAbs {
			baseDir = string(filepath.Separator) + joined
		} else {
			baseDir = joined
		}
	} else if isAbs {
		baseDir = string(filepath.Separator)
	}

	remPattern := rawSegments[splitIdx:]

	info, err := os.Stat(baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("stat glob base directory %q: %w", baseDir, err)
	}
	if !info.IsDir() {
		return nil, nil
	}

	var matched []string
	walkErr := filepath.WalkDir(baseDir, func(currPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr
		}
		if currPath == baseDir {
			return nil
		}
		if d.IsDir() {
			return nil
		}

		rel, relErr := filepath.Rel(baseDir, currPath)
		if relErr != nil {
			return nil //nolint:nilerr
		}
		relSegments := strings.Split(filepath.ToSlash(rel), "/")
		if matchSegments(remPattern, relSegments) {
			matched = append(matched, currPath)
		}
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("walk glob base directory %q: %w", baseDir, walkErr)
	}

	return matched, nil
}

func matchSegments(patternSegs, pathSegs []string) bool {
	if len(patternSegs) == 0 {
		return len(pathSegs) == 0
	}

	if patternSegs[0] == "**" {
		for len(patternSegs) > 1 && patternSegs[1] == "**" {
			patternSegs = patternSegs[1:]
		}
		if matchSegments(patternSegs[1:], pathSegs) {
			return true
		}
		return len(pathSegs) > 0 && matchSegments(patternSegs, pathSegs[1:])
	}

	if len(pathSegs) == 0 {
		return false
	}

	ok, err := path.Match(patternSegs[0], pathSegs[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(patternSegs[1:], pathSegs[1:])
}
