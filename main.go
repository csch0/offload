// offload moves a folder from your home directory to another drive and leaves
// a symlink behind. The path relative to ~ is kept, e.g.
// ~/.cache/foo -> $OFFLOAD_ROOT/.cache/foo. Offloaded folders are tracked in
// ~/.config/offload/links.json.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/alecthomas/kong"
)

const description = `Move folders from ~ to another drive and leave a symlink behind.

The path relative to ~ is kept: ~/.cache/foo -> <root>/.cache/foo

Offloaded folders are tracked in ~/.config/offload/links.json

Set the default root e.g. in ~/.zshrc: export OFFLOAD_ROOT=/Volumes/DockSSD

Commands that change something always show what they will do and ask first.`

type CLI struct {
	Yes bool `short:"y" help:"Answer yes to every question (use with care)."`

	Add     AddCmd     `cmd:"" help:"Move a folder to the root and leave a symlink behind."`
	Restore RestoreCmd `cmd:"" help:"Move the data back and remove the symlink."`
	List    ListCmd    `cmd:"" help:"Show offloaded folders and their status."`
	Sync    SyncCmd    `cmd:"" help:"Scan the root for folders linked from ~ and update the list."`
	UI      UICmd      `cmd:"" name:"ui" help:"Full-screen view: disk usage, offloaded folders and an explorer to add more."`
}

type AddCmd struct {
	Folder string `arg:"" help:"Folder inside your home directory."`
	Root   string `arg:"" optional:"" help:"Target root (default: $OFFLOAD_ROOT)."`
}

type RestoreCmd struct {
	Symlink string `arg:"" help:"Symlink created by offload."`
}

type ListCmd struct{}

type SyncCmd struct {
	All  bool   `short:"a" help:"Also show folders in the root without a link."`
	Root string `arg:"" optional:"" help:"Root to scan (default: $OFFLOAD_ROOT)."`
}

type UICmd struct{}

func (c *UICmd) Run() error      { return ui() }
func (c *AddCmd) Run() error     { return offload(c.Folder, c.Root) }
func (c *RestoreCmd) Run() error { return restore(c.Symlink) }
func (c *ListCmd) Run() error    { return list() }
func (c *SyncCmd) Run() error    { return syncRoot(c.All, c.Root) }

var (
	stdin  io.Reader = os.Stdin
	stdout io.Writer = os.Stdout
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "offload:", err)
		os.Exit(1)
	}
}

// exited is used to stop parsing when kong wants to exit (e.g. after --help)
// without ending the process, so run stays testable.
type exited struct{}

func run(args []string) (err error) {
	if len(args) == 0 || args[0] == "help" {
		args = []string{"--help"}
	}

	var cli CLI
	parser, err := kong.New(&cli,
		kong.Name("offload"),
		kong.Description(description),
		kong.Writers(stdout, os.Stderr),
		kong.Exit(func(int) { panic(exited{}) }),
	)
	if err != nil {
		return err
	}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(exited); !ok {
				panic(r)
			}
		}
	}()

	ctx, err := parser.Parse(args)
	if err != nil {
		return fmt.Errorf("%w (see offload --help)", err)
	}
	assumeYes = cli.Yes
	return ctx.Run()
}

// assumeYes is set by -y/--yes.
var assumeYes bool

// confirm asks before every change. It is a variable so tests can replace it.
var confirm = ask

func ask(prompt string) bool {
	fmt.Fprintf(stdout, "%s [y/N] ", prompt)
	if assumeYes {
		fmt.Fprintln(stdout, "y (--yes)")
		return true
	}
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	ans := strings.TrimSpace(line)
	return ans == "y" || ans == "Y"
}
