// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
)

type fileEntry struct {
	name     string
	isDir    bool
	isParent bool
	isNewDir bool
	size     int64
}

type fileBrowser struct {
	open       bool
	mode       string
	root       string
	dir        string
	entries    []fileEntry
	marked     map[string]bool
	selected   int
	scroll     int
	showHidden bool
	errText    string
}

func (fb *fileBrowser) openBrowser(mode string) {
	if mode == "" {
		mode = "attach"
	}
	fb.mode = mode
	fb.open = true
	fb.errText = ""
	keepName := ""
	if fb.selected >= 0 && fb.selected < len(fb.entries) {
		e := fb.entries[fb.selected]
		if !e.isParent && !e.isNewDir {
			keepName = e.name
		}
	}
	if fb.root != "" {
		if fb.dir != "" && isWithinRoot(fb.root, fb.dir) && fb.load(fb.dir, keepName) {
			return
		}
		fb.load(fb.root, "")
		return
	}
	if fb.dir != "" && fb.load(fb.dir, keepName) {
		return
	}
	if cwd, err := os.Getwd(); err == nil && fb.load(cwd, "") {
		return
	}
	if !fb.load(".", "") {
		fb.load("/", "")
	}
}

func (fb *fileBrowser) load(targetDir string, selectName string) bool {
	abs, err := filepath.Abs(targetDir)
	if err != nil {
		fb.errText = err.Error()
		return false
	}
	if fb.root != "" {
		realTarget, err := resolveWithinRoot(abs, fb.root)
		if err != nil {
			fb.errText = err.Error()
			return false
		}
		abs = realTarget
	}
	dirEntries, err := os.ReadDir(abs)
	if err != nil {
		fb.errText = err.Error()
		return false
	}
	var dirs []fileEntry
	var files []fileEntry
	for _, entry := range dirEntries {
		name := entry.Name()
		if !fb.showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		entryPath := filepath.Join(abs, name)
		if fb.root != "" {
			realEntry, err := filepath.EvalSymlinks(entryPath)
			if err != nil || !isWithinRoot(fb.root, realEntry) {
				continue
			}
			entryPath = realEntry
		}
		isDir := entry.IsDir()
		size := int64(-1)
		if info, err := os.Stat(entryPath); err == nil {
			isDir = info.IsDir()
			size = info.Size()
		}
		fe := fileEntry{
			name:  name,
			isDir: isDir,
			size:  size,
		}
		if isDir {
			dirs = append(dirs, fe)
		} else {
			files = append(files, fe)
		}
	}
	less := func(slice []fileEntry) func(i, j int) bool {
		return func(i, j int) bool {
			li := strings.ToLower(slice[i].name)
			lj := strings.ToLower(slice[j].name)
			if li != lj {
				return li < lj
			}
			return slice[i].name < slice[j].name
		}
	}
	sort.Slice(dirs, less(dirs))
	sort.Slice(files, less(files))

	var list []fileEntry
	parent := filepath.Dir(abs)
	if parent != abs && (fb.root == "" || filepath.Clean(abs) != filepath.Clean(fb.root)) {
		list = append(list, fileEntry{name: "..", isDir: true, isParent: true})
	}
	list = append(list, fileEntry{name: "+ New folder", isNewDir: true})
	list = append(list, dirs...)
	list = append(list, files...)

	fb.dir = abs
	fb.entries = list
	fb.selected = 0
	fb.scroll = 0
	fb.errText = ""
	if selectName != "" {
		for i, e := range list {
			if !e.isNewDir && !e.isParent && e.name == selectName {
				fb.selected = i
				break
			}
		}
	}
	return true
}

func (fb *fileBrowser) goUp() {
	if fb.root != "" && filepath.Clean(fb.dir) == filepath.Clean(fb.root) {
		return
	}
	parent := filepath.Dir(fb.dir)
	if parent == fb.dir {
		return
	}
	if fb.root != "" && !isWithinRoot(fb.root, parent) {
		return
	}
	prevName := filepath.Base(fb.dir)
	fb.load(parent, prevName)
}

func (fb *fileBrowser) markedSize() int {
	total := 0
	for p := range fb.marked {
		if info, err := os.Stat(p); err == nil {
			total += int(info.Size())
		}
	}
	return total
}

func (fb *fileBrowser) markedList() []string {
	list := make([]string, 0, len(fb.marked))
	for p := range fb.marked {
		list = append(list, p)
	}
	sort.Strings(list)
	return list
}

func (fb *fileBrowser) visibleRows(height int) int {
	maxList := height - 8
	if maxList > 14 {
		maxList = 14
	}
	if maxList < 3 {
		maxList = 3
	}
	if height-6 < maxList {
		maxList = height - 6
	}
	if maxList < 1 {
		maxList = 1
	}
	return maxList
}

func (fb *fileBrowser) handleKey(ev *tcell.EventKey, height int) ([]string, string) {
	isLoad := fb.mode == "load"
	listH := fb.visibleRows(height)
	n := len(fb.entries)
	clamp := func() {
		if n == 0 {
			fb.selected = 0
			return
		}
		if fb.selected < 0 {
			fb.selected = 0
		}
		if fb.selected >= n {
			fb.selected = n - 1
		}
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		fb.open = false
		fb.errText = ""
		return nil, "cancel"
	case tcell.KeyUp:
		fb.selected--
		fb.errText = ""
		clamp()
	case tcell.KeyDown:
		fb.selected++
		fb.errText = ""
		clamp()
	case tcell.KeyPgUp:
		fb.selected -= listH
		fb.errText = ""
		clamp()
	case tcell.KeyPgDn:
		fb.selected += listH
		fb.errText = ""
		clamp()
	case tcell.KeyHome:
		fb.selected = 0
		fb.errText = ""
	case tcell.KeyEnd:
		if n > 0 {
			fb.selected = n - 1
		}
		fb.errText = ""
	case tcell.KeyLeft, tcell.KeyBackspace, tcell.KeyBackspace2:
		fb.goUp()
	case tcell.KeyRight:
		if n == 0 {
			return nil, ""
		}
		e := fb.entries[fb.selected]
		if e.isParent {
			fb.goUp()
		} else if e.isDir {
			fb.load(filepath.Join(fb.dir, e.name), "")
		}
	case tcell.KeyEnter:
		if n == 0 {
			if !isLoad && len(fb.marked) > 0 {
				return fb.markedList(), "select"
			}
			return nil, ""
		}
		e := fb.entries[fb.selected]
		if e.isNewDir {
			return nil, "mkdir"
		}
		if e.isParent {
			fb.goUp()
			return nil, ""
		}
		full := filepath.Join(fb.dir, e.name)
		if e.isDir {
			fb.load(full, "")
			return nil, ""
		}
		if !isLoad && len(fb.marked) > 0 {
			return fb.markedList(), "select"
		}
		return []string{full}, "select"
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'n', 'N':
			return nil, "mkdir"
		case ' ':
			if isLoad || n == 0 {
				return nil, ""
			}
			e := fb.entries[fb.selected]
			if !e.isDir && !e.isParent && !e.isNewDir {
				full := filepath.Join(fb.dir, e.name)
				if fb.root != "" {
					if _, err := resolveWithinRoot(full, fb.root); err != nil {
						fb.errText = err.Error()
						return nil, ""
					}
				}
				if fb.marked[full] {
					delete(fb.marked, full)
					fb.errText = ""
				} else {
					_, size, err := readTextFile(full)
					if err != nil {
						fb.errText = err.Error()
						return nil, ""
					}
					if fb.markedSize()+size > maxTotalFileBytes {
						fb.errText = fmt.Sprintf("total size too large (max %d KB)", maxTotalFileBytes/1024)
						return nil, ""
					}
					if fb.marked == nil {
						fb.marked = make(map[string]bool)
					}
					fb.marked[full] = true
					fb.errText = ""
				}
				fb.selected++
				clamp()
			}
		case 'c', 'C':
			if !isLoad {
				fb.marked = nil
				fb.errText = ""
			}
		case 's', 'S', 'a', 'A':
			if !isLoad && len(fb.marked) > 0 {
				return fb.markedList(), "select"
			}
		case 'k', 'K':
			fb.selected--
			fb.errText = ""
			clamp()
		case 'j', 'J':
			fb.selected++
			fb.errText = ""
			clamp()
		case 'g':
			fb.selected = 0
			fb.errText = ""
		case 'G':
			if n > 0 {
				fb.selected = n - 1
			}
			fb.errText = ""
		case 'h', 'H', '.':
			keepName := ""
			if fb.selected >= 0 && fb.selected < len(fb.entries) {
				e := fb.entries[fb.selected]
				if !e.isParent && !e.isNewDir {
					keepName = e.name
				}
			}
			fb.showHidden = !fb.showHidden
			fb.load(fb.dir, keepName)
		}
	}
	return nil, ""
}

func formatFileSize(size int64) string {
	if size < 0 {
		return "?"
	}
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	if size < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(size)/1024.0)
	}
	return fmt.Sprintf("%.1f MB", float64(size)/(1024.0*1024.0))
}

func shortenDir(dir string, maxW int) string {
	display := dir
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if display == home {
			display = "~"
		} else if strings.HasPrefix(display, home+string(os.PathSeparator)) {
			display = "~" + display[len(home):]
		}
	}
	if stringWidth(display) <= maxW {
		return display
	}
	if maxW <= 1 {
		return "…"
	}
	runes := []rune(display)
	w := 0
	start := len(runes)
	for start > 0 {
		rw := runeWidth(runes[start-1])
		if 1+w+rw > maxW {
			break
		}
		w += rw
		start--
	}
	return "…" + string(runes[start:])
}

func (fb *fileBrowser) draw(screen tcell.Screen, width int, height int, th theme) {
	if width < 16 || height < 7 {
		return
	}
	isLoad := fb.mode == "load"
	boxW := 62
	if width-2 < boxW {
		boxW = width - 2
	}
	innerW := boxW - 2
	listH := fb.visibleRows(height)
	boxH := listH + 6
	startX := (width - boxW) / 2
	startY := (height - boxH) / 2
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

	if len(fb.entries) == 0 {
		fb.selected = 0
		fb.scroll = 0
	} else {
		if fb.selected < 0 {
			fb.selected = 0
		}
		if fb.selected >= len(fb.entries) {
			fb.selected = len(fb.entries) - 1
		}
		if fb.selected < fb.scroll {
			fb.scroll = fb.selected
		}
		if fb.selected >= fb.scroll+listH {
			fb.scroll = fb.selected - listH + 1
		}
		if fb.scroll > len(fb.entries)-listH {
			fb.scroll = len(fb.entries) - listH
		}
		if fb.scroll < 0 {
			fb.scroll = 0
		}
	}

	title := "Attach Files"
	if isLoad {
		title = "Load Chat"
	} else if len(fb.marked) > 0 {
		title = fmt.Sprintf("Attach Files (%d selected)", len(fb.marked))
	}
	titleUsed := stringWidth(title) + 3
	var topSegs []segment
	if innerW >= titleUsed {
		topSegs = []segment{
			{text: "┌─ ", style: th.menuBorder},
			{text: title, style: th.menuTitle},
			{text: " " + strings.Repeat("─", innerW-titleUsed) + "┐", style: th.menuBorder},
		}
	} else {
		topSegs = []segment{{text: "┌" + strings.Repeat("─", innerW) + "┐", style: th.menuBorder}}
	}
	drawAt(screen, startX, startY, boxW, width, height, topSegs)

	dirText := " " + shortenDir(fb.dir, innerW-2)
	dw := stringWidth(dirText)
	dirSegs := []segment{
		{text: "│", style: th.menuBorder},
		{text: dirText, style: th.menuHint},
	}
	if dw < innerW {
		dirSegs = append(dirSegs, segment{text: strings.Repeat(" ", innerW-dw), style: th.menuItem})
	}
	dirSegs = append(dirSegs, segment{text: "│", style: th.menuBorder})
	drawAt(screen, startX, startY+1, boxW, width, height, dirSegs)

	sepSegs := []segment{{text: "├" + strings.Repeat("─", innerW) + "┤", style: th.menuBorder}}
	drawAt(screen, startX, startY+2, boxW, width, height, sepSegs)

	blankRow := []segment{
		{text: "│", style: th.menuBorder},
		{text: strings.Repeat(" ", innerW), style: th.menuItem},
		{text: "│", style: th.menuBorder},
	}

	for row := 0; row < listH; row++ {
		idx := fb.scroll + row
		y := startY + 3 + row
		if idx >= len(fb.entries) {
			if row == 0 && len(fb.entries) == 0 {
				emptyText := " (empty)"
				ew := stringWidth(emptyText)
				rowSegs := []segment{
					{text: "│", style: th.menuBorder},
					{text: emptyText + strings.Repeat(" ", innerW-ew), style: th.menuHint},
					{text: "│", style: th.menuBorder},
				}
				drawAt(screen, startX, y, boxW, width, height, rowSegs)
			} else {
				drawAt(screen, startX, y, boxW, width, height, blankRow)
			}
			continue
		}
		e := fb.entries[idx]
		full := filepath.Join(fb.dir, e.name)
		isMarked := !isLoad && !e.isDir && !e.isParent && !e.isNewDir && fb.marked[full]
		rowStyle := th.menuItem
		cursorPrefix := "  "
		if e.isDir || e.isNewDir || isMarked {
			rowStyle = th.menuTitle
		} else if !isLoad && (e.size > maxFileBytes || e.size < 0) {
			rowStyle = th.menuHint
		}
		if idx == fb.selected {
			rowStyle = th.menuSelected
			cursorPrefix = "> "
		}
		markPrefix := ""
		if !isLoad {
			markPrefix = "    "
			if !e.isDir && !e.isParent && !e.isNewDir {
				if isMarked {
					markPrefix = "[x] "
				} else {
					markPrefix = "[ ] "
				}
			}
		}
		name := e.name
		if e.isDir && !e.isParent {
			name += "/"
		}
		sizeStr := ""
		if !e.isDir && !e.isNewDir && innerW >= 28 {
			sizeStr = " " + formatFileSize(e.size)
		}
		leftMax := innerW - stringWidth(sizeStr) - 1
		if leftMax < 4 {
			leftMax = innerW - 1
			sizeStr = ""
		}
		leftSegs, lw := truncateSegs([]segment{{text: " " + cursorPrefix + markPrefix + name, style: rowStyle}}, leftMax)
		padW := innerW - lw - stringWidth(sizeStr)
		if padW < 0 {
			padW = 0
		}
		rowSegs := []segment{{text: "│", style: th.menuBorder}}
		rowSegs = append(rowSegs, leftSegs...)
		if padW > 0 {
			rowSegs = append(rowSegs, segment{text: strings.Repeat(" ", padW), style: rowStyle})
		}
		if sizeStr != "" {
			sizeStyle := rowStyle
			if idx != fb.selected {
				sizeStyle = th.menuHint
			}
			rowSegs = append(rowSegs, segment{text: sizeStr, style: sizeStyle})
		}
		rowSegs = append(rowSegs, segment{text: "│", style: th.menuBorder})
		drawAt(screen, startX, y, boxW, width, height, rowSegs)
	}

	errY := startY + 3 + listH
	if fb.errText != "" {
		errSegs, ew := truncateSegs([]segment{{text: " " + fb.errText, style: th.menuError}}, innerW)
		rowSegs := []segment{{text: "│", style: th.menuBorder}}
		rowSegs = append(rowSegs, errSegs...)
		if ew < innerW {
			rowSegs = append(rowSegs, segment{text: strings.Repeat(" ", innerW-ew), style: th.menuError})
		}
		rowSegs = append(rowSegs, segment{text: "│", style: th.menuBorder})
		drawAt(screen, startX, errY, boxW, width, height, rowSegs)
	} else {
		drawAt(screen, startX, errY, boxW, width, height, blankRow)
	}

	hint := " ↑↓  Space:mark  Enter  n:mkdir  ←:up  h:hidden  Esc"
	if isLoad {
		hint = " ↑↓  Enter:load/open  n:mkdir  ←:up  h:hidden  Esc"
	} else if len(fb.marked) > 0 {
		hint = " Space:mark  Enter/a:attach  c:clear  n:mkdir  Esc"
	}
	hw := stringWidth(hint)
	if hw > innerW {
		hint = " ↑↓ Enter n:mkdir ← Esc"
		hw = stringWidth(hint)
	}
	if hw > innerW {
		hint = ""
		hw = 0
	}
	hintSegs := []segment{
		{text: "│", style: th.menuBorder},
		{text: hint + strings.Repeat(" ", innerW-hw), style: th.menuHint},
		{text: "│", style: th.menuBorder},
	}
	drawAt(screen, startX, startY+4+listH, boxW, width, height, hintSegs)

	bottomSegs := []segment{{text: "└" + strings.Repeat("─", innerW) + "┘", style: th.menuBorder}}
	drawAt(screen, startX, startY+5+listH, boxW, width, height, bottomSegs)
}
