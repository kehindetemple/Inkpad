package editor

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Format is how a file is encoded on disk.
type Format struct {
	Encoding string // "UTF-8", "UTF-8 BOM", "UTF-16 LE", "UTF-16 BE", "ANSI"
	CRLF     bool
}

// DefaultFormat is used for new documents.
var DefaultFormat = Format{"UTF-8", true}

var cp1252 = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

// Decode turns file bytes into text.
func Decode(b []byte) (string, Format) {
	f := DefaultFormat
	var s string
	switch {
	case len(b) >= 3 && string(b[:3]) == "\xef\xbb\xbf":
		s, f.Encoding = string(b[3:]), "UTF-8 BOM"
	case len(b) >= 2 && (b[0] == 0xff && b[1] == 0xfe || b[0] == 0xfe && b[1] == 0xff):
		var o binary.ByteOrder = binary.LittleEndian
		f.Encoding = "UTF-16 LE"
		if b[0] == 0xfe {
			o, f.Encoding = binary.BigEndian, "UTF-16 BE"
		}
		u := make([]uint16, (len(b)-2)/2)
		for i := range u {
			u[i] = o.Uint16(b[2+2*i:])
		}
		s = string(utf16.Decode(u))
	case utf8.Valid(b):
		s = string(b)
	default:
		f.Encoding = "ANSI"
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
			if c >= 0x80 && c < 0xa0 {
				r[i] = cp1252[c-0x80]
			}
		}
		s = string(r)
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		f.CRLF = i > 0 && s[i-1] == '\r'
	}
	return s, f
}

// Encode turns text with "\n" endings into file bytes. Characters that ANSI
// cannot hold switch the file to UTF-8.
func Encode(s string, f Format) ([]byte, Format) {
	if f.CRLF {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	switch f.Encoding {
	case "UTF-8 BOM":
		return append([]byte("\xef\xbb\xbf"), s...), f
	case "UTF-16 LE", "UTF-16 BE":
		var o binary.ByteOrder = binary.LittleEndian
		if f.Encoding == "UTF-16 BE" {
			o = binary.BigEndian
		}
		u := append([]uint16{0xfeff}, utf16.Encode([]rune(s))...)
		b := make([]byte, 2*len(u))
		for i, c := range u {
			o.PutUint16(b[2*i:], c)
		}
		return b, f
	case "ANSI":
		var b []byte
	next:
		for _, r := range s {
			if r < 0x80 || r >= 0xa0 && r <= 0xff {
				b = append(b, byte(r))
				continue
			}
			for i, c := range cp1252 {
				if c == r {
					b = append(b, byte(0x80+i))
					continue next
				}
			}
			f.Encoding = "UTF-8"
			return []byte(s), f
		}
		return b, f
	}
	return []byte(s), f
}

// WriteFile saves safely: a temporary file is written first and then renamed.
func WriteFile(path string, b []byte) error {
	t, err := os.CreateTemp(filepath.Dir(path), ".inkling-*")
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	if _, err = t.Write(b); err == nil {
		err = t.Sync()
	}
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(t.Name(), path)
}

var prose = map[string]bool{"": true, ".txt": true, ".md": true, ".text": true, ".rtf": true, ".eml": true}

// IsProse reports whether writing help makes sense for the file.
func IsProse(path string) bool { return prose[strings.ToLower(filepath.Ext(path))] }
