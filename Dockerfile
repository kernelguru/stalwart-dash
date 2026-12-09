# ---------- Web-GUI ----------
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json ./
RUN npm install --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ---------- Backend ----------
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web /web/dist ./web/dist
ARG VERSION=dev
RUN mkdir -p /out/data && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/stalwart-dash ./cmd/stalwart-dash

# ---------- Laufzeit ----------
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/stalwart-dash /stalwart-dash
# Ablage für Alarm-Einstellungen (als Volume einbinden)
COPY --from=build --chown=65532:65532 /out/data /data
VOLUME /data
EXPOSE 8080
USER nonroot
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD ["/stalwart-dash", "healthcheck"]
ENTRYPOINT ["/stalwart-dash"]
