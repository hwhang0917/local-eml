#!/bin/sh
# Entry point of the benchmark container (see bench/README.md). For each size:
# generate mock mail, import it into a fresh library through the real HTTP
# API, time the pages and searches, and run the store micro-benchmarks.
#
#   bench.sh [size ...]      sizes like 10k 100k 1m 2.5m (default: 10k 100k)
#
# Environment: SCALE (attachment size factor, default 0.02), STORE_BENCH
# (1 = also run go test -bench in internal/store, default 1), JA (1 = install
# the Japanese reading pack after import, default 1), SEED (default 1),
# OUT (default /results).
set -eu

SCALE=${SCALE:-0.02}
STORE_BENCH=${STORE_BENCH:-1}
JA=${JA:-1}
SEED=${SEED:-1}
OUT=${OUT:-/results}
WORK=${WORK:-/work}
[ $# -gt 0 ] || set -- 10k 100k

count() {
	awk -v s="$1" 'BEGIN {
		n = s; u = tolower(substr(s, length(s)))
		if (u == "k") n = substr(s, 1, length(s) - 1) * 1000
		else if (u == "m") n = substr(s, 1, length(s) - 1) * 1000000
		if (n !~ /^[0-9]+(\.0*)?$/ || n < 1) { print "bad size: " s > "/dev/stderr"; exit 1 }
		printf "%d\n", n
	}'
}

for s in "$@"; do count "$s" >/dev/null; done

run="$OUT/$(date -u +%Y%m%d-%H%M%S)"
mkdir -p "$run"
echo "local-eml benchmark: sizes $*, attachment scale $SCALE -> $run"
local-eml version | tee "$run/version.txt"

ja=""
[ "$JA" = 1 ] && ja="-ja-pack $(ls /opt/packs/japanese-*.dict)"

for s in "$@"; do
	n=$(count "$s")
	dir="$run/$s"
	mkdir -p "$dir"
	echo "== $s ($n emails)"
	rm -rf "$WORK"
	t0=$(date +%s)
	bench-gen -n "$n" -seed "$SEED" -size-scale "$SCALE" -out "$WORK/mail" > "$WORK.manifest.log"
	echo "  generated in $(( $(date +%s) - t0 ))s"
	# shellcheck disable=SC2086
	bench-run -bin local-eml -data "$WORK/mail" -home "$WORK/home" -out "$dir" -label "$s" $ja
	rm -rf "$WORK"
	if [ "$STORE_BENCH" = 1 ]; then
		echo "  store micro-benchmarks ($n emails)"
		LOCAL_EML_BENCH_N=$n store.test -test.run '^$' -test.bench 'ListEmails|ListAttachments' \
			-test.benchtime 5x -test.timeout 0 > "$dir/store-bench.txt" 2>&1 || true
		grep '^Benchmark' "$dir/store-bench.txt" || tail -5 "$dir/store-bench.txt"
	fi
done

bench-run -summarize "$run" > "$run/SUMMARY.md"
echo
cat "$run/SUMMARY.md"
