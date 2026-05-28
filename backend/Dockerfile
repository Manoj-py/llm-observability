# Single multi-stage Dockerfile parameterized by SERVICE, so all three binaries
# (chat, ingestion-api, ingestion-worker) build from one definition.
# Usage: docker build --build-arg SERVICE=chat .
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG SERVICE
RUN test -n "$SERVICE" && CGO_ENABLED=0 GOOS=linux go build -o /out/app ./cmd/${SERVICE}

FROM alpine:3.20
RUN adduser -D -u 10001 appuser
COPY --from=build /out/app /app/app
USER appuser
ENTRYPOINT ["/app/app"]
