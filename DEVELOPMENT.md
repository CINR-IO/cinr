# Development

Go backend, React, TypeScript and Vite web app. Packages live under `internal/`;
the root package holds the built-in manager and startup.

## Local checks

Use a Go version that satisfies `go.mod` and a current Node.js. CI and the
Dockerfile define the supported build environments.

```sh
go mod download
go test -race ./...
go vet ./...
go build ./...
test -z "$(gofmt -l .)"
cd frontend
npm ci
npm test
npm run build
cd ../tv
npm ci
npm test
```

The [Samsung TV app](tv/README.md) is in `tv/`; its tests need a Chromium.

Commit dependency changes with `go.mod`, `go.sum` or the npm lockfile.

The server embeds the `web/` folder. In the repository it holds only a
placeholder page; the Dockerfile replaces it with the built web app. To do the
same locally, copy `frontend/dist/` into `web/` before `go build`, and do not
commit the result.

## Containers

Use the [development stack](docs/INSTALL.md#development-stack), which has its own
volumes. Do not mount a real media library writable while developing.

## Changing things

Check [features](FEATURES.md) and [module rules](docs/modular-media-architecture.md)
before extending a module, and update the docs when behaviour changes.
