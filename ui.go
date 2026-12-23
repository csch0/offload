package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// subdirs returns the real folders in dir, sorted by name. Symlinks are
// skipped: offloaded folders are in the list above.
func subdirs(dir string) []string {
	ents, _ := os.ReadDir(dir)
	var paths []string
	for _, e := range ents {
		if e.IsDir() {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths
}

func human(kb int64) string {
	if kb >= 1<<20 {
		return fmt.Sprintf("%.1fG", float64(kb)/(1<<20))
	}
	return fmt.Sprintf("%dM", kb>>10)
}

// diskKB returns the size and the free space of the disk that holds p.
func diskKB(p string) (total, free int64, ok bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(p, &st) != nil || st.Blocks == 0 {
		return 0, 0, false
	}
	bs := uint64(st.Bsize)
	return int64(st.Blocks * bs / 1024), int64(st.Bavail * bs / 1024), true
}

// job is one row of the list, and one move once it is confirmed.
type job struct {
	path    string
	restore bool // offloaded folder: bring it back; otherwise move it to the drive
}

type (
	jobDone struct {
		job job
		err error
	}
	phaseMsg string
)

type uiModel struct {
	home, root  string
	rootErr     error
	dir         string // folder shown in the explorer
	entries     []Entry
	dirs        []string
	sel         map[job]bool
	pane        int    // list with the cursor: 0 offloaded folders, 1 explorer
	cur, top    [2]int // per list: cursor row and first row shown
	confirming  []job
	queue       []job
	busy, phase string
	log         []string
	height      int
}

func (m uiModel) Init() tea.Cmd { return nil }

// reload reads the list and the folders of the explorer again.
func (m uiModel) reload() uiModel {
	m.root, m.rootErr = resolveRoot("")
	if st, err := loadState(); err != nil {
		m.log = append(m.log, "✗ "+err.Error())
	} else {
		m.entries = st.Links
	}
	m.dirs = subdirs(m.dir)
	return m
}

// heights returns how many rows of each list fit on the screen: the offloaded
// folders get up to a third, the explorer the rest.
func (m uiModel) heights() [2]int {
	if m.height == 0 {
		return [2]int{len(m.entries), len(m.dirs)} // size not known yet: everything
	}
	avail := max(m.height-16, 6) // 16: disk header, list titles, log and key help
	a := min(max(len(m.entries), 1), max(avail/3, 3))
	return [2]int{a, avail - a}
}

// fix keeps each cursor inside its list and each list scrolled to its cursor.
func (m uiModel) fix() uiModel {
	h := m.heights()
	for p := range 2 {
		n := len(m.rows(p))
		m.cur[p] = max(min(m.cur[p], n-1), 0)
		m.top[p] = max(min(m.top[p], m.cur[p], n-h[p]), m.cur[p]-h[p]+1, 0)
	}
	return m
}

// open shows dir in the explorer, with the cursor on the folder we came from.
func (m uiModel) open(dir string) uiModel {
	from := m.dir
	m.dir = dir
	m = m.reload()
	m.pane, m.cur[1], m.top[1] = 1, 0, 0
	for i, d := range m.dirs {
		if d == from {
			m.cur[1] = i
		}
	}
	return m
}

// rows returns the rows of one list.
func (m uiModel) rows(pane int) []job {
	var rows []job
	if pane == 0 {
		for _, e := range m.entries {
			rows = append(rows, job{path: e.Link, restore: true})
		}
		return rows
	}
	for _, d := range m.dirs {
		rows = append(rows, job{path: d})
	}
	return rows
}

// next starts the next confirmed move, or reloads when all are done.
func (m uiModel) next() (uiModel, tea.Cmd) {
	if len(m.queue) == 0 {
		m.busy, m.sel = "", map[job]bool{}
		return m.reload(), nil
	}
	j := m.queue[0]
	m.queue = m.queue[1:]
	m.busy, m.phase = "Moving "+tildify(j.path)+" to the drive", ""
	if j.restore {
		m.busy = "Bringing back " + tildify(j.path)
	}
	return m, func() tea.Msg {
		if j.restore {
			return jobDone{j, restore(j.path)}
		}
		return jobDone{j, offload(j.path, "")}
	}
}

func (m uiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := m.update(msg)
	return m.fix(), cmd
}

func (m uiModel) update(msg tea.Msg) (uiModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
	case phaseMsg:
		m.phase = string(msg)
	case jobDone:
		switch {
		case msg.err != nil:
			m.log = append(m.log, "✗ "+msg.err.Error())
		case msg.job.restore:
			m.log = append(m.log, "✓ "+tildify(msg.job.path)+" is back")
		default:
			m.log = append(m.log, "✓ "+tildify(msg.job.path)+" moved to the drive")
		}
		return m.next()
	case tea.KeyPressMsg:
		return m.key(msg.String())
	}
	return m, nil
}

func (m uiModel) key(k string) (uiModel, tea.Cmd) {
	rows := m.rows(m.pane)
	cur := &m.cur[m.pane] // fix brings it back into the list
	onRow := *cur < len(rows)
	switch {
	case m.busy != "":
		// shortcut: a running move can't be cancelled (stopping halfway leaves a
		// partial copy on the drive), add a cancel once moves take too long to wait.
	case k == "ctrl+c":
		return m, tea.Quit
	case m.confirming != nil:
		if k != "y" {
			m.confirming = nil
			break
		}
		m.queue, m.confirming = m.confirming, nil
		return m.next()
	case k == "q":
		return m, tea.Quit
	case k == "up" || k == "k":
		*cur--
	case k == "down" || k == "j":
		*cur++
	case k == "pgup":
		*cur -= m.heights()[m.pane]
	case k == "pgdown":
		*cur += m.heights()[m.pane]
	case k == "home" || k == "g":
		*cur = 0
	case k == "end" || k == "G":
		*cur = len(rows) - 1
	case (k == "right" || k == "l") && m.pane == 1 && onRow:
		return m.open(rows[*cur].path), nil
	case (k == "left" || k == "h") && m.pane == 1 && m.dir != m.home:
		return m.open(filepath.Dir(m.dir)), nil
	case k == "tab":
		m.pane = 1 - m.pane
	case (k == " " || k == "space") && onRow:
		m.sel[rows[*cur]] = !m.sel[rows[*cur]]
	case k == "enter":
		for _, r := range append(m.rows(0), m.rows(1)...) {
			if m.sel[r] {
				m.confirming = append(m.confirming, r)
			}
		}
		if m.confirming == nil && onRow {
			m.confirming = []job{rows[*cur]}
		}
	}
	return m, nil
}

var (
	bold = lipgloss.NewStyle().Bold(true)
	dim  = lipgloss.NewStyle().Faint(true)
	good = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	warn = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
)

func diskLine(name, p string) string {
	total, free, ok := diskKB(p)
	if !ok {
		return fmt.Sprintf(" %-6s not available", name)
	}
	const width = 30
	n := int((total - free) * width / total)
	return fmt.Sprintf(" %-6s %s%s  %s of %s used, %s free", name,
		strings.Repeat("█", n), dim.Render(strings.Repeat("░", width-n)),
		human(total-free), human(total), human(free))
}

func (m uiModel) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m uiModel) render() string {
	var b strings.Builder
	drive := m.root
	if m.rootErr != nil {
		drive = m.rootErr.Error()
	}
	fmt.Fprintf(&b, "%s  %s\n\n%s\n%s\n\n", bold.Render(" offload"), dim.Render("drive: "+drive),
		diskLine("Home", m.home), diskLine("Drive", m.root))

	if m.confirming != nil {
		for _, j := range m.confirming {
			what := "move to drive"
			if j.restore {
				what = "bring back"
			}
			fmt.Fprintf(&b, "   %-14s %s\n", what, tildify(j.path))
		}
		b.WriteString("\n   Quit apps that use these folders first.\n   Proceed? y = yes, any other key = cancel\n")
		return b.String()
	}

	h := m.heights()
	list := func(p int, title, empty string, text func(i int) string) {
		rows := m.rows(p)
		end := min(m.top[p]+h[p], len(rows))
		if len(rows) > h[p] {
			title += fmt.Sprintf("  (%d-%d of %d)", m.top[p]+1, end, len(rows))
		}
		if p == m.pane {
			title = bold.Render(title)
		}
		b.WriteString(" " + title + "\n")
		for i := m.top[p]; i < end; i++ {
			mark, box := " ", "[ ]"
			if p == m.pane && i == m.cur[p] {
				mark = ">"
			}
			if m.sel[rows[i]] {
				box = "[x]"
			}
			fmt.Fprintf(&b, " %s %s %s\n", mark, box, text(i))
		}
		if len(rows) == 0 {
			b.WriteString(dim.Render("   "+empty) + "\n")
		}
		b.WriteString("\n")
	}
	list(0, "Offloaded", "nothing yet", func(i int) string {
		e := m.entries[i]
		status, style := check(e), good
		if status != "ok" {
			style = warn
		}
		return style.Render(fmt.Sprintf("%-8s", status)) + tildify(e.Link) + dim.Render(" -> "+e.Target)
	})
	head := "Folders in ~"
	if m.dir != m.home {
		head = "Folders in " + tildify(m.dir)
	}
	list(1, head, "no folders here", func(i int) string { return filepath.Base(m.dirs[i]) + "/" })

	for _, l := range m.log[max(0, len(m.log)-3):] {
		b.WriteString(" " + l + "\n")
	}
	if m.busy != "" {
		fmt.Fprintf(&b, " %s  %s  (%d more waiting)  Keep this window open.\n", m.busy, m.phase, len(m.queue))
	} else {
		b.WriteString(dim.Render(" ↑/↓ pgup/pgdn move · → open folder · ← up · tab switch list\n"+
			" space select · enter move to drive / bring back · q quit") + "\n")
	}
	return b.String()
}

// progress shows what add and restore print ("Copying ...") as the status line.
type progress struct{ p *tea.Program }

func (w progress) Write(b []byte) (int, error) {
	if s := strings.TrimSpace(string(b)); s != "" {
		go w.p.Send(phaseMsg(s))
	}
	return len(b), nil
}

func ui() error {
	home, err := homeDir()
	if err != nil {
		return err
	}
	m := uiModel{home: home, dir: home, pane: 1, sel: map[job]bool{}}.reload()
	p := tea.NewProgram(m)
	// The UI asks before every move itself, so the commands must not ask again.
	assumeYes, stdout = true, progress{p}
	_, err = p.Run()
	return err
}
