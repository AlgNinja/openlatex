FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /openlatex-server ./cmd/server

FROM alpine:3.21
RUN adduser -D -u 10001 appuser
COPY --from=builder /openlatex-server /usr/local/bin/openlatex-server
USER appuser
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/openlatex-server"]
