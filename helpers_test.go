package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// setup creates a fake home with ~/.cache/foo/sub/a and a drive folder,
// and points HOME, XDG_CONFIG_HOME and OFFLOAD_ROOT at them.
func setup(t *testing.T) (home, drive string, out *bytes.Buffer) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home = filepath.Join(base, "home")
	drive = filepath.Join(base, "drive")
	must(t, os.MkdirAll(filepath.Join(home, ".cache/foo/sub"), 0o755))
	must(t, os.WriteFile(filepath.Join(home, ".cache/foo/sub/a"), []byte("hi"), 0o644))
	must(t, os.MkdirAll(drive, 0o755))

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("OFFLOAD_ROOT", drive)

	out = &bytes.Buffer{}
	stdout = out
	confirm = func(string) bool { return true }
	t.Cleanup(func() { stdout, confirm, assumeYes = os.Stdout, ask, false })
	return home, drive, out
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func listOutput(t *testing.T, out *bytes.Buffer) string {
	t.Helper()
	out.Reset()
	must(t, run([]string{"list"}))
	return out.String()
}
