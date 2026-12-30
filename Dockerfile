FROM golang:1.25.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /xshr ./cmd/xshr
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* && mkdir /data && chown 65532:65532 /data
COPY --from=build /xshr /usr/local/bin/xshr
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["xshr"]
CMD ["serve","--config","/etc/xshr/server.yaml"]
