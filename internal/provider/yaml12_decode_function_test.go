// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"math/big"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

func TestYAML12DecodeScalars(t *testing.T) {
	num := func(s string) attr.Value {
		f, _, err := big.ParseFloat(s, 10, 512, big.ToNearestEven)
		if err != nil {
			t.Fatal(err)
		}
		return types.NumberValue(f)
	}
	str := types.StringValue
	cases := []struct {
		src  string
		want attr.Value
	}{
		// YAML 1.1 booleans stay strings.
		{"yes", str("yes")}, {"No", str("No")}, {"NO", str("NO")}, {"on", str("on")}, {"OFF", str("OFF")}, {"y", str("y")}, {"n", str("n")},
		{"true", types.BoolValue(true)}, {"True", types.BoolValue(true)}, {"TRUE", types.BoolValue(true)},
		{"false", types.BoolValue(false)}, {"False", types.BoolValue(false)}, {"FALSE", types.BoolValue(false)},
		{"tRUE", str("tRUE")},
		{"~", types.DynamicNull()}, {"null", types.DynamicNull()}, {"Null", types.DynamicNull()}, {"NULL", types.DynamicNull()}, {"nULL", str("nULL")},
		{"0644", num("644")}, {"-12", num("-12")}, {"+12", num("12")},
		{"0o644", num("420")}, {"0x1F", num("31")}, {"0xff", num("255")},
		{"0b101", str("0b101")}, {"1_000", str("1_000")}, {"0O644", str("0O644")}, {"-0x1F", str("-0x1F")},
		{"1.5", num("1.5")}, {"1e3", num("1000")}, {"-.5", num("-0.5")}, {"2.", num("2")}, {"6.02E+23", num("6.02e23")},
		{"12345678901234567890123", num("12345678901234567890123")},
		{"2024-01-01", str("2024-01-01")}, {"1:20", str("1:20")}, {"0.1.2", str("0.1.2")},
		{`"123"`, str("123")}, {"'true'", str("true")}, {"|\n  yes\n", str("yes\n")},
		{"!!str 123", str("123")}, {"!!str", str("")}, {"!!int 0x10", num("16")}, {"!!float 1", num("1")}, {"!!bool true", types.BoolValue(true)},
		{"!!null ~", types.DynamicNull()}, {`!!int "7"`, num("7")}, {"! 12", str("12")},
		{"!<tag:yaml.org,2002:str> 5", str("5")},
	}
	for _, tc := range cases {
		t.Run(tc.src, func(t *testing.T) {
			got, err := decodeYAML12(context.Background(), tc.src)
			if err != nil {
				t.Fatalf("decodeYAML12(%q): %v", tc.src, err)
			}
			if !got.Equal(tc.want) {
				t.Errorf("decodeYAML12(%q) = %s, want %s", tc.src, got, tc.want)
			}
		})
	}
}

func TestYAML12DecodeInfinity(t *testing.T) {
	for _, src := range []string{".inf", ".Inf", ".INF", "+.inf", "-.inf"} {
		got, err := decodeYAML12(context.Background(), src)
		if err != nil {
			t.Fatalf("decodeYAML12(%q): %v", src, err)
		}
		n, ok := got.(types.Number)
		if !ok {
			t.Fatalf("decodeYAML12(%q) = %s, want a number", src, got)
		}
		f := n.ValueBigFloat()
		if !f.IsInf() || f.Signbit() != strings.HasPrefix(src, "-") {
			t.Errorf("decodeYAML12(%q) = %s, want an infinity with the same sign", src, f)
		}
	}
}

func TestYAML12DecodeStructures(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"empty input", "", "<null>"},
		{"comment-only input", "# nothing\n", "<null>"},
		{"empty map and list", "a: {}\nb: []\n", `{"a":{},"b":[]}`},
		{"nested", "a:\n  - x: 1\n  - [no, null]\n", `{"a":[{"x":1},["no",<null>]]}`},
		{"keys keep their text", "1: a\ntrue: b\n0x1F: c\nno: d\n", `{"0x1F":"c","1":"a","no":"d","true":"b"}`},
		{"alias", "a: &v [1, 2]\nb: *v\n", `{"a":[1,2],"b":[1,2]}`},
		{"alias key", "k: &k name\n*k : v\n", `{"k":"name","name":"v"}`},
		{"merge key", "base: &b {x: 1, y: 1}\nd:\n  <<: *b\n  y: 2\n", `{"base":{"x":1,"y":1},"d":{"x":1,"y":2}}`},
		{"explicit key before merge key wins", "b: &b {x: 1}\nd: {x: 2, <<: *b}\n", `{"b":{"x":1},"d":{"x":2}}`},
		{"earlier merge source wins", "a: &a {x: a}\nb: &b {x: b, y: b}\nd:\n  <<: [*a, *b]\n", `{"a":{"x":"a"},"b":{"x":"b","y":"b"},"d":{"x":"a","y":"b"}}`},
		{"inline merge map", "d:\n  <<: {x: 1}\n", `{"d":{"x":1}}`},
		{"quoted merge key is a plain key", "\"<<\": 1\n", `{"<<":1}`},
		{"yaml 1.2 directive", "%YAML 1.2\n---\na: yes\n", `{"a":"yes"}`},
		{"yaml 1.2 directive after a comment", "# c\n%YAML   1.2 # c\n--- 0644\n", `644`},
		{"yaml 1.1 directive", "%YAML 1.1\n---\na: yes\n", `{"a":"yes"}`},
		{"document end marker", "a: 1\n...\n", `{"a":1}`},
		{"byte order mark", "\xef\xbb\xbfa: 1\n", `{"a":1}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeYAML12(context.Background(), tc.src)
			if err != nil {
				t.Fatalf("decodeYAML12(%q): %v", tc.src, err)
			}
			if got.String() != tc.want {
				t.Errorf("decodeYAML12(%q)\n got: %s\nwant: %s", tc.src, got, tc.want)
			}
		})
	}
}

func TestYAML12DecodeErrors(t *testing.T) {
	bomb := "a: &a [x, x, x, x, x, x, x, x, x, x]\n"
	for _, c := range "bcdefghi" {
		prev := string(c - 1)
		bomb += string(c) + ": &" + string(c) + " [" + strings.Repeat("*"+prev+", ", 9) + "*" + prev + "]\n"
	}
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"syntax error", "a: [1,\n", "line 2: did not find expected node content"},
		{"two documents", "a: 1\n---\nb: 2\n", "the input holds more than one YAML document"},
		{"trailing document marker", "a: 1\n---\n", "the input holds more than one YAML document"},
		{"duplicate key", "a: 1\nb: 2\na: 3\n", `line 3, column 1: the key "a" is already defined`},
		{"duplicate key text", "1: a\n01: b\n\"1\": c\n", `line 3, column 1: the key "1" is already defined`},
		{"map key", "? {a: 1}\n: v\n", "line 1, column 3: a map key must be a scalar"},
		{"custom tag", "x: !Ref foo\n", `line 1, column 4: the tag "!Ref" is not supported`},
		{"binary tag", "x: !!binary aGk=\n", `line 1, column 4: the tag "!!binary" is not supported`},
		{"tag mismatch", "x: !!int abc\n", `line 1, column 4: the value does not match its "!!int" tag`},
		{"bool tag mismatch", "x: !!bool yes\n", `line 1, column 4: the value does not match its "!!bool" tag`},
		{"nan", "x: .nan\n", "line 1, column 4: NaN is not a valid number"},
		{"tagged nan", "x: !!float .NaN\n", "line 1, column 4: NaN is not a valid number"},
		{"merge scalar", "d:\n  <<: 1\n", "line 2, column 7: a merge key (<<) value must be a map or a list of maps"},
		{"merge list of scalars", "d:\n  <<: [1]\n", "line 2, column 8: a merge key (<<) value must be a map or a list of maps"},
		{"alias cycle", "a: &x [*x]\n", "line 1, column 8: the alias *x refers to a value that contains it"},
		{"alias bomb", bomb, "aliases expand to more than 1000000 values"},
		{"yaml 1.3 directive", "%YAML 1.3\n---\na: 1\n", "line 1: found incompatible YAML document"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeYAML12(context.Background(), tc.src)
			if err == nil || err.Error() != tc.want {
				t.Errorf("decodeYAML12(%q) error\n got: %v\nwant: %s", tc.src, err, tc.want)
			}
		})
	}
}

func TestYAML12DecodeFunction_NorwayProblem(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::yaml12_decode("countries: [GB, NO, SE]\nenabled: true\nmode: 0644\nport: 8080\n")`),
		knownvalue.ObjectExact(map[string]knownvalue.Check{
			"countries": knownvalue.TupleExact([]knownvalue.Check{knownvalue.StringExact("GB"), knownvalue.StringExact("NO"), knownvalue.StringExact("SE")}),
			"enabled":   knownvalue.Bool(true),
			"mode":      knownvalue.Int64Exact(644),
			"port":      knownvalue.Int64Exact(8080),
		}),
	)
}

func TestYAML12DecodeFunction_LargeInteger(t *testing.T) {
	outputTest(t,
		outputConfig(`tostring(provider::swiss-knife::yaml12_decode("big: 12345678901234567890123\n").big)`),
		knownvalue.StringExact("12345678901234567890123"),
	)
}

// Output values are stored as JSON, which has no infinity, so the test compares inside the config.
func TestYAML12DecodeFunction_Infinity(t *testing.T) {
	outputTest(t,
		outputConfig(`alltrue([provider::swiss-knife::yaml12_decode(".inf") > 1e308, provider::swiss-knife::yaml12_decode("-.inf") < -1e308])`),
		knownvalue.Bool(true),
	)
}

func TestYAML12DecodeFunction_EmptyInput(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::yaml12_decode("") == null`), knownvalue.Bool(true))
}

func TestYAML12DecodeFunction_MatchesYamldecode(t *testing.T) {
	// Each input decodes the same under YAML 1.1 and 1.2 rules. Older engines in CI ship older go-cty-yaml
	// versions, so the inputs avoid merge keys with a list of maps.
	config := `
locals {
  docs = [
    "a: 1\nnested:\n  list: [x, \"y\", 2.5, -3]\n",
    "flag: true\nnothing: null\nempty_map: {}\nempty_list: []\n",
    "- 1\n- two\n- |\n  block\n",
    "plain text\n",
    "anchor: &v hello\nalias: *v\nbase: &b {x: 1}\nmerged:\n  <<: *b\n  z: 2\n",
  ]
}

output "test" {
  value = [for d in local.docs : provider::swiss-knife::yaml12_decode(d)] == [for d in local.docs : yamldecode(d)]
}
`
	outputTest(t, config, knownvalue.Bool(true))
}

func TestYAML12DecodeFunction_InvalidYAML(t *testing.T) {
	errorTest(t,
		outputConfig(`provider::swiss-knife::yaml12_decode("a: 1\nb: !Ref c\n")`),
		`(failed|parameter):\s+line\s+2,\s+column\s+4:\s+the\s+tag\s+"!Ref"\s+is\s+not\s+supported`,
	)
}

func TestYAML12DecodeFunction_NullArgument(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::yaml12_decode(null)`), `argument must not be null`)
}

func TestYAML12DecodeFunction_UnknownArgument(t *testing.T) {
	unknownAtPlanOutputTest(t,
		unknownConfig(`provider::swiss-knife::yaml12_decode(terraform_data.test.output)`),
		knownvalue.StringExact("late-boom"),
	)
}

func TestYAML12DecodeFunction_SensitiveArgument(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::yaml12_decode(sensitive("a: 1\n"))`), `Output\s+refers\s+to\s+sensitive\s+values`)
}
