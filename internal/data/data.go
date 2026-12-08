// Package data embeds the word lists used by the spell checker and predictor.
package data

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
)

//go:embed words.txt.gz
var words []byte

//go:embed bigrams.txt.gz
var bigrams []byte

//go:embed corpus.txt
var Corpus string

func unzip(b []byte) string {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	s, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	return string(s)
}

// Words returns "word<TAB>frequency" lines.
func Words() string { return unzip(words) }

// Bigrams returns "first<TAB>next:count next:count ..." lines.
func Bigrams() string { return unzip(bigrams) }
