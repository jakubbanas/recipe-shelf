# Stage 1: build
FROM golang:1.26-alpine3.24 AS builder
RUN apk add --no-cache gcc musl-dev
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 GOOS=linux go build -ldflags="-s -w" -o recipe-shelf .

# Stage 2: runtime
FROM alpine:3.24
RUN apk add --no-cache ca-certificates tzdata yt-dlp ffmpeg
WORKDIR /app
COPY --from=builder /app/recipe-shelf .
EXPOSE 8080
ENTRYPOINT ["./recipe-shelf"]
