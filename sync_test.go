package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSync(t *testing.T) {
	home, drive, out := setup(t)
	base := filepath.Dir(home)

	// Linked by hand: ~/.cache/bar -> drive/.cache/bar
	must(t, os.MkdirAll(filepath.Join(drive, ".cache/bar"), 0o755))
	must(t, os.Symlink(filepath.Join(drive, ".cache/bar"), filepath.Join(home, ".cache/bar")))

	// Linked through an alias of the drive: ~/.ollama/models -> ~/Dock/.ollama/models
	must(t, os.Symlink(drive, filepath.Join(home, "Dock")))
	must(t, os.MkdirAll(filepath.Join(drive, ".ollama/models"), 0o755))
	must(t, os.MkdirAll(filepath.Join(home, ".ollama"), 0o755))
	must(t, os.Symlink(filepath.Join(home, "Dock/.ollama/models"), filepath.Join(home, ".ollama/models")))

	// Data on the drive without a link, and a link pointing elsewhere.
	must(t, os.MkdirAll(filepath.Join(drive, ".cache/orphan"), 0o755))
	must(t, os.MkdirAll(filepath.Join(drive, ".cache/other"), 0o755))
	must(t, os.MkdirAll(filepath.Join(base, "elsewhere"), 0o755))
	must(t, os.Symlink(filepath.Join(base, "elsewhere"), filepath.Join(home, ".cache/other")))

	// Offloaded with offload: already listed.
	must(t, run([]string{"add", filepath.Join(home, ".cache/foo")}))

	out.Reset()
	must(t, run([]string{"sync"}))
	got := out.String()
	if !strings.Contains(got, "3 linked") || strings.Count(got, "add      ") != 2 || !strings.Contains(got, "Done.") {
		t.Fatalf("sync output:\n%s", got)
	}

	list := listOutput(t, out)
	for _, want := range []string{"~/.cache/foo", "~/.cache/bar", "~/.ollama/models"} {
		if !strings.Contains(list, want) {
			t.Errorf("list misses %s:\n%s", want, list)
		}
	}
	for _, bad := range []string{"orphan", "other", "missing", "stale"} {
		if strings.Contains(list, bad) {
			t.Errorf("list should not contain %q:\n%s", bad, list)
		}
	}

	// Second sync has nothing to do and does not ask.
	out.Reset()
	confirm = func(string) bool { t.Fatal("should not ask"); return false }
	must(t, run([]string{"sync"}))
	if !strings.Contains(out.String(), "up to date") {
		t.Fatalf("second sync:\n%s", out.String())
	}
}

func TestSyncAll(t *testing.T) {
	home, drive, out := setup(t)

	// offload-managed, then an app replaces the link with a regular folder.
	must(t, run([]string{"add", filepath.Join(home, ".cache/foo")}))
	must(t, os.Remove(filepath.Join(home, ".cache/foo")))
	must(t, os.Mkdir(filepath.Join(home, ".cache/foo"), 0o755))

	// Data without any counterpart in ~ (with subfolders: report only the top).
	must(t, os.MkdirAll(filepath.Join(drive, ".cache/orphan/deep/er"), 0o755))
	must(t, os.MkdirAll(filepath.Join(drive, "old-stuff"), 0o755))

	// A regular file where the link should be.
	must(t, os.MkdirAll(filepath.Join(drive, ".cache/file"), 0o755))
	must(t, os.WriteFile(filepath.Join(home, ".cache/file"), nil, 0o644))

	// A link that points somewhere else.
	elsewhere := filepath.Join(filepath.Dir(home), "elsewhere")
	must(t, os.MkdirAll(elsewhere, 0o755))
	must(t, os.MkdirAll(filepath.Join(drive, ".cache/other"), 0o755))
	must(t, os.Symlink(elsewhere, filepath.Join(home, ".cache/other")))

	// Without --all: no unlinked output.
	out.Reset()
	must(t, run([]string{"sync"}))
	if strings.Contains(out.String(), "unlinked") || strings.Contains(out.String(), "without link") {
		t.Fatalf("plain sync should not report unlinked:\n%s", out.String())
	}

	out.Reset()
	must(t, run([]string{"sync", "--all"}))
	got := out.String()
	for _, want := range []string{
		// foo was replaced by a regular folder in ~; on the drive it holds only
		// the subfolder sub, so the first folder without a counterpart is sub.
		"unlinked " + filepath.Join(drive, ".cache/foo/sub") + "  (~/.cache/foo/sub doesn't exist)",
		"unlinked " + filepath.Join(drive, ".cache/orphan") + "  (~/.cache/orphan doesn't exist)",
		"unlinked " + filepath.Join(drive, "old-stuff"),
		"~/.cache/file is a file",
		"~/.cache/other points elsewhere",
		"5 without link",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "deep") {
		t.Errorf("should only report the top orphan folder:\n%s", got)
	}

	// -a with an explicit root, in any order.
	out.Reset()
	must(t, run([]string{"sync", drive, "-a"}))
	if !strings.Contains(out.String(), "5 without link") {
		t.Fatalf("-s root -a:\n%s", out.String())
	}
	if err := run([]string{"sync", "--bogus"}); err == nil {
		t.Fatal("unknown sync option should fail")
	}
}

func TestSyncRootIsSymlink(t *testing.T) {
	home, drive, out := setup(t)
	alias := filepath.Join(home, "Dock")
	must(t, os.Symlink(drive, alias))
	t.Setenv("OFFLOAD_ROOT", alias)

	must(t, os.MkdirAll(filepath.Join(drive, ".cache/bar"), 0o755))
	must(t, os.Symlink(filepath.Join(alias, ".cache/bar"), filepath.Join(home, ".cache/bar")))
	must(t, os.MkdirAll(filepath.Join(drive, "leftover"), 0o755))

	must(t, run([]string{"sync", "-a"}))
	got := out.String()
	for _, want := range []string{"add      ~/.cache/bar", "1 linked", "Done.", "leftover", "1 without link"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if got := listOutput(t, out); !strings.Contains(got, "ok  ~/.cache/bar") {
		t.Errorf("list:\n%s", got)
	}
}

func TestSyncStopsAtDataFolders(t *testing.T) {
	home, drive, out := setup(t)
	code := "Library/Application Support/Code"

	// On the drive: a copy of Code with files and deep subfolders.
	must(t, os.MkdirAll(filepath.Join(drive, code, "User/workspaceStorage/1797349245856"), 0o755))
	must(t, os.WriteFile(filepath.Join(drive, code, "settings.json"), nil, 0o644))
	// Finder metadata in the parent folders must not make them count as data.
	must(t, os.WriteFile(filepath.Join(drive, "Library/.DS_Store"), nil, 0o644))
	must(t, os.WriteFile(filepath.Join(drive, "Library/Application Support/._foo"), nil, 0o644))
	// In ~: Code is a regular folder with the same structure.
	must(t, os.MkdirAll(filepath.Join(home, code, "User/workspaceStorage"), 0o755))

	// A real link deeper inside a parent folder is still found.
	must(t, os.MkdirAll(filepath.Join(drive, "Library/Application Support/Other"), 0o755))
	must(t, os.Symlink(filepath.Join(drive, "Library/Application Support/Other"),
		filepath.Join(home, "Library/Application Support/Other")))

	must(t, run([]string{"sync", "-a"}))
	got := out.String()
	if !strings.Contains(got, "unlinked "+filepath.Join(drive, code)+"  (~/"+code+" is a regular folder)") {
		t.Errorf("Code should be reported as one unit:\n%s", got)
	}
	if strings.Contains(got, "workspaceStorage") || strings.Contains(got, "User") {
		t.Errorf("should not descend into Code:\n%s", got)
	}
	if !strings.Contains(got, "add      ~/Library/Application Support/Other") {
		t.Errorf("link inside parent folder not found:\n%s", got)
	}
}
