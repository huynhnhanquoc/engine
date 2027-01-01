package highlight

import (
	"maps"
	"slices"
)

// Token is one run of source and what it is. Text is always a slice of the
// source passed to Tokenize, so tokens cost no copy of the code.
type Token struct {
	Kind Kind
	Text string
}

// tokenizer reads a whole source through a scanner. It only ever says "up to
// here is a <kind>"; the scanner cuts the text, so a tokenizer cannot lose,
// duplicate or reorder a byte. Whatever it leaves unread becomes plain text.
type tokenizer func(scan *scanner)

// registry maps each language= value to its tokenizer. Full names only.
//
// Filled in init rather than as a literal so a tokenizer may look another one up
// here (html embedding css) without an initialization cycle.
var registry map[string]tokenizer

func init() {
	registry = map[string]tokenizer{
		"bash":       tokenizeBash,
		"css":        tokenizeCSS,
		"html":       tokenizeHTML,
		"javascript": tokenizeJavaScript,
		"json":       tokenizeJSON,
		"powershell": tokenizePowerShell,
		"text":       tokenizeText,
		"typescript": tokenizeTypeScript,
		"ui":         tokenizeUI,
		"work":       tokenizeWork,
	}
}

// MaximumSourceSize is the longest source Tokenize colours, in bytes: the token
// list holds 24 bytes per token, and one page's code block must not take the
// memory every page shares.
const MaximumSourceSize = 1 << 20

// Tokenize splits source into tokens of one language. A language it does not
// have, and a source longer than MaximumSourceSize, come back as one plain token.
func Tokenize(language, source string) []Token {
	tokenize, known := registry[language]
	switch {
	case source == "":
		return nil
	case !known || len(source) > MaximumSourceSize:
		return []Token{{Kind: Plain, Text: source}}
	}
	// Code averages three to five bytes a token, so a quarter of the source is
	// room for most of it; output.grow takes it from there.
	out := &output{source: source, tokens: make([]Token, 0, len(source)/4+16)}
	scan := &scanner{source: source, out: out}
	tokenize(scan)
	scan.emitRest(Plain)
	return out.tokens
}

// Languages lists every language= value, sorted.
func Languages() []string { return slices.Sorted(maps.Keys(registry)) }
