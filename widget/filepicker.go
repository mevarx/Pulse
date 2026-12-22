package widget

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
)

// FileEntry holds one directory entry rendered by FilePicker.
type FileEntry struct {
	Name       string
	Path       string
	IsDir      bool
	IsSymlink  bool
	LinkTarget string
	Size       int64
	Mode       os.FileMode
	Hidden     bool
	Allowed    bool
}

// FilePicker is a pure-stdlib, themed interactive directory browser with
// breadcrumb header, live `/` search filter, `.` hidden-file toggle, extension
// filtering, parent-cursor memory, symlink inspection, and aligned human-readable
// byte sizes (zero external dependencies, zero globals).
type FilePicker struct {
	CurrentDir      string
	AllowedTypes    []string // e.g. []string{".go", ".md"}; empty allows all files.
	ShowHidden      bool
	ShowPermissions bool
	ShowSize        bool
	DirAllowed      bool
	FileAllowed     bool

	// SelectedPath is updated when the user confirms an allowed entry with Enter.
	SelectedPath string
	// OnSelect fires when an entry is confirmed with Enter.
	OnSelect func(path string, entry FileEntry) pulse.Cmd

	allEntries []FileEntry
	visible    []FileEntry
	cursor     int
	scroll     int
	lastHeight int
	errText    string

	filtering   bool
	filterInput *TextInput

	history []filePickerViewState
}

type filePickerViewState struct {
	cursor int
	scroll int
}

var _ pulse.Component = (*FilePicker)(nil)

// NewFilePicker constructs a FilePicker rooted at dir (defaults to ".").
func NewFilePicker(dir string) *FilePicker {
	if dir == "" {
		dir = "."
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	fi := NewTextInput()
	fi.Prompt = "/ "
	fi.Placeholder = "filter files..."
	fp := &FilePicker{
		CurrentDir:      dir,
		ShowPermissions: true,
		ShowSize:        true,
		FileAllowed:     true,
		filterInput:     fi,
	}
	fp.LoadDir()
	return fp
}

// LoadDir reads CurrentDir synchronously, sorts directories first then
// case-insensitively by name, and refreshes the filtered view.
func (fp *FilePicker) LoadDir() error {
	raw, err := os.ReadDir(fp.CurrentDir)
	if err != nil {
		fp.errText = err.Error()
		fp.allEntries = nil
		fp.visible = nil
		fp.cursor = 0
		fp.scroll = 0
		return err
	}
	fp.errText = ""
	entries := make([]FileEntry, 0, len(raw))
	for _, de := range raw {
		name := de.Name()
		full := filepath.Join(fp.CurrentDir, name)
		info, infoErr := de.Info()
		if infoErr != nil {
			continue
		}
		isSym := info.Mode()&os.ModeSymlink != 0
		isDir := de.IsDir()
		target := ""
		if isSym {
			if resolved, symErr := filepath.EvalSymlinks(full); symErr == nil {
				target = resolved
				if st, stErr := os.Stat(resolved); stErr == nil && st.IsDir() {
					isDir = true
				}
			}
		}
		hidden := strings.HasPrefix(name, ".")
		allowed := fp.isAllowedName(name, isDir)
		entries = append(entries, FileEntry{
			Name:       name,
			Path:       full,
			IsDir:      isDir,
			IsSymlink:  isSym,
			LinkTarget: target,
			Size:       info.Size(),
			Mode:       info.Mode(),
			Hidden:     hidden,
			Allowed:    allowed,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		li := strings.ToLower(entries[i].Name)
		lj := strings.ToLower(entries[j].Name)
		if li != lj {
			return li < lj
		}
		return entries[i].Name < entries[j].Name
	})
	fp.allEntries = entries
	fp.applyFilter()
	return nil
}

// SetAllowedTypes updates AllowedTypes (case-insensitive suffixes) and refreshes.
func (fp *FilePicker) SetAllowedTypes(exts ...string) {
	fp.AllowedTypes = append([]string(nil), exts...)
	for i := range fp.allEntries {
		fp.allEntries[i].Allowed = fp.isAllowedName(fp.allEntries[i].Name, fp.allEntries[i].IsDir)
	}
	fp.applyFilter()
}

// Highlighted returns the currently focused FileEntry, if any.
func (fp *FilePicker) Highlighted() (FileEntry, bool) {
	if len(fp.visible) == 0 || fp.cursor < 0 || fp.cursor >= len(fp.visible) {
		return FileEntry{}, false
	}
	return fp.visible[fp.cursor], true
}

// Filtering reports whether inline `/` filter input is active.
func (fp *FilePicker) Filtering() bool { return fp.filtering }

// Update handles navigation, inline filtering, hidden-file toggle, directory
// traversal, and Enter selection.
func (fp *FilePicker) Update(msg pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	k, ok := msg.(pulse.KeyMsg)
	if !ok {
		return nil
	}

	if fp.filtering {
		switch k.String() {
		case "esc":
			fp.filtering = false
			fp.filterInput.Blur()
			fp.filterInput.SetValue("")
			fp.applyFilter()
			return nil
		case "enter":
			fp.filtering = false
			fp.filterInput.Blur()
			return nil
		default:
			cmd := fp.filterInput.Update(msg, ctx)
			fp.applyFilter()
			return cmd
		}
	}

	switch k.String() {
	case "/":
		fp.filtering = true
		fp.filterInput.Focus()
		return nil
	case ".":
		fp.ShowHidden = !fp.ShowHidden
		fp.applyFilter()
		return nil
	case "up", "k":
		fp.moveCursor(-1)
	case "down", "j":
		fp.moveCursor(1)
	case "pgup", "K":
		fp.moveCursor(-max(1, fp.listHeight()))
	case "pgdown", "J":
		fp.moveCursor(max(1, fp.listHeight()))
	case "home", "g":
		fp.cursor = 0
		fp.scroll = 0
	case "end", "G":
		if len(fp.visible) > 0 {
			fp.cursor = len(fp.visible) - 1
			fp.ensureVisible()
		}
	case "left", "h", "backspace":
		fp.goParent()
	case "right", "l":
		if entry, has := fp.Highlighted(); has && entry.IsDir {
			fp.enterDir(entry.Path)
		}
	case "enter":
		entry, has := fp.Highlighted()
		if !has {
			return nil
		}
		if entry.IsDir {
			if fp.DirAllowed {
				fp.SelectedPath = entry.Path
				if fp.OnSelect != nil {
					return fp.OnSelect(entry.Path, entry)
				}
			}
			fp.enterDir(entry.Path)
			return nil
		}
		if fp.FileAllowed && entry.Allowed {
			fp.SelectedPath = entry.Path
			if fp.OnSelect != nil {
				return fp.OnSelect(entry.Path, entry)
			}
		}
	}
	return nil
}

// Render paints the breadcrumb header, optional filter input, aligned file
// list, and empty/error states into buf.
func (fp *FilePicker) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgBase
	buf.Clear(ctx.Style(tok.FgBase, bg))

	y := 0
	// 1. Breadcrumb header bar with path + badges.
	hdrBg := tok.BgSubtle
	buf.FillRect(0, y, buf.Width, 1, ' ', ctx.Style(tok.FgBase, hdrBg))
	unit := "items"
	if len(fp.visible) == 1 {
		unit = "item"
	}
	right := fmt.Sprintf(" %d %s ", len(fp.visible), unit)
	if fp.ShowHidden {
		right = " [H] " + right
	}
	if len(fp.AllowedTypes) > 0 {
		right = " " + strings.Join(fp.AllowedTypes, ",") + " " + right
	}
	rw := gfx.StringWidth(right)
	dirLabel := TruncateToWidth(" "+fp.CurrentDir, max(0, buf.Width-rw-1))
	buf.WriteString(0, y, dirLabel, ctx.Style(tok.Primary, hdrBg).Bold())
	if buf.Width > rw {
		buf.WriteString(buf.Width-rw, y, right, ctx.Style(tok.FgSubtle, hdrBg))
	}
	y++

	// 2. Optional inline search bar.
	if (fp.filtering || fp.filterInput.Value() != "") && y < buf.Height {
		fBuf := gfx.NewBuffer(buf.Width, 1)
		fBuf.Clear(ctx.Style(tok.FgBase, tok.BgElevated))
		fp.filterInput.Render(ctx, fBuf)
		for x := 0; x < buf.Width; x++ {
			c := fBuf.At(x, 0)
			buf.Set(x, y, c.Rune, c.Style)
		}
		y++
	}

	listH := max(0, buf.Height-y)
	fp.lastHeight = listH
	if listH <= 0 {
		return
	}
	fp.ensureVisible()

	if fp.errText != "" {
		msg := TruncateToWidth("  Error: "+fp.errText, buf.Width)
		buf.WriteString(0, y, msg, ctx.Style(tok.Error, bg).Bold())
		return
	}
	if len(fp.visible) == 0 {
		emptyMsg := "  No matching files — press / to clear filter or . to toggle hidden files."
		if fp.filterInput.Value() == "" && !fp.ShowHidden {
			emptyMsg = "  Empty directory — press . to show hidden files or h to go up."
		}
		buf.WriteString(0, y, TruncateToWidth(emptyMsg, buf.Width), ctx.Style(tok.FgMuted, bg))
		return
	}

	showPerm := fp.ShowPermissions && buf.Width >= 48
	showSize := fp.ShowSize && buf.Width >= 30
	permW := 0
	if showPerm {
		permW = 11
	}
	sizeW := 0
	if showSize {
		sizeW = 9
	}

	for row := 0; row < listH; row++ {
		idx := fp.scroll + row
		if idx >= len(fp.visible) {
			break
		}
		e := fp.visible[idx]
		dy := y + row
		selected := idx == fp.cursor

		rowBg := bg
		if selected {
			rowBg = tok.BgElevated
			buf.FillRect(0, dy, buf.Width, 1, ' ', ctx.Style(tok.FgBase, rowBg))
		}

		// Leading marker & type icon.
		marker := "  "
		if selected {
			marker = "▌ "
		}
		markerFg := tok.Border
		if selected {
			markerFg = tok.Primary
		}
		cx := buf.WriteString(0, dy, marker, ctx.Style(markerFg, rowBg).Bold())

		icon := "· "
		nameFg := tok.FgBase
		switch {
		case e.IsDir:
			icon = "▸ "
			nameFg = tok.Primary
		case e.IsSymlink:
			icon = "↗ "
			nameFg = tok.Accent
		case !e.Allowed:
			icon = "· "
			nameFg = tok.FgMuted
		}
		cx += buf.WriteString(cx, dy, icon, ctx.Style(nameFg, rowBg).Bold())

		// Right-aligned permissions & human-readable size columns.
		metaX := buf.Width - 1
		if showSize {
			sizeStr := FormatByteSize(e.Size)
			if e.IsDir {
				sizeStr = "  <dir>"
			}
			sx := metaX - sizeW + 1
			buf.WriteString(sx, dy, fmt.Sprintf("%*s", sizeW-1, sizeStr), ctx.Style(tok.FgSubtle, rowBg))
			metaX = sx - 1
		}
		if showPerm {
			px := metaX - permW + 1
			buf.WriteString(px, dy, TruncateToWidth(e.Mode.String(), permW-1), ctx.Style(tok.FgMuted, rowBg))
			metaX = px - 1
		}

		displayName := e.Name
		if e.IsDir {
			displayName += "/"
		} else if e.IsSymlink && e.LinkTarget != "" {
			displayName += " → " + e.LinkTarget
		}
		nameSt := ctx.Style(nameFg, rowBg)
		if selected || e.IsDir {
			nameSt = nameSt.Bold()
		}
		buf.WriteString(cx, dy, TruncateToWidth(displayName, max(0, metaX-cx)), nameSt)
	}
}

func (fp *FilePicker) enterDir(next string) {
	fp.history = append(fp.history, filePickerViewState{cursor: fp.cursor, scroll: fp.scroll})
	fp.CurrentDir = next
	fp.filterInput.SetValue("")
	fp.cursor = 0
	fp.scroll = 0
	_ = fp.LoadDir()
}

func (fp *FilePicker) goParent() {
	parent := filepath.Dir(fp.CurrentDir)
	if parent == fp.CurrentDir {
		return
	}
	fp.CurrentDir = parent
	fp.filterInput.SetValue("")
	_ = fp.LoadDir()
	if n := len(fp.history); n > 0 {
		prev := fp.history[n-1]
		fp.history = fp.history[:n-1]
		fp.cursor = min(prev.cursor, max(0, len(fp.visible)-1))
		fp.scroll = max(0, min(prev.scroll, fp.cursor))
	} else {
		fp.cursor = 0
		fp.scroll = 0
	}
	fp.ensureVisible()
}

func (fp *FilePicker) moveCursor(delta int) {
	if len(fp.visible) == 0 {
		fp.cursor = 0
		fp.scroll = 0
		return
	}
	fp.cursor += delta
	if fp.cursor < 0 {
		fp.cursor = 0
	} else if fp.cursor >= len(fp.visible) {
		fp.cursor = len(fp.visible) - 1
	}
	fp.ensureVisible()
}

func (fp *FilePicker) listHeight() int {
	if fp.lastHeight > 0 {
		return fp.lastHeight
	}
	return 10
}

func (fp *FilePicker) ensureVisible() {
	lh := fp.listHeight()
	if lh <= 0 || len(fp.visible) == 0 {
		fp.scroll = 0
		return
	}
	if fp.cursor < fp.scroll {
		fp.scroll = fp.cursor
	}
	if fp.cursor >= fp.scroll+lh {
		fp.scroll = fp.cursor - lh + 1
	}
	maxScroll := max(0, len(fp.visible)-lh)
	if fp.scroll > maxScroll {
		fp.scroll = maxScroll
	}
	if fp.scroll < 0 {
		fp.scroll = 0
	}
}

func (fp *FilePicker) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(fp.filterInput.Value()))
	out := make([]FileEntry, 0, len(fp.allEntries))
	for _, e := range fp.allEntries {
		if e.Hidden && !fp.ShowHidden {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(e.Name), query) {
			continue
		}
		out = append(out, e)
	}
	fp.visible = out
	if fp.cursor >= len(fp.visible) {
		fp.cursor = max(0, len(fp.visible)-1)
	}
	fp.ensureVisible()
}

func (fp *FilePicker) isAllowedName(name string, isDir bool) bool {
	if isDir || len(fp.AllowedTypes) == 0 {
		return true
	}
	lower := strings.ToLower(name)
	for _, ext := range fp.AllowedTypes {
		if strings.HasSuffix(lower, strings.ToLower(ext)) {
			return true
		}
	}
	return false
}

// FormatByteSize formats byte counts cleanly without external dependencies.
func FormatByteSize(bytes int64) string {
	if bytes < 0 {
		bytes = 0
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	suffixes := [5]string{"KB", "MB", "GB", "TB", "PB"}
	return fmt.Sprintf("%.1f %s", float64(bytes)/float64(div), suffixes[exp])
}
