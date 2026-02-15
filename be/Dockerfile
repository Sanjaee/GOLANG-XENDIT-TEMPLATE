# Build context: project root (docker-compose uses context: ., dockerfile: be/Dockerfile)
FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY be/go.mod be/main.go ./
RUN go mod tidy && CGO_ENABLED=0 go build -o /server .

FROM alpine:3.18
WORKDIR /app
RUN apk add --no-cache ca-certificates
COPY --from=builder /server .
COPY fe ./fe
EXPOSE 8080
ENV PORT=8080
CMD ["./server"]
