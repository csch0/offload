package main

import (
	"errors"
	"fmt"
	"os"
)

func restore(linkArg string) error {
	st, err := loadState()
	if err != nil {
		return err
	}
	link, err := linkPath(linkArg)
	if err != nil {
		return err
	}
	fi, err := os.Lstat(link)
	if err != nil {
		return fmt.Errorf("%s not found", linkArg)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("%s is not a symlink (run offload list to see its status)", tildify(link))
	}

	// Only restore links offload knows about: restoring deletes the target, and
	// for an unrelated link (e.g. ~/Dock -> /Volumes/SSD) that would be fatal.
	i := st.find(link)
	if i < 0 {
		return fmt.Errorf("%s is not managed by offload – run offload sync to add it to the list first", tildify(link))
	}
	target, err := readLink(link)
	if err != nil {
		return err
	}
	if !samePath(target, st.Links[i].Target) {
		return fmt.Errorf("%s points to %s, but the list says %s – check by hand", tildify(link), target, st.Links[i].Target)
	}
	if !isDir(target) {
		return fmt.Errorf("%s not found – is the drive mounted?", target)
	}
	tmp := link + ".offload-tmp"
	if _, err := os.Lstat(tmp); err == nil {
		return fmt.Errorf("%s exists (left over from an earlier run?) – remove it first", tmp)
	}

	fmt.Fprintf(stdout, "%s (%s) -> %s\n", target, size(target), tildify(link))
	if !confirm("Move data back?") {
		return errors.New("aborted")
	}
	if err := copyVerified(target, tmp); err != nil {
		return err
	}
	if err := os.Remove(link); err != nil {
		return err
	}
	if err := os.Rename(tmp, link); err != nil {
		_ = os.Symlink(target, link)
		return fmt.Errorf("renaming failed, symlink restored, copy left at %s: %w", tmp, err)
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("data is back, but deleting %s failed: %w", target, err)
	}

	st.remove(link)
	if err := st.save(); err != nil {
		return fmt.Errorf("restored, but saving the list failed: %w", err)
	}
	fmt.Fprintln(stdout, "Done.")
	return nil
}
