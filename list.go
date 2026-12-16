package main

import (
	"fmt"
	"text/tabwriter"
)

// list shows every entry with its live status. It never changes anything;
// cleaning up entries is left to sync.
func list() error {
	st, err := loadState()
	if err != nil {
		return err
	}
	if len(st.Links) == 0 {
		fmt.Fprintln(stdout, "Nothing offloaded.")
		return nil
	}
	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	for _, e := range st.Links {
		fmt.Fprintf(w, "%s\t%s\t-> %s\n", check(e), tildify(e.Link), e.Target)
	}
	return w.Flush()
}

// check returns the live status of an entry:
//
//	ok       symlink in place, data reachable
//	missing  symlink in place, drive not mounted
//	stale    symlink gone or changed, old data still on the drive
//	gone     symlink and data gone (drive is mounted): safe to forget
func check(e Entry) string {
	target, err := readLink(e.Link)
	if err == nil && target == e.Target {
		if isDir(e.Target) {
			return "ok"
		}
		return "missing"
	}
	if isDir(e.Target) || !isDir(e.Root) {
		return "stale"
	}
	return "gone"
}
