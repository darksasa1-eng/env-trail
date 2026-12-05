package envtrail

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxInput = 1048576

var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var integerPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

type ParseError struct {
	Line int
	Code string
}

func (e *ParseError) Error() string { return fmt.Sprintf("dotenv line %d: %s", e.Line, e.Code) }
func value(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	if raw[0] != '\'' && raw[0] != '"' {
		for index := 0; index < len(raw); index++ {
			if raw[index] == '#' && (index == 0 || raw[index-1] == ' ' || raw[index-1] == '\t') {
				return strings.TrimSpace(raw[:index]), true
			}
		}
		return raw, true
	}
	quote := raw[0]
	var out strings.Builder
	for index := 1; index < len(raw); index++ {
		char := raw[index]
		if char == quote {
			rest := strings.TrimSpace(raw[index+1:])
			return out.String(), rest == "" || strings.HasPrefix(rest, "#")
		}
		if quote == '"' && char == '\\' {
			index++
			if index >= len(raw) {
				return "", false
			}
			switch raw[index] {
			case 'n':
				out.WriteByte('\n')
			case 'r':
				out.WriteByte('\r')
			case 't':
				out.WriteByte('\t')
			case '\\', '"':
				out.WriteByte(raw[index])
			default:
				return "", false
			}
		} else {
			out.WriteByte(char)
		}
	}
	return "", false
}
func Parse(data []byte) (map[string]string, error) {
	if len(data) > MaxInput {
		return nil, errors.New("dotenv input exceeds 1 MiB")
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, errors.New("dotenv input must be UTF-8 without NUL")
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 4096), 16385)
	result := map[string]string{}
	line := 0
	for scanner.Scan() {
		line++
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		if strings.HasPrefix(raw, "export ") || strings.HasPrefix(raw, "export\t") {
			raw = strings.TrimSpace(raw[6:])
		}
		key, rawValue, found := strings.Cut(raw, "=")
		key = strings.TrimSpace(key)
		if !found || !namePattern.MatchString(key) || len(key) > 160 {
			return nil, &ParseError{line, "invalid_assignment"}
		}
		if _, exists := result[key]; exists {
			return nil, &ParseError{line, "duplicate_name"}
		}
		parsed, ok := value(rawValue)
		if !ok {
			return nil, &ParseError{line, "invalid_quoted_value"}
		}
		result[key] = parsed
		if len(result) > 1024 {
			return nil, &ParseError{line, "too_many_variables"}
		}
	}
	if scanner.Err() != nil {
		return nil, &ParseError{line + 1, "line_too_long"}
	}
	return result, nil
}

type Variable struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Required   bool     `json:"required"`
	AllowEmpty bool     `json:"allow_empty"`
	Min        *int64   `json:"min,omitempty"`
	Max        *int64   `json:"max,omitempty"`
	Choices    []string `json:"choices,omitempty"`
}
type Schema struct {
	Version    int        `json:"version"`
	AllowExtra bool       `json:"allow_extra"`
	Variables  []Variable `json:"variables"`
}

func (s Schema) Validate() error {
	if s.Version != 1 || len(s.Variables) < 1 || len(s.Variables) > 1024 {
		return errors.New("schema requires version 1 and 1..1024 variables")
	}
	seen := map[string]bool{}
	for _, v := range s.Variables {
		if !namePattern.MatchString(v.Name) || len(v.Name) > 160 || seen[v.Name] {
			return errors.New("schema variable names must be valid and unique")
		}
		seen[v.Name] = true
		switch v.Type {
		case "string", "integer", "boolean", "url":
		default:
			return errors.New("unsupported schema variable type")
		}
		if (v.Min != nil || v.Max != nil) && v.Type != "integer" {
			return errors.New("min/max apply only to integer variables")
		}
		if v.Min != nil && v.Max != nil && *v.Min > *v.Max {
			return errors.New("schema min exceeds max")
		}
		if len(v.Choices) > 64 {
			return errors.New("at most 64 choices per variable")
		}
		choices := map[string]bool{}
		for _, choice := range v.Choices {
			if len(choice) > 1024 || choices[choice] {
				return errors.New("schema choices must be unique and at most 1024 bytes")
			}
			choices[choice] = true
		}
	}
	return nil
}
func ParseSchema(data []byte) (Schema, error) {
	if len(data) > MaxInput {
		return Schema{}, errors.New("schema exceeds 1 MiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var schema Schema
	if err := decoder.Decode(&schema); err != nil {
		return Schema{}, errors.New("invalid schema JSON")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return Schema{}, errors.New("schema must be one JSON object")
	}
	if err := schema.Validate(); err != nil {
		return Schema{}, err
	}
	return schema, nil
}
func FromExample(data []byte) (Schema, error) {
	values, err := Parse(data)
	if err != nil {
		return Schema{}, err
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	schema := Schema{Version: 1, Variables: []Variable{}}
	for _, key := range keys {
		schema.Variables = append(schema.Variables, Variable{Name: key, Type: "string", Required: true})
	}
	if err := schema.Validate(); err != nil {
		return Schema{}, err
	}
	return schema, nil
}

type Issue struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
type Report struct {
	Version      int     `json:"version"`
	Pass         bool    `json:"pass"`
	Checked      int     `json:"checked"`
	ExtraChecked bool    `json:"extra_checked"`
	Issues       []Issue `json:"issues"`
}
type Options struct{ IgnoreExtra bool }

func Check(schema Schema, values map[string]string, options Options) (Report, error) {
	if err := schema.Validate(); err != nil {
		return Report{}, err
	}
	if len(values) > 4096 {
		return Report{}, errors.New("validation input exceeds 4096 variables")
	}
	for key, raw := range values {
		if !namePattern.MatchString(key) || len(key) > 160 || len(raw) > 16384 {
			return Report{}, errors.New("validation input contains an invalid or oversized entry")
		}
	}
	report := Report{Version: 1, Pass: true, Checked: len(schema.Variables), ExtraChecked: !options.IgnoreExtra, Issues: []Issue{}}
	known := map[string]bool{}
	add := func(name, code, message string) { report.Issues = append(report.Issues, Issue{name, code, message}) }
	for _, v := range schema.Variables {
		known[v.Name] = true
		raw, present := values[v.Name]
		if !present {
			if v.Required {
				add(v.Name, "missing", "required variable is absent")
			}
			continue
		}
		if raw == "" {
			if !v.AllowEmpty {
				add(v.Name, "empty", "empty values are not allowed")
			}
			continue
		}
		valid := true
		switch v.Type {
		case "integer":
			number, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || !integerPattern.MatchString(raw) {
				add(v.Name, "invalid_integer", "expected a canonical signed 64-bit decimal integer")
				valid = false
			} else if v.Min != nil && number < *v.Min || v.Max != nil && number > *v.Max {
				add(v.Name, "out_of_range", "integer is outside configured bounds")
				valid = false
			}
		case "boolean":
			if raw != "true" && raw != "false" {
				add(v.Name, "invalid_boolean", "expected true or false")
				valid = false
			}
		case "url":
			parsed, err := url.Parse(raw)
			if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
				add(v.Name, "invalid_url", "expected an absolute HTTP(S) URL without user information")
				valid = false
			}
		}
		if valid && len(v.Choices) > 0 {
			found := false
			for _, choice := range v.Choices {
				if raw == choice {
					found = true
					break
				}
			}
			if !found {
				add(v.Name, "not_allowed", "value is not among configured choices")
			}
		}
	}
	if !schema.AllowExtra && !options.IgnoreExtra {
		for key := range values {
			if !known[key] {
				add(key, "unexpected", "variable is not declared")
			}
		}
	}
	sort.Slice(report.Issues, func(a, b int) bool {
		if report.Issues[a].Name != report.Issues[b].Name {
			return report.Issues[a].Name < report.Issues[b].Name
		}
		return report.Issues[a].Code < report.Issues[b].Code
	})
	report.Pass = len(report.Issues) == 0
	return report, nil
}
