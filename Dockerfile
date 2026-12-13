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
RUN apk add --no-cache su-exec && mkdir -p /config /data/tv /data/movies /downloads && chown -R 1000:1000 /config /data /downloads
COPY --from=build /cinr /usr/local/bin/cinr
COPY --chmod=755 docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]

