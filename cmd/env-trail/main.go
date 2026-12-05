package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/darksasa1-eng/env-trail"
	"io"
	"os"
)

func read(path, label string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open " + label)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, envtrail.MaxInput+1))
	if err != nil {
		return nil, errors.New("cannot read " + label)
	}
	if len(data) > envtrail.MaxInput {
		return nil, errors.New(label + " exceeds 1 MiB")
	}
	return data, nil
}
func run(args []string, out, diagnostic io.Writer) (int, error) {
	flags := flag.NewFlagSet("env-trail", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	schemaPath := flags.String("schema", "", "versioned JSON schema")
	example := flags.String("example", "", "dotenv template; names only")
	environment := flags.String("env", ".env", "dotenv values file")
	process := flags.Bool("process", false, "check declared names from the current process; skip extras")
	asJSON := flags.Bool("json", false, "emit a value-free JSON report")
	allowExtra := flags.Bool("allow-extra", false, "skip unexpected-variable checks")
	version := flags.Bool("version", false, "print version")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		return 2, err
	}
	if *version {
		fmt.Fprintln(out, "env-trail 0.1.0")
		return 0, nil
	}
	if flags.NArg() != 0 || (*schemaPath == "") == (*example == "") {
		return 2, errors.New("choose exactly one -schema or -example")
	}
	if *process {
		explicitEnv := false
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "env" {
				explicitEnv = true
			}
		})
		if explicitEnv {
			return 2, errors.New("-process and -env cannot be combined")
		}
	}
	var schema envtrail.Schema
	var err error
	if *schemaPath != "" {
		var data []byte
		data, err = read(*schemaPath, "schema file")
		if err == nil {
			schema, err = envtrail.ParseSchema(data)
		}
	} else {
		var data []byte
		data, err = read(*example, "example file")
		if err == nil {
			schema, err = envtrail.FromExample(data)
		}
	}
	if err != nil {
		return 2, err
	}
	values := map[string]string{}
	if *process {
		for _, variable := range schema.Variables {
			if value, present := os.LookupEnv(variable.Name); present {
				values[variable.Name] = value
			}
		}
	} else {
		data, readErr := read(*environment, "environment file")
		if readErr != nil {
			return 2, readErr
		}
		values, err = envtrail.Parse(data)
		if err != nil {
			return 2, err
		}
	}
	report, err := envtrail.Check(schema, values, envtrail.Options{IgnoreExtra: *allowExtra || *process})
	if err != nil {
		return 2, err
	}
	if *asJSON {
		if err := json.NewEncoder(out).Encode(report); err != nil {
			return 2, errors.New("cannot write report")
		}
	} else {
		status := "PASS"
		if !report.Pass {
			status = "FAIL"
		}
		fmt.Fprintf(out, "Env Trail / %s / %d declared variables\n", status, report.Checked)
		fmt.Fprintln(out, "Values are never included in this report.")
		if !report.ExtraChecked {
			fmt.Fprintln(out, "Unexpected-variable checks: skipped")
		}
		for _, issue := range report.Issues {
			fmt.Fprintf(out, "%s  %s  %s\n", issue.Name, issue.Code, issue.Message)
		}
	}
	if !report.Pass {
		return 1, nil
	}
	return 0, nil
}
func main() {
	code, err := run(os.Args[1:], os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "env-trail:", err)
	}
	os.Exit(code)
}
