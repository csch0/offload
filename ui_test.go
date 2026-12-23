package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestSubdirs(t *testing.T) {
	home, drive, _ := setup(t)
	must(t, os.Symlink(drive, filepath.Join(home, ".cache/linked")))
	must(t, os.WriteFile(filepath.Join(home, ".cache/file"), nil, 0o644))

	// Only real folders: no files, no symlinks (offloaded folders).
	got := strings.Join(subdirs(filepath.Join(home, ".cache")), " ")
	if want := filepath.Join(home, ".cache/foo"); got != want {
		t.Errorf("subdirs = %q, want %q", got, want)
	}
}

func TestUIMoveAndBringBack(t *testing.T) {
	home, drive, _ := setup(t)
	foo := filepath.Join(home, ".cache/foo")
	press := func(m tea.Model, keys ...rune) tea.Model {
		for _, k := range keys {
			m, _ = m.Update(tea.KeyPressMsg{Code: k})
		}
		return m
	}
	view := func(m tea.Model) string { return m.View().Content }
	// yes confirms and runs the move the way the program would.
	yes := func(m tea.Model) tea.Model {
		m, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
		m, _ = m.Update(cmd())
		return m
	}

	var m tea.Model = uiModel{home: home, dir: home, pane: 1, sel: map[job]bool{}}.reload()

	// The explorer starts in ~ on .cache: open it, go up again, open it again.
	m = press(m, tea.KeyRight)
	if got := m.(uiModel).dir; got != filepath.Join(home, ".cache") {
		t.Fatalf("dir = %q", got)
	}
	m = press(m, tea.KeyLeft, tea.KeyLeft) // can't leave ~
	if got := m.(uiModel).dir; got != home {
		t.Fatalf("dir = %q, want ~", got)
	}
	m = press(m, tea.KeyRight)

	// Enter asks first; any key but y cancels.
	m = press(m, tea.KeyEnter)
	if !strings.Contains(view(m), "move to drive") {
		t.Fatalf("no confirmation:\n%s", view(m))
	}
	m = press(m, tea.KeyEscape)
	if m.(uiModel).confirming != nil {
		t.Fatal("esc did not cancel")
	}

	m = yes(press(m, tea.KeySpace, tea.KeyEnter))
	if target, _ := os.Readlink(foo); target != filepath.Join(drive, ".cache/foo") {
		t.Fatalf("not offloaded: link -> %q\n%s", target, view(m))
	}
	if v := view(m); !strings.Contains(v, "ok") || !strings.Contains(v, "moved to the drive") || !strings.Contains(v, "no folders here") {
		t.Errorf("view after move:\n%s", v)
	}

	// The offloaded folder is in the other list: switch to it and bring it back.
	m = yes(press(m, tea.KeyTab, tea.KeyEnter))
	if fi, err := os.Lstat(foo); err != nil || !fi.IsDir() {
		t.Fatalf("not restored:\n%s", view(m))
	}
	if um := m.(uiModel); len(um.entries) != 0 || len(um.dirs) != 1 {
		t.Errorf("entries = %v, dirs = %v", um.entries, um.dirs)
	}
}

func TestUIScroll(t *testing.T) {
	home, _, _ := setup(t)
	for _, d := range []string{"d0", "d1", "d2", "d3", "d4", "d5", "d6", "d7", "d8", "d9"} {
		must(t, os.MkdirAll(filepath.Join(home, "many", d), 0o755))
	}
	var m tea.Model = uiModel{home: home, dir: filepath.Join(home, "many"), pane: 1, sel: map[job]bool{}}.reload()
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 22}) // room for 5 folders
	shown := func() string {
		var s []string
		for _, l := range strings.Split(m.View().Content, "\n") {
			if strings.Contains(l, "[ ] d") {
				s = append(s, strings.TrimSpace(strings.TrimLeft(l, " >"))[4:6])
			}
		}
		return strings.Join(s, " ")
	}
	step := func(k rune, want string) {
		t.Helper()
		m, _ = m.Update(tea.KeyPressMsg{Code: k})
		if got := shown(); got != want {
			t.Errorf("shown = %q, want %q", got, want)
		}
	}
	step(tea.KeyDown, "d0 d1 d2 d3 d4") // the list only scrolls once the cursor leaves it
	for range 4 {
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	step(tea.KeyDown, "d2 d3 d4 d5 d6")
	step(tea.KeyUp, "d2 d3 d4 d5 d6")
	step(tea.KeyEnd, "d5 d6 d7 d8 d9")
	step(tea.KeyPgUp, "d4 d5 d6 d7 d8")
	step(tea.KeyHome, "d0 d1 d2 d3 d4")
	// The cursor stays in its list: up at the top does not leave the explorer.
	step(tea.KeyUp, "d0 d1 d2 d3 d4")
	if um := m.(uiModel); um.pane != 1 || um.cur[1] != 0 || !strings.Contains(m.View().Content, "(1-5 of 10)") {
		t.Errorf("pane = %d, cur = %v\n%s", um.pane, um.cur, m.View().Content)
	}
}
