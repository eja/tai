// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

var errOutsideRoot = errors.New("path is outside allowed directory")

type saveDialog struct {
	open    bool
	mode    string
	input   []rune
	cursor  int
	scroll  int
	errText string
}

type mkdirDialog struct {
	open    bool
	baseDir string
	input   []rune
	cursor  int
	scroll  int
	errText string
}

type mkdirAction struct {
	action  string // "", "cancel", "create"
	baseDir string
	name    string
}

type passwordDialog struct {
	open    bool
	mode    string // "save" or "load"
	step    string // "password" or "confirm"
	path    string
	first   []rune
	input   []rune
	cursor  int
	scroll  int
	errText string
}

type passwordAction struct {
	action   string // "", "cancel", "skip", "save", "load"
	path     string
	password string
}

func expandHome(raw string) (string, error) {
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if raw == "~" {
			return home, nil
		}
		return filepath.Join(home, raw[2:]), nil
	}
	return raw, nil
}

func isWithinRoot(root string, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func resolveWithinRoot(path string, root string) (string, error) {
	if root == "" {
		return path, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	if !isWithinRoot(root, real) {
		return "", errOutsideRoot
	}
	return real, nil
}

func resolveSavePath(raw string, root string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("enter a file name")
	}
	expanded, err := expandHome(trimmed)
	if err != nil {
		return "", err
	}
	if root == "" {
		return expanded, nil
	}
	if !filepath.IsAbs(expanded) {
		expanded = filepath.Join(root, expanded)
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	if !isWithinRoot(root, abs) {
		return "", errOutsideRoot
	}
	if info, err := os.Lstat(abs); err == nil && info.Mode()&os.ModeSymlink != 0 {
		real, err := filepath.EvalSymlinks(abs)
		if err != nil || !isWithinRoot(root, real) {
			return "", errOutsideRoot
		}
		return real, nil
	}
	cur := abs
	var suffix []string
	for {
		real, err := filepath.EvalSymlinks(cur)
		if err == nil {
			if !isWithinRoot(root, real) {
				return "", errOutsideRoot
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				real = filepath.Join(real, suffix[i])
			}
			return real, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errOutsideRoot
		}
		suffix = append(suffix, filepath.Base(cur))
		cur = parent
	}
}

func resolveDefaultDir(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		trimmed = "."
	}
	expanded, err := expandHome(trimmed)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", real)
	}
	return real, nil
}

func createFolder(name string, baseDir string, root string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == "." {
		return "", fmt.Errorf("enter a folder name")
	}
	expanded, err := expandHome(trimmed)
	if err != nil {
		return "", err
	}
	base := baseDir
	if base == "" {
		base = root
	}
	rawTarget := expanded
	if !filepath.IsAbs(expanded) && base != "" {
		rawTarget = filepath.Join(base, expanded)
	}
	target, err := resolveSavePath(rawTarget, root)
	if err != nil {
		return "", err
	}
	if root != "" && filepath.Clean(target) == filepath.Clean(root) {
		return "", fmt.Errorf("enter a folder name")
	}
	if _, err := os.Stat(target); err == nil {
		return "", fmt.Errorf("already exists")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(target, 0o700); err != nil {
		return "", err
	}
	return target, nil
}

func defaultChatFilename() string {
	return time.Now().Format("20060102150405") + ".jsonl"
}

func defaultMessageFilename() string {
	return time.Now().Format("20060102150405") + ".md"
}

func lastAssistantMessage(history []chatMessage) (string, bool) {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "assistant" {
			return history[i].Content, true
		}
	}
	return "", false
}

func saveTextFile(path string, content string, root string) (string, error) {
	target, err := resolveSavePath(path, root)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		return "", err
	}
	return target, nil
}

func encodeChatJSONL(history []chatMessage) ([]byte, error) {
	if len(history) == 0 {
		return nil, fmt.Errorf("chat is empty")
	}
	var buf bytes.Buffer
	for _, msg := range history {
		line, err := json.Marshal(msg)
		if err != nil {
			return nil, err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

func saveChatJSONL(path string, history []chatMessage, root string) (string, error) {
	target, err := resolveSavePath(path, root)
	if err != nil {
		return "", err
	}
	data, err := encodeChatJSONL(history)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return "", err
	}
	return target, nil
}

func saveChatJSONLEncrypted(path string, history []chatMessage, password string, root string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", fmt.Errorf("enter a file name")
	}
	if !isEncryptedPath(trimmed) {
		trimmed += encryptedExt
	}
	target, err := resolveSavePath(trimmed, root)
	if err != nil {
		return "", err
	}
	data, err := encodeChatJSONL(history)
	if err != nil {
		return "", err
	}
	defer clear(data)

	encrypted, err := encryptAES256(data, password)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, encrypted, 0o600); err != nil {
		return "", err
	}
	return target, nil
}

func parseChatJSONL(r io.Reader) ([]chatMessage, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var msgs []chatMessage
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg chatMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return nil, fmt.Errorf("line %d: invalid JSON", lineNo)
		}
		msg.Role = strings.TrimSpace(msg.Role)
		if msg.Role != "user" && msg.Role != "assistant" && msg.Role != "system" {
			return nil, fmt.Errorf("line %d: invalid role %q", lineNo, msg.Role)
		}
		msgs = append(msgs, msg)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return nil, fmt.Errorf("file has no messages")
	}
	return msgs, nil
}

func loadChatJSONL(path string, root string) ([]chatMessage, error) {
	target, err := resolveWithinRoot(path, root)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("path is a directory")
	}
	return parseChatJSONL(f)
}

func loadEncryptedChatJSONL(path string, password string, root string) ([]chatMessage, error) {
	target, err := resolveWithinRoot(path, root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("path is a directory")
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, err
	}
	plain, err := decryptAES256(data, password)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	return parseChatJSONL(bytes.NewReader(plain))
}

func (sd *saveDialog) openDialog(mode string, defaultDir string) {
	if mode == "" {
		mode = "chat"
	}
	sd.mode = mode
	sd.open = true
	name := defaultChatFilename()
	if mode == "last" {
		name = defaultMessageFilename()
	}
	if defaultDir != "" {
		name = filepath.Join(defaultDir, name)
	}
	sd.input = []rune(name)
	sd.cursor = len(sd.input)
	sd.scroll = 0
	sd.errText = ""
}

func (sd *saveDialog) handleKey(ev *tcell.EventKey) (string, bool) {
	switch ev.Key() {
	case tcell.KeyEscape:
		sd.open = false
		sd.errText = ""
		return "", false
	case tcell.KeyEnter:
		return strings.TrimSpace(string(sd.input)), true
	case tcell.KeyCtrlU:
		sd.input = nil
		sd.cursor = 0
		sd.scroll = 0
		sd.errText = ""
	case tcell.KeyLeft:
		if sd.cursor > 0 {
			sd.cursor--
		}
	case tcell.KeyRight:
		if sd.cursor < len(sd.input) {
			sd.cursor++
		}
	case tcell.KeyHome:
		sd.cursor = 0
	case tcell.KeyEnd:
		sd.cursor = len(sd.input)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if sd.cursor > 0 {
			sd.input = append(sd.input[:sd.cursor-1], sd.input[sd.cursor:]...)
			sd.cursor--
			sd.errText = ""
		}
	case tcell.KeyDelete:
		if sd.cursor < len(sd.input) {
			sd.input = append(sd.input[:sd.cursor], sd.input[sd.cursor+1:]...)
			sd.errText = ""
		}
	case tcell.KeyRune:
		r := ev.Rune()
		sd.input = append(sd.input, 0)
		copy(sd.input[sd.cursor+1:], sd.input[sd.cursor:])
		sd.input[sd.cursor] = r
		sd.cursor++
		sd.errText = ""
	}
	return "", false
}

func (sd *saveDialog) draw(screen tcell.Screen, width int, height int, th theme) (int, int, bool) {
	if width < 14 || height < 8 {
		return 0, 0, false
	}
	boxW := 52
	if width-2 < boxW {
		boxW = width - 2
	}
	innerW := boxW - 2
	boxH := 7
	startX := (width - boxW) / 2
	startY := (height - boxH) / 2
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

	title := "Save Chat"
	if sd.mode == "last" {
		title = "Save Last"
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

	blankRow := []segment{
		{text: "│", style: th.menuBorder},
		{text: strings.Repeat(" ", innerW), style: th.menuItem},
		{text: "│", style: th.menuBorder},
	}
	drawAt(screen, startX, startY+1, boxW, width, height, blankRow)

	label := " File: "
	labelW := stringWidth(label)
	avail := innerW - labelW - 2
	if avail < 1 {
		avail = 1
	}
	if sd.cursor < 0 {
		sd.cursor = 0
	}
	if sd.cursor > len(sd.input) {
		sd.cursor = len(sd.input)
	}
	if sd.scroll > sd.cursor {
		sd.scroll = sd.cursor
	}
	for sd.scroll < sd.cursor && runesWidth(sd.input[sd.scroll:sd.cursor]) >= avail {
		sd.scroll++
	}
	visibleText := string(sd.input[sd.scroll:])
	visSegs, visW := truncateSegs([]segment{{text: visibleText, style: th.menuSelected}}, avail)
	fieldSegs := []segment{
		{text: "│", style: th.menuBorder},
		{text: label, style: th.menuItem},
	}
	fieldSegs = append(fieldSegs, visSegs...)
	if visW < avail {
		fieldSegs = append(fieldSegs, segment{text: strings.Repeat(" ", avail-visW), style: th.menuSelected})
	}
	rem := innerW - labelW - avail
	if rem > 0 {
		fieldSegs = append(fieldSegs, segment{text: strings.Repeat(" ", rem), style: th.menuItem})
	}
	fieldSegs = append(fieldSegs, segment{text: "│", style: th.menuBorder})
	inputRow := startY + 2
	drawAt(screen, startX, inputRow, boxW, width, height, fieldSegs)

	if sd.errText != "" {
		errSegs, ew := truncateSegs([]segment{{text: " " + sd.errText, style: th.menuError}}, innerW)
		rowSegs := []segment{{text: "│", style: th.menuBorder}}
		rowSegs = append(rowSegs, errSegs...)
		if ew < innerW {
			rowSegs = append(rowSegs, segment{text: strings.Repeat(" ", innerW-ew), style: th.menuError})
		}
		rowSegs = append(rowSegs, segment{text: "│", style: th.menuBorder})
		drawAt(screen, startX, startY+3, boxW, width, height, rowSegs)
	} else {
		drawAt(screen, startX, startY+3, boxW, width, height, blankRow)
	}

	drawAt(screen, startX, startY+4, boxW, width, height, blankRow)

	hint := " Enter: next  Esc: cancel"
	if sd.mode == "last" {
		hint = " Enter: save  Esc: cancel"
	}
	hw := stringWidth(hint)
	if hw > innerW {
		hint = " Enter  Esc"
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
	drawAt(screen, startX, startY+5, boxW, width, height, hintSegs)

	bottomSegs := []segment{{text: "└" + strings.Repeat("─", innerW) + "┘", style: th.menuBorder}}
	drawAt(screen, startX, startY+6, boxW, width, height, bottomSegs)

	curX := startX + 1 + labelW + runesWidth(sd.input[sd.scroll:sd.cursor])
	maxCurX := startX + 1 + labelW + avail - 1
	if curX > maxCurX {
		curX = maxCurX
	}
	return curX, inputRow, true
}

func (md *mkdirDialog) close() {
	md.open = false
	md.baseDir = ""
	md.input = nil
	md.cursor = 0
	md.scroll = 0
	md.errText = ""
}

func (md *mkdirDialog) openDialog(baseDir string) {
	md.close()
	md.open = true
	md.baseDir = baseDir
}

func (md *mkdirDialog) handleKey(ev *tcell.EventKey) mkdirAction {
	switch ev.Key() {
	case tcell.KeyEscape:
		md.close()
		return mkdirAction{action: "cancel"}
	case tcell.KeyEnter:
		name := strings.TrimSpace(string(md.input))
		if name == "" {
			md.errText = "enter a folder name"
			return mkdirAction{}
		}
		return mkdirAction{action: "create", baseDir: md.baseDir, name: name}
	case tcell.KeyCtrlU:
		md.input = nil
		md.cursor = 0
		md.scroll = 0
		md.errText = ""
	case tcell.KeyLeft:
		if md.cursor > 0 {
			md.cursor--
		}
	case tcell.KeyRight:
		if md.cursor < len(md.input) {
			md.cursor++
		}
	case tcell.KeyHome:
		md.cursor = 0
	case tcell.KeyEnd:
		md.cursor = len(md.input)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if md.cursor > 0 {
			md.input = append(md.input[:md.cursor-1], md.input[md.cursor:]...)
			md.cursor--
			md.errText = ""
		}
	case tcell.KeyDelete:
		if md.cursor < len(md.input) {
			md.input = append(md.input[:md.cursor], md.input[md.cursor+1:]...)
			md.errText = ""
		}
	case tcell.KeyRune:
		r := ev.Rune()
		md.input = append(md.input, 0)
		copy(md.input[md.cursor+1:], md.input[md.cursor:])
		md.input[md.cursor] = r
		md.cursor++
		md.errText = ""
	}
	return mkdirAction{}
}

func (md *mkdirDialog) draw(screen tcell.Screen, width int, height int, th theme) (int, int, bool) {
	if width < 14 || height < 8 {
		return 0, 0, false
	}
	boxW := 52
	if width-2 < boxW {
		boxW = width - 2
	}
	innerW := boxW - 2
	boxH := 7
	startX := (width - boxW) / 2
	startY := (height - boxH) / 2
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

	title := "New Folder"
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

	blankRow := []segment{
		{text: "│", style: th.menuBorder},
		{text: strings.Repeat(" ", innerW), style: th.menuItem},
		{text: "│", style: th.menuBorder},
	}

	dirLabel := " In: "
	dirMax := innerW - stringWidth(dirLabel) - 1
	if dirMax < 1 {
		dirMax = 1
	}
	dirText := dirLabel + shortenDir(md.baseDir, dirMax)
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

	label := " Name: "
	labelW := stringWidth(label)
	avail := innerW - labelW - 2
	if avail < 1 {
		avail = 1
	}
	if md.cursor < 0 {
		md.cursor = 0
	}
	if md.cursor > len(md.input) {
		md.cursor = len(md.input)
	}
	if md.scroll > md.cursor {
		md.scroll = md.cursor
	}
	for md.scroll < md.cursor && runesWidth(md.input[md.scroll:md.cursor]) >= avail {
		md.scroll++
	}
	visibleText := string(md.input[md.scroll:])
	visSegs, visW := truncateSegs([]segment{{text: visibleText, style: th.menuSelected}}, avail)
	fieldSegs := []segment{
		{text: "│", style: th.menuBorder},
		{text: label, style: th.menuItem},
	}
	fieldSegs = append(fieldSegs, visSegs...)
	if visW < avail {
		fieldSegs = append(fieldSegs, segment{text: strings.Repeat(" ", avail-visW), style: th.menuSelected})
	}
	rem := innerW - labelW - avail
	if rem > 0 {
		fieldSegs = append(fieldSegs, segment{text: strings.Repeat(" ", rem), style: th.menuItem})
	}
	fieldSegs = append(fieldSegs, segment{text: "│", style: th.menuBorder})
	inputRow := startY + 2
	drawAt(screen, startX, inputRow, boxW, width, height, fieldSegs)

	if md.errText != "" {
		errSegs, ew := truncateSegs([]segment{{text: " " + md.errText, style: th.menuError}}, innerW)
		rowSegs := []segment{{text: "│", style: th.menuBorder}}
		rowSegs = append(rowSegs, errSegs...)
		if ew < innerW {
			rowSegs = append(rowSegs, segment{text: strings.Repeat(" ", innerW-ew), style: th.menuError})
		}
		rowSegs = append(rowSegs, segment{text: "│", style: th.menuBorder})
		drawAt(screen, startX, startY+3, boxW, width, height, rowSegs)
	} else {
		drawAt(screen, startX, startY+3, boxW, width, height, blankRow)
	}

	drawAt(screen, startX, startY+4, boxW, width, height, blankRow)

	hint := " Enter: create  Esc: cancel"
	hw := stringWidth(hint)
	if hw > innerW {
		hint = " Enter  Esc"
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
	drawAt(screen, startX, startY+5, boxW, width, height, hintSegs)

	bottomSegs := []segment{{text: "└" + strings.Repeat("─", innerW) + "┘", style: th.menuBorder}}
	drawAt(screen, startX, startY+6, boxW, width, height, bottomSegs)

	curX := startX + 1 + labelW + runesWidth(md.input[md.scroll:md.cursor])
	maxCurX := startX + 1 + labelW + avail - 1
	if curX > maxCurX {
		curX = maxCurX
	}
	return curX, inputRow, true
}

func (pd *passwordDialog) resetInput() {
	clear(pd.input)
	pd.input = nil
	pd.cursor = 0
	pd.scroll = 0
}

func (pd *passwordDialog) close() {
	pd.resetInput()
	clear(pd.first)
	pd.first = nil
	pd.open = false
	pd.mode = ""
	pd.step = ""
	pd.path = ""
	pd.errText = ""
}

func (pd *passwordDialog) openSave(path string) {
	pd.close()
	pd.open = true
	pd.mode = "save"
	pd.step = "password"
	pd.path = path
}

func (pd *passwordDialog) openLoad(path string) {
	pd.close()
	pd.open = true
	pd.mode = "load"
	pd.step = "password"
	pd.path = path
}

func runesEqual(a []rune, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (pd *passwordDialog) handleKey(ev *tcell.EventKey) passwordAction {
	switch ev.Key() {
	case tcell.KeyEscape:
		pd.close()
		return passwordAction{action: "cancel"}
	case tcell.KeyEnter:
		if pd.mode == "load" {
			if len(pd.input) == 0 {
				pd.errText = "enter a password"
				return passwordAction{}
			}
			return passwordAction{action: "load", path: pd.path, password: string(pd.input)}
		}
		if pd.step == "password" {
			if len(pd.input) == 0 {
				if isEncryptedPath(pd.path) {
					pd.errText = "remove .256 to save unencrypted"
					return passwordAction{}
				}
				return passwordAction{action: "skip", path: pd.path}
			}
			pd.first = append([]rune(nil), pd.input...)
			pd.resetInput()
			pd.step = "confirm"
			pd.errText = ""
			return passwordAction{}
		}
		if !runesEqual(pd.first, pd.input) {
			clear(pd.first)
			pd.first = nil
			pd.resetInput()
			pd.step = "password"
			pd.errText = "passwords do not match"
			return passwordAction{}
		}
		return passwordAction{action: "save", path: pd.path, password: string(pd.input)}
	case tcell.KeyCtrlU:
		pd.resetInput()
		pd.errText = ""
	case tcell.KeyLeft:
		if pd.cursor > 0 {
			pd.cursor--
		}
	case tcell.KeyRight:
		if pd.cursor < len(pd.input) {
			pd.cursor++
		}
	case tcell.KeyHome:
		pd.cursor = 0
	case tcell.KeyEnd:
		pd.cursor = len(pd.input)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if pd.cursor > 0 {
			pd.input = append(pd.input[:pd.cursor-1], pd.input[pd.cursor:]...)
			pd.cursor--
			pd.errText = ""
		}
	case tcell.KeyDelete:
		if pd.cursor < len(pd.input) {
			pd.input = append(pd.input[:pd.cursor], pd.input[pd.cursor+1:]...)
			pd.errText = ""
		}
	case tcell.KeyRune:
		r := ev.Rune()
		pd.input = append(pd.input, 0)
		copy(pd.input[pd.cursor+1:], pd.input[pd.cursor:])
		pd.input[pd.cursor] = r
		pd.cursor++
		pd.errText = ""
	}
	return passwordAction{}
}

func (pd *passwordDialog) draw(screen tcell.Screen, width int, height int, th theme) (int, int, bool) {
	if width < 14 || height < 8 {
		return 0, 0, false
	}
	boxW := 52
	if width-2 < boxW {
		boxW = width - 2
	}
	innerW := boxW - 2
	boxH := 7
	startX := (width - boxW) / 2
	startY := (height - boxH) / 2
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

	title := "Encrypt Chat"
	label := " Pass: "
	hint := " Enter: next (blank: plain)  Esc: back"
	if pd.mode == "load" {
		title = "Decrypt Chat"
		hint = " Enter: decrypt  Esc: back"
	} else if pd.step == "confirm" {
		title = "Confirm Password"
		label = " Again: "
		hint = " Enter: encrypt & save  Esc: back"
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

	blankRow := []segment{
		{text: "│", style: th.menuBorder},
		{text: strings.Repeat(" ", innerW), style: th.menuItem},
		{text: "│", style: th.menuBorder},
	}
	drawAt(screen, startX, startY+1, boxW, width, height, blankRow)

	labelW := stringWidth(label)
	avail := innerW - labelW - 2
	if avail < 1 {
		avail = 1
	}
	if pd.cursor < 0 {
		pd.cursor = 0
	}
	if pd.cursor > len(pd.input) {
		pd.cursor = len(pd.input)
	}
	if pd.scroll > pd.cursor {
		pd.scroll = pd.cursor
	}
	for pd.scroll < pd.cursor && pd.cursor-pd.scroll >= avail {
		pd.scroll++
	}
	visLen := len(pd.input) - pd.scroll
	if visLen > avail {
		visLen = avail
	}
	masked := strings.Repeat("*", visLen)
	fieldSegs := []segment{
		{text: "│", style: th.menuBorder},
		{text: label, style: th.menuItem},
		{text: masked, style: th.menuSelected},
	}
	if visLen < avail {
		fieldSegs = append(fieldSegs, segment{text: strings.Repeat(" ", avail-visLen), style: th.menuSelected})
	}
	rem := innerW - labelW - avail
	if rem > 0 {
		fieldSegs = append(fieldSegs, segment{text: strings.Repeat(" ", rem), style: th.menuItem})
	}
	fieldSegs = append(fieldSegs, segment{text: "│", style: th.menuBorder})
	inputRow := startY + 2
	drawAt(screen, startX, inputRow, boxW, width, height, fieldSegs)

	if pd.errText != "" {
		errSegs, ew := truncateSegs([]segment{{text: " " + pd.errText, style: th.menuError}}, innerW)
		rowSegs := []segment{{text: "│", style: th.menuBorder}}
		rowSegs = append(rowSegs, errSegs...)
		if ew < innerW {
			rowSegs = append(rowSegs, segment{text: strings.Repeat(" ", innerW-ew), style: th.menuError})
		}
		rowSegs = append(rowSegs, segment{text: "│", style: th.menuBorder})
		drawAt(screen, startX, startY+3, boxW, width, height, rowSegs)
	} else {
		drawAt(screen, startX, startY+3, boxW, width, height, blankRow)
	}

	drawAt(screen, startX, startY+4, boxW, width, height, blankRow)

	hw := stringWidth(hint)
	if hw > innerW {
		hint = " Enter  Esc"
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
	drawAt(screen, startX, startY+5, boxW, width, height, hintSegs)

	bottomSegs := []segment{{text: "└" + strings.Repeat("─", innerW) + "┘", style: th.menuBorder}}
	drawAt(screen, startX, startY+6, boxW, width, height, bottomSegs)

	curX := startX + 1 + labelW + (pd.cursor - pd.scroll)
	maxCurX := startX + 1 + labelW + avail - 1
	if curX > maxCurX {
		curX = maxCurX
	}
	return curX, inputRow, true
}
