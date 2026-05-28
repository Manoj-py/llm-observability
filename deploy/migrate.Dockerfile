# One-shot migration image: goose + both migration dirs. Build context is
# ./backend so the COPY paths resolve. Run via the `migrate` compose service.
FROM golang:1.25-alpine AS build
RUN go install github.com/pressly/goose/v3/cmd/goose@v3.24.1

FROM alpine:3.20
RUN apk add --no-cache bash
COPY --from=build /go/bin/goose /usr/local/bin/goose
WORKDIR /migrations
COPY internal/chat/repository/migrations ./chat
COPY internal/ingestion/repository/migrations ./obs
