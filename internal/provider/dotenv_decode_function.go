// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ function.Function = DotenvDecodeFunction{}

func NewDotenvDecodeFunction() function.Function {
	return DotenvDecodeFunction{}
}

type DotenvDecodeFunction struct{}

func (f DotenvDecodeFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "dotenv_decode"
}

func (f DotenvDecodeFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Parses .env text into a map of strings",
		MarkdownDescription: "Parses the text of a `.env` file into a map of strings. Read the file with `file()`. " +
			"If the file holds secrets, wrap the result in `sensitive()`, because `file()` does not mark it.\n\n" +
			"* Each line is `KEY=value`, with an optional `export` prefix. A key holds letters, digits, `_`, `.`, or `-`.\n" +
			"* An unquoted value runs to the end of the line. A `#` starts a comment only after a space or a tab, so `COLOR=#ff0000` keeps its value.\n" +
			"* A single-quoted value is literal.\n" +
			"* A double-quoted value has the escapes `\\n`, `\\r`, `\\t`, `\\\\`, `\\\"`, and `\\$`. Any other backslash stays as written. " +
			"So `\"C:\\temp\"` holds a tab. Use single quotes for Windows paths.\n" +
			"* A quoted value can span lines, for example a PEM key.\n" +
			"* `${VAR}` and `$VAR` stay literal. The function never reads the environment. " +
			"In text that you write inline in HCL, write `$${VAR}` to pass `${VAR}`, and `%%{` to pass `%{`.\n" +
			"* If a key appears twice, the last value wins.\n\n" +
			"A line that does not parse fails with its line number, for example `A: b` or a bare `KEY`. The function error never shows the line text. " +
			"But if the text comes from a variable or a local that is not sensitive, Terraform and OpenTofu show its value in the error. " +
			"Mark such a variable as sensitive.",
		Parameters: []function.Parameter{
			function.StringParameter{
				Name:                "text",
				MarkdownDescription: "The text of a `.env` file.",
			},
		},
		Return: function.MapReturn{ElementType: types.StringType},
	}
}

func (f DotenvDecodeFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var text string

	resp.Error = req.Arguments.Get(ctx, &text)
	if resp.Error != nil {
		return
	}

	env, err := parseDotenv(text)
	if err != nil {
		resp.Error = function.NewArgumentFuncError(0, err.Error())
		return
	}

	result, diags := types.MapValueFrom(ctx, types.StringType, env)
	if diags.HasError() {
		resp.Error = function.FuncErrorFromDiags(ctx, diags)
		return
	}
	resp.Error = resp.Result.Set(ctx, result)
}

// parseDotenv parses .env text into a map. Variables stay literal: ${VAR} is never expanded.
// An error starts with "line <n>: " and never holds text from the input, which can be secret.
func parseDotenv(text string) (map[string]string, error) {
	s := strings.TrimPrefix(text, "\uFEFF")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	out := map[string]string{}
	lineNo := 0
	for pos := 0; pos < len(s); {
		lineNo++
		end := lineEnd(s, pos)
		line := strings.TrimLeft(s[pos:end], " \t")
		if line == "" || line[0] == '#' {
			pos = end + 1
			continue
		}

		// "export" is a prefix only when a key follows it, so "export=1" and "export =1" set the key export.
		if rest, ok := strings.CutPrefix(line, "export"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			if after := strings.TrimLeft(rest, " \t"); !strings.HasPrefix(after, "=") {
				line = after
			}
		}

		k := 0
		for k < len(line) && isDotenvKeyChar(line[k]) {
			k++
		}
		if k == 0 {
			return nil, fmt.Errorf("line %d: expected a key of letters, digits, _, ., or -", lineNo)
		}
		key := line[:k]
		rest := strings.TrimLeft(line[k:], " \t")
		if !strings.HasPrefix(rest, "=") {
			return nil, fmt.Errorf("line %d: expected '=' after the key", lineNo)
		}
		raw := rest[1:]
		value := strings.TrimLeft(raw, " \t")
		// Absolute offset of the value in s, for quoted values that span lines.
		valueStart := end - len(value)

		switch {
		case value == "":
			out[key] = ""
		case value[0] == '#' && len(value) < len(raw):
			// A '#' after a space or a tab starts a comment, so "A= # c" is empty but "A=#c" is "#c".
			out[key] = ""
		case value[0] == '\'' || value[0] == '"':
			v, closeAt, ok := readQuoted(s, valueStart)
			if !ok {
				return nil, fmt.Errorf("line %d: the quote that opens on this line does not close", lineNo)
			}
			lineNo += strings.Count(s[valueStart:closeAt], "\n")
			end = lineEnd(s, closeAt)
			if after := strings.TrimLeft(s[closeAt+1:end], " \t"); after != "" && after[0] != '#' {
				return nil, fmt.Errorf("line %d: unexpected text after the closing quote", lineNo)
			}
			out[key] = v
		default:
			for i := 1; i < len(value); i++ {
				if value[i] == '#' && (value[i-1] == ' ' || value[i-1] == '\t') {
					value = value[:i]
					break
				}
			}
			out[key] = strings.TrimRight(value, " \t")
		}
		pos = end + 1
	}
	return out, nil
}

// lineEnd returns the index of the next '\n' at or after pos, or len(s).
func lineEnd(s string, pos int) int {
	if i := strings.IndexByte(s[pos:], '\n'); i >= 0 {
		return pos + i
	}
	return len(s)
}

func isDotenvKeyChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-'
}

// readQuoted reads the quoted value that starts at s[start], which is ' or ".
// It returns the value and the index of the closing quote. Single quotes have no escapes.
func readQuoted(s string, start int) (string, int, bool) {
	q := s[start]
	if q == '\'' {
		i := strings.IndexByte(s[start+1:], '\'')
		if i < 0 {
			return "", 0, false
		}
		return s[start+1 : start+1+i], start + 1 + i, true
	}

	var b strings.Builder
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			return b.String(), i, true
		}
		if c == '\\' && i+1 < len(s) {
			if r, ok := dotenvEscapes[s[i+1]]; ok {
				b.WriteByte(r)
				i++
				continue
			}
		}
		// Any other backslash pair stays as written.
		b.WriteByte(c)
	}
	return "", 0, false
}

var dotenvEscapes = map[byte]byte{'n': '\n', 'r': '\r', 't': '\t', '\\': '\\', '"': '"', '$': '$'}
