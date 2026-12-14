# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build \
      -trimpath -ldflags="-s -w" \
      -o /out/agent ./cmd/agent

FROM alpine:3.20
RUN apk add --no-cache ca-certificates libgcc gcompat \
 && adduser -D -u 10001 seline \
 && mkdir -p /app/workspace \
 && chown -R seline:seline /app

COPY --from=build /out/agent /usr/local/bin/agent

USER seline
WORKDIR /app
ENV WORKSPACE_DIR=/app/workspace
ENTRYPOINT ["agent"]
