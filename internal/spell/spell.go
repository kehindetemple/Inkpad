// Package spell is a small noisy-channel autocorrector.
package spell

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

type entry struct {
	word  string // as written in the dictionary ("Monday", "phone")
	lower []rune
	logf  float64
	mask  uint32
}

// Checker holds the dictionary. It is safe for concurrent use.
type Checker struct {
	mu      sync.RWMutex
	list    []entry
	byLower map[string]int
	user    map[string]bool
	// Context returns how strongly next follows prev (0 = never seen, about 0..1).
	Context func(prev, next string) float64
}

// fixed corrections that edit distance cannot get right.
var fixed = map[string]string{
	"i": "I", "im": "I'm", "ive": "I've", "dont": "don't", "doesnt": "doesn't",
	"didnt": "didn't", "isnt": "isn't", "arent": "aren't", "wasnt": "wasn't",
	"werent": "weren't", "couldnt": "couldn't", "shouldnt": "shouldn't",
	"wouldnt": "wouldn't", "havent": "haven't", "hasnt": "hasn't", "youre": "you're",
	"theyre": "they're", "thats": "that's", "whats": "what's", "teh": "the",
	"adn": "and", "recieve": "receive", "alot": "a lot", "thier": "their",
	"monday": "Monday", "tuesday": "Tuesday", "wednesday": "Wednesday",
	"thursday": "Thursday", "friday": "Friday", "saturday": "Saturday", "sunday": "Sunday",
}

// extra words that must never be "corrected".
var extra = strings.Fields(`ok www golang wifi api apis app apps ai url ui ux seo cli sdk json html css http https
	github repo repos frontend backend signup login logout onboarding async config dev devs
	abeg wahala una dey wetin sef oga omo naija`)

// New builds a checker from "word<TAB>frequency" lines.
func New(words string) *Checker {
	c := &Checker{byLower: map[string]int{}, user: map[string]bool{}}
	for _, line := range strings.Split(words, "\n") {
		w, n, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		f, _ := strconv.ParseFloat(n, 64)
		c.add(w, math.Log10(f+1))
	}
	for _, w := range extra {
		if _, ok := c.byLower[w]; !ok {
			c.add(w, 5)
		}
	}
	return c
}

func (c *Checker) add(w string, logf float64) {
	l := strings.ToLower(w)
	r := []rune(l)
	c.byLower[l] = len(c.list)
	c.list = append(c.list, entry{word: w, lower: r, logf: logf, mask: mask(r)})
}

func mask(r []rune) (m uint32) {
	for _, x := range r {
		if x >= 'a' && x <= 'z' {
			m |= 1 << (x - 'a')
		}
	}
	return
}

// AddWord teaches the checker a user word.
func (c *Checker) AddWord(w string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := strings.ToLower(w)
	c.user[l] = true
	if _, ok := c.byLower[l]; !ok {
		c.add(w, 5)
	}
}

// Known reports whether the word, as typed, is acceptably spelled.
func (c *Checker) Known(w string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	l := strings.ToLower(w)
	if c.user[l] {
		return true
	}
	i, ok := c.byLower[l]
	if !ok {
		return false
	}
	e := c.list[i]
	if e.word == l || w != l {
		return true // ordinary word, or the user capitalised it
	}
	// lowercase spelling of a proper noun: accept only well known ones (google, nigeria)
	return len(e.lower) >= 4 && e.logf >= 6.5
}

var rows = []string{"qwertyuiop", "asdfghjkl", "zxcvbnm"}

var adjacent = func() map[[2]rune]bool {
	type pt struct{ x, y float64 }
	pos := map[rune]pt{}
	for y, row := range rows {
		for x, r := range row {
			pos[r] = pt{float64(x) + []float64{0, 0.25, 0.75}[y], float64(y)}
		}
	}
	m := map[[2]rune]bool{}
	for a, p := range pos {
		for b, q := range pos {
			if a != b && math.Abs(p.x-q.x) <= 1.05 && math.Abs(p.y-q.y) <= 1 {
				m[[2]rune{a, b}] = true
			}
		}
	}
	return m
}()

func isVowel(r rune) bool { return strings.ContainsRune("aeiouy", r) }

// sound-alike rewrites: what was typed -> what was meant.
var phonetic = []struct {
	typed, meant []rune
	cost         float64
}{
	{[]rune("f"), []rune("ph"), 0.5}, {[]rune("fh"), []rune("ph"), 0.5},
	{[]rune("ph"), []rune("f"), 0.6}, {[]rune("k"), []rune("ck"), 0.6},
	{[]rune("k"), []rune("c"), 0.7}, {[]rune("shun"), []rune("tion"), 0.8},
	{[]rune("ite"), []rune("ight"), 0.7},
}

// cost is a weighted Damerau-Levenshtein distance from typed to meant.
func cost(typed, meant []rune) float64 {
	n, m := len(typed), len(meant)
	d := make([]float64, (n+1)*(m+1))
	at := func(i, j int) int { return i*(m+1) + j }
	for i := range d {
		d[i] = 99
	}
	d[0] = 0
	ins := func(j int) float64 { // a letter of meant was left out
		switch {
		case j > 1 && meant[j-1] == meant[j-2]:
			return 0.25
		case j == 1:
			return 1.35
		case j == m && meant[j-1] == 'e':
			return 0.6
		case meant[j-1] == '\'':
			return 0.3
		case isVowel(meant[j-1]):
			return 0.85
		}
		return 1
	}
	del := func(i int) float64 { // an extra letter was typed
		if i > 1 && typed[i-1] == typed[i-2] {
			return 0.6
		}
		if i == 1 {
			return 1.35
		}
		return 1
	}
	for i := 0; i <= n; i++ {
		for j := 0; j <= m; j++ {
			cur := d[at(i, j)]
			if i > 0 {
				cur = min(cur, d[at(i-1, j)]+del(i))
			}
			if j > 0 {
				cur = min(cur, d[at(i, j-1)]+ins(j))
			}
			if i > 0 && j > 0 {
				a, b := typed[i-1], meant[j-1]
				s := 1.0
				switch {
				case a == b:
					s = 0
				case adjacent[[2]rune{a, b}]:
					s = 0.75
				case isVowel(a) && isVowel(b):
					s = 0.75
				}
				if i == 1 && j == 1 && s > 0 {
					s += 0.35 // first letters are rarely wrong
				}
				cur = min(cur, d[at(i-1, j-1)]+s)
			}
			if i > 1 && j > 1 && typed[i-1] == meant[j-2] && typed[i-2] == meant[j-1] && typed[i-1] != typed[i-2] {
				cur = min(cur, d[at(i-2, j-2)]+0.6)
			}
			for _, p := range phonetic {
				a, b := len(p.typed), len(p.meant)
				if i >= a && j >= b && same(typed[i-a:i], p.typed) && same(meant[j-b:j], p.meant) {
					cur = min(cur, d[at(i-a, j-b)]+p.cost)
				}
			}
			d[at(i, j)] = cur
		}
	}
	return d[at(n, m)]
}

func same(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func limit(n int) float64 {
	switch {
	case n <= 2:
		return 0.8
	case n == 3:
		return 1.4
	case n <= 5:
		return 1.7
	}
	return 2.2
}

type scored struct {
	word  string
	score float64
	cost  float64
}

func (c *Checker) rank(word, prev string) []scored {
	typed := []rune(strings.ToLower(word))
	if len(typed) < 2 || len(typed) > 30 {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	tm, lim := mask(typed), limit(len(typed))
	var out []scored
	for i := range c.list {
		e := &c.list[i]
		d := len(e.lower) - len(typed)
		if d < -2 || d > 2 || popcount(tm^e.mask) > 5 || same2(e.lower, typed) {
			continue
		}
		if strings.HasSuffix(e.word, "'s") || (len(e.lower) == 1) {
			continue
		}
		k := cost(typed, e.lower)
		if k > lim {
			continue
		}
		s := e.logf - 3*k
		if e.word != string(e.lower) {
			s -= 1.2 // proper nouns are a less likely target
		}
		if c.Context != nil && prev != "" {
			s += 2 * c.Context(strings.ToLower(prev), string(e.lower))
		}
		out = append(out, scored{e.word, s, k})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].word < out[j].word
	})
	return out
}

func same2(a, b []rune) bool { return len(a) == len(b) && same(a, b) }

func popcount(x uint32) (n int) {
	for ; x != 0; x &= x - 1 {
		n++
	}
	return
}

// Suggestions lists up to n alternatives for word, best first.
func (c *Checker) Suggestions(word, prev string, n int) []string {
	var out []string
	for _, s := range c.rank(word, prev) {
		if len(out) == n {
			break
		}
		out = append(out, matchCase(word, s.word))
	}
	return out
}

// Correct returns the replacement for a just-finished word, if it needs one.
// sentenceStart tells whether the word opens a sentence.
func (c *Checker) Correct(word, prev string, sentenceStart bool) (string, bool) {
	r := []rune(word)
	if len(r) == 0 {
		return "", false
	}
	upper := 0
	for _, x := range r {
		if unicode.IsUpper(x) {
			upper++
		} else if !unicode.IsLetter(x) && x != '\'' {
			return "", false
		} else if x != '\'' && (x > unicode.MaxLatin1) {
			return "", false
		}
	}
	lower := strings.ToLower(word)
	c.mu.RLock()
	mine := c.user[lower]
	c.mu.RUnlock()
	if mine {
		return "", false
	}
	// ALLCAPS and camelCase are deliberate
	if upper > 1 || (upper == 1 && !unicode.IsUpper(r[0])) {
		return "", false
	}
	if f, ok := fixed[lower]; ok {
		out := matchCase(word, f)
		return out, out != word
	}
	if len(r) < 2 || c.Known(word) {
		return "", false
	}
	if upper == 1 && !sentenceStart {
		return "", false // most likely a name
	}
	for _, x := range r {
		if x > 127 {
			return "", false // accented words are left alone
		}
	}
	if strings.HasSuffix(lower, "'s") && c.Known(word[:len(word)-2]) {
		return "", false
	}
	if res := c.rank(word, prev); len(res) > 0 {
		return matchCase(word, res[0].word), true
	}
	return "", false
}

func matchCase(typed, fix string) string {
	r := []rune(typed)
	if len(r) > 1 && strings.ToUpper(typed) == typed {
		return strings.ToUpper(fix)
	}
	if unicode.IsUpper(r[0]) {
		f := []rune(fix)
		f[0] = unicode.ToUpper(f[0])
		return string(f)
	}
	return fix
}
