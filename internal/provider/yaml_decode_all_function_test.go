// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"slices"
	"testing"
)

func TestSplitYAMLDocuments(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"single document", "a: 1\n", []string{"a: 1\n"}},
		{"leading and trailing markers", "---\na: 1\n---\nb: 2\n---\n", []string{"---\na: 1\n", "\n\n---\nb: 2\n", "\n\n\n\n---\n"}},
		{
			"helm comment-only documents",
			"---\n# Source: c/templates/a.yaml\n---\n# Source: c/templates/b.yaml\nkind: A\n",
			[]string{"---\n# Source: c/templates/a.yaml\n", "\n\n---\n# Source: c/templates/b.yaml\nkind: A\n"},
		},
		{"document end marker", "a: 1\n...\nb: 2\n", []string{"a: 1\n...\n", "\n\nb: 2\n"}},
		{"comment between end and start markers", "a: 1\n...\n# c\n---\nb: 2\n", []string{"a: 1\n...\n", "\n\n# c\n---\nb: 2\n"}},
		{"indented marker inside block scalar", "--- |\n  x\n  ---\n  y\n", []string{"--- |\n  x\n  ---\n  y\n"}},
		{"marker prefix in a value", "---foo\n", []string{"---foo\n"}},
		{"marker with a comment", "a: 1\n--- # next\nb: 2\n", []string{"a: 1\n", "\n--- # next\nb: 2\n"}},
		{"CRLF line ends", "a: 1\r\n---\r\nb: 2\r\n", []string{"a: 1\r\n", "\n---\r\nb: 2\r\n"}},
		{"directive", "%YAML 1.1\n---\na: 1\n", []string{"%YAML 1.1\n---\na: 1\n"}},
		{"byte order mark", "\xef\xbb\xbf# header\n---\na: 1\n", []string{"# header\n---\na: 1\n"}},
		{"trailing comment after end marker", "a: 1\n...\n# trailing\n", []string{"a: 1\n...\n"}},
		{"empty input", "", nil},
		{"comment-only input", "# only a comment\n\n", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := splitYAMLDocuments(tc.src)
			if !slices.Equal(got, tc.want) {
				t.Errorf("splitYAMLDocuments(%q)\n got: %q\nwant: %q", tc.src, got, tc.want)
			}
		})
	}
}
