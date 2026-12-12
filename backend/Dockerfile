# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && mkdir -p /out/data/uploads

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /out/migrate /out/worker /usr/local/bin/
# Upload directory owned by the runtime user, so a fresh Docker volume inherits it.
COPY --from=build --chown=65532:65532 /out/data /data
ENV STORAGE_DIR=/data/uploads
USER nonroot:nonroot
EXPOSE 8000
ENTRYPOINT ["/usr/local/bin/api"]
