FROM node:22-bookworm-slim AS frontend
WORKDIR /build
ENV NEXT_TELEMETRY_DISABLED=1
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/next.config.ts web/tsconfig.json ./
COPY web/src ./src
COPY web/public ./public
RUN npm run build

FROM golang:1.26.10-bookworm AS backend
WORKDIR /build
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/cmd ./cmd
COPY server/internal ./internal
COPY server/migrations ./migrations
RUN CGO_ENABLED=0 go build -buildvcs=false -tags=nomsgpack -trimpath -ldflags="-w -s" -o /studio ./cmd/server

FROM alpine:3.22
WORKDIR /app
COPY --from=frontend /build/out ./public
COPY --from=backend /studio ./studio
ENV STATIC_DIR=/app/public PORT=8080 GENERATION_ENABLED=false
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/app/studio"]
