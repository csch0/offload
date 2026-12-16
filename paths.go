package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func resolveRoot(arg string) (string, error) {
	root := arg
	if root == "" {
		root = os.Getenv("OFFLOAD_ROOT")
	}
	if root == "" {
		return "", errors.New("no root given and OFFLOAD_ROOT is not set")
	}
	root, err := filepath.Abs(expandHome(root))
	if err != nil {
		return "", err
	}
	if !isDir(root) {
		return "", fmt.Errorf("%s not found – is the drive mounted?", root)
	}
	return root, nil
}

// linkPath makes p absolute and resolves symlinks in its parent folders, but
// not in p itself.
func linkPath(p string) (string, error) {
	abs, err := filepath.Abs(expandHome(p))
	if err != nil {
		return "", err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", fmt.Errorf("%s not found", p)
	}
	return filepath.Join(dir, filepath.Base(abs)), nil
}

func readLink(link string) (string, error) {
	t, err := os.Readlink(link)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(link), t)
	}
	return filepath.Clean(t), nil
}

func homeDir() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(h)
}

// under reports whether p is inside dir and returns the relative path.
func under(dir, p string) (string, bool) {
	rel, err := filepath.Rel(dir, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return rel, true
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// samePath reports whether a and b are the same location after resolving
// symlinks (e.g. ~/Dock/x and /Volumes/SSD/x).
func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

func tildify(p string) string {
	if h, err := homeDir(); err == nil {
		if rel, ok := under(h, p); ok {
			return "~/" + rel
		}
	}
	return p
}
