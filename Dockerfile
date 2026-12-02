FROM golang:1.25-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /cinr .
FROM alpine:3.22
COPY --from=build /cinr /usr/local/bin/cinr
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/cinr"]
