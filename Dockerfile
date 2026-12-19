FROM node:24-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.26.12-alpine AS api
WORKDIR /src
ARG GOPROXY=https://proxy.golang.org,direct
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY frontend/embed.go ./frontend/
COPY --from=web /web/dist/ ./frontend/dist/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/acm ./cmd/server \
    && mkdir -p /out/keys \
    && chmod 700 /out/keys

FROM scratch
WORKDIR /app
COPY --from=api --chown=10001:10001 /out/ ./
COPY --from=api /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
USER 10001:10001
ENV ACM_KEY_FILE=/app/keys/master.key
ENTRYPOINT ["/app/acm"]
