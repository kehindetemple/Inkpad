// Package editor holds the document model and typing behaviour (autocorrect,
// grey suggestions, undo). It has no Windows code, so it is testable anywhere.
package editor

import (
	"strings"
	"unicode"
)

// Pos is a position in the document, counted in runes.
type Pos struct{ Line, Col int }

// Style describes rich formatting applied to a span of text. Empty family,
// size and color values inherit the document's current defaults.
type Style struct {
	Bold, Italic, Underline, Strike bool
	Subscript                       bool
	FontFamily                      string
	FontSize                        int
	Color                           string
}

// Before reports whether p comes before q.
func (p Pos) Before(q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col }

// Line is one line of text. A changed line is replaced by a new Line, so the
// view may cache layout data on it.
type Line struct {
	R      []rune
	Styles []Style // one style for each rune in R
	Cache  any
}

// Speller fixes finished words.
type Speller interface {
	Correct(word, prev string, sentenceStart bool) (string, bool)
	Known(word string) bool
}

// Predictor suggests and learns words.
type Predictor interface {
	Next(before []string) string
	Complete(before []string, partial string) string
	Learn(before []string, word string)
}

type change struct {
	at            Pos
	old, new      string
	oldStyles     []Style
	newStyles     []Style
	styleOnly     bool
	before, after Pos
	typing        bool
	id            int
}

type fix struct {
	start               Pos
	original, corrected string
	caret               Pos
	version             int
}

// Editor is a single document.
type Editor struct {
	Lines         []*Line
	Caret, Anchor Pos
	TypingStyle   Style

	Speller     Speller
	Predictor   Predictor
	Autocorrect bool
	Suggest     bool

	Version int // increases on every text change

	undo, redo []change
	nextID     int
	savedID    int

	ghost   string
	ghostAI bool
	lastFix *fix
	ignored map[string]bool
}

// New returns an empty document.
func New() *Editor {
	return &Editor{Lines: []*Line{{}}, Autocorrect: true, Suggest: true, ignored: map[string]bool{}}
}

func split(s string) []string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.Split(s, "\n")
}

// SetText replaces the whole document and clears history.
func (e *Editor) SetText(s string) {
	e.Lines = e.Lines[:0]
	for _, l := range split(s) {
		r := []rune(l)
		e.Lines = append(e.Lines, &Line{R: r, Styles: make([]Style, len(r))})
	}
	e.Caret, e.Anchor = Pos{}, Pos{}
	e.TypingStyle = Style{}
	e.undo, e.redo, e.savedID, e.lastFix = nil, nil, 0, nil
	e.ghost = ""
	e.Version++
}

// Text returns the document with "\n" line endings.
func (e *Editor) Text() string { return e.Range(Pos{}, e.End()) }

// End is the position after the last character.
func (e *Editor) End() Pos {
	n := len(e.Lines) - 1
	return Pos{n, len(e.Lines[n].R)}
}

// Range returns the text between a and b (a before b).
func (e *Editor) Range(a, b Pos) string {
	if a.Line == b.Line {
		return string(e.Lines[a.Line].R[a.Col:b.Col])
	}
	var s strings.Builder
	s.WriteString(string(e.Lines[a.Line].R[a.Col:]))
	for i := a.Line + 1; i < b.Line; i++ {
		s.WriteByte('\n')
		s.WriteString(string(e.Lines[i].R))
	}
	s.WriteByte('\n')
	s.WriteString(string(e.Lines[b.Line].R[:b.Col]))
	return s.String()
}

func advance(at Pos, s string) Pos {
	parts := strings.Split(s, "\n")
	if len(parts) == 1 {
		return Pos{at.Line, at.Col + len([]rune(s))}
	}
	return Pos{at.Line + len(parts) - 1, len([]rune(parts[len(parts)-1]))}
}

func repeatedStyle(n int, style Style) []Style {
	r := make([]Style, n)
	for i := range r {
		r[i] = style
	}
	return r
}

// styleRange returns the styles for visible characters in [a,b), skipping
// line breaks because they are represented by the editor's line structure.
func (e *Editor) styleRange(a, b Pos) []Style {
	var out []Style
	if a.Line == b.Line {
		return append(out, e.Lines[a.Line].Styles[a.Col:b.Col]...)
	}
	out = append(out, e.Lines[a.Line].Styles[a.Col:]...)
	for i := a.Line + 1; i < b.Line; i++ {
		out = append(out, e.Lines[i].Styles...)
	}
	out = append(out, e.Lines[b.Line].Styles[:b.Col]...)
	return out
}

// spliceStyled replaces the text and its matching per-character styles.
func (e *Editor) spliceStyled(a, b Pos, s string, styles []Style) Pos {
	head := e.Lines[a.Line].R[:a.Col]
	tail := e.Lines[b.Line].R[b.Col:]
	headStyles := e.Lines[a.Line].Styles[:a.Col]
	tailStyles := e.Lines[b.Line].Styles[b.Col:]
	parts := strings.Split(s, "\n")
	lines := make([]*Line, len(parts))
	styleAt := 0
	for i, p := range parts {
		var r []rune
		var st []Style
		if i == 0 {
			r = append(r, head...)
			st = append(st, headStyles...)
		}
		pr := []rune(p)
		r = append(r, pr...)
		end := min(styleAt+len(pr), len(styles))
		if styleAt < len(styles) {
			st = append(st, styles[styleAt:end]...)
		}
		if end-styleAt < len(pr) {
			st = append(st, make([]Style, len(pr)-(end-styleAt))...)
		}
		styleAt += len(pr)
		if i == len(parts)-1 {
			r = append(r, tail...)
			st = append(st, tailStyles...)
		}
		lines[i] = &Line{R: r, Styles: st}
	}
	rest := append(lines, e.Lines[b.Line+1:]...)
	e.Lines = append(e.Lines[:a.Line], rest...)
	e.Version++
	return advance(a, s)
}

func (e *Editor) applyStyles(a, b Pos, styles []Style) {
	i := 0
	for line := a.Line; line <= b.Line; line++ {
		from, to := 0, len(e.Lines[line].R)
		if line == a.Line {
			from = a.Col
		}
		if line == b.Line {
			to = b.Col
		}
		for col := from; col < to && i < len(styles); col++ {
			e.Lines[line].Styles[col] = styles[i]
			i++
		}
		e.Lines[line].Cache = nil
	}
	e.Version++
}

// StyleAt returns the character style at p, or the active typing style at EOL.
func (e *Editor) StyleAt(p Pos) Style {
	if p.Line >= 0 && p.Line < len(e.Lines) && p.Col >= 0 && p.Col < len(e.Lines[p.Line].Styles) {
		return e.Lines[p.Line].Styles[p.Col]
	}
	return e.TypingStyle
}

// Styles returns styles in document order, omitting line breaks.
func (e *Editor) Styles() []Style {
	var out []Style
	for _, line := range e.Lines {
		out = append(out, line.Styles...)
	}
	return out
}

// SetStyles assigns styles in document order without adding an undo step.
func (e *Editor) SetStyles(styles []Style) {
	i := 0
	for _, line := range e.Lines {
		n := min(len(line.Styles), max(0, len(styles)-i))
		if n > 0 {
			copy(line.Styles, styles[i:i+n])
			i += n
		}
		line.Cache = nil
	}
	e.Version++
}

// SetStyleRange updates selected characters, or the typing style if the
// selection is empty. Rich formatting changes participate in undo/redo.
func (e *Editor) SetStyleRange(a, b Pos, update func(Style) Style) {
	if a == b {
		e.TypingStyle = update(e.TypingStyle)
		return
	}
	old := e.styleRange(a, b)
	next := make([]Style, len(old))
	for i, style := range old {
		next[i] = update(style)
	}
	c := change{at: a, old: e.Range(a, b), new: e.Range(a, b), oldStyles: old, newStyles: next, styleOnly: true, before: e.Caret, after: e.Caret}
	e.applyStyles(a, b, next)
	e.push(c)
}

// Replace swaps the text between a and b for s as one undoable step.
func (e *Editor) Replace(a, b Pos, s string) {
	s = strings.Join(split(s), "\n")
	old := e.Range(a, b)
	oldStyles := e.styleRange(a, b)
	style := e.TypingStyle
	if a != b {
		style = e.StyleAt(a)
	}
	newStyles := repeatedStyle(len([]rune(strings.ReplaceAll(s, "\n", ""))), style)
	c := change{at: a, old: old, new: s, oldStyles: oldStyles, newStyles: newStyles, before: e.Caret}
	end := e.spliceStyled(a, b, s, newStyles)
	e.Caret, e.Anchor = end, end
	c.after = end
	e.push(c)
}

func (e *Editor) push(c change) {
	e.nextID++
	c.id = e.nextID
	e.undo = append(e.undo, c)
	e.redo = nil
}

// Modified reports unsaved changes.
func (e *Editor) Modified() bool { return e.topID() != e.savedID }

func (e *Editor) topID() int {
	if len(e.undo) == 0 {
		return 0
	}
	return e.undo[len(e.undo)-1].id
}

// MarkSaved records the current state as saved.
func (e *Editor) MarkSaved() {
	e.savedID = e.topID()
	if n := len(e.undo); n > 0 {
		e.undo[n-1].typing = false
	}
}

// Selection returns the selected span in order.
func (e *Editor) Selection() (Pos, Pos, bool) {
	a, b := e.Anchor, e.Caret
	if b.Before(a) {
		a, b = b, a
	}
	return a, b, a != b
}

// Selected returns the selected text.
func (e *Editor) Selected() string {
	a, b, _ := e.Selection()
	return e.Range(a, b)
}

// Insert replaces the selection with s (paste: never autocorrects).
func (e *Editor) Insert(s string) {
	a, b, _ := e.Selection()
	e.Replace(a, b, s)
	e.lastFix = nil
	e.Refresh()
}

const delimiters = " .,!?;:)"

// Type handles a character typed by the user.
func (e *Editor) Type(r rune) {
	// "mysitee.com", "notes.txt": a letter glued to the full stop means the
	// "word" before it was part of a name, so put it back
	if f := e.lastFix; f != nil && f.version == e.Version && e.Caret == f.caret && e.Anchor == f.caret &&
		(unicode.IsLetter(r) || unicode.IsDigit(r)) && e.Caret.Col > 0 && e.Lines[e.Caret.Line].R[e.Caret.Col-1] == '.' {
		start := f.start
		e.Replace(start, Pos{start.Line, start.Col + len([]rune(f.corrected))}, f.original)
		e.MoveTo(Pos{start.Line, start.Col + len([]rune(f.original)) + 1}, false)
	}
	a, b, sel := e.Selection()
	// typing along with an AI suggestion keeps the rest of it
	keep := ""
	if g := []rune(e.ghost); e.ghostAI && !sel && len(g) > 1 && g[0] == r {
		keep = string(g[1:])
	}
	if n := len(e.undo); !sel && n > 0 && e.undo[n-1].typing && e.undo[n-1].after == a &&
		e.undo[n-1].id != e.savedID && !unicode.IsSpace(r) && !strings.ContainsRune(delimiters, r) {
		c := &e.undo[n-1]
		style := e.TypingStyle
		e.Caret = e.spliceStyled(a, a, string(r), []Style{style})
		e.Anchor = e.Caret
		c.new += string(r)
		c.newStyles = append(c.newStyles, style)
		c.after = e.Caret
		e.nextID++
		c.id = e.nextID
		e.redo = nil
	} else {
		e.Replace(a, b, string(r))
		e.undo[len(e.undo)-1].typing = !unicode.IsSpace(r)
	}
	e.lastFix = nil
	if strings.ContainsRune(delimiters, r) {
		e.finishWord(Pos{e.Caret.Line, e.Caret.Col - 1})
	}
	e.Refresh()
	if keep != "" && e.lastFix == nil {
		e.ghost, e.ghostAI = keep, true
	}
}

// Enter finishes the current word and starts a new line.
func (e *Editor) Enter() {
	a, b, sel := e.Selection()
	if !sel {
		e.finishWord(a)
		a, b = e.Caret, e.Caret
	}
	e.Replace(a, b, "\n")
	e.lastFix = nil
	e.Refresh()
}

func isWord(r rune) bool { return unicode.IsLetter(r) || r == '\'' || r == '’' }

// wordEndingAt finds the plain word that ends at column end.
func wordEndingAt(r []rune, end int) (int, bool) {
	s := end
	for s > 0 && isWord(r[s-1]) {
		s--
	}
	for s < end && !unicode.IsLetter(r[s]) {
		s++
	}
	if s == end {
		return 0, false
	}
	// skip URLs, paths, e-mail addresses, identifiers and the like
	i := s
	for i > 0 && strings.ContainsRune("(\"'[{“‘", r[i-1]) {
		i--
	}
	if i > 0 && !unicode.IsSpace(r[i-1]) && r[i-1] != '-' {
		return 0, false
	}
	return s, true
}

// context returns the words of the current sentence before column col.
func context(r []rune, col int) []string {
	i := col
	for i > 0 && !strings.ContainsRune(".!?;:", r[i-1]) {
		i--
	}
	f := strings.FieldsFunc(strings.ToLower(string(r[i:col])), func(c rune) bool { return !isWord(c) })
	return f
}

func (e *Editor) sentenceStart(line, col int) bool {
	s := strings.TrimRight(string(e.Lines[line].R[:col]), " \t(\"'[")
	return s == "" || strings.ContainsRune(".!?", rune(s[len(s)-1]))
}

// finishWord autocorrects and learns the word ending at 'end'.
func (e *Editor) finishWord(end Pos) {
	r := e.Lines[end.Line].R
	s, ok := wordEndingAt(r, end.Col)
	if !ok {
		return
	}
	// editing in the middle of a word is not "finishing" it
	if after := e.Caret; after.Line == end.Line && after.Col < len(r) && isWord(r[after.Col]) {
		return
	}
	word := string(r[s:end.Col])
	before := context(r, s)
	prev := ""
	if len(before) > 0 {
		prev = before[len(before)-1]
	}
	final := word
	if e.Autocorrect && e.Speller != nil && !e.ignored[strings.ToLower(word)] {
		if c, ok := e.Speller.Correct(strings.ReplaceAll(word, "’", "'"), prev, e.sentenceStart(end.Line, s)); ok && c != word {
			caret := e.Caret
			start := Pos{end.Line, s}
			e.Replace(start, end, c)
			if caret.Line == end.Line {
				caret.Col += len([]rune(c)) - (end.Col - s)
			}
			e.Caret, e.Anchor = caret, caret
			e.undo[len(e.undo)-1].before = Pos{caret.Line, caret.Col - len([]rune(c)) + end.Col - s}
			e.undo[len(e.undo)-1].after = caret
			e.lastFix = &fix{start: start, original: word, corrected: c, caret: caret, version: e.Version}
			final = c
		}
	}
	if e.Predictor != nil && e.Speller != nil && e.Speller.Known(final) {
		e.Predictor.Learn(before, final)
	}
}

// LastFix returns the span of the correction just made, for highlighting.
func (e *Editor) LastFix() (Pos, Pos, string, bool) {
	f := e.lastFix
	if f == nil || f.version != e.Version {
		return Pos{}, Pos{}, "", false
	}
	return f.start, Pos{f.start.Line, f.start.Col + len([]rune(f.corrected))}, f.original, true
}

// Backspace deletes backwards. Right after an autocorrection it restores what
// the user actually typed instead.
func (e *Editor) Backspace(word bool) {
	if f := e.lastFix; f != nil && f.version == e.Version && e.Caret == f.caret && e.Anchor == f.caret && !word {
		end := Pos{f.start.Line, f.start.Col + len([]rune(f.corrected))}
		caret := e.Caret
		e.Replace(f.start, end, f.original)
		if caret.Line == f.start.Line {
			caret.Col += len([]rune(f.original)) - len([]rune(f.corrected))
		}
		e.Caret, e.Anchor = caret, caret
		e.undo[len(e.undo)-1].after = caret
		e.ignored[strings.ToLower(f.original)] = true
		e.lastFix = nil
		e.Refresh()
		return
	}
	a, b, sel := e.Selection()
	if !sel {
		if word {
			a = e.wordLeft(b)
		} else {
			a = e.left(b)
		}
	}
	if a != b {
		e.Replace(a, b, "")
	}
	e.lastFix = nil
	e.Refresh()
}

// Delete deletes forwards.
func (e *Editor) Delete(word bool) {
	a, b, sel := e.Selection()
	if !sel {
		if word {
			b = e.wordRight(a)
		} else {
			b = e.right(a)
		}
	}
	if a != b {
		e.Replace(a, b, "")
	}
	e.lastFix = nil
	e.Refresh()
}

// Undo reverts the last step.
func (e *Editor) Undo() {
	n := len(e.undo)
	if n == 0 {
		return
	}
	c := e.undo[n-1]
	e.undo = e.undo[:n-1]
	if c.styleOnly {
		e.applyStyles(c.at, advance(c.at, c.old), c.oldStyles)
	} else {
		e.spliceStyled(c.at, advance(c.at, c.new), c.old, c.oldStyles)
	}
	e.Caret = c.before
	e.Anchor = e.Caret
	c.typing = false
	e.redo = append(e.redo, c)
	e.lastFix, e.ghost = nil, ""
}

// Redo re-applies an undone step.
func (e *Editor) Redo() {
	n := len(e.redo)
	if n == 0 {
		return
	}
	c := e.redo[n-1]
	e.redo = e.redo[:n-1]
	if c.styleOnly {
		e.applyStyles(c.at, advance(c.at, c.new), c.newStyles)
	} else {
		e.spliceStyled(c.at, advance(c.at, c.old), c.new, c.newStyles)
	}
	e.Caret = c.after
	e.Anchor = e.Caret
	e.undo = append(e.undo, c)
	e.lastFix, e.ghost = nil, ""
}

// MoveTo places the caret, extending the selection if asked.
func (e *Editor) MoveTo(p Pos, extend bool) {
	p.Line = max(0, min(p.Line, len(e.Lines)-1))
	p.Col = max(0, min(p.Col, len(e.Lines[p.Line].R)))
	e.Caret = p
	if !extend {
		e.Anchor = p
	}
	e.lastFix, e.ghost = nil, ""
	if n := len(e.undo); n > 0 {
		e.undo[n-1].typing = false
	}
	e.Refresh()
}

func (e *Editor) left(p Pos) Pos {
	if p.Col > 0 {
		return Pos{p.Line, p.Col - 1}
	}
	if p.Line > 0 {
		return Pos{p.Line - 1, len(e.Lines[p.Line-1].R)}
	}
	return p
}

func (e *Editor) right(p Pos) Pos {
	if p.Col < len(e.Lines[p.Line].R) {
		return Pos{p.Line, p.Col + 1}
	}
	if p.Line < len(e.Lines)-1 {
		return Pos{p.Line + 1, 0}
	}
	return p
}

func (e *Editor) wordLeft(p Pos) Pos {
	if p.Col == 0 {
		return e.left(p)
	}
	r := e.Lines[p.Line].R
	i := p.Col
	for i > 0 && unicode.IsSpace(r[i-1]) {
		i--
	}
	if i > 0 {
		w := isWord(r[i-1])
		for i > 0 && isWord(r[i-1]) == w && !unicode.IsSpace(r[i-1]) {
			i--
		}
	}
	return Pos{p.Line, i}
}

func (e *Editor) wordRight(p Pos) Pos {
	r := e.Lines[p.Line].R
	if p.Col == len(r) {
		return e.right(p)
	}
	i := p.Col
	if !unicode.IsSpace(r[i]) {
		w := isWord(r[i])
		for i < len(r) && isWord(r[i]) == w && !unicode.IsSpace(r[i]) {
			i++
		}
	}
	for i < len(r) && unicode.IsSpace(r[i]) {
		i++
	}
	return Pos{p.Line, i}
}

// Left, Right, WordLeft and WordRight return neighbouring positions.
func (e *Editor) Left(p Pos) Pos      { return e.left(p) }
func (e *Editor) Right(p Pos) Pos     { return e.right(p) }
func (e *Editor) WordLeft(p Pos) Pos  { return e.wordLeft(p) }
func (e *Editor) WordRight(p Pos) Pos { return e.wordRight(p) }

// WordAt returns the span of the word touching p.
func (e *Editor) WordAt(p Pos) (Pos, Pos, bool) {
	r := e.Lines[p.Line].R
	s, t := p.Col, p.Col
	for s > 0 && isWord(r[s-1]) {
		s--
	}
	for t < len(r) && isWord(r[t]) {
		t++
	}
	return Pos{p.Line, s}, Pos{p.Line, t}, s < t
}

// PrevWord is the word before position p on the same line.
func (e *Editor) PrevWord(p Pos) string {
	c := context(e.Lines[p.Line].R, p.Col)
	if len(c) == 0 {
		return ""
	}
	return c[len(c)-1]
}

// SelectAll selects the whole document.
func (e *Editor) SelectAll() {
	e.Anchor, e.Caret = Pos{}, e.End()
	e.ghost, e.lastFix = "", nil
}

// CanSuggest reports whether a grey suggestion may appear at the caret.
func (e *Editor) CanSuggest() bool {
	if !e.Suggest || e.Anchor != e.Caret {
		return false
	}
	r := e.Lines[e.Caret.Line].R
	col := e.Caret.Col
	if col <= 0 || col > len(r) || strings.TrimSpace(string(r[:col])) == "" {
		return false
	}
	// Suggestions work at earlier word boundaries too. Suppress them only when
	// the caret is in the middle of an existing word, where completion would
	// duplicate the characters already to its right.
	return col == len(r) || !isWord(r[col-1]) || !isWord(r[col])
}

// Refresh recomputes the offline suggestion.
func (e *Editor) Refresh() {
	e.ghost, e.ghostAI = "", false
	if !e.CanSuggest() || e.Predictor == nil {
		return
	}
	r := e.Lines[e.Caret.Line].R
	col := e.Caret.Col
	if unicode.IsSpace(r[col-1]) {
		e.ghost = e.Predictor.Next(context(r, col))
		return
	}
	if s, ok := wordEndingAt(r, col); ok && col-s >= 2 {
		tail := e.Predictor.Complete(context(r, s), string(r[s:col]))
		if col-s > 1 && strings.ToUpper(string(r[s:col])) == string(r[s:col]) {
			tail = strings.ToUpper(tail)
		}
		e.ghost = tail
	}
}

// Ghost is the grey suggestion shown after the caret ("" if none).
func (e *Editor) Ghost() string {
	if !e.CanSuggest() {
		return ""
	}
	return e.ghost
}

// GhostFromAI reports whether the suggestion came from the online model.
func (e *Editor) GhostFromAI() bool { return e.ghostAI }

// SetAIGhost shows a suggestion computed for document version v and caret at.
func (e *Editor) SetAIGhost(v int, at Pos, s string) bool {
	if v != e.Version || at != e.Caret || s == "" || !e.CanSuggest() {
		return false
	}
	e.ghost, e.ghostAI = s, true
	return true
}

// Dismiss hides the suggestion.
func (e *Editor) Dismiss() { e.ghost = "" }

// Accept inserts the suggestion (the Tab key). It then offers the following word.
func (e *Editor) Accept() bool {
	g := e.Ghost()
	if g == "" {
		return false
	}
	e.Replace(e.Caret, e.Caret, g)
	e.lastFix, e.ghost, e.ghostAI = nil, "", false
	if e.Predictor != nil && e.CanSuggest() {
		r := e.Lines[e.Caret.Line].R
		if r[e.Caret.Col-1] != ' ' {
			if n := e.Predictor.Next(context(r, e.Caret.Col)); n != "" {
				e.ghost = " " + n
			}
		}
	}
	return true
}

// TextBeforeCaret returns up to n runes preceding the caret.
func (e *Editor) TextBeforeCaret(n int) string {
	p := e.Caret
	var parts []string
	left := n
	for i := p.Line; i >= 0 && left > 0; i-- {
		r := e.Lines[i].R
		if i == p.Line {
			r = r[:p.Col]
		}
		if len(r) > left {
			r = r[len(r)-left:]
		}
		left -= len(r) + 1
		parts = append(parts, string(r))
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, "\n")
}

func indexFold(r, q []rune, from, step int) int {
	for i := from; i >= 0 && i+len(q) <= len(r); i += step {
		j := 0
		for j < len(q) && unicode.ToLower(r[i+j]) == unicode.ToLower(q[j]) {
			j++
		}
		if j == len(q) {
			return i
		}
	}
	return -1
}

// Find selects the next (or previous) case-insensitive match, wrapping around.
func (e *Editor) Find(query string, forward bool) bool {
	q := []rune(query)
	if len(q) == 0 {
		return false
	}
	a, b, _ := e.Selection()
	n := len(e.Lines)
	for k := 0; k <= n; k++ {
		var line, from, step int
		if forward {
			line, step = (b.Line+k)%n, 1
			if k == 0 {
				from = b.Col
			}
		} else {
			line, step = ((a.Line-k)%n+n)%n, -1
			from = len(e.Lines[line].R) - len(q)
			if k == 0 {
				from = a.Col - len(q)
			}
		}
		if i := indexFold(e.Lines[line].R, q, from, step); i >= 0 {
			e.MoveTo(Pos{line, i}, false)
			e.MoveTo(Pos{line, i + len(q)}, true)
			return true
		}
	}
	return false
}

// ReplaceAll replaces every case-insensitive match as one undo step.
func (e *Editor) ReplaceAll(query, with string) int {
	q := []rune(query)
	if len(q) == 0 {
		return 0
	}
	count := 0
	var out []string
	for _, l := range e.Lines {
		var s strings.Builder
		at := 0
		for {
			i := indexFold(l.R, q, at, 1)
			if i < 0 {
				break
			}
			s.WriteString(string(l.R[at:i]))
			s.WriteString(with)
			at = i + len(q)
			count++
		}
		s.WriteString(string(l.R[at:]))
		out = append(out, s.String())
	}
	if count > 0 {
		caret := e.Caret
		e.Replace(Pos{}, e.End(), strings.Join(out, "\n"))
		e.MoveTo(caret, false)
	}
	return count
}
