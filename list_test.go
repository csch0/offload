package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaleEntries(t *testing.T) {
	home, drive, out := setup(t)
	link := filepath.Join(home, ".cache/foo")
	must(t, run([]string{"add", link}))

	// An app replaces the symlink with a fresh folder: data is orphaned.
	must(t, os.Remove(link))
	must(t, os.Mkdir(link, 0o755))
	if got := listOutput(t, out); !strings.Contains(got, "stale") {
		t.Fatalf("list with orphaned data:\n%s", got)
	}
	if err := run([]string{"restore", link}); err == nil || !strings.Contains(err.Error(), "offload list") {
		t.Fatalf("restore on stale entry: %v", err)
	}

	// With the drive unplugged, restore must not drop the entry.
	unplugged := drive + "-off"
	must(t, os.Rename(drive, unplugged))
	if err := run([]string{"restore", link}); err == nil {
		t.Fatal("restore should fail")
	}
	if got := listOutput(t, out); !strings.Contains(got, "~/.cache/foo") {
		t.Fatalf("entry lost while drive was unplugged:\n%s", got)
	}
	must(t, os.Rename(unplugged, drive))

	// User deletes the orphaned data: list shows "gone" but changes nothing.
	must(t, os.RemoveAll(filepath.Join(drive, ".cache/foo")))
	statePath := filepath.Join(home, ".config/offload/links.json")
	before, _ := os.ReadFile(statePath)
	if got := listOutput(t, out); !strings.Contains(got, "gone") {
		t.Fatalf("list should show gone:\n%s", got)
	}
	if after, _ := os.ReadFile(statePath); string(after) != string(before) {
		t.Fatal("list changed the list file")
	}

	// sync offers to remove it; declining keeps it.
	confirm = func(string) bool { return false }
	if err := run([]string{"sync"}); err == nil {
		t.Fatal("declined sync should return an error")
	}
	if after, _ := os.ReadFile(statePath); string(after) != string(before) {
		t.Fatal("declined sync changed the list file")
	}

	// Accepting removes it.
	confirm = func(string) bool { return true }
	out.Reset()
	must(t, run([]string{"sync"}))
	if !strings.Contains(out.String(), "remove   ~/.cache/foo") {
		t.Fatalf("sync output:\n%s", out.String())
	}
	if got := listOutput(t, out); !strings.Contains(got, "Nothing offloaded") {
		t.Fatalf("list after sync:\n%s", got)
	}
}
