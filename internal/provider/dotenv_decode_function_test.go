// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"maps"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

func TestParseDotenv(t *testing.T) {
	type m = map[string]string
	cases := []struct {
		input string
		want  m
	}{
		{"", m{}},
		{"# only\n\n  \t\n  # indented\n", m{}},
		{"A=1\nB=two", m{"A": "1", "B": "two"}},
		{"export A=1", m{"A": "1"}},
		{"export\tA=1", m{"A": "1"}},
		{"export=1", m{"export": "1"}},
		{"export =1", m{"export": "1"}},
		{"  A = b  ", m{"A": "b"}},
		{"A=", m{"A": ""}},
		{"A=   ", m{"A": ""}},
		{"A= # c", m{"A": ""}},
		{"A=b # c", m{"A": "b"}},
		{"A=b\t# c", m{"A": "b"}},
		{"A=b#c", m{"A": "b#c"}},
		{"A=#c", m{"A": "#c"}},
		{"COLOR=#ff0000", m{"COLOR": "#ff0000"}},
		{"URL=https://x.io/?a=1#top", m{"URL": "https://x.io/?a=1#top"}},
		{"A=b=c", m{"A": "b=c"}},
		{`A=b\c`, m{"A": `b\c`}},
		{"A=`x`", m{"A": "`x`"}},
		{`A='a\nb $X'`, m{"A": `a\nb $X`}},
		{`A="a\nb\rc\td\\e\"f\$g"`, m{"A": "a\nb\rc\td\\e\"f$g"}},
		{`A="\a"`, m{"A": `\a`}},
		{`A="C:\temp"`, m{"A": "C:\temp"}},
		{`A=${B} $C $$D`, m{"A": "${B} $C $$D"}},
		{`A="${B} $C $$D"`, m{"A": "${B} $C $$D"}},
		{`A='${B}'`, m{"A": "${B}"}},
		{`A="q"#c`, m{"A": "q"}},
		{`A="q"  # c`, m{"A": "q"}},
		{`A='q' `, m{"A": "q"}},
		{"A=\"x\n\ny\"", m{"A": "x\n\ny"}},
		{"K=\"-----BEGIN-----\nabc\n-----END-----\"\nB=1", m{"K": "-----BEGIN-----\nabc\n-----END-----", "B": "1"}},
		{"A=1\r\nB=\"x\r\ny\"\r\n", m{"A": "1", "B": "x\ny"}},
		{"A=1\rB=2", m{"A": "1", "B": "2"}},
		{"\uFEFFA=1", m{"A": "1"}},
		{"A=1\nA=2", m{"A": "2"}},
		{"a.b-c=1\n1A=2", m{"a.b-c": "1", "1A": "2"}},
		{`A="é"`, m{"A": "é"}},
		{"A=日本", m{"A": "日本"}},
	}
	for _, tc := range cases {
		got, err := parseDotenv(tc.input)
		if err != nil {
			t.Errorf("parseDotenv(%q): unexpected error: %s", tc.input, err)
			continue
		}
		if got == nil || !maps.Equal(got, tc.want) {
			t.Errorf("parseDotenv(%q) = %#v, want %#v", tc.input, got, tc.want)
		}
	}
}

func TestParseDotenvErrors(t *testing.T) {
	cases := []struct {
		input  string
		prefix string
	}{
		{"A=1\nnoequals", "line 2: "},
		{"A: b", "line 1: "},
		{"A B=1", "line 1: "},
		{"=1", "line 1: "},
		{"export A", "line 1: "},
		{"PASSWORD=\"s3cret\" junk", "line 1: "},
		{"A='s3cret", "line 1: "},
		{"A=1\nB=\"s3cret\nmore", "line 2: "},
		{"A=1\nB=\"x\ny\"\nC", "line 4: "},
	}
	for _, tc := range cases {
		_, err := parseDotenv(tc.input)
		if err == nil {
			t.Errorf("parseDotenv(%q): expected an error", tc.input)
			continue
		}
		msg := err.Error()
		if !strings.HasPrefix(msg, tc.prefix) {
			t.Errorf("parseDotenv(%q) error = %q, want prefix %q", tc.input, msg, tc.prefix)
		}
		// The input can hold a secret, and the error is not marked sensitive.
		for _, leak := range []string{"s3cret", "junk", "PASSWORD"} {
			if strings.Contains(msg, leak) {
				t.Errorf("parseDotenv(%q) error %q shows input text %q", tc.input, msg, leak)
			}
		}
	}
}

func TestDotenvDecodeFunction_Basic(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::dotenv_decode(<<-EOT
    # app settings
    export A=1
    B="x\ny"
    C='z'
    EOT
  )`),
		knownvalue.MapExact(map[string]knownvalue.Check{
			"A": knownvalue.StringExact("1"),
			"B": knownvalue.StringExact("x\ny"),
			"C": knownvalue.StringExact("z"),
		}),
	)
}

func TestDotenvDecodeFunction_Empty(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::dotenv_decode("")`), knownvalue.MapExact(map[string]knownvalue.Check{}))
}

func TestDotenvDecodeFunction_LiteralDollar(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::dotenv_decode("A=$${B}")`),
		knownvalue.MapExact(map[string]knownvalue.Check{"A": knownvalue.StringExact("${B}")}),
	)
}

func TestDotenvDecodeFunction_ParseError(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::dotenv_decode("A=1\nB")`), `(failed|parameter):\s+line\s+2:`)
}

// The text comes from base64decode, so the engine shows no value in the diagnostic, and only our message can leak.
func TestDotenvDecodeFunction_ErrorHidesSecret(t *testing.T) {
	var got error
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		// ExpectError can only match, so ErrorCheck records the error to check what it does not hold.
		ErrorCheck: func(err error) error {
			got = err
			return nil
		},
		Steps: []resource.TestStep{
			{
				// A=1\nPASSWORD="s3cret" junk\n
				Config: outputConfig(`provider::swiss-knife::dotenv_decode(base64decode("QT0xClBBU1NXT1JEPSJzM2NyZXQiIGp1bmsK"))`),
			},
		},
	})
	if got == nil {
		t.Fatal("expected an error")
	}
	if !regexp.MustCompile(`(failed|parameter):\s+line\s+2:`).MatchString(got.Error()) {
		t.Errorf("error does not name line 2: %s", got)
	}
	for _, leak := range []string{"s3cret", "junk", "PASSWORD"} {
		if strings.Contains(got.Error(), leak) {
			t.Errorf("error shows input text %q: %s", leak, got)
		}
	}
}

func TestDotenvDecodeFunction_Null(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::dotenv_decode(null)`), `argument\s+must\s+not\s+be\s+null`)
}

func TestDotenvDecodeFunction_Sensitive(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::dotenv_decode(sensitive("A=1"))`), `Output\s+refers\s+to\s+sensitive\s+values`)
}

func TestDotenvDecodeFunction_Unknown(t *testing.T) {
	unknownAtPlanOutputTest(t,
		unknownConfig(`provider::swiss-knife::dotenv_decode("A=${terraform_data.test.output}")`),
		knownvalue.MapExact(map[string]knownvalue.Check{"A": knownvalue.StringExact("late-boom")}),
	)
}
