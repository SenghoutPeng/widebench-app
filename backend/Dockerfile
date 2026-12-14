FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/widebench-server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/widebench-server /usr/local/bin/widebench-server

RUN mkdir -p /app/data
ENV WIDEBENCH_ADDR=:8080
ENV WIDEBENCH_DATA_DIR=/app/data
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/widebench-server"]

