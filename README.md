# Neo

A programming language made for LLMs, with one goal: native code at least as fast as Rust, and parallel by default like Go.

Pipeline, same shape as rustc:

```
source (.neo)  ->  content-addressed graph  ->  refinement checker  ->  LLVM IR  ->  native binary
                  (module loading)            (proof obligations)     (Neo backend)    (Clang + link)
```

The native compiler emits LLVM IR directly from `compiler/src/llvm.neo`. The application and
the runtime in `runtime/*.neo` compile together into one LLVM module and then
a native executable. Allocation, memory operations, formatting, scheduling and
HTTP handling are Neo source. Linux uses direct ARM64 or x86-64 kernel
syscalls and builds a static ELF with no interpreter, shared libraries or CRT.
On ARM64 macOS, the runtime uses libSystem for parallel dispatch and
resolving Mach-O stack frames. Native `neoc` builds itself and compiles runtime sources by default. Clang and a
linker supply machine code generation and linking; the installer brings both
where a machine has none.
The macOS restriction comes from Apple's
[ARM64 executable loader](https://github.com/apple/darwin-xnu/blob/main/bsd/kern/mach_loader.c).

## Install

```sh
curl -fsSL https://neolang.dev/install.sh | sh
neo doctor
```

`neo doctor` checks the compiler and linker by building and running a small
program. Native bundles include the compiler and runtime sources.
From a checkout, run `./compiler/bootstrap.sh` with an installed native release,
or pass `--seed /path/to/neoc` to select a native compiler.
See [docs/getting-started.md](docs/getting-started.md).

## Build profiles

`./neo build file.neo -o app` uses the native compiler at LLVM `-O2`.
`--dev` selects `-O1`, and `--opt-level 0..3` overrides either profile.
`--target TRIPLE` overrides Clang's detected target. To rebuild the compiler
from the checkout, run `./compiler/bootstrap.sh`.

A build targets the oldest processor of its architecture, so the executable
runs on any of them. On x86-64 the body of every parallel `sum` and array
comprehension is compiled a second time for processors with AVX2 and FMA
(x86-64-v3, 2013 and later), and the program picks one of the two when it
runs: the same executable uses four-wide vectors where the processor has
them. Because a float `sum` may add its terms in any order, its last bits
can then differ between processors, as they already can between worker
counts. A `sum` or comprehension whose term is itself a loop over numbers
gets a third copy for processors with AVX-512 (x86-64-v4), which advances
sixteen of those loops together; sorting up to 128 integers uses a sorting
network of vector steps on processors with AVX2 or AVX-512. `NEO_WIDE=0` at
build time leaves the extra copies out.

`--cpu NAME` (or `NEO_CPU`) compiles the whole program for one of Clang's
processor names instead: `--cpu x86-64-v3`, or `--cpu native` for everything
the building machine has. An executable built that way stops with an illegal
instruction on a processor without those extensions.

An executable's module holds only the functions its entry point, its exported
functions and the startup code can reach, so a small program does not pay for
optimising the rest of the runtime and the libraries. The native compiler
honours `inline fn` and `cold fn`. It also marks every pure function of at most
400 lowered lines as worth expanding, and `-O2` and `-O3` builds raise LLVM's
limit for those functions (`-inlinehint-threshold=2000`); `--dev` builds do not.
A program that can reach no function that starts a thread has one thread, so
its reference counts are plain loads and stores instead of atomic operations.

The runtime is the same for every program, so a build compiles it once and
keeps the object in `NEO_CACHE_DIR`, else `$XDG_CACHE_HOME/neo`, else
`~/.cache/neo`. Later builds compile only the program, link the kept object,
and skip the proof check of the runtime sources that object was built from.
The object is found again by the compiler binary, the runtime sources, the
target, the optimisation level and Clang, so changing any of them builds a
new one. Clang's default target is remembered in the same directory.
`NEO_RUNTIME_CACHE=0` compiles the runtime with the program as one module, as
do `--emit-llvm`, `--seed-runtime` and `--allow-unproven`, and any build that
cannot create the cache directory.

All levels and profiles retain type/refinement checking and checked
arithmetic. `--report` includes compiler phase timings (parse, elaborate,
check, lower, LLVM, clang compile and link) and the optimization settings.

The Python reference compiler is no longer in the repository; it is in the
`v0.2.4` tag. Its own inlining budgets (`NEO_INLINE_BUDGET`,
`NEO_INLINE_EXPANSION`) and library inlining hints went with it.
[RESULTS-compile-time-x86-linux-2026-11-03.md](RESULTS-compile-time-x86-linux-2026-11-03.md)
measured that compiler.

The proof engine keeps integral constraints in arbitrary-precision integers,
clearing rational denominators by positive exact scaling during elimination.
The optional `--library-cache DIR --library-root dependency-path` path reuses
checked dependency objects and optimized IR, statically linked into the final
executable. All application bodies/signatures remain checked. Changes in
dependency sources, imported types, compiler or flags invalidate the artifact;
corrupt artifacts are rebuilt. Neo Web uses `./web prepare` for this step.

Whole-program builds send LLVM only reachable internal bodies; public ABI entries and
address-taken callbacks/parallel regions are preserved. These are build-time
changes and add no runtime dependencies.

## What the design changes

- **Proofs replace checks.** Every array index, division and range carries a
  proof obligation. The checker discharges it from parameter refinements,
  range bounds, branch conditions and `check` nodes using Fourier-Motzkin
  elimination over integer constraints. An unproven obligation is a compile
  error with a counterexample, never a silent runtime check.
- **Parallel by default.** For programs with a pure main, the compiler
  divides eligible top-level sums and array comprehensions into up to
  `NEO_THREADS * 8` chunks. Compiler-certified allocation-free regions
  use a persistent Linux worker pool or synchronous Apple Dispatch on
  ARM64 macOS. `NEO_THREADS=1` runs them on the caller. Linux can use
  fork workers with borrowed inputs and controlled shared output buffers
  for other eligible regions. macOS runs those regions serially.
  Raw `process_fork` does not isolate preexisting ordinary heap
  mappings; see the language contract. Workers are joined after each
  region. Ranges below 1,024 elements run
  sequentially to avoid process startup overhead. Nested comprehensions and functions called
  from inside a region are compiled in sequential mode, so regions never nest.
  Comprehensions producing owned strings or nested arrays run sequentially;
  allocations made inside a child cannot become parent-process pointers.
  Cheap straight-line vector bodies also use an estimated work threshold, so
  a small pass can run sequentially within a larger configured CPU budget.
- **Content-addressed graph.** Functions and nodes are named by the hash of
  their structure with variables as binder distances. Renaming changes no
  hash; builds are cached by program hash.
- **Compiler-owned memory.** Arrays are `{ptr, len, owned}`. Ownership moves
  along a uniqueness discipline: an array variable whose every control-flow
  path uses it at most once as a whole (passed to a call, updated with `set`,
  returned, stored into a loop state) is moved at that use, and `set(a, i, v)`
  then updates the buffer in place instead of copying. A field of a record the
  function owns moves the same way at its last use when nothing reads the
  record as a whole or that field afterwards, so a growable buffer kept in a
  record (`Rows { slots=set(rows.slots,at,v), count=at+1 }`) is also updated in
  place. Whatever still owns a
  buffer at scope exit frees it. No GC, no refcounts, no `Rc`. The Neo runtime
  implements power-of-two free lists over kernel-mapped memory. Small blocks
  come from slabs. Freed mapped blocks stay on their class list while those of a
  heap kind total at most 64 MiB; a block beyond that is parked, one per heap
  kind, and the next allocation of its size class takes it back with its pages
  resident. Parking unmaps the previously parked block and every new allocator
  mapping unmaps both parked blocks first, so resident memory never exceeds what
  was live before the free. On Linux, private managed blocks of 4 MiB or more ask
  for transparent huge pages over the 2 MiB regions their bytes fully cover, and a
  program whose parallel regions all run on threads keeps managed arrays in
  private pages at any worker count. There is no malloc/free library dependency.
- **Compiler-chosen layout.** `Arr Body n` for a scalar numeric record is stored
  struct-of-arrays inside one buffer, fields ordered by size; the program
  indexes records and never sees the layout.
- **Bounded arithmetic.** A conservative compiler pass propagates signed
  integer and array-element intervals through pure calls, branches and loops.
  For a small bounded dividend, `% constant` becomes a few comparisons and
  subtractions, using 32-bit arithmetic when its bounds permit. This makes the
  HTTP stencil cheaper without changing its source, passes or checksum.
  Possible overflow, unknown inputs and effect boundaries keep conservative
  bounds. `NEO_RANGE=0` disables the optimization for differential checks.
- **Compile-time evaluation.** Ordinary functions are pure, so a call whose
  arguments are all literals is run by the compiler and replaced by its result
  (`escape("Ben & Jerry's …")` becomes a constant; `NEO_FOLD=0` disables).
  Calls to `effect fn` and `extern fn` are never evaluated at compile time.
- **Inlining into `concat`.** A call whose body is a `concat` is inlined at a
  `concat` argument and the nested concat flattened, so `concat(acc, row(i))`
  appends the row's pieces straight onto `acc` with no intermediate buffer
  (`NEO_INLINE=0` disables).
- **Cross-iteration vectorisation.** A `sum` whose body is scalar arithmetic,
  possibly with a data-dependent `loop` and calls to small scalar functions,
  evaluates 16 iterations at a time: `if` becomes `select` and the loop
  runs while any lane is active, freezing finished lanes with masks. LLVM
  cannot vectorise such loops because each iteration's trip count is data
  dependent; the Neo graph has no dependencies between iterations, so the
  compiler may (`NEO_VEC=0` disables it). Mandelbrot's escape loop is the
  canonical case. Scalar numeric `arr` bodies also use four-lane vectors with
  affine array reads. The compiler finds an interior where every speculative
  read is valid; edges and tails remain scalar. Overflow checks stay active
  unless existing proofs establish safety. Both paths are allocation-free.
- **Structured diagnostics.** `neo check FILE --diagnostic-format json` prints
  the first error as JSON: its kind and position, and for a failed proof the
  goal, values that break it (when small ones exist) and suggested fixes. An
  agent can act on it without parsing prose. `human` prints the same as text.

## Usage

The [latest N-body and map-memory results](RESULTS-nbody-map-linux-2026-10-25.md)
include compiler/stdlib changes, unchanged-workload benchmarks, correctness
checks and dependency audits.

The [0.1 language contract](docs/language-v01.md) describes generic types,
checked enums and Result binds, scoped resources, efficient collections,
bounded process channels, DNS/streaming HTTP, experimental pure-Neo TLS,
[packages and registry snapshots](docs/language-v01.md#registry-snapshots), LSP and release tooling, with their current limits.

The [application guide](docs/getting-started.md) covers modules, owned data,
structured errors, capabilities, project commands, the JSON CLI, persistent notes,
and durable webhook delivery. Run `./neo test` for the whole test suite,
described below.

The [JSON optimization report](RESULTS-json-optimized-linux-2026-10-24.md) compares
the unchanged dynamic JSON workload against the preserved Neo binary, Rust/serde
and Bun, with strict validation, ownership regressions and dependency audits.

For a standalone HTML example and the matching production Bun + React
implementation, see [the SSR example](examples/README-ssr.md).
The [JSX-to-Neo prototype](examples/jsx-ssr/README.md) compiles a small subset
of React-style TSX components into ordinary Neo functions, outside the language core.

```bash
./neo build examples/mandel.neo -o mandel && ./mandel 3000 3000 2000
./neo build examples/http.neo -o http && ./http 8080   # HTTP server: / and /smooth/N
./neo build examples/sieve.neo -o sieve && ./sieve 100000000   # sieve via set
./neo build examples/nbody.neo -o nbody && ./nbody 4096 20     # numeric record reductions
./neo check examples/unproven.neo --diagnostic-format json   # proof diagnostic, exit 1
./neo build examples/stencil.neo --emit-llvm | less
./neo graph examples/mandel.neo              # content hashes
```

The native build uses Clang (15 or newer, for opaque pointers) and a linker, the
system's or those that `install.sh` adds in `~/.neo/toolchain`, on
ARM64 macOS/Linux or x86-64 Linux (little-endian kernel syscall backends;
`docker build -f Dockerfile.linux-test -t neo-linux-test . && docker run --rm neo-linux-test`
runs the verification on ARM64 Ubuntu). Both use HTTP worker processes and
event loops written in Neo over kernel epoll (Linux) or poll (macOS) syscalls. Other CPU
architectures need their own kernel ABI backends before they can build.

`./neo test` runs the whole suite: unit tests, documentation examples, the
cases in `neo.toml` and the manifests its `[tool.neo] integration` entry lists:

- `tests/integration.neo.toml`: the examples and runtime fixtures;
- `tests/language.neo.toml`: language, collections and JSON;
- `tests/network.neo.toml`: crypto, TLS and HTTP;
- `tests/runtime.neo.toml`: runtime, process and tooling;
- `compiler/tests/differential.neo.toml`: frozen outputs of the old Python
  reference compiler (check verdicts and the output of built programs);
- `compiler/tests/tooling.neo.toml`: fmt, init, projects, packages, build
  options, parse and module dumps, and a parse and fmt idempotence pass over
  the repository's sources.

```bash
./neo test                          # everything
./neo test tests/network.neo.toml   # one manifest
./neo test --unit-only              # without the integration manifests
```

Drivers are in `tests/drivers/` and `compiler/tests/*.neo`, frozen vectors in
`tests/vectors/` and goldens in `compiler/tests/golden/`. The case format is
in [docs/getting-started.md](docs/getting-started.md); [tests/porting/README.md](tests/porting/README.md)
records how the Python tests were ported. The former smoke scripts are cases
now: `http-smoke` in `tests/network.neo.toml`, `kernel-runtime-*` in
`tests/runtime.neo.toml`, and `compute-*`, `bounded-stencil-smoke` and
`vector-arrays-smoke` in `tests/language.neo.toml`. The `kernel-runtime-*`
cases exercise allocation reuse, memory operations, direct syscalls and
shared-memory workers; `kernel-runtime-static-audit` audits executable imports.

The full suite is verified on x86_64 Linux. It needs clang, ld.lld, binutils
(`nm`, `readelf`), openssl, go, curl, tar and gzip on `PATH`; openssl and go
are live TLS and HTTP peers. Two parts are opt-in. `NEO_TEST_NETWORK=1` adds
live TLS and X.509 checks against internet sites. `NEO_TEST_ROOT_CHECKS=1`,
run as root on Linux, reruns the static binaries of the HTTP server, the
language and crypto kernel, the agent fixtures and the map workload in an
empty chroot:

```bash
NEO_TEST_ROOT_CHECKS=1 ./neo test tests/runtime.neo.toml
```

To rebuild and compare the current HTTP runtime with Rust (hyper/tokio), Go
(net/http), and Bun (Bun.serve) on Linux, including CPU per request, latency,
RSS, PSS and executable size, with wrk, cargo, go and bun on `PATH`:

```bash
NEO_BENCH_REPORT=report.md ./neo run --dev bench/run.neo -- servers 3 > runs.jsonl
```

Before loading a server, the runner checks every route against frozen
references. It then prints one JSON record per run and writes a Markdown
summary. `NEO_BENCH_SERVERS` and `NEO_BENCH_SCENARIOS` take comma-separated
subsets. `NEO_BENCH_NEO`, `NEO_BENCH_RUST` and `NEO_BENCH_GO` supply prebuilt
servers, and `NEO_BENCH_BEFORE` adds an earlier Neo server.
`bench/http/protocol_test.neo` checks a running server's pipelining,
byte-at-a-time delivery, POST body skipping and 300 idle connections.

The [NeoKit regression suite](bench/neokit/README.md) compares unchanged
JSON, cache, customer directory, large SSR, streaming and realtime workloads
with pinned Neo releases on Linux.

The older `RESULTS-http.md` and `RESULTS-http-compute.md` describe the
removed C runtime. The macOS reports came from an earlier Python harness,
which is still in the `v0.2.4` tag.

The current harness includes both default-worker and single-worker
scenarios; worker settings are not CPU affinity. CPU and memory include every
worker process. Aggregate RSS can count shared pages more than once; PSS
apportions them.

The reproducible Linux tool image is `tests/Dockerfile.bench`. Use
`docker run --init` so orphaned test workers are reaped.

The bounded-arithmetic compiler comparison is in
[`RESULTS-http-stencil-linux-2026-10-23.md`](RESULTS-http-stencil-linux-2026-10-23.md)
and [`RESULTS-http-stencil-macos-2026-10-23.md`](RESULTS-http-stencil-macos-2026-10-23.md).
Both retain the same HTTP workload and runtime source as the preceding
kernel-runtime reports, with fresh Rust/Go/Bun measurements and import audits.

The current standalone stencil comparison is in
[`RESULTS-stencil-optimized-linux-2026-10-24.md`](RESULTS-stencil-optimized-linux-2026-10-24.md).
`./neo run --dev bench/run.neo -- compute` repeats the Neo side of that
workload: the `stencil` and `stencil-small` cases of `bench/compute.neo.toml`.
With `NEO_BENCH_COMPARE=DIR`, it also runs binaries from DIR named after the
cases, with the same arguments, and checks that their output matches. The
Python harness behind the report, which also covered Rust and Go across
sizes and CPU budgets, is in the `v0.2.4` tag.

The current Linux epoll backend and container SSR comparison with Rust and
Bun are documented in
[`RESULTS-http-epoll-docker-linux-2026-10-24.md`](RESULTS-http-epoll-docker-linux-2026-10-24.md).
It includes the previous poll image and the same executable's poll fallback,
with both the single-CPU improvement and multicore throughput tradeoff retained.

## Language (textual projection)

```
fn stencil (xs : Arr i64 n) -> Arr i64 n
  = arr(i in 0..n)
      if i == 0 || i + 1 == n then xs[i]
      else (xs[i-1] + 2 * xs[i] + xs[i+1]) % 1000003

fn main (n : i64{n > 0}, iters : i64{iters >= 0}) -> i64
  = let ys = loop (a = arr(i in 0..n) (i * 2654435761) % 1000003, k = 0)
               while k < iters
               next (stencil(a), k + 1)
               yield a in
    sum(i in 0..n) ys[i]
```

Types: `i64`, `f64`, `u8`, `u16` (UTF-16 code units), `bool`, record types declared with
`type Body = { x : f64, m : f64 }`, and `Arr T n` (n is a size variable bound
from the argument; in a return type the size may be an expression over the
parameters, `Arr u8 (n + m)`, or `_` when the caller learns it at runtime).
Parameter refinements go in braces; a return refinement names the value
`result`: `fn digits (v : i64{v >= 0}) -> i64 {result >= 1}`. The checker
proves it from the body and uses it at every call site. Expressions: `let ... in`,
`if ... then ... else`, `sum(i in lo..hi) e`, `arr(i in lo..hi) e`,
`loop (state = init, ...) while c next (...) yield e`, `check p in e`,
`len(xs)`, `f64(x)`, `i64(x)`, `u8(x)`, `u16(x)` (wrapping, like `u8`), `sqrt(x)`, byte strings `"GET / "`
(type `Arr u8 6`) and byte literals `'G'`. Records: `Body { x = 1.0, m = 2.0 }`,
`b.x`, `b with { x = b.x + 1.0 }`; `sum` over a record type adds fieldwise.
`set(a, i, v)` is `a` with `a[i] = v`, updated in place when `a` is uniquely
owned (see [examples/sieve.neo](examples/sieve.neo)). `concat(a, b, ...)` joins
byte arrays (or `Arr u16` arrays) in one allocation; when `a` is uniquely owned and its buffer has
spare capacity the result is appended in place, so `loop (acc = "", …) next
(concat(acc, piece), …)` builds output in amortised linear time. A loop state may carry an invariant,
`loop (i : i64{i >= 0} = 0, ...)`: the checker proves it holds initially and is
preserved by `next`, and uses it as a fact inside the loop. Integer arithmetic
wraps; floats are strict IEEE with no fused multiply-add, matching Rust,
except that `sum` over `f64` is order-free (the compiler may reassociate and
vectorise it; the parallel version already sums in chunks).
An else-if chain comparing one variable or field against four or more integer,
byte or `u16` constants (including `match` on an enum) lowers to one LLVM
`switch`, a jump table when dense (`NEO_SWITCH=0` keeps the branches).
In-place writers (`set`, `byte_write_le`, `byte_copy`) mark their result as the
only reference to its buffer; moves through records, helpers and loop states
keep that mark unless the binding was shared, so later writes skip the
reference-count test (`NEO_UNIQUE=0` disables). A loop state written only by
such writers (possibly chosen by `if`) is made unique once at loop entry.

Facts the checker has in scope: parameter refinements; `lo <= i < hi` for the
variable of `arr(i in lo..hi)` and `sum(i in lo..hi)`; the condition inside
the `then` branch and its negation in `else`, and the left operand of `&&`
while checking the right; loop invariants, plus the loop condition inside
`next` and its negation at `yield`; `len(xs) >= 0`. About opaque terms it
knows: a call's return refinement, the invariant of the state a loop yields,
both branches of an `if`, `x * y >= 0` when both factors are non-negative
(and `x * y >= y` when `x >= 1`), `b*q <= a < b*q + b` for `q = a / b` with a
positive constant `b` (and `q >= 0` when `a >= 0`), `-b < a % b < b`, and
`sum … >= 0` when the body is, `0 <= bit_and(x, c) <= c` for a constant
`c >= 0`, and that two reads of the same field of one binding (`r.pos`) are
equal. Anything else needs a `check`. What a call's return refinement says
holds only where the call ran: such facts carry the path conditions under
which they were produced (branches, short-circuits, loop and comprehension
guards, `check`s), and prove a goal only when its conditions include them;
an `if` passes each branch's facts on, guarded by that branch's condition.

Array sizes: a parameter's size must be a variable (`xs : Arr i64 n`); a
return type may use a variable, an expression over parameters, `_`, or a
constant written in parentheses, `Arr i64 (16)`.

### Effects and the Neo runtime

`fn` declares a pure function. `effect fn` permits I/O, foreign calls and
trusted low-level memory operations. A pure function cannot call an effect
function; neither can a refinement or a comprehension body. An effectful
entry point is explicit:

```text
effect fn main (port : i64{port > 0, port < 65536}) -> i64
  = serve(port, handle)
```

`serve(port, handler)` calls `ax_serve`, implemented in `runtime/http.neo`.
The accept/read/write loop, HTTP framing, partial writes, keep-alive,
pipelining and connection cleanup are Neo code. `handler : Arr u8 n ->
Arr u8 _` remains a pure function from request bytes to response bytes.
The implementation starts one worker process per configured CPU, with
`NEO_THREADS=N` selecting a worker count. With more than one worker the parent
process only supervises: a worker that exits while the server is not shutting
down is replaced (a second later if it lived less than one). Each worker owns a
dense vector of up to 1,024 connections (`NEO_HTTP_CONNECTIONS=N` changes the
limit; a full worker answers 503), with an input buffer that starts at 2 KiB and grows on demand.
A shared accept turn and inherited notification socketpairs assign connections:
the worker with the fewest open connections gets it next. Under many short
connections a worker keeps the turn until it is up to 16 connections ahead. The
turn skips a worker that is being replaced.
Idle and slow connections are closed: headers must be complete 10 s after a
request's first byte (answered 408), a body must make progress every 30 s, a
response must make progress every 30 s, and a keep-alive connection may stay
idle for 60 s. `NEO_HTTP_HEADER_TIMEOUT_MS`, `NEO_HTTP_BODY_TIMEOUT_MS`,
`NEO_HTTP_WRITE_TIMEOUT_MS` and `NEO_HTTP_IDLE_TIMEOUT_MS` change them (0
disables one); every backend checks them once a second.
Each event can batch up to 64 responses, with a 256 KiB flush threshold. Retained
output buffers handle partial writes and backpressure; buffered complete
requests keep progressing even when no new input bytes arrive.
Linux serves with io_uring (Linux 6.1+): one ring per worker and one
`io_uring_enter` per loop for every queued operation. Each connection keeps
one multishot receive armed over a ring of provided buffers, instead of
queuing a receive (and usually a poll) per request, and has at most one send
in flight; `NEO_HTTP_URING_MULTISHOT=0` queues a receive per request (also
the fallback where the kernel refuses buffer rings). Where a ring cannot be created (older
kernels, Docker's default seccomp profile), it uses
persistent, level-triggered epoll registrations, with write readiness
enabled only for queued output or buffered requests. Registrations survive
ordinary requests; closing connections compacts their slots only after the
entire ready batch has been handled. `NEO_HTTP_URING=0` selects epoll,
`NEO_HTTP_URING=1` reports a fallback from io_uring, and
`NEO_HTTP_POLL=1` selects the previous Linux ppoll backend for diagnostics.
A server that calls `http_server_options` uses the same backends: the io_uring
loop runs interval timers, tasks, continuations and the shutdown grace period
as the epoll loop does. A connection that a continuation or a render stream
owns leaves the ring and is served by readiness, through one epoll instance
polled from the ring; ordinary requests on other connections stay in the ring.
For such a server `NEO_HTTP_POLL=1` selects epoll.
All backends use direct kernel syscalls and the same HTTP framing, batching and
worker assignment.
It supports Content-Length and chunked bodies. Requests it refuses are answered
with `Connection: close` (400 for invalid or ambiguous framing, 413 for a body
over 16 MiB, 431 for headers over 16 KiB); the connection then reads and
discards up to 1 MiB for up to 2 s before closing, so a client that is still
uploading sees the reply instead of a reset. `Expect: 100-continue` is answered
with `100 Continue` once the headers are in, or with 413 at once when the
declared body is over the limit. In handlers, `web_peer(request)` is the
connected client's address, and `web_client_ip(request)` and
`web_client_proto(request)` also read `X-Forwarded-For` and
`X-Forwarded-Proto`, but only through proxies listed in `NEO_TRUSTED_PROXIES`
(addresses or CIDR ranges, separated by commas or spaces). The previous
`NEO_SERVE=threads` mode has been removed. Compute regions run outside
request handlers. Process groups should be terminated as a
unit; HTTP children also exit after detecting that their parent has died.
The historical `RESULTS-http.md` files describe the earlier C runtime;
`RESULTS-http-native-2026-10-23.md` describes the intermediate single-worker
Neo runtime. The `RESULTS-http-kernel-*` reports describe this runtime.

`extern fn` declares a platform ABI symbol. External signatures use `i32`,
`i64`, `f64`, `ptr`, and `unit` (void return); variadic declarations use `...`.
`export` exposes a Neo function with an unmangled symbol name. Platform
constants and syscall wrappers live in `runtime/platform_macos.neo` and
`runtime/platform_linux.neo`. `extern` remains an opt-in interoperability
feature. The Darwin runtime declares `dispatch_apply_f` and `dladdr`. A libc-free Linux
link rejects unresolved extern symbols. For example, kernel process identity
is available without a foreign library:

```text
effect fn main () -> i64 = rt_getpid()
```

The systems boundary is intentionally **trusted and unchecked**: `ptr_add`,
`load_u8/i32/i64/ptr`, `store_u8/i32/i64/ptr`, `view`, `data`, `addr`,
`byte_uninit`, `invoke_region` and `handler_call` are only available in effect
functions.
The kernel boundary additionally exposes `syscall6`, `fork_syscall`,
`stack_alloc`, `runtime_state`, pointer/integer conversions and volatile
memory operations. Those primitives generate LLVM instructions/assembly;
they do not embed another language's runtime. Darwin's raw syscall ABI is
platform-specific, and its required loader dependency remains explicit.
On x86-64, `aes_round_low/high`, `aes_final_round_low/high`,
`carryless_mul_low/high` and `block_xor_low/high` are AESENC, AESENCLAST,
PCLMULQDQ and PXOR on 128-bit values held as two i64 halves. On Linux AArch64
they compute the same values with the ARMv8 Cryptography Extension (AESE,
AESMC, PMULL, EOR). Functions using them, and the callers they are inlined
into, are compiled with those target features. `aes_hardware()` says whether
the CPU has them (CPUID on x86-64, AT_HWCAP on Linux AArch64; it needs an
effect function but not `unsafe`). On other targets, macOS included, it is
false and the instructions trap.
They do not prove pointer validity, lifetimes, callback signatures or foreign
contracts. `data(array)` borrows a named byte array (or a static literal);
the pointer must not outlive or invalidate that storage. `view(ptr, length)`
creates a borrowed byte array with a nonnegative length obligation.
`byte_uninit(length)` allocates an owned byte array of that length without
filling it, for code that then writes every byte through `data()` (a body
read from a socket or decrypted in place); its contents are unspecified until
then. Normal
array bounds and refinement checking still applies to the runtime's pure
HTTP parser and to application code. This is an initial systems interface,
not a complete memory-safe FFI or effect capability system.

See
[examples/http.neo](examples/http.neo): `GET /` is hello-world, `GET /smooth/N`
runs 32 stencil passes and returns JSON, `POST /nbody` parses a JSON body and
runs the n-body model, and `GET /page/N` server-renders an HTML catalog
byte-identical to React's `renderToString` output for the same page. Request
parsing, integer and float formatting, JSON field lookup, HTML escaping and
concatenation are all Neo code there, with every array access proven in
range. Results: `RESULTS-http-compute.md` and `RESULTS-http-ssr.md`.

`main` takes `i64` arguments from argv; its refinements are checked at the
program boundary, which is the only place a runtime check is inserted
without the program asking for one.

The official [extensions](docs/extensions.md) `web` and `db` are written in Neo.
`neo init --web` creates an application that uses both. `web` builds sites with
pages, sign-in and live updates. `db`, called zetaDB before, is a persistent document
database with collections, computed fields, maintained aggregates, indexes,
transactions, snapshots and resumable HTTP/SSE watches, using kernel calls
directly. Its historical byte-key/value engine and benchmark reports remain
available in that project.

## Layout

```
compiler/src/    native lexer, parser, module loader, checker, LLVM backend and driver
compiler/tests/  tooling and differential manifests, drivers and goldens
neo              native launcher
compiler/bootstrap.sh  native compiler rebuild from a released seed
tests/           integration manifests, drivers, fixtures and frozen vectors
runtime/core.neo  allocator/free lists, memory operations, formatting, fork scheduling
runtime/http.neo multicore connection assignment, HTTP framing and response batches
runtime/http_linux.neo persistent Linux epoll registrations and ready-event dispatch
runtime/platform_*.neo kernel wrappers and platform-specific worker and trace support
examples/         mandel.neo, stencil.neo, http.neo, sieve.neo, nbody.neo, unproven.neo
bench/            Rust, Go, Bun and React (Bun and Node) equivalents; run.neo (compute, compile, http, maps, servers)
experiments/      agent-loop: four agents writing Neo from the README alone
RESULTS.md        compute benchmarks; RESULTS-http.md, RESULTS-http-compute.md,
                  RESULTS-http-ssr.md: HTTP; RESULTS-agent-loop.md: the agent experiment
Dockerfile.linux-test  builds and verifies on Ubuntu (clang 18, Neo kernel runtime)
```

## Not done yet

Ownership is a per-scope uniqueness analysis, not full region inference; a
variable used twice as a whole is borrowed everywhere and its buffer is copied
by `set`. Records now hold owned arrays and nested records, and arrays may contain managed
values. Managed-element comprehensions currently stay sequential. Safe-code
signed arithmetic now traps on overflow; explicit wrapping operations are available. The native compiler does not
emit proven facts as `llvm.assume`: in the Python reference compiler
(`NEO_ASSUME=1`), LLVM 21 did not use them to vectorise and they cost 15
percent on the stencil. The prover is
Fourier-Motzkin over linear constraints; non-linear index expressions need a
`check`. A general effect system (tokens for I/O,
files, time) needs finer-grained capabilities beyond the current `effect fn`
boundary. Vectorisation covers scalar sums and affine scalar array bodies;
loops with array state still dispatch each pass separately.

The freestanding runtime targets ARM64 macOS/Linux and x86-64 Linux. CLI float output uses a
17-significant-digit scientific formatter. It shares binary64 conversion
with `float_show`, which selects the shortest round-tripping decimal.
To regenerate the cached powers used for conversion, run
`go run scripts/decimal-table.go > stdlib/decimal_table.neo`.
Normal builds use the checked-in table. The standard library includes generic records/alternatives, scoped resources,
JSON, files, collections, DNS, bounded IPv4 TCP/UDP, a kernel poll reactor,
streaming HTTP/1.1 and experimental pure-Neo TLS with RSA/P-256 authentication.
Optional application protocols live in a separate package workspace.
The Python reference compiler's
[prepared-library inlining budgets](docs/prepared-library-inlining.md) kept
small-helper optimization across large callers and cache boundaries; the
native library cache keeps no hints: a program built against a prepared
object lowers the short pure functions of that object that it calls a second
time, as bodies LLVM expands in place and then drops, so `int_text` or a
string helper costs what it does when the library is built with the program.
Escaped
JSON strings decode into an exact-sized output buffer with plain-run copies.

[Cooperative byte-result tasks and HTTP rendering](docs/async-rendering.md) preserve native
call stacks across socket waits, including shared PostgreSQL clients, and provide
streaming backpressure, cancellation and shutdown draining. CPU work must yield;
regular disk transfers remain synchronous.
Full WebRTC/Opus support and an OS-enforced capability sandbox remain unfinished. The
allocator and syscall/pointer boundary are trusted code rather than fully
proved memory-safe implementations.

## License

Neo is licensed under either of

- Apache License, Version 2.0 ([LICENSE-APACHE](LICENSE-APACHE))
- MIT license ([LICENSE-MIT](LICENSE-MIT))

at your option. Unless you explicitly state otherwise, any contribution
intentionally submitted for inclusion in Neo, as defined in the Apache-2.0
license, shall be dual licensed as above, without any additional terms or
conditions.
