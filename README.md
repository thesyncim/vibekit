# vibekit

Zero-cgo Go 1.27 data-structure, codec, scanning, OS/IO, and concurrency primitives extracted from [VibeDB](https://github.com/thesyncim/vibedb).

- **Zero cgo**, minimal pure-Go dependency (`golang.org/x/sys` for low-level OS syscalls in `filelock`, `holepunch`, `iouring`, `netpoll`, `pageio`, `runtimeopt`, and `suspendclock`). Most packages are zero-`unsafe`; `binaryblit` (`BytesOverlap`), `serviceerrors` (`ErrorTreeAcyclic`), `holepunch` (Darwin `F_PUNCHHOLE`), `iouring` (Linux `io_uring` UAPI/mmap), and SIMD `pagechecksum` (`archsimd` loads) isolate minimal pure-Go `unsafe` behind narrow bounds-checked helpers.
- **Go 1.27 SIMD**: optional `GOEXPERIMENT=simd` acceleration via `simd/archsimd` on `amd64` (AVX2, exiting via `archsimd.ClearAVXUpperBits()`) and `arm64` (NEON), with pure-Go fallbacks everywhere else.
- **Zero-GC hot paths**: pointer-free flat hash tables, SWAR byte-keyed arenas, adaptive bitmaps, MVCC visibility bitsets, ordered key codecs, and zero-allocation numeric/text helpers.

## Install

```bash
go get github.com/thesyncim/vibekit@v0.11.0
```

Requires Go 1.27 or newer.

## Documentation

- [Documentation Index](docs/README.md)
- [Architecture](docs/architecture.md) — memory layouts, SIMD dispatch, `ClearAVXUpperBits()`, concurrency contracts
- [API Reference](docs/api.md) — exported surface across all 55 packages
- [Testing & Benchmarks](docs/testing.md) — `-race`, `-tags bufpoison`, `GOEXPERIMENT=simd`, fuzz targets, cross-builds

## Packages

| Package | Description | SIMD (`GOEXPERIMENT=simd`) |
| --- | --- | --- |
| [`binaryblit`](docs/api.md#binaryblit) | Zero-alloc columnar PostgreSQL binary DataRow serializer with AVX2/NEON LE→BE swap, field-framing SIMD kernels, and `BytesOverlap` slice-range check | `amd64`, `arm64` |
| [`bitmap`](docs/api.md#bitmap) | Pointer-free 64K-doc adaptive Array/Run/Bitmap container with VBM1 CRC-32C codec and dense ops | `amd64`, `arm64` |
| [`bufpoison`](docs/api.md#bufpoison) | Optional buffer-poisoning helper (`Pattern = 0xDB`) enabled under `-race` or `-tags bufpoison` | — |
| [`bytemap`](docs/api.md#bytemap) | Pointer-free 8-way SWAR hash table, `BytesTable`, `Set`, and `OrderedSlab` keyed by `[]byte`, with pluggable `ArenaBackend`/`ArenaRegion` | — |
| [`coremesh`](docs/api.md#coremesh) | Lock-free `SPSC`, Vyukov `MPSC` ring buffers, and N×N `Mesh` for cross-core message passing | — |
| [`cores`](docs/api.md#cores) | Processor count helpers for partitioning parallel work and reserving event-loop procs | — |
| [`cpufeatures`](docs/api.md#cpufeatures) | Zero-alloc runtime SIMD/ISA feature detection (`simd/archsimd` under `GOEXPERIMENT=simd`, `x/sys/cpu` fallback) and atomic test overrides | `amd64`, `arm64` |
| [`cpuwait`](docs/api.md#cpuwait) | Bounded CPU spin-wait `Backoff` and `PAUSE`/`YIELD` assembly hints falling back to `runtime.Gosched` | — |
| [`crc32c`](docs/api.md#crc32c) | Shared Castagnoli CRC-32C table and checksum helpers | — |
| [`delta`](docs/api.md#delta) | Sparse MVCC visibility-delta bitset with MVB1 CRC-32C framing and clean-leaf `ScanSum` kernel | `amd64`, `arm64` |
| [`fastconv`](docs/api.md#fastconv) | Zero-allocation numeric formatting/parsing, calendar, and SWAR byte-scanning helpers (used by `orderedkey`) | — |
| [`filelock`](docs/api.md#filelock) | Single-writer advisory file locking (`flock` / `LockFileEx`) with weak-identity in-process registry and bounded contention waiting | — |
| [`filterset`](docs/api.md#filterset) | Flat, dense-ordinal `uint64` bitset with O(1) cached popcount and word-level window probes | `amd64`, `arm64` |
| [`flatmap`](docs/api.md#flatmap) | Pure-Go, zero-`unsafe` open-addressed integer hash table, set, and inline 8-element `SmallSet` | — |
| [`freeext`](docs/api.md#freeext) | Durable free-space extent tracking, zero-alloc 64-way `FreeExtentIndex`, chained segment-index pages, and bounded image-plus-delta free-log replay | — |
| [`germanstr`](docs/api.md#germanstr) | 16-byte Umbra/DuckDB-style inline-prefix string handle and SIMD/SWAR `TextIndex` search | `amd64`, `arm64` |
| [`histcheck`](docs/api.md#histcheck) | Pure-Go transactional history checker for linearizability, snapshot consistency, and serializability (Adya G1a/G2) with self-contained HLC `Timestamp` | — |
| [`holepunch`](docs/api.md#holepunch) | Bounded, fair three-source sparse-file deallocation scheduler (`fallocate` / `F_PUNCHHOLE`) with completion tracking, partial extents, and backoff | — |
| [`hyperexec`](docs/api.md#hyperexec) | L1/L2-resident radix-partitioned, morsel-parallel vectorized int64 hash join and GROUP BY engine with cooperative yielding | — |
| [`iouring`](docs/api.md#iouring) | Bounded single-owner pure-Go Linux `io_uring` ring for fixed writes, vectored durable writes, arena reads, fsync, poll, timeout, and `msg_ring` | — |
| [`joinbloom`](docs/api.md#joinbloom) | Blocked 256-bit Bloom filter for hash joins with SIMD batch insert/probe/select kernels | `amd64`, `arm64` |
| [`keyhash`](docs/api.md#keyhash) | Deterministic zero-allocation SipHash-1-3 64-bit keyed document-key hash | — |
| [`netpoll`](docs/api.md#netpoll) | Low-latency adaptive non-blocking socket polling wrapper for plain `*net.TCPConn` / `*net.UnixConn` | — |
| [`nodemem`](docs/api.md#nodemem) | Finite node memory plan, 16-stripe lock-free share ledger, statement reservation/shedding, and pluggable `OffHeapStats` hook | — |
| [`orderedkey`](docs/api.md#orderedkey) | Order-preserving byte encoding/decoding for typed JSON scalars with fail-closed decode | — |
| [`pagechecksum`](docs/api.md#pagechecksum) | Castagnoli CRC-32C page checksums with AVX-512 VPCLMULQDQ, AVX PCLMULQDQ, and ARM64 PMULL SIMD acceleration | `amd64`, `arm64` |
| [`pageio`](docs/api.md#pageio) | OS-level file preallocation, PostgreSQL-aligned WAL durability sync, and reusable `WriteBuffer` | — |
| [`pgcopy`](docs/api.md#pgcopy) | PostgreSQL COPY command parser, BINARY framing/decoders, SWAR TEXT/CSV scanners, epoch-2000 date/timestamp formatters, and zero-alloc `ColumnarStage` | — |
| [`pgproto`](docs/api.md#pgproto) | PostgreSQL v3.0 wire vocabulary, SQLSTATE `Error`, bounded `Reader`, sticky-error `Fields` cursor, `FrontendMessage` decoder, and zero-copy `BindView` | — |
| [`pgscan`](docs/api.md#pgscan) | Cancelable PostgreSQL SQL lexical scanner, multi-statement iterator, and offset-preserving `$n`→`?` parameter rewriter | — |
| [`pgscram`](docs/api.md#pgscram) | Pure-Go RFC 5802 / RFC 7677 SCRAM-SHA-256 server state machine with `saslprep` normalization and constant-time mock verification | — |
| [`pgstat`](docs/api.md#pgstat) | Bounded `pg_stat_statements`-style SQL execution registry with streaming zero-alloc FNV-1a normalizer and 128-byte padded 16-stripe counters | — |
| [`pgv3enc`](docs/api.md#pgv3enc) | Zero-allocation PostgreSQL v3 DataRow (`'D'`), `WireOp`, numeric, temporal, bytea, bpchar, and UUID wire encoding/decoding helpers built on `fastconv`, `pgproto`, and `textscan` | — |
| [`processprofile`](docs/api.md#processprofile) | Opt-in local CPU and execution-trace flight recorder controlled by environment variables | — |
| [`qutil`](docs/api.md#qutil) | Shared query execution utilities: cooperative `CancelFlag`, RFC 8259 `Number`, cached RE2 regex metadata, and budget/cardinality errors | — |
| [`ratelimit`](docs/api.md#ratelimit) | Lock-free GCRA `Limiter`, blocking `Bandwidth` token bucket, and exponential `RetryPolicy` | — |
| [`reactor`](docs/api.md#reactor) | Zero-`unsafe` event-loop primitives: power-of-2 `Ring` byte buffer, Linux epoll / BSD kqueue `Poller`, and single-descriptor socket `Waiter` | — |
| [`resourceguard`](docs/api.md#resourceguard) | Lock-free memory/disk watermark admission control, cgroup/RLIMIT_NOFILE startup guards, and pluggable `OffHeapMappedBytes` hook | — |
| [`resultformat`](docs/api.md#resultformat) | Dependency-free compile-time-verified registry for fixed replicated completion grammar identifiers | — |
| [`rowlock`](docs/api.md#rowlock) | SQL row-lock strength conflict matrix, wait modes, lease TTL, and acquisition bitmaps | — |
| [`runtimeopt`](docs/api.md#runtimeopt) | Opt-in Linux CPU affinity thread pinning and `GOMEMLIMIT`/`GOGC` tuning helpers | — |
| [`saslprep`](docs/api.md#saslprep) | Pure-Go RFC 4013 SASLprep (RFC 3454) normalization with zero-alloc ASCII fast path | — |
| [`sequence`](docs/api.md#sequence) | SQL sequence options, bounds/cycling state machine, batched store reservation, and session `currval`/`lastval` tracking | — |
| [`serviceerrors`](docs/api.md#serviceerrors) | Error-tree pruning (`Without`) and cycle detection (`ErrorTreeAcyclic`, zero-alloc linear fast path) preserving real failures while filtering expected shutdown causes | — |
| [`settings`](docs/api.md#settings) | Typed GUC run-time settings registry with unit parsing, zero-alloc case-insensitive lookup, and layered precedence catalog | — |
| [`storekey`](docs/api.md#storekey) | Immutable persistent 32-way hash trie with compact pointer-free `Location` leaves and path-copied updates | — |
| [`suspendclock`](docs/api.md#suspendclock) | Suspend-aware elapsed clock (`CLOCK_BOOTTIME` on Linux, `CLOCK_MONOTONIC_RAW` on Darwin) | — |
| [`swissagg`](docs/api.md#swissagg) | Pointer-free 16-way SwissTable int64 GROUP BY / DISTINCT aggregator with SIMD control-byte probing and `hyperexec` radix dispatch | `amd64`, `arm64` |
| [`systemkey`](docs/api.md#systemkey) | Dependency-free compile-time-verified registry of contiguous 16-prefix hidden keyspace blocks | — |
| [`tablename`](docs/api.md#tablename) | Reversible canonical hex filename encoding/decoding for logical table names with case-alias detection | — |
| [`telemetry`](docs/api.md#telemetry) | Lightweight OpenTelemetry tracing with W3C Trace Context, binary RPC propagation, zero-alloc disabled spans, and async OTLP/HTTP JSON exporter | — |
| [`textscan`](docs/api.md#textscan) | Read-only byte scanners, escape handling, and ASCII primitives | `amd64`, `arm64` |
| [`topk`](docs/api.md#topk) | Total-order specs, `EpochSeen` deduplication, bounded heap helpers, and cancelable in-place `TopNFunc` | — |
| [`txnmarker`](docs/api.md#txnmarker) | File-backed single-writer transaction decision log (`txn.vtm`) with alternating CRC-32C headers, strict sealed-capacity allocation, and crash-point fault injection | — |
| [`vecbatch`](docs/api.md#vecbatch) | Pointer-free 1,024-row columnar vectors, selection masks, arithmetic, filter, and sum kernels | `amd64`, `arm64` |

## Benchmarks

The [reactor handoff](docs/testing.md#reactor-socket-ownership) takes a
median 1.44 µs per one-byte exchange on an established socket, with
0 B/op and 0 allocs/op across five 250 ms samples on Apple M4 Max
(`darwin/arm64`, Go 1.27.0, four processors). Socket setup is separate.

Measured on **Apple M4 Max** (`darwin/arm64`, `go1.27.0`, `GOEXPERIMENT=simd`, `-benchtime=250ms`, `-benchmem`). Reproduce with the command in [docs/testing.md](docs/testing.md#benchmarks).

| Benchmark | `vibekit` | Baseline | Allocs (`vibekit` vs baseline) |
| --- | --- | --- | --- |
| `flatmap` N4096 `GetHit` vs Go map | `2.520 ns/op` | `4.789 ns/op` | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `flatmap` N4096 `Range` vs Go map | `2,345 ns/op` | `32,215 ns/op` | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `flatmap` N16384 `GetHit` vs Go map | `4.996 ns/op` | `15.93 ns/op` | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `flatmap` N16384 `Range` vs Go map | `11,083 ns/op` | `114,529 ns/op` | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `bytemap` `BytesTable/Put` vs Go `map[string]string` | `21,480 ns/op` | `34,503 ns/op` | `5 B/op, 0 allocs` vs `131,153 B/op, 2,053 allocs` |
| `bytemap` `BytesTable/ResetReuse` vs Go map | `25,769 ns/op` | `34,506 ns/op` | `0 B/op, 0 allocs` vs `49,152 B/op, 2,048 allocs` |
| `bytemap` N4096 `TableU64/PutUpdate` vs Go map (`[]byte`) | `35.05 ns/op` | `73.61 ns/op` | `0 B/op, 0 allocs` vs `24 B/op, 1 alloc` |
| `bytemap` N4096 `TableU64/ResetAndRefill` vs Go map (`[]byte`) | `82,696 ns/op` | `201,434 ns/op` | `0 B/op, 0 allocs` vs `98,306 B/op, 4,096 allocs` |
| `bitmap` `Dense/AndAny` (1,024 words) | `1,020 ns/op` | — | `0 B/op, 0 allocs` |
| `bitmap` `Dense/AndNot` (1,024 words) | `1,045 ns/op` | — | `0 B/op, 0 allocs` |
| `bitmap` `Dense/Or` (1,024 words) | `1,167 ns/op` | — | `0 B/op, 0 allocs` |
| `delta` `MVB1_ScanSum_1M_1pct_dirty` vs 24B/row header | `1,261,751 ns/op` (`32 hdr-B`, `5,728 tot-mvcc-B`) | `6,267,618 ns/op` (`24,000,000 hdr-B`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `filterset` `and_1M` SIMD vs scalar | `11,775 ns/op` (`22,263 MB/s`) | `38,229 ns/op` (`6,857 MB/s`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `filterset` `or_1M` SIMD vs scalar | `5,816 ns/op` (`45,076 MB/s`) | `27,855 ns/op` (`9,411 MB/s`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `filterset` `equal_1M` SIMD vs scalar | `2,070 ns/op` (`126,620 MB/s`) | `6,756 ns/op` (`38,804 MB/s`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `filterset` `popcount_1M` SIMD vs scalar | `2,095 ns/op` (`62,557 MB/s`) | `5,437 ns/op` (`24,109 MB/s`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `orderedkey` `EncodeInteger` | `14.37 ns/op` | — | `0 B/op, 0 allocs` |
| `orderedkey` `DecodeInteger` | `17.90 ns/op` | — | `0 B/op, 0 allocs` |
| `orderedkey` `EncodeStringShort` | `3.534 ns/op` | — | `0 B/op, 0 allocs` |
| `orderedkey` `EncodeComposite3` | `20.50 ns/op` | — | `0 B/op, 0 allocs` |
| `histcheck` `CheckHistory` | `211,082 ns/op` | — | `116,408 B/op, 892 allocs` |
| `histcheck` `CheckSerializable` | `41,521 ns/op` | — | `22,320 B/op, 161 allocs` |
| `histcheck` `LinearizeKeyOverlap` | `10,918 ns/op` | — | `3,568 B/op, 40 allocs` |
| `telemetry` `StartSpanDisabled` | `27.80 ns/op` | — | `0 B/op, 0 allocs` |
| `telemetry` `StartSpanSampled` | `977.6 ns/op` | — | `568 B/op, 6 allocs` |
| `telemetry` `ParseTracestate/canonical` | `805.8 ns/op` | — | `0 B/op, 0 allocs` |
| `telemetry` `ParseTracestate/padded` | `932.9 ns/op` | — | `64 B/op, 1 alloc` |
| `keyhash` `KeyHashBytes/8B` | `60.50 ns/op` (`132.24 MB/s`) | — | `0 B/op, 0 allocs` |
| `keyhash` `KeyHashBytes/32B` | `96.44 ns/op` (`331.81 MB/s`) | — | `0 B/op, 0 allocs` |
| `keyhash` `KeyHashBytes/128B` | `305.5 ns/op` (`419.01 MB/s`) | — | `0 B/op, 0 allocs` |
| `keyhash` `KeyHashBytes/1024B` | `2,819 ns/op` (`363.27 MB/s`) | — | `0 B/op, 0 allocs` |
| `pagechecksum` `Checksum/256B` vs `crc32c` | `88.64 ns/op` (`2,887.99 MB/s`) | `167.9 ns/op` (`1,524.41 MB/s`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `pagechecksum` `Checksum/1024B` vs `crc32c` | `279.8 ns/op` (`3,660.00 MB/s`) | `1,063 ns/op` (`963.45 MB/s`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `pagechecksum` `Checksum/4096B` vs `crc32c` | `706.7 ns/op` (`5,796.28 MB/s`) | `6,209 ns/op` (`659.68 MB/s`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `pagechecksum` `Checksum/65536B` vs `crc32c` | `21,087 ns/op` (`3,107.93 MB/s`) | `111,477 ns/op` (`587.89 MB/s`) | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `binaryblit` `fixed_4col/binary_blit` vs text `strconv` | `4,707 ns/op` | `71,047 ns/op` | `0 B/op, 0 allocs` vs `0 B/op, 0 allocs` |
| `binaryblit` `mixed_5col_nulls/binary_blit` | `25,990 ns/op` | — | `0 B/op, 0 allocs` |
| `binaryblit` `swap_int32_1000` (SIMD) | `218.8 ns/op` (`18,281.71 MB/s`) | — | `0 B/op, 0 allocs` |
| `binaryblit` `swap_int64_1000` (SIMD) | `414.8 ns/op` (`19,284.76 MB/s`) | — | `0 B/op, 0 allocs` |
| `binaryblit` `frame_int32_1000` (SIMD) | `344.4 ns/op` (`23,228.36 MB/s`) | — | `0 B/op, 0 allocs` |
| `binaryblit` `frame_int64_1000` | `1,202 ns/op` (`9,987.02 MB/s`) | — | `0 B/op, 0 allocs` |

## Testing

```bash
go vet ./...
go test -race -count=1 ./...
GOEXPERIMENT=simd go test -count=1 ./...
go test -tags bufpoison -count=1 ./bufpoison
```

## Notes

- Off-heap memory allocation lives in [`github.com/thesyncim/vibemem`](https://github.com/thesyncim/vibemem). `bytemap` defines the minimal `ArenaBackend` and `ArenaRegion` interfaces so callers can plug in off-heap or tracked heap arenas without adding any dependency here.

## License

MIT — see [LICENSE](LICENSE).
