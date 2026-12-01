// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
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
		{"repeated end markers", "a: 1\n...\n...\n", []string{"a: 1\n...\n"}},
		{"repeated end markers before a document", "a: 1\n...\n...\nb: 2\n", []string{"a: 1\n...\n", "\n\n\nb: 2\n"}},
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

func TestYAMLDecodeAllFunction_Kubernetes(t *testing.T) {
	// Document 0 is a Helm comment-only document, so docs[1] is the ConfigMap. The count proves that the
	// result is known at plan time. terraform-plugin-testing cannot read for_each resources from state.
	config := `
locals {
  docs    = provider::swiss-knife::yaml_decode_all("---\n# Source: demo/templates/empty.yaml\n---\napiVersion: v1\nkind: Namespace\nmetadata:\n  name: demo\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: settings\ndata:\n  app.yaml: |\n    a: 1\n    ---\n    b: 2\n")
  by_name = { for m in local.docs : "${m.kind}/${m.metadata.name}" => m }
}

resource "terraform_data" "doc" {
  count = length(local.by_name)
  input = keys(local.by_name)[count.index]
}

output "test" {
  value = {
    keys   = terraform_data.doc[*].output
    config = local.docs[1].data["app.yaml"]
  }
}
`
	outputTest(t, config, knownvalue.ObjectExact(map[string]knownvalue.Check{
		"keys":   knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("ConfigMap/settings"), knownvalue.StringExact("Namespace/demo")}),
		"config": knownvalue.StringExact("a: 1\n---\nb: 2\n"),
	}))
}

func TestYAMLDecodeAllFunction_NonKubernetes(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::yaml_decode_all("apiVersion: kubeadm.k8s.io/v1beta4\nkind: ClusterConfiguration\nkubernetesVersion: v1.31.0\n---\n- a\n- b\n---\njust text\n")`),
		knownvalue.TupleExact([]knownvalue.Check{
			knownvalue.ObjectExact(map[string]knownvalue.Check{
				"apiVersion":        knownvalue.StringExact("kubeadm.k8s.io/v1beta4"),
				"kind":              knownvalue.StringExact("ClusterConfiguration"),
				"kubernetesVersion": knownvalue.StringExact("v1.31.0"),
			}),
			knownvalue.TupleExact([]knownvalue.Check{knownvalue.StringExact("a"), knownvalue.StringExact("b")}),
			knownvalue.StringExact("just text"),
		}),
	)
}

func TestYAMLDecodeAllFunction_EmptyAndNullDocuments(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::yaml_decode_all("---\n---\n~\n---\na: 1\n...\n# trailing comment\n")`),
		knownvalue.TupleExact([]knownvalue.Check{
			knownvalue.ObjectExact(map[string]knownvalue.Check{"a": knownvalue.Int64Exact(1)}),
		}),
	)
}

func TestYAMLDecodeAllFunction_EmptyInput(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::yaml_decode_all("")`), knownvalue.TupleExact([]knownvalue.Check{}))
}

func TestYAMLDecodeAllFunction_CommentOnlyInput(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::yaml_decode_all("# only a comment\n")`), knownvalue.TupleExact([]knownvalue.Check{}))
}

func TestYAMLDecodeAllFunction_LargeInteger(t *testing.T) {
	outputTest(t,
		outputConfig(`tostring(provider::swiss-knife::yaml_decode_all("big: 12345678901234567890123\n")[0].big)`),
		knownvalue.StringExact("12345678901234567890123"),
	)
}

// Pins the documented rule: a leading zero does not mean octal, unlike in kubectl.
func TestYAMLDecodeAllFunction_LeadingZeroIsDecimal(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::yaml_decode_all("defaultMode: 0644\n")[0].defaultMode`),
		knownvalue.Int64Exact(644),
	)
}

func TestYAMLDecodeAllFunction_MatchesYamldecode(t *testing.T) {
	// Older engines in CI ship older go-cty-yaml versions, so these inputs avoid merge keys and integer forms such as 0o17.
	config := `
locals {
  docs = [
    "a: 1\nnested:\n  list: [x, \"y\", 2.5]\n",
    "flag: on\nnothing: null\nempty_map: {}\nempty_list: []\n",
    "- 1\n- two\n",
    "plain text\n",
    "anchor: &v hello\nalias: *v\n",
  ]
}

output "test" {
  value = provider::swiss-knife::yaml_decode_all(join("---\n", local.docs)) == [for d in local.docs : yamldecode(d)]
}
`
	outputTest(t, config, knownvalue.Bool(true))
}

func TestYAMLDecodeAllFunction_InvalidDocument(t *testing.T) {
	errorTest(t,
		outputConfig(`provider::swiss-knife::yaml_decode_all("a: 1\n---\n---\nb: [1,\n")`),
		`(failed|parameter):\s+document\s+3:\s+on\s+line\s+4,\s+column\s+1:\s+did\s+not\s+find\s+expected\s+node\s+content`,
	)
}

func TestYAMLDecodeAllFunction_NullArgument(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::yaml_decode_all(null)`), `argument must not be null`)
}

func TestYAMLDecodeAllFunction_UnknownArgument(t *testing.T) {
	outputTest(t,
		unknownConfig(`provider::swiss-knife::yaml_decode_all(terraform_data.test.output)`),
		knownvalue.TupleExact([]knownvalue.Check{knownvalue.StringExact("late-boom")}),
	)
}

func TestYAMLDecodeAllFunction_SensitiveArgument(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::yaml_decode_all(sensitive("a: 1\n"))`), `Output\s+refers\s+to\s+sensitive\s+values`)
}
