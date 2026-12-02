# Build stage: compile a static binary.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bytesafe ./cmd/server

# Run stage: just the binary, as a non-root user.
FROM alpine:3.22
RUN adduser -D -u 10001 app && mkdir -p /data/uploads && chown app /data/uploads
USER app
COPY --from=build /out/bytesafe /usr/local/bin/bytesafe
ENV UPLOAD_DIR=/data/uploads PORT=8080
EXPOSE 8080
CMD ["bytesafe"]
