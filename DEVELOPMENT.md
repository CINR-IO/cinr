# Development

CINR uses Go for the backend and React/TypeScript/Vite for the frontend. Protocol,
quality-policy and filesystem packages live under `internal/`; root Go modules
provide SQLite-backed application workflows and REST routes.

## Local checks

Install a Go version compatible with `go.mod`, Node.js compatible with the frontend
toolchain, and npm. CI and the Dockerfile define the supported build environments.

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

Run Go formatting checks from the repository root:

```sh
test -z "$(gofmt -l .)"
```

Commit dependency changes with the corresponding `go.mod`/`go.sum` or npm lockfile.
Do not discard lockfiles to work around installation failures.

## Container development

The [isolated deployment](docs/development-deployment.md) uses named test volumes.
The [NAS/Linux layout](docs/UGREEN_INSTALL.md) uses configurable bind-mounted directories.
Do not mount an established media library writable during development.

The Dockerfile embeds the production frontend and cross-compiles the backend from
the build platform. CI includes mock-service, temporary-filesystem, container
recovery and browser tests. See [GitHub Actions](https://github.com/CINR-IO/cinr/actions)
for results against a particular revision.

Before extending a module, inspect the implementation and
[acceptance checklist](docs/ALPHA_IMPLEMENTATION.md). Keep module boundaries intact
and update documentation when supported behaviour changes.
