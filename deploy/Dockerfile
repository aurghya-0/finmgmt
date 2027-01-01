# Build finmgmt and run its hosted sync server, web dashboard and MCP endpoint.
FROM golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/aurghya-0/finmgmt/internal/version.Version=${VERSION}" \
    -o /out/finmgmt .
RUN mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build --chown=nonroot:nonroot /out/finmgmt /usr/local/bin/finmgmt
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV FINMGMT_DIR=/data
VOLUME ["/data"]
EXPOSE 8787
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/finmgmt"]
CMD ["serve", "-addr", "0.0.0.0:8787"]
