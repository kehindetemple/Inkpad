package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"inkpad/internal/editor"
)

func (a *app) toggleAutocorrect() { a.cfg.Autocorrect = !a.cfg.Autocorrect; a.configureAll() }
func (a *app) toggleSuggest()     { a.cfg.Suggest = !a.cfg.Suggest; a.configureAll() }

func (a *app) minimizeWindow() { call(pShowWindow, a.hwnd, 6) }

func (a *app) toggleMaximize() {
	if call(pIsZoomed, a.hwnd) != 0 {
		call(pShowWindow, a.hwnd, 9)
	} else {
		call(pShowWindow, a.hwnd, 3)
	}
}

func (a *app) closeWindow() { call(pSendMessage, a.hwnd, wmClose, 0, 0) }

func (a *app) copy() {
	if s := a.ed().Selected(); s != "" {
		clipboardSet(a.hwnd, strings.ReplaceAll(s, "\n", "\r\n"))
	}
}

func (a *app) cut() {
	if a.ed().Selected() != "" {
		a.copy()
		a.ed().Insert("")
	}
}

func (a *app) paste() {
	s := clipboardGet(a.hwnd)
	if s == "" {
		return
	}
	if a.focus != 0 {
		s, _, _ = strings.Cut(strings.ReplaceAll(s, "\r", "\n"), "\n")
		f := a.field()
		*f = append(*f, []rune(s)...)
		return
	}
	a.ed().Insert(s)
}

func (a *app) openFind(replace bool) {
	a.findOpen, a.replaceOpen, a.focus = true, replace, 1
	if s := a.ed().Selected(); s != "" && !strings.Contains(s, "\n") {
		a.find = []rune(s)
	}
}

func (a *app) closeFind() { a.findOpen, a.focus = false, 0 }

func (a *app) field() *[]rune {
	if a.focus == 2 {
		return &a.repl
	}
	return &a.find
}

func (a *app) findNext(forward bool) {
	if len(a.find) == 0 {
		a.openFind(false)
		return
	}
	a.message = ""
	if !a.ed().Find(string(a.find), forward) {
		a.message = "No match for â€œ" + string(a.find) + "â€"
	}
	a.reveal()
}

func (a *app) replaceOne() {
	if len(a.find) > 0 && strings.EqualFold(a.ed().Selected(), string(a.find)) {
		a.ed().Insert(string(a.repl))
	}
	a.findNext(true)
}

func (a *app) replaceAll() {
	n := a.ed().ReplaceAll(string(a.find), string(a.repl))
	a.message = "Replaced " + itoa(n)
}

func (a *app) zoom(z int) {
	a.cfg.Zoom = max(50, min(z, 300))
	a.saveSettings()
}

func advancePosition(p editor.Pos, s string) editor.Pos {
	for _, r := range s {
		if r == '\n' {
			p.Line++
			p.Col = 0
		} else {
			p.Col++
		}
	}
	return p
}

// wrapSelection inserts a plain-text-friendly formatting wrapper. Markdown and
// HTML spans keep the result editable in the existing plain text document model.
func (a *app) wrapSelection(prefix, suffix string) {
	e := a.ed()
	from, to, _ := e.Selection()
	selected := e.Range(from, to)
	e.Replace(from, to, prefix+selected+suffix)
	caret := advancePosition(from, prefix)
	end := advancePosition(caret, selected)
	e.MoveTo(caret, false)
	if selected != "" {
		e.MoveTo(end, true)
	}
}

func (a *app) toggleFormat(format string) {
	e := a.ed()
	from, to, selected := e.Selection()
	style := e.TypingStyle
	if selected {
		style = e.StyleAt(from)
	}
	value := false
	switch format {
	case "bold":
		value, style.Bold = !style.Bold, !style.Bold
	case "italic":
		value, style.Italic = !style.Italic, !style.Italic
	case "underline":
		value, style.Underline = !style.Underline, !style.Underline
	case "strike":
		value, style.Strike = !style.Strike, !style.Strike
	case "subscript":
		value, style.Subscript = !style.Subscript, !style.Subscript
	}
	e.SetStyleRange(from, to, func(s editor.Style) editor.Style {
		switch format {
		case "bold":
			s.Bold = value
		case "italic":
			s.Italic = value
		case "underline":
			s.Underline = value
		case "strike":
			s.Strike = value
		case "subscript":
			s.Subscript = value
		}
		return s
	})
	a.fontKey = ""
}

func (a *app) effectiveStyle() editor.Style {
	e := a.ed()
	from, _, selected := e.Selection()
	if selected {
		return e.StyleAt(from)
	}
	return e.TypingStyle
}

func (a *app) setRichStyle(update func(editor.Style) editor.Style) {
	e := a.ed()
	from, to, _ := e.Selection()
	e.SetStyleRange(from, to, update)
	a.fontKey = ""
}

func (a *app) chooseHeading() {
	a.popup([]item{
		{text: "Heading 1", do: func() { a.applyHeading(1) }},
		{text: "Heading 2", do: func() { a.applyHeading(2) }},
		{text: "Heading 3", do: func() { a.applyHeading(3) }},
		{text: "Paragraph", do: func() { a.applyHeading(0) }},
	}, 12, a.px(tabsH+menuH+toolbarH))
}

func (a *app) applyHeading(level int) {
	e := a.ed()
	from, to, _ := e.Selection()
	from = editor.Pos{Line: from.Line}
	to = editor.Pos{Line: to.Line, Col: len(e.Lines[to.Line].R)}
	text := e.Range(from, to)
	lines := strings.Split(text, "\n")
	prefix := strings.Repeat("#", level)
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, "#")
		if strings.HasPrefix(line, "#") {
			line = strings.TrimSpace(trimmed)
		}
		if prefix != "" && line != "" {
			line = prefix + " " + line
		}
		lines[i] = line
	}
	e.Replace(from, to, strings.Join(lines, "\n"))
}

func (a *app) insertList(numbered bool) {
	e := a.ed()
	from, to, _ := e.Selection()
	from = editor.Pos{Line: from.Line}
	to = editor.Pos{Line: to.Line, Col: len(e.Lines[to.Line].R)}
	lines := strings.Split(e.Range(from, to), "\n")
	for i, line := range lines {
		line = strings.TrimLeft(line, "â€¢*-0123456789. ")
		if numbered {
			line = strconv.Itoa(i+1) + ". " + line
		} else {
			line = "â€¢ " + line
		}
		lines[i] = line
	}
	e.Replace(from, to, strings.Join(lines, "\n"))
}

func (a *app) chooseTable() {
	var items []item
	for _, n := range []int{2, 3, 4, 5} {
		n := n
		items = append(items, item{text: strconv.Itoa(n) + " Ã— " + strconv.Itoa(n) + " table", do: func() { a.insertTable(n, n) }})
	}
	a.popup(items, 12, a.px(tabsH+menuH+toolbarH))
}

func (a *app) insertTable(rows, cols int) {
	cellRow := blankTableRow(cols)
	rowsText := make([]string, rows)
	for i := range rowsText {
		rowsText[i] = cellRow
	}
	prefix := "\n\n"
	if fromStart := a.ed().Text() == "" && a.ed().Caret == (editor.Pos{}); fromStart {
		prefix = ""
	}
	content := prefix + strings.Join(rowsText, "\n\n") + "\n\n"
	e := a.ed()
	from, to, _ := e.Selection()
	tableStart := advancePosition(from, prefix)
	e.Replace(from, to, content)
	end := e.Caret
	e.SetStyleRange(from, end, func(s editor.Style) editor.Style {
		s.FontFamily = "Consolas"
		return s
	})
	e.MoveTo(tableStart, false)
}

func blankTableRow(cols int) string {
	cellSpaces := max(16, (96/max(2, cols)-4)/4*4)
	var row strings.Builder
	for col := 0; col < cols; col++ {
		row.WriteString(strings.Repeat(" ", cellSpaces))
		if col+1 < cols {
			row.WriteByte('\t')
		}
	}
	return row.String()
}

func (a *app) insertLink() { a.wrapSelection("[", "](https://example.com)") }

func (a *app) insertImage() {
	path, ok := imageFileDialog(a.hwnd)
	if !ok {
		return
	}
	name := filepath.Base(path)
	a.ed().Insert(fmt.Sprintf("![%s](%s|640)", name, path))
	a.redraw()
}

func (a *app) resizeImage() {
	e := a.ed()
	line := e.Caret.Line
	if line < 0 || line >= len(e.Lines) {
		return
	}
	text := e.Lines[line].R
	ref, ok := parseImageReference(string(text))
	if !ok {
		messageBox(a.hwnd, "Place the caret on an inserted image reference first.", appName, 0x40)
		return
	}
	var items []item
	for _, width := range []int{320, 480, 640, 800, 960} {
		width := width
		items = append(items, item{text: strconv.Itoa(width) + " px", do: func() {
			replaced := imageReference.ReplaceAllString(string(text), "${1}")
			_ = replaced
			updated := regexp.MustCompile(`\|[0-9]+\)\s*$`).ReplaceAllString(string(text), "|"+strconv.Itoa(width)+")")
			e.Replace(editor.Pos{Line: line, Col: 0}, editor.Pos{Line: line, Col: len(text)}, updated)
			a.redraw()
		}})
	}
	_ = ref
	a.popup(items, 12, a.px(tabsH+menuH+toolbarH))
}

func (a *app) uppercase() {
	e := a.ed()
	from, to, selected := e.Selection()
	if !selected {
		from = e.Caret
		to = editor.Pos{Line: e.Caret.Line, Col: len(e.Lines[e.Caret.Line].R)}
	}
	text := e.Range(from, to)
	if text != "" {
		e.Replace(from, to, strings.ToUpper(text))
	}
}

func (a *app) moveTableCell(backward bool) bool {
	e := a.ed()
	if e.Anchor != e.Caret {
		return false
	}
	for _, table := range a.tableGrids() {
		for rowIndex, lineIndex := range table.lines {
			if e.Caret.Line != lineIndex {
				continue
			}
			line := e.Lines[lineIndex].R
			tabs := make([]int, 0, table.columns-1)
			for i, r := range line {
				if r == '\t' {
					tabs = append(tabs, i)
				}
			}
			column := 0
			for _, at := range tabs {
				if e.Caret.Col > at {
					column++
				} else {
					break
				}
			}
			cellStart := func(row, col int) editor.Pos {
				lineNumber := table.lines[row]
				rowText := e.Lines[lineNumber].R
				if col <= 0 {
					return editor.Pos{Line: lineNumber}
				}
				n := 0
				for i, r := range rowText {
					if r == '\t' {
						n++
						if n == col {
							return editor.Pos{Line: lineNumber, Col: i + 1}
						}
					}
				}
				return editor.Pos{Line: lineNumber, Col: len(rowText)}
			}
			if backward {
				if column > 0 {
					e.MoveTo(cellStart(rowIndex, column-1), false)
					return true
				}
				if rowIndex > 0 {
					e.MoveTo(cellStart(rowIndex-1, table.columns-1), false)
					return true
				}
				return false
			}
			if column+1 < table.columns {
				e.MoveTo(cellStart(rowIndex, column+1), false)
				return true
			}
			if rowIndex+1 < len(table.lines) {
				e.MoveTo(cellStart(rowIndex+1, 0), false)
				return true
			}
			lastLine := table.lines[len(table.lines)-1]
			rowText := blankTableRow(table.columns)
			at := editor.Pos{Line: lastLine, Col: len(e.Lines[lastLine].R)}
			e.Replace(at, at, "\n\n"+rowText+"\n\n")
			newLine := lastLine + 2
			end := editor.Pos{Line: newLine, Col: len([]rune(rowText))}
			e.SetStyleRange(editor.Pos{Line: newLine}, end, func(s editor.Style) editor.Style {
				s.FontFamily = "Consolas"
				return s
			})
			e.MoveTo(editor.Pos{Line: newLine}, false)
			return true
		}
	}
	return false
}

func (a *app) chooseFont() {
	var items []item
	families := []string{
		"Aptos", "Aptos Display", "Arial", "Arial Black", "Bahnschrift", "Book Antiqua",
		"Calibri", "Cambria", "Candara", "Cascadia Code", "Cascadia Mono", "Comic Sans MS",
		"Consolas", "Courier New", "Franklin Gothic Medium", "Garamond", "Georgia",
		"Lucida Console", "Lucida Sans Unicode", "Palatino Linotype", "Segoe Print",
		"Segoe Script", "Segoe UI", "Sitka Text", "Tahoma", "Times New Roman",
		"Trebuchet MS", "Verdana", "Yu Gothic",
	}
	for _, family := range families {
		family := family
		items = append(items, item{text: family, checked: a.effectiveFontFamily() == family, do: func() {
			if a.ed().Selected() != "" {
				a.setRichStyle(func(s editor.Style) editor.Style { s.FontFamily = family; return s })
			} else {
				a.cfg.FontFamily = family
				a.ed().TypingStyle.FontFamily = family
			}
			a.saveSettings()
			a.fontKey = ""
		}})
	}
	a.popup(items, 12, a.px(tabsH+menuH+toolbarH))
}

func (a *app) effectiveFontFamily() string {
	if family := a.effectiveStyle().FontFamily; family != "" {
		return family
	}
	return a.cfg.FontFamily
}

func (a *app) chooseFontSize() {
	var items []item
	for _, size := range []int{8, 9, 10, 11, 12, 14, 16, 18, 20, 22, 24, 28, 32, 36, 40, 48, 60, 72} {
		size := size
		items = append(items, item{text: strconv.Itoa(size) + " pt", checked: a.effectiveFontSize() == size, do: func() {
			if a.ed().Selected() != "" {
				a.setRichStyle(func(s editor.Style) editor.Style { s.FontSize = size; return s })
			} else {
				a.cfg.FontSize = size
				a.ed().TypingStyle.FontSize = size
			}
			a.saveSettings()
			a.fontKey = ""
		}})
	}
	a.popup(items, 12, a.px(tabsH+menuH+toolbarH))
}

func (a *app) effectiveFontSize() int {
	if size := a.effectiveStyle().FontSize; size > 0 {
		return size
	}
	return a.cfg.FontSize
}

func (a *app) chooseColor() {
	colors := []struct{ name, hex string }{
		{"Black", "#202020"}, {"Dark grey", "#606060"}, {"Red", "#C42B1C"}, {"Orange", "#CA5010"},
		{"Blue", "#0063B1"}, {"Green", "#107C10"}, {"Purple", "#744DA9"}, {"Reset to theme", ""},
	}
	items := make([]item, 0, len(colors))
	for _, color := range colors {
		color := color
		items = append(items, item{text: color.name, checked: a.effectiveColor() == color.hex, do: func() {
			if a.ed().Selected() != "" {
				a.setRichStyle(func(s editor.Style) editor.Style { s.Color = color.hex; return s })
			} else {
				a.cfg.TextColor = color.hex
				a.ed().TypingStyle.Color = color.hex
			}
			a.saveSettings()
		}})
	}
	a.popup(items, 12, a.px(tabsH+menuH+toolbarH))
}

func (a *app) effectiveColor() string {
	if color := a.effectiveStyle().Color; color != "" {
		return color
	}
	return a.cfg.TextColor
}

func (a *app) chooseTheme() {
	names := []string{"Notepad light", "Obsidian dark", "Ocean", "Rose"}
	items := make([]item, 0, len(names))
	for i, name := range names {
		i, name := i, name
		items = append(items, item{text: name, checked: a.cfg.Theme == i, do: func() { a.setTheme(i) }})
	}
	items = append(items, item{text: "Custom color wheelâ€¦", checked: a.cfg.Theme == 4, do: a.openCustomTheme})
	a.popup(items, 12, a.px(tabsH+menuH+toolbarH))
}

func (a *app) setTheme(index int) {
	a.cfg.Theme = max(0, min(index, len(palettes)))
	a.applyTheme(a.cfg.Theme)
	setChromeTheme(a.hwnd, a.cfg.Theme != 0)
	a.saveSettings()
	a.redraw()
}

func (a *app) startVoiceTyping() {
	if pKeybdEvent.Find() != nil {
		a.message = "Windows voice typing is not available on this system"
		return
	}
	// Open Windows voice typing (Win+H) while the Inkpad caret is focused.
	call(pKeybdEvent, 0x5B, 0, 0, 0)
	call(pKeybdEvent, 'H', 0, 0, 0)
	call(pKeybdEvent, 'H', 0, 2, 0)
	call(pKeybdEvent, 0x5B, 0, 2, 0)
	a.message = "Windows voice typing opened â€” choose its microphone to dictate"
}

type item struct {
	text    string // "" is a separator
	do      func()
	checked bool
	off     bool
}

// popup shows a menu at client coordinates and runs the chosen item.
func (a *app) popup(items []item, x, y int) {
	m := call(pCreatePopupMenu)
	defer call(pDestroyMenu, m)
	for i, it := range items {
		flags := uintptr(mfString)
		if it.text == "" {
			call(pAppendMenu, m, mfSeparator, 0, 0)
			continue
		}
		if it.checked {
			flags |= mfChecked
		}
		if it.off {
			flags |= mfGray
		}
		call(pAppendMenu, m, flags, uintptr(i+1), str(it.text))
	}
	p := point{int32(x), int32(y)}
	call(pClientToScreen, a.hwnd, ptr(&p))
	id := int(call(pTrackPopupMenu, m, tpmReturnCmd|tpmRightButton, uintptr(p.X), uintptr(p.Y), 0, a.hwnd, 0))
	if id > 0 && id <= len(items) && items[id-1].do != nil {
		items[id-1].do()
		a.after()
		a.reveal()
	}
}

func (a *app) editItems() []item {
	e := a.ed()
	none := e.Selected() == ""
	return []item{
		{text: "Cut\tCtrl+X", do: a.cut, off: none},
		{text: "Copy\tCtrl+C", do: a.copy, off: none},
		{text: "Paste\tCtrl+V", do: a.paste},
		{text: "Delete\tDel", do: func() { e.Delete(false) }, off: none},
		{text: "Select all\tCtrl+A", do: e.SelectAll},
	}
}

func (a *app) showMenu(name string, x, y int) {
	e := a.ed()
	sep := item{}
	var m []item
	switch name {
	case "File":
		m = []item{
			{text: "New tab\tCtrl+N", do: a.newTab},
			{text: "Openâ€¦\tCtrl+O", do: a.openDialog},
			{text: "Save\tCtrl+S", do: func() { a.save(false) }},
			{text: "Save asâ€¦\tCtrl+Shift+S", do: func() { a.save(true) }},
			sep,
			{text: "Close tab\tCtrl+W", do: func() { a.closeTab(a.cur) }},
			{text: "Exit", do: a.close},
		}
	case "Edit":
		m = append([]item{{text: "Undo\tCtrl+Z", do: e.Undo}, {text: "Redo\tCtrl+Y", do: e.Redo}, sep}, a.editItems()...)
		m = append(m, sep,
			item{text: "Findâ€¦\tCtrl+F", do: func() { a.openFind(false) }},
			item{text: "Find next\tF3", do: func() { a.findNext(true) }},
			item{text: "Replaceâ€¦\tCtrl+H", do: func() { a.openFind(true) }},
			item{text: "Insert image...", do: a.insertImage},
			item{text: "Resize image on current line...", do: a.resizeImage},
			item{text: "Time/Date\tF5", do: a.timeDate})
	case "View":
		m = []item{
			{text: "Zoom in\tCtrl++", do: func() { a.zoom(a.cfg.Zoom + 10) }},
			{text: "Zoom out\tCtrl+-", do: func() { a.zoom(a.cfg.Zoom - 10) }},
			{text: "Reset zoom\tCtrl+0", do: func() { a.zoom(100) }},
			sep,
			{text: "Word wrap", checked: a.cfg.Wrap, do: func() { a.cfg.Wrap = !a.cfg.Wrap; a.tab().left = 0; a.saveSettings() }},
			sep,
			{text: "Font familyâ€¦", do: a.chooseFont},
			{text: "Font sizeâ€¦", do: a.chooseFontSize},
			{text: "Appearance / app colorâ€¦", do: a.chooseTheme},
		}
	case "AI":
		m = []item{
			{text: "Autocorrect", checked: a.cfg.Autocorrect, do: a.toggleAutocorrect},
			{text: "Next-word suggestions", checked: a.cfg.Suggest, do: a.toggleSuggest},
			{text: "Use online AI model", checked: a.ai.Enabled, do: func() {
				if !a.ai.Enabled && a.ai.APIKey == "" && !strings.Contains(a.ai.BaseURL, "localhost") {
					a.openAISettings()
					return
				}
				a.ai.Enabled = !a.ai.Enabled
				a.saveAI()
			}},
			{text: "Online AI settingsâ€¦", do: a.openAISettings},
			sep,
			{text: "Forget learned words", do: func() {
				if a.predict != nil && messageBox(a.hwnd, "Forget everything Inkpad learned from your typing?", appName, 0x24) == 6 {
					a.predict.Import([]byte(`{"bigrams":{},"trigrams":{}}`))
					a.persist()
				}
			}},
		}
	}
	a.popup(m, x, y)
}

func (a *app) contextMenu(x, y int) {
	if !inside(a.area, x, y) {
		return
	}
	e := a.ed()
	p := a.hit(x, y)
	from, to, sel := e.Selection()
	if !sel || p.Before(from) || to.Before(p) {
		e.MoveTo(p, false)
	}
	var m []item
	if s, t, ok := e.WordAt(p); ok && a.spell != nil && !sel {
		word := e.Range(s, t)
		for _, alt := range a.spell.Suggestions(word, e.PrevWord(s), 6) {
			alt := alt
			m = append(m, item{text: alt, do: func() { e.Replace(s, t, alt); e.Refresh() }})
		}
		if !a.spell.Known(word) {
			m = append(m, item{text: "Add â€œ" + word + "â€ to dictionary", do: func() { a.addWord(word) }})
		}
		if len(m) > 0 {
			m = append(m, item{})
		}
	}
	a.redraw()
	a.popup(append(m, a.editItems()...), x, y)
}

func (a *app) timeDate() { a.ed().Insert(time.Now().Format("3:04 PM 1/2/2006")) }

// after refreshes everything once the user has done something.
func (a *app) after() {
	a.blink = true
	a.textChanged()
	a.redraw()
}

func (a *app) vertical(rows int, extend bool) {
	e := a.ed()
	e.Dismiss()
	var p editor.Pos
	a.withDC(func(dc uintptr) {
		row, x := a.visual(dc, e.Caret)
		if !a.keepGoal {
			a.goalX = x
		}
		switch {
		case row+rows < 0:
			p = editor.Pos{}
		case row+rows >= a.countRows(dc):
			p = e.End()
		default:
			p = a.locate(dc, row+rows, a.goalX)
		}
	})
	e.MoveTo(p, extend)
}

func (a *app) lineEdge(end, extend bool) {
	e := a.ed()
	e.Dismiss()
	var p editor.Pos
	a.withDC(func(dc uintptr) {
		l := a.layoutLine(dc, e.Caret.Line)
		n := rowOf(l.starts, e.Caret.Col)
		p = editor.Pos{Line: e.Caret.Line, Col: l.starts[n]}
		if end {
			if n+1 < len(l.starts) {
				p.Col = l.starts[n+1] - 1
			} else {
				p.Col = len(e.Lines[p.Line].R)
			}
		}
	})
	e.MoveTo(p, extend)
}

func (a *app) key(vk int) bool {
	ctrl, shift, alt := keyDown(vkControl), keyDown(vkShift), keyDown(vkMenu)
	if alt { // AltGr types characters; Alt+F4 belongs to Windows
		return false
	}
	if a.customThemeOpen {
		switch vk {
		case vkEscape:
			a.customThemeOpen = false
			a.redraw()
		case vkReturn:
			a.applyCustomTheme()
		}
		return true
	}
	e := a.ed()
	versionBefore := e.Version
	vertical := vk == vkUp || vk == vkDown || vk == vkPrior || vk == vkNext
	if vk != vkShift && vk != vkControl {
		defer func() { a.keepGoal = vertical }()
	}
	if ctrl {
		switch vk {
		case 'N', 'T':
			a.newTab()
		case 'O':
			a.openDialog()
		case 'S':
			a.save(shift)
		case 'W':
			a.closeTab(a.cur)
			return true
		case 'F':
			a.openFind(false)
		case 'H':
			a.openFind(true)
		case 'B':
			a.toggleFormat("bold")
		case 'I':
			a.toggleFormat("italic")
		case 'U':
			if shift {
				a.uppercase()
			} else {
				a.toggleFormat("underline")
			}
		case 'K':
			if shift {
				a.toggleFormat("strike")
			} else {
				a.insertLink()
			}
		case 'C', vkInsert:
			a.copy()
		case 'V':
			a.paste()
		case 'X':
			a.cut()
		case 'A':
			e.SelectAll()
		case 'Z':
			if shift {
				e.Redo()
			} else {
				e.Undo()
			}
		case 'Y':
			e.Redo()
		case 0xBB, 0x6B:
			a.zoom(a.cfg.Zoom + 10)
		case 0xBD, 0x6D:
			a.zoom(a.cfg.Zoom - 10)
		case '0', 0x60:
			a.zoom(100)
		case vkTab:
			if shift {
				a.selectTab(a.cur - 1)
			} else {
				a.selectTab(a.cur + 1)
			}
			a.after()
			return true
		}
	}
	if a.focus != 0 {
		switch vk {
		case vkEscape:
			a.closeFind()
		case vkReturn:
			if a.focus == 2 {
				a.replaceOne()
			} else {
				a.findNext(!shift)
			}
		case vkTab:
			if a.replaceOpen {
				a.focus = 3 - a.focus
			}
		case vkBack:
			if f := a.field(); len(*f) > 0 {
				if ctrl {
					*f = (*f)[:0]
				} else {
					*f = (*f)[:len(*f)-1]
				}
			}
		case vkF3:
			a.findNext(!shift)
		}
		a.after()
		return true
	}
	switch vk {
	case vkLeft, vkRight:
		p := e.Caret
		from, to, sel := e.Selection()
		switch {
		case sel && !shift && !ctrl && vk == vkLeft:
			p = from
		case sel && !shift && !ctrl:
			p = to
		case vk == vkLeft && ctrl:
			p = e.WordLeft(p)
		case vk == vkLeft:
			p = e.Left(p)
		case ctrl:
			p = e.WordRight(p)
		default:
			p = e.Right(p)
		}
		e.MoveTo(p, shift)
	case vkUp:
		a.vertical(-1, shift)
	case vkDown:
		a.vertical(1, shift)
	case vkPrior:
		a.vertical(-a.pageRows(), shift)
	case vkNext:
		a.vertical(a.pageRows(), shift)
	case vkHome:
		if ctrl {
			e.MoveTo(editor.Pos{}, shift)
		} else {
			a.lineEdge(false, shift)
		}
	case vkEnd:
		if ctrl {
			e.MoveTo(e.End(), shift)
		} else {
			a.lineEdge(true, shift)
		}
	case vkBack:
		e.Backspace(ctrl)
	case vkDelete:
		if shift {
			a.cut()
		} else {
			e.Delete(ctrl)
		}
	case vkInsert:
		if shift {
			a.paste()
		}
	case vkReturn:
		e.Enter()
	case vkTab:
		if !ctrl {
			if !a.moveTableCell(shift) && (shift || !e.Accept()) {
				e.Type('\t')
			}
		}
	case vkEscape:
		if e.Ghost() != "" {
			e.Dismiss()
		} else if a.findOpen {
			a.closeFind()
		}
	case vkF3:
		a.findNext(!shift)
	case vkF5:
		a.timeDate()
	default:
		if !ctrl {
			return false
		}
	}
	if e.Version != versionBefore && a.focus == 0 {
		a.lastTyped = time.Now()
	}
	a.message = ""
	a.after()
	a.reveal()
	return true
}

func (a *app) char(c uint16) {
	if a.customThemeOpen {
		return
	}
	if c < 32 || c == 127 {
		return // handled as key presses
	}
	if utf16.IsSurrogate(rune(c)) && c < 0xDC00 {
		a.surrogate = c
		return
	}
	r := rune(c)
	if utf16.IsSurrogate(r) {
		r = utf16.DecodeRune(rune(a.surrogate), r)
	}
	a.keepGoal = false
	a.message = ""
	if a.focus != 0 {
		f := a.field()
		*f = append(*f, r)
	} else {
		a.ed().Type(r)
		a.lastTyped = time.Now()
	}
	a.after()
	if a.focus == 0 {
		a.reveal()
	}
}

func (a *app) mouseDown(x, y int, double bool) {
	a.keepGoal = false
	if a.customThemeOpen {
		a.customThemeMouseDown(x, y)
		return
	}
	for _, b := range a.buttons {
		if inside(b.r, x, y) {
			b.do()
			a.after()
			return
		}
	}
	if y >= 0 && y < a.px(tabsH) {
		if double {
			a.toggleMaximize()
			a.redraw()
		} else {
			call(pReleaseCapture)
			call(pSendMessage, a.hwnd, wmNcLButtonDown, 2 /* HTCAPTION */, 0)
		}
		return
	}
	if inside(a.bar, x, y) {
		if inside(rect{a.bar.L, a.thumb.T, a.bar.R, a.thumb.B}, x, y) {
			a.dragging, a.dragOffset = 2, y-int(a.thumb.T)
			call(pSetCapture, a.hwnd)
		} else if y < int(a.thumb.T) {
			a.scrollTo(a.tab().top - a.pageRows())
		} else {
			a.scrollTo(a.tab().top + a.pageRows())
		}
		a.redraw()
		return
	}
	if y < int(a.area.T)-a.px(8) || y >= int(a.area.B) {
		return
	}
	a.focus = 0
	limit := time.Duration(call(pGetDoubleClickTime)) * time.Millisecond
	near := abs(x-int(a.clickPt.X)) < a.px(5) && abs(y-int(a.clickPt.Y)) < a.px(5)
	if near && time.Since(a.lastClick) < limit {
		a.clicks++
	} else {
		a.clicks = 1
	}
	a.lastClick, a.clickPt = time.Now(), point{int32(x), int32(y)}
	e := a.ed()
	e.Dismiss()
	p := a.hit(x, y)
	switch {
	case a.clicks == 2 || double && a.clicks < 3:
		if s, t, ok := e.WordAt(p); ok {
			e.MoveTo(s, false)
			e.MoveTo(t, true)
		}
	case a.clicks >= 3:
		e.MoveTo(editor.Pos{Line: p.Line}, false)
		e.MoveTo(editor.Pos{Line: p.Line, Col: len(e.Lines[p.Line].R)}, true)
	default:
		e.MoveTo(p, keyDown(vkShift))
		a.dragging = 1
		call(pSetCapture, a.hwnd)
	}
	a.after()
}

func (a *app) mouseMove(x, y int) {
	a.mouse = point{int32(x), int32(y)}
	if a.customThemeOpen {
		if a.themeDrag != 0 {
			a.updateCustomThemePointer(x, y)
		}
		a.redraw()
		return
	}
	switch a.dragging {
	case 1:
		a.ed().MoveTo(a.hit(x, y), true)
		a.reveal()
		a.redraw()
	case 2:
		track := int(a.bar.B-a.bar.T) - int(a.thumb.B-a.thumb.T)
		if track > 0 {
			a.scrollTo((y - a.dragOffset - int(a.bar.T)) * max(1, a.rows-1) / track)
			a.redraw()
		}
	default:
		if y < int(a.area.T) {
			a.redraw() // hover highlight
		}
	}
}

func (a *app) mouseUp() {
	if a.themeDrag != 0 {
		a.themeDrag = 0
		call(pReleaseCapture)
		a.redraw()
		return
	}
	if a.dragging != 0 {
		a.dragging = 0
		call(pReleaseCapture)
	}
}

func abs(n int) int { return max(n, -n) }
