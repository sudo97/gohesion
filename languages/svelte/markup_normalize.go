package svelte

import (
	"bytes"
	"strings"
)

// normalizeMarkup rewrites the template syntax the Svelte grammar does not
// recognise into equivalent syntax it does. Every rewrite keeps the length of
// the source, so node positions stay those of the original file.
//
//   - `{@attach expr}` becomes `{        expr}`, which the grammar reads as an
//     attribute holding an expression.
//   - Quotes, braces and slashes inside a regex literal become dots. The grammar
//     would otherwise read them as the start of a string or a comment.
//   - `as` in a type assertion inside an `{#each}` header becomes blank. The
//     grammar would otherwise take the first one for the end of the collection.
func normalizeMarkup(src []byte) []byte {
	n := markupNormalizer{src: src, out: append([]byte(nil), src...)}
	for pos := 0; pos < len(src); {
		pos = n.step(pos)
	}
	return n.out
}

type markupNormalizer struct {
	src []byte
	out []byte
}

func (n *markupNormalizer) step(pos int) int {
	if end, ok := skipNonMarkup(n.src, pos); ok {
		return end
	}
	if n.src[pos] != '{' {
		return pos + 1
	}

	scan := scanMustache(n.src, pos)
	if !scan.closed {
		return pos + 1
	}
	n.apply(scan, pos)
	return scan.end
}

func (n *markupNormalizer) apply(scan mustacheScan, start int) {
	for _, literal := range scan.regexes {
		for i := literal.start + 1; i < literal.end-1; i++ {
			if strings.IndexByte("\"'`{}/", n.src[i]) >= 0 {
				n.out[i] = '.'
			}
		}
	}

	body := skipSpace(n.src, start+1)
	switch {
	case hasWordAt(n.src, body, "@attach"):
		blank(n.out, body, len("@attach"))
	case hasWordAt(n.src, body, "#each"):
		for _, assertion := range scan.typeAssertions() {
			blank(n.out, assertion, len("as"))
		}
	}
}

func blank(out []byte, start int, length int) {
	for i := start; i < start+length; i++ {
		out[i] = ' '
	}
}

// skipNonMarkup steps over a comment, a script or a style, whose content is not
// template syntax.
func skipNonMarkup(src []byte, pos int) (int, bool) {
	if src[pos] != '<' {
		return 0, false
	}
	for _, raw := range []struct{ open, close string }{
		{"<!--", "-->"},
		{"<script", "</script"},
		{"<style", "</style"},
	} {
		if !bytes.HasPrefix(src[pos:], []byte(raw.open)) {
			continue
		}
		next := pos + len(raw.open)
		if raw.open != "<!--" && next < len(src) && isWordByte(src[next]) {
			continue
		}
		length := bytes.Index(src[next:], []byte(raw.close))
		if length < 0 {
			return len(src), true
		}
		return next + length + len(raw.close), true
	}
	return 0, false
}

type byteRange struct{ start, end int }

type asKeyword struct {
	pos    int
	nested bool
}

// mustacheScan is what one `{...}` in the markup contains.
type mustacheScan struct {
	end     int
	closed  bool
	regexes []byteRange
	as      []asKeyword
}

// typeAssertions lists the `as` keywords of an `{#each}` header other than the
// one that separates the collection from its parameter: the last one outside
// any bracket.
func (s mustacheScan) typeAssertions() []int {
	separator := -1
	for i, keyword := range s.as {
		if !keyword.nested {
			separator = i
		}
	}

	out := make([]int, 0, len(s.as))
	for i, keyword := range s.as {
		if i != separator {
			out = append(out, keyword.pos)
		}
	}
	return out
}

// regexPrecedingWords are the words after which a slash starts a regex literal
// rather than a division.
var regexPrecedingWords = map[string]struct{}{
	"return": {}, "typeof": {}, "case": {}, "in": {}, "of": {}, "void": {}, "delete": {}, "await": {},
	"if": {}, "each": {}, "key": {}, "html": {}, "render": {}, "attach": {},
}

// scanMustache reads the JavaScript expression between the brace at start and
// the brace that closes it.
func scanMustache(src []byte, start int) mustacheScan {
	scan := mustacheScan{}
	depth := 0
	// A slash directly after the opening brace closes a block: `{/if}`.
	regexAllowed := false

	for pos := start + 1; pos < len(src); {
		ch := src[pos]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			pos++
			continue
		case ch == '\'' || ch == '"':
			pos = skipQuoted(src, pos)
			regexAllowed = false
		case ch == '`':
			var nested []byteRange
			pos, nested = skipTemplateLiteral(src, pos)
			scan.regexes = append(scan.regexes, nested...)
			regexAllowed = false
		case bytes.HasPrefix(src[pos:], []byte("/*")):
			pos = skipPast(src, pos+2, "*/")
		case bytes.HasPrefix(src[pos:], []byte("//")):
			pos = skipPast(src, pos, "\n")
		case ch == '/' && regexAllowed:
			end, ok := skipRegex(src, pos)
			if ok {
				scan.regexes = append(scan.regexes, byteRange{pos, end})
			}
			pos = end
			regexAllowed = !ok
		case isWordByte(ch):
			end := pos
			for end < len(src) && isWordByte(src[end]) {
				end++
			}
			word := string(src[pos:end])
			if word == "as" && isSpaceAt(src, pos-1) && isSpaceAt(src, end) {
				scan.as = append(scan.as, asKeyword{pos: pos, nested: depth > 0})
			}
			_, regexAllowed = regexPrecedingWords[word]
			pos = end
		case ch == '}' && depth == 0:
			scan.end = pos + 1
			scan.closed = true
			return scan
		default:
			switch ch {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			}
			regexAllowed = ch != ')' && ch != ']' && ch != '}' && ch != '.'
			pos++
		}
	}
	return scan
}

func skipQuoted(src []byte, start int) int {
	for pos := start + 1; pos < len(src); pos++ {
		switch src[pos] {
		case '\\':
			pos++
		case src[start], '\n':
			return pos + 1
		}
	}
	return len(src)
}

// skipTemplateLiteral returns the position after the literal and the regex
// literals inside its `${...}` parts.
func skipTemplateLiteral(src []byte, start int) (int, []byteRange) {
	var regexes []byteRange
	for pos := start + 1; pos < len(src); pos++ {
		switch src[pos] {
		case '\\':
			pos++
		case '`':
			return pos + 1, regexes
		case '$':
			if pos+1 >= len(src) || src[pos+1] != '{' {
				continue
			}
			nested := scanMustache(src, pos+1)
			if !nested.closed {
				return len(src), regexes
			}
			regexes = append(regexes, nested.regexes...)
			pos = nested.end - 1
		}
	}
	return len(src), regexes
}

// skipRegex returns the position after a regex literal, or the position after
// the slash and false when the slash does not start one.
func skipRegex(src []byte, start int) (int, bool) {
	inClass := false
	for pos := start + 1; pos < len(src); pos++ {
		switch src[pos] {
		case '\\':
			pos++
		case '\n':
			return start + 1, false
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				return pos + 1, true
			}
		}
	}
	return start + 1, false
}

func skipPast(src []byte, pos int, marker string) int {
	length := bytes.Index(src[pos:], []byte(marker))
	if length < 0 {
		return len(src)
	}
	return pos + length + len(marker)
}

func skipSpace(src []byte, pos int) int {
	for isSpaceAt(src, pos) {
		pos++
	}
	return pos
}

func isSpaceAt(src []byte, pos int) bool {
	return pos >= 0 && pos < len(src) && strings.IndexByte(" \t\r\n", src[pos]) >= 0
}

func hasWordAt(src []byte, pos int, word string) bool {
	if !bytes.HasPrefix(src[pos:], []byte(word)) {
		return false
	}
	end := pos + len(word)
	return end >= len(src) || !isWordByte(src[end])
}

func isWordByte(ch byte) bool {
	return ch == '_' || ch == '$' || ch >= 0x80 ||
		(ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
}
