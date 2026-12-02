# Development

CINR is a modular monolith. Protocol clients, release decisions and filesystem
operations live under `internal/`; root Go modules provide SQLite/REST workflows.
The UI is React/TypeScript/Vite in `frontend/`.

```sh
go mod download
go test -race ./...
go vet ./...
go build ./...
cd frontend
npm ci
npm test
npm run build
```

Docker runs the same production frontend build embedded in the Go server. It
cross-compiles the backend for AMD64/ARM64 from the build platform.

Use the independent named volumes described in
[the isolated deployment guide](docs/development-deployment.md). Never run a
restore alongside the server; the configuration-volume lock rejects this.

For continuation, inspect the latest commit/CI and
[the persistent implementation checklist](docs/ALPHA_IMPLEMENTATION.md).
