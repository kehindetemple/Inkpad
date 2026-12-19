package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"inkpad/internal/editor"
)

// colours of the Inkpad theme
var (
	cTabs    = rgb(15, 17, 26)
	cChrome  = rgb(28, 32, 48)
	cPage    = rgb(23, 26, 39)
	cHover   = rgb(45, 51, 74)
	cText    = rgb(226, 230, 242)
	cDim     = rgb(140, 147, 172)
	cGhost   = rgb(112, 118, 138)
	cSelect  = rgb(55, 80, 130)
	cAccent  = rgb(52, 211, 190)
	cField   = rgb(15, 17, 26)
	cLine    = rgb(48, 54, 76)
	cThumb   = rgb(78, 86, 116)
	cPillOff = rgb(52, 56, 72)
)

type button struct {
	r     rect
	do    func()
	title string
}

type view struct {
	dpi            int
	w, h           int
	uiFont, edFont uintptr
	fontKey        string
	lineH, uiH     int
	widths         map[rune]int
	uiWidths       map[rune]int
	styledFonts    map[string]uintptr
	styledWidths   map[string]map[rune]int
	brushes        map[uintptr]uintptr
	buttons        []button
	closeButtons   []button
	area           rect // text area
	bar            rect // scrollbar track
	thumb          rect
	rows           int // total visual rows
	lastTitle      string
	mouse          point
	stats          string
	statsEd        *editor.Editor
	statsVersion   int
	tableEd        *editor.Editor
	tableVersion   int
	tableCache     []tableGrid
	wheelBitmap    uintptr
	wheelDC        uintptr
	wheelBits      uintptr
	wheelSize      int
	wheelValue     int
}

type tableGrid struct {
	lines   []int
	columns int
}

func (a *app) px(n int) int { return n * a.dpi / 96 }

func (a *app) brush(c uintptr) uintptr {
	if a.brushes == nil {
		a.brushes = map[uintptr]uintptr{}
	}
	b, ok := a.brushes[c]
	if !ok {
		b = call(pCreateSolidBrush, c)
		a.brushes[c] = b
	}
	return b
}

func newFont(height int, face string) uintptr {
	return newStyledFont(height, face, 400, false, false, false)
}

func newStyledFont(height int, face string, weight int, italic, underline, strike bool) uintptr {
	flag := func(v bool) uintptr {
		if v {
			return 1
		}
		return 0
	}
	return call(pCreateFont, uintptr(-height), 0, 0, 0, uintptr(weight), flag(italic), flag(underline), flag(strike), 1, 0, 0, 5 /* cleartype */, 0, str(face))
}

func (a *app) fonts(dc uintptr) {
	key := fmt.Sprint(a.dpi, a.cfg.Zoom, a.cfg.FontFamily, a.cfg.FontSize, a.cfg.TextColor, a.ed().Version)
	if key == a.fontKey {
		return
	}
	a.fontKey = key
	if a.uiFont != 0 {
		call(pDeleteObject, a.uiFont)
		call(pDeleteObject, a.edFont)
	}
	for _, f := range a.styledFonts {
		call(pDeleteObject, f)
	}
	a.styledFonts, a.styledWidths = map[string]uintptr{}, map[string]map[rune]int{}
	a.uiFont = newFont(a.px(14), "Segoe UI")
	a.edFont = newStyledFont(a.px(a.cfg.FontSize)*a.cfg.Zoom/100, a.cfg.FontFamily, 400, false, false, false)
	a.widths, a.uiWidths = map[rune]int{}, map[rune]int{}
	var tm textMetric
	old := call(pSelectObject, dc, a.edFont)
	call(pGetTextMetrics, dc, ptr(&tm))
	a.lineH = int(tm.Height) + a.px(4)
	maxSize := a.cfg.FontSize
	for _, line := range a.ed().Lines {
		for _, s := range line.Styles {
			if s.FontSize > maxSize {
				maxSize = s.FontSize
			}
		}
	}
	a.lineH = max(a.lineH, a.px(maxSize)*a.cfg.Zoom/100+a.px(5))
	call(pSelectObject, dc, a.uiFont)
	call(pGetTextMetrics, dc, ptr(&tm))
	a.uiH = int(tm.Height)
	call(pSelectObject, dc, old)
	for _, t := range a.tabs {
		for _, l := range t.ed.Lines {
			l.Cache = nil
		}
	}
}

// withDC runs f with a screen DC that has the editor font selected, for measuring.
func (a *app) withDC(f func(dc uintptr)) {
	dc := call(pGetDC, a.hwnd)
	a.fonts(dc)
	old := call(pSelectObject, dc, a.edFont)
	f(dc)
	call(pSelectObject, dc, old)
	call(pReleaseDC, a.hwnd, dc)
}

func measure(dc uintptr, cache map[rune]int, r rune) int {
	if w, ok := cache[r]; ok {
		return w
	}
	u := utf16.Encode([]rune{r})
	var s point
	call(pGetTextExtent, dc, ptr(&u[0]), uintptr(len(u)), ptr(&s))
	cache[r] = int(s.X)
	return int(s.X)
}

// advances returns the x offset of every rune boundary (len(r)+1 values).
func (a *app) advances(dc uintptr, r []rune) []int {
	styles := make([]editor.Style, len(r))
	return a.advancesStyled(dc, r, styles)
}

func styleKey(s editor.Style) string {
	return fmt.Sprintf("%s|%d|%t|%t|%t|%t|%t", s.FontFamily, s.FontSize, s.Bold, s.Italic, s.Underline, s.Strike, s.Subscript)
}

func (a *app) fontFor(dc uintptr, s editor.Style) (uintptr, string) {
	if s.FontFamily == "" && s.FontSize == 0 && !s.Bold && !s.Italic && !s.Underline && !s.Strike && !s.Subscript {
		return a.edFont, ""
	}
	family, size := s.FontFamily, s.FontSize
	if family == "" {
		family = a.cfg.FontFamily
	}
	if size <= 0 {
		size = a.cfg.FontSize
	}
	key := styleKey(s)
	if f := a.styledFonts[key]; f != 0 {
		return f, key
	}
	weight := 400
	if s.Bold {
		weight = 700
	}
	height := a.px(size) * a.cfg.Zoom / 100
	if s.Subscript {
		height = max(1, height*7/10)
	}
	f := newStyledFont(height, family, weight, s.Italic, s.Underline, s.Strike)
	a.styledFonts[key] = f
	return f, key
}

func (a *app) advancesStyled(dc uintptr, r []rune, styles []editor.Style) []int {
	x := make([]int, len(r)+1)
	for i, c := range r {
		style := editor.Style{}
		if i < len(styles) {
			style = styles[i]
		}
		font, key := a.fontFor(dc, style)
		old := call(pSelectObject, dc, font)
		cache := a.widths
		if key != "" {
			cache = a.styledWidths[key]
			if cache == nil {
				cache = map[rune]int{}
				a.styledWidths[key] = cache
			}
		}
		if c == '\t' {
			space := max(measure(dc, cache, ' '), 1)
			stop := space * 4
			x[i+1] = (x[i]/stop + 1) * stop
		} else {
			x[i+1] = x[i] + measure(dc, cache, c)
		}
		call(pSelectObject, dc, old)
	}
	return x
}

// wrap returns the start column of every visual row.
func wrap(r []rune, x []int, width int) []int {
	starts := []int{0}
	if width <= 0 {
		return starts
	}
	from, space := 0, -1
	for i := 0; i < len(r); i++ {
		if x[i+1]-x[from] > width && i > from && !unicode.IsSpace(r[i]) {
			if space > from {
				from = space
			} else {
				from = i
			}
			starts = append(starts, from)
			i = from - 1
			continue
		}
		if unicode.IsSpace(r[i]) {
			space = i + 1
		}
	}
	return starts
}

type layout struct {
	width  int
	x      []int
	starts []int
}

func (a *app) wrapWidth() int {
	if !a.cfg.Wrap {
		return 0
	}
	return int(a.area.R-a.area.L) - a.px(4)
}

func (a *app) layoutLine(dc uintptr, i int) *layout {
	l := a.ed().Lines[i]
	w := a.wrapWidth()
	if a.isTableLine(i) {
		w = 0 // keep table cells on one visual row
	}
	if c, ok := l.Cache.(*layout); ok && c.width == w {
		return c
	}
	x := a.advancesStyled(dc, l.R, l.Styles)
	c := &layout{w, x, wrap(l.R, x, w)}
	l.Cache = c
	return c
}

func (a *app) tableGrids() []tableGrid {
	e := a.ed()
	if a.tableEd == e && a.tableVersion == e.Version {
		return a.tableCache
	}
	a.tableEd, a.tableVersion = e, e.Version
	a.tableCache = nil
	for i := 0; i < len(e.Lines); {
		columns := strings.Count(string(e.Lines[i].R), "\t") + 1
		if columns < 2 {
			i++
			continue
		}
		rows := []int{i}
		for next := i + 2; next < len(e.Lines); next += 2 {
			if len(e.Lines[next-1].R) != 0 || strings.Count(string(e.Lines[next].R), "\t") != columns-1 {
				break
			}
			rows = append(rows, next)
		}
		if len(rows) >= 2 {
			a.tableCache = append(a.tableCache, tableGrid{lines: rows, columns: columns})
			i = rows[len(rows)-1] + 1
		} else {
			i++
		}
	}
	return a.tableCache
}

func (a *app) isTableLine(line int) bool {
	for _, table := range a.tableGrids() {
		for _, row := range table.lines {
			if row == line {
				return true
			}
		}
	}
	return false
}

// shown is the layout of a line including the grey suggestion, if it is on it.
func (a *app) shown(dc uintptr, i int) (*layout, []rune, int) {
	e := a.ed()
	if g := e.Ghost(); g != "" && i == e.Caret.Line {
		r := e.Lines[i].R
		all := append(append(append([]rune{}, r[:e.Caret.Col]...), []rune(g)...), r[e.Caret.Col:]...)
		styles := append([]editor.Style{}, e.Lines[i].Styles[:e.Caret.Col]...)
		for range []rune(g) {
			styles = append(styles, e.TypingStyle)
		}
		styles = append(styles, e.Lines[i].Styles[e.Caret.Col:]...)
		x := a.advancesStyled(dc, all, styles)
		return &layout{a.wrapWidth(), x, wrap(all, x, a.wrapWidth())}, all, len([]rune(g))
	}
	return a.layoutLine(dc, i), e.Lines[i].R, 0
}

func rowOf(starts []int, col int) int {
	n := len(starts) - 1
	for n > 0 && starts[n] > col {
		n--
	}
	return n
}

// visual returns the visual row and x offset of a position.
func (a *app) visual(dc uintptr, p editor.Pos) (int, int) {
	row := 0
	for i := 0; i < p.Line; i++ {
		l, _, _ := a.shown(dc, i)
		row += len(l.starts)
	}
	l, _, _ := a.shown(dc, p.Line)
	n := rowOf(l.starts, p.Col)
	return row + n, l.x[p.Col] - l.x[l.starts[n]]
}

// locate finds the position nearest to x on a visual row.
func (a *app) locate(dc uintptr, row, x int) editor.Pos {
	e := a.ed()
	row = max(row, 0)
	for i := range e.Lines {
		l, _, _ := a.shown(dc, i)
		if row < len(l.starts) || i == len(e.Lines)-1 {
			row = min(row, len(l.starts)-1)
			from, to := l.starts[row], len(l.x)-1
			if row+1 < len(l.starts) {
				to = l.starts[row+1] - 1
			}
			col := from
			for col < to && l.x[col+1]-l.x[from]-(l.x[col+1]-l.x[col])/2 <= x {
				col++
			}
			return editor.Pos{Line: i, Col: min(col, len(e.Lines[i].R))}
		}
		row -= len(l.starts)
	}
	return e.End()
}

func (a *app) hit(x, y int) (p editor.Pos) {
	a.withDC(func(dc uintptr) {
		row := a.tab().top + (y-int(a.area.T))/a.lineH
		if y < int(a.area.T) {
			row = a.tab().top - 1
		}
		p = a.locate(dc, row, x-int(a.area.L)+a.tab().left)
		if y >= int(a.area.T) && y < int(a.area.B) {
			for _, table := range a.tableGrids() {
				for _, line := range table.lines {
					visualRow, _ := a.visual(dc, editor.Pos{Line: line})
					if row >= visualRow && row < visualRow+2 {
						p = a.locate(dc, visualRow, x-int(a.area.L)+a.tab().left)
						p.Line = line
						return
					}
				}
			}
		}
	})
	return
}

func (a *app) pageRows() int { return max(1, int(a.area.B-a.area.T)/max(a.lineH, 1)) }

func (a *app) scrollTo(row int) {
	a.tab().top = max(0, min(row, a.rows-1))
}

// reveal scrolls so that the caret is visible.
func (a *app) reveal() {
	a.geometry()
	a.withDC(func(dc uintptr) {
		t := a.tab()
		row, x := a.visual(dc, t.ed.Caret)
		n := a.pageRows()
		if row < t.top {
			t.top = row
		}
		if row >= t.top+n {
			t.top = row - n + 1
		}
		width := int(a.area.R - a.area.L)
		if a.cfg.Wrap {
			t.left = 0
		} else if x < t.left {
			t.left = max(0, x-width/4)
		} else if x > t.left+width-a.px(20) {
			t.left = x - width*3/4
		}
		a.rows = a.countRows(dc)
	})
}

func (a *app) countRows(dc uintptr) (n int) {
	for i := range a.ed().Lines {
		if _, ok := parseImageReference(string(a.ed().Lines[i].R)); ok {
			n += 12
			continue
		}
		l, _, _ := a.shown(dc, i)
		n += len(l.starts)
	}
	return
}

const tabsH, menuH, findH, statusH = 40, 34, 40, 26

func (a *app) geometry() {
	var r rect
	call(pGetClientRect, a.hwnd, ptr(&r))
	a.w, a.h = int(r.R), int(r.B)
	top := a.px(tabsH + menuH + toolbarH)
	if a.findOpen {
		top += a.px(findH)
		if a.replaceOpen {
			top += a.px(findH)
		}
	}
	bottom := a.h - a.px(statusH)
	a.area = rect{int32(a.px(14)), int32(top + a.px(8)), int32(a.w - a.px(18)), int32(max(bottom, top+a.px(8)))}
	a.bar = rect{int32(a.w - a.px(14)), int32(top), int32(a.w), int32(max(bottom, top))}
}

func (a *app) redraw() { call(pInvalidateRect, a.hwnd, 0, 0) }

func (a *app) fill(dc uintptr, x, y, w, h int, c uintptr) {
	r := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	call(pFillRect, dc, ptr(&r), a.brush(c))
}

func (a *app) roundFill(dc uintptr, x, y, w, h, radius int, c uintptr) {
	if w <= 0 || h <= 0 {
		return
	}
	diameter := min(2*radius, min(w, h))
	rgn := call(pCreateRoundRectRgn, uintptr(x), uintptr(y), uintptr(x+w+1), uintptr(y+h+1), uintptr(diameter), uintptr(diameter))
	if rgn == 0 {
		a.fill(dc, x, y, w, h, c)
		return
	}
	call(pFillRgn, dc, rgn, a.brush(c))
	call(pDeleteObject, rgn)
}

// text draws r with exact per-rune positions so the caret always lines up.
func (a *app) text(dc uintptr, x, y int, r []rune, off []int, color uintptr, clip *rect) {
	if len(r) == 0 {
		return
	}
	var u []uint16
	var dx []int32
	for i, c := range r {
		w := int32(off[i+1] - off[i])
		if c == '\t' {
			c = ' '
		}
		n := utf16.Encode([]rune{c})
		u = append(u, n...)
		dx = append(dx, w)
		if len(n) == 2 {
			dx = append(dx, 0)
		}
	}
	call(pSetTextColor, dc, color)
	call(pExtTextOut, dc, uintptr(x), uintptr(y), etoClipped, ptr(clip), ptr(&u[0]), uintptr(len(u)), ptr(&dx[0]))
}

func (a *app) uiAdvances(dc uintptr, r []rune) []int {
	x := make([]int, len(r)+1)
	for i, c := range r {
		x[i+1] = x[i] + measure(dc, a.uiWidths, c)
	}
	return x
}

func (a *app) uiWidth(dc uintptr, s string) int {
	x := a.uiAdvances(dc, []rune(s))
	return x[len(x)-1]
}

func (a *app) label(dc uintptr, x, y, h int, s string, color uintptr) int {
	r := []rune(s)
	off := a.uiAdvances(dc, r)
	clip := rect{0, int32(y), int32(a.w), int32(y + h)}
	a.text(dc, x, y+(h-a.uiH)/2, r, off, color, &clip)
	return off[len(r)]
}

func inside(r rect, x, y int) bool {
	return x >= int(r.L) && x < int(r.R) && y >= int(r.T) && y < int(r.B)
}

// btn draws a clickable label and returns its width.
func (a *app) btn(dc uintptr, x, y, h int, s string, bg, fg uintptr, do func()) int {
	w := a.uiWidth(dc, s) + a.px(22)
	r := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	if inside(r, int(a.mouse.X), int(a.mouse.Y)) && bg == cChrome {
		bg = cHover
	}
	a.roundFill(dc, x, y, w, h, a.px(5), bg)
	a.label(dc, x+a.px(11), y, h, s, fg)
	a.buttons = append(a.buttons, button{r: r, do: do, title: s})
	return w
}

const toolbarH = 40

type palette struct {
	tabs, chrome, page, hover, text, dim, ghost, selectText, accent, field, line, thumb, pill uintptr
}

var palettes = []palette{
	{rgb(243, 243, 243), rgb(255, 255, 255), rgb(255, 255, 255), rgb(243, 243, 243), rgb(30, 30, 30), rgb(96, 96, 96), rgb(128, 128, 128), rgb(204, 232, 255), rgb(0, 120, 212), rgb(255, 255, 255), rgb(229, 229, 229), rgb(160, 160, 160), rgb(243, 243, 243)},
	{rgb(24, 24, 27), rgb(32, 32, 35), rgb(30, 30, 32), rgb(48, 48, 52), rgb(220, 221, 222), rgb(166, 166, 166), rgb(108, 108, 112), rgb(62, 61, 74), rgb(127, 109, 242), rgb(24, 24, 27), rgb(53, 53, 57), rgb(86, 86, 92), rgb(48, 48, 52)},
	{rgb(19, 39, 48), rgb(24, 55, 65), rgb(16, 42, 50), rgb(38, 78, 88), rgb(224, 246, 244), rgb(149, 190, 190), rgb(111, 153, 153), rgb(43, 93, 96), rgb(79, 208, 187), rgb(13, 35, 43), rgb(45, 79, 87), rgb(72, 120, 128), rgb(42, 69, 77)},
	{rgb(51, 35, 47), rgb(69, 43, 58), rgb(46, 30, 42), rgb(94, 57, 74), rgb(250, 232, 241), rgb(192, 151, 173), rgb(150, 114, 135), rgb(113, 61, 85), rgb(239, 137, 177), rgb(42, 27, 38), rgb(91, 57, 73), rgb(136, 82, 109), rgb(88, 54, 71)},
}

func (a *app) applyTheme(index int) {
	if index == 4 {
		base := palettes[1]
		accent := colorValue(a.cfg.CustomColor)
		if a.cfg.CustomColor == "" {
			accent = rgb(96, 165, 250)
		}
		cTabs = mixColor(base.tabs, accent, 0.07)
		cChrome = mixColor(base.chrome, accent, 0.06)
		cPage = mixColor(base.page, accent, 0.04)
		cHover = mixColor(base.hover, accent, 0.15)
		cText, cDim, cGhost = base.text, base.dim, base.ghost
		cSelect = mixColor(base.selectText, accent, 0.45)
		cAccent = accent
		cField = mixColor(base.field, accent, 0.06)
		cLine = mixColor(base.line, accent, 0.15)
		cThumb = mixColor(base.thumb, accent, 0.18)
		cPillOff = mixColor(base.pill, accent, 0.12)
		return
	}
	p := palettes[max(0, min(index, len(palettes)-1))]
	cTabs, cChrome, cPage, cHover = p.tabs, p.chrome, p.page, p.hover
	cText, cDim, cGhost, cSelect, cAccent = p.text, p.dim, p.ghost, p.selectText, p.accent
	cField, cLine, cThumb, cPillOff = p.field, p.line, p.thumb, p.pill
}

func (a *app) docColor() uintptr {
	return colorValue(a.cfg.TextColor)
}

func colorValue(value string) uintptr {
	s := strings.TrimPrefix(value, "#")
	if len(s) == 6 {
		if v, err := strconv.ParseUint(s, 16, 32); err == nil {
			return rgb(int(v>>16), int(v>>8&0xff), int(v&0xff))
		}
	}
	return cText
}

func (a *app) toolbarButton(dc uintptr, x, y, w, h int, label, title string, active bool, action func()) {
	r := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	bg := cChrome
	if active {
		bg = cHover
	}
	if inside(r, int(a.mouse.X), int(a.mouse.Y)) {
		bg = cHover
	}
	a.roundFill(dc, x, y, w, h, a.px(5), bg)
	if active {
		a.fill(dc, x+a.px(6), y+h-a.px(2), w-a.px(12), a.px(2), cAccent)
	}
	lw := a.uiWidth(dc, label)
	a.label(dc, x+max(0, (w-lw)/2), y, h, label, cText)
	a.buttons = append(a.buttons, button{r: r, do: action, title: title})
}

func (a *app) drawToolbar(dc uintptr) {
	y, h := a.px(tabsH+menuH), a.px(toolbarH)
	a.fill(dc, 0, y, a.w, h, cChrome)
	a.fill(dc, 0, y+h-1, a.w, 1, cLine)
	groupWidth := a.px(766)
	x := a.px(12)
	if a.w > groupWidth+a.px(24) {
		x = (a.w - groupWidth) / 2
	}
	cy, bh := y+a.px(7), h-a.px(14)
	limit := a.w - a.px(8)
	button := func(width int, label, title string, active bool, action func()) {
		w := a.px(width)
		if x+w <= limit {
			a.toolbarButton(dc, x, cy, w, bh, label, title, active, action)
			x += w + a.px(2)
		}
	}
	sep := func() {
		x += a.px(4)
		if x < limit {
			a.fill(dc, x, cy+a.px(3), a.px(1), bh-a.px(6), cLine)
		}
		x += a.px(7)
	}
	button(106, a.effectiveFontFamily()+" â–¾", "Font family", false, a.chooseFont)
	button(52, strconv.Itoa(a.effectiveFontSize())+" â–¾", "Font size", false, a.chooseFontSize)
	sep()
	button(48, "H1 â–¾", "Heading style", false, a.chooseHeading)
	button(34, "â‰¡", "Bulleted list", false, func() { a.insertList(false) })
	button(34, "1.", "Numbered list", false, func() { a.insertList(true) })
	sep()
	style := a.effectiveStyle()
	button(32, "B", "Bold", style.Bold, func() { a.toggleFormat("bold") })
	button(32, "I", "Italic", style.Italic, func() { a.toggleFormat("italic") })
	button(32, "U", "Underline", style.Underline, func() { a.toggleFormat("underline") })
	button(32, "S", "Strikethrough", style.Strike, func() { a.toggleFormat("strike") })
	sep()
	button(36, "â†—", "Insert link", false, a.insertLink)
	button(36, "â–¦", "Insert table", false, a.chooseTable)
	button(36, "IMG", "Insert and resize image", false, a.insertImage)
	button(48, "A â–¾", "Font color", false, a.chooseColor)
	button(38, "xâ‚‚", "Subscript", style.Subscript, func() { a.toggleFormat("subscript") })
	button(38, "AA", "Uppercase", false, a.uppercase)
	button(40, "ðŸŽ™", "Speech to text", false, a.startVoiceTyping)
	sep()
	if x+a.px(70) <= limit {
		a.toolbarThemeButton(dc, x, cy, bh)
	}
}

func (a *app) toolbarThemeButton(dc uintptr, x, y, h int) {
	w := a.px(70)
	r := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	bg := cChrome
	if inside(r, int(a.mouse.X), int(a.mouse.Y)) {
		bg = cHover
	}
	a.roundFill(dc, x, y, w, h, a.px(6), bg)
	a.label(dc, x+a.px(8), y, h, "â—", cAccent)
	a.label(dc, x+a.px(24), y, h, "Theme", cText)
	a.buttons = append(a.buttons, button{r: r, do: a.chooseTheme, title: "Choose app theme"})
}

func (a *app) drawTabs(dc uintptr) {
	h := a.px(tabsH)
	a.fill(dc, 0, 0, a.w, h, cTabs)
	iconSize := a.px(18)
	iconX := a.px(12)
	iconY := (h - iconSize) / 2
	if a.icon != 0 {
		call(pDrawIconEx, dc, uintptr(iconX), uintptr(iconY), a.icon, uintptr(iconSize), uintptr(iconSize), 0, 0, 3)
	}
	nameX := iconX + iconSize + a.px(7)
	nameWidth := a.label(dc, nameX, 0, h, appName, cText)
	startX := nameX + nameWidth + a.px(16)
	controlW := a.px(46)
	controlX := a.w - 3*controlW
	room := max(0, controlX-startX-a.px(44))
	w := min(a.px(190), max(a.px(64), room/max(1, len(a.tabs))))
	first := 0
	if fit := max(1, room/w); a.cur >= fit {
		first = a.cur - fit + 1
	}
	x := startX
	for i := first; i < len(a.tabs) && x+w <= controlX-a.px(38); i++ {
		t := a.tabs[i]
		bg, fg := cTabs, cDim
		if i == a.cur {
			bg, fg = cChrome, cText
		}
		y := a.px(4)
		tabH := h - a.px(4)
		a.roundFill(dc, x, y, w-a.px(3), tabH, a.px(7), bg)
		name := t.name()
		if t.ed.Modified() {
			name = "â€¢ " + name
		}
		r := []rune(name)
		off := a.uiAdvances(dc, r)
		clip := rect{int32(x), int32(y), int32(x + w - a.px(32)), int32(h)}
		a.text(dc, x+a.px(10), y+(tabH-a.uiH)/2, r, off, fg, &clip)
		i := i
		cx := x + w - a.px(30)
		a.label(dc, cx+a.px(8), y, tabH, "Ã—", fg)
		a.closeButtons = append(a.closeButtons, button{r: rect{int32(x), 0, int32(x + w), int32(h)}, do: func() { a.closeTab(i) }, title: "Close tab"})
		a.buttons = append(a.buttons,
			button{r: rect{int32(cx), int32(y), int32(cx + a.px(24)), int32(h)}, do: func() { a.closeTab(i) }, title: "Close tab"},
			button{r: rect{int32(x), int32(y), int32(cx), int32(h)}, do: func() { a.selectTab(i) }, title: "Switch to " + t.name()})
		x += w
	}
	if x+a.px(32) < controlX {
		a.btn(dc, x+a.px(2), a.px(8), h-a.px(16), "+", cTabs, cText, a.newTab)
	}
	a.drawWindowButtons(dc, controlX, controlW, h)
	a.fill(dc, 0, h-a.px(1), a.w, a.px(1), cLine)
}

func (a *app) drawWindowButtons(dc uintptr, x, w, h int) {
	items := []struct {
		name, glyph string
		do          func()
	}{
		{"Minimize", "âˆ’", a.minimizeWindow},
		{"Maximize", "â–¡", a.toggleMaximize},
		{"Close", "Ã—", a.closeWindow},
	}
	if call(pIsZoomed, a.hwnd) != 0 {
		items[1].name, items[1].glyph = "Restore", "â"
	}
	for i, item := range items {
		left := x + i*w
		r := rect{int32(left), 0, int32(left + w), int32(h)}
		bg := cTabs
		fg := cText
		if inside(r, int(a.mouse.X), int(a.mouse.Y)) {
			bg = cHover
			if item.name == "Close" {
				bg, fg = rgb(196, 43, 28), rgb(255, 255, 255)
			}
			a.roundFill(dc, left+a.px(5), a.px(5), w-a.px(10), h-a.px(10), a.px(6), bg)
		}
		glyphWidth := a.uiWidth(dc, item.glyph)
		a.label(dc, left+(w-glyphWidth)/2, 0, h, item.glyph, fg)
		a.buttons = append(a.buttons, button{r: r, do: item.do, title: item.name + " window"})
	}
}

func (a *app) drawMenu(dc uintptr) {
	y, h := a.px(tabsH), a.px(menuH)
	a.fill(dc, 0, y, a.w, h, cChrome)
	x := a.px(8)
	for _, name := range []string{"File", "Edit", "View", "AI"} {
		name, at := name, x
		x += a.btn(dc, x, y+a.px(5), h-a.px(10), name, cChrome, cText, func() { a.showMenu(name, at, y+h-a.px(4)) })
	}
	right := a.w - a.px(8)
	pill := func(name string, on bool, do func()) {
		s, bg, fg := name+"  off", cPillOff, cDim
		if on {
			s, bg, fg = name+"  on", cAccent, cTabs
		}
		w := a.uiWidth(dc, s) + a.px(22)
		if right-w < x+a.px(8) {
			return
		}
		right -= w
		a.btn(dc, right, y+a.px(7), h-a.px(14), s, bg, fg, do)
		right -= a.px(8)
	}
	pill("Suggestions", a.cfg.Suggest, a.toggleSuggest)
	pill("Autocorrect", a.cfg.Autocorrect, a.toggleAutocorrect)
	a.fill(dc, 0, y+h-1, a.w, 1, cLine)
}

func (a *app) drawFind(dc uintptr) {
	if !a.findOpen {
		return
	}
	y, h := a.px(tabsH+menuH+toolbarH), a.px(findH)
	row := func(y, field int, name string, value []rune) int {
		a.fill(dc, 0, y, a.w, h, cChrome)
		a.label(dc, a.px(14), y, h, name, cDim)
		x, w := a.px(80), max(a.px(100), min(a.px(300), a.w-a.px(420)))
		edge := cLine
		if a.focus == field {
			edge = cAccent
		}
		a.roundFill(dc, x-1, y+a.px(7)-1, w+2, h-a.px(14)+2, a.px(6), edge)
		a.roundFill(dc, x, y+a.px(7), w, h-a.px(14), a.px(5), cField)
		off := a.uiAdvances(dc, value)
		shift := max(0, off[len(value)]-(w-a.px(18)))
		clip := rect{int32(x + 2), int32(y), int32(x + w - 2), int32(y + h)}
		a.text(dc, x+a.px(8)-shift, y+(h-a.uiH)/2, value, off, cText, &clip)
		if a.focus == field && a.focused {
			a.fill(dc, x+a.px(8)-shift+off[len(value)], y+a.px(12), a.px(1)+1, h-a.px(24), cText)
		}
		a.buttons = append(a.buttons, button{r: rect{int32(x), int32(y), int32(x + w), int32(y + h)}, do: func() { a.focus = field }, title: name})
		return x + w + a.px(10)
	}
	x := row(y, 1, "Find", a.find)
	x += a.btn(dc, x, y+a.px(7), h-a.px(14), "Previous", cChrome, cText, func() { a.findNext(false) })
	x += a.btn(dc, x, y+a.px(7), h-a.px(14), "Next", cChrome, cText, func() { a.findNext(true) })
	a.btn(dc, x, y+a.px(7), h-a.px(14), "Ã—", cChrome, cText, a.closeFind)
	if a.replaceOpen {
		y += h
		x = row(y, 2, "Replace", a.repl)
		x += a.btn(dc, x, y+a.px(7), h-a.px(14), "Replace", cChrome, cText, a.replaceOne)
		a.btn(dc, x, y+a.px(7), h-a.px(14), "Replace all", cChrome, cText, a.replaceAll)
	}
}

func (a *app) drawText(dc uintptr) {
	t, e := a.tab(), a.ed()
	a.rows = a.countRows(dc)
	t.top = max(0, min(t.top, a.rows-1))
	clip := rect{a.area.L - 2, a.area.T, a.area.R + int32(a.px(4)), a.area.B}
	call(pIntersectClipRect, dc, uintptr(clip.L), uintptr(clip.T), uintptr(clip.R), uintptr(clip.B))
	defer call(pSelectClipRgn, dc, 0)
	selA, selB, sel := e.Selection()
	fixA, fixB, _, fixed := e.LastFix()
	row := 0
	for i := range e.Lines {
		if ref, ok := parseImageReference(string(e.Lines[i].R)); ok {
			y := int(a.area.T) + (row-t.top)*a.lineH
			if row >= t.top && y < int(a.area.B) {
				a.drawImage(dc, int(a.area.L)-t.left, y, a.px(ref.width), ref.path)
			}
			row += 12
			continue
		}
		l, r, gl := a.shown(dc, i)
		if row+len(l.starts) <= t.top {
			row += len(l.starts)
			continue
		}
		for n, from := range l.starts {
			y := int(a.area.T) + (row+n-t.top)*a.lineH
			if row+n < t.top || y >= int(a.area.B) {
				continue
			}
			to := len(r)
			if n+1 < len(l.starts) {
				to = l.starts[n+1]
			}
			x0 := int(a.area.L) - t.left
			at := func(col int) int { return x0 + l.x[col] - l.x[from] }
			mark := func(p, q editor.Pos, f func(x1, x2 int)) {
				if i < p.Line || i > q.Line {
					return
				}
				s, end := from, to
				if i == p.Line {
					s = max(s, p.Col)
				}
				if i == q.Line {
					end = min(end, q.Col)
				}
				extra := 0
				if i < q.Line && n == len(l.starts)-1 && end == to {
					extra = a.px(7) // show the selected line break
				}
				if s < end || s == end && extra > 0 {
					f(at(s), at(end)+extra)
				}
			}
			if sel {
				mark(selA, selB, func(x1, x2 int) { a.fill(dc, x1, y, x2-x1, a.lineH, cSelect) })
			}
			if fixed {
				mark(fixA, fixB, func(x1, x2 int) { a.fill(dc, x1, y+a.lineH-a.px(2), x2-x1, a.px(2), cAccent) })
			}
			draw := func(s, end int, color uintptr) {
				s, end = max(s, from), min(end, to)
				styleAt := func(col int) editor.Style {
					if gl > 0 && col >= e.Caret.Col && col < e.Caret.Col+gl {
						return e.TypingStyle
					}
					original := col
					if gl > 0 && col >= e.Caret.Col+gl {
						original -= gl
					}
					if original >= 0 && original < len(e.Lines[i].Styles) {
						return e.Lines[i].Styles[original]
					}
					return editor.Style{}
				}
				for start := s; start < end; {
					style := styleAt(start)
					stop := start + 1
					for stop < end && styleAt(stop) == style {
						stop++
					}
					font, _ := a.fontFor(dc, style)
					old := call(pSelectObject, dc, font)
					textColor := color
					if color != cGhost && style.Color != "" {
						textColor = colorValue(style.Color)
					}
					yOffset := a.px(2)
					if style.Subscript {
						yOffset += a.lineH / 5
					}
					a.text(dc, at(start), y+yOffset, r[start:stop], l.x[start:stop+1], textColor, &clip)
					call(pSelectObject, dc, old)
					start = stop
				}
			}
			if gl > 0 {
				c := e.Caret.Col
				draw(from, c, a.docColor())
				draw(c, c+gl, cGhost)
				draw(c+gl, to, a.docColor())
			} else {
				draw(from, to, a.docColor())
			}
		}
		row += len(l.starts)
		if int(a.area.T)+(row-t.top)*a.lineH >= int(a.area.B) {
			break
		}
	}
	a.drawTableGrids(dc)
	if a.focused && a.focus == 0 && a.blink {
		crow, cx := a.visual(dc, e.Caret)
		if crow >= t.top {
			a.roundFill(dc, int(a.area.L)-t.left+cx, int(a.area.T)+(crow-t.top)*a.lineH+a.px(1), max(3, a.px(3)), a.lineH-a.px(2), a.px(2), cAccent)
		}
	}
}

func (a *app) drawTableGrids(dc uintptr) {
	e := a.ed()
	thickness := max(1, a.px(1))
	for _, table := range a.tableGrids() {
		bounds := make([]int, table.columns+1)
		for _, lineIndex := range table.lines {
			line := e.Lines[lineIndex].R
			layout := a.layoutLine(dc, lineIndex)
			column := 1
			for i, r := range line {
				if r == '\t' && column < table.columns {
					bounds[column] = max(bounds[column], layout.x[i+1])
					column++
				}
			}
			bounds[table.columns] = max(bounds[table.columns], layout.x[len(line)])
		}
		for col := 1; col <= table.columns; col++ {
			if bounds[col] <= bounds[col-1] {
				bounds[col] = bounds[col-1] + a.px(24)
			}
		}
		visualRow, _ := a.visual(dc, editor.Pos{Line: table.lines[0]})
		top := int(a.area.T) + (visualRow-a.tab().top)*a.lineH
		bottom := top + len(table.lines)*2*a.lineH
		left := int(a.area.L) - a.tab().left
		right := left + bounds[table.columns]
		if bottom < int(a.area.T) || top > int(a.area.B) || right <= left {
			continue
		}
		for row := 0; row <= len(table.lines); row++ {
			y := top + row*2*a.lineH
			if y >= int(a.area.T)-thickness && y <= int(a.area.B) {
				a.fill(dc, left, y, right-left+thickness, thickness, cLine)
			}
		}
		for _, boundary := range bounds {
			x := left + boundary
			a.fill(dc, x, top, thickness, bottom-top+thickness, cLine)
		}
	}
}

func (a *app) drawScrollbar(dc uintptr) {
	a.thumb = rect{}
	track := int(a.bar.B - a.bar.T)
	page := a.pageRows()
	total := a.rows + page - 1
	if a.rows <= 1 || a.rows <= page && a.tab().top == 0 || track <= 0 {
		return
	}
	h := max(a.px(30), track*page/total)
	y := int(a.bar.T) + (track-h)*a.tab().top/max(1, a.rows-1)
	a.thumb = rect{a.bar.L + int32(a.px(3)), int32(y), a.bar.R - int32(a.px(3)), int32(y + h)}
	a.fill(dc, int(a.thumb.L), y, int(a.thumb.R-a.thumb.L), h, cThumb)
}

func (a *app) counts() string {
	e := a.ed()
	if a.statsEd != e || a.statsVersion != e.Version {
		chars, words := len(e.Lines)-1, 0
		for _, l := range e.Lines {
			chars += len(l.R)
			words += len(strings.Fields(string(l.R)))
		}
		a.stats = strconv.Itoa(chars) + " characters   |   " + strconv.Itoa(words) + " words"
		a.statsEd, a.statsVersion = e, e.Version
	}
	return a.stats
}

func (a *app) drawStatus(dc uintptr) {
	h := a.px(statusH)
	y := a.h - h
	a.fill(dc, 0, y, a.w, h, cChrome)
	a.fill(dc, 0, y, a.w, 1, cLine)
	e, t := a.ed(), a.tab()
	left := fmt.Sprintf("Ln %d, Col %d", e.Caret.Line+1, e.Caret.Col+1)
	note := a.message
	if _, _, orig, ok := e.LastFix(); ok {
		note = "Corrected â€œ" + orig + "â€ (Backspace to undo)"
	}
	if note == "" && a.focus == 0 && a.focused && !a.lastTyped.IsZero() && time.Since(a.lastTyped) < 1100*time.Millisecond {
		note = "Typingâ€¦"
	}
	if note == "" && a.spell == nil {
		note = "Loading dictionaryâ€¦"
	}
	if note == "" && e.Ghost() != "" {
		note = "Tab to accept"
		if e.GhostFromAI() {
			note += " (online AI)"
		}
	}
	eol := "Unix (LF)"
	if t.format.CRLF {
		eol = "Windows (CRLF)"
	}
	right := fmt.Sprintf("%d%%   |   %s   |   %s", a.cfg.Zoom, eol, t.format.Encoding)
	end := a.px(14) + a.label(dc, a.px(14), y, h, left, cDim)
	rx := a.w - a.uiWidth(dc, right) - a.px(14)
	if rx > end+a.px(20) {
		a.label(dc, rx, y, h, right, cDim)
	} else {
		rx = a.w
	}
	if note != "" {
		r := []rune(note)
		clip := rect{int32(end + a.px(24)), int32(y), int32(rx - a.px(16)), int32(a.h)}
		if clip.R > clip.L {
			a.text(dc, int(clip.L), y+(h-a.uiH)/2, r, a.uiAdvances(dc, r), cAccent, &clip)
		}
	}
}

func (a *app) paint() {
	var ps paintStruct
	screen := call(pBeginPaint, a.hwnd, ptr(&ps))
	defer call(pEndPaint, a.hwnd, ptr(&ps))
	a.fonts(screen)
	a.geometry()
	if a.w <= 0 || a.h <= 0 {
		return
	}
	dc := call(pCreateCompatibleDC, screen)
	bmp := call(pCreateCompatibleBmp, screen, uintptr(a.w), uintptr(a.h))
	oldBmp := call(pSelectObject, dc, bmp)
	call(pSetBkMode, dc, 1)
	a.buttons, a.closeButtons = a.buttons[:0], a.closeButtons[:0]
	a.fill(dc, 0, 0, a.w, a.h, cPage)
	oldFont := call(pSelectObject, dc, a.edFont)
	a.drawText(dc)
	call(pSelectObject, dc, a.uiFont)
	a.drawTabs(dc)
	a.drawMenu(dc)
	a.drawToolbar(dc)
	a.drawFind(dc)
	a.drawScrollbar(dc)
	a.drawStatus(dc)
	if a.customThemeOpen {
		a.drawCustomTheme(dc)
	}
	call(pBitBlt, screen, 0, 0, uintptr(a.w), uintptr(a.h), dc, 0, 0, 0x00CC0020)
	call(pSelectObject, dc, oldFont)
	call(pSelectObject, dc, oldBmp)
	call(pDeleteObject, bmp)
	call(pDeleteDC, dc)
}
