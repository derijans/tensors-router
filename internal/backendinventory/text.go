package backendinventory

import (
	"strings"
	"unicode"
)

func singleLine(value string, maximumLength int) string {
	return shortened(strings.TrimSpace(withoutControlCharacters(value, "")), maximumLength)
}

func multipleLines(value string, maximumLength int) string {
	return shortened(strings.TrimSpace(withoutControlCharacters(value, "\n\t")), maximumLength)
}

func withoutControlCharacters(value string, allowed string) string {
	return strings.Map(func(character rune) rune {
		if strings.ContainsRune(allowed, character) {
			return character
		}
		if unicode.IsControl(character) || unicode.Is(unicode.Cf, character) || character == unicode.ReplacementChar {
			return -1
		}
		return character
	}, strings.ToValidUTF8(value, ""))
}

const keptEndingLength = 20

func shortenedInTheMiddle(value string, maximumLength int) string {
	characters := []rune(value)
	if len(characters) <= maximumLength {
		return value
	}
	return string(characters[:maximumLength-keptEndingLength]) + string(characters[len(characters)-keptEndingLength:])
}

func shortened(value string, maximumLength int) string {
	characters := []rune(value)
	if len(characters) <= maximumLength {
		return value
	}
	return string(characters[:maximumLength])
}
