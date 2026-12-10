# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X playtrail/internal/server.Version=${VERSION}" -o /out/playtrail ./cmd/playtrail

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 playtrail && mkdir /data && chown playtrail /data
COPY --from=build /out/playtrail /usr/local/bin/playtrail
COPY --from=build /src/licenses /usr/share/licenses/playtrail
USER playtrail
ENV PLAYTRAIL_DATA_DIR=/data PLAYTRAIL_PORT=4110
VOLUME /data
EXPOSE 4110
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s CMD wget -qO- "http://127.0.0.1:${PLAYTRAIL_PORT}/healthz" || exit 1
ENTRYPOINT ["playtrail"]
CMD ["serve"]
