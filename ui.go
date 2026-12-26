// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
)

type menuItem struct {
	label   string
	action  string
	enabled bool
	sep     bool
}

func buildMenuItems(sending bool, hasHistory bool, hasAssistant bool) []menuItem {
	return []menuItem{
		{label: "New chat", action: "new", enabled: true},
		{label: "Stop generation", action: "stop", enabled: sending},
		{sep: true},
		{label: "Attach files", action: "file", enabled: !sending},
		{sep: true},
		{label: "Load chat", action: "load", enabled: !sending},
		{label: "Save full chat", action: "save", enabled: !sending && hasHistory},
		{label: "Save last message", action: "save_last", enabled: !sending && hasAssistant},
		{sep: true},
		{label: "Exit", action: "exit", enabled: true},
		{label: "Cancel", action: "cancel", enabled: true},
	}
}

func findMenuAction(items []menuItem, action string) int {
	for i, item := range items {
		if !item.sep && item.action == action && item.enabled {
			return i
		}
	}
	for i, item := range items {
		if !item.sep && item.enabled {
			return i
		}
	}
	return 0
}

func moveMenuSelection(items []menuItem, current int, delta int) int {
	n := len(items)
	if n == 0 {
		return 0
	}
	idx := current
	for i := 0; i < n; i++ {
		idx = (idx + delta + n) % n
		if !items[idx].sep && items[idx].enabled {
			return idx
		}
	}
	return current
}

func drawStyledLine(screen tcell.Screen, y int, maxW int, segs []segment) {
	col := 0
	lastCol := -1
	var lastMain rune
	var lastCombc []rune
	var lastStyle tcell.Style
	flushLast := func() {
		if lastCol >= 0 {
			screen.SetContent(lastCol, y, lastMain, lastCombc, lastStyle)
			lastCol = -1
			lastCombc = nil
		}
	}
	for _, seg := range segs {
		for _, r := range seg.text {
			rw := runeWidth(r)
			if rw == 0 {
				if lastCol >= 0 {
					lastCombc = append(lastCombc, r)
				}
				continue
			}
			if col+rw > maxW {
				flushLast()
				return
			}
			flushLast()
			lastCol = col
			lastMain = r
			lastStyle = seg.style
			col += rw
		}
	}
	flushLast()
}

func drawAt(screen tcell.Screen, x int, y int, boxW int, limitW int, limitH int, segs []segment) {
	if y < 0 || y >= limitH {
		return
	}
	col := x
	endX := x + boxW
	if endX > limitW {
		endX = limitW
	}
	for _, seg := range segs {
		for _, r := range seg.text {
			rw := runeWidth(r)
			if rw == 0 {
				continue
			}
			if col+rw > endX {
				return
			}
			if col >= 0 {
				screen.SetContent(col, y, r, nil, seg.style)
			}
			col += rw
		}
	}
}

func drawMenu(screen tcell.Screen, width int, height int, items []menuItem, selected int, th theme) {
	if width < 4 || height < 4 {
		return
	}
	boxW := 28
	if width-2 < boxW {
		boxW = width - 2
	}
	innerW := boxW - 2
	if innerW < 1 {
		return
	}
	boxH := len(items) + 5
	startX := (width - boxW) / 2
	startY := (height - boxH) / 2
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

	var topSegs []segment
	if innerW >= 7 {
		topSegs = []segment{
			{text: "┌─ ", style: th.menuBorder},
			{text: "Menu", style: th.menuTitle},
			{text: " " + strings.Repeat("─", innerW-7) + "┐", style: th.menuBorder},
		}
	} else {
		topSegs = []segment{{text: "┌" + strings.Repeat("─", innerW) + "┐", style: th.menuBorder}}
	}
	drawAt(screen, startX, startY, boxW, width, height, topSegs)

	blankRow := []segment{
		{text: "│", style: th.menuBorder},
		{text: strings.Repeat(" ", innerW), style: th.menuItem},
		{text: "│", style: th.menuBorder},
	}
	drawAt(screen, startX, startY+1, boxW, width, height, blankRow)

	for i, item := range items {
		if item.sep {
			sepSegs := []segment{{text: "├" + strings.Repeat("─", innerW) + "┤", style: th.menuBorder}}
			drawAt(screen, startX, startY+2+i, boxW, width, height, sepSegs)
			continue
		}
		rowStyle := th.menuItem
		prefix := "  "
		if !item.enabled {
			rowStyle = th.menuHint
		} else if i == selected {
			rowStyle = th.menuSelected
			prefix = "> "
		}
		text := " " + prefix + item.label
		tw := stringWidth(text)
		if tw > innerW {
			truncated, tw2 := truncateSegs([]segment{{text: text, style: rowStyle}}, innerW)
			rowSegs := []segment{{text: "│", style: th.menuBorder}}
			rowSegs = append(rowSegs, truncated...)
			if tw2 < innerW {
				rowSegs = append(rowSegs, segment{text: strings.Repeat(" ", innerW-tw2), style: rowStyle})
			}
			rowSegs = append(rowSegs, segment{text: "│", style: th.menuBorder})
			drawAt(screen, startX, startY+2+i, boxW, width, height, rowSegs)
			continue
		}
		padded := text + strings.Repeat(" ", innerW-tw)
		rowSegs := []segment{
			{text: "│", style: th.menuBorder},
			{text: padded, style: rowStyle},
			{text: "│", style: th.menuBorder},
		}
		drawAt(screen, startX, startY+2+i, boxW, width, height, rowSegs)
	}

	drawAt(screen, startX, startY+2+len(items), boxW, width, height, blankRow)

	hint := "  ↑↓: move  Enter  Esc"
	hw := stringWidth(hint)
	if hw > innerW {
		hint = " ↑↓ Enter Esc"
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
	drawAt(screen, startX, startY+3+len(items), boxW, width, height, hintSegs)

	bottomSegs := []segment{{text: "└" + strings.Repeat("─", innerW) + "┘", style: th.menuBorder}}
	drawAt(screen, startX, startY+4+len(items), boxW, width, height, bottomSegs)
}

func (a *app) render() {
	width, height := a.screen.Size()
	if width < 1 || height < 1 {
		return
	}
	viewHeight := a.viewHeight()
	if a.follow {
		a.top = a.maxTop()
	}
	if a.top > a.maxTop() {
		a.top = a.maxTop()
	}
	if a.top < 0 {
		a.top = 0
	}

	a.screen.Clear()
	end := a.top + viewHeight
	if end > len(a.lines) {
		end = len(a.lines)
	}
	for row := a.top; row < end; row++ {
		drawStyledLine(a.screen, row-a.top, width, a.lines[row])
	}

	if len(a.attachments) > 0 && height >= 3 {
		attachY := height - 3
		names := make([]string, 0, len(a.attachments))
		for _, p := range a.attachments {
			names = append(names, filepath.Base(p))
		}
		prefix := " Attached: "
		if len(a.attachments) > 1 {
			prefix = fmt.Sprintf(" Attached (%d): ", len(a.attachments))
		}
		suffix := "  (Ctrl-X: clear)"
		body := strings.Join(names, ", ")
		maxBody := width - stringWidth(prefix) - stringWidth(suffix)
		if maxBody < 4 {
			drawStyledLine(a.screen, attachY, width, []segment{
				{text: prefix, style: a.th.prompt},
				{text: body, style: a.th.plain},
			})
		} else {
			bodySegs, _ := truncateSegs([]segment{{text: body, style: a.th.plain}}, maxBody)
			segs := []segment{{text: prefix, style: a.th.prompt}}
			segs = append(segs, bodySegs...)
			segs = append(segs, segment{text: suffix, style: a.th.system})
			drawStyledLine(a.screen, attachY, width, segs)
		}
	}

	inputY := height - 2
	if inputY < 0 {
		inputY = 0
	}
	promptText := "> "
	promptW := stringWidth(promptText)
	avail := width - promptW - 1
	if avail < 1 {
		avail = 1
	}
	if a.cursor < 0 {
		a.cursor = 0
	}
	if a.cursor > len(a.input) {
		a.cursor = len(a.input)
	}
	if a.inputScroll > a.cursor {
		a.inputScroll = a.cursor
	}
	for a.inputScroll < a.cursor && runesWidth(a.input[a.inputScroll:a.cursor]) >= avail {
		a.inputScroll++
	}
	visibleSegs := []segment{
		{text: promptText, style: a.th.prompt},
		{text: string(a.input[a.inputScroll:]), style: a.th.plain},
	}
	drawStyledLine(a.screen, inputY, width, visibleSegs)

	statusText := "Ready"
	statusStyle := a.th.statusBar
	if a.sending {
		statusText = "Receiving..."
		statusStyle = a.th.statusBusy
	} else if a.stopped {
		statusText = "Stopped"
	}
	var statusSegs []segment
	if a.modelName != "" {
		statusSegs = append(statusSegs, segment{text: fmt.Sprintf(" %s  |  ", a.modelName), style: a.th.statusBar})
	} else {
		statusSegs = append(statusSegs, segment{text: " ", style: a.th.statusBar})
	}
	statusSegs = append(statusSegs, segment{text: statusText, style: statusStyle})
	if statsText := formatStats(a.lastStats); statsText != "" {
		statusSegs = append(statusSegs, segment{text: "  |  " + statsText, style: a.th.statusBar})
	}
	statusSegs = padStyledLine(statusSegs, width, a.th.statusBar)
	drawStyledLine(a.screen, height-1, width, statusSegs)

	hasTopModal := a.pwdDlg.open || a.mkdirDlg.open

	if a.saveDlg.open {
		if cx, cy, ok := a.saveDlg.draw(a.screen, width, height, a.th); ok && !hasTopModal {
			a.screen.ShowCursor(cx, cy)
		} else if !hasTopModal {
			a.screen.HideCursor()
		}
	} else if a.browser.open {
		a.browser.draw(a.screen, width, height, a.th)
		if !hasTopModal {
			a.screen.HideCursor()
		}
	} else if a.menuOpen {
		drawMenu(a.screen, width, height, buildMenuItems(a.sending, len(a.history) > 0, a.hasAssistant()), a.menuSelected, a.th)
		if !hasTopModal {
			a.screen.HideCursor()
		}
	}

	if a.mkdirDlg.open {
		if cx, cy, ok := a.mkdirDlg.draw(a.screen, width, height, a.th); ok {
			a.screen.ShowCursor(cx, cy)
		} else {
			a.screen.HideCursor()
		}
	} else if a.pwdDlg.open {
		if cx, cy, ok := a.pwdDlg.draw(a.screen, width, height, a.th); ok {
			a.screen.ShowCursor(cx, cy)
		} else {
			a.screen.HideCursor()
		}
	} else if !a.saveDlg.open && !a.browser.open && !a.menuOpen {
		cursorX := promptW + runesWidth(a.input[a.inputScroll:a.cursor])
		if cursorX >= width {
			cursorX = width - 1
		}
		if cursorX < 0 {
			cursorX = 0
		}
		a.screen.ShowCursor(cursorX, inputY)
	}
	a.screen.Show()
}
