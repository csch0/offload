# offload

Move folders from your home directory to another drive and leave a symlink
behind, so apps keep finding them where they expect.

Handy for big caches (ML models, package caches, …) that you'd rather keep on
an external SSD than on your internal disk.

Typical uses: free up disk space on a Mac or Linux machine with a small
internal SSD by moving Ollama models, Hugging Face or Whisper caches, Xcode
DerivedData, or npm/pip/Homebrew caches to an external drive – without
reconfiguring any app.

```console
$ offload add ~/.cache/openwhispr
~/.cache/openwhispr (4.2G) -> /Volumes/DockSSD/.cache/openwhispr
Move and link? Quit apps using it first. [y/N] y
Copying ...
Verifying ...
Done.

$ offload list
ok       ~/.cache/openwhispr  -> /Volumes/DockSSD/.cache/openwhispr
missing  ~/.ollama/models     -> /Volumes/OtherSSD/.ollama/models
```

The path relative to `~` is mirrored under the target root, so the drive keeps
the same layout as your home folder.

## Install

```bash
go install github.com/csch0/offload@latest
```

or from a clone:

```bash
go build -o ~/.local/bin/offload .   # any directory in your PATH
```

Set a default target root, e.g. in `~/.zshrc` or `~/.bashrc`:

```bash
export OFFLOAD_ROOT=/Volumes/DockSSD
```

## Usage

```
offload add <folder> [<root>]   move a folder to the root, leave a symlink behind
offload restore <symlink>       move the data back, remove the symlink
offload list                    show offloaded folders and their status
offload sync [-a] [<root>]      scan the root for folders linked from ~, update the list
                                -a, --all: also show folders in the root without a link
offload ui                      full-screen view: disk usage, offloaded folders, explorer to add more
offload help                    show help

-y, --yes                       answer yes to every question (use with care)
```

`<root>` defaults to `$OFFLOAD_ROOT`. `-y` can go anywhere on the command line.

Examples:

```bash
offload add ~/.cache/openwhispr                    # offload to $OFFLOAD_ROOT
cd ~/.cache && offload add openwhispr              # relative paths work too
offload add ~/.cache/openwhispr /Volumes/OtherSSD  # explicit root
offload list                                       # what's offloaded?
offload restore ~/.cache/openwhispr                # bring it back
offload sync                                       # pick up links made by hand
offload sync -a                                    # ... and show data without a link
```

## Terminal UI

`offload ui` shows everything on one screen, on macOS and Linux:

```
 offload  drive: /Volumes/DockSSD

 Home   ███████████████████████░░░░░░░  177.7G of 228.3G used, 50.5G free
 Drive  █████████░░░░░░░░░░░░░░░░░░░░░  560.5G of 1862.8G used, 1302.3G free

 Offloaded
   [ ] ok      ~/.cache/openwhispr -> /Volumes/DockSSD/.cache/openwhispr
   [ ] missing ~/.ollama/models -> /Volumes/OtherSSD/.ollama/models

 Folders in ~/.cache
 > [x] uv/
   [ ] whisper/

 ↑/↓ pgup/pgdn move · → open folder · ← up · tab switch list
 space select · enter move to drive / bring back · q quit
```

- The upper list shows the offloaded folders with their live status, the lower
  one is an explorer for your home folder: `→` opens a folder, `←` goes up.
- The cursor stays in one list and each list scrolls on its own; tab switches
  between them.
- Select rows with space and press enter: folders from the explorer move to
  `$OFFLOAD_ROOT`, offloaded folders come back. Without a selection, enter acts
  on the row under the cursor. The UI lists what it will do and asks first.
- The explorer shows no sizes. To find out what is big, use a disk usage tool
  such as `dua` or `ncdu` first.
- The moves are the same copy, verify and link steps as `offload add` and
  `offload restore`. A running move can't be cancelled, so keep the window open.

## How it works

`offload add`:

1. Copy the folder to the root with `cp -Rp` (keeps permissions, timestamps
   and, on macOS, extended attributes).
2. Verify the copy: same files, same contents, same symlink targets (links are
   compared as links, so broken ones are fine). On mismatch the copy is removed
   and nothing else changes.
3. Delete the original, create the symlink and record it in the list.

`offload restore` does the same in reverse: copy back next to the symlink,
verify, replace the symlink with the folder, delete the data on the drive and
remove the entry from the list.

Commands that change something (`add`, `restore`, `sync`) always show what
they are about to do and ask first; `-y`/`--yes` answers for you. Commands that
only read (`list`, `help`) never ask and never change anything.

## The list

Offloaded folders are recorded in `~/.config/offload/links.json`
(or `$XDG_CONFIG_HOME/offload/links.json`):

```json
{
  "links": [
    {
      "link": "/Users/me/.cache/openwhispr",
      "target": "/Volumes/DockSSD/.cache/openwhispr",
      "root": "/Volumes/DockSSD",
      "moved": "2026-12-15T17:40:00+01:00"
    }
  ]
}
```

`offload list` checks every entry live:

| Status    | Meaning                                                                 |
|-----------|-------------------------------------------------------------------------|
| `ok`      | symlink in place, data reachable                                        |
| `missing` | symlink in place, but the drive isn't mounted                           |
| `stale`   | the symlink is gone (e.g. an app recreated the folder), but the old data is still on the drive – clean it up by hand |
| `gone`    | symlink and data are both gone – `offload sync` offers to remove the entry |

`offload list` only reads; it never changes the list.

## Sync

Links that `offload` didn't create itself (made by hand, or the list got lost)
are picked up with `offload sync`. It walks the root and offers to add every
folder that is linked from the matching place in `~`
(`<root>/.cache/foo` ↔ `~/.cache/foo`), and to remove entries that are `gone`.
It shows all changes and asks once:

```console
$ offload sync
add      ~/.cache/whisper -> /Volumes/DockSSD/.cache/whisper
remove   ~/.cache/old  (link and data are gone)
Scanned 12 folders in /Volumes/DockSSD: 3 linked.
Apply 2 changes to the list? [y/N]
```

`offload sync` only descends into folders that also exist in `~`, so large
caches on the drive aren't scanned. Links through an alias of the drive (e.g.
`~/Dock` → `/Volumes/DockSSD`) are recognised too.

`offload sync -a` additionally reports folders in the root that have no link,
so you can spot leftovers on the drive (only the topmost folder is shown):

```console
$ offload sync -a
unlinked /Volumes/DockSSD/.cache/old-models  (~/.cache/old-models doesn't exist)
unlinked /Volumes/DockSSD/.cache/other       (~/.cache/other points elsewhere)
unlinked /Volumes/DockSSD/.cache/whisper     (~/.cache/whisper is a regular folder)
Scanned 12 folders in /Volumes/DockSSD: 3 linked, 3 without link.
The list is up to date.
```

## Notes

- Only folders inside your home directory are supported.
- If the drive isn't mounted, apps using an offloaded folder won't find their
  data. `offload` refuses to move anything until the drive is back.
- Quit apps that use a folder before moving it.
- `offload restore` only works for folders in the list, so it never touches a
  symlink offload didn't create. Run `offload sync` first to pick up links made
  by hand.
- On macOS your terminal needs access to removable volumes (System Settings >
  Privacy & Security > Files and Folders), otherwise `offload sync` can't read
  the drive and tells you so.
- Uses `cp` and `du` from your system (macOS and Linux).

## License

MIT – see [LICENSE](LICENSE).
