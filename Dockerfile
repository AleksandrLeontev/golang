# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/db ./cmd/db && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pdf-generator ./cmd/pdf-generator

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && \
    addgroup -S app && adduser -S -G app app

WORKDIR /app
COPY --from=build /out/server /usr/local/bin/server
COPY --from=build /out/db /usr/local/bin/db
COPY --from=build /out/pdf-generator /usr/local/bin/pdf-generator
COPY --from=build --chown=app:app /src/web ./web
RUN mkdir -p /app/var/uploads/tasks && chown -R app:app /app/var

USER app
EXPOSE 8080
CMD ["server"]
