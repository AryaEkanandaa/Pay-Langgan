# Backend image: the API and every worker in one image.
# Build:  docker build -t paylanggan-backend .        (from the Backend folder)
# Run:    docker run --env-file .env -p 8080:8080 paylanggan-backend
# Worker: docker run --env-file .env paylanggan-backend /app/worker
#         (all jobs; split with e.g. /app/worker -jobs=email and /app/worker -jobs=renewal,payments,platform)
# payments, platform-worker, billing and email-worker are deprecated wrappers kept for one release.
# Migrations: /app/migrate -dir <Migrations folder> up (cmd/migrate; mount ../Migrations).

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN mkdir /out && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ \
    ./cmd/api ./cmd/worker ./cmd/billing ./cmd/payments ./cmd/platform-worker \
    ./cmd/email-worker ./cmd/create-super-admin ./cmd/migrate

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 paylanggan \
    && mkdir -p /app/storage/invoice-logos \
    && chown -R paylanggan /app/storage
WORKDIR /app
COPY --from=build /out/ /app/
USER paylanggan
ENV APP_PORT=8080 INVOICE_ASSET_DIR=/app/storage/invoice-logos
# Uploaded invoice logos must survive container restarts.
VOLUME ["/app/storage"]
EXPOSE 8080
# The readiness probe applies to the API only. Worker containers (same image,
# command /app/worker ...) serve no HTTP; they report healthy while running,
# and a worker that stops ends its container, so the restart policy handles it.
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s \
    CMD case "$(tr '\0' ' ' </proc/1/cmdline)" in \
        /app/api*) wget -qO- http://127.0.0.1:8080/health/ready >/dev/null || exit 1 ;; \
        *) exit 0 ;; \
        esac
CMD ["/app/api"]
