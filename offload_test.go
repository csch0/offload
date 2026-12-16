package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOffloadListRestore(t *testing.T) {
	home, drive, out := setup(t)
	link := filepath.Join(home, ".cache/foo")
	dest := filepath.Join(drive, ".cache/foo")

	must(t, run([]string{"add", link}))

	if target, err := os.Readlink(link); err != nil || target != dest {
		t.Fatalf("symlink = %q, %v; want %q", target, err, dest)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "sub/a")); string(b) != "hi" {
		t.Fatalf("data not on drive")
	}
	if got := listOutput(t, out); !strings.Contains(got, "ok") || !strings.Contains(got, "~/.cache/foo") {
		t.Fatalf("list after offload:\n%s", got)
	}

	// Offloading again is refused.
	if err := run([]string{"add", link}); err == nil {
		t.Fatal("second offload should fail")
	}

	// Drive unplugged: status missing.
	unplugged := drive + "-off"
	must(t, os.Rename(drive, unplugged))
	if got := listOutput(t, out); !strings.Contains(got, "missing") {
		t.Fatalf("list with drive missing:\n%s", got)
	}
	if err := run([]string{"restore", link}); err == nil {
		t.Fatal("restore without drive should fail")
	}
	must(t, os.Rename(unplugged, drive))

	must(t, run([]string{"restore", link}))

	if fi, err := os.Lstat(link); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("link is not a regular folder again")
	}
	if b, _ := os.ReadFile(filepath.Join(link, "sub/a")); string(b) != "hi" {
		t.Fatalf("data not restored")
	}
	if isDir(dest) {
		t.Fatalf("data still on drive")
	}
	if got := listOutput(t, out); !strings.Contains(got, "Nothing offloaded") {
		t.Fatalf("list after restore:\n%s", got)
	}
}

func TestRelativePathAndRootArg(t *testing.T) {
	home, _, _ := setup(t)
	other := filepath.Join(filepath.Dir(home), "other")
	must(t, os.MkdirAll(other, 0o755))
	t.Setenv("OFFLOAD_ROOT", "")

	wd, _ := os.Getwd()
	must(t, os.Chdir(filepath.Join(home, ".cache")))
	t.Cleanup(func() { os.Chdir(wd) })

	must(t, run([]string{"add", "foo/", other}))
	if target, _ := os.Readlink(filepath.Join(home, ".cache/foo")); target != filepath.Join(other, ".cache/foo") {
		t.Fatalf("symlink = %q", target)
	}
}

func TestNoRoot(t *testing.T) {
	home, _, _ := setup(t)
	t.Setenv("OFFLOAD_ROOT", "")
	err := run([]string{"add", filepath.Join(home, ".cache/foo")})
	if err == nil || !strings.Contains(err.Error(), "OFFLOAD_ROOT") {
		t.Fatalf("err = %v", err)
	}
}

func TestOffloadExistingSymlink(t *testing.T) {
	home, drive, out := setup(t)
	dest := filepath.Join(drive, ".cache/bar")
	must(t, os.MkdirAll(dest, 0o755))
	link := filepath.Join(home, ".cache/bar")
	must(t, os.Symlink(dest, link))

	// Not added directly any more: points to --sync.
	err := run([]string{"add", link})
	if err == nil || !strings.Contains(err.Error(), "already a symlink") || !strings.Contains(err.Error(), "offload sync") {
		t.Fatalf("err = %v", err)
	}
	if got := listOutput(t, out); !strings.Contains(got, "Nothing offloaded") {
		t.Fatalf("should not be listed yet:\n%s", got)
	}

	// After --sync it is listed, and a second add says so.
	must(t, run([]string{"sync"}))
	err = run([]string{"add", link})
	if err == nil || !strings.Contains(err.Error(), "already offloaded") {
		t.Fatalf("err = %v", err)
	}
}

func TestRefusals(t *testing.T) {
	home, drive, _ := setup(t)
	cases := map[string][]string{
		"outside home":    {"add", "/tmp"},
		"missing":         {"add", filepath.Join(home, "nope")},
		"unknown option":  {"--foo"},
		"unknown command": {"frobnicate"},
		"no add command":  {filepath.Join(home, ".cache/foo")},
		"list with arg":   {"list", "/tmp"},
		"restore no arg":  {"restore"},
		"root missing":    {"add", filepath.Join(home, ".cache/foo"), drive + "-nope"},
	}
	for name, args := range cases {
		if err := run(args); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}

	confirm = func(string) bool { return false }
	if err := run([]string{"add", filepath.Join(home, ".cache/foo")}); err == nil {
		t.Error("declined confirm should abort")
	}
	if !isDir(filepath.Join(home, ".cache/foo")) || isDir(filepath.Join(drive, ".cache/foo")) {
		t.Error("declined confirm changed something")
	}
}

func TestRestoreRefusesUnmanagedLink(t *testing.T) {
	home, _, _ := setup(t)
	vol := filepath.Join(filepath.Dir(home), "vol")
	must(t, os.MkdirAll(vol, 0o755))
	must(t, os.WriteFile(filepath.Join(vol, "important"), []byte("keep"), 0o644))
	must(t, os.Symlink(vol, filepath.Join(home, "Dock")))

	err := run([]string{"restore", filepath.Join(home, "Dock")})
	if err == nil || !strings.Contains(err.Error(), "not managed by offload") {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(vol, "important")); string(b) != "keep" {
		t.Fatal("target was touched")
	}
	if fi, _ := os.Lstat(filepath.Join(home, "Dock")); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("link was replaced")
	}
}

func TestRestoreAfterSync(t *testing.T) {
	home, drive, _ := setup(t)
	must(t, os.MkdirAll(filepath.Join(drive, ".cache/bar"), 0o755))
	must(t, os.WriteFile(filepath.Join(drive, ".cache/bar/f"), []byte("b"), 0o644))
	link := filepath.Join(home, ".cache/bar")
	must(t, os.Symlink(filepath.Join(drive, ".cache/bar"), link))

	if err := run([]string{"restore", link}); err == nil {
		t.Fatal("restore before sync should be refused")
	}
	must(t, run([]string{"sync"}))
	must(t, run([]string{"restore", link}))
	if b, _ := os.ReadFile(filepath.Join(link, "f")); string(b) != "b" {
		t.Fatal("data not restored")
	}
}
