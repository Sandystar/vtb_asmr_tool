# Stage 1: Build Vue 3 + TypeScript + Tailwind CSS frontend
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci || npm install
COPY frontend/ ./
RUN npm run build

# Stage 2: Build pure-Go headless web server (-tags server, zero GUI/Chromium/7z/git dependencies)
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS backend-builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY frontend/embed.go ./frontend/embed.go
COPY --from=frontend-builder /src/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -ldflags="-s -w" -tags server -o /out/vtb-asmr-server ./cmd/server

# Stage 3: Ultra-minimal Alpine runtime (~25 MB total)
FROM alpine:3.21
LABEL org.opencontainers.image.source="https://github.com/Sandystar/vtb_asmr_tool"
LABEL org.opencontainers.image.description="VTB ASMR Tool - Pure-Go Automation Deck"
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=backend-builder /out/vtb-asmr-server /app/vtb-asmr-server
COPY data.sample /app/data.sample

ENV TZ=Asia/Shanghai
ENV VTB_ASMR_DATA_DIR=/app/data
ENV PORT=8080

VOLUME ["/app/data", "/downloads", "/decompress", "/work"]
EXPOSE 8080

ENTRYPOINT ["/app/vtb-asmr-server"]
