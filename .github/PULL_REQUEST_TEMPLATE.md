## What and why

<!-- One or two sentences. Link the issue this closes, if there is one. -->

## Checklist

- [ ] `make check` passes (gofmt, vet, `go test -race`)
- [ ] `golangci-lint run` passes
- [ ] Tests added or updated for any behaviour change
- [ ] README or `docs/` updated if behaviour or configuration changed
- [ ] `internal/api/openapi.json` updated if a response shape changed

### Data changes only (`internal/data/`)

- [ ] At least two sources from independent publishers (an ownership family counts once)
- [ ] Every source reports the **central** committee, not a zonal or private one
- [ ] Every source URL opens and states the date
- [ ] `go test ./internal/data/...` passes
