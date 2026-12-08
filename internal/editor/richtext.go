package editor

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

func rtfEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '{', '}':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			if r >= 32 && r < 127 {
				b.WriteRune(r)
			} else {
				for _, u := range utf16.Encode([]rune{r}) {
					v := int16(u)
					b.WriteString(fmt.Sprintf(`\u%d?`, v))
				}
			}
		}
	}
	return b.String()
}

func rtfColorParts(color string) (int, int, int) {
	s := strings.TrimPrefix(color, "#")
	if len(s) != 6 {
		return 0, 0, 0
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0
	}
	return int(v >> 16), int(v >> 8 & 255), int(v & 255)
}

func effectiveRTFStyle(s, base Style) Style {
	if s.FontFamily == "" {
		s.FontFamily = base.FontFamily
	}
	if s.FontSize <= 0 {
		s.FontSize = base.FontSize
	}
	if s.Color == "" {
		s.Color = base.Color
	}
	return s
}

// EncodeRTF writes styled text as a standards-compatible Rich Text Format file.
func EncodeRTF(text string, styles []Style, base Style) []byte {
	if base.FontFamily == "" {
		base.FontFamily = "Segoe UI"
	}
	if base.FontSize <= 0 {
		base.FontSize = 12
	}
	fonts := []string{base.FontFamily}
	colors := []string{base.Color}
	styleAt := 0
	for _, r := range text {
		if r == '\n' {
			continue
		}
		s := Style{}
		if styleAt < len(styles) {
			s = styles[styleAt]
		}
		styleAt++
		s = effectiveRTFStyle(s, base)
		if !containsString(fonts, s.FontFamily) {
			fonts = append(fonts, s.FontFamily)
		}
		if s.Color != "" && !containsString(colors, s.Color) {
			colors = append(colors, s.Color)
		}
	}
	fontID := func(name string) int {
		for i, f := range fonts {
			if f == name {
				return i
			}
		}
		return 0
	}
	colorID := func(value string) int {
		if value == "" {
			return 0
		}
		for i, c := range colors {
			if c == value {
				return i + 1
			}
		}
		return 0
	}
	var out strings.Builder
	out.WriteString(`{\rtf1\ansi\deff0\uc1`)
	out.WriteString(`{\fonttbl`)
	for i, family := range fonts {
		out.WriteString(fmt.Sprintf(`{\f%d\fnil %s;}`, i, rtfEscape(family)))
	}
	out.WriteByte('}')
	out.WriteString(`{\colortbl;`)
	for _, value := range colors {
		red, green, blue := rtfColorParts(value)
		out.WriteString(fmt.Sprintf(`\red%d\green%d\blue%d;`, red, green, blue))
	}
	out.WriteByte('}')
	out.WriteString(`\viewkind4\pard `)
	previous := Style{}
	hasRun := false
	styleAt = 0
	for _, r := range text {
		if r == '\n' {
			if hasRun {
				out.WriteByte('}')
				hasRun = false
			}
			out.WriteString(`\par `)
			continue
		}
		s := Style{}
		if styleAt < len(styles) {
			s = styles[styleAt]
		}
		styleAt++
		s = effectiveRTFStyle(s, base)
		if !hasRun || s != previous {
			if hasRun {
				out.WriteByte('}')
			}
			out.WriteString(fmt.Sprintf(`{\f%d\fs%d\b%d\i%d`, fontID(s.FontFamily), s.FontSize*2, flag(s.Bold), flag(s.Italic)))
			if s.Underline {
				out.WriteString(`\ul`)
			} else {
				out.WriteString(`\ulnone`)
			}
			out.WriteString(fmt.Sprintf(`\strike%d`, flag(s.Strike)))
			if s.Subscript {
				out.WriteString(`\sub`)
			} else {
				out.WriteString(`\nosupersub`)
			}
			out.WriteString(fmt.Sprintf(`\cf%d `, colorID(s.Color)))
			hasRun, previous = true, s
		}
		if r == '\t' {
			out.WriteString(`\tab `)
		} else {
			out.WriteString(rtfEscape(string(r)))
		}
	}
	if hasRun {
		out.WriteByte('}')
	}
	out.WriteByte('}')
	return []byte(out.String())
}

func flag(v bool) int {
	if v {
		return 1
	}
	return 0
}

func containsString(list []string, value string) bool {
	for _, s := range list {
		if s == value {
			return true
		}
	}
	return false
}

var rtfFont = regexp.MustCompile(`\\f(\d+)\\[^ ]+\s+([^;{}]+);`)
var rtfNumber = regexp.MustCompile(`\\([a-z]+)(-?\d+)?`)

func rtfGroups(source string, name string) string {
	needle := "{\\" + name
	start := strings.Index(source, needle)
	if start < 0 {
		return ""
	}
	depth := 0
	for i := start; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return source[start : i+1]
			}
		}
	}
	return ""
}

func stripRTFGroup(source, group string) string {
	if group == "" {
		return source
	}
	return strings.Replace(source, group, "", 1)
}

func rtfTables(source string) (map[int]string, []string) {
	fonts := map[int]string{}
	fontTable := rtfGroups(source, "fonttbl")
	for _, match := range rtfFont.FindAllStringSubmatch(fontTable, -1) {
		id, _ := strconv.Atoi(match[1])
		fonts[id] = strings.TrimSpace(match[2])
	}
	colors := []string{""}
	colorTable := rtfGroups(source, "colortbl")
	if colorTable != "" {
		body := strings.TrimSuffix(strings.TrimPrefix(colorTable, "{\\colortbl"), "}")
		for _, item := range strings.Split(body, ";") {
			if item == "" {
				continue
			}
			values := map[string]int{}
			for _, match := range rtfNumber.FindAllStringSubmatch(item, -1) {
				v, _ := strconv.Atoi(match[2])
				values[match[1]] = v
			}
			colors = append(colors, fmt.Sprintf("#%02x%02x%02x", values["red"], values["green"], values["blue"]))
		}
	}
	return fonts, colors
}

// DecodeRTF extracts editable text and the supported formatting controls.
func DecodeRTF(data []byte) (string, []Style) {
	source := string(data)
	fonts, colors := rtfTables(source)
	source = stripRTFGroup(source, rtfGroups(source, "fonttbl"))
	source = stripRTFGroup(source, rtfGroups(source, "colortbl"))
	var text strings.Builder
	styles := []Style{}
	current := Style{}
	stack := []Style{}
	uc, fallback := 1, 0
	var high uint16
	appendRune := func(r rune) {
		text.WriteRune(r)
		if r != '\n' {
			styles = append(styles, current)
		}
	}
	for i := 0; i < len(source); {
		c := source[i]
		if c == '{' {
			stack = append(stack, current)
			i++
			continue
		}
		if c == '}' {
			if len(stack) > 0 {
				current = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
			i++
			continue
		}
		if c != '\\' {
			if fallback > 0 {
				fallback--
				i++
				continue
			}
			if c != '\r' && c != '\n' {
				appendRune(rune(c))
			}
			i++
			continue
		}
		i++
		if i >= len(source) {
			break
		}
		c = source[i]
		if c == '\\' || c == '{' || c == '}' {
			appendRune(rune(c))
			i++
			continue
		}
		if c == '\'' && i+2 < len(source) {
			if v, err := strconv.ParseUint(source[i+1:i+3], 16, 8); err == nil {
				appendRune(rune(v))
			}
			i += 3
			continue
		}
		if c == '*' {
			fallback = 0
			i++
			continue
		}
		if c < 'a' || c > 'z' {
			switch c {
			case '~':
				appendRune('\u00a0')
			case '_':
				appendRune('\u2011')
			case '-':
				appendRune('\u00ad')
			}
			i++
			continue
		}
		start := i
		for i < len(source) && source[i] >= 'a' && source[i] <= 'z' {
			i++
		}
		word := source[start:i]
		numStart := i
		if i < len(source) && source[i] == '-' {
			i++
		}
		for i < len(source) && source[i] >= '0' && source[i] <= '9' {
			i++
		}
		value := 0
		if i > numStart {
			value, _ = strconv.Atoi(source[numStart:i])
		}
		if i < len(source) && source[i] == ' ' {
			i++
		}
		switch word {
		case "b":
			current.Bold = value != 0
		case "i":
			current.Italic = value != 0
		case "ul":
			current.Underline = true
		case "ulnone":
			current.Underline = false
		case "strike":
			current.Strike = value != 0
		case "sub":
			current.Subscript = true
		case "nosupersub", "super":
			current.Subscript = false
		case "fs":
			current.FontSize = max(1, value/2)
		case "f":
			current.FontFamily = fonts[value]
		case "cf":
			if value >= 0 && value < len(colors) {
				current.Color = colors[value]
			}
		case "plain":
			current = Style{}
		case "uc":
			uc = max(0, value)
		case "u":
			u := uint16(value)
			if value < 0 {
				u = uint16(value + 65536)
			}
			if u >= 0xd800 && u <= 0xdbff {
				high = u
			} else if u >= 0xdc00 && u <= 0xdfff && high != 0 {
				appendRune(rune(utf16.DecodeRune(rune(high), rune(u))))
				high = 0
			} else {
				appendRune(rune(u))
				high = 0
			}
			fallback = uc
		case "par", "line":
			appendRune('\n')
		case "tab":
			appendRune('\t')
		}
	}
	return text.String(), styles
}
