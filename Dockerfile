# The kfdata image. It runs the deck backfill on den (podman) and the
# data.keyforge.cards service on Cloud Run (kfdata serve, ADR 0009). CGO is off, so the
# binary runs on a distroless static image.
FROM golang:1.27 AS build

WORKDIR /src

# Dependencies are copied first so a source-only change reuses the module layer.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=0 GOOS=linux
# nodynamic makes the WebP encoder use only its Go code. The distroless image
# has no libwebp to load.
RUN go build -tags nodynamic -trimpath -ldflags="-s -w" -o /out/kfdata ./cmd/kfdata

# Run as a non-root user with no shell and no package manager. The raw store
# is a volume at /data/raw.
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/kfdata /kfdata

USER nonroot:nonroot
WORKDIR /data

ENTRYPOINT ["/kfdata", "-root", "/data/raw"]
