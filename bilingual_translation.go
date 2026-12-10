package main

import (
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// Pair native Markdown blocks without rewriting or duplicating unchanged
// code, diagrams, definitions, or other non-prose blocks. If a provider
// returns structurally different Markdown, show the full documents separately.
func bilingualMarkdown(original, translated string) (string, bool) {
	src, dst := parser.Parse(original), parser.Parse(translated)
	if src.Len() != dst.Len() {
		return "", false
	}
	for i := 1; i < src.Len(); i++ {
		a, b := src.Block(i), dst.Block(i)
		if a.Kind != b.Kind || a.Parent != b.Parent || a.Next != b.Next || a.Level != b.Level {
			return "", false
		}
	}
	var out strings.Builder
	pos := 0
	for i := range src.Children(0) {
		a, b := src.Block(i), dst.Block(i)
		if a.Start < pos || a.End < a.Start || a.End > len(original) ||
			b.Start < 0 || b.End < b.Start || b.End > len(translated) {
			return "", false
		}
		aEnd, bEnd := markdownBlockLineEnd(original, a.End), markdownBlockLineEnd(translated, b.End)
		out.WriteString(original[pos:aEnd])
		pos = aEnd
		switch a.Kind {
		case parser.Paragraph, parser.Heading, parser.List, parser.Quote, parser.Table:
			one := strings.TrimRight(original[a.Start:aEnd], "\r\n")
			two := strings.TrimRight(translated[b.Start:bEnd], "\r\n")
			if one != two {
				out.WriteString("\n\n")
				out.WriteString(two)
				out.WriteString("\n\n")
			}
		}
	}
	out.WriteString(original[pos:])
	return out.String(), true
}

// Some parser ranges end at the last content character, before table pipes
// or a closing marker on the same physical line.
func markdownBlockLineEnd(source string, end int) int {
	if end == len(source) || end > 0 && source[end-1] == '\n' {
		return end
	}
	if i := strings.IndexByte(source[end:], '\n'); i >= 0 {
		return end + i + 1
	}
	return len(source)
}
