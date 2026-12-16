# syntax=docker/dockerfile:1.7
# Ein Image für alle Befehle der API: serve, worker und migrate (opngw.yaml wählt per `start`).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
# Die Flow-Engine ist ein eigenes Modul (replace in go.mod).
COPY pkg/flows/go.mod pkg/flows/
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/manduo ./cmd/manduo

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/manduo /usr/local/bin/manduo
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/manduo"]
CMD ["serve"]
