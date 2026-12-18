# mpr

CLI for the USDA AMS MPR Datamart API.

## Install

Build from source:

```bash
go build -o mpr ./
```

Run:

```bash
./mpr --help
```

## Price Alerts and Historical Comparisons

Check published price rows against a threshold. The command prints a JSON
result with matching observations and a `triggered` boolean:

```bash
mpr price-alert 1234 \
  --section Prices --price-field price \
  --start 01/01/2025 --end 01/31/2025 \
  --direction above --threshold 5.00
```

`--direction` accepts `above` or `below`; the comparison is strict. Set
`--price-field` and `--date-field` to match a report's result columns.

Compare the mean value in two historical windows:

```bash
mpr compare 1234 \
  --section Prices --price-field price \
  --start-a 01/01/2024 --end-a 01/31/2024 \
  --start-b 01/01/2025 --end-b 01/31/2025
```

The JSON output includes the count, mean, minimum, and maximum for each period,
the mean change, and the percentage change from period A. Both commands use
the configured MPR base URL and need no stored account credentials. For local
verification, point `--base-url` at a test HTTP server that returns an MPR
`results` array; unit and integration tests use `httptest` and never contact
the live service.

The `mpr version` subcommand prints the build version and commit metadata.

## Shell Completion

Generate completions and install manually:

```bash
mpr completion bash > /usr/local/etc/bash_completion.d/mpr
mpr completion zsh > /usr/local/share/zsh/site-functions/_mpr
```

## Release Checklist

1. Update version string (if present) and tag.
2. Run `go test ./...`.
3. Build release binaries for target platforms.
4. Verify `mpr completion <shell>` output.
5. Publish artifacts and checksums.
