package editor_test

import (
	"strings"
	"testing"

	"inkling/internal/data"
	"inkling/internal/editor"
	"inkling/internal/predict"
	"inkling/internal/spell"
)

var checker = spell.New(data.Words())

func newDoc() *editor.Editor {
	p := predict.New(data.Words(), data.Bigrams(), data.Corpus)
	checker.Context = p.Context
	e := editor.New()
	e.Speller, e.Predictor = checker, p
	return e
}

func typ(e *editor.Editor, s string) {
	for _, r := range s {
		if r == '\n' {
			e.Enter()
		} else {
			e.Type(r)
		}
	}
}

func want(t *testing.T, e *editor.Editor, s string) {
	t.Helper()
	if got := e.Text(); got != s {
		t.Fatalf("text = %q, want %q", got, s)
	}
}

func TestAutocorrectOnSpace(t *testing.T) {
	e := newDoc()
	typ(e, "my fhon")
	want(t, e, "my fhon")
	typ(e, " ")
	want(t, e, "my phone ")
	if e.Caret.Col != 9 {
		t.Fatalf("caret %v", e.Caret)
	}
	typ(e, "is gud.")
	t.Log(e.Text())
}

func TestAutocorrectPunctuationAndEnter(t *testing.T) {
	e := newDoc()
	typ(e, "Helllo, becuase\nfreind")
	e.Enter()
	want(t, e, "Hello, because\nfriend\n")
}

func TestBackspaceReverts(t *testing.T) {
	e := newDoc()
	typ(e, "my fhon ")
	e.Backspace(false)
	want(t, e, "my fhon ")
	e.Backspace(false)
	want(t, e, "my fhon")
	typ(e, " ")
	want(t, e, "my fhon ") // not corrected again
}

func TestUndoRedoCorrection(t *testing.T) {
	e := newDoc()
	typ(e, "a freind ")
	e.Undo()
	want(t, e, "a freind ")
	e.Redo()
	want(t, e, "a friend ")
	for i := 0; i < 20; i++ {
		e.Undo()
	}
	want(t, e, "")
	if e.Modified() {
		t.Fatal("modified after undoing everything")
	}
}

func TestSkipsURLsAndPaste(t *testing.T) {
	e := newDoc()
	s := "see www.exmple.com or a@bcd.io or C:\\Usrs\\x "
	typ(e, s)
	want(t, e, s)
	e.SetText("")
	e.Insert("teh fhon ")
	want(t, e, "teh fhon ")
}

func TestDomainRestored(t *testing.T) {
	e := newDoc()
	typ(e, "visit exampel.com ")
	want(t, e, "visit exampel.com ")
}

func TestDisabled(t *testing.T) {
	e := newDoc()
	e.Autocorrect, e.Suggest = false, false
	typ(e, "teh thank ")
	want(t, e, "teh thank ")
	if e.Ghost() != "" {
		t.Fatal("ghost while off")
	}
}

func TestGhostAndTab(t *testing.T) {
	e := newDoc()
	typ(e, "I am looking ")
	if e.Ghost() != "forward" {
		t.Fatalf("ghost %q", e.Ghost())
	}
	want(t, e, "I am looking ") // ghost is not part of the text
	if !e.Accept() {
		t.Fatal("no accept")
	}
	want(t, e, "I am looking forward")
	if e.Ghost() != " to" {
		t.Fatalf("chained ghost %q", e.Ghost())
	}
	e.Accept()
	want(t, e, "I am looking forward to")
	e.Undo()
	want(t, e, "I am looking forward")
}

func TestCompletion(t *testing.T) {
	e := newDoc()
	typ(e, "Our web dev")
	if e.Ghost() != "elopment" {
		t.Fatalf("ghost %q", e.Ghost())
	}
	e.Dismiss()
	if e.Accept() {
		t.Fatal("accepted dismissed ghost")
	}
	e.MoveTo(editor.Pos{Col: 2}, false)
	e.Refresh()
	if e.Ghost() != "" {
		t.Fatal("ghost in middle of line")
	}
}

func TestAIGhost(t *testing.T) {
	e := newDoc()
	typ(e, "The sky ")
	if e.SetAIGhost(e.Version-1, e.Caret, "old") {
		t.Fatal("stale accepted")
	}
	e.SetAIGhost(e.Version, e.Caret, "is very blue")
	typ(e, "is")
	if e.Ghost() != " very blue" {
		t.Fatalf("typed-through ghost %q", e.Ghost())
	}
	e.Accept()
	want(t, e, "The sky is very blue")
}

func TestEditingFindReplace(t *testing.T) {
	e := newDoc()
	e.SetText("one two\r\nTWO three")
	if !e.Find("two", true) || e.Selected() != "two" {
		t.Fatal("find")
	}
	e.Find("two", true)
	if e.Selected() != "TWO" {
		t.Fatal("find next")
	}
	e.Find("two", false)
	if e.Selected() != "two" {
		t.Fatal("find prev")
	}
	if n := e.ReplaceAll("two", "2"); n != 2 {
		t.Fatal("count", n)
	}
	want(t, e, "one 2\n2 three")
	e.Undo()
	want(t, e, "one two\nTWO three")
	e.SelectAll()
	e.Insert("x")
	want(t, e, "x")
	e.Backspace(false)
	e.Backspace(false)
	want(t, e, "")
}

func TestFormats(t *testing.T) {
	for _, in := range []string{"a\r\nb é", "\xef\xbb\xbfa\nb", "\xff\xfea\x00\r\x00\n\x00b\x00", "\xfe\xff\x00a", "caf\xe9 \x93hi\x94"} {
		s, f := editor.Decode([]byte(in))
		d := editor.New()
		d.SetText(s)
		out, _ := editor.Encode(d.Text(), f)
		if string(out) != in {
			t.Errorf("%q -> %q (%+v)", in, out, f)
		}
	}
	if _, f := editor.Encode("₦", editor.Format{Encoding: "ANSI"}); f.Encoding != "UTF-8" {
		t.Error("ANSI fallback")
	}
	path := t.TempDir() + "/x.txt"
	for _, s := range []string{"one", strings.Repeat("two", 10)} {
		if err := editor.WriteFile(path, []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
}
