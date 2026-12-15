# NeoKit performance regression run

Use the original Linux x86-64 benchmark host with two otherwise idle vCPUs.
This opt-in suite uses NeoKit's external fixtures. It needs Python 3, wrk,
taskset, iproute2 and permission to create a private network namespace.
The compiler build and native test suite have no dependency on this harness.

## Inputs

Use a clean scratch directory with these checkouts and toolchains.

| Directory | Revision |
| --- | --- |
| neokit | v0.1.0-alpha.3, cd3d9c6 |
| neokit/bench | neokit-bench cbc1ac0 |
| neo-libs | v0.1.1, 6231054 |
| neo-22 | Neo 0.2.22 Linux x86-64 |
| neo-26 | Neo 0.2.26 Linux x86-64 |
| neo-next | Candidate toolchain with matching runtime and standard library |
| neo | This checkout, for the runner |

Use Clang 19.1.7 and Bun 1.3.13. Record the candidate commit and tool versions
alongside the result. Use fresh caches for each build. Leave the apps, their
generated sources and the default Linux HTTP backend unchanged.

~~~bash
set -eu
ulimit -s 65536
base=$PWD
unset NEOC NEO_ROOT NEO_HTTP_URING NEOKIT_REVALIDATE_TOKEN
(cd neokit && bun install --frozen-lockfile)
for version in 22 26 next; do
  export NEO_HOME="$base/neo-$version"
  export XDG_CACHE_HOME="$base/cache-$version"
  (cd neokit
   ./neokit build --app examples/saas --out "build/$version/saas"
   ./neokit build --app examples/features --out "build/$version/features"
   ./neokit build --app bench/frameworks/apps/axon --out "build/$version/catalog")
done
sha256sum neokit/build/{22,26,next}/{saas,features,catalog}/server > binaries.sha256
unshare -n bash -ec '
  ip link set lo up
  python3 neo/bench/neokit/regression.py neokit neokit/build/next run.jsonl --seconds 7
'
~~~

## Acceptance

The runner alternates order over seven pairs per workload. The server runs
with one worker on CPU 0. The client runs on CPU 1. Each HTTP sample uses
one wrk thread and 32 keep-alive connections after a one-second warmup.
The fresh cache must show MISS, HIT and then STALE, within its one-second
TTL and ten-second stale window. Keep sample durations between 4 and 8 seconds.

| Route | Reference | Minimum req/s |
| --- | --- | ---: |
| /api/metrics?range=90 | 0.2.22 | 66,307 |
| /cached | 0.2.22 | 62,752 |
| /customers?records=10000 | 0.2.22 | 9,402 |
| /large?n=1000&seed=17&token=compile-benchmark | 0.2.26 | paired baseline |

Each HTTP median rate must also meet the same-run reference and median p99
must be no higher. The runner checks response samples before and after load
and rejects wrk socket, timeout and HTTP errors. Streaming compares time to
the initial shell and completion over ten requests per sample. Realtime
compares delivery latency to 64 subscribers over three updates after warmup,
checks sequence and payload agreement, and verifies replay from the prior
event ID. Both use 0.2.26 and require medians no slower than the reference.

A failed comparison or incomplete run exits nonzero. Results include raw
timings for examining variance. Each run needs a new output file. Keep all
trials when repeating borderline results. Check the native networking suite
separately for partial writes, pipelining, cancellation and queue ownership.

The async comparison uses five batches of 32 requests to a loopback peer
that waits 500 ms before responding. After a 90 ms lead time, each batch
sends 48 sequential health requests over fresh connections. The peer must
still have all 32 requests in flight before and after the probes. The runner
checks every response and records all 240 health timings per sample.
Median health latency, p99 health latency and median batch duration must
each match or beat 0.2.26. Use `--case async` to investigate that workload
alone. A single workload cannot establish a full pass.
