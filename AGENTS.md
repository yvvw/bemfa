# bemfa

## Build & Release

Keep all targets in `.goreleaser.yaml` buildable with `CGO_ENABLED=0` (Linux arm64, Linux amd64 and Windows amd64).

## Verification

Run from the project root.

- `golangci-lint run ./...`
- `go test -vet=off ./...`
- `go test -vet=off -race ./...` on Linux before releasing.
