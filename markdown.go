// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import (
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

type displayMsg struct {
	role      string
	content   string
	startLine int
}

func isWideRune(r rune) bool {
	return (r >= 0x1100 && r <= 0x115F) ||
		(r >= 0x2E80 && r <= 0xA4CF) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE19) ||
		(r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x1F300 && r <= 0x1F64F) ||
		(r >= 0x1F680 && r <= 0x1F6FF) ||
		(r >= 0x1F900 && r <= 0x1F9FF) ||
		(r >= 0x20000 && r <= 0x2FFFD) ||
		(r >= 0x30000 && r <= 0x3FFFD)
}

func runeWidth(r rune) int {
	if r == 0 || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if isWideRune(r) {
		return 2
	}
	return 1
}

func stringWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeWidth(r)
	}
	return w
}

func runesWidth(rs []rune) int {
	w := 0
	for _, r := range rs {
		w += runeWidth(r)
	}
	return w
}

func segmentsWidth(segs []segment) int {
	w := 0
	for _, seg := range segs {
		w += stringWidth(seg.text)
	}
	return w
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isEscapablePunct(r rune) bool {
	switch r {
	case '\\', '`', '*', '_', '{', '}', '[', ']', '(', ')', '#', '+', '-', '.', '!', '~', '>', '|':
		return true
	}
	return false
}

func countRun(runes []rune, start int, ch rune) int {
	j := start
	for j < len(runes) && runes[j] == ch {
		j++
	}
	return j - start
}

func findClosingBackticks(runes []rune, start int, n int) int {
	i := start
	for i < len(runes) {
		if runes[i] == '`' {
			cnt := countRun(runes, i, '`')
			if cnt == n {
				return i
			}
			i += cnt
			continue
		}
		i++
	}
	return -1
}

func findClosingDelim(runes []rune, start int, delim rune, dlen int, wordBoundary bool) int {
	i := start
	for i < len(runes) {
		if runes[i] == '\\' && i+1 < len(runes) && isEscapablePunct(runes[i+1]) {
			i += 2
			continue
		}
		if runes[i] == '`' {
			cnt := countRun(runes, i, '`')
			if end := findClosingBackticks(runes, i+cnt, cnt); end >= 0 {
				i = end + cnt
				continue
			}
			i += cnt
			continue
		}
		if runes[i] == delim {
			cnt := countRun(runes, i, delim)
			if cnt >= dlen && i > start && !unicode.IsSpace(runes[i-1]) {
				if dlen == 1 && cnt == 2 {
					i += cnt
					continue
				}
				endPos := i + cnt - dlen
				if !wordBoundary || endPos+dlen >= len(runes) || !isWordRune(runes[endPos+dlen]) {
					return endPos
				}
			}
			i += cnt
			continue
		}
		i++
	}
	return -1
}

func findMatchingBracket(runes []rune, start int, open rune, close rune) int {
	depth := 1
	i := start
	for i < len(runes) {
		if runes[i] == '\\' && i+1 < len(runes) && isEscapablePunct(runes[i+1]) {
			i += 2
			continue
		}
		if runes[i] == '`' {
			cnt := countRun(runes, i, '`')
			if end := findClosingBackticks(runes, i+cnt, cnt); end >= 0 {
				i = end + cnt
				continue
			}
			i += cnt
			continue
		}
		if runes[i] == open {
			depth++
		} else if runes[i] == close {
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return -1
}

func withBold(base tcell.Style, th theme, accent bool) tcell.Style {
	s := base.Bold(true)
	if accent {
		fg, _, _ := base.Decompose()
		if fg == tcell.ColorDefault {
			s = s.Foreground(th.boldFg)
		}
	}
	return s
}

func withItalic(base tcell.Style, th theme, accent bool) tcell.Style {
	s := base.Italic(true)
	if accent {
		fg, _, _ := base.Decompose()
		if fg == tcell.ColorDefault {
			s = s.Foreground(th.italicFg)
		}
	}
	return s
}

func parseInline(text string, base tcell.Style, th theme, accent bool) []segment {
	return parseInlineRunes([]rune(text), base, th, accent, 0)
}

func parseInlineRunes(runes []rune, base tcell.Style, th theme, accent bool, depth int) []segment {
	if len(runes) == 0 {
		return nil
	}
	if depth > 12 {
		return []segment{{text: string(runes), style: base}}
	}
	var out []segment
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, segment{text: buf.String(), style: base})
			buf.Reset()
		}
	}
	i := 0
	for i < len(runes) {
		r := runes[i]
		if r == '\\' && i+1 < len(runes) && isEscapablePunct(runes[i+1]) {
			buf.WriteRune(runes[i+1])
			i += 2
			continue
		}
		if r == '`' {
			cnt := countRun(runes, i, '`')
			if end := findClosingBackticks(runes, i+cnt, cnt); end >= 0 {
				flush()
				code := string(runes[i+cnt : end])
				if len(code) >= 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != "" {
					code = code[1 : len(code)-1]
				}
				out = append(out, segment{text: code, style: th.inlineCode})
				i = end + cnt
				continue
			}
			for k := 0; k < cnt; k++ {
				buf.WriteRune('`')
			}
			i += cnt
			continue
		}
		if r == '!' && i+1 < len(runes) && runes[i+1] == '[' {
			if closeBracket := findMatchingBracket(runes, i+2, '[', ']'); closeBracket >= 0 && closeBracket+1 < len(runes) && runes[closeBracket+1] == '(' {
				if closeParen := findMatchingBracket(runes, closeBracket+2, '(', ')'); closeParen >= 0 {
					flush()
					alt := string(runes[i+2 : closeBracket])
					url := strings.TrimSpace(string(runes[closeBracket+2 : closeParen]))
					if alt == "" {
						alt = "image"
					}
					out = append(out, segment{text: "[" + alt + "]", style: th.link})
					if url != "" {
						out = append(out, segment{text: " (" + url + ")", style: th.linkURL})
					}
					i = closeParen + 1
					continue
				}
			}
		}
		if r == '[' {
			if closeBracket := findMatchingBracket(runes, i+1, '[', ']'); closeBracket >= 0 && closeBracket+1 < len(runes) && runes[closeBracket+1] == '(' {
				if closeParen := findMatchingBracket(runes, closeBracket+2, '(', ')'); closeParen >= 0 {
					flush()
					labelRunes := runes[i+1 : closeBracket]
					labelStr := string(labelRunes)
					url := strings.TrimSpace(string(runes[closeBracket+2 : closeParen]))
					out = append(out, parseInlineRunes(labelRunes, th.link, th, false, depth+1)...)
					if url != "" && url != labelStr {
						out = append(out, segment{text: " (" + url + ")", style: th.linkURL})
					}
					i = closeParen + 1
					continue
				}
			}
		}
		if r == '~' && i+1 < len(runes) && runes[i+1] == '~' && i+2 < len(runes) && !unicode.IsSpace(runes[i+2]) {
			if end := findClosingDelim(runes, i+2, '~', 2, false); end >= 0 {
				flush()
				out = append(out, parseInlineRunes(runes[i+2:end], th.strike, th, false, depth+1)...)
				i = end + 2
				continue
			}
		}
		if r == '*' || r == '_' {
			cnt := countRun(runes, i, r)
			wordBoundary := r == '_'
			canOpen := !wordBoundary || i == 0 || !isWordRune(runes[i-1])
			if canOpen && i+cnt < len(runes) && !unicode.IsSpace(runes[i+cnt]) {
				if cnt >= 3 {
					if end := findClosingDelim(runes, i+3, r, 3, wordBoundary); end >= 0 {
						flush()
						st := withItalic(withBold(base, th, accent), th, false)
						out = append(out, parseInlineRunes(runes[i+3:end], st, th, false, depth+1)...)
						i = end + 3
						continue
					}
				}
				if cnt >= 2 {
					if end := findClosingDelim(runes, i+2, r, 2, wordBoundary); end >= 0 {
						flush()
						st := withBold(base, th, accent)
						out = append(out, parseInlineRunes(runes[i+2:end], st, th, false, depth+1)...)
						i = end + 2
						continue
					}
				}
				if cnt == 1 {
					if end := findClosingDelim(runes, i+1, r, 1, wordBoundary); end >= 0 {
						flush()
						st := withItalic(base, th, accent)
						out = append(out, parseInlineRunes(runes[i+1:end], st, th, false, depth+1)...)
						i = end + 1
						continue
					}
				}
			}
			for k := 0; k < cnt; k++ {
				buf.WriteRune(r)
			}
			i += cnt
			continue
		}
		buf.WriteRune(r)
		i++
	}
	flush()
	return out
}

func appendSeg(dst []segment, s segment) []segment {
	if s.text == "" {
		return dst
	}
	if len(dst) > 0 && dst[len(dst)-1].style == s.style {
		dst[len(dst)-1].text += s.text
		return dst
	}
	return append(dst, s)
}

func expandTabs(s string) string {
	if !strings.ContainsRune(s, '\t') {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			spaces := 4 - (col % 4)
			for i := 0; i < spaces; i++ {
				b.WriteByte(' ')
			}
			col += spaces
		} else {
			b.WriteRune(r)
			col += runeWidth(r)
		}
	}
	return b.String()
}

func wrapSegments(segs []segment, width int, firstPrefix []segment, contPrefix []segment) [][]segment {
	if width < 1 {
		width = 1
	}
	type token struct {
		parts []segment
		space bool
		width int
	}
	var tokens []token
	pushRune := func(r rune, st tcell.Style, isSpace bool) {
		if len(tokens) == 0 || tokens[len(tokens)-1].space != isSpace {
			tokens = append(tokens, token{space: isSpace})
		}
		tok := &tokens[len(tokens)-1]
		tok.parts = appendSeg(tok.parts, segment{text: string(r), style: st})
		tok.width += runeWidth(r)
	}
	for _, seg := range segs {
		for _, r := range expandTabs(seg.text) {
			if r == ' ' {
				pushRune(r, seg.style, true)
			} else {
				pushRune(r, seg.style, false)
			}
		}
	}

	var lines [][]segment
	cur := append([]segment(nil), firstPrefix...)
	curWidth := segmentsWidth(cur)
	contWidth := segmentsWidth(contPrefix)
	if contWidth >= width {
		contPrefix = nil
		contWidth = 0
	}
	flushLine := func() {
		lines = append(lines, cur)
		cur = append([]segment(nil), contPrefix...)
		curWidth = contWidth
	}

	if len(tokens) == 0 {
		return [][]segment{cur}
	}

	var pending []token
	pendingWidth := 0
	emitParts := func(parts []segment) {
		for _, p := range parts {
			cur = appendSeg(cur, p)
		}
	}

	for _, tok := range tokens {
		if tok.space {
			pending = append(pending, tok)
			pendingWidth += tok.width
			continue
		}
		if curWidth+pendingWidth+tok.width <= width {
			for _, sp := range pending {
				emitParts(sp.parts)
				curWidth += sp.width
			}
			pending = nil
			pendingWidth = 0
			emitParts(tok.parts)
			curWidth += tok.width
			continue
		}
		pending = nil
		pendingWidth = 0
		if curWidth > contWidth && contWidth+tok.width <= width {
			flushLine()
			emitParts(tok.parts)
			curWidth += tok.width
			continue
		}
		if curWidth > contWidth && tok.width > width-curWidth {
			flushLine()
		}
		for _, part := range tok.parts {
			for _, r := range part.text {
				rw := runeWidth(r)
				if curWidth > contWidth && curWidth+rw > width {
					flushLine()
				}
				cur = appendSeg(cur, segment{text: string(r), style: part.style})
				curWidth += rw
				if curWidth >= width {
					flushLine()
				}
			}
		}
	}
	if len(lines) == 0 || curWidth > contWidth {
		lines = append(lines, cur)
	}
	return lines
}

func padStyledLine(segs []segment, width int, padStyle tcell.Style) []segment {
	w := segmentsWidth(segs)
	if w < width {
		segs = appendSeg(segs, segment{text: strings.Repeat(" ", width-w), style: padStyle})
	}
	return segs
}

func wrapCodeLine(text string, width int, style tcell.Style, borderStyle tcell.Style) [][]segment {
	if width < 4 {
		width = 4
	}
	prefix := segment{text: "│ ", style: borderStyle}
	innerWidth := width - 2
	expanded := expandTabs(text)
	if expanded == "" {
		return [][]segment{padStyledLine([]segment{prefix}, width, style)}
	}
	var lines [][]segment
	cur := []segment{prefix}
	curWidth := 0
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			cur = appendSeg(cur, segment{text: buf.String(), style: style})
			buf.Reset()
		}
		lines = append(lines, padStyledLine(cur, width, style))
		cur = []segment{prefix}
		curWidth = 0
	}
	for _, r := range expanded {
		rw := runeWidth(r)
		if curWidth > 0 && curWidth+rw > innerWidth {
			flush()
		}
		buf.WriteRune(r)
		curWidth += rw
	}
	if buf.Len() > 0 {
		flush()
	}
	return lines
}

func isFenceOpen(line string) (rune, int, string, bool) {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 {
		return 0, 0, "", false
	}
	ch := rune(trimmed[0])
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	n := 0
	for n < len(trimmed) && rune(trimmed[n]) == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	lang := strings.TrimSpace(trimmed[n:])
	if ch == '`' && strings.ContainsRune(lang, '`') {
		return 0, 0, "", false
	}
	return ch, n, lang, true
}

func isFenceClose(line string, ch rune, minLen int) bool {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < minLen {
		return false
	}
	for _, r := range trimmed {
		if r != ch {
			return false
		}
	}
	return true
}

func isHorizontalRule(line string) bool {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 {
		return false
	}
	var marker rune
	count := 0
	for _, r := range trimmed {
		if r == ' ' || r == '\t' {
			continue
		}
		if r != '-' && r != '*' && r != '_' {
			return false
		}
		if marker == 0 {
			marker = r
		} else if r != marker {
			return false
		}
		count++
	}
	return count >= 3
}

func parseHeading(line string) (int, string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	level := 0
	for level < len(trimmed) && level < 6 && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level >= len(trimmed) || trimmed[level] != ' ' {
		return 0, "", false
	}
	text := strings.TrimSpace(trimmed[level+1:])
	return level, text, true
}

func parseListItem(line string) (int, string, string, bool) {
	indent := 0
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		if line[i] == '\t' {
			indent += 4
		} else {
			indent++
		}
		i++
	}
	rest := line[i:]
	if len(rest) >= 2 && (rest[0] == '-' || rest[0] == '*' || rest[0] == '+') && rest[1] == ' ' {
		depth := indent / 2
		bullet := "•"
		if depth%3 == 1 {
			bullet = "◦"
		} else if depth%3 == 2 {
			bullet = "▪"
		}
		return indent, bullet + " ", strings.TrimSpace(rest[2:]), true
	}
	j := 0
	for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
		j++
	}
	if j > 0 && j < 9 && j+1 < len(rest) && (rest[j] == '.' || rest[j] == ')') && rest[j+1] == ' ' {
		return indent, rest[:j+1] + " ", strings.TrimSpace(rest[j+2:]), true
	}
	return 0, "", "", false
}

func splitTableRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "|") {
		trimmed = trimmed[1:]
	}
	if strings.HasSuffix(trimmed, "|") && !strings.HasSuffix(trimmed, "\\|") {
		trimmed = trimmed[:len(trimmed)-1]
	}
	var cells []string
	var buf strings.Builder
	runes := []rune(trimmed)
	inCode := 0
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '\\' && i+1 < len(runes) && runes[i+1] == '|' {
			buf.WriteRune('|')
			i++
			continue
		}
		if r == '`' {
			cnt := countRun(runes, i, '`')
			if inCode == 0 {
				inCode = cnt
			} else if inCode == cnt {
				inCode = 0
			}
			for k := 0; k < cnt; k++ {
				buf.WriteRune('`')
			}
			i += cnt - 1
			continue
		}
		if r == '|' && inCode == 0 {
			cells = append(cells, strings.TrimSpace(buf.String()))
			buf.Reset()
			continue
		}
		buf.WriteRune(r)
	}
	cells = append(cells, strings.TrimSpace(buf.String()))
	return cells
}

func isTableSeparator(line string) bool {
	if !strings.ContainsRune(line, '|') {
		return false
	}
	cells := splitTableRow(line)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c == "" {
			return false
		}
		dashes := 0
		for i, r := range c {
			if r == '-' {
				dashes++
			} else if r == ':' && (i == 0 || i == len(c)-1) {
				continue
			} else {
				return false
			}
		}
		if dashes == 0 {
			return false
		}
	}
	return true
}

func truncateSegs(segs []segment, maxW int) ([]segment, int) {
	if maxW <= 0 {
		return nil, 0
	}
	total := segmentsWidth(segs)
	if total <= maxW {
		return segs, total
	}
	target := maxW - 1
	if target < 0 {
		target = 0
	}
	var out []segment
	w := 0
	for _, seg := range segs {
		for _, r := range seg.text {
			rw := runeWidth(r)
			if w+rw > target {
				out = appendSeg(out, segment{text: "…", style: seg.style})
				return out, w + 1
			}
			out = appendSeg(out, segment{text: string(r), style: seg.style})
			w += rw
		}
	}
	return out, w
}

func renderTable(rawRows []string, width int, th theme) [][]segment {
	if len(rawRows) < 2 {
		return nil
	}
	header := splitTableRow(rawRows[0])
	cols := len(header)
	var body [][]string
	for _, raw := range rawRows[2:] {
		row := splitTableRow(raw)
		if len(row) > cols {
			cols = len(row)
		}
		body = append(body, row)
	}
	for len(header) < cols {
		header = append(header, "")
	}
	headerSegs := make([][]segment, cols)
	colWidths := make([]int, cols)
	for c := 0; c < cols; c++ {
		headerSegs[c] = parseInline(header[c], th.tableHeader, th, false)
		colWidths[c] = segmentsWidth(headerSegs[c])
	}
	bodySegs := make([][][]segment, len(body))
	for r, row := range body {
		bodySegs[r] = make([][]segment, cols)
		for c := 0; c < cols; c++ {
			val := ""
			if c < len(row) {
				val = row[c]
			}
			bodySegs[r][c] = parseInline(val, th.plain, th, true)
			if w := segmentsWidth(bodySegs[r][c]); w > colWidths[c] {
				colWidths[c] = w
			}
		}
	}
	for c := 0; c < cols; c++ {
		if colWidths[c] < 3 {
			colWidths[c] = 3
		}
	}
	sepOverhead := (cols - 1) * 3
	if sepOverhead+cols*3 > width {
		var out [][]segment
		for _, raw := range rawRows {
			out = append(out, wrapSegments(parseInline(raw, th.plain, th, true), width, nil, nil)...)
		}
		return out
	}
	sumWidths := func() int {
		total := sepOverhead
		for _, w := range colWidths {
			total += w
		}
		return total
	}
	for sumWidths() > width {
		widest := 0
		for c := 1; c < cols; c++ {
			if colWidths[c] > colWidths[widest] {
				widest = c
			}
		}
		if colWidths[widest] <= 3 {
			break
		}
		colWidths[widest]--
	}

	buildRow := func(cells [][]segment, padStyle tcell.Style) []segment {
		var line []segment
		for c := 0; c < cols; c++ {
			if c > 0 {
				line = appendSeg(line, segment{text: " │ ", style: th.tableBorder})
			}
			cell, cw := truncateSegs(cells[c], colWidths[c])
			for _, seg := range cell {
				line = appendSeg(line, seg)
			}
			if cw < colWidths[c] {
				line = appendSeg(line, segment{text: strings.Repeat(" ", colWidths[c]-cw), style: padStyle})
			}
		}
		return line
	}

	var out [][]segment
	out = append(out, buildRow(headerSegs, th.plain))
	var sep []segment
	for c := 0; c < cols; c++ {
		if c > 0 {
			sep = appendSeg(sep, segment{text: "─┼─", style: th.tableBorder})
		}
		sep = appendSeg(sep, segment{text: strings.Repeat("─", colWidths[c]), style: th.tableBorder})
	}
	out = append(out, sep)
	for _, row := range bodySegs {
		out = append(out, buildRow(row, th.plain))
	}
	return out
}

func renderMarkdown(raw string, width int, th theme) [][]segment {
	if width < 1 {
		width = 1
	}
	rawLines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var out [][]segment
	i := 0
	for i < len(rawLines) {
		line := rawLines[i]
		if ch, minLen, lang, ok := isFenceOpen(line); ok {
			header := []segment{{text: "┌─", style: th.codeBorder}}
			if lang != "" {
				header = appendSeg(header, segment{text: " " + lang + " ", style: th.codeLang})
			}
			out = append(out, padStyledLine(header, width, th.codeBorder))
			i++
			for i < len(rawLines) && !isFenceClose(rawLines[i], ch, minLen) {
				out = append(out, wrapCodeLine(rawLines[i], width, th.codeText, th.codeBorder)...)
				i++
			}
			if i < len(rawLines) {
				i++
			}
			footerText := "└"
			if width > 1 {
				footerText += strings.Repeat("─", width-1)
			}
			out = append(out, []segment{{text: footerText, style: th.codeBorder}})
			continue
		}
		if strings.TrimSpace(line) == "" {
			out = append(out, []segment{{text: "", style: th.plain}})
			i++
			continue
		}
		if isHorizontalRule(line) {
			out = append(out, []segment{{text: strings.Repeat("─", width), style: th.rule}})
			i++
			continue
		}
		if i+1 < len(rawLines) && strings.ContainsRune(line, '|') && isTableSeparator(rawLines[i+1]) {
			start := i
			i += 2
			for i < len(rawLines) && strings.TrimSpace(rawLines[i]) != "" && strings.ContainsRune(rawLines[i], '|') {
				i++
			}
			out = append(out, renderTable(rawLines[start:i], width, th)...)
			continue
		}
		trimmedLeft := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmedLeft, ">") {
			var quoteLines []string
			for i < len(rawLines) {
				tl := strings.TrimLeft(rawLines[i], " \t")
				if !strings.HasPrefix(tl, ">") {
					break
				}
				content := strings.TrimPrefix(tl, ">")
				if strings.HasPrefix(content, " ") {
					content = content[1:]
				}
				quoteLines = append(quoteLines, content)
				i++
			}
			innerWidth := width - 2
			if innerWidth < 1 {
				innerWidth = 1
			}
			qTheme := th
			qTheme.plain = th.quoteText
			rendered := renderMarkdown(strings.Join(quoteLines, "\n"), innerWidth, qTheme)
			for _, rl := range rendered {
				prefixed := []segment{{text: "│ ", style: th.quoteBar}}
				for _, seg := range rl {
					prefixed = appendSeg(prefixed, seg)
				}
				out = append(out, prefixed)
			}
			continue
		}
		if level, text, ok := parseHeading(line); ok {
			idx := level - 1
			if idx >= len(th.headings) {
				idx = len(th.headings) - 1
			}
			st := th.headings[idx]
			segs := parseInline(text, st, th, false)
			out = append(out, wrapSegments(segs, width, nil, nil)...)
			i++
			continue
		}
		if indent, marker, text, ok := parseListItem(line); ok {
			if indent > width/2 {
				indent = width / 2
			}
			pad := strings.Repeat(" ", indent)
			firstPrefix := []segment{
				{text: pad, style: th.plain},
				{text: marker, style: th.bullet},
			}
			contPrefix := []segment{
				{text: strings.Repeat(" ", indent+stringWidth(marker)), style: th.plain},
			}
			segs := parseInline(text, th.plain, th, true)
			out = append(out, wrapSegments(segs, width, firstPrefix, contPrefix)...)
			i++
			continue
		}
		segs := parseInline(strings.TrimRight(line, " \t"), th.plain, th, true)
		out = append(out, wrapSegments(segs, width, nil, nil)...)
		i++
	}
	return out
}

func renderMessage(msg displayMsg, width int, th theme) [][]segment {
	var out [][]segment
	switch msg.role {
	case "system":
		out = append(out, wrapSegments([]segment{{text: msg.content, style: th.system}}, width, nil, nil)...)
	case "error":
		out = append(out, wrapSegments([]segment{{text: "Error: " + msg.content, style: th.errorText}}, width, nil, nil)...)
	case "user":
		out = append(out, []segment{{text: "You", style: th.userLabel}})
		parts := strings.Split(strings.ReplaceAll(msg.content, "\r\n", "\n"), "\n")
		for _, part := range parts {
			out = append(out, wrapSegments([]segment{{text: part, style: th.plain}}, width, nil, nil)...)
		}
	case "assistant":
		out = append(out, []segment{{text: "Assistant", style: th.assistantLabel}})
		if msg.content == "" {
			out = append(out, []segment{{text: "", style: th.plain}})
		} else {
			out = append(out, renderMarkdown(msg.content, width, th)...)
		}
	}
	out = append(out, []segment{{text: "", style: th.plain}})
	return out
}
