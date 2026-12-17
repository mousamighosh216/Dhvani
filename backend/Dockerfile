
# ---------- Build stage ----------
FROM golang:1.25-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/dhvani .

# ---------- Runtime stage ----------
FROM debian:bookworm-slim

ARG TARGETARCH=amd64
ARG YT_DLP_VERSION=2026.12.12
ARG DENO_VERSION=2.9.9

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    ffmpeg \
    curl \
    unzip \
    && rm -rf /var/lib/apt/lists/*

# Install standalone yt-dlp and Deno for the target architecture.
RUN set -eux; \
    case "$TARGETARCH" in \
      amd64) YT_DLP_ASSET="yt-dlp_linux"; DENO_ARCH="x86_64" ;; \
      arm64) YT_DLP_ASSET="yt-dlp_linux_aarch64"; DENO_ARCH="aarch64" ;; \
      *) echo "Unsupported architecture: $TARGETARCH"; exit 1 ;; \
    esac; \
    curl -fsSL \
      "https://github.com/yt-dlp/yt-dlp/releases/download/${YT_DLP_VERSION}/${YT_DLP_ASSET}" \
      -o /usr/local/bin/yt-dlp; \
    chmod 0755 /usr/local/bin/yt-dlp; \
    curl -fsSL \
      "https://github.com/denoland/deno/releases/download/v${DENO_VERSION}/deno-${DENO_ARCH}-unknown-linux-gnu.zip" \
      -o /tmp/deno.zip; \
    unzip /tmp/deno.zip -d /tmp/deno; \
    install -m 0755 /tmp/deno/deno /usr/local/bin/deno; \
    rm -rf /tmp/deno /tmp/deno.zip

WORKDIR /app

COPY --from=builder /out/dhvani /app/dhvani

ENV PATH="/usr/local/bin:${PATH}"
ENV HOME=/tmp
ENV DENO_DIR=/tmp/deno-cache

RUN useradd --system --uid 10001 --create-home --home-dir /tmp appuser \
    && chown -R appuser:appuser /app

USER appuser

EXPOSE 8080

CMD ["/app/dhvani"]
