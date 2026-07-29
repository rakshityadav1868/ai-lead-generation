# Scout Go API (cmd/server) — Railway / any container host
# No headless Chrome: company About comes from Clay only.
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/server /app/server
# Migrations are embedded / loaded from the binary path needs; store.Migrate reads embedded SQL
# via go:embed in internal/store — no extra files required.
ENV PORT=8090
EXPOSE 8090
USER nonroot:nonroot
ENTRYPOINT ["/app/server"]
