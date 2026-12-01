// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"slices"
	"strings"
)

// splitYAMLDocuments cuts src into one part per YAML document. The YAML spec forbids a line that starts
// with "---" or "..." plus whitespace inside a document, so such a line is always a marker.
// Each part starts with one "\n" per input line before it, so decoder errors give line numbers in src.
// Parts with only comments and blank lines are left out.
func splitYAMLDocuments(src string) []string {
	var parts, part []string
	start := 0
	flush := func(next int) {
		if slices.ContainsFunc(part, isYAMLContent) {
			parts = append(parts, strings.Repeat("\n", start)+strings.Join(part, ""))
		}
		part, start = nil, next
	}

	lines := strings.SplitAfter(strings.TrimPrefix(src, "\xef\xbb\xbf"), "\n")
	for i, line := range lines {
		// Directives and comments before a "---" belong to the document it starts.
		if isYAMLMarker(line, "---") && slices.ContainsFunc(part, isYAMLBody) {
			flush(i)
		}
		part = append(part, line)
		if isYAMLMarker(line, "...") {
			flush(i + 1)
		}
	}
	flush(len(lines))
	return parts
}

func isYAMLMarker(line, marker string) bool {
	rest, ok := strings.CutPrefix(line, marker)
	return ok && (rest == "" || strings.IndexByte(" \t\r\n", rest[0]) >= 0)
}

// isYAMLContent reports whether line is more than a comment or blank space.
func isYAMLContent(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && !strings.HasPrefix(trimmed, "#")
}

// isYAMLBody reports whether line is content other than a directive.
func isYAMLBody(line string) bool {
	return isYAMLContent(line) && !strings.HasPrefix(line, "%")
}
