FROM --platform=$BUILDPLATFORM node:22-alpine AS webbuild
WORKDIR /ui
COPY frontend/ .
RUN npm ci --no-audit --no-fund && npm run build
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY . .
RUN rm -rf web
COPY --from=webbuild /ui/dist/ web/
RUN go mod tidy && CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /cinr .
FROM alpine:3.22
RUN mkdir -p /config /data/tv /data/movies /downloads && chown -R 1000:1000 /config /data /downloads
COPY --from=build /cinr /usr/local/bin/cinr
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/cinr"]

