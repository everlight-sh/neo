# Neo 0.1 development contract

This document defines the implemented language and library surface, including its
limits. This is the first public release, `0.1.0`, rather than a stability or
security certification. Application and database examples are separate clients
of this language and are outside this change.

## Build and execution boundary

Neo's compiler is native; Clang/LLVM and a linker generate machine code.
The build audit also requires `nm`; Linux dependency checks use `readelf`.
They are build tools. Linux ARM64 and x86-64 executables contain Neo code and
direct kernel interfaces, with no CRT, ELF interpreter, imported functions or
shared-library dependencies. Runtime memory allocation, memory copying, process
scheduling, HTTP, DNS and cryptography are Neo source. Some compiler primitives
emit target instructions, including syscalls, atomic operations and vector work.

ARM64 macOS loads libSystem. Eligible allocation-free numeric regions
use `dispatch_apply_f` with at most `NEO_THREADS` concurrent callbacks.
A value of one runs the work inline. Other regions stay serial on Darwin.
Stack traces use `dladdr` to resolve Mach-O symbols. Neo requires an operating-system kernel; CPU and kernel ABI portability
must be implemented and tested per target. Build self-hosting is separate work.

Configuration and application input remain data: DNS may read `resolv.conf`, and
TLS receives explicit trust-anchor certificates. Neither loads executable code
or delegates protocol work to another process or library.

## Types, alternatives and errors

Primitive values are `i64`, `i32`, `u8`, `u16`, `u32`, `u64`, `f64`, `bool` and
`unit` (the unsigned types are described under "Additions (2026-12-08)"). Arrays use
`Arr T n`; `_` is an existential length. Records have finite value layouts,
including owned arrays, unit payloads, empty records and nested records.
Recursive value types are rejected.

Record and function type parameters are specialized at compile time. Calls may
infer value-type shapes or use `name::<T,...>(...)`. Record constructors use
`Name::<T,...> { ... }`. Array lengths inferred through a type parameter become
existential; a caller's local size variable cannot escape into a record layout.
Declared array size binders and refinements retain their separate checks.

```neo
import "std:option"
type Box<T> = { value:T }
fn identity<T>(value:T) -> T = value
fn main() -> i64
  = let box=Box::<i64> { value=identity(42) } in
    match Some(box.value) { None => 0, Some(value) => value }
```

```text
42
```

`enum Choice<T> { Empty, Value(T) }` defines tagged alternatives. `match`
requires complete coverage, or a final `_` arm; duplicate, unknown, unreachable
and incorrectly bound alternatives are errors. Alternative storage is private.
A value holds a tag and storage that its alternatives share: payloads of the
same type use the same storage whichever alternative holds them (see "Compact
enums" under "More additions (2026-12-08)").

`std:option` supplies `Option<T>`, `Some`, `None`, `option_is_some`, `option_or`.
`std:result` supplies `Result<T,E>`, `Ok`, `Err`, `result_is_ok`, `result_or`.
Existing `BytesResult`, `IntResult` and optional-value records remain available.

Error propagation is a scoped continuation bind:

```neo
import "std:result"
fn positive(value:i64) -> Result<i64,Arr u8 _>
  = if value>0 then Ok::<i64,Arr u8 _>(value) else Err::<i64,Arr u8 _>("negative")
fn convert(value:i64) -> Result<Arr u8 _,Arr u8 _>
  = let number=positive(value)? in
    check number>0 in Ok::<Arr u8 _,Arr u8 _>("done")
fn main() -> i64
  = match convert(-1) { Ok(text) => 0, Err(text) => len(text) }
```

```text
8
```

`?` is supported on the value of `let name = result()? in continuation`.
The continuation returns a compatible Result error type and may change the
success type. Written anywhere else in an expression, `?` is turned into that
form by the compiler (see "Additions (2026-12-08)"). It lowers to ordinary branches; it is not an exception, an
unrestricted return expression, or an unwinder. Generic bodies are checked when
specialized; unused generic declarations do not establish universal trait bounds.
Interfaces give bounds for type parameters (see "Interfaces" under "More
additions (2026-12-08)"). Local functions can capture values through `std:callback`. Generic external/exported ABIs are rejected. Typed function values,
explicit capture records and typed resource references are described below.

## Values, effects and resources

Ordinary arrays and records have value semantics. Live aliases retain their
contents; the compiler borrows reads and moves unique buffers where safe.
`move` on a value-record parameter permits ownership transfer for mutation;
using an ordinary value again still requires a copy rather than a dangling alias.
Read-only length/index/field operations do not copy entire owned containers.
Disjoint final managed-field projections can transfer separately from an owned
record. The compiler clears each transferred field in the remaining owner;
later projection or whole-record uses keep the required buffers alive by copying.
Borrowed records cannot transfer their fields.

Effects are `fs`, `net`, `time`, `env`, `process` and `unsafe`. Explicit capability
lists are checked transitively. Raw pointers, syscalls and atomics require the
systems boundary; refinements and parallel comprehensions cannot perform effects.
Unrestricted `effect fn` remains compatible. This is not an OS permission sandbox.

`resource type File = { ... } drop destructor` defines an affine resource.
Its representation is private outside the defining module. Only that module can
construct owners. Resources must be bound with `using`; they cannot be copied
into arrays/records/enums, escape a scope, or be moved from an outer repeating
region. Parameters borrow by default; `move` transfers ownership and inserts a
callee scope. Use after a possible move, including a move in one branch, is an
error. Destructors borrow one resource in an effect function and return unit.
Cleanup runs exactly once for each owner, including conditional transfers, nested
using scopes and explicit destructor calls.

```neo
import "std:file"
effect(fs) fn main() -> unit
  = using file=open_file("/dev/null",0) in
    let status=file_status(file) in check status.ok in
    let result=read_file(file,32) in check result.ok in
    let output=print_out(concat("read ",int_text(len(result.value))," bytes\n")) in noop()
```

```text
read 0 bytes
```

Cleanup runs after normal results, branches and scoped Result error binds.
A fatal trap or `process_exit` terminates the process; it does not run user
destructors. The kernel releases process-owned descriptors and mappings. Peers
must use deadlines to detect crashed processes. Resource types are nongeneric. An enum alternative may hold one, so an open
can be a `Result<File,Error>` (see "Resources in results" under "More additions
(2026-12-08)"); `open_file` and the socket opens also still produce an owner
with a status operation, including failed-open owners that are safe to drop.

The standard library uses a 4,096-slot generational handle table. Stale tokens
cannot close a reused descriptor. Ordinary files, sockets and TLS contexts are
process-bound; forked children close inherited process-bound handles. Cancellation
and channel mappings are explicitly shared across fork. Table memory itself is
private and copied on write. Raw integer-fd APIs remain the explicit lower layer.

`process_fork` is a legacy low-level API with unsafe heap semantics. Its
`process` capability does not guarantee memory isolation. The current allocator uses
shared mappings for compiler worker outputs; raw fork does not provide isolation
for preexisting ordinary heap values. Do not mutate or release inherited ordinary
heap allocations in independently running raw-fork branches. The bounded channel
and cancellation APIs use explicit shared storage; compiler workers borrow inputs,
publish controlled outputs and join before returning. General isolated process
spawning remains future work.

## Collections and arithmetic

`std:vec` provides `Vec<T>`, empty/length/capacity/get/push/set/pop/clear. Slots
store initialized Option values and grow geometrically. `pop` discards the final
value and returns the updated vector. Aliases preserve ordinary value semantics.

`std:hashmap` provides `HashMap<K,V>`, empty/random/length/capacity/get/put/delete.
Keys are i64/i32/u8/bool or byte arrays; values may be owned finite value types.
Byte keys are hashed with SipHash-2-4 and integers with two folded 128-bit
products, both keyed by the map's seeds; bounded linear probing over a power of
two of slots, tombstones and occupancy-triggered rehashing replace linear
association lookup. Explicit seeds support reproducibility;
`hashmap_random::<K,V>()` obtains independent kernel seed words and returns a
typed Result. Fixed seeds, including compatibility `map_empty`, do not establish
resistance to chosen-input hash flooding. `std:collections` preserves the
integer-vector and string-map call APIs, using geometric append and a compact
byte map. Its former public StringMap representation has changed.
`vector_sort` sorts up to 20 integers with a network of exchanges between
registers, one per count, and up to 128 (64 with AVX2 only) with a network
of vector steps where the processor has AVX-512 or AVX2, found out when the
program runs; the compiler emits both (the builtin `sort_small`). Fewer than
32 on other processors have their first 20 sorted that way and the rest put
in by insertion, and longer vectors are sorted by
a radix sort on their leading bits only. One pass finds the bits in which the
values differ at all; two counting passes put the values in order by the top
10 to 22 of those bits (5, 6, 8 or 11 bits a pass, by how many values there
are), which tells nearly all values apart; a last pass sorts each stretch of
values those bits left together, by insertion when it is short and by the
same steps on its lower bits when it is long. More than 1,048,576 values are
first split by their top 11 differing bits into 2,048 stretches. The time is
linear in the number of values for any input. The radix sort uses
one second buffer: the values and two tables of at most 2,048 counts (above
1,048,576 values, the values and 2,048 counts).

`std:bytesmap` provides `BytesMap`, empty/random/length/capacity/get/put/delete,
with_capacity, storage_bytes and explicit compact operations. It is specialized for byte keys
and values; arbitrary generic values continue to use `HashMap<K,V>`. Each bucket
has two adjacent 64-bit words packing four signed 32-bit arena offsets, plus a
one-byte control plane (17 bytes per capacity slot). Full keyed SipHash-2-4
selects the bucket; seven fingerprint bits filter candidate comparisons, which
still compare complete keys. Empty and tombstone control values are distinct.
The map owns one byte arena. Rehashing recomputes hashes over ranges without
copying keys; lookup returns an independent owned byte array. Empty/binary keys
and ordinary alias semantics
are preserved. Equal/smaller replacements reuse their old value range; growing
replacements and deletion record discarded bytes. A later insertion compacts
when discarded bytes exceed both 64 KiB and half the arena. Explicit compaction
can reclaim them sooner. `storage_bytes` reports logical arena length, excluding
the table, capacity slack and allocator caches. The checked arena limit is
2,147,483,647 bytes per map;
exceeding it traps rather than truncating offsets. `map_empty` retains its prior
deterministic seeds; `bytesmap_random` is available for untrusted keys.

Released blocks larger than 1 MiB and at most 8 MiB share one reusable buffer.
A matching allocation reuses it; a mismatched large allocation or another
eligible release evicts the previous buffer. Blocks larger than 8 MiB are
unmapped on release, preventing obsolete map-table generations from remaining
resident. The representative 1M-element stencil buffer remains reusable; larger
repeated-buffer workloads may pay additional mapping costs. This caps only the
large-buffer cache, not total RSS: smaller size-class free lists and worker
stacks remain reusable. The cache is private per process and resets in forked
children. This changes retention, not value lifetimes or dependencies.

Pure internal calls returning no managed values may borrow array arguments
without blocking a later final ownership transfer. Array-returning, effectful,
external and explicit move parameters retain conservative ownership handling.

Internal functions can opt into `borrow` for managed array or record parameters,
including effectful functions: `effect(fs,unsafe) fn fd(borrow db:Database) -> i64`.
The caller retains ownership throughout the call; inspecting a borrowed record
does not deep-copy its arrays. Returning a borrowed managed value produces an
owned copy. Overlapping arguments retain value isolation (for example borrowing
an array while passing a modified copy in another argument). `borrow` is a
contextual parameter modifier, cannot combine with `move`, and is not an external
ABI or function-reference ownership contract. Use `move` for consumed builder
state and `borrow` for inspection. These are compile-time ownership rules and add
no runtime or shared-library dependency.
Small nonrecursive pure helpers are inlined before LLVM's cost model, exposing
checked bounds and lifetimes for optimization; `NEO_INLINE=0` disables this
alongside the existing literal/concat inlining. Ordinary overflow checks remain.
Decimal integer formatting is linear in digit count. Integer parsing uses
explicit wrapping arithmetic only after its existing digit/overflow guards.
`bytes_le16/32/64` provide checked little-endian loads from byte arrays without
raw pointers or imported memory routines.

A finite nonzero `f64` returned by main is printed with 17 significant
digits in scientific notation, rounded to nearest with ties to even.
Zero retains its sign. The spelling of nonfinite results is `nan`, `inf`
or `-inf`.

Safe i64 arithmetic traps on overflow. Division truncates toward zero; remainder
has the dividend's sign. Explicit wrapping operations preserve modulo-2^64 bits.
An integer `sum` traps when its total does not fit in an i64, not when a
partial total overflows on the way: the terms may be added in any order, and by
several threads. The fields of a `sum` of records are added one term after the
other, and there a partial total that does not fit traps. Arithmetic at the top of a comprehension or sum
body (`+`, `-`, `*`, and `/` or `%` by a literal, over variables, literals and
elements read at simple indexes) is checked once, after the loop: the program
still traps, before the array or total can be used, but later than the
overflowing element. An `if` between two short integer expressions evaluates
both and traps only for the one it chooses; so does a loop state whose next
value is an `if` on the state itself (`if x % 2 == 0 then x / 2 else 3 * x +
1`), which is then a conditional move and not a branch.

A `let` or `check` at the top of a comprehension or sum body that is linear
in the index (sums, differences and products with at most one factor that
depends on the index, compared with `<`, `<=`, `>` or `>=`) is decided by the
first and the last index, before the loop: what holds for both holds for
every index between them. The loop then runs without those checks, so a body
such as `let at = k * width + j in check at >= 0 && at < m in a[at]` is one
LLVM can vectorise. A range that fails such a check, or overflows in such a
`let`, traps before its first element is computed; an empty range never
traps.

A `sum` whose term, or a comprehension whose element, is a loop of its own
over numbers (written out, or a call to a pure function whose body is one
loop) computes eight terms at a time: the eight loops advance together, each
for as many turns as it needs, and each computes exactly what it would alone.
A term whose integer arithmetic overflows traps after the group has finished.
In a parallel `sum` or comprehension on x86-64 the groups are of sixteen on
processors with AVX-512, chosen when the program runs. Loops whose states are
all integers run in groups only there: on other x86-64 processors they run
one by one, which is quicker for them.

A loop that keeps the greatest or the least of a term over a counter,
`loop (i = lo, best = b) while i < hi next (i + 1, let s = term in if s >
best then s else best)`, in either order of its two states and of the
comparison, is computed like a comprehension of its terms when the term is a
loop over numbers and does not read `best`: 65,536 terms at a time, in
groups and on the workers a comprehension would use. Its result is the
loop's, and a term that traps still traps.

A loop that edits an array state on every turn (`set`, `byte_copy`,
`byte_write_le`) decides once, before its first turn, whether the array is
shared: a shared one is copied there, and the loop edits the copy in place
with no further test. A loop that runs no turn copies nothing.

A pure function over numbers that ends, on some path, with `e + f(args)`
calling itself (`fib(n - 1) + fib(n - 2)`) adds `e` to a running total and
starts again with `args` instead of making that call. It returns what the
recursion would, and traps when that result does not fit in an i64, not when
a partial result on the way does. When the function is short, the calls to
itself that remain (`fib(n - 1)`) are written out in place several levels
deep (eight levels for one such call, three for two, two for three), so one
real call does the work of that many.
Text is built in place. A `concat` computes the size of its whole result,
makes room once, and writes each part straight into it:
- `int_text(n)` among the parts is stored as its digits and has no array of
  its own. So has any function that ends in the first bytes of a word,
  `byte_slice(byte_write_le("00000000", 0, packed, 8), 0, length)`: as a part
  of a concat it hands those bytes back in a register.
- A function that ends in a `concat`, or in a call of such a function, is
  handed the text so far and puts its own text after it. So is a loop that
  only ever puts text after one of its states and yields that state, as
  `loop (out = "", i = 0) while i < n next (concat(out, row(i)), i + 1) yield
  out` does: `concat(head, rows(n), tail)` builds no row and no list of rows
  of its own.
- `html_escape(text)` among the parts is escaped as it is written into the
  result, in one pass over the text. A buffer that is being filled takes it
  as soon as it has room for six times the text, the most escaping can make
  of it; the escaped length is counted first only when it has not, and for a
  result that gets a buffer of its own, which then has exactly its size.
  `html_escape(concat(a, b))` is written as the escaped `a` and the escaped
  `b`.
- `html_escape` of text that is known at build time is that text, escaped
  at build time: a literal, an `if` between literals, or a call of a function
  that can only return literals (a label for each kind of thing, say), which
  gets a copy that returns them escaped. Nothing is escaped for such text
  when the program runs, as a part of a concat or anywhere else.
- In a function without effects, a `let` that names a `concat` and is read
  once by the concat its body ends in (as a part, or as the only argument of
  a part) is not built: its parts are read where the name is.

The text is the one the parts give one by one. Only a `let` of the last kind
runs at another moment, where it is read, so which of two traps comes first
can differ. A concat that stores a number or escaped text this way asks for
eight bytes more than its text, as it writes them a whole word at a time.
`NEO_FUSE=0` at build time builds every part on its own, as before. A
prepared library object (`--library-cache`) holds these forms of its
functions too, so a program built against one builds its text the same way.

Bitwise operations, logical shifts and arithmetic right shift operate on exact
64-bit patterns; shift counts are masked modulo 64. Casts to u8/i32 keep low bits.
Array bounds/division/refinement obligations must be proven or guarded by `check`.
`--allow-unproven` is an explicit unsafe experiment flag, not the release default.

`NEO_ALLOC_STATS=1` enables `std:debug` cumulative allocation requests and
requested-byte traffic. These are not live memory or RSS; counters are absent
from the default allocation path after optimization. Complexity tests enforce
geometric append, one sorting buffer and linear map allocation traffic.

## Processes, channels and time

Parallel pure computations keep the existing joined kernel-worker model. They
do not create a general thread runtime. Owned-element computations remain
sequential where child allocations cannot safely become parent pointers.
On Linux, the compiler also certifies allocation-free scalar/record computations,
including borrowed-array reads and nested scalar/record reductions, for joined
shared-address workers. Managed projections/construction, owned parameters,
array mutation, effects, recursion and unknown calls are rejected by that
certificate and retain the private worker path. Cheap certified bodies use a
work estimate to avoid worker startup for small ranges. Kernel worker-creation
failure runs the affected work sequentially before returning.

`std:channel` is a bounded single-producer/single-consumer queue across fork.
Capacity is 1..1,024 messages, each 0..4,096 bytes. A producer and consumer process
are claimed atomically; second processes receive an error. Acquire/release
publication makes complete messages visible in order. Try operations return
full/empty; blocking operations accept a monotonic deadline and Cancellation.
Linux uses futex wait/wake and macOS uses shared ulocks. Channel waits
recheck cancellation at intervals of at most 1 ms, subject to OS scheduling.
Sender close drains queued messages before EOF. Crash detection relies on
deadlines. A channel has one sender and one receiver. For many senders use
`std:mailbox` (see "Mailbox"). Channels
copy message bytes instead of exposing arbitrary heap values to peers. Raw fork
still has the inherited shared-mapping limitation described above.

`std:time` distinguishes Unix wall timestamps from monotonic durations/deadlines.
Linux uses CLOCK_MONOTONIC; Apple Silicon uses its architectural timebase and
frequency. Socket/channel deadlines do not depend on wall-clock corrections.
`std:random` uses kernel getrandom/getentropy, including from an empty root.

## DNS, HTTP and experimental TLS

`std:dns` resolves IPv4 and IPv6 addresses (`dns_lookup`, `dns_lookup6`,
`dns_lookup_any`), validates response IDs/questions and compressed
names, follows bounded CNAME chains, and retries truncated UDP replies over TCP.
Resolver addresses of either family may be supplied explicitly or read from
`resolv.conf`. An unanswered query is sent again after 1 s and 2 s, to the next of up
to three name servers; `dns_cache` keeps answers for their time to live. DNSSEC and
search-domain policy are not implemented.

`std:socket` supplies scoped nonblocking TCP owners for IPv4 and IPv6
(`tcp_connect`, `tcp_connect_address`, `tcp_listen`; the `_ipv4` names take
IPv4 only). `std:http_client`
supports GET, HEAD, POST, PUT, PATCH, DELETE and OPTIONS; it handles Content-Length,
chunked and EOF framing, interim responses and bounded trailers. Streaming yields
chunks before the peer closes, with a 32 KiB working buffer and configurable body
limit up to 1 GiB. Header/trailer limits are 16 KiB; chunk/trailer lines are
bounded. Ambiguous framing, malformed fields and truncation are errors. The
compatibility POST API stays available. HTTP/1.1 response headers and explicit
keep-alive framing are available; the optional sibling `axon-libs/http-client`
package adds bounded pool bookkeeping. HTTP/2 is available over TLS through
`std:https_client` (below). `std:http_fetch` follows redirects and decodes
gzip and deflate bodies (see "Additions (2026-12-08)").
The server retains kernel workers and response batching.

`std:tls` is an experimental TLS 1.3 client library outside the compiler core.
It implements X25519, ChaCha20-Poly1305, SHA-256/HMAC/HKDF, RSA-PSS-SHA256
or P-256 ECDSA CertificateVerify and SHA-256 certificate-chain verification
with RSA or P-256 keys, including mixed issuer chains. Trust anchors
are explicit Certificate values. Checks include certificate signatures, validity,
DNS/IP SAN, restricted wildcards, CA/path limits, key usage, EKU and unsupported
critical extensions. TLS read/write sequences are private, bound to one Socket,
limited per key and updated by authenticated KeyUpdate. Records and handshake
messages are bounded. Corrupt authentication releases no plaintext. Authenticated
close-notify is distinct from transport truncation; use `tls_close` for graceful
shutdown. Context cleanup clears active key storage; the process keeps up to
four cleared contexts for later connections and releases the rest.
TLS 1.3 sessions resume with PSK tickets (psk_dhe_ke only): `tls_take_ticket`
returns the newest NewSessionTicket with its PSK, bound to the host name and
suite, and `tls_connect_resume` offers it once, within its lifetime, with a
binder; a server that declines it gets a full handshake. `tls_resumed` reports
whether the certificate exchange was skipped. `tls_read_into` reads application
data into caller memory instead of a new array; over TLS 1.3 with AES-128-GCM
and the CPU's AES instructions, a record whose plaintext fits is opened straight
into it. More application data than the room given fails the session, and after
an error that memory may hold unauthenticated bytes.

`tls_system_roots()` reads the system's certificate bundle and keeps the
certificates this library can use as trust anchors; others are left out.
`tls_system_roots_report()` gives the same certificates with the account:
`path` (the file read), `found` (the blocks in it) and `skipped`, one entry
for each block left out with its `index` in the bundle, its `subject` and
the `reason` (a negative serial number, a key that is not an accepted RSA,
P-256 or P-384 key, an extension the parser refuses, and so on).
`tls_pem_report(text)` does the same for PEM text, and `x509_problem(der)`
gives the reason for one certificate. On a current macOS bundle 120 of 128
load and on the Ubuntu test machine 143 of 148; the ones left out are old
roots whose key or serial number the parser refuses and roots with an
extension it does not accept.

This is a deliberately limited, unaudited implementation: a TLS 1.2 client
(ECDHE with AES-128-GCM or ChaCha20-Poly1305) exists beside TLS 1.3, but no
client certificates, 0-RTT, AIA fetching,
OCSP/CRL revocation or general PKIX path construction. Ordered RSA chains with
SHA-256 signatures and exponent 65537 are supported at 2,048..4,096 bits. Unknown
critical extensions fail closed. The implementation and its secret-dependent
machine-code behavior have not received an independent cryptographic audit;
passing interoperability/vector tests is not a production security guarantee.
Source algorithms follow [RFC 8439](https://www.rfc-editor.org/rfc/rfc8439),
[RFC 7748](https://www.rfc-editor.org/rfc/rfc7748), and
[RFC 8446](https://www.rfc-editor.org/rfc/rfc8446).

## Modules, packages and tools

Imports are lexical. `import "a.neo" as a` exposes `a::function` and `a::Type`.
Declarations are public by default for compatibility; `private` hides them.
Unaliased imports keep transitive re-exports. Ambiguity, cycles and duplicate
aliases are errors. Canonical user names include package name/version/module
path; module identity is stable under project relocation. Standard/runtime ABI
names remain stable. Do not rely on generated specialization identifiers.

Local packages declare an exact `package.version` and dependencies such as
`math = { path = "../math", version = "1.2.3" }`. `import "pkg:math"` reads its
entry (default `src/lib.neo`); `pkg:math/sub` reads `src/sub.neo`. `neo pkg lock`
writes exact versions, source hashes and dependency edges. Verification rejects
changed dependency sources; editing root-package source does not require a lock
update. `neo pkg vendor` copies locked sources into `.neo/vendor`; later builds
need neither the original directories nor network access. Packages execute no
install/build scripts.

A dependency can also be a git repository at a tag:
`math = { git = "https://example.org/math.git", tag = "v1.2.3", version = "1.2.3" }`.
`neo pkg fetch` clones each one that is missing (with the `git` on `PATH`, one
commit deep) into `.neo/git/<alias>-<tag>` beside the manifest that asks for
it, and the same for what those packages depend on. From there it is a local
dependency: `neo pkg lock` records its source hash, so a tag that is moved
later is refused like any other changed source.

### Registry snapshots

A registry is a directory or a tagged Git repository containing packages.
For example, the following dependencies share one repository checkout.

```toml
[dependencies]
audio = { registry = "https://github.com/everlight-sh/neo-libs.git", tag = "v0.4.0", version = "^0.1.0" }
rpc = { registry = "https://github.com/everlight-sh/neo-libs.git", tag = "v0.4.0", package = "mcp", version = "~0.1.0" }
```

Use `import "pkg:rpc" as rpc` for the second dependency. The alias defaults
to the directory name when `package` is omitted. For a local directory use
`registry = "../catalog"` and omit the tag. A catalog contains either
`math/neo.toml` or a directory per stable version such as `math/1.2.3/neo.toml`.
The package version must agree with the version directory.

Path, Git and registry dependencies accept exact versions, including exact
prereleases, or a stable three-component range. `~1.2.3` permits newer patches
in 1.2. `^1.2.3` permits compatible versions below 2.0.0, `^0.2.3` below
0.3.0 and `^0.0.3` only 0.0.3. Each range includes its lower bound.
Each edge selects its highest matching stable version independently. Multiple
versions can coexist. There is no global backtracking or hosted index.

Run `neo pkg fetch` to populate missing Git snapshots, then `neo pkg lock`
to record exact paths and source hashes. Commit the lock. Builds and
`neo pkg verify` use the locked selection offline, even if a newer matching
version appears. Rerun lock to update. Fetch and review a new tag explicitly
to upgrade a remote snapshot. Tags name snapshots and do not authenticate
the publisher. Vendor before removing the source directories.

### Tooling

`neo lsp` speaks stdio LSP with full-document UTF-16 synchronization, checking of
unsaved buffers, completion, hover, definitions, symbols and formatting. Configure
an editor's generic LSP client to run that command. `neo check --library file.neo`
checks a module without main. Select `--diagnostic-format json` for structured
errors or `--diagnostic-format human` for source locations. `neo fmt`
normalizes token spacing while preserving deliberate line breaks, comments and
literal contents; it verifies lexical equivalence and is idempotent.

`neo version` reports the development version. `neo release -o bundle.tar.gz`
creates a deterministic compiler-source/tool bundle with a SHA-256 manifest,
fixed ownership/timestamps and no application examples. SOURCE_DATE_EPOCH may
set its timestamp. The native bundle builds programs with Clang and a linker, which
`install.sh` adds where a machine has none.

## Compatibility and evidence

Development releases may change syntax, generated layouts and standard-library
internals. Source-level breaking changes must be called out, with tests and a
migration note; no binary ABI stability is promised. Exact package versions and
content hashes make dependency changes reviewable. Future stable minor releases
must preserve documented source APIs; breaking them requires a major version.

Run `neo test` for unit, documentation, native language, allocation-complexity,
network, cryptographic-vector, TLS and existing application regressions. OpenSSL,
Rust, Go and Bun are independent test/benchmark tools, not Neo runtime services.
Linux CI includes native ARM64 and x86-64 jobs, import/ELF audits, empty-root tests
and reproducible source bundles. A configured CI job is not evidence it ran;
local native and emulated results must be identified separately in reports.

Benchmarks retain outputs, warmups, shuffled trial order, CPU budgets, compiler
versions, source/binary hashes, raw times and footprint measurements. Allocation
profiles are separate instrumented builds. A win in one workload does not prove
universal language superiority; test safety and semantics before performance.


## Agent-core additions (2026-10-25)

`Fn(T,...)->R` is a pure function value. `Effect<fs,net>(T,...)->R` carries
explicit capabilities, checked again at every indirect call and through helper
functions. Capability order is immaterial. `function(named_function)` takes an
internal named function with no owned parameters or refinements. Effect targets
must declare their capabilities. Dependent or fixed array-length obligations
cannot be erased into function values: callback arrays use independent `_`
lengths. External/exported/variadic targets are rejected.

```neo
import "std:callback"
fn add(capture:i64,value:i64) -> i64 = capture+value
fn main() -> i64
  = let callback=closure::<i64,i64,i64>(function(add),35) in
    closure_apply(callback,7)
```

```text
42
```

`std:callback` supplies `Closure<C,A,R>` with an explicit capture value.
Captures can own arrays and records. Callback values can live in vectors,
queues, maps and records. A function can be written where it is used
(`fn(x:i64) -> i64 = x+1`, see "Additions (2026-12-08)"); when it uses a
value of the function around it, it is a closure over that value (see
"Functions that use outer values"). Values of different types that
implement one interface share a type through `dyn` (see "Interface values").

`std:arena` adds an affine `Arena` owner and copyable `Ref<Resource>` handles.
`adopt(owner,arena)` consumes a named resource owner. The arena retains its
payload and compiler-generated finalizer until explicit `ref_release(ref)` or
arena cleanup. Freed slots are reusable; each occupant has a fresh generation.
An old handle cannot access or close a replacement. `ref_live(ref)` checks
liveness. `borrow_ref(ref)` is allowed only as an immediate borrowed call
argument; it cannot be stored, returned, moved or escape as an owner. A stale
borrow traps. Checked handles can be stored in agent state and used in recursive
resource graphs, while recursive by-value layouts remain invalid (a type may
hold an array or a `Box` of itself: see "Types that hold themselves").

Arena capacity is 1..65536 live resources; generation exhaustion and adoption
into a full or closed arena trap. Finalizer effects must fit fs/net/process.
Arena references are process-bound. Cleanup runs over occupied slots in
reverse slot order. Managed metadata is retained during a borrow. These are
single-process resource identities, not a garbage collector, synchronized
shared mutable heap or thread-safe reference counting.

`std:queue` supplies a bounded generic FIFO. Rejected pushes retain the queue;
popped slots release their managed contents. `std:task` supplies bounded task
admission and cooperative explicit-state callbacks. A normal tick visits each admitted
task once. `tasks_tick_budget(tasks,cancelled,now,budget)` rotates up to
`budget` slots behind the rest of the queue. The scheduler still scans the
queue to find the next wake time. Completed tasks are removed and timers gate execution. Cancellation
stops admission and wakes all tasks for cleanup. A shutdown deadline bounds the
scheduler's outer loop and reports unfinished tasks. Callback code must return:
there is no preemption, stackful task, M:N scheduler or compiler-generated async
state machine. Blocking I/O must not run in a step. `std:reactor` waits on up to
4096 socket/process/listener/datagram interests together using kernel poll.
Interests are non-owning generational tokens; stale descriptor reuse is rejected.

`std:async_file` provides bounded regular file jobs via a child process and a
shared mapping per transfer. Use `using` with `async_file_read(path,limit)` or
`async_file_write(path,bytes)` for up to 16 MiB. `async_file_poll(job)` returns
0 while pending and 1 on success. `async_file_result(job)` gives error 11
while pending and the transferred bytes after success. Drop joins the worker
and can block. Writes truncate the target. Limit concurrent jobs and avoid
submitting one per small read.

`socket_try_read`/`socket_try_write` report EAGAIN without blocking.
`std:socket_cancel` offers socket reads/writes with monotonic deadlines and
cancellation, using readiness waits of at most 10 ms. Kernel scheduling and user
callbacks can add latency. Cancellation-aware connect, DNS (including TCP
fallback), TLS handshake and TLS reads/writes propagate the same token. CPU
cryptography itself is not preempted by cancellation.

`std:process` launches an absolute executable with explicit argument and
environment arrays, no shell or PATH lookup. It owns separate full-duplex
stdin/stdout and stderr streams, nonblocking reads/writes, polling exit status
and INT/TERM/KILL signals (`process_signal` takes 2, 15 or 9). Scope cleanup
kills and reaps a live child. An exec
failure becomes exit 127. Launch vectors and strings use private mappings so
parent cleanup cannot invalidate the child's arguments; Neo-opened files and
sockets are close-on-exec. Argument/environment limits are 1024 entries each,
64 KiB per entry and 1 MiB total each. `process_close_input` idempotently
half-closes stdin while preserving stdout/stderr. `process_start_inherit` starts
a child that shares this process's stdin, stdout and stderr instead, so its
output reaches the terminal (or pipe, or file) directly; its stream functions
then report EBADF. A child starts with SIGINT and SIGTERM unblocked even while
a signal monitor (`std:signals`, the HTTP server's graceful shutdown) keeps
them blocked here; the rest of the signal mask is inherited.
`process_executable_path` returns the running executable's
absolute path (`/proc/self/exe` on Linux, so `/proc` must be mounted; the
kernel's process path on macOS). Process groups, working-directory options and
a high-level communicate API remain absent.

`cli_arg(i)`, `cli_count()` and `cli_args()` read the command line, argv[0]
first. `env_get(name)` reads one variable and `env_list()` returns every
`NAME=value` entry, to pass on to `process_start`.

`std:fs` adds remove, mkdir (0700; `fs_mkdir_mode(path, mode)` takes permission bits
from 0 to 0o7777, less the umask), rename, `fs_symlink`, `fs_readlink`, `fs_cwd` and
`fs_atomic_replace`. `fs_list(path)` returns a directory's entries (name and
kind, without "." and "..", in no particular order; links are not followed).
`fs_stat(path, follow)` returns kind, size, permission bits (`mode`) and the
modification time in nanoseconds (`mtime_ns`). Kinds are
`fs_kind_directory()`, `fs_kind_file()`, `fs_kind_symlink()` or another number
for devices, pipes and sockets. `fs_realpath(path)` resolves ".", ".." and
every symbolic link against the working directory, without needing `/proc`;
the path must exist. Replacement uses an
exclusive 0600 temporary file beside the destination, complete write, file sync,
rename and parent-directory sync. If the directory sync fails after rename,
the caller receives an error with an uncertain durability outcome. It does not
provide a path sandbox, cross-file transaction or protection against changing
parent symlinks. Fatal traps do not run user destructors.

JSON now has typed scalar/array/object constructors, serialization, bool/float
accessors and ordered object keys (including duplicates). Values retain sealed
validation and depth limits. `std:numbers` provides finite binary64 conversion:
exact rational comparison and ties-to-even decimal parsing, and a 17-digit
round-trip formatter preserving signed zero. It rejects nonfinite numbers and
inputs longer than 4096 bytes. It is not a shortest-decimal or high-throughput
replacement for optimized numeric parsing. `float_bits` and `bits_float` are
pure bitcasts. `std:math` adds finite log/log1p/exp and nonnegative-base pow;
these routines are approximate, not a complete correctly-rounded math library.

`std:toml` has one function: `toml_parse(text) -> JsonResult` reads a whole
TOML 1.0 document. The result is a JSON object, so it is read with the
ordinary JSON accessors. Value mapping:

- Tables, inline tables and array-of-tables elements become objects, with keys
  in document order. Arrays become arrays.
- Integers (decimal, hex, octal or binary) become decimal JSON integers.
- Floats become JSON numbers without `+` or underscores.
- Dates and times become strings holding the exact TOML text, after validation.

Errors set `ok` to false, `error.code` to 1, `error.position` to the 1-based
line, and give a message such as `duplicate key "name"`. Rejected: integers
outside i64; inf, nan and floats beyond binary64; invalid UTF-8; control
characters; inputs over 16 MiB; nesting deeper than 100.

`std:deflate` decodes raw DEFLATE, zlib and gzip with an output limit, and
encodes all three:

- `deflate_raw(bytes, level)`, `zlib_encode(bytes, level)` and
  `gzip_encode(bytes, level)` return a `BytesResult`.
- Level 0 writes stored blocks. Levels 1-9 follow zlib's speed and size
  trade-offs, and sizes are within about 1% of gzip's.
- The output depends only on the input bytes and the level. The gzip header
  has MTIME 0, no file name and OS 255, so the same input always gives the
  same bytes (useful for build artifacts and ETags).
- A level outside 0-9, or input over 1 GiB, is error 22.
- Input and output are held whole in memory; there is no streaming encoder and
  no preset dictionary.

`std:base64` implements strict canonical padded Base64 and unpadded Base64url.
`std:url` implements percent encoding/decoding and form '+' handling.
`std:datetime` parses numeric-offset RFC3339 into UTC milliseconds and formats
years 0001..9999; extra fractional digits are truncated. It has no leap seconds;
`std:timezone` reads the system's zone database. `std:unicode` provides checked scalar iteration, Unicode
16.0 full default case folding, letter/number categories and Unicode White_Space
splitting, with tables compiled into the executable. `std:unicode_norm` gives the four
normalisation forms (see "Unicode normalisation" under "More additions
(2026-12-08)"). Locale case mapping and grapheme segmentation remain absent.

`HttpIO<C>` adds typed transport callbacks to the existing bounded HTTP/1.1
reader. `http_start_io` accepts validated custom headers, including provider
authorization, and rejects reserved framing/header injection. `std:https_client`
supplies cancellation-aware plain TCP and experimental TLS transports over
arena references, and `HttpClient`, a keep-alive client for one origin:
`http_send(arena,client,...)` returns the response and the client, whose
connection lives in the caller's arena and is reopened after any response
that does not leave it reusable. A GET, HEAD or OPTIONS request that finds a
reused connection closed is sent once more; other methods return the error.
`http_client_disconnect` closes the connection but keeps the newest TLS session
ticket, so the next connection resumes; `http_client_close` forgets it. Over TLS
the client offers h2 and http/1.1 with ALPN and, when the server picks h2, speaks
HTTP/2 (`std:http2`, which `HttpClient` uses one stream at a time on a kept-alive connection) with HPACK
(`std:hpack`: static and dynamic tables, Huffman coding), CONTINUATION, padding,
flow control in both directions, PING, RST_STREAM and GOAWAY; a request the
server refused or never processed is sent again. Plain connections stay
HTTP/1.1 (no h2c). Over HTTP/1.1 a Content-Length body is read into one buffer
of the announced size: from a plain socket with reads as large as it has queued,
over TLS with `tls_read_into`. `HttpExchange` carries the response's header fields and the
protocol used. `std:sse` incrementally frames SSE data/event/id/retry fields
across arbitrary chunks, supports BOM/CR/LF/CRLF, and bounds pending event data.
Feed it decoded HTTP body chunks; EOF does not dispatch an unterminated event.
The optional sibling `axon-libs/http-server` package adds an explicit chunked
streaming writer and SSE flush; `axon-libs/http-client` supplies bounded
origin-keyed pool bookkeeping. Server-side HTTP/2, h2c, server push and
proxies remain absent. TLS has cancellation-aware I/O and RSA/P-256 authentication,
but remains experimental without a security audit or general PKIX support.

These additions support bounded text-agent components and protocol prototypes.
They do not establish production parity with Go/Rust networking. The separate
`../axon-libs` source workspace now implements WebSocket clients, sequential
stdio MCP, a Responses text/tool profile, PCM/G.711, RTP, STUN and SRTP/SRTCP.
A full pure-Neo Opus audio codec, DTLS/ICE/TURN/SDP/SCTP/WebRTC stack, wider
provider adapters and complete agent behavior remain unfinished. Protocols stay
in libraries rather than becoming compiler syntax. See that workspace's explicit
readiness matrix for supported profiles and gaps.

## Additions (2026-12-08)

### Unsigned integers

`u32` is a storage type like `u16`: four bytes an element, `u32(x)` keeps the
low 32 bits of an `i64`, `i64(x)` widens, and comparisons are unsigned.
`u64` covers 0 to 18,446,744,073,709,551,615 and has arithmetic of its own
between two `u64` values: `+`, `-` and `*` trap on overflow, `/` and `%` trap
on a zero divisor, and comparisons are unsigned. `u64(x)` traps on a negative
`i64` and `i64(x)` on a value past the largest `i64`. `std:unsigned` adds
`u64_from_bits`, `u64_bits`, `u64_max`, `u64_text`, `u64_parse` and `u32_text`.
The prover does not reason about `u64` values; array indices stay `i64`.

```neo
import "std:io"
import "std:unsigned"
effect fn main() -> unit
  = let big=u64_max() in let half=big/u64(2) in
    let shown=print_out(f"{big} {half+u64(1)} {big>half}\n") in noop()
```

```text
18446744073709551615 9223372036854775808 true
```

### Functions written in place

`fn(x:i64) -> i64 = x+1` in an expression is a function of its own and stands
for `function(that function)`. `effect fn(...)` and `effect(fs,net) fn(...)`
write an effect function. One that uses only its parameters is a plain
function value, `Fn(...)->R`. One that uses a value of the function around
it is a closure (see "Functions that use outer values").

```neo
fn fold(borrow values:Arr i64 n,f:Fn(i64,i64)->i64,start:i64) -> i64
  = loop(i=0,total=start) while i<n next(i+1,check i>=0 in f(total,values[i])) yield total
fn main() -> i64 = fold(arr(i in 0..5) i+1,fn(total:i64,value:i64) -> i64 = total+value*value,0)
```

```text
55
```

### Format strings and `to_text`

`f"total {count} of {limit}"` is the text with each `{expression}` replaced by
`to_text` of its value; `{{` and `}}` stand for braces. `to_text(value)` gives
text as it is, integers in decimal, `true` or `false`, and floats as
`float_show` writes them: the fewest digits that read back as the same value,
without an exponent between 0.00001 and sixteen digits (`0.5`, `42`,
`1.5e300`, `nan`, `inf`). A `u64` needs `std:unsigned` imported, a float
`std:numbers`. Other values are an error. The `f` stands directly against the
quote. A string literal inside an expression is written with `\"`.

### `?` anywhere in an expression

`Ok(parse(a)? + parse(b)?)` is `let x=parse(a)? in let y=parse(b)? in Ok(x+y)`.
Each `?` is bound around the body it stands in: a function body, what follows
a `let`, a branch of an `if` or an arm of a `match`. That body must give a
Result, as with a `let` written by hand. What is evaluated before a `?` in the
same expression is evaluated before it, as written. `?` on the right of `&&`
or `||` and inside loops and comprehensions still needs its own `let`.

### Processes and tasks

`process_start_in(path,args,env,directory,options)` starts a child in a
directory, with `process_option_inherit()` (keep this process's standard
streams) and `process_option_group()` (a process group of its own, signalled
as a whole by `process_signal_group`). `process_find(name)` looks a program up
on `PATH`. `process_join(child)` waits until the child has ended and gives its status
(read a piped child's output first: one that fills its stream stays blocked).
`process_file_limit(raise)` reads the open-file limit, lifting it
to the most the system allows when `raise` is true; the HTTP server does that
by itself when it starts.

At most 2,048 tasks are live at once (256 before), with deadlines up to 24
hours, and 64 timers.

### Networks

`std:net` parses and writes IPv6 addresses (`net_ipv6`, `net_ipv6_text`,
`net_address`, `net_address_text`); TCP, UDP, DNS, TLS and both HTTP clients
accept IPv6 literals and AAAA answers.

`std:http_fetch` is the client to reach for first: `http_get(arena,url)` and
`http_fetch(arena,method,url,body,headers,roots,options)` take a whole URL
(`http://` or `https://`), follow up to `options.redirects` redirects (10 by
default; 303 and a redirected POST become GET, 307 and 308 keep the method;
`Authorization`, `Cookie` and `Proxy-Authorization` are dropped when the
origin changes), ask for gzip or deflate and decode it, and bound the time
(`options.timeout`, 30 s) and the body (`options.limit`, 16 MiB).
`http_url_parse` and `http_url_resolve` are available on their own.

Requests go through an HTTP proxy when the options name one: `options.proxy`
for `http://` URLs and `options.secure_proxy` for `https://` URLs, each as
`http://host:port` or `http://user:password@host:port` (Basic credentials,
sent to the proxy only). `options.no_proxy` lists hosts reached directly: names
(a name covers its subdomains), addresses, `*`, each optionally with `:port`.
`http_fetch_proxy_environment(options)` fills the three from `http_proxy`,
`https_proxy`, `all_proxy` and `no_proxy` (lower case first, then upper case),
as curl reads them. An `http://` URL is requested in absolute form; an
`https://` URL goes through a `CONNECT` tunnel with TLS to the origin inside,
so HTTP/2 and certificate checks are unchanged. The proxy itself is reached
without TLS; `https://` and SOCKS proxies are not supported. A refused tunnel
is error 111 and a proxy that wants credentials error 13 (for an `http://` URL
the 407 response is returned). The lower layer is
`http_client_proxy(client,host,port,authorization)` in `std:https_client`.

`std:dns` keeps answers for their time to live. `dns_resolve_any(host,deadline)`
returns the address with its time to live in seconds, the least of the records
that led to it. A `DnsCache` is a value: `dns_cache(capacity)` makes one and
`dns_cache_lookup_any(cache,host,deadline)` returns the address together with
the cache to use next. An answer is kept at least `least` and at most `most`
milliseconds (5 s and 1 hour by default), a name that does not exist for
`negative` milliseconds (5 s), and a failure such as a timeout not at all;
`dns_cache_forget(cache,host)` drops a name. An `HttpClient` keeps the address
its host resolved to in this way, so reconnecting within the time to live
sends no query (`http_client_lookups(client)` counts the queries), and asks
again after a connection to that address fails.

### Compression in pieces

`std:deflate` also works a piece at a time. `deflate_part(bytes,level)` gives
one piece as whole blocks ending on a byte boundary, readable as soon as it is
written, and `deflate_last()` ends the stream. `deflater(level)` with
`deflater_part(state,bytes)` does the same but remembers the last 32 KiB, so
small pieces of one stream compress far better. `gzip_writer`, `gzip_first`,
`gzip_part` and `gzip_last` do that for a gzip member. `inflater(limit)`
with `inflate_part(state,bytes)` reads a raw stream as it arrives and gives
everything that could be decoded so far; `inflate_done`, `inflate_error` and `inflate_rest` say how it ended.

### Regular expressions

`std:regex`: `regex_compile(pattern)` gives a `Regex` (`ok`, `error`,
`position`); `regex_find`, `regex_is_match`, `regex_captures` with
`regex_group`, `regex_find_all`, `regex_count` and `regex_replace_all` (`$0`
to `$9`, `$$`) use it. The syntax is the common core: literals, `.`, classes
(`[a-z]`, `[^...]`, `\d \w \s` and their negations), `* + ? {m,n}` and their
lazy forms, groups, alternation, `^ $ \b \B`, and the flags `(?i)`, `(?m)`,
`(?s)`. There are no backreferences and no lookaround, so matching takes time
linear in the text. Matching is by bytes; classes and `(?i)` cover ASCII.
A pattern compiles into two tables (at most 2,048 states each) that are read
once per byte; larger patterns run on the program alone, also in linear time.

### Logging and time zones

`std:log` writes one line per event, with one write: `log_info(logger,
message,fields)` and `log_debug`, `log_warn`, `log_error`. A `Logger` has a
least level, a file descriptor and a format: text (`time LEVEL message
key=value ...`) or JSON (`log_to(fd,level,json)`; `log_default()` is text on
standard error from info up). Fields are made with `log_text`, `log_int` and
`log_bool`. `log_format` gives the line without writing it.

`std:timezone` reads zones from `/usr/share/zoneinfo` (`tz_load("Europe/Paris")`),
from a POSIX TZ string (`tz_posix("EST5EDT,M3.2.0,M11.1.0")`) or for this
process (`tz_local()`: the `TZ` variable, else `/etc/localtime`, else UTC).
`tz_at(zone,seconds)` gives the offset, the abbreviation and whether daylight
saving time is on; `tz_offset`, `tz_from_local` (a local time to an instant)
and `tz_format` (RFC 3339 with the offset) build on it. Dates past the last
change recorded in a zone file follow the file's own rule.

## Additions (2026-12-10)

### Types that hold themselves

A value has a fixed size, so a type cannot contain itself directly. It can
contain an array of itself, whose elements are stored apart, or a `Box` of
itself (`std:box`), which is one value stored apart:

```neo
import "std:box"
type Tree = { value:i64, children:Arr Tree _ }
enum Expr { Num(i64), Sum(Arr Expr _), Times(Box<Expr>, Box<Expr>), Neg(Box<Expr>) }
enum List { Nil, Cons(i64, Box<List>) }
fn eval(borrow e:Expr) -> i64
  = match e { Num(v) => v, Sum(parts) => loop (i=0, all=0) while i<len(parts) next (i+1,check i>=0 in all+eval(parts[i])) yield all,
      Times(a,b) => eval(unbox(a))*eval(unbox(b)), Neg(inner) => 0-eval(unbox(inner)) }
```

`box(value)` makes a `Box<T>` and `unbox(boxed)` gives the value back. A Box
is shared like an array: copying it copies a reference, and nothing changes
what it holds, so a changed tree is a new tree that shares the parts that
did not change. The circle may pass through other types (`Json` holds an
array of `Member`, `Member` holds a `Json`) and through generic types
(`enum Search<T> { Leaf, Fork(Box<Search<T>>, T, Box<Search<T>>) }`).

A circle with no array or Box in it is an error that names it:
`recursive value type List is not finite (List holds List)`. `Option<T>`
does not break a circle: `Option<Folder>` holds a `Folder` in place.

Limits. A chain in which each value holds the next (a list of Boxes) is
released one inside the other: beyond about 100,000 links the release can
exhaust the 8 MiB stack, as it does in Rust; keep long sequences in an array.
`unbox` copies the value out (a reference count for each array in it), so
walking a tree through `Arr T _` children indexed in place is faster than
through Boxes: building and walking 2^18-node binary trees takes 1.10 s with
array children and 2.0 s with Boxes, against 0.95 s in Rust (`Box`) and
1.37 s in Go (pointers) on the test machine.

### Tasks with typed values

`std:async` tasks can take and give any value, not only bytes:

```neo
import "std:async"
type Picture = { pixels:Arr i64 _, width:i64 }
effect(fs,net,env,time,process) fn resize(picture:Picture) -> Picture = ...
effect fn main() -> unit
  = let deadline=deadline_after(2000) in
    using job=async_task(function(resize),Picture { pixels=pixels, width=640 },deadline.value) in
    let done=async_await::<Picture>(job,deadline.value) in
    match done.value { Some(picture) => ..., None => ... }
```

`async_task(function(f),argument,deadline)` runs `f(argument)` as a task; `f`
is a named effect function of one parameter with the capabilities
`fs,net,env,time,process`. `async_await::<R>(task,deadline)` gives an
`AsyncValue<R>`: `ok`, `value` (an `Option<R>`) and `error`. The argument and
the result are moved, not encoded or copied: an array in them is the same
storage on both sides. `async_task_cancel` and `async_task_status` are as for
byte tasks, and dropping the owner cancels the task; an argument that was
never used and a result that was never taken are released then.

The argument's type is checked when the program is compiled. The type
written at `async_await::<R>` is checked when it runs, against the type the
task was started with (resource types cannot be generic, so the owner does
not carry it): another type gives `ok` false with `error.code` 22 and leaves
the result to be taken. A result is taken once; a second await gives code 2.
Resources must not be passed in or out: open them inside the task. Tasks run
on one thread and take turns, as before. Starting and awaiting 800,000 tasks
that pass a record with an array takes 154 ms, against 330 to 370 ms for Go
goroutines with a result channel on the test machine.

### Ed25519, AES-256-GCM

`std:ed25519` (RFC 8032): `ed25519_public(seed)` gives the 32-byte public
key of a 32-byte seed, `ed25519_sign(seed,message)` a 64-byte signature, and
`ed25519_verify(public,message,signature)` a bool. To sign many messages
with one key, keep `ed25519_signer(seed)`: `ed25519_signer_sign(signer,message)`
then takes about half the time, and `ed25519_signer_public(signer)` is the
public key; keys that are not
canonical and signatures with `S` not below the group order are refused.
Signing runs in fixed work for every seed; verification does not, and
neither has been audited. Tested against Go's `crypto/ed25519` and the RFC's
vectors.

`std:aes` gains AES-256: `aes256_key(key32)`, `aes256_encrypt`,
`aes256_ctr`, and `aes256_gcm_seal(key32,nonce12,aad,plaintext)` /
`aes256_gcm_open` (tag checked in fixed work; a wrong tag gives an error and
no plaintext). These are the portable routines: they do not use the
processor's AES instructions and are far slower than `aes128_gcm_seal_fast`.
Tested against Go's `crypto/aes` and `crypto/cipher`.

### CSV and YAML

`std:csv` reads RFC 4180 text into a `CsvTable` and writes it back:
`csv_parse(text)`, `csv_parse_with(text,separator)`, `csv_rows`,
`csv_width`, `csv_cell(table,row,column)`, `csv_row`, `csv_column(table,name)`,
and `csv_field`, `csv_line`, `csv_text` for writing. Quoted fields may hold
separators, line ends and doubled quotes; an error gives the line.

`std:yaml` reads a YAML document into the JSON values of `std:json`:
`yaml_parse(text) -> JsonResult`. It reads block mappings and sequences,
single-line flow collections, plain and quoted scalars, block scalars (`|`,
`>`, with chomping and indentation marks), comments and the document
markers, with the YAML 1.2 core schema (so `yes` is a text and `1e6` a
number). It refuses, with a message, what it does not read: anchors and
aliases, tags, merge keys, complex keys, several documents in one text,
plain scalars continued on the next line, tabs as indentation, `.inf` and
`.nan`. There is no YAML writer.

### neo doc

`neo doc [PATH...] [-o FILE]` writes the public declarations of source files
with the comments above them as Markdown, to standard output or to FILE; a
directory is searched as `neo fmt` does. A comment block directly above a
declaration is its description; the first comment block of a file, when a
blank line or the imports follow it, is the module's; a comment line
indented by two or more spaces is shown as code. Private declarations and
`impl` blocks are left out, and a `sealed` or `resource` type is shown
without its fields. It reads the text only, so a file that does not compile
is still documented, and nothing is checked: a name in a comment is not
linked or verified.

## Additions (2026-12-09)

### Interface values

`dyn Shape` is a type: a value of any type that implements `Shape`. Use it
where values of different types must share one array, vector, record field or
result. `Shape(x)` makes one from a value of an implementing type; nothing is
converted without it, so the two branches of an `if` that hold a `Circle` and
a `Rect` are each written `Shape(...)`. A call of an interface function on a
`dyn Shape` picks the function by the type the value holds, at run time. A
function that returns `Self` gives a `dyn Shape` of the same type back.
`dyn Shape` itself implements `Shape`, so it satisfies `<T: Shape>`.

```neo
fn total(borrow shapes:Arr dyn Shape n) -> i64
  = loop (i=0, all=0) while i<n next (i+1,check i>=0 in all+area(shapes[i])) yield all
fn pick(wide:bool) -> dyn Shape = if wide then Shape(Rect { width=9, height=1 }) else Shape(Circle { radius=2 })
```

How it is built: the compiler writes one enum per interface that is used with
`dyn`, with an alternative for every type that implements the interface in
the program, and each interface function over it as a `match`. So a call
costs a branch on a tag, not a call through a table, and the functions behind
it can still be inlined; the value is as large as the largest implementing
type plus the tag. Only the types of the program being compiled are in it: a
library cannot hold a value of a type that is written later unless it is
compiled with it, which is how every Neo program is built.

Limits. Every function of the interface takes `Self` once, as a parameter
itself (not inside an array or record), and returns `Self` only as its whole
result: `fn same(left:Self, right:Self) -> bool` cannot be called on two
values whose types may differ, so `dyn` of that interface is an error, with
the function named. A type that implements `Shape` cannot have a `dyn Shape`
field (a value type cannot contain itself). With `borrow shape:Self`, every
implementing type must be a record, enum or array, as for any `borrow`
parameter. The type of a bare alternative is not inferred through
`Shape(...)`: write `Shape::<Mark>(Cross(5))` or pass a value of a known type.
At least one type must implement the interface.

### Functions that use outer values

A function written in place may use the values of the function around it:
its parameters and the names bound by `let`, `match` and loops before it.

```neo
import "std:callback"
fn map<C>(borrow values:Arr i64 n, f:Closure<C,i64,i64>) -> Arr i64 _ = arr(i in 0..n) closure_apply(f,values[i])
fn scaled(borrow values:Arr i64 n, factor:i64, offset:i64) -> Arr i64 _ = map(values,fn(x:i64) -> i64 = x*factor+offset)
```

It is then a closure of `std:callback`, which must be imported: a function of
one parameter is a `Closure<C,A,R>`, called with `closure_apply(f,a)`; one of
two parameters is a `Closure2<C,A,B,R>`, called with `closure2_apply(f,a,b)`.
`C` is a record of the values used, written by the compiler, so the receiving
function is generic over it, as `map` is above; it is compiled once per
function written, and the call is direct. The values are taken when the
function is written: numbers are copied, arrays and records are shared like
any other use of the name. A function inside such a function can use the
same outer values. A function that uses nothing from outside stays a plain
`Fn(...)->R` value and does not fit a `Closure` parameter.

An effectful function that captures outer values needs an explicit capability
list. It produces `EffectClosure<C,F>` where `F` includes those capabilities.
Bind the function to a local and pass the capture first.

```neo
import "std:io"
import "std:callback"
effect(fs) fn main() -> unit
  = let prefix="> " in
    let show=effect(fs) fn(text:Arr u8 _) -> IntResult = print_out(concat(prefix,text)) in
    let invoke=show.function in let done=invoke(show.capture,"ok\n") in
    check done.ok in noop()
```

Captures support one or two parameters. Each function written has its own type, so a vector
holds copies of one closure, not different ones (use an interface value or an
enum for that), and a function cannot name the type of a closure it returns
other than through a type parameter.

### Mailbox

`std:mailbox` is a bounded queue with many senders and one receiver, across
`process_fork` and between the tasks of one process. `new_mailbox(capacity)`
(1..1,024 messages of 0..4,096 bytes) or `new_mailbox_sized(capacity, limit)`
for messages of up to `limit` bytes (at most 1 MiB; memory is used only for
messages that large; `mailbox_limit` gives it back), `mailbox_try_send`, `mailbox_try_receive`,
`mailbox_send` and `mailbox_receive` with a monotonic deadline and a
Cancellation, `mailbox_waiting`, `mailbox_close`. Any process holding the
mailbox may send; the first process to receive is the receiver and a second
one gets error 16. Messages arrive whole, once, in the order senders claimed
their places; the messages of one sender keep their order. Errors: 11 full or
empty, 90 too large, 32 closed (the receiver gets the queued messages first;
the receiver letting go of the mailbox closes it), 110 timed out, 125
cancelled. There is no lock: a sender claims a place with one atomic
compare-and-exchange, so senders never block each other. A sender that dies
between claiming a place and publishing it stops the queue at that place;
receivers find out through their deadline, as with `std:channel`. Messages are
bytes, copied; heap values are not shared between processes.

Synchronous mailbox operations sleep on a shared futex on Linux or a shared ulock on macOS
until publication, slot release, close, cancellation or the monotonic
deadline. The process family shares a small notification table allocated
before fork. No extra threads or file descriptors are needed. A notification
can wake unrelated waiters that share a table entry. Every waiter rechecks
its own mailbox and cancellation state. A scheduled fiber yields to its
scheduler for up to 1 ms so other tasks on that thread can run. If the
mapping or shared wait is unavailable, the runtime also falls back to
bounded waits.

`mailbox_sender(mailbox)` gives a `MailboxSender`: a plain value that names
the mailbox, for the places its owner cannot go (a record field, the context
of `serve_with`). `mailbox_post(sender, message)` and
`mailbox_post_wait(sender, message, deadline, cancellation)` send as
`mailbox_try_send` and `mailbox_send` do. A sender works while the mailbox's
owner is alive in the process that uses it (a forked process has its own copy
of the owner); after that a post gives error 9. It cannot receive or close.

### A server whose handler receives a value

`serve` and `serve_effect` take a handler of the request bytes alone.
`serve_with(port, context, handler)` of `std:http_context` serves in the same
way (the same workers, limits, options and shutdown) and calls
`handler(context, request)` for each request:

```neo
import "std:http_context"
import "std:mailbox"
type Api = { name:Arr u8 _, inbox:MailboxSender }
effect(fs,net,env,time,process) fn handle(api:Api, request:Arr u8 n) -> Arr u8 _
  = let posted=mailbox_post(api.inbox,request) in ...
...
using box=new_mailbox(64) in
let result=serve_with(8080,Api { name="core", inbox=mailbox_sender(box) },function(handle)) in ...
```

The handler is declared `effect(fs,net,env,time,process)`, whatever it uses.
The context is any plain value: records, arrays, numbers, enums, a
`MailboxSender`. A resource cannot be the context; pass a plain handle to it.
The server forks its workers, so every worker reads the context as it was when
`serve_with` was called, and nothing a handler does with its copy is seen by
another request. What the context names must live across a fork: a mailbox
does; a task or an open file of the starting process does not. To hear from
the handlers, the starting code forks before it serves (the server occupies
the process that calls it) and receives from the mailbox in the other process.
One `serve_with` runs per process; a second call while one runs returns -16.
A program that uses `serve_with` counts references atomically on memory its
workers share; in a measurement with two workers its throughput equalled
`serve_effect`'s (about 100,000 requests a second on a two-core machine, where
the load generator is the limit).

`std:notice` is the other direction: one value that one process publishes
and every process holding the notice reads. `new_notice(limit)` (up to
16 MiB), `notice_publish(notice, bytes)` replaces the value and gives its
version; `notice_reader(notice)` is a plain value for a record field or the
context of `serve_with`, and `notice_read(reader)` gives the latest value,
always a whole one; a read or a publish waits only while another copy of
the value is being made. `notice_version`
counts the values published, so a reader can tell whether anything changed
without copying. The first process that publishes is the publisher; another
gets error 16. With a mailbox in and a notice out, an HTTP handler can pass
events to the process that started the server and answer questions about its
live state without a file between them.

`std:http_workers`: `http_workers(count)` sets how many worker processes
`serve`, `serve_effect` and `serve_with` start (1 to 256; 0 for the default,
one for each core or `NEO_THREADS`). It does not change how many threads
parallel loops use. Call it before serving.

## More additions (2026-12-08)

### Interfaces

An interface names functions that a type provides. `Self` stands for the
type; every function has at least one `Self` parameter. `impl Interface for
Type { ... }` gives the functions for one type, which may be a record, an
enum, a number type or an array type, and must give all of them with the
interface's parameter and result types. A type parameter takes bounds,
`<T: Shape>` or `<T: Shape + Named>`, and a function with a bound accepts
only types that implement them. A call of an interface function is resolved
when the program is compiled, from the type of its `Self` argument: there is
no table and no indirect call, and the function can be inlined. An interface
by itself is not a type; `dyn Shape` is (see "Interface values" below).
Interfaces and implementations cross modules like other declarations.

```neo
import "std:io"
import "std:strings"
interface Shape {
  fn area(shape:Self) -> f64
  fn scaled(shape:Self, factor:f64) -> Self
}
type Circle = { radius:f64 }
type Rect = { width:f64, height:f64 }
impl Shape for Circle {
  fn area(c:Circle) -> f64 = c.radius*c.radius*3.0
  fn scaled(c:Circle, factor:f64) -> Circle = Circle { radius=c.radius*factor }
}
impl Shape for Rect {
  fn area(r:Rect) -> f64 = r.width*r.height
  fn scaled(r:Rect, factor:f64) -> Rect = Rect { width=r.width*factor, height=r.height*factor }
}
fn doubled<T: Shape>(item:T) -> i64 = i64(area(scaled(item,2.0)))
effect fn main() -> unit
  = let circle=doubled(Circle { radius=1.0 }) in let rect=doubled(Rect { width=2.0, height=3.0 }) in
    let shown=print_out(concat(int_text(circle)," ",int_text(rect),"\n")) in noop()
```

```text
12 24
```

### Resources in results

An enum alternative may hold a resource, so a function can return
`Result<File,Error>`: the file itself, or why there is none. Such a value
must be taken apart where it is produced: returned, matched, or propagated
with `?`. It cannot be bound to a name, passed on, copied or stored. A match
on it names every alternative; the arm that binds the resource owns it and
releases it when the arm ends, exactly once. `std:file` has
`try_open_file`, and `std:socket` has `try_tcp_connect` and `try_tcp_listen`.

```neo
import "std:io"
import "std:file"
import "std:result"
import "std:strings"
effect(fs) fn first_bytes(borrow path:Arr u8 _) -> Result<Arr u8 _,Error>
  = let file=try_open_file(path,0)? in
    let text=read_file(file,4) in
    if text.ok then Ok::<Arr u8 _,Error>(text.value) else Err::<Arr u8 _,Error>(text.error)
effect(fs) fn told(borrow path:Arr u8 _) -> Arr u8 _
  = match first_bytes(path) { Ok(text) => concat("read ",int_text(len(text))), Err(error) => concat("error ",int_text(error.code)) }
effect(fs) fn main() -> unit
  = let shown=print_out(concat(told("/dev/null"),", ",told("/no/such/file"),"\n")) in noop()
```

```text
read 0, error 2
```

### Compact enums

The alternatives of an enum share storage. Payloads of the same type use the
same place whichever alternative holds them, so `enum Shape { Dot,
Circle(f64), Rect(f64,f64), Tri(f64,f64,f64) }` is a tag and three floats (32
bytes), not a tag and six, and `Result<T,T>` holds one `T`. Payloads of
different types still have places of their own. A million such shapes take
the same memory as the Rust enum and the Zig tagged union.

### The calls that led to a trap

A program built with `neo build --trace` (or `NEO_TRACE=1`) prints, after the
message of a trap or a failed precondition, the functions that were running,
innermost first. The trap message names the function and line as before.
Tracing keeps function names and frame pointers. Use an unstripped
executable. Linux reads the ELF symbol table and macOS resolves the
relocated return addresses through the system loader. Functions inlined
into their callers do not appear. Without `--trace`
nothing changes.

```text
neo: trap: integer overflow at square:5
  at square
  at middle
  at outer
  at main
```

### Unicode normalisation

`std:unicode_norm` gives `unicode_nfc`, `unicode_nfd`, `unicode_nfkc` and
`unicode_nfkd`, each from UTF-8 text to a `BytesResult` (an error for text
that is not UTF-8); `unicode_normalize(text,form)` takes the form as 0 to 3 in
that order, and `unicode_normalized(text,form)` tells whether text is already
in a form. The tables are Unicode 16.0.0, compiled into the executable. Text
already in the form is returned as it is, without a copy.

```neo
import "std:io"
import "std:strings"
import "std:unicode_norm"
effect fn main() -> unit
  = let composed=unicode_nfc("e\xcc\x81") in let apart=unicode_nfd("\xc3\xa9") in
    let plain=unicode_nfkc("\xef\xac\x81n") in
    let shown=print_out(concat(int_text(len(composed.value))," ",int_text(len(apart.value))," ",plain.value,"\n")) in noop()
```

```text
2 3 fin
```

### TLS server

`std:tls` also accepts connections: `tls_accept(socket, config, deadline)`
runs a TLS 1.3 handshake on a connected socket and returns the same
`TlsSession` resource the client uses, so `tls_read`, `tls_write`, `tls_close`
and KeyUpdate behave the same on both sides; `tls_alpn(session)` gives the
protocol the server selected and `tls_server_name(session)` the name the
client asked for (lower case, empty when none). A configuration is built once
with `tls_server_config(chain, key, alpn)` (DER certificates leaf first, a
32-byte P-256 scalar, protocols most preferred first) or
`tls_server_config_pem(chain_text, key_text, alpn)`; `valid` and `error` say
whether and why it was refused. The server speaks TLS 1.3 only, with X25519,
TLS_AES_128_GCM_SHA256 (preferred where the processor has AES instructions)
or TLS_CHACHA20_POLY1305_SHA256, and ecdsa_secp256r1_sha256 certificates; a client
that supports X25519 but sent no share gets a HelloRetryRequest, every other
mismatch a fatal alert. Server keys must be P-256 (PKCS#8 or SEC1, DER or PEM,
unencrypted): RSA server keys are not supported. There is no 0-RTT and no
post-handshake authentication.

`tls_server_config_clients(config, roots, required)` makes the server ask
every client for a certificate. The chain it sends is verified against `roots`
(parsed certificates, as for `tls_connect`; validity, CA and path-length
constraints, and client authentication where a certificate limits its
extended key usage) and its key is proven by the CertificateVerify signature
(ECDSA P-256 or P-384, RSA-PSS with SHA-256 or SHA-384).
`tls_peer_certificate(session)` then returns the client's certificate as DER
(at most 15,000 bytes), for `x509_parse`. With `required` a client that sends
none is refused (alert certificate_required); without it such a client is
accepted and `tls_peer_certificate` is empty. A chain that does not verify is
refused either way (bad_certificate). There is no revocation checking, and
the server names no acceptable authorities in its request.

`tls_server_config_tickets(config, key, lifetime)` turns on session tickets:
after each handshake the server sends one ticket, sealed with `key` (32
secret random bytes, for example from `random_bytes`), and a client that
returns it within `lifetime` seconds (at most 604800) resumes without the
certificate and its signature; `tls_resumed(session)` says so. The X25519
exchange is still done, so a stolen ticket key does not open recorded
sessions. The server keeps nothing: every process given the same key accepts
the tickets, a ticket can be used any number of times until it expires, and
changing the key ends them all (there is one key, with no overlap for
rotation). A resumed session must ask for the same server name and get the
same ALPN protocol; otherwise, and for a ticket the server cannot open, the
handshake is a full one. A ticket of the server's own with a wrong binder is
refused (decrypt_error). No ticket goes to a client that presented a
certificate, and a server that requires certificates never resumes, so
`tls_peer_certificate` is never empty there. Tested with openssl `s_client`,
Go's `crypto/tls` and Neo's client (`tls-server-clients-tickets`); the
server-side lifetime check is not covered by a test, because those clients
drop an expired ticket themselves.

`std:p256` gains deterministic ECDSA signing (RFC 6979):
`ecdsa_p256_sign_sha256`, `ecdsa_p256_sign_digest32`, and `p256_signer(secret)`
with `ecdsa_p256_signer_sha256`, which check a key once for many signatures;
`p256_private_key_der`, `p256_private_key_pkcs8`, `p256_private_key_sec1` and,
in `std:tls_server`, `p256_private_key_pem`, `pem_decode` and `pem_encode`
load keys and chains. The scalar multiplication (fixed windows, masked table
reads), both inversions (fixed exponents), the Montgomery arithmetic and the
HMACs do not depend on the key or the nonce by construction. Whether the
machine code keeps the masked selections free of branches has not been
audited, and no timing measurement has been made.

### HTTP/2 streams

`std:http2` runs several requests at once on one connection.
`http2_start(conn,method,path,authority,body,limit,headers)` queues a request
and returns its stream id without any I/O. `http2_next(io,conn,deadline)`
writes what is queued and returns the next event: `headers` (a stream's status
and fields), `data` (a piece of its body, not copied), `end`, `reset` (that
stream failed and the others go on; `retry` when the server did not process
it), `goaway` (the last stream id the server will process; each stream above
it, and each still queued, follows as a reset with `retry`), `failed` (the
connection broke or the deadline passed, which ends every stream) or `idle`
(nothing is in flight). `http2_cancel` gives a stream up, `http2_flush` writes
without waiting, and
`http2_exchange_all(io,conn,authority,requests,deadline,limit,total)` sends a
batch and returns every response in request order, with a bound on each body
and on all of them together. No more streams are open than the server's
SETTINGS_MAX_CONCURRENT_STREAMS (one until its SETTINGS arrive; at most 1,024
in flight, queued ones included); the rest wait in id order. Request bodies
share the server's stream and connection windows a frame at a time, and
received DATA is credited back at half of a 16 MiB window. There is no
deadline for one stream: a deadline that passes ends the connection.
`http2_exchange` and `HttpClient` are unchanged and use the same code, one
stream at a time; `HttpClient` has no batch call yet, so a multiplexed
connection is built from `tls_connect_h2`, `http_tls_transport` and
`http2_connection()`.

## Bounded mutable protocol storage and crypto

`std:buffer` supplies a scoped, process-bound private mapping with checked byte
and unaligned i64 reads/writes, clear, copied read snapshots and zero-on-drop
cleanup. Typed Arena references can retain its owner without exposing a raw
pointer. Allocation errors are explicit; Arena capacity exhaustion still traps.
`std:datagram` supplies scoped nonblocking UDP for IPv4 and IPv6 (`udp_bind`),
including ephemeral ports, zero-length datagrams, bounded receive, deadline and
cancellation.

`std:aes` provides experimental table-free AES-128, CTR and GCM (12-byte nonce,
16-byte tag), with authentication before plaintext release.
`aes128_gcm_seal_fast`, `aes128_gcm_open_fast` and `aes128_gcm_open_into` give
the same results with the processor's AES and carry-less multiply instructions
where `aes_hardware()` is true, eight blocks a step; on x86-64 with AVX-512,
VAES and VPCLMULQDQ (`aes_wide_hardware()`), a text of 1024 bytes or more goes
sixteen blocks a step. `aes128_gcm_seal_kept`, `aes128_gcm_open_kept` and
`aes128_gcm_open_into_kept` take a prepared key as well: 512 bytes the caller
owns (`aes128_gcm_kept_size()`), zero before the first call, where the round
keys and GHASH powers are laid out once for a key and reused until the key
changes. `std:tls` keeps one for each direction of a connection.
`bench/aes/run.sh` compares all of them with Go. `std:p256` provides
uncompressed P-256 key validation, ECDH and DER ECDSA SHA-256 signatures using
RFC6979 deterministic signing. `std:sha1` supplies legacy SHA-1/HMAC-SHA1 for
WebSocket/STUN/SRTP compatibility. These source algorithms and their generated
machine code have not been independently audited for cryptographic security or
constant-time behavior. Independent NIST/RFC and Go vectors are regression
evidence, not security certification.

`std:md5` gives `md5`, `md5_hex` and `hmac_md5`. MD5 is broken as a hash;
it is here because SIP and HTTP digest authentication and TURN long-term keys
are defined with it. `std:math` also has `math_pi`, `math_sin` and `math_cos`.

`std:dtls` is DTLS 1.2 for WebRTC media set-up. It does no input or output:
a connection is a value, and each call returns the next value together with
the datagrams to send and any application data that arrived. Make an identity
with `dtls_identity(secret, serial, name, from_seconds, days)` (a self-signed
P-256 certificate; `fingerprint` is the SHA-256 text an SDP offer carries),
start with `dtls_client` or `dtls_server` and `dtls_start`, pass each received
datagram to `dtls_receive`, and call `dtls_tick` when the time `dtls_wake`
gives has passed (lost flights are sent again after 1 s, doubling to 8 s; the
handshake fails after seven repeats). When `dtls_connected` is true,
`dtls_peer_fingerprint` is what must equal the fingerprint the peer announced,
`dtls_srtp` gives the SRTP keys and salts for both directions, `dtls_export`
any other exported keying material, and `dtls_send` and `dtls_close` protect
application data and the closing alert. The profile is one suite,
TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256 on P-256, with the extended master
secret when the peer offers it, SRTP_AES128_CM_HMAC_SHA1_80, and a certificate
from both ends. The client follows a HelloVerifyRequest; the server does not
send one, so put it behind ICE or another address check. Not here: DTLS 1.3,
RSA or other curves, session resumption, sending handshake messages in
fragments (received fragments are put together when they arrive in order),
and certificate chains: the peer is identified by its fingerprint alone.
`tests/drivers/dtls_language.neo` runs both roles against OpenSSL. The same
caution as for the other source cryptography applies.

A resource factory may use a temporary owner internally and return a distinct
new resource. Cleanup still occurs once; returning the temporary itself or a
borrowed resource remains rejected. Widened array loop states have one arbitrary
current-length identity per iteration, so explicit bounds guards prove access
without retaining an invalid assumption about the initial array length.


Managed arrays now retain immutable backing buffers when copied. Each descriptor
contains data, length, an ownership flag and a control pointer (32 bytes on the
64-bit targets). A mutation detaches a shared buffer; nested array children are
retained until they themselves change. Record arrays keep their SoA layout, so
length-changing pushes still relocate that layout. Reference counts use native
atomic operations, or plain ones in a natively compiled program that cannot
start a thread (objects kept or prepared ahead of the program test at run time
whether a thread has been started); final release destroys owned children and returns the block
to Neo's allocator. There is no tracing GC or external runtime dependency.

Static literals use an immortal control marker and need no heap allocation when
retained; mutations detach them. Unsafe raw views are copied when an owning
value is required. Explicit borrows do not retain or copy buffers.
Unsafe pointer writes remain the caller's responsibility. All native library
objects must be rebuilt together after this descriptor ABI change; compiler and
source hashes invalidate the existing build/library caches. Source-level value
semantics remain unchanged, including snapshot/alias isolation.

`byte_slice(bytes,start,end)` returns an owning immutable byte range and checks
`0 <= start <= end <= len(bytes)` at runtime. `str_slice` keeps its existing
empty-result behavior for invalid bounds. Slices retain a shared backing block,
including when their original owner is dropped; raw external views are copied.
Offset slices detach before mutation or growth. A small retained slice may keep
a larger source allocation alive, as with other shared-buffer designs.

`byte_read_le(bytes,offset,width)` reads a little-endian word with width 1, 2,
4 or 8. It checks the complete range against the array's logical length, including
slices, before an unaligned load. Widths below 8 return a nonnegative `i64`; width
8 preserves the signed 64-bit bit pattern. Other widths and invalid offsets trap.
It borrows its source, allocates nothing, and supports allocation-free parallel
reductions. `bytes_le16`, `bytes_le32` and `bytes_le64` use this primitive.

`byte_copy(destination,offset,source)` returns a byte array with the source bytes
written at the given offset. `byte_write_le(destination,offset,value,width)`
writes the low `width` bytes of an i64 in little endian order. Width must be
between zero and eight, and both operations check that the complete write fits.
Aliases and overlapping slices retain their original contents. Unique owned
buffers may be updated in place; shared buffers and literals detach first.
A parameter written without `move` or `borrow` is owned like a `move` one when
its function hands it on: returns it, starts a loop with it, or passes it to
`push`, `set` or another owning parameter (a branch that does not, releases
it). The caller's last use then moves the buffer in, so
`fn mark(m:Arr bool n, ...) = loop (m2=m, ...) next (set(m2,j,false), ...)`
updates the caller's array in place instead of copying it. Other parameters
are borrowed for the call.
A buffer in a field of a record that the function owns (a `move` parameter, a
computed `let` value or a loop state) stays unique when that field's last use
hands it on and nothing reads the record as a whole afterwards: `push`, `set`,
`concat` and the byte writers then update it in place, as they do a variable.
The same holds for a field that a `with` replaces from its own old value, as
in `state with {used=n, bytes=byte_copy(state.bytes,at,part)}`, when no value
after it in the `with` reads the record.

Automatic array allocations use a private heap when `NEO_THREADS=1`, with
separate slab/free-list pools. Worker-enabled execution retains shared backing
memory. Raw `ax_alloc` remains shared across fork for systems-level callers.

`json_object_key_at(object,index)` and `json_object_value_at(object,index)`
iterate cached object spans without building a key list or searching by name.
They preserve source order, including duplicate members. Out-of-range indices
and non-objects return the existing error/absence result types. Name lookup
continues to select the last matching member.


Borrowed managed records in internal calls use a pointer to live caller storage
(or a temporary when required), avoiding a copy of the record descriptor.
Indirect pure calls use the same convention; external/exported and consumed
parameters keep their existing ABI. Native objects must be rebuilt together;
content-addressed compiler/library caches invalidate automatically.

Private heap blocks use process-local reference counts; shared worker blocks
retain atomic counts. The allocation's immutable flags select the counter mode,
so shared values remain safe across worker processes.

`count_trailing_zeros(value)` counts low zero bits in an i64 bit pattern and
returns 64 for zero. It lowers to an LLVM intrinsic with defined zero behavior,
without importing a runtime function. The JSON scanner uses bounded word reads
and this operation to locate quotes, escapes, controls and non-ASCII bytes;
Unicode and escape validation remain unchanged.

`file_write_parts(fd,parts)` fully writes an array of byte spans in order,
skipping empty spans. It returns the total byte count or a cumulative error
position after a partial write. Like `file_write`, it retries interrupted writes;
it does not imply a sync. Durable applications still explicitly sync after all
parts have been written.


`utf8_valid_range(bytes,start,end)` validates UTF-8 within a borrowed byte span.
It returns false for invalid bounds or incomplete code points at either edge,
even if adjacent backing bytes would complete a sequence. ASCII word scanning
avoids allocating slices; `utf8_valid(bytes)` uses the same implementation for
the whole array.


`hashmap_get_or_insert(map,key,default)` returns `{map,value,inserted}`. A present
key retains its existing value; a missing key inserts the default and sets
`inserted=true`. Lookups share one probe in the common case, and observers end
before mutation so an unaliased map keeps geometric growth. Returned managed
values and held map snapshots retain ordinary immutable value semantics.


`byte_equal(a,b)` compares two byte arrays by value. The native implementation
checks lengths, recognizes identical storage and compares full words before a
bounded byte tail. `str_equal` uses it. Arguments retain value isolation even
when a later argument consumes and modifies the first argument's backing array.
No C `memcmp` or other runtime import is required.


Structured JSON output also supports a checked `JsonWriter`: begin/end an array
or object, write keys and typed string/int/bool/null values, and finish with a
`JsonResult`. Invalid transitions, unfinished containers, invalid UTF-8 and
excessive nesting produce an error. Retained writers and results have immutable
value semantics.

`json_fragment(value)` prepares a validated value with cached nesting depth;
`json_writer_fragment` can insert it repeatedly without reparsing its bytes.
`json_writer_fragment_finish` returns a fragment without creating object member
indexes; `json_fragment_json` creates those indexes when a full JSON object is
needed. Array element counts and duplicate object names retain their ordinary
JSON behavior.

For repeated object layouts, `json_object_encoder(keys)` validates and quotes
member names once. `json_encode_object(encoder, values)` accepts an array of
`json_encode_int`, `json_encode_bool`, `json_encode_null`, `json_encode_string`
and `json_encode_fragment` values. It checks field count, UTF-8 and nesting,
allocates the sized output once, and writes signed integers directly into it.
Duplicate keys remain in input order. This is a standard-library serializer;
there are no new runtime imports.

`bytes_match_at(text, offset, pattern)` compares a bounded byte span without
allocating a slice. It returns false for negative or out-of-range offsets and
preserves byte value semantics, including empty patterns at the end of a string.


`json_view(value)` retains validated JSON without building child object indexes.
`json_object_cursor`/`json_object_next` and
`json_array_cursor`/`json_array_next` advance only across validated member and
element boundaries. Object cursors preserve duplicate keys in source order;
ordinary lookup still selects the last key. `json_view_atom` and
`json_view_text` inspect scalars; `json_view_json` materializes a value with the
usual object indexes when needed. Cursors, views and their retained source have
immutable value semantics, including repeated reads from the same cursor and
advancing a cursor already at the end.


`std:bitset` provides an immutable growable `BitSet` for nonnegative positions.
`bitset_insert` accepts indices through 2,147,483,647; it checks that bound.
`bitset_remove`, `bitset_has`, `bitset_len` and `bitset_next` support deletion,
membership, cardinality and ordered iteration. Negative query indices return
false/None, and removing absent positions preserves the set. Storage grows in
64-bit words up to the highest inserted position; removing bits retains that
capacity. Retained copies preserve their values while uniquely owned updates
reuse storage. Dense and sparse independent tests cover 1M positions and bound
allocation growth on both one and four workers.


`json_tokens(value)` traverses validated JSON without rescanning an entire
container before entering it. `json_tokens_next` advances one token;
`json_tokens_skip` skips a compound value, and `json_tokens_take` returns its
validated `JsonView` together with the following cursor. Token kinds 1–6 match
JSON kinds, 7 identifies member names, and -5/-6 close arrays/objects. The cursor
reports nesting depth and retains its source. Scalar inspection uses
`json_token_atom`, `json_token_text` and `json_token_text_equal`. Advancing a
uniquely owned cursor transfers its source owner without allocating per token;
retained cursors remain immutable. Independent tests cover full token streams,
escaped/duplicate names, parser depth limits and 100k-object allocation growth.

Structured JSON writers format integers directly into their output and grow the
container stack as needed. Scalar integer arrays require logarithmic allocation
counts as their output grows; they do not allocate a decimal string per value.


### HTTP/2 server

`std:http2_server` is the server side of an HTTP/2 connection over any
`HttpIO` transport: TLS after ALPN chose `h2` (put `"h2"` in the list given to
`tls_server_config`, then check `tls_alpn(session)`), or cleartext with prior
knowledge. `http2_server_connection(limit)` makes the state, `limit` bounding
each request body. `http2_server_next(io,conn,deadline)` writes what is queued
and returns the next event with the connection: `request` (a complete request
on `stream`: method, path with its query, authority, scheme, header fields
with lowercase names, and the whole body), `reset` (the client cancelled a
request that was already reported), `closed`, `failed` or `timeout` (nothing
came before the deadline; the connection is still good).
`http2_server_respond(conn,stream,status,headers,body)` queues a response
without I/O, in any order across streams; `http2_server_reply` takes a
`WebResponse` and `http2_server_request(event,stamp)` gives the `WebRequest`
that handlers written for `std:http_server` expect. `http2_server_shutdown`
sends GOAWAY and lets the open streams finish; `http2_server_flush` writes
without waiting.

```neo
let event=http2_server_next(io,conn,deadline) in
if event.kind==http2_server_event_request() then
  http2_server_reply(event.conn,event.stream,web_json("{\"ok\":true}"))
else event.conn
```

A client may have 100 streams open; further ones are refused
(REFUSED_STREAM). Requests may use HPACK's dynamic table, Huffman coding,
CONTINUATION, padding and priority fields (ignored); trailers are dropped. A
header block is bounded by 256 KiB. A body past `limit` is answered 413. A
malformed request (a missing or repeated pseudo-header field, an uppercase
name, a connection-specific field, a body that disagrees with
`content-length`, CONNECT) resets its stream only; a broken connection ends
with GOAWAY and the error code in the failure's `position`. Each stream may
send 1 MiB before credit is returned and the connection 16 MiB; responses are
sent within the client's windows in frames of its maximum size, the streams
taking turns a frame each. Not provided: server push, CONNECT and WebSocket
over HTTP/2, responses streamed piece by piece (a response is given whole),
and the HTTP/1.1 upgrade (h2c). One connection is served by one loop; reads
and writes are not concurrent, so a client must keep reading while it writes,
as browsers, curl and Go do. Tested against Go's `net/http` (cleartext and
TLS), curl and hand-written frames (`http2-server`).

### Data persistence barrier

`file_sync_data(fd) -> IntResult` persists file contents and metadata needed to
retrieve them, including changed file length. Linux uses the kernel `fdatasync`
syscall directly; Darwin retains the full hardware-cache barrier. Changes to
directory entries still require syncing the containing directory. Existing
`file_sync` and `rt_sync_full` behavior is unchanged. The new operation does not
promise persistence of unrelated inode timestamps. Errors propagate through
`IntResult`, including invalid handles and writeback failures.

### Loop field last-use optimization

The compiler plans owned record-field transfers separately for a loop update
and its final yield: the latter observes the replacement state, rather than the
previous iteration. Existing aliases and overlapping call borrows still force
copy-on-write when needed. This changes no language semantics or runtime ABI.
Linux x86 state storage is page-aligned for BSS-only ELF loader compatibility;
other supported target layouts retain their previous alignment.
