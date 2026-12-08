// Package predict is an offline next-word and word-completion model:
// trigram and bigram counts with back-off that also learns from the user.
package predict

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

type counts map[string]float64

// Model is safe for concurrent use.
type Model struct {
	mu                sync.RWMutex
	uni               counts
	display           map[string]string
	big, seedB, seedT map[string]counts
	userB, userT      map[string]counts
	vocab             []string // sorted by unigram frequency, for completion
}

// New builds a model from the word list, bigram table and seed sentences.
func New(words, bigrams, corpus string) *Model {
	m := &Model{uni: counts{}, display: map[string]string{}, big: map[string]counts{},
		seedB: map[string]counts{}, seedT: map[string]counts{},
		userB: map[string]counts{}, userT: map[string]counts{}}
	for _, line := range strings.Split(words, "\n") {
		w, n, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		f, _ := strconv.ParseFloat(n, 64)
		l := strings.ToLower(w)
		m.uni[l] = f
		if l != w {
			m.display[l] = w
		}
		if f > 20000 && !strings.HasSuffix(l, "'s") {
			m.vocab = append(m.vocab, l)
		}
	}
	m.display["i"] = "I"
	sort.Slice(m.vocab, func(i, j int) bool {
		a, b := m.uni[m.vocab[i]], m.uni[m.vocab[j]]
		if a != b {
			return a > b
		}
		return m.vocab[i] < m.vocab[j]
	})
	for _, line := range strings.Split(bigrams, "\n") {
		head, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		c := counts{}
		for _, p := range strings.Fields(rest) {
			w, n, _ := strings.Cut(p, ":")
			f, _ := strconv.ParseFloat(n, 64)
			c[w] = f
		}
		m.big[head] = c
	}
	for _, s := range Sentences(corpus) {
		train(m.seedB, m.seedT, s)
	}
	return m
}

// Sentences splits text into lower-cased word lists.
func Sentences(text string) [][]string {
	var all [][]string
	var cur []string
	var w []rune
	flush := func() {
		if s := strings.Trim(string(w), "'"); s != "" {
			cur = append(cur, strings.ToLower(s))
		}
		w = w[:0]
	}
	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || r == '\'':
			w = append(w, r)
		case r == '’':
			w = append(w, '\'')
		case strings.ContainsRune(".!?\n;:", r):
			flush()
			if len(cur) > 0 {
				all = append(all, cur)
				cur = nil
			}
		default:
			flush()
		}
	}
	flush()
	if len(cur) > 0 {
		all = append(all, cur)
	}
	return all
}

const start = "<s>"

func bump(m map[string]counts, k, w string) {
	if m[k] == nil {
		m[k] = counts{}
	}
	m[k][w]++
}

func train(b, t map[string]counts, s []string) {
	p2, p1 := "", start
	for _, w := range s {
		bump(b, p1, w)
		if p2 != "" {
			bump(t, p2+" "+p1, w)
		}
		p2, p1 = p1, w
	}
}

// Learn records one thing the user typed: word following the earlier words.
func (m *Model) Learn(before []string, word string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := strings.ToLower(word)
	p1 := start
	if n := len(before); n > 0 {
		p1 = before[n-1]
		p2 := start
		if n > 1 {
			p2 = before[n-2]
		}
		bump(m.userT, p2+" "+p1, w)
	}
	bump(m.userB, p1, w)
}

// Context scores 0..1 how likely next is after prev.
func (m *Model) Context(prev, next string) float64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := 0.0
	for _, src := range []map[string]counts{m.big, m.seedB, m.userB} {
		c := src[prev]
		if c[next] == 0 {
			continue
		}
		top := 0.0
		for _, v := range c {
			top = math.Max(top, v)
		}
		s = math.Max(s, 0.3+0.7*math.Log1p(c[next])/math.Log1p(top))
	}
	return s
}

func share(dst counts, c counts, weight, smooth float64) {
	total := smooth
	for _, v := range c {
		total += v
	}
	for w, v := range c {
		dst[w] += weight * v / total
	}
}

// candidates scores every word seen after the context.
func (m *Model) candidates(before []string) counts {
	p2, p1 := "", start
	if n := len(before); n > 0 {
		p1 = before[n-1]
		p2 = start
		if n > 1 {
			p2 = before[n-2]
		}
	}
	s := counts{}
	if p2 != "" {
		k := p2 + " " + p1
		share(s, m.userT[k], 6, 1)
		share(s, m.seedT[k], 3, 5)
	}
	share(s, m.userB[p1], 2, 2)
	share(s, m.seedB[p1], 1, 8)
	share(s, m.big[p1], 0.8, 0)
	return s
}

func best(s counts, ok func(string) bool) (string, float64) {
	w, top := "", 0.0
	for k, v := range s {
		if (v > top || (v == top && k < w)) && ok(k) {
			w, top = k, v
		}
	}
	return w, top
}

func (m *Model) show(w string) string {
	if d, ok := m.display[w]; ok && (w == "i" || m.uni[w] < 5e7) {
		return d
	}
	if w == "i'm" || w == "i'll" || w == "i've" || w == "i'd" {
		return "I" + w[1:]
	}
	return w
}

// Next predicts the word after the given sentence words ("" if unsure).
func (m *Model) Next(before []string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(before) == 0 {
		return "" // nothing to go on yet
	}
	w, score := best(m.candidates(before), func(string) bool { return true })
	if score < 0.08 {
		return ""
	}
	return m.show(w)
}

// Complete returns the missing tail of the word being typed.
func (m *Model) Complete(before []string, partial string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p := strings.ToLower(partial)
	longer := func(w string) bool { return len(w) > len(p) && strings.HasPrefix(w, p) }
	w, score := best(m.candidates(before), longer)
	if score < 0.02 {
		if len([]rune(p)) < 3 {
			return ""
		}
		w = ""
		for _, v := range m.vocab {
			if longer(v) {
				w = v
				break
			}
		}
	}
	if w == "" {
		return ""
	}
	return w[len(p):]
}

type saved struct {
	Bigrams  map[string]counts `json:"bigrams"`
	Trigrams map[string]counts `json:"trigrams"`
}

// Export serialises what was learned from the user.
func (m *Model) Export() []byte {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, _ := json.Marshal(saved{m.userB, m.userT})
	return b
}

// Import restores data written by Export.
func (m *Model) Import(b []byte) error {
	var s saved
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.Bigrams != nil {
		m.userB = s.Bigrams
	}
	if s.Trigrams != nil {
		m.userT = s.Trigrams
	}
	return nil
}
