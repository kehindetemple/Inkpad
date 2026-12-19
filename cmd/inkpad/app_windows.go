package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"inkpad/internal/ai"
	"inkpad/internal/data"
	"inkpad/internal/editor"
	"inkpad/internal/predict"
	"inkpad/internal/spell"
)

const appName = "Inkpad"

type tab struct {
	ed        *editor.Editor
	path      string
	format    editor.Format
	top, left int // scroll: first visual row, horizontal pixels
}

func (t *tab) name() string {
	if t.path == "" {
		return "Untitled"
	}
	return filepath.Base(t.path)
}

type settings struct {
	Autocorrect bool   `json:"autocorrect"`
	Suggest     bool   `json:"suggestions"`
	Wrap        bool   `json:"word_wrap"`
	Zoom        int    `json:"zoom"`
	Theme       int    `json:"theme"`
	CustomColor string `json:"custom_color"`
	FontFamily  string `json:"font_family"`
	FontSize    int    `json:"font_size"`
	Bold        bool   `json:"bold"`
	Italic      bool   `json:"italic"`
	Underline   bool   `json:"underline"`
	Strike      bool   `json:"strike"`
	TextColor   string `json:"text_color"`
}

type aiResult struct {
	ed      *editor.Editor
	version int
	at      editor.Pos
	text    string
	err     error
}

type engines struct {
	spell   *spell.Checker
	predict *predict.Model
}

type app struct {
	hwnd    uintptr
	icon    uintptr
	tabs    []*tab
	cur     int
	cfg     settings
	dir     string
	spell   *spell.Checker
	predict *predict.Model
	ready   chan engines

	ai        ai.Config
	aiResults chan aiResult
	aiCancel  context.CancelFunc
	aiVersion int
	aiCaret   editor.Pos
	aiAnchor  editor.Pos
	message   string

	customThemeOpen bool
	themeHue        float64
	themeSat        float64
	themeValue      float64
	themeDrag       int

	find, repl     []rune
	findOpen       bool
	replaceOpen    bool
	focus          int // 0 editor, 1 find, 2 replace
	focused, blink bool
	dragging       int // 0 none, 1 selecting, 2 scrollbar
	dragOffset     int
	surrogate      uint16
	lastClick      time.Time
	lastTyped      time.Time
	clicks         int
	clickPt        point
	goalX          int
	keepGoal       bool

	view
}

func (a *app) tab() *tab          { return a.tabs[a.cur] }
func (a *app) ed() *editor.Editor { return a.tabs[a.cur].ed }

func (a *app) file(name string) string { return filepath.Join(a.dir, name) }

func (a *app) loadSettings() {
	a.cfg = settings{Autocorrect: true, Suggest: true, Wrap: true, Zoom: 100, Theme: 1, FontFamily: "Consolas", FontSize: 16}
	if base, err := os.UserConfigDir(); err == nil {
		a.dir = filepath.Join(base, appName)
		os.MkdirAll(a.dir, 0o700)
	}
	if b, err := os.ReadFile(a.file("settings.json")); err == nil {
		json.Unmarshal(b, &a.cfg)
	}
	a.cfg.Zoom = max(50, min(a.cfg.Zoom, 300))
	a.cfg.Theme = max(0, min(a.cfg.Theme, 4))
	if a.cfg.FontFamily == "" {
		a.cfg.FontFamily = "Consolas"
	}
	a.cfg.FontSize = max(8, min(a.cfg.FontSize, 72))
	a.applyTheme(a.cfg.Theme)
	a.loadAI()
}

func (a *app) saveSettings() {
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	editor.WriteFile(a.file("settings.json"), b)
}

func (a *app) loadAI() {
	a.ai = ai.Default
	if b, err := os.ReadFile(a.file("ai.json")); err == nil {
		if err := json.Unmarshal(b, &a.ai); err != nil {
			a.ai.Enabled = false
			a.message = "ai.json is not valid JSON, online AI is off"
		}
	}
}

func (a *app) saveAI() {
	b, _ := json.MarshalIndent(a.ai, "", "  ")
	editor.WriteFile(a.file("ai.json"), b)
}

// loadEngines reads the dictionaries off the UI thread so the window opens at once.
func (a *app) loadEngines() {
	dir, h := a.dir, a.hwnd
	go func() {
		words := data.Words()
		s := spell.New(words)
		p := predict.New(words, data.Bigrams(), data.Corpus)
		s.Context = p.Context
		if b, err := os.ReadFile(filepath.Join(dir, "learned.json")); err == nil {
			p.Import(b)
		}
		if b, err := os.ReadFile(filepath.Join(dir, "dictionary.txt")); err == nil {
			for _, w := range strings.Fields(string(b)) {
				s.AddWord(w)
			}
		}
		a.ready <- engines{s, p}
		call(pPostMessage, h, wmApp, 0, 0)
	}()
}

func (a *app) enginesReady() {
	select {
	case e := <-a.ready:
		a.spell, a.predict = e.spell, e.predict
		for _, t := range a.tabs {
			a.configure(t)
		}
		a.ed().Refresh()
	default:
	}
}

// configure applies the writing helpers to a tab; code files are left alone.
func (a *app) configure(t *tab) {
	prose := editor.IsProse(t.path)
	t.ed.Autocorrect = a.cfg.Autocorrect && prose
	t.ed.Suggest = a.cfg.Suggest && prose
	if a.spell != nil {
		t.ed.Speller, t.ed.Predictor = a.spell, a.predict
	}
}

func (a *app) configureAll() {
	for _, t := range a.tabs {
		a.configure(t)
		t.ed.Refresh()
	}
	a.saveSettings()
}

func (a *app) newTab() {
	t := &tab{ed: editor.New(), format: editor.DefaultFormat}
	a.configure(t)
	a.tabs = append(a.tabs, t)
	a.selectTab(len(a.tabs) - 1)
}

func (a *app) selectTab(i int) {
	a.cur = (i + len(a.tabs)) % len(a.tabs)
	a.focus = 0
	a.title()
}

func (a *app) title() {
	mark := ""
	if a.ed().Modified() {
		mark = "â€¢ "
	}
	s := mark + a.tab().name() + " - " + appName
	if s != a.lastTitle {
		a.lastTitle = s
		call(pSetWindowText, a.hwnd, str(s))
	}
}

const maxFile = 20 << 20

func (a *app) open(path string) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	for i, t := range a.tabs {
		if strings.EqualFold(t.path, path) {
			a.selectTab(i)
			return
		}
	}
	info, err := os.Stat(path)
	if err == nil && info.Size() > maxFile {
		messageBox(a.hwnd, "This file is larger than 20 MB, which Inkpad cannot edit.", appName, 0x30)
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		messageBox(a.hwnd, err.Error(), appName, 0x10)
		return
	}
	format := editor.DefaultFormat
	var text string
	var richStyles []editor.Style
	if strings.EqualFold(filepath.Ext(path), ".rtf") {
		text, richStyles = editor.DecodeRTF(b)
	} else {
		text, format = editor.Decode(b)
		if editor.IsProse(path) {
			if decoded, styles, ok := editor.DecodeInlineMarkup(text); ok {
				text, richStyles = decoded, styles
			}
		}
	}
	if strings.ContainsRune(text, 0) &&
		messageBox(a.hwnd, "This does not look like a text file. Saving it may damage it. Open anyway?", appName, 0x34) != 6 {
		return
	}
	if t := a.tab(); t.path != "" || t.ed.Modified() || t.ed.Text() != "" {
		a.newTab()
	}
	t := a.tab()
	t.path, t.format, t.top, t.left = path, format, 0, 0
	t.ed.SetText(text)
	if richStyles != nil {
		t.ed.SetStyles(richStyles)
	}
	a.configure(t)
	a.title()
}

func (a *app) openDialog() {
	if p, ok := fileDialog(a.hwnd, false, ""); ok {
		a.open(p)
	}
}

func (a *app) save(saveAs bool) bool {
	t := a.tab()
	path := t.path
	if path == "" || saveAs {
		initial := path
		if initial == "" {
			initial = "Untitled.txt"
		}
		p, ok := fileDialog(a.hwnd, true, initial)
		if !ok {
			return false
		}
		path = p
	}
	format := t.format
	var b []byte
	if strings.EqualFold(filepath.Ext(path), ".rtf") {
		base := editor.Style{FontFamily: a.cfg.FontFamily, FontSize: a.cfg.FontSize, Color: a.cfg.TextColor}
		b = editor.EncodeRTF(t.ed.Text(), t.ed.Styles(), base)
	} else {
		b, format = editor.Encode(t.ed.Text(), t.format)
	}
	if err := editor.WriteFile(path, b); err != nil {
		messageBox(a.hwnd, "Could not save:\n"+err.Error(), appName, 0x10)
		return false
	}
	t.path, t.format = path, format
	t.ed.MarkSaved()
	a.configure(t)
	a.message = "Saved"
	if strings.EqualFold(path, a.file("ai.json")) {
		a.message = "AI settings applied"
		a.loadAI()
	}
	a.title()
	return true
}

// confirm asks about unsaved changes; false means "stop".
func (a *app) confirm(i int) bool {
	t := a.tabs[i]
	if !t.ed.Modified() {
		return true
	}
	a.selectTab(i)
	a.redraw()
	switch messageBox(a.hwnd, "Save changes to "+t.name()+"?", appName, 0x33) {
	case 6: // yes
		return a.save(false)
	case 7: // no
		return true
	}
	return false
}

func (a *app) closeTab(i int) {
	if !a.confirm(i) {
		return
	}
	if len(a.tabs) == 1 {
		a.quit()
		return
	}
	next := a.cur
	if i < a.cur {
		next--
	}
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	a.selectTab(min(next, len(a.tabs)-1))
}

func (a *app) confirmAll() bool {
	for i := range a.tabs {
		if !a.confirm(i) {
			return false
		}
	}
	return true
}

func (a *app) persist() {
	a.saveSettings()
	if a.predict != nil {
		editor.WriteFile(a.file("learned.json"), a.predict.Export())
	}
}

func (a *app) quit() {
	a.persist()
	call(pDestroyWindow, a.hwnd)
}

func (a *app) close() {
	if a.confirmAll() {
		a.quit()
	}
}

func (a *app) addWord(w string) {
	if a.spell == nil {
		return
	}
	a.spell.AddWord(w)
	f, err := os.OpenFile(a.file("dictionary.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		f.WriteString(w + "\n")
		f.Close()
	}
}

const aiTimer, blinkTimer = 1, 2

// textChanged runs after anything the user did to the document.
func (a *app) textChanged() {
	e := a.ed()
	a.title()
	if e.Version != a.aiVersion || e.Caret != a.aiCaret || e.Anchor != a.aiAnchor {
		a.aiVersion, a.aiCaret, a.aiAnchor = e.Version, e.Caret, e.Anchor
		call(pKillTimer, a.hwnd, aiTimer)
		if a.aiCancel != nil {
			a.aiCancel()
			a.aiCancel = nil
		}
		if a.ai.Enabled && e.CanSuggest() {
			call(pSetTimer, a.hwnd, aiTimer, 500, 0)
		}
	}
}

// askAI sends the text before the caret to the configured model.
func (a *app) askAI() {
	e := a.ed()
	if !a.ai.Enabled || !e.CanSuggest() {
		return
	}
	cfg, before, v, at, h := a.ai, e.TextBeforeCaret(1000), e.Version, e.Caret, a.hwnd
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	a.aiCancel = cancel
	go func() {
		defer cancel()
		s, err := cfg.Predict(ctx, before)
		if ctx.Err() == context.Canceled {
			return
		}
		a.aiResults <- aiResult{e, v, at, s, err}
		call(pPostMessage, h, wmApp+1, 0, 0)
	}()
}

func (a *app) aiArrived() {
	for {
		select {
		case r := <-a.aiResults:
			if r.err != nil {
				a.message = "Online AI: " + r.err.Error()
			} else if r.ed == a.ed() && r.ed.SetAIGhost(r.version, r.at, r.text) {
				a.message = ""
			}
		default:
			return
		}
	}
}

func (a *app) openAISettings() {
	if _, err := os.Stat(a.file("ai.json")); err != nil {
		a.saveAI()
	}
	a.open(a.file("ai.json"))
	a.message = "Fill in api_key, set enabled to true, then press Ctrl+S"
}

func droppedFiles(h uintptr) []string {
	var out []string
	n := call(pDragQueryFile, h, 0xFFFFFFFF, 0, 0)
	for i := uintptr(0); i < n; i++ {
		buf := make([]uint16, 4096)
		call(pDragQueryFile, h, i, ptr(&buf[0]), uintptr(len(buf)))
		out = append(out, syscall.UTF16ToString(buf))
	}
	call(pDragFinish, h)
	return out
}
