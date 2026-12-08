package predict_test

import (
	"strings"
	"testing"

	"inkling/internal/data"
	"inkling/internal/predict"
)

var m = predict.New(data.Words(), data.Bigrams(), data.Corpus)

func TestShow(t *testing.T) {
	for _, s := range []string{"thank you", "thank you for", "i am", "i am looking", "i am looking forward to", "please let me", "how are", "how are you", "i want to", "one of the", "the", "my", "good", "i", "we will", "see you", "my phone"} {
		t.Logf("%-26q next=%q", s, m.Next(strings.Fields(s)))
	}
	for _, s := range []string{"hel", "bus", "mess", "tomo", "dev", "web"} {
		t.Logf("%q completes +%q", s, m.Complete(nil, s))
	}
}

func TestNext(t *testing.T) {
	for in, want := range map[string]string{"thank": "you", "i am looking": "forward", "please let me": "know", "how are": "you"} {
		if got := m.Next(strings.Fields(in)); got != want {
			t.Errorf("after %q = %q want %q", in, got, want)
		}
	}
}

func TestLearnAndPersist(t *testing.T) {
	a := predict.New(data.Words(), data.Bigrams(), data.Corpus)
	for i := 0; i < 3; i++ {
		a.Learn([]string{"my", "favourite"}, "jollof")
	}
	if got := a.Next([]string{"my", "favourite"}); got != "jollof" {
		t.Fatalf("learned next = %q", got)
	}
	b := predict.New(data.Words(), data.Bigrams(), data.Corpus)
	if err := b.Import(a.Export()); err != nil {
		t.Fatal(err)
	}
	if got := b.Complete([]string{"my", "favourite"}, "jo"); got != "llof" {
		t.Fatalf("completion after import = %q", got)
	}
}
