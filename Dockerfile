FROM golang:1.26.12 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=unknown
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-X github.com/sincerefly/xshr/internal/cli.Version=${VERSION} -X github.com/sincerefly/xshr/internal/cli.Commit=${COMMIT}" -o /xshr ./cmd/xshr
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* && mkdir /data && chown 65532:65532 /data
COPY --from=build /xshr /usr/local/bin/xshr
COPY LICENSE /usr/share/licenses/xshr/LICENSE
COPY internal/render/assets/*.LICENSE internal/render/assets/*.NOTICE internal/render/assets/VERSIONS.txt /usr/share/licenses/xshr/
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["xshr"]
CMD ["serve","--config","/etc/xshr/server.yaml"]
