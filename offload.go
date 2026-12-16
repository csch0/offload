package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func offload(srcArg, rootArg string) error {
	st, err := loadState()
	if err != nil {
		return err
	}
	link, err := linkPath(srcArg)
	if err != nil {
		return err
	}
	fi, err := os.Lstat(link)
	if err != nil {
		return fmt.Errorf("%s not found", srcArg)
	}

	if fi.Mode()&os.ModeSymlink != 0 {
		if st.find(link) >= 0 {
			return fmt.Errorf("%s is already offloaded", tildify(link))
		}
		return fmt.Errorf("%s is already a symlink – run offload sync to add it to the list", tildify(link))
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a folder", link)
	}

	home, err := homeDir()
	if err != nil {
		return err
	}
	rel, ok := under(home, link)
	if !ok {
		return fmt.Errorf("%s is not inside %s", link, home)
	}
	root, err := resolveRoot(rootArg)
	if err != nil {
		return err
	}
	if _, ok := under(link, root); ok || root == link {
		return fmt.Errorf("root %s is inside %s", root, link)
	}
	if _, ok := under(root, link); ok {
		return fmt.Errorf("%s is already inside root %s", link, root)
	}
	dest := filepath.Join(root, rel)
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("%s already exists", dest)
	}

	fmt.Fprintf(stdout, "%s (%s) -> %s\n", tildify(link), size(link), dest)
	if !confirm("Move and link? Quit apps using it first.") {
		return errors.New("aborted")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := copyVerified(link, dest); err != nil {
		return err
	}
	if err := os.RemoveAll(link); err != nil {
		return fmt.Errorf("copy is at %s, but removing the original failed: %w", dest, err)
	}
	if err := os.Symlink(dest, link); err != nil {
		return fmt.Errorf("data is at %s, but creating the symlink failed: %w", dest, err)
	}

	st.add(Entry{Link: link, Target: dest, Root: root, Moved: time.Now().Truncate(time.Second)})
	if err := st.save(); err != nil {
		return fmt.Errorf("moved, but saving the list failed: %w", err)
	}
	fmt.Fprintln(stdout, "Done.")
	return nil
}
