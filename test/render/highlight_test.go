package render_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/render/highlight"
)

// keeps nói vì sao tokens không giữ lời hứa của gói với source; "" khi giữ.
func keeps(source string, tokens []highlight.Token) string {
	joined, last, text := strings.Builder{}, highlight.Kind(255), utf8.ValidString(source)
	for _, token := range tokens {
		switch {
		case token.Text == "":
			return "an empty token"
		case token.Kind == last:
			return "two neighbors of one kind"
		case token.Kind != highlight.Plain && strings.Trim(token.Text, " \t\n\r\f\v") == "":
			return "whitespace with a kind"
		case text && !utf8.ValidString(token.Text):
			return "a character cut in half"
		}
		last = token.Kind
		joined.WriteString(token.Text)
	}
	if joined.String() != source {
		return "the tokens are not the source"
	}
	return ""
}

// Mọi ngôn ngữ, với mọi chữ mở mà không đóng, từng cặp: chữ không mất, không lặp.
func TestHighlightKeepsTheSource(t *testing.T) {
	pieces := strings.Split("\x00 |\n|\r\n|\xff|\xe2\x82|Tiếng Việt|😀|\"|'|`|\\|\"\\|\"\"\"|/*|*/|//|#|<!--|-->|<#|#>|{{|}}|${|${`|$(|@(|@{|$|<|>|</|<a|<a b=|<a b=\"|<script>|</script>|<style>|<!DOCTYPE|<?|&amp;|(|)|[|]|{|}|/a/|/[|=>|?.|0x|1e+|1.|<<EOF\n|EOF|@\"|\"@|@'|a|if|function|true|: | = ", "|")
	for _, language := range highlight.Languages() {
		for _, a := range pieces {
			for _, b := range pieces {
				if problem := keeps(a+b, highlight.Tokenize(language, a+b)); problem != "" {
					t.Errorf("%s %q: %s", language, a+b, problem)
				}
			}
		}
	}
}

// Đọc một chữ mở lặp lại nhiều lần vẫn mất thời gian theo độ dài: 256 KB trong một giây, chỗ một cách đọc bình phương mất
// nhiều phút.
func TestHighlightIsLinear(t *testing.T) {
	for _, language := range highlight.Languages() {
		for _, piece := range strings.Split("<<EOF\n|{{|${`|<a b=\"|/*|\"|(|{|$(|@\"\n|/|<script>|<!--|a<", "|") {
			source, begun := strings.Repeat(piece, 256<<10/len(piece)), time.Now()
			if problem := keeps(source, highlight.Tokenize(language, source)); problem != "" || time.Since(begun) > time.Second {
				t.Errorf("%s %q: %s %v", language, piece, problem, time.Since(begun))
			}
		}
	}
	long := strings.Repeat("1 ", highlight.MaximumSourceSize)
	if tokens := highlight.Tokenize("work", long); len(tokens) != 1 || tokens[0].Text != long {
		t.Error("a source too long comes back plain")
	}
}

// Mẫu của mỗi ngôn ngữ đọc ra đúng các loại chữ đã ghi cạnh nó.
func TestHighlightSamples(t *testing.T) {
	for _, language := range highlight.Languages() {
		text, err := os.ReadFile(filepath.Join("highlight", language+".txt"))
		if err != nil {
			t.Error(err)
			continue
		}
		source, want, _ := strings.Cut(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n=====\n")
		var got strings.Builder
		for _, token := range highlight.Tokenize(language, source) {
			if token.Kind != highlight.Plain {
				got.WriteString(token.Kind.String() + " " + strings.ReplaceAll(token.Text, "\n", "⏎") + "\n")
			}
		}
		if got.String() != want {
			t.Errorf("%s: got\n%s", language, got.String())
		}
	}
}
