# Development

Go backend, React, TypeScript and Vite web app, and a TypeScript TV app.
Packages live under `internal/`; the root package holds startup.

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

`docker compose up -d --build` runs this source. [The test playlist](docs/samples/test-playlist.m3u)
is safe to use.

## Changing things

Check [features](FEATURES.md) and [architecture](ARCHITECTURE.md) first, and
update the docs when behaviour changes.
