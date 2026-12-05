FROM golang:1.23 AS base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal

FROM base AS test
RUN go test -race -count=1 ./...

FROM base AS build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/wallet ./cmd/server && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/wallet /wallet
COPY --from=build --chown=65532:65532 /out/data /data
ENV PORT=8080 DB_PATH=/data/wallet.db
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/wallet"]
