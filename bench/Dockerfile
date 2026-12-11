# Benchmark image for `make bench`; see bench/README.md.
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG COMMIT=unknown
ENV CGO_ENABLED=0
# Same flags as `make go-build`, minus the Wails window (the benchmark only
# talks to the HTTP API). The web bundle isn't built: no page is rendered.
RUN go build -trimpath -ldflags "-s -w -X main.version=$(cat VERSION) -X main.commit=${COMMIT}" \
        -o /out/local-eml ./cmd/local-eml \
 && go build -trimpath -o /out/bench-gen ./bench/gen \
 && go build -trimpath -o /out/bench-run ./bench/run \
 && go test -c -trimpath -o /out/store.test ./internal/store
# The optional Japanese reading pack, checked against the hash the app pins
# (internal/japanese/pack.go), so by:sound can read kanji in the benchmark.
RUN url=$(sed -n 's/^\tPackURL *= "\(.*\)"/\1/p' internal/japanese/pack.go) \
 && sum=$(sed -n 's/^\tPackSHA256 *= "\(.*\)"/\1/p' internal/japanese/pack.go) \
 && ver=$(sed -n 's/^\tPackVersion *= "\(.*\)"/\1/p' internal/japanese/pack.go) \
 && mkdir -p /out/packs && curl -fsSL -o "/out/packs/japanese-$ver.dict" "$url" \
 && echo "$sum  /out/packs/japanese-$ver.dict" | sha256sum -c -

FROM debian:bookworm-slim
COPY --from=build /out/local-eml /out/bench-gen /out/bench-run /out/store.test /usr/local/bin/
COPY --from=build /out/packs /opt/packs
COPY bench/bench.sh /usr/local/bin/bench.sh
VOLUME /results
ENTRYPOINT ["bench.sh"]
