# Build the browser client. Node 24 includes node:module stripTypeScriptTypes.
FROM node:24-bookworm-slim AS client-build
WORKDIR /src
COPY client/ ./client/
COPY IMG_0402.webp ./client/IMG_0402.webp
RUN node client/build.mjs

# Build the Go game server with the version required by server/go.mod.
FROM golang:1.27.5-bookworm AS server-build
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/saserver ./cmd/saserver

# Runtime image. Game data and art assets are required by the original client/server.
FROM debian:bookworm-slim
WORKDIR /app
RUN mkdir -p /var/data /app/bin
COPY config.yaml ./config.yaml
COPY gamedata/ ./gamedata/
COPY assets/ ./assets/
COPY --from=client-build /src/client/index.html ./client/index.html
COPY --from=client-build /src/client/IMG_0402.webp ./client/IMG_0402.webp
COPY --from=client-build /src/client/stoneage-side-left.jpeg.JPG ./client/stoneage-side-left.jpeg.JPG
COPY --from=client-build /src/client/stoneage-side-right.jpeg.JPG ./client/stoneage-side-right.jpeg.JPG
COPY --from=client-build /src/client/dist/ ./client/dist/
COPY --from=server-build /out/saserver ./bin/saserver

ENV PORT=10000
ENV DATABASE_PATH=/var/data/saserver.db
EXPOSE 10000
CMD ["/app/bin/saserver"]
