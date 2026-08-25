FROM node:24.16.0-alpine3.24 AS frontend-build
WORKDIR /src
COPY Makefile ./Makefile

WORKDIR /src/frontend
COPY frontend/package*.json ./
# The committed lock was produced on macOS and omits two optional WASM fallback
# package records that npm 11's Linux `npm ci` insists on validating. `npm install`
# preserves the locked versions that are present while repairing those optional records
# in this disposable build stage.
RUN npm install --legacy-peer-deps --include=optional --no-audit --no-fund
COPY frontend/ ./
RUN npm run check && npm run build

FROM golang:1.26.5-alpine3.24 AS backend-build
RUN apk add --no-cache build-base sqlite-dev
WORKDIR /src/backend
COPY backend/go.mod ./
COPY backend/ ./
RUN rm -rf cmd/server/webdist && mkdir -p cmd/server/webdist
COPY --from=frontend-build /src/frontend/dist/ ./cmd/server/webdist/
ARG VERSION=0.7.2
ARG COMMIT=unknown
RUN CGO_ENABLED=1 go test ./... \
 && CGO_ENABLED=1 go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/neworigami ./cmd/server

FROM alpine:3.24.1
ARG VERSION=0.7.2
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
LABEL org.opencontainers.image.title="neworigami" \
      org.opencontainers.image.description="A private, single-owner digital archive" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}"
RUN apk add --no-cache ca-certificates imagemagick fontconfig font-liberation ffmpeg poppler-utils sqlite-libs tzdata \
 && fc-cache -f \
 && addgroup -g 10001 -S neworigami \
 && adduser -u 10001 -S -D -H -G neworigami neworigami \
 && mkdir -p /app/data/uploads /app/data/backups /etc/ImageMagick-7 /etc/ImageMagick-6 \
 && chown -R neworigami:neworigami /app/data
COPY deploy/imagemagick-policy.xml /etc/ImageMagick-7/policy.xml
COPY deploy/imagemagick-policy.xml /etc/ImageMagick-6/policy.xml
COPY --from=backend-build /out/neworigami /usr/local/bin/neworigami
WORKDIR /app
USER 10001:10001
ENV HTTP_ADDR=:8080 DATA_DIR=/app/data APP_ENV=production COOKIE_SECURE=true LOG_FORMAT=json HOME=/tmp TMPDIR=/tmp MAGICK_TEMPORARY_PATH=/tmp CONTACT_SHEET_FONT=/usr/share/fonts/liberation/LiberationMono-Regular.ttf PDFINFO_BIN=/usr/bin/pdfinfo
EXPOSE 8080
VOLUME ["/app/data"]
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=5 CMD wget -q -O - http://127.0.0.1:8080/healthz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/neworigami"]
