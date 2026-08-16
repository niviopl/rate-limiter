# syntax=docker/dockerfile:1

FROM golang:1.24-alpine AS base
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# "test" target: runs the automated test suite. Used by the "tests"
# service in docker-compose.yaml.
FROM base AS test
CMD ["go", "test", "./...", "-v"]

# "build" target: compiles the server binary.
FROM base AS build
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./cmd/server

# Final, minimal runtime image.
FROM alpine:3.20 AS final
RUN adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=build /out/server ./server
USER appuser
EXPOSE 8080
ENTRYPOINT ["./server"]
