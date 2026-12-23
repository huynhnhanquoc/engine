package value

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// toUpperCase and toLowerCase as JavaScript gives them (from engine2, 18/11/2026; checked against node): Unicode's full case
// mappings, a character to as many as it maps to ("ß" is "SS", "ﬁ" "FI", "İ" lower "i̇"), and the final sigma of
// lowercase ("ΑΣ" is "ας"). Go's strings.ToUpper and strings.ToLower map one character to one, so "ß" stayed "ß".
// upperDifferences and lowerDifferences (below) hold what node gives where Go's one-to-one mapping differs, taken once from node v22.20.0 (Unicode
// 16.0) and kept as it is, so a character Unicode added after Go's tables maps as node maps it too. A text of ASCII alone takes Go's fast path; a
// byte of no character (a lone surrogate's) is kept as it is, as JavaScript keeps a lone surrogate.

// upperText is s.toUpperCase().
func upperText(s string) string {
	if isASCII(s) {
		return strings.ToUpper(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	for at := 0; at < len(s); {
		if c := s[at]; c < utf8.RuneSelf {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			b.WriteByte(c)
			at++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[at:])
		switch mapped, special := lookUp(&upperMarks, upperDifferences, r); {
		case r == utf8.RuneError && size == 1:
			b.WriteByte(s[at])
		case special:
			b.WriteString(mapped)
		default:
			b.WriteRune(unicode.ToUpper(r))
		}
		at += size
	}
	return b.String()
}

// lowerText is s.toLowerCase(): Σ is ς where it ends a word, a cased letter before it and none after it, the
// characters case ignores passed over both ways (Unicode's Final_Sigma), σ anywhere else.
func lowerText(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	for at := 0; at < len(s); {
		if c := s[at]; c < utf8.RuneSelf {
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			b.WriteByte(c)
			at++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[at:])
		switch mapped, special := lookUp(&lowerMarks, lowerDifferences, r); {
		case r == utf8.RuneError && size == 1:
			b.WriteByte(s[at])
		case r == 0x03A3 && finalSigma(s, at, at+size): // capital sigma
			b.WriteRune(0x03C2) // final sigma
		case special:
			b.WriteString(mapped)
		default:
			b.WriteRune(unicode.ToLower(r))
		}
		at += size
	}
	return b.String()
}

// upperMarks and lowerMarks mark the code points of the basic plane the tables hold, so a character is looked up in a
// map only where it may be: a lookup of each character made a text of Vietnamese two and a half times as slow to
// convert as Go's one-to-one mapping.
var upperMarks, lowerMarks = planeMarks(upperDifferences), planeMarks(lowerDifferences)

func planeMarks(table map[rune]string) (marks [0x10000 / 64]uint64) {
	for r := range table {
		if r <= 0xFFFF {
			marks[r>>6] |= 1 << (r & 63)
		}
	}
	return marks
}

// lookUp is what table maps r to, when it does.
func lookUp(marks *[0x10000 / 64]uint64, table map[rune]string, r rune) (string, bool) {
	if r <= 0xFFFF && marks[r>>6]&(1<<(r&63)) == 0 {
		return "", false
	}
	mapped, ok := table[r]
	return mapped, ok
}

// finalSigma reports whether the Σ at s[start:end] ends a word: a cased letter before it and none after it, each
// looked for past the characters case ignores.
func finalSigma(s string, start, end int) bool {
	before := false
	for at := start; at > 0; {
		r, size := utf8.DecodeLastRuneInString(s[:at])
		at -= size
		if caseIgnorable(r) {
			continue
		}
		before = cased(r)
		break
	}
	if !before {
		return false
	}
	for at := end; at < len(s); {
		r, size := utf8.DecodeRuneInString(s[at:])
		at += size
		if caseIgnorable(r) {
			continue
		}
		return !cased(r)
	}
	return true
}

// cased is Unicode's Cased: a lowercase letter, an uppercase one, a titlecase one, Other_Lowercase, Other_Uppercase.
func cased(r rune) bool {
	return unicode.IsLower(r) || unicode.IsUpper(r) || unicode.IsTitle(r) ||
		unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

// caseIgnorable is Unicode's Case_Ignorable: a nonspacing or enclosing mark, a format character, a modifier letter or
// symbol, or a character whose Word_Break is MidLetter, MidNumLet or Single_Quote.
func caseIgnorable(r rune) bool {
	switch r {
	// Word_Break MidLetter, MidNumLet and Single_Quote
	case 0x0027, 0x002E, 0x003A, 0x00B7, 0x0387, 0x055F, 0x05F4, 0x2018, 0x2019, 0x2024, 0x2027, 0xFE13, 0xFE52,
		0xFE55, 0xFF07, 0xFF0E, 0xFF1A:
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

// A fixed table, taken once from node v22.20.0 (ICU 77.1, Unicode 16.0) against Go's unicode 15.0.0: the case mappings
// node gives where Go's one-to-one mapping differs (upperText, lowerText above). Edited by hand when a Unicode version moves.

// upperDifferences and lowerDifferences are the code points whose toUpperCase and toLowerCase, as node gives them
// (Unicode's full mappings, SpecialCasing.txt's unconditional ones among them), are not what Go's one-to-one
// unicode.ToUpper and unicode.ToLower give: 129 and 28 of them (upperText, lowerText). Final sigma is finalSigma's rule.
var upperDifferences = map[rune]string{
	0x00DF:  "SS",
	0x0149:  "\u02BCN",
	0x019B:  "\uA7DC",
	0x01F0:  "J\u030C",
	0x0264:  "\uA7CB",
	0x0390:  "\u0399\u0308\u0301",
	0x03B0:  "\u03A5\u0308\u0301",
	0x0587:  "\u0535\u0552",
	0x1C8A:  "\u1C89",
	0x1E96:  "H\u0331",
	0x1E97:  "T\u0308",
	0x1E98:  "W\u030A",
	0x1E99:  "Y\u030A",
	0x1E9A:  "A\u02BE",
	0x1F50:  "\u03A5\u0313",
	0x1F52:  "\u03A5\u0313\u0300",
	0x1F54:  "\u03A5\u0313\u0301",
	0x1F56:  "\u03A5\u0313\u0342",
	0x1F80:  "\u1F08\u0399",
	0x1F81:  "\u1F09\u0399",
	0x1F82:  "\u1F0A\u0399",
	0x1F83:  "\u1F0B\u0399",
	0x1F84:  "\u1F0C\u0399",
	0x1F85:  "\u1F0D\u0399",
	0x1F86:  "\u1F0E\u0399",
	0x1F87:  "\u1F0F\u0399",
	0x1F88:  "\u1F08\u0399",
	0x1F89:  "\u1F09\u0399",
	0x1F8A:  "\u1F0A\u0399",
	0x1F8B:  "\u1F0B\u0399",
	0x1F8C:  "\u1F0C\u0399",
	0x1F8D:  "\u1F0D\u0399",
	0x1F8E:  "\u1F0E\u0399",
	0x1F8F:  "\u1F0F\u0399",
	0x1F90:  "\u1F28\u0399",
	0x1F91:  "\u1F29\u0399",
	0x1F92:  "\u1F2A\u0399",
	0x1F93:  "\u1F2B\u0399",
	0x1F94:  "\u1F2C\u0399",
	0x1F95:  "\u1F2D\u0399",
	0x1F96:  "\u1F2E\u0399",
	0x1F97:  "\u1F2F\u0399",
	0x1F98:  "\u1F28\u0399",
	0x1F99:  "\u1F29\u0399",
	0x1F9A:  "\u1F2A\u0399",
	0x1F9B:  "\u1F2B\u0399",
	0x1F9C:  "\u1F2C\u0399",
	0x1F9D:  "\u1F2D\u0399",
	0x1F9E:  "\u1F2E\u0399",
	0x1F9F:  "\u1F2F\u0399",
	0x1FA0:  "\u1F68\u0399",
	0x1FA1:  "\u1F69\u0399",
	0x1FA2:  "\u1F6A\u0399",
	0x1FA3:  "\u1F6B\u0399",
	0x1FA4:  "\u1F6C\u0399",
	0x1FA5:  "\u1F6D\u0399",
	0x1FA6:  "\u1F6E\u0399",
	0x1FA7:  "\u1F6F\u0399",
	0x1FA8:  "\u1F68\u0399",
	0x1FA9:  "\u1F69\u0399",
	0x1FAA:  "\u1F6A\u0399",
	0x1FAB:  "\u1F6B\u0399",
	0x1FAC:  "\u1F6C\u0399",
	0x1FAD:  "\u1F6D\u0399",
	0x1FAE:  "\u1F6E\u0399",
	0x1FAF:  "\u1F6F\u0399",
	0x1FB2:  "\u1FBA\u0399",
	0x1FB3:  "\u0391\u0399",
	0x1FB4:  "\u0386\u0399",
	0x1FB6:  "\u0391\u0342",
	0x1FB7:  "\u0391\u0342\u0399",
	0x1FBC:  "\u0391\u0399",
	0x1FC2:  "\u1FCA\u0399",
	0x1FC3:  "\u0397\u0399",
	0x1FC4:  "\u0389\u0399",
	0x1FC6:  "\u0397\u0342",
	0x1FC7:  "\u0397\u0342\u0399",
	0x1FCC:  "\u0397\u0399",
	0x1FD2:  "\u0399\u0308\u0300",
	0x1FD3:  "\u0399\u0308\u0301",
	0x1FD6:  "\u0399\u0342",
	0x1FD7:  "\u0399\u0308\u0342",
	0x1FE2:  "\u03A5\u0308\u0300",
	0x1FE3:  "\u03A5\u0308\u0301",
	0x1FE4:  "\u03A1\u0313",
	0x1FE6:  "\u03A5\u0342",
	0x1FE7:  "\u03A5\u0308\u0342",
	0x1FF2:  "\u1FFA\u0399",
	0x1FF3:  "\u03A9\u0399",
	0x1FF4:  "\u038F\u0399",
	0x1FF6:  "\u03A9\u0342",
	0x1FF7:  "\u03A9\u0342\u0399",
	0x1FFC:  "\u03A9\u0399",
	0xA7CD:  "\uA7CC",
	0xA7DB:  "\uA7DA",
	0xFB00:  "FF",
	0xFB01:  "FI",
	0xFB02:  "FL",
	0xFB03:  "FFI",
	0xFB04:  "FFL",
	0xFB05:  "ST",
	0xFB06:  "ST",
	0xFB13:  "\u0544\u0546",
	0xFB14:  "\u0544\u0535",
	0xFB15:  "\u0544\u053B",
	0xFB16:  "\u054E\u0546",
	0xFB17:  "\u0544\u053D",
	0x10D70: "\U00010D50",
	0x10D71: "\U00010D51",
	0x10D72: "\U00010D52",
	0x10D73: "\U00010D53",
	0x10D74: "\U00010D54",
	0x10D75: "\U00010D55",
	0x10D76: "\U00010D56",
	0x10D77: "\U00010D57",
	0x10D78: "\U00010D58",
	0x10D79: "\U00010D59",
	0x10D7A: "\U00010D5A",
	0x10D7B: "\U00010D5B",
	0x10D7C: "\U00010D5C",
	0x10D7D: "\U00010D5D",
	0x10D7E: "\U00010D5E",
	0x10D7F: "\U00010D5F",
	0x10D80: "\U00010D60",
	0x10D81: "\U00010D61",
	0x10D82: "\U00010D62",
	0x10D83: "\U00010D63",
	0x10D84: "\U00010D64",
	0x10D85: "\U00010D65",
}

var lowerDifferences = map[rune]string{
	0x0130:  "i\u0307",
	0x1C89:  "\u1C8A",
	0xA7CB:  "\u0264",
	0xA7CC:  "\uA7CD",
	0xA7DA:  "\uA7DB",
	0xA7DC:  "\u019B",
	0x10D50: "\U00010D70",
	0x10D51: "\U00010D71",
	0x10D52: "\U00010D72",
	0x10D53: "\U00010D73",
	0x10D54: "\U00010D74",
	0x10D55: "\U00010D75",
	0x10D56: "\U00010D76",
	0x10D57: "\U00010D77",
	0x10D58: "\U00010D78",
	0x10D59: "\U00010D79",
	0x10D5A: "\U00010D7A",
	0x10D5B: "\U00010D7B",
	0x10D5C: "\U00010D7C",
	0x10D5D: "\U00010D7D",
	0x10D5E: "\U00010D7E",
	0x10D5F: "\U00010D7F",
	0x10D60: "\U00010D80",
	0x10D61: "\U00010D81",
	0x10D62: "\U00010D82",
	0x10D63: "\U00010D83",
	0x10D64: "\U00010D84",
	0x10D65: "\U00010D85",
}
