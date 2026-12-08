package editor

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

var richTag = regexp.MustCompile(`(?is)<\s*(/?)\s*(b|strong|i|em|u|s|strike|del|sub|span)\b([^>]*)>`)
var styleValue = regexp.MustCompile(`(?i)(font-family|font-size|color)\s*:\s*([^;"']+)`)

// DecodeInlineMarkup turns basic inline HTML formatting into styled text.
// It returns the original input unchanged when it contains no supported tags.
func DecodeInlineMarkup(source string) (string, []Style, bool) {
	marked := strings.Contains(source, "**") || strings.Contains(source, "~~") || strings.Contains(source, "*")
	if (!strings.Contains(source, "<") || !richTag.MatchString(source)) && !marked {
		return source, nil, false
	}
	runes := []rune(source)
	var text strings.Builder
	styles := make([]Style, 0, len(runes))
	current := Style{}
	stack := []Style{}
	markdown := []string{}
	closeAhead := func(at int, marker string) bool {
		return strings.Contains(string(runes[at+len([]rune(marker)):]), marker)
	}
	appendText := func(s string) {
		for _, r := range s {
			text.WriteRune(r)
			if r != '\n' {
				styles = append(styles, current)
			}
		}
	}
	for i := 0; i < len(runes); {
		marker := ""
		if i+1 < len(runes) && (string(runes[i:i+2]) == "**" || string(runes[i:i+2]) == "~~") {
			marker = string(runes[i : i+2])
		} else if runes[i] == '*' {
			marker = "*"
		}
		if marker != "" {
			isClose := len(markdown) > 0 && markdown[len(markdown)-1] == marker
			if isClose || closeAhead(i, marker) {
				if isClose {
					if len(stack) > 0 {
						current = stack[len(stack)-1]
						stack = stack[:len(stack)-1]
					}
					markdown = markdown[:len(markdown)-1]
				} else {
					stack = append(stack, current)
					switch marker {
					case "**":
						current.Bold = true
					case "~~":
						current.Strike = true
					case "*":
						current.Italic = true
					}
					markdown = append(markdown, marker)
				}
				i += len([]rune(marker))
				continue
			}
		}
		if runes[i] == '<' {
			j := i
			for j < len(runes) && runes[j] != '>' && j-i < 512 {
				j++
			}
			if j < len(runes) && runes[j] == '>' {
				candidate := string(runes[i : j+1])
				m := richTag.FindStringSubmatch(candidate)
				if m != nil {
					if m[1] == "/" {
						if len(stack) > 0 {
							current = stack[len(stack)-1]
							stack = stack[:len(stack)-1]
						}
					} else {
						stack = append(stack, current)
						switch strings.ToLower(m[2]) {
						case "b", "strong":
							current.Bold = true
						case "i", "em":
							current.Italic = true
						case "u":
							current.Underline = true
						case "s", "strike", "del":
							current.Strike = true
						case "sub":
							current.Subscript = true
						case "span":
							for _, value := range styleValue.FindAllStringSubmatch(m[3], -1) {
								switch strings.ToLower(value[1]) {
								case "font-family":
									current.FontFamily = strings.Trim(strings.TrimSpace(value[2]), "\"'")
								case "font-size":
									v, _ := strconv.Atoi(strings.TrimRight(strings.TrimSpace(value[2]), "ptpx"))
									if v > 0 {
										current.FontSize = v
									}
								case "color":
									current.Color = strings.TrimSpace(value[2])
								}
							}
						}
					}
					i = j + 1
					continue
				}
			}
		}
		if runes[i] == '&' {
			j := i + 1
			for j < len(runes) && j-i <= 16 && runes[j] != ';' && runes[j] != ' ' && runes[j] != '\n' {
				j++
			}
			if j < len(runes) && runes[j] == ';' {
				entity := string(runes[i : j+1])
				decoded := html.UnescapeString(entity)
				if decoded != entity {
					appendText(decoded)
					i = j + 1
					continue
				}
			}
		}
		appendText(string(runes[i]))
		i++
	}
	return text.String(), styles, true
}
