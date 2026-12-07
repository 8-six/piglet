package editor

import "unicode/utf16"

// units counts the UTF-16 code units of runes.
func units(runes []rune) int { return len(utf16.Encode(runes)) }

// units16 is the UTF-16 code units of runes.
func units16(runes []rune) []uint16 { return utf16.Encode(runes) }

// utf16Units is the UTF-16 code units of s.
func utf16Units(s string) []uint16 { return units16([]rune(s)) }
