// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
)

const (
	maxFileBytes      = 512 * 1024
	maxTotalFileBytes = 2 * 1024 * 1024
)

type app struct {
	screen          tcell.Screen
	th              theme
	apiURL          string
	apiKey          string
	modelName       string
	defaultDir      string
	history         []chatMessage
	messages        []displayMsg
	lines           [][]segment
	input           []rune
	attachments     []string
	lastStats       *speedStats
	cancelReq       context.CancelFunc
	reqID           int
	cursor          int
	inputScroll     int
	top             int
	follow          bool
	sending         bool
	stopped         bool
	streamingRaw    string
	assistantMsgIdx int
	menuOpen        bool
	menuSelected    int
	browser         fileBrowser
	saveDlg         saveDialog
	mkdirDlg        mkdirDialog
	pwdDlg          passwordDialog
}

func newApp(screen tcell.Screen, apiURL string, apiKey string, modelName string, defaultDir string) *app {
	return &app{
		screen:          screen,
		th:              makeTheme(),
		apiURL:          apiURL,
		apiKey:          apiKey,
		modelName:       modelName,
		defaultDir:      defaultDir,
		follow:          true,
		assistantMsgIdx: -1,
		browser:         fileBrowser{dir: defaultDir, root: defaultDir},
	}
}

func (a *app) run() {
	a.screen.SetStyle(a.th.plain)
	a.screen.Clear()
	a.addMessage("system", "Chat ready. Type a message and press Enter. Esc for menu.")
	a.render()

	for {
		event := a.screen.PollEvent()
		switch ev := event.(type) {
		case *tcell.EventResize:
			a.screen.Sync()
			a.rebuildLines()
			a.render()
		case *updateEvent:
			a.handleUpdate(ev)
		case *tcell.EventKey:
			if ev.Key() == tcell.KeyCtrlC {
				a.pwdDlg.close()
				a.mkdirDlg.close()
				a.stopRequest()
				return
			}
			if a.mkdirDlg.open {
				act := a.mkdirDlg.handleKey(ev)
				if act.action == "create" {
					a.createNewFolder(act.name, act.baseDir)
				} else {
					a.render()
				}
				continue
			}
			if a.pwdDlg.open {
				act := a.pwdDlg.handleKey(ev)
				switch act.action {
				case "skip":
					a.saveChat(act.path, "")
				case "save":
					a.saveChat(act.path, act.password)
				case "load":
					a.loadEncryptedChat(act.path, act.password)
				default:
					a.render()
				}
				continue
			}
			if a.saveDlg.open {
				if path, submitted := a.saveDlg.handleKey(ev); submitted {
					if path == "" {
						a.saveDlg.errText = "enter a file name"
						a.render()
					} else if a.saveDlg.mode == "last" {
						a.saveLast(path)
					} else if len(a.history) == 0 {
						a.saveDlg.errText = "chat is empty"
						a.render()
					} else if resolved, err := resolveSavePath(path, a.defaultDir); err != nil {
						a.saveDlg.errText = err.Error()
						a.render()
					} else {
						a.pwdDlg.openSave(resolved)
						a.render()
					}
				} else {
					a.render()
				}
				continue
			}
			if a.browser.open {
				_, height := a.screen.Size()
				paths, action := a.browser.handleKey(ev, height)
				switch action {
				case "mkdir":
					a.mkdirDlg.openDialog(a.browser.dir)
					a.render()
				case "select":
					if len(paths) > 0 {
						if a.browser.mode == "load" {
							a.loadChat(paths[0])
						} else {
							a.attachFiles(paths)
						}
					}
				default:
					a.render()
				}
				continue
			}
			if a.menuOpen {
				if a.handleMenuKey(ev) {
					return
				}
				continue
			}
			if a.handleChatKey(ev) {
				return
			}
		}
	}
}

func (a *app) hasAssistant() bool {
	_, ok := lastAssistantMessage(a.history)
	return ok
}

func (a *app) screenWidth() int {
	w, _ := a.screen.Size()
	if w < 1 {
		return 80
	}
	return w
}

func (a *app) viewHeight() int {
	_, height := a.screen.Size()
	vh := height - 2
	if len(a.attachments) > 0 {
		vh--
	}
	if vh < 1 {
		vh = 1
	}
	return vh
}

func (a *app) maxTop() int {
	vh := a.viewHeight()
	if len(a.lines) <= vh {
		return 0
	}
	return len(a.lines) - vh
}

func (a *app) rebuildLines() {
	w := a.screenWidth()
	a.lines = nil
	for i := range a.messages {
		a.messages[i].startLine = len(a.lines)
		a.lines = append(a.lines, renderMessage(a.messages[i], w, a.th)...)
	}
}

func (a *app) addMessage(role string, content string) int {
	w := a.screenWidth()
	idx := len(a.messages)
	msg := displayMsg{
		role:      role,
		content:   content,
		startLine: len(a.lines),
	}
	a.messages = append(a.messages, msg)
	a.lines = append(a.lines, renderMessage(msg, w, a.th)...)
	return idx
}

func (a *app) updateAssistant(raw string) {
	w := a.screenWidth()
	if a.assistantMsgIdx < 0 {
		a.assistantMsgIdx = a.addMessage("assistant", raw)
		return
	}
	a.messages[a.assistantMsgIdx].content = raw
	a.lines = a.lines[:a.messages[a.assistantMsgIdx].startLine]
	a.lines = append(a.lines, renderMessage(a.messages[a.assistantMsgIdx], w, a.th)...)
}

func (a *app) addError(detail string) {
	cleaned := strings.TrimSpace(detail)
	for strings.HasPrefix(cleaned, "Error: ") {
		cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "Error: "))
	}
	a.addMessage("error", cleaned)
}

func (a *app) stopRequest() {
	if a.cancelReq != nil {
		a.cancelReq()
		a.cancelReq = nil
	}
}

func (a *app) stopGeneration() {
	if !a.sending {
		return
	}
	a.stopRequest()
	a.reqID++
	if a.assistantMsgIdx >= 0 && strings.TrimSpace(a.streamingRaw) != "" {
		a.history = append(a.history, chatMessage{Role: "assistant", Content: a.streamingRaw})
	}
	a.sending = false
	a.stopped = true
	a.assistantMsgIdx = -1
	a.streamingRaw = ""
	a.follow = true
}

func (a *app) resetChat() {
	a.stopRequest()
	a.reqID++
	a.history = nil
	a.messages = nil
	a.lines = nil
	a.input = nil
	a.attachments = nil
	a.browser.marked = nil
	a.lastStats = nil
	a.cursor = 0
	a.inputScroll = 0
	a.top = 0
	a.follow = true
	a.sending = false
	a.stopped = false
	a.streamingRaw = ""
	a.assistantMsgIdx = -1
	a.addMessage("system", "New chat started. Type a message and press Enter. Esc for menu.")
}

func (a *app) createNewFolder(name string, baseDir string) {
	created, err := createFolder(name, baseDir, a.defaultDir)
	if err != nil {
		a.mkdirDlg.errText = err.Error()
		a.render()
		return
	}
	a.mkdirDlg.close()
	if a.browser.open {
		selectName := ""
		if rel, err := filepath.Rel(a.browser.dir, created); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			selectName = strings.SplitN(rel, string(os.PathSeparator), 2)[0]
		}
		a.browser.load(a.browser.dir, selectName)
		a.render()
		return
	}
	displayPath := created
	if rel, err := filepath.Rel(a.defaultDir, created); err == nil && len(rel) < len(displayPath) {
		displayPath = rel
	}
	a.addMessage("system", fmt.Sprintf("Folder created: %s", displayPath))
	a.follow = true
	a.render()
}

func (a *app) saveChat(path string, password string) {
	var savedPath string
	var err error
	if password == "" {
		savedPath, err = saveChatJSONL(path, a.history, a.defaultDir)
	} else {
		savedPath, err = saveChatJSONLEncrypted(path, a.history, password, a.defaultDir)
	}
	a.pwdDlg.close()
	if err != nil {
		a.saveDlg.errText = err.Error()
		a.render()
		return
	}
	a.saveDlg.open = false
	a.saveDlg.errText = ""
	a.addMessage("system", fmt.Sprintf("Chat saved to %s", savedPath))
	a.follow = true
	a.render()
}

func (a *app) saveLast(path string) {
	content, ok := lastAssistantMessage(a.history)
	if !ok {
		a.saveDlg.errText = "no assistant message to save"
		a.render()
		return
	}
	savedPath, err := saveTextFile(path, content, a.defaultDir)
	if err != nil {
		a.saveDlg.errText = err.Error()
		a.render()
		return
	}
	a.saveDlg.open = false
	a.saveDlg.errText = ""
	a.addMessage("system", fmt.Sprintf("Last message saved to %s", savedPath))
	a.follow = true
	a.render()
}

func (a *app) applyLoadedChat(path string, msgs []chatMessage) {
	displayPath := path
	if cwd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(cwd, path); err == nil && len(rel) < len(displayPath) {
			displayPath = rel
		}
	}
	a.stopRequest()
	a.reqID++
	a.history = msgs
	a.messages = nil
	a.lines = nil
	a.input = nil
	a.attachments = nil
	a.browser.marked = nil
	a.lastStats = nil
	a.cursor = 0
	a.inputScroll = 0
	a.top = 0
	a.follow = true
	a.sending = false
	a.stopped = false
	a.streamingRaw = ""
	a.assistantMsgIdx = -1
	a.browser.open = false
	a.browser.errText = ""
	a.addMessage("system", fmt.Sprintf("Loaded %d messages from %s", len(msgs), displayPath))
	for _, msg := range msgs {
		a.addMessage(msg.Role, msg.Content)
	}
	a.render()
}

func (a *app) loadChat(path string) {
	target, err := resolveWithinRoot(path, a.defaultDir)
	if err != nil {
		a.browser.errText = err.Error()
		a.render()
		return
	}
	if isEncryptedPath(target) {
		a.pwdDlg.openLoad(target)
		a.render()
		return
	}
	msgs, err := loadChatJSONL(target, a.defaultDir)
	if err != nil {
		a.browser.errText = err.Error()
		a.render()
		return
	}
	a.applyLoadedChat(target, msgs)
}

func (a *app) loadEncryptedChat(path string, password string) {
	msgs, err := loadEncryptedChatJSONL(path, password, a.defaultDir)
	if err != nil {
		if errors.Is(err, errDecryptFailed) {
			a.pwdDlg.resetInput()
			a.pwdDlg.errText = err.Error()
			a.render()
			return
		}
		a.pwdDlg.close()
		a.browser.errText = err.Error()
		a.render()
		return
	}
	a.pwdDlg.close()
	a.applyLoadedChat(path, msgs)
}

func (a *app) dispatchPrompt(apiContent string, displayContent string) {
	if a.sending || strings.TrimSpace(apiContent) == "" {
		return
	}
	a.stopRequest()
	a.reqID++
	thisReq := a.reqID
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelReq = cancel

	a.input = nil
	a.cursor = 0
	a.inputScroll = 0
	a.lastStats = nil
	a.stopped = false
	a.history = append(a.history, chatMessage{Role: "user", Content: apiContent})
	a.addMessage("user", displayContent)
	a.follow = true
	a.sending = true
	a.streamingRaw = ""
	a.assistantMsgIdx = -1
	a.render()

	histCopy := append([]chatMessage(nil), a.history...)
	go streamChat(ctx, thisReq, a.apiURL, a.apiKey, a.modelName, histCopy, a.screen.PostEvent)
}

func (a *app) send() {
	if a.sending {
		return
	}
	userNote := strings.TrimSpace(string(a.input))
	if userNote == "" && len(a.attachments) == 0 {
		return
	}
	if len(a.attachments) == 0 {
		a.dispatchPrompt(userNote, userNote)
		return
	}
	apiContent, displayContent, err := buildAttachedPrompt(userNote, a.attachments)
	if err != nil {
		a.addError(err.Error())
		a.follow = true
		a.render()
		return
	}
	a.attachments = nil
	a.browser.marked = nil
	a.dispatchPrompt(apiContent, displayContent)
}

func codeFenceFor(content string) string {
	fence := "```"
	for strings.Contains(content, fence) {
		fence += "`"
	}
	return fence
}

func readTextFile(path string) (string, int, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", 0, err
	}
	if info.IsDir() {
		return "", 0, fmt.Errorf("path is a directory")
	}
	if info.Size() > maxFileBytes {
		return "", 0, fmt.Errorf("file too large (max %d KB)", maxFileBytes/1024)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	if len(data) > maxFileBytes {
		return "", 0, fmt.Errorf("file too large (max %d KB)", maxFileBytes/1024)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", 0, fmt.Errorf("binary file not supported")
	}
	text := string(data)
	if strings.TrimSpace(text) == "" {
		return "", 0, fmt.Errorf("file is empty")
	}
	return text, len(data), nil
}

func buildAttachedPrompt(userNote string, paths []string) (string, string, error) {
	totalBytes := 0
	var apiParts []string
	var displayParts []string
	cwd, cwdErr := os.Getwd()
	for _, fullPath := range paths {
		content, size, err := readTextFile(fullPath)
		if err != nil {
			return "", "", fmt.Errorf("%s: %s", filepath.Base(fullPath), err.Error())
		}
		totalBytes += size
		if totalBytes > maxTotalFileBytes {
			return "", "", fmt.Errorf("total size too large (max %d KB)", maxTotalFileBytes/1024)
		}
		displayPath := fullPath
		if cwdErr == nil {
			if rel, err := filepath.Rel(cwd, fullPath); err == nil && len(rel) < len(displayPath) {
				displayPath = rel
			}
		}
		lang := strings.TrimPrefix(strings.ToLower(filepath.Ext(displayPath)), ".")
		fence := codeFenceFor(content)
		apiParts = append(apiParts, fmt.Sprintf("File: %s\n%s%s\n%s\n%s", displayPath, fence, lang, strings.TrimRight(content, "\n"), fence))
		displayParts = append(displayParts, fmt.Sprintf("[File: %s (%d bytes)]", displayPath, size))
	}
	apiContent := strings.Join(apiParts, "\n\n")
	displayContent := strings.Join(displayParts, "\n")
	if userNote != "" {
		apiContent = userNote + "\n\n" + apiContent
		displayContent = userNote + "\n" + displayContent
	}
	return apiContent, displayContent, nil
}

func (a *app) attachFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	totalBytes := 0
	resolved := make([]string, 0, len(paths))
	for _, fullPath := range paths {
		target, err := resolveWithinRoot(fullPath, a.defaultDir)
		if err != nil {
			a.browser.errText = fmt.Sprintf("%s: %s", filepath.Base(fullPath), err.Error())
			a.render()
			return
		}
		_, size, err := readTextFile(target)
		if err != nil {
			a.browser.errText = fmt.Sprintf("%s: %s", filepath.Base(fullPath), err.Error())
			a.render()
			return
		}
		totalBytes += size
		if totalBytes > maxTotalFileBytes {
			a.browser.errText = fmt.Sprintf("total size too large (max %d KB)", maxTotalFileBytes/1024)
			a.render()
			return
		}
		resolved = append(resolved, target)
	}
	a.attachments = resolved
	a.browser.open = false
	a.browser.errText = ""
	a.render()
}

func (a *app) syncMenuSelection() {
	if !a.menuOpen {
		return
	}
	items := buildMenuItems(a.sending, len(a.history) > 0, a.hasAssistant())
	if a.menuSelected < 0 || a.menuSelected >= len(items) || items[a.menuSelected].sep || !items[a.menuSelected].enabled {
		a.menuSelected = findMenuAction(items, "new")
	}
}

func (a *app) handleUpdate(ev *updateEvent) {
	if ev.reqID != a.reqID {
		return
	}
	switch ev.kind {
	case "delta":
		a.streamingRaw += ev.delta
		if ev.stats != nil {
			a.lastStats = ev.stats
		}
		a.updateAssistant(a.streamingRaw)
		a.follow = true
		a.render()
	case "done":
		a.stopRequest()
		if ev.stats != nil {
			a.lastStats = ev.stats
		}
		if a.assistantMsgIdx >= 0 && strings.TrimSpace(a.streamingRaw) != "" {
			a.history = append(a.history, chatMessage{Role: "assistant", Content: a.streamingRaw})
		} else if a.assistantMsgIdx < 0 {
			a.updateAssistant("")
		}
		a.sending = false
		a.stopped = false
		a.assistantMsgIdx = -1
		a.streamingRaw = ""
		a.follow = true
		a.syncMenuSelection()
		a.render()
	case "error":
		a.stopRequest()
		if a.assistantMsgIdx >= 0 {
			a.lines = a.lines[:a.messages[a.assistantMsgIdx].startLine]
			a.messages = a.messages[:a.assistantMsgIdx]
			a.assistantMsgIdx = -1
		}
		a.addError(ev.detail)
		a.sending = false
		a.stopped = false
		a.streamingRaw = ""
		a.follow = true
		a.syncMenuSelection()
		a.render()
	}
}

func (a *app) handleMenuKey(ev *tcell.EventKey) bool {
	items := buildMenuItems(a.sending, len(a.history) > 0, a.hasAssistant())
	switch ev.Key() {
	case tcell.KeyEscape:
		a.menuOpen = false
		a.render()
	case tcell.KeyUp, tcell.KeyBacktab:
		a.menuSelected = moveMenuSelection(items, a.menuSelected, -1)
		a.render()
	case tcell.KeyDown, tcell.KeyTab:
		a.menuSelected = moveMenuSelection(items, a.menuSelected, 1)
		a.render()
	case tcell.KeyEnter:
		if a.menuSelected < 0 || a.menuSelected >= len(items) || items[a.menuSelected].sep || !items[a.menuSelected].enabled {
			return false
		}
		switch items[a.menuSelected].action {
		case "new":
			a.menuOpen = false
			a.resetChat()
			a.render()
		case "file":
			a.menuOpen = false
			a.browser.marked = nil
			if len(a.attachments) > 0 {
				a.browser.marked = make(map[string]bool, len(a.attachments))
				for _, p := range a.attachments {
					a.browser.marked[p] = true
				}
			}
			a.browser.openBrowser("attach")
			a.render()
		case "mkdir":
			a.menuOpen = false
			a.mkdirDlg.openDialog(a.defaultDir)
			a.render()
		case "save":
			a.menuOpen = false
			a.saveDlg.openDialog("chat", a.defaultDir)
			a.render()
		case "save_last":
			a.menuOpen = false
			a.saveDlg.openDialog("last", a.defaultDir)
			a.render()
		case "load":
			a.menuOpen = false
			a.browser.openBrowser("load")
			a.render()
		case "stop":
			a.menuOpen = false
			a.stopGeneration()
			a.render()
		case "exit":
			a.stopRequest()
			return true
		case "cancel":
			a.menuOpen = false
			a.render()
		}
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'k', 'K':
			a.menuSelected = moveMenuSelection(items, a.menuSelected, -1)
			a.render()
		case 'j', 'J':
			a.menuSelected = moveMenuSelection(items, a.menuSelected, 1)
			a.render()
		}
	}
	return false
}

func (a *app) handleChatKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyEscape:
		a.menuOpen = true
		items := buildMenuItems(a.sending, len(a.history) > 0, a.hasAssistant())
		if a.sending {
			a.menuSelected = findMenuAction(items, "stop")
		} else {
			a.menuSelected = findMenuAction(items, "new")
		}
		a.render()
	case tcell.KeyCtrlD:
		if len(a.input) == 0 {
			a.stopRequest()
			return true
		}
	case tcell.KeyCtrlU:
		a.input = nil
		a.cursor = 0
		a.inputScroll = 0
		a.render()
	case tcell.KeyCtrlX:
		if len(a.attachments) > 0 {
			a.attachments = nil
			a.browser.marked = nil
			a.render()
		}
	case tcell.KeyEnter:
		a.send()
	case tcell.KeyLeft:
		if a.cursor > 0 {
			a.cursor--
			a.render()
		}
	case tcell.KeyRight:
		if a.cursor < len(a.input) {
			a.cursor++
			a.render()
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.cursor > 0 {
			a.input = append(a.input[:a.cursor-1], a.input[a.cursor:]...)
			a.cursor--
			a.render()
		}
	case tcell.KeyDelete:
		if a.cursor < len(a.input) {
			a.input = append(a.input[:a.cursor], a.input[a.cursor+1:]...)
			a.render()
		}
	case tcell.KeyUp:
		a.top--
		if a.top < 0 {
			a.top = 0
		}
		a.follow = a.top >= a.maxTop()
		a.render()
	case tcell.KeyDown:
		a.top++
		if a.top > a.maxTop() {
			a.top = a.maxTop()
		}
		a.follow = a.top >= a.maxTop()
		a.render()
	case tcell.KeyPgUp:
		a.top -= a.viewHeight()
		if a.top < 0 {
			a.top = 0
		}
		a.follow = a.top >= a.maxTop()
		a.render()
	case tcell.KeyPgDn:
		a.top += a.viewHeight()
		if a.top > a.maxTop() {
			a.top = a.maxTop()
		}
		a.follow = a.top >= a.maxTop()
		a.render()
	case tcell.KeyHome:
		a.top = 0
		a.follow = false
		a.render()
	case tcell.KeyEnd:
		a.top = a.maxTop()
		a.follow = true
		a.render()
	case tcell.KeyRune:
		r := ev.Rune()
		a.input = append(a.input, 0)
		copy(a.input[a.cursor+1:], a.input[a.cursor:])
		a.input[a.cursor] = r
		a.cursor++
		a.render()
	}
	return false
}
