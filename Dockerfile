# syntax=docker/dockerfile:1.7
FROM golang:1.23.6-alpine3.21 AS build

WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN go test ./... && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath \
      -ldflags="-s -w" -o /out/log-api ./cmd/server

FROM alpine:3.21.3

RUN apk add --no-cache ca-certificates && \
    addgroup -S -g 10001 app && \
    adduser -S -D -H -u 10001 -G app app

COPY --from=build --chown=app:app /out/log-api /usr/local/bin/log-api

USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/log-api"]

