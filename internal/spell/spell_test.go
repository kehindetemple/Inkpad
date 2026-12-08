package spell_test

import (
	"slices"
	"testing"

	"inkling/internal/data"
	"inkling/internal/predict"
	"inkling/internal/spell"
)

func load() *spell.Checker {
	c := spell.New(data.Words())
	c.Context = predict.New(data.Words(), data.Bigrams(), data.Corpus).Context
	return c
}

func TestCorrect(t *testing.T) {
	c := load()
	for _, tc := range []struct {
		in, prev, want string
		start          bool
	}{
		{"fhon", "my", "phone", false}, {"fone", "my", "phone", false},
		{"helo", "", "hello", true},
		{"Helo", "", "Hello", true}, {"teh", "", "the", false},
		{"wrod", "the", "word", false}, {"helllo", "", "hello", false},
		{"becuase", "", "because", false}, {"freind", "my", "friend", false},
		{"tommorow", "", "tomorrow", false}, {"wirld", "the", "world", false},
		{"busines", "my", "business", false}, {"i", "", "I", false},
		{"dont", "", "don't", false}, {"definately", "", "definitely", false},
		{"mesage", "your", "message", false}, {"thnaks", "", "thanks", false},
	} {
		got, ok := c.Correct(tc.in, tc.prev, tc.start)
		if !ok || got != tc.want {
			t.Errorf("%q after %q = %q, want %q (alts %v)", tc.in, tc.prev, got, tc.want, c.Suggestions(tc.in, tc.prev, 5))
		}
	}
}

// "han" is one slip away from several words, so the right one is not certain:
// it must be corrected, and "fan" must be offered as an alternative.
func TestAmbiguous(t *testing.T) {
	c := load()
	got, ok := c.Correct("han", "the", false)
	alts := c.Suggestions("han", "the", 8)
	t.Logf("han -> %q, alternatives %v", got, alts)
	if !ok || !slices.Contains(alts, "fan") {
		t.Errorf("han -> %q (%v), alternatives %v", got, ok, alts)
	}
}

func TestLeftAlone(t *testing.T) {
	c := load()
	for _, w := range []string{"hello", "phone", "fan", "NASA", "iPhone", "Kehinde", "google", "Nigeria",
		"colour", "color", "golang", "abeg", "a", "don't", "John's", "abc123", "organise", "organize"} {
		if got, ok := c.Correct(w, "the", false); ok {
			t.Errorf("%q changed to %q", w, got)
		}
	}
}

func TestUserWord(t *testing.T) {
	c := load()
	c.AddWord("fhon")
	if got, ok := c.Correct("fhon", "", false); ok {
		t.Errorf("user word changed to %q", got)
	}
}

func BenchmarkCorrect(b *testing.B) {
	c := load()
	for i := 0; i < b.N; i++ {
		c.Correct("definately", "i", false)
	}
}
