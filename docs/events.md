# Bounded broadcast events

`std:events` is a C-free, HTTP-independent broadcast channel backend. Initialize
it once before forking workers:

```neo
let initialized=events_configure(16,128,4096) in
check initialized.ok in
let channel=event_channel("jobs") in
let published=event_publish(channel,"completed","{\"job\":42}",stamp) in
let batch=event_read(channel,0,4) in
...
```

Configuration selects maximum channels, retained messages per channel and JSON
payload bytes. Bounds are 1–64 channels, 1–1,024 messages and 64–8,192 bytes,
with the mapping capped at 64 MiB. Anonymous shared memory contains no private
heap pointers. The runtime preserves its mapping across `process_fork` and HTTP
worker forks. It lasts until the server family exits; it is not durable or
shared with independently launched processes.

Names are 1–48 ASCII alphanumeric bytes or `.`, `:`, `_`, `-`. Event names
starting `neokit-` are reserved for subscription control messages. Payloads are
validated JSON. `event_publish` returns the new monotonically increasing sequence
or an explicit error. `event_publish_once(channel,event,json,stamp,key)` ignores
positive producer keys no newer than the last committed producer key, returning
the current sequence without another publication. Use monotonically increasing
keys; `event_last_key` offers a cheap atomic producer check.

`event_read(channel,after,limit)` copies up to four messages after a cursor. Its
`EventBatch` reports an epoch, latest/oldest sequence, reset flag and typed
`EventMessage` values (`sequence`, `stamp`, `event`, `json`). Returned values are
independent copies: later ring overwrites do not mutate them. `event_latest`
returns at most the latest message. A cursor older than retention or ahead of
the channel returns a reset plus the latest available message. Applications
using incremental deltas must recover from an authoritative snapshot.

Short shared try-locks serialize registry changes and channel copy/publication.
They never wait: EAGAIN means retry later. No application callback executes
under a lock. A process crashing inside a locked operation leaves that channel
unavailable until restart; robust lock-owner recovery is outside this profile.
HTTP worker shutdown, ordinary task cancellation and subscriber disconnects do
not interrupt a locked operation, which contains only bounded synchronous work.

The generic `std:http_async` functions `http_async_response`,
`http_async_resume`, and `http_async_close` stream byte responses through short
event/timer callbacks, with owned captures, disconnect cleanup and shutdown deadlines.
Callbacks may emit at most 48 KiB per turn and must return promptly without
blocking waits. They allocate no fiber stack. Socket/database waits belong in
ordinary cooperative tasks, which can publish when their I/O completes.

`std:sse` contains both incremental SSE decoding and the shared server encoder.
The optional HTTP-server package imports this encoder instead of maintaining a
second protocol implementation. NeoKit builds channel authorization, stream
routes and browser subscriptions on these reusable primitives.

`tests/fixtures/events.neo` checks fork sharing, byte/value isolation, deduplication,
rollover/reset and UTF-8 framing. NeoKit's independent protocol tests exercise
HTTP authentication, framing, replay, heartbeat, cancellation, backpressure and
graceful shutdown on macOS and static ARM64 Linux.

## Publish-triggered delivery

`event_watch(channel, sequence)` arms the current short HTTP continuation against
that channel version. Publication commits the ring, releases the lock, and signals
the pre-fork worker notification sockets. The HTTP executor dispatches changed
subscriptions when those sockets become readable. Registering after a racing
publication marks the continuation ready immediately. `event_watch_unlock` is
used after read contention; the lock owner wakes registered waiters on release.
No periodic timer reads the channel. Timer deadlines are reserved for heartbeat
and connection renewal; neither requires a data read.

Pending output resumes through socket write readiness. The continuation's cached
HTTP slot is revalidated after Linux compaction, preventing a moved connection
from using its old slot. `event_read_count` and `http_async_callback_count` provide
process-local diagnostics for idle/wakeup tests.

`std:timer` supplies bounded process-owned interval callbacks. An interval started
before the HTTP server starts runs in worker zero only: the serving process
itself with one worker; with more, the first forked worker, which adopts it
under the same handle (a replacement worker zero starts it again from the
original registration). Other workers and other forked children forget the
registry. The HTTP executor drives it, or a standalone program can use
`timer_poll`. These timers produce application data independently of subscribers;
they are not subscription polling. Stop explicit timer handles with
`timer_interval_stop`; HTTP shutdown stops all intervals before draining.
There are at most 16 intervals per process, each with a copied capture of at
most 16 KiB and an interval from 1 ms to 24 hours. They coalesce missed ticks
and do not overlap callback execution. `timer_poll(0..120000)` supports a
standalone event loop. These callbacks must remain short and nonblocking;
cooperative tasks handle database/network waits and publish their completed work.

## Prepared event streams and retained continuation state

`std:event_stream` composes the existing event bus, SSE encoder and short HTTP
continuations. `event_stream_frame(channel, epoch, message)` returns a prepared
HTTP chunk for the event, with the same `epoch.sequence` cursor. Encoding is
cached per worker; keys include the channel, epoch, sequence and exact event/data
bytes. A miss validates/encodes the frame, while another subscriber can reuse
it. Evicted replay entries are encoded again when needed.

`std:http_async` provides these independently reusable foundations:

- `HttpAsyncState` contains eight `i64` words owned by a callback. Get/set it with
  `http_async_state_get/set`; the words survive callback turns and start at zero
  on admission/slot reuse. They do not serialize through the byte capture.
  This is fixed scalar state, not arbitrary heap-record capture. The existing
  owned byte capture remains available for immutable application data.
- `http_async_prepare(bytes)` creates an opaque `HttpAsyncFrame` with bounded
  chunk framing. Its payload may contain up to 49,152 bytes.
- `http_async_frame_find/remember` maintain at most 64 prepared frames per
  process. A key has a numeric namespace/version/epoch and two exact byte keys
  totaling at most 16 KiB. Wire bytes are limited to 49,184 per entry. Use a
  distinct application namespace; positive channel IDs are used by the event
  adapter. Remembering an already cached frame returns that reference unchanged.
  The cache is bounded live storage; allocator rounding/free-block retention
  can exceed the sum of logical entry lengths.
- `http_async_send_frame(frame, wake)` is returned directly from a short
  callback. It writes the immutable frame synchronously without allocating an
  intermediate response packet. A partial/would-block write copies the unsent
  suffix into connection-owned storage before returning. Socket readiness then
  drives output, preserving the existing output/deadline bounds.
- Cached frames use PID/generation-checked tokens. An evicted token or a token
  inherited by a child cannot access a reused allocation; sending it closes
  safely. Use `http_async_frame_valid` to check a retained token, or
  `http_async_frame_payload` to obtain an owned copy that survives eviction.
  Callbacks must not yield or block while preparing/sending a frame.
- `http_async_send_bytes` combines preparation and a direct send for uncommon
  output. Existing `http_async_yield/resume/finish/close` packets still work;
  return exactly one send/result per callback turn.

Callback admission/removal now uses a free list and a dense active vector.
Tick/timeout processing walks active callbacks instead of all 2,048 capacity
slots. Swap removal keeps the moved callback's position correct; connection
ownership is still revalidated after Linux compaction. Empty legacy captures
are retained without a new allocation on every turn.

`tests/fixtures/prepared_frames.neo` verifies keys, bounded storage, value
isolation, eviction/generation checks and fork ownership (case
`prepared-frame-cache`). The `prepared-frames` case in `tests/network.neo.toml`
(driver `tests/drivers/prepared_frames.neo`) checks retained state/slot reset,
direct writes, a callback whose next wake passes during its own work, four
backpressured 4 MiB responses across eviction, responsive fast requests and
disconnect/shutdown cleanup with one and two workers.

## Bounded byte queues and HTTP

Use a queue for one ordered consumer when dropping an old message would
be incorrect. Each queue reserves a channel slot from `events_configure`.
That slot stays dedicated to queues and can be reused after release. The
configured byte limit applies to each message, including binary data.
Broadcast channels retain their existing replay behaviour.

1. Call `events_configure` once. For producers forked before the HTTP
   server, call `events_prepare_workers(count)` before that fork. This
   selects the worker count and creates the notification sockets they will
   inherit. Keep that count unchanged and enable asynchronous callbacks
   with `http_server_options(grace_ms,true)`.
2. Check the result of `event_queue_open()`. Pass its positive value only
   to trusted processes in this family. `event_queue_from_id(value)`
   reconstructs the handle. IDs are generation checked and predictable.
   Applications must separately authorize access to streams.
3. `event_queue_try_send` accepts a complete message or returns an error.
   Retry code 11 later with the same bytes. This means the queue is full
   or busy. Never wait in a request handler. Code 90 means oversize.
   `event_queue_close` drains buffered data. `event_queue_cancel` discards it.
   Both operations can also return 11 during contention.
4. Return the bytes from a successful
   `http_async_queue(response,queue,cancelled,deadline)`. Use a 200
   WebResponse and a monotonic deadline within 120 seconds. Admission
   transfers the queue to the response. On failure release the unbound
   queue. A successful stream sends raw payloads as HTTP chunks. Supply
   any application framing, such as newlines, in the payload. Zero-length
   messages produce no bytes. Cancellation or graceful shutdown sends
   the supplied terminal bytes (at most 16 KiB). Deadlines and broken
   connections can end the stream without a terminal record.
5. The worker watches publications and drains one message per callback
   when writable. It retires the lease on completion, disconnect or timeout.
   A stale send fails with code 9. To consume outside HTTP, use
   `event_queue_try_receive` (11 empty or busy, 32 drained, 125 cancelled)
   and then `event_queue_release`. Use a single consumer. This volatile
   queue provides no durable delivery or automatic recovery from a process
   killed while holding its lock.

### Reusing HTTP/1.1 connections after queue responses

To opt in, call `http_server_queue_keep_alive(grace_ms)` from
`std:http_async` in place of `http_server_options(grace_ms,true)` before
serving. Check its result. Continue to return the successful
`http_async_queue` response bytes unchanged. The original options retain
close-after-stream behavior. Other asynchronous response helpers are
unaffected.

After the producer closes and the queue drains, the worker sends the
terminal chunk, retires the lease and accepts the next request. It buffers
early pipelined input up to the normal request buffer limit and dispatches
it in order. The client must consume the complete chunked response before
reusing the connection. A cancellation or shutdown can close a stream
even if its initial header advertised keep-alive. A deadline or disconnect
can truncate it. Never reuse a connection with an incomplete response.

HTTP/1.0, HEAD, CONNECT and requests with a close or upgrade connection
token are excluded from queue reuse. On Linux, workers using this option
use one receive at a time with io_uring. This avoids losing pipelined input
when transferring a socket to the asynchronous readiness loop.

[The two-worker fixture](../tests/fixtures/queue_server.neo) demonstrates
waking a stream from a producer forked before startup. The
[driver](../tests/drivers/async_queue.neo) keeps two streams open while
checking backpressure, a separate control request and cancellation.
