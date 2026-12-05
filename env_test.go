package envtrail

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDotenvGrammar(t *testing.T) {
	cases := []struct{ input, want string }{{"KEY=plain", "plain"}, {" KEY = spaces here  ", "spaces here"}, {"export KEY=value", "value"}, {"export\tKEY=value", "value"}, {"KEY='literal ${NAME}'", "literal ${NAME}"}, {`KEY="line\nnext\tend"`, "line\nnext\tend"}, {"KEY=value # comment", "value"}, {"KEY=https://example.invalid/#fragment", "https://example.invalid/#fragment"}, {"KEY=# comment", ""}, {"KEY=", ""}, {"\ufeffKEY=ok\r\n", "ok"}, {"KEY=\"yes\" # ignored", "yes"}, {"KEY=$(not-executed)", "$(not-executed)"}, {"KEY=`not-executed`", "`not-executed`"}, {`KEY="a\\b\"c"`, "a\\b\"c"}}
	for _, test := range cases {
		t.Run(test.input, func(t *testing.T) {
			values, err := Parse([]byte(test.input))
			if err != nil || values["KEY"] != test.want {
				t.Fatalf("parse failed without printing input values: %v", err)
			}
		})
	}
}
func TestRejectedDotenvNeverEchoesValues(t *testing.T) {
	secret := "TOP_SECRET_VALUE"
	cases := []string{"BAD-NAME=" + secret, "KEY='" + secret, "KEY=\"" + secret + `\q"`, "KEY=" + secret + "\nKEY=duplicate", "KEY='" + secret + "' trailing", "KEY=" + secret + "\x00", secret, "KEY=" + strings.Repeat("x", 17000)}
	for index, input := range cases {
		t.Run(string(rune('a'+index)), func(t *testing.T) {
			_, err := Parse([]byte(input))
			if err == nil {
				t.Fatal("invalid input accepted")
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatal("value leaked")
			}
		})
	}
	for _, input := range [][]byte{[]byte(strings.Repeat("x", MaxInput+1)), {0xff, 0xfe}} {
		if _, err := Parse(input); err == nil {
			t.Fatal("invalid encoding/size accepted")
		}
	}
}
func TestCommentsAndEmptyInput(t *testing.T) {
	values, err := Parse([]byte("# ignored\n \n"))
	if err != nil || len(values) != 0 {
		t.Fatal(err)
	}
}
func schema() Schema {
	min, max := int64(1), int64(65535)
	return Schema{Version: 1, Variables: []Variable{{Name: "PORT", Type: "integer", Required: true, Min: &min, Max: &max}, {Name: "API", Type: "url", Required: true}, {Name: "ON", Type: "boolean", Required: true}, {Name: "MODE", Type: "string", Required: true, Choices: []string{"test", "production"}}}}
}
func valid() map[string]string {
	return map[string]string{"PORT": "8080", "API": "https://example.invalid", "ON": "true", "MODE": "test"}
}
func TestValidReport(t *testing.T) {
	report, err := Check(schema(), valid(), Options{})
	if err != nil || !report.Pass || report.Checked != 4 {
		t.Fatal(report, err)
	}
}
func TestValidationCodes(t *testing.T) {
	for _, test := range []struct{ name, value, code string }{{"PORT", "abc", "invalid_integer"}, {"PORT", "01", "invalid_integer"}, {"PORT", "+1", "invalid_integer"}, {"PORT", "9223372036854775808", "invalid_integer"}, {"PORT", "0", "out_of_range"}, {"PORT", "65536", "out_of_range"}, {"API", "relative", "invalid_url"}, {"API", "ftp://example.com", "invalid_url"}, {"API", "https://user:secret@example.com", "invalid_url"}, {"ON", "1", "invalid_boolean"}, {"ON", "TRUE", "invalid_boolean"}, {"MODE", "other", "not_allowed"}, {"MODE", "", "empty"}} {
		t.Run(test.name+"-"+test.code+"-"+test.value, func(t *testing.T) {
			values := valid()
			values[test.name] = test.value
			report, err := Check(schema(), values, Options{})
			if err != nil || len(report.Issues) != 1 || report.Issues[0].Code != test.code {
				t.Fatal(report, err)
			}
		})
	}
}
func TestMissingUnexpectedAndOptional(t *testing.T) {
	values := valid()
	delete(values, "MODE")
	values["EXTRA"] = "hidden"
	report, err := Check(schema(), values, Options{})
	if err != nil || len(report.Issues) != 2 || report.Issues[0].Name != "EXTRA" {
		t.Fatal(report, err)
	}
	s := schema()
	s.Variables[3].Required = false
	s.AllowExtra = true
	report, err = Check(s, values, Options{})
	if err != nil || !report.Pass {
		t.Fatal(report, err)
	}
	s.AllowExtra = false
	report, err = Check(s, values, Options{IgnoreExtra: true})
	if err != nil || !report.Pass || report.ExtraChecked {
		t.Fatal(report, err)
	}
}
func TestAllowEmptySkipsTypeAndChoiceChecks(t *testing.T) {
	s := schema()
	values := valid()
	for index := range s.Variables {
		s.Variables[index].AllowEmpty = true
		values[s.Variables[index].Name] = ""
	}
	report, err := Check(s, values, Options{})
	if err != nil || !report.Pass {
		t.Fatal(report, err)
	}
}
func TestReportsNeverContainValues(t *testing.T) {
	secret := "SENSITIVE_SYNTHETIC_SENTINEL"
	values := map[string]string{"PORT": secret, "API": secret, "ON": secret, "MODE": secret}
	report, err := Check(schema(), values, Options{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(report)
	if strings.Contains(string(raw), secret) {
		t.Fatal("report leaked a value")
	}
	for _, issue := range report.Issues {
		if strings.Contains(issue.Message, secret) {
			t.Fatal("message leaked a value")
		}
	}
}
func TestExampleUsesNamesOnly(t *testing.T) {
	s, err := FromExample([]byte("B=discard-me\nA=also-discard\n"))
	if err != nil || len(s.Variables) != 2 || s.Variables[0].Name != "A" {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "discard") {
		t.Fatal("template values retained")
	}
	if _, err := FromExample(nil); err == nil {
		t.Fatal("empty template")
	}
}
func TestSchemaRejections(t *testing.T) {
	inputs := []string{`{`, `{} {}`, `{"version":1,"unknown":true}`, `{"version":2,"variables":[]}`, `{"version":1,"variables":[{"name":"BAD-NAME","type":"string"}]}`, `{"version":1,"variables":[{"name":"A","type":"shell"}]}`, `{"version":1,"variables":[{"name":"A","type":"string","min":1}]}`, `{"version":1,"variables":[{"name":"A","type":"integer","min":2,"max":1}]}`, `{"version":1,"variables":[{"name":"A","type":"string","choices":["x","x"]}]}`, `{"version":1,"variables":[{"name":"A","type":"string"},{"name":"A","type":"string"}]}`, strings.Repeat("x", MaxInput+1)}
	for index, input := range inputs {
		t.Run(string(rune('a'+index)), func(t *testing.T) {
			if _, err := ParseSchema([]byte(input)); err == nil {
				t.Fatal("bad schema accepted")
			}
		})
	}
	raw, _ := json.Marshal(schema())
	if _, err := ParseSchema(raw); err != nil {
		t.Fatal(err)
	}
}
func TestOversizedAndBadMap(t *testing.T) {
	for _, values := range []map[string]string{{"BAD-NAME": "x"}, {"A": strings.Repeat("x", 16385)}} {
		if _, err := Check(schema(), values, Options{}); err == nil {
			t.Fatal("bad map accepted")
		}
	}
	s := schema()
	s.Version = 2
	if _, err := Check(s, valid(), Options{}); err == nil {
		t.Fatal("bad schema accepted")
	}
}
func FuzzParse(f *testing.F) {
	f.Add("KEY=value\n")
	f.Add("KEY='bad")
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 65536 {
			t.Skip()
		}
		values, err := Parse([]byte(input))
		if err == nil {
			for name := range values {
				if !namePattern.MatchString(name) {
					t.Fatal("invalid name escaped parser")
				}
			}
		}
	})
}
