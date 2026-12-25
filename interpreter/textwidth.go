package interpreter

import "unicode"

// How wide text is in a terminal, in columns, so tables and menus line up
// (design.md §10). Most letters take one column; Chinese, Japanese and
// Korean letters and most emoji take two; accents written as a separate
// mark take none. This is a short version of the Unicode width rules
// (East Asian Width): good enough for lining things up, without a library.

// textWidth is how many columns text takes in a terminal.
func textWidth(text string) int {
	width := 0
	for _, letter := range text {
		width += letterWidth(letter)
	}
	return width
}

func letterWidth(letter rune) int {
	switch {
	case letter < 32 || letter == 0x7f:
		return 0 // control characters
	case unicode.Is(unicode.Mn, letter) || unicode.Is(unicode.Me, letter) || unicode.Is(unicode.Cf, letter):
		return 0 // marks over the letter before, and invisible ones (like the joiner in emoji)
	case letter >= 0xFE00 && letter <= 0xFE0F:
		return 0 // "show as emoji" and other variation selectors
	}
	for _, wide := range wideLetters {
		if letter >= wide[0] && letter <= wide[1] {
			return 2
		}
	}
	return 1
}

// wideLetters are the ranges of letters that take two columns.
var wideLetters = [][2]rune{
	{0x1100, 0x115F},   // Korean letters (jamo)
	{0x231A, 0x231B},   // watch, hourglass
	{0x23E9, 0x23EC},   // fast-forward ...
	{0x23F0, 0x23F3},   // alarm clock ...
	{0x25FD, 0x25FE},   // small squares
	{0x2614, 0x2615},   // umbrella, hot drink
	{0x2648, 0x2653},   // zodiac
	{0x26AA, 0x26AB},   // circles
	{0x26BD, 0x26BE},   // football, baseball
	{0x26C4, 0x26C5},   // snowman, sun behind cloud
	{0x26F2, 0x26F5},   // fountain ...
	{0x26FA, 0x26FD},   // tent ...
	{0x2705, 0x2705},   // check mark
	{0x270A, 0x270B},   // fists
	{0x2728, 0x2728},   // sparkles
	{0x274C, 0x274C},   // cross mark
	{0x2753, 0x2755},   // question marks
	{0x2795, 0x2797},   // plus, minus, divide
	{0x2B1B, 0x2B1C},   // large squares
	{0x2B50, 0x2B50},   // star
	{0x2E80, 0x303E},   // CJK radicals, punctuation
	{0x3041, 0x33FF},   // Japanese kana, CJK symbols
	{0x3400, 0x4DBF},   // CJK
	{0x4E00, 0x9FFF},   // CJK
	{0xA000, 0xA4CF},   // Yi
	{0xAC00, 0xD7A3},   // Korean syllables
	{0xF900, 0xFAFF},   // CJK
	{0xFE30, 0xFE4F},   // CJK forms
	{0xFF00, 0xFF60},   // full-width letters
	{0xFFE0, 0xFFE6},   // full-width signs
	{0x1F004, 0x1F004}, // mahjong
	{0x1F0CF, 0x1F0CF}, // joker
	{0x1F18E, 0x1F18E}, // AB button
	{0x1F191, 0x1F19A}, // squared words
	{0x1F200, 0x1F251}, // squared CJK
	{0x1F300, 0x1F64F}, // most emoji: weather, food, faces, ...
	{0x1F680, 0x1F6FF}, // transport, places
	{0x1F7E0, 0x1F7EB}, // colored circles and squares
	{0x1F90C, 0x1F9FF}, // more faces, people, animals
	{0x1FA70, 0x1FAFF}, // newer emoji
	{0x20000, 0x3FFFD}, // more CJK
}

// cutToWidth shortens text to at most width columns, ending with "…" when
// something was cut off.
func cutToWidth(text string, width int) string {
	if textWidth(text) <= width {
		return text
	}
	if width <= 0 {
		return ""
	}
	cut := ""
	used := 0
	for _, letter := range text {
		w := letterWidth(letter)
		if used+w > width-1 { // keep one column for the …
			break
		}
		cut += string(letter)
		used += w
	}
	return cut + "…"
}
