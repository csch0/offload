package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// syncRoot walks root and adds every folder that is linked from the matching
// place in ~ to the list. It only descends into folders that also exist as
// regular folders in ~. With all it also reports folders without a link.
func syncRoot(all bool, rootArg string) error {
	st, err := loadState()
	if err != nil {
		return err
	}
	root, err := resolveRoot(rootArg)
	if err != nil {
		return err
	}
	home, err := homeDir()
	if err != nil {
		return err
	}

	report := func(kind, path, why string) {
		if all {
			fmt.Fprintf(stdout, "%-8s %s  (%s)\n", kind, path, why)
		}
	}

	// WalkDir doesn't follow symlinks, not even for the start folder, so
	// resolve the root first (e.g. ~/Dock -> /Volumes/DockSSD).
	walkRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}

	var adds []Entry
	scanned, found, unlinked, failed := 0, 0, 0, 0
	err = filepath.WalkDir(walkRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if path == walkRoot {
				return fmt.Errorf("cannot read %s: %w", root, err)
			}
			failed++
			fmt.Fprintf(os.Stderr, "offload: cannot read %s: %v\n", path, err)
			return nil
		}
		if path == walkRoot || !d.IsDir() {
			return nil
		}
		scanned++
		rel, _ := filepath.Rel(walkRoot, path)
		link := filepath.Join(home, rel)
		short := tildify(link)

		fi, err := os.Lstat(link)
		switch {
		case err != nil:
			unlinked++
			report("unlinked", path, short+" doesn't exist")
			return filepath.SkipDir

		case fi.Mode()&os.ModeSymlink == 0 && fi.IsDir():
			if hasFiles(path) {
				// offload only creates plain parent folders on the drive, so a
				// folder with files in it is data, not a parent: stop here.
				unlinked++
				report("unlinked", path, short+" is a regular folder")
				return filepath.SkipDir
			}
			return nil // parent folder like ~/.cache: look deeper

		case fi.Mode()&os.ModeSymlink == 0:
			unlinked++
			report("unlinked", path, short+" is a file")
			return filepath.SkipDir
		}

		target, err := readLink(link)
		if err != nil || !samePath(target, path) {
			unlinked++
			report("unlinked", path, short+" points elsewhere")
			return filepath.SkipDir
		}
		found++
		if st.find(link) < 0 {
			adds = append(adds, Entry{Link: link, Target: target, Root: root, Moved: time.Now().Truncate(time.Second)})
			fmt.Fprintf(stdout, "add      %s -> %s\n", short, target)
		}
		return filepath.SkipDir
	})
	if err != nil {
		return err
	}

	// Entries whose link and data are both gone can be forgotten.
	var removes []string
	for _, e := range st.Links {
		if check(e) == "gone" {
			removes = append(removes, e.Link)
			fmt.Fprintf(stdout, "remove   %s  (link and data are gone)\n", tildify(e.Link))
		}
	}

	fmt.Fprintf(stdout, "Scanned %d folders in %s: %d linked", scanned, root, found)
	if all {
		fmt.Fprintf(stdout, ", %d without link", unlinked)
	}
	fmt.Fprintln(stdout, ".")
	if failed > 0 {
		fmt.Fprintf(stdout, "%d folders could not be read. On macOS, allow your terminal access to\n"+
			"removable volumes (System Settings > Privacy & Security > Files and Folders).\n", failed)
	}

	changes := len(adds) + len(removes)
	if changes == 0 {
		fmt.Fprintln(stdout, "The list is up to date.")
		return nil
	}
	noun := "changes"
	if changes == 1 {
		noun = "change"
	}
	if !confirm(fmt.Sprintf("Apply %d %s to the list?", changes, noun)) {
		return errors.New("aborted")
	}
	for _, e := range adds {
		st.add(e)
	}
	for _, l := range removes {
		st.remove(l)
	}
	if err := st.save(); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Done.")
	return nil
}

// hasFiles reports whether dir directly contains files, ignoring the
// metadata macOS leaves on external drives (.DS_Store, ._*, .localized).
func hasFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || name == ".DS_Store" || name == ".localized" || strings.HasPrefix(name, "._") {
			continue
		}
		return true
	}
	return false
}
