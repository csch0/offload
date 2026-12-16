package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// With the real prompt and no input, every change is refused.
func TestNoInputRefuses(t *testing.T) {
	home, drive, out := setup(t)
	confirm = ask
	stdin = strings.NewReader("")
	t.Cleanup(func() { stdin = os.Stdin })

	if err := run([]string{"add", filepath.Join(home, ".cache/foo")}); err == nil {
		t.Fatal("offload without an answer should abort")
	}
	if isDir(filepath.Join(drive, ".cache/foo")) {
		t.Fatal("something was copied")
	}
	if !strings.Contains(out.String(), "[y/N]") {
		t.Fatalf("no prompt shown:\n%s", out.String())
	}
}

func TestYesFlag(t *testing.T) {
	home, _, out := setup(t)
	confirm = ask
	stdin = strings.NewReader("")
	t.Cleanup(func() { stdin = os.Stdin })
	link := filepath.Join(home, ".cache/foo")

	// -y before and after the command.
	must(t, run([]string{"-y", "add", link}))
	if !strings.Contains(out.String(), "y (--yes)") {
		t.Fatalf("prompt should show the automatic answer:\n%s", out.String())
	}
	must(t, run([]string{"restore", link, "--yes"}))
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatal("restore with --yes did not run")
	}
}

// Read-only commands never ask.
func TestReadOnlyNeverAsks(t *testing.T) {
	home, _, _ := setup(t)
	must(t, run([]string{"add", filepath.Join(home, ".cache/foo")}))
	confirm = func(string) bool { t.Fatal("list/help must not ask"); return false }
	must(t, run([]string{"list"}))
	must(t, run([]string{"--help"}))
	must(t, run([]string{"help"}))
	must(t, run(nil))
	must(t, run([]string{"sync"})) // nothing to change: no question
}
