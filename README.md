<div align="center">

<img src="docs/assets/intro.gif" alt="Env Trail: configuration validation without value disclosure" width="100%" />

# Env Trail

### Check the configuration. Keep the values private.

Validate dotenv files or declared process variables without printing their values.

**Go · Value-free reports · Schema or example mode · CI exit codes · MIT**

[Quick start](#quick-start) / [Grammar and boundaries](docs/behavior.md) / [Releases](https://github.com/darksasa1-eng/env-trail/releases)

</div>

Configuration drift is easy to miss: a required name disappears, a port becomes a string, or a deployment gets `yes` where your application expects `true`. Env Trail checks that contract without dumping the environment into your CI log.

It is not a secrets manager, shell interpreter, connection tester, or general-purpose dotenv implementation.

## Quick start

Go 1.23 or newer:

```sh
go install github.com/darksasa1-eng/env-trail/cmd/env-trail@v0.1.0
env-trail -example .env.example -env .env
env-trail -schema env.schema.json -env .env -json
```

From this source checkout, using synthetic fixtures:

```sh
go run ./cmd/env-trail -schema examples/schema.json -env examples/valid.env
go run ./cmd/env-trail -schema examples/schema.json -env examples/invalid.env -json
```

The second command intentionally fails validation with exit 1. No values from either file appear in its report.

<img src="docs/assets/walkthrough.gif" alt="Actual CLI success, failure, and value-free JSON reports using synthetic fixtures" width="100%" />

## Two ways to declare the contract

**Example mode** reads names from a dotenv template and discards its values. Every declared name is required and must be non-empty. Extra names fail unless `-allow-extra` is supplied.

**Schema mode** adds explicit types, optional names, allowed empty values, integer bounds, and choices:

```json
{
  "version": 1,
  "allow_extra": false,
  "variables": [
    {"name": "PORT", "type": "integer", "required": true, "min": 1, "max": 65535},
    {"name": "API_URL", "type": "url", "required": true},
    {"name": "ENABLED", "type": "boolean", "required": true},
    {"name": "MODE", "type": "string", "choices": ["test", "production"]}
  ]
}
```

| Type | Rule |
| --- | --- |
| string | Non-empty unless allow_empty is true; optional exact choices |
| integer | Canonical signed 64-bit decimal; no plus sign or leading zeros; optional bounds |
| boolean | Exactly `true` or `false`, case-sensitive |
| url | Absolute HTTP(S) URL with a host and no embedded user information; no network lookup |

Missing optional variables are skipped. Present empty values fail unless explicitly allowed. Allowed emptiness bypasses type and choice checks. Names and comparisons are case-sensitive.

## Check deployment values without dumping the process

```sh
env-trail -schema env.schema.json -process -json
```

Process mode looks up declared names only. It skips extra-variable checks and marks `extra_checked: false` in the report, rather than exposing unrelated inherited environment names. `-process` cannot be combined with an explicit `-env`.

## Fail CI with useful, value-free information

<img src="docs/assets/boundaries.gif" alt="Actual CLI errors and process checks without environment-value disclosure" width="100%" />

Reports contain variable names, static failure codes/messages, counts, and pass/fail status. They do not include actual values, expected choice values, URL parse errors, or original malformed dotenv lines.

| Exit | Meaning |
| --- | --- |
| 0 | Validation passed, version printed, or help requested |
| 1 | Valid input was checked but configuration did not satisfy the contract |
| 2 | Usage, input, schema, or output error |

```yaml
- run: go install github.com/darksasa1-eng/env-trail/cmd/env-trail@v0.1.0
- run: env-trail -schema env.schema.json -process -json
```

This does not hide secrets from your shell tracing, other commands, the operating system, crash dumps, or dependencies. Variable names may themselves reveal configuration structure. Do not place secrets in variable names.

## An explicit dotenv subset

UTF-8 input, optional leading BOM, CRLF, blank lines, comments, `export`, unquoted values, and single/double quotes are supported. Double quotes recognize backslash, quote, newline, carriage-return, and tab escapes. Single quotes are literal.

There is **no interpolation, command substitution, multiline quoting, shell sourcing, decryption, or environment mutation**. `${NAME}`, backticks, and `$(...)` remain ordinary text. Duplicate names are rejected rather than silently overridden. Unknown schema fields and multiple JSON objects are rejected. See the [grammar guide](docs/behavior.md).

## Library use

Import `github.com/darksasa1-eng/env-trail` with package name `envtrail`.

```go
schema, err := envtrail.ParseSchema(schemaBytes)
if err != nil {
    return err
}
values, err := envtrail.Parse(envBytes)
if err != nil {
    return err
}
report, err := envtrail.Check(schema, values, envtrail.Options{})
```

Parse returns the values to the calling program because validation needs them. **Only reports and parser/schema error strings are value-free.** Do not log the returned map. Schema choices remain in the caller's Schema object; they are omitted from Report.

## Verify

```sh
go test -race -count=10 ./...
go vet ./...
go test -fuzz=FuzzParse -fuzztime=5s -parallel=2 .
```

Tests cover the supported grammar, malformed inputs, size limits, type/range/choice failures, deterministic issue ordering, names-only templates, process lookup, exit codes, and sentinel-value non-disclosure. Passing validation does not prove credentials work, URLs are reachable, or the consuming application's own rules match this contract.

[Contributing](CONTRIBUTING.md) / [Security](SECURITY.md) / [MIT](LICENSE)
