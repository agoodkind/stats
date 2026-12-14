package render

import "unicode"

// Approximate glyph widths, as a share of the font size, for the sans-serif
// fonts in the card styles. SVG text does not wrap or shorten itself, and the
// generator must estimate the width before it writes the text.
const (
	narrowGlyph    = 0.34
	lowercaseGlyph = 0.57
	uppercaseGlyph = 0.70
	wideGlyph      = 0.90
	ellipsis       = '…'
)

// fitText shortens value to the given width and ends shortened text with an
// ellipsis.
func fitText(value string, fontSize float64, width float64) string {
	total := 0.0
	cut := 0
	runes := []rune(value)

	for index, glyph := range runes {
		total += glyphWidth(glyph) * fontSize
		if total+glyphWidth(ellipsis)*fontSize <= width {
			cut = index + 1
		}
	}

	if total <= width {
		return value
	}

	return string(runes[:cut]) + string(ellipsis)
}

func glyphWidth(glyph rune) float64 {
	switch glyph {
	case 'i', 'j', 'l', 'f', 't', 'r', 'I', ' ', '.', ',', ':', ';', '\'', '!', '|', '(', ')', '-':
		return narrowGlyph
	case 'm', 'w', 'M', 'W', '@', '%', ellipsis:
		return wideGlyph
	}

	if glyph > unicode.MaxLatin1 {
		return 1
	}

	if unicode.IsUpper(glyph) {
		return uppercaseGlyph
	}

	return lowercaseGlyph
}
