# bemfa

## Build & Release

Keep all targets in `.goreleaser.yaml` buildable with `CGO_ENABLED=0` (Linux arm64, Linux amd64 and Windows amd64).

## Verification

Run from the project root.

- `go vet ./...`
- `go test ./...`
- `go test -race ./...` on Linux before releasing.
