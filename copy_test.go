package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOffloadWithSymlinksInside(t *testing.T) {
	home, drive, _ := setup(t)
	hf := filepath.Join(home, ".cache/hf")
	must(t, os.MkdirAll(filepath.Join(hf, "blobs"), 0o755))
	must(t, os.MkdirAll(filepath.Join(hf, "snap"), 0o755))
	must(t, os.WriteFile(filepath.Join(hf, "blobs/b1"), []byte("x"), 0o644))
	must(t, os.Symlink("../blobs/b1", filepath.Join(hf, "snap/ok")))
	must(t, os.Symlink("../blobs/gone", filepath.Join(hf, "snap/dangling")))

	must(t, run([]string{"add", hf}))

	for name, want := range map[string]string{"ok": "../blobs/b1", "dangling": "../blobs/gone"} {
		got, err := os.Readlink(filepath.Join(drive, ".cache/hf/snap", name))
		if err != nil || got != want {
			t.Errorf("link %s = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestVerify(t *testing.T) {
	base := t.TempDir()
	src, dst := filepath.Join(base, "src"), filepath.Join(base, "dst")
	for _, d := range []string{src, dst} {
		must(t, os.MkdirAll(filepath.Join(d, "sub"), 0o755))
		must(t, os.WriteFile(filepath.Join(d, "sub/f"), []byte("same"), 0o644))
		must(t, os.Symlink("sub/f", filepath.Join(d, "l")))
	}
	must(t, verify(src, dst))

	cases := []struct {
		name string
		edit func()
		want string
	}{
		{"content", func() { os.WriteFile(filepath.Join(dst, "sub/f"), []byte("diff"), 0o644) }, "sub/f differs"},
		{"missing", func() { os.Remove(filepath.Join(dst, "sub/f")) }, "sub/f is missing"},
		{"link", func() { os.Remove(filepath.Join(dst, "l")); os.Symlink("x", filepath.Join(dst, "l")) }, "symlink l points elsewhere"},
		{"extra", func() { os.WriteFile(filepath.Join(dst, "new"), nil, 0o644) }, "1 extra"},
	}
	for _, c := range cases {
		// reset dst
		must(t, os.RemoveAll(dst))
		must(t, os.MkdirAll(filepath.Join(dst, "sub"), 0o755))
		must(t, os.WriteFile(filepath.Join(dst, "sub/f"), []byte("same"), 0o644))
		must(t, os.Symlink("sub/f", filepath.Join(dst, "l")))
		c.edit()
		err := verify(src, dst)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}
