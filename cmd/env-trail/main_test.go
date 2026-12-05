package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	for _, test := range []struct {
		args []string
		code int
	}{{[]string{"-version"}, 0}, {[]string{"-h"}, 0}, {[]string{}, 2}, {[]string{"-example", "x", "-schema", "x"}, 2}, {[]string{"-schema", "missing"}, 2}, {[]string{"-unknown"}, 2}, {[]string{"-example", "x", "-process", "-env", "x"}, 2}} {
		var out bytes.Buffer
		code, _ := run(test.args, &out, &out)
		if code != test.code {
			t.Fatalf("%v: %d", test.args, code)
		}
	}
}
func TestFilesAndProcessDoNotEchoValues(t *testing.T) {
	dir := t.TempDir()
	schema := filepath.Join(dir, "schema.json")
	os.WriteFile(schema, []byte(`{"version":1,"variables":[{"name":"ENV_TRAIL_TEST","type":"boolean","required":true}]}`), 0600)
	file := filepath.Join(dir, "input.env")
	secret := "PRIVATE_SENTINEL"
	os.WriteFile(file, []byte("ENV_TRAIL_TEST="+secret), 0600)
	for _, jsonFlag := range []bool{false, true} {
		args := []string{"-schema", schema, "-env", file}
		if jsonFlag {
			args = append(args, "-json")
		}
		var out bytes.Buffer
		code, err := run(args, &out, &out)
		if code != 1 || err != nil || strings.Contains(out.String(), secret) {
			t.Fatal("failed safe reporting")
		}
	}
	t.Setenv("ENV_TRAIL_TEST", "true")
	var out bytes.Buffer
	code, err := run([]string{"-schema", schema, "-process", "-json"}, &out, &out)
	if code != 0 || err != nil || !strings.Contains(out.String(), `"extra_checked":false`) {
		t.Fatal(code, err, out.String())
	}
}
func TestMalformedInputsAreSanitized(t *testing.T) {
	dir := t.TempDir()
	example := filepath.Join(dir, "example")
	os.WriteFile(example, []byte("A="), 0600)
	file := filepath.Join(dir, "env")
	os.WriteFile(file, []byte("A='NEVER_ECHO_THIS"), 0600)
	var out bytes.Buffer
	code, err := run([]string{"-example", example, "-env", file}, &out, &out)
	if code != 2 || err == nil || strings.Contains(err.Error(), "NEVER_ECHO_THIS") {
		t.Fatal("unsafe parser failure")
	}
}
