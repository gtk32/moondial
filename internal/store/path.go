// Package store manages vdir calendar discovery, parallel .ics loading,
// path-safety checks, and event queries.
package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gtk32/moondial/internal/config"
)

// SafeJoin joins baseDir and filename after verifying that filename is a safe
// single path segment and that the joined path stays strictly within baseDir.
func SafeJoin(baseDir, filename string) (string, error) {
	if err := config.ValidateSafeID(filename); err != nil {
		return "", fmt.Errorf("unsafe filename: %w", err)
	}

	cleanBase := filepath.Clean(baseDir)
	if cleanBase == "" || cleanBase == "." {
		return "", errors.New("base directory must not be empty")
	}

	joined := filepath.Join(cleanBase, filename)
	if err := checkLexicalInside(cleanBase, joined); err != nil {
		return "", err
	}
	return joined, nil
}

// VerifyInsideDir resolves symlinks and ensures targetPath resides strictly
// inside baseDir (never escaping via ".." or symlinks).
func VerifyInsideDir(baseDir, targetPath string) error {
	realBase, err := filepath.EvalSymlinks(filepath.Clean(baseDir))
	if err != nil {
		return fmt.Errorf("resolve calendar dir %q: %w", baseDir, err)
	}

	realTarget, err := resolveTargetPath(targetPath)
	if err != nil {
		return err
	}

	return checkLexicalInside(realBase, realTarget)
}

func resolveTargetPath(targetPath string) (string, error) {
	clean := filepath.Clean(targetPath)
	resolved, err := filepath.EvalSymlinks(clean)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("resolve target %q: %w", targetPath, err)
	}

	// For not-yet-created files, verify the parent directory instead.
	parentResolved, pErr := filepath.EvalSymlinks(filepath.Dir(clean))
	if pErr != nil {
		return "", fmt.Errorf("resolve parent of %q: %w", targetPath, pErr)
	}
	return filepath.Join(parentResolved, filepath.Base(clean)), nil
}

func checkLexicalInside(baseDir, targetPath string) error {
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil {
		return fmt.Errorf("compute relative path: %w", err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("path %q escapes directory %q", targetPath, baseDir)
	}
	return nil
}
