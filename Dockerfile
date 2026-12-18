FROM golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS base

FROM base AS packs
COPY respacks.sha256 /tmp/respacks.sha256
WORKDIR /respacks
RUN set -eu; \
    test -s /tmp/respacks.sha256; \
    while read -r hash file; do \
        curl --fail --silent --show-error --retry 3 --max-time 180 \
            --max-filesize 67108864 "https://respacks.mon.im/$file" -o /tmp/pack.zip; \
        echo "$hash  /tmp/pack.zip" | sha256sum -c -; \
        name=$(echo "$file" | sed 's/%20/ /g; s/%2B/+/g'); \
        mv /tmp/pack.zip "$name"; \
    done < /tmp/respacks.sha256

FROM base AS builder
WORKDIR /src
COPY go.mod *.go ./
COPY assets/ assets/
ENV GOPROXY=off
RUN go vet ./... && go test ./... && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /0x40hues .

FROM scratch
COPY --from=packs /respacks/ /respacks/
COPY --from=builder /0x40hues /0x40hues
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/0x40hues"]
