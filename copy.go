package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// copyVerified copies src to dst with cp -Rp and checks the copy with verify.
// On any problem the copy is removed again.
func copyVerified(src, dst string) error {
	fmt.Fprintln(stdout, "Copying ...")
	if out, err := exec.Command("cp", "-Rp", src, dst).CombinedOutput(); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("copy failed, nothing changed: %s", strings.TrimSpace(string(out)))
	}
	fmt.Fprintln(stdout, "Verifying ...")
	if err := verify(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("copy differs from original, nothing changed: %w", err)
	}
	return nil
}

// verify checks that dst is an exact copy of src: same entries, same types,
// same file contents and same symlink targets. Symlinks are compared as links
// and never followed, so links pointing nowhere are fine.
func verify(src, dst string) error {
	count := 0
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		count++
		rel, _ := filepath.Rel(src, path)
		a, err := os.Lstat(path)
		if err != nil {
			return err
		}
		b, err := os.Lstat(filepath.Join(dst, rel))
		if err != nil {
			return fmt.Errorf("%s is missing in the copy", rel)
		}
		if a.Mode().Type() != b.Mode().Type() {
			return fmt.Errorf("%s has a different type in the copy", rel)
		}
		switch {
		case a.Mode()&os.ModeSymlink != 0:
			ta, _ := os.Readlink(path)
			tb, _ := os.Readlink(filepath.Join(dst, rel))
			if ta != tb {
				return fmt.Errorf("symlink %s points elsewhere in the copy", rel)
			}
		case a.Mode().IsRegular():
			same, err := sameContent(path, filepath.Join(dst, rel), a.Size(), b.Size())
			if err != nil {
				return err
			}
			if !same {
				return fmt.Errorf("%s differs in the copy", rel)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// The copy must not contain anything extra.
	extra := -count
	_ = filepath.WalkDir(dst, func(string, fs.DirEntry, error) error { extra++; return nil })
	if extra != 0 {
		return fmt.Errorf("the copy has %d extra entries", extra)
	}
	return nil
}

func sameContent(a, b string, sizeA, sizeB int64) (bool, error) {
	if sizeA != sizeB {
		return false, nil
	}
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()

	bufA, bufB := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		na, errA := io.ReadFull(fa, bufA)
		nb, errB := io.ReadFull(fb, bufB)
		if !bytes.Equal(bufA[:na], bufB[:nb]) {
			return false, nil
		}
		if errA == io.EOF || errA == io.ErrUnexpectedEOF {
			return errB == io.EOF || errB == io.ErrUnexpectedEOF, nil
		}
		if errA != nil {
			return false, errA
		}
		if errB != nil {
			return false, errB
		}
	}
}

func size(p string) string {
	out, err := exec.Command("du", "-sh", p).Output()
	if err != nil {
		return "?"
	}
	if f := strings.Fields(string(out)); len(f) > 0 {
		return f[0]
	}
	return "?"
}
