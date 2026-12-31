# Architecture

`vibekit` contains 55 pure-Go leaf packages targeting Go 1.27 with three strict module invariants:

1. **Zero cgo**: no cgo imports anywhere in the module.
2. **Zero `unsafe`**: no `unsafe` imports in production or test code.
3. **Minimal dependency surface**: standard library plus `golang.org/x/sys` for low-level Unix/Linux/Darwin syscalls (`netpoll`, `pageio`, `runtimeopt`, and `suspendclock`).

## Package Dependency Graph

```text
orderedkey ──► fastconv
pgcopy     ──► fastconv, pgproto, pgscan, textscan
pgscram    ──► pgproto, saslprep
pgstat     ──► pgscan
pgv3enc    ──► fastconv
bitmap     ──► crc32c
delta      ──► crc32c
coremesh   ──► cpuwait
histcheck  ──► bytemap
netpoll    ──► cpuwait, cores, golang.org/x/sys/unix
nodemem    ──► cpuwait
pageio     ──► golang.org/x/sys/unix
resourceguard ─► nodemem, golang.org/x/sys/unix
runtimeopt ──► golang.org/x/sys/unix
settings   ──► bytemap
suspendclock ─► golang.org/x/sys/unix
telemetry  ──► bytemap
hyperexec  ──► cores
swissagg   ──► hyperexec
topk       ──► qutil
freeext    ──► crc32c, holepunch
reactor    ──► golang.org/x/sys/unix
txnmarker  ──► crc32c, pageio, golang.org/x/sys/unix
```

`binaryblit`, `bufpoison`, `bytemap`, `cores`, `cpufeatures`, `cpuwait`, `crc32c`, `fastconv`, `filterset`, `flatmap`, `germanstr`, `joinbloom`, `pgproto`, `pgscan`, `processprofile`, `qutil`, `ratelimit`, `resultformat`, `rowlock`, `saslprep`, `sequence`, `serviceerrors`, `storekey`, `systemkey`, `tablename`, `textscan`, and `vecbatch` have zero internal or external package dependencies (note `cpufeatures` uses `golang.org/x/sys/cpu` on non-SIMD fallback paths).

Off-heap memory management is intentionally out of scope (`github.com/thesyncim/vibemem`). `bytemap` exposes the minimal `ArenaBackend` and `ArenaRegion` interfaces, `nodemem` exposes `SetOffHeapStats(func() OffHeapStats)`, and `resourceguard` exposes `SetOffHeapMappedBytes(func() uint64)` so callers can plug in off-heap or tracked heap arenas without introducing a dependency.

## Memory Layouts & Zero-GC Design

| Package | Primary Structure | Layout & Pointer-Scan Profile |
| --- | --- | --- |
| `bitmap` | `Bitmap`, `Arena` | 64K-doc (`ChunkSize = 65536`, `ChunkWords = 1024`) adaptive containers: `ChunkArray` (`uint16` sorted IDs up to `MaxArrayCard = 4096`), `ChunkBitmap` (1,024-word / 8 KiB dense bitset), `ChunkRun` (packed `uint32(start) \| uint32(end-start)<<16` ranges). Scalar `ChunkMeta` descriptors live in flat slabs with zero GC pointers. |
| `bytemap` | `Table[V]`, `BytesTable`, `Set`, `OrderedSlab` | 8-way carry-free SWAR hash groups co-locating an 8-byte control word with 8 compact entries (`off uint32`, `len uint32`). Keys (and values in `BytesTable`) live in contiguous `[]byte` arenas addressed by `uint32` offsets (4 GiB - 1 limit, `ErrArenaOverflow`). Eliminates `string([]byte)` allocations and GC pointer scans over keys. |
| `delta` | `MVCCBitset` | Clean leaves store 1 `allVisible` bit per `MVBLeafRows = 4096` rows (0.000244 bits/row). Only dirty leaves allocate compact 64-row block masks and undo delta chains. `AdvanceHorizon(oldestActiveTS)` reclaims obsolete deltas inline without background goroutines. All hot slices are pointer-free. |
| `filterset` | `FilterSet` | Flat `[]uint64` dense-ordinal bitset with O(1) cached popcount. Trailing bits beyond `MaxOrd()` are always maintained as zero so word-level scans, equality, and popcounts avoid per-probe masking. |
| `flatmap` | `Table[K, V]`, `Set[K]`, `SmallSet[K]` | Power-of-two open-addressed tables with tombstone-free backward-shift deletion. `Table` pairs a flat entry slice with an occupancy bitset (skipping 64 empty slots per word during `Range`). `Set` uses zero-sentinel probing plus `hasZero`. `SmallSet` holds 8 elements inline with zero heap allocation and spills to `Set` on the 9th distinct insert. |
| `orderedkey` | Append-style encoder / decoder | Canonical base-100 packed mantissa digits (`00..99` mapped to `1..100` with `0x00` terminator for positive ascending; bitwise-complemented `254..155` with `0xFF` terminator for negative). Strings terminate with `0x00 0x00` and escape embedded `0x00` as `0x00 0xFF`. Finite JSON numbers never pass through `float64`. |

## Wire Framing & Fail-Closed Validation

- `bitmap`: **VBM1** binary format (`MarshalAppend` / `Unmarshal` / `UnmarshalInto`), authenticated with Castagnoli CRC-32C via `crc32c`. Any truncation, overflow, or checksum mismatch returns `ErrCorrupt` and resets `dst` on `UnmarshalInto`.
- `delta`: **MVB1** binary format (`MagicMVB1 = 0x3142564d`, `MarshalInto` / `OpenMVCCBitset`), authenticated with Castagnoli CRC-32C via `crc32c`. Corruption returns `ErrCorruptMVB1`.
- `orderedkey`: `DecodeComponent` and `AscendingNumberEnd` reject truncated, non-canonical, and malformed frames without panicking or reading out of bounds.

## Go 1.27 SIMD Acceleration (`simd/archsimd`)

Four packages ship optional Go 1.27 SIMD kernels selected strictly at compile time via build tags and guarded at runtime on `amd64` with `archsimd.X86.AVX2()`:

- `amd64`: `//go:build go1.27 && !go1.28 && goexperiment.simd && amd64`
- `arm64`: `//go:build go1.27 && !go1.28 && goexperiment.simd && arm64`
- Fallback: `//go:build !(go1.27 && !go1.28 && goexperiment.simd && (arm64 || amd64))`

| Package | Accelerated Kernels | Dispatch Mechanism | `amd64` AVX2 Cleanup |
| --- | --- | --- | --- |
| `binaryblit` | `blitSwapInt32LEToBE`, `blitSwapInt64LEToBE`, `blitFrameInt32LEToFields`, `blitFrameInt64LEToFields` | Build-tagged package functions | `archsimd.ClearAVXUpperBits()` on exit |
| `bitmap` | `andAny`, `andNot`, `orWords` | Build-tagged package functions | `archsimd.ClearAVXUpperBits()` on exit |
| `delta` | `sumVisible` (clean-leaf `ScanSum`) | Build-tagged package function | `archsimd.ClearAVXUpperBits()` on exit |
| `filterset` | `andWords`, `orWordsCommon`, `andNotCommon`, `popcountWords`, `anyNonZero`, `equalWords` | `init()` installs `AVX2` or `NEON` function pointers (`simd_dispatch_simd.go`) | `archsimd.ClearAVXUpperBits()` on exit |
| `textscan` | `FindJSONEscape`, `FindEither`, `FindNonASCII` | Build-tagged exported functions | `archsimd.ClearAVXUpperBits()` on exit |

Every `amd64` AVX2 kernel calls `archsimd.ClearAVXUpperBits()` before returning (including early returns) to eliminate AVX-to-SSE transition penalties when executing alongside scalar Go code.

## Buffer Poisoning (`bufpoison`)

`bufpoison.Fill(b)` overwrites `b[:cap(b)]` with `Pattern = 0xDB` (invalid UTF-8, invalid JSON, unlikely valid length) when `Enabled` is `true`:

- `race || bufpoison` (`enabled.go`): `Enabled = true`.
- `!race && !bufpoison` (`disabled.go`): `Enabled = false` (`Fill` compiles to a no-op).

## Platform Build Tags & OS Primitives

| Package | Build Tags / Files | Platform Behavior |
| --- | --- | --- |
| `cpuwait` | `amd64`, `arm64`, `!amd64 && !arm64` | Assembly `PAUSE` (`amd64`) / `YIELD` (`arm64`) hints; pure-Go fallback elsewhere. |
| `netpoll` | `unix`, `!unix` | Adaptive non-blocking socket polling via `SyscallConn` and `golang.org/x/sys/unix` on Unix; identity wrapper on `!unix`. |
| `pageio` | `darwin`, `linux`, `!darwin && !linux` | `F_FULLFSYNC` / `F_BARRIERFSYNC` / `F_PREALLOCATE` on Darwin; `fdatasync` / `fsync` / `fallocate` on Linux; `os.File.Sync` / `Truncate` / no-op prealloc elsewhere. `SyncDataFD` and `FullSyncFD` exist on `darwin` and `linux`. |
| `resourceguard` | `linux`, `unix`, `!linux`, `!unix` | Cgroup v1/v2 memory limits and `/proc/self/status` `RssAnon` + `/proc/self/fd` on Linux; `Statfs` and `RLIMIT_NOFILE` on Unix; portable `runtime/metrics` fallback elsewhere. |
| `filelock` | `unix`, `windows`, other | `flock(LOCK_EX\|LOCK_NB)` on Unix; `LockFileEx` on Windows; `ErrWriterLockUnsupported` elsewhere. |
| `holepunch` | `linux`, `darwin`, `!linux && !darwin` | `fallocate(FALLOC_FL_PUNCH_HOLE\|FALLOC_FL_KEEP_SIZE)` on Linux; `fcntl(F_PUNCHHOLE)` on Darwin; unsupported stub elsewhere. |
| `iouring` | `linux && (amd64\|arm64\|riscv64\|loong64)`, other | Direct pure-Go Linux `io_uring` syscalls and mmap rings; `ErrUnavailable` stub elsewhere. |
| `pagechecksum` | `amd64`, `arm64` (`GOEXPERIMENT=simd`), std | AVX-512 VPCLMULQDQ / 8-stream AVX PCLMULQDQ on `amd64`; 4- and 9-stream PMULL on `arm64`; `crc32c.Checksum` elsewhere. |
| `runtimeopt` | `linux`, `!linux` | `sched_setaffinity` pinning on Linux; `runtime.LockOSThread()` returning `pinned=false, err=nil` elsewhere. |
| `suspendclock` | `linux`, `darwin`, `!linux && !darwin` | `CLOCK_BOOTTIME` on Linux, `CLOCK_MONOTONIC_RAW` (`mach_continuous_time`) on Darwin; `max(monotonic, wall)` fallback elsewhere. |
| `reactor` | `linux`, `darwin \|\| freebsd \|\| netbsd \|\| openbsd`, unix, other | `epoll` + `eventfd` on Linux, `kqueue` + `EVFILT_USER` on Darwin/BSD, runtime-integrated `Waiter` owning one socket across worker turns on Unix, `ErrUnsupported` stubs elsewhere. |
| `txnmarker` | `linux`, `darwin`, `(linux \|\| darwin) && (amd64 \|\| arm64)`, other | `fallocate(FALLOC_FL_UNSHARE_RANGE)` strict allocation proof on Linux; `fstatat` identity checks on Linux/Darwin amd64/arm64; portable stubs elsewhere. |

## Concurrency Contracts

| Package | Contract |
| --- | --- |
| `bitmap` | Immutable `Bitmap` / `Arena` values are safe for concurrent reads; caller-owned `Scratch` and mutation targets are single-goroutine. |
| `bufpoison` | Stateless (`Fill` mutates only the passed slice). |
| `bytemap` | Not safe for concurrent use (`Table`, `BytesTable`, `Set`, `OrderedSlab`). Slices returned by `Get`/`KeyAt`/`Iterate` alias internal arenas until mutation that overwrites, compacts, grows, resets, or closes the container. |
| `coremesh` | `SPSC`: single producer, single consumer (`Len`/`Empty` safe concurrently). `MPSC`: multiple producers, single consumer. `Mesh`: single producer per `(from, to)` lane, single consumer per `core`; `Pending`/`SetWake`/`SetSleeping` safe concurrently. |
| `cores` | Safe for concurrent use; `Reserve` coordinates process-wide `GOMAXPROCS` adjustments via its returned `release` function. |
| `cpufeatures` | Safe for concurrent use (`OverrideForTest` uses atomic pointer swaps for test overrides). |
| `cpuwait` | `Pause` is safe for concurrent use. `Backoff` is per-wait-loop state (single goroutine). |
| `crc32c` | Safe for concurrent use (`Table` is initialized once at package init). |
| `delta` | Concurrent read-only snapshots (`Read`, `ScanSum`) are safe while no writer mutates the bitset; mutations (`Update`, `Delete`, `AdvanceHorizon`) require external synchronization. |
| `binaryblit` | Pure stateless append helpers; safe for concurrent use with distinct destination buffers. |
| `fastconv` | Pure stateless functions; safe for concurrent use. |
| `filelock` | Safe for concurrent use (mutex-protected weak-identity process registry; contention waits release the mutex). |
| `filterset` | Safe for concurrent read-only access once populated; callers must not mutate concurrently with reads. A `nil` `*FilterSet` is valid for reads and represents an empty set. |
| `flatmap` | Not safe for concurrent use. Zero value of `Table`, `Set`, and `SmallSet` is ready for use. |
| `freeext` | `FreeExtentIndex` and replay functions operate on caller-owned slices without internal locks; `PageStore` implementations govern page-lease concurrency. |
| `histcheck` | Pure checking functions (`CheckHistory`, `CheckSerializable`); safe for concurrent use on distinct/immutable histories. |
| `holepunch` | `Scheduler` mutating calls are serialized by the caller's writer lock; `Metrics()` reads atomics safely. `Discover` runs under a reader fence; `Execute` runs after releasing it. |
| `iouring` | Single-owner `Ring` (no callbacks, no goroutines); lock the goroutine to one OS thread when `SingleIssuer` is enabled. |
| `keyhash` | Pure stateless function (`KeyHashBytes`); safe for concurrent use with zero allocations. |
| `netpoll` | Follows `net.Conn` concurrency semantics (safe for concurrent Read and Write from separate goroutines). |
| `nodemem` | `Ledger`, `Share`, `Install`/`Installed`, and `SetOffHeapStats` are safe for concurrent use (lock-free atomic/credit-stripe hot paths). `Reservation` is single-statement/goroutine. |
| `orderedkey` | Pure append-style encoders/decoders; safe for concurrent use with distinct destination buffers. |
| `pagechecksum` | Pure stateless function (`Checksum`); safe for concurrent use with zero allocations. |
| `pageio` | WAL sync method setters/getters are atomic and safe concurrently. `WriteBuffer` is single-goroutine. |
| `pgcopy` | `ColumnarStage` is single-stream (not safe for concurrent use). Pure `ParseCommand`, `DecodeBinary*`, `Find*`, `ParseInt64SWAR`, `ParseFloat64Fast`, and `AppendPG*` helpers are concurrent-safe. |
| `pgproto` | `Reader`, `Fields`, `FrontendMessage`, and `BindView` are single-connection/per-message values. Pure `ParseBindView`, `ParseFusedInt64Param`, `FormatFor`, and `SQLStateOr` are concurrent-safe. |
| `pgscan` | `Scanner` and `StatementIterator` are single-cursor values. Pure cancelable helpers and `RewriteNumberedParameters` are concurrent-safe. |
| `pgscram` | `Server` is safe for concurrent `Start` calls (immutable `mockSecret`, caller synchronizes `lookup`). Each `Exchange` serves one handshake. |
| `pgstat` | `Registry` is safe for concurrent use (lock-free atomic fast path, copy-on-write snapshot publication under mutex, 128-byte padded 16-stripe counters). |
| `pgv3enc` | Pure stateless append helpers; safe for concurrent use with distinct destination buffers. |
| `processprofile` | Process-local opt-in profiler; returned `stop` function is idempotent and safe to call once or multiple times. |
| `ratelimit` | `Limiter` and `Bandwidth` are lock-free/concurrent-safe (`nil` `*Bandwidth` is unlimited). `Backoff` is per-retry-loop state. |
| `reactor` | `Ring`, `Poller`, and `Waiter` are single-event-loop owners (except `Poller.Wake` which is safe from any goroutine). |
| `resourceguard` | `Guard`, `DiskSpaceGuard`, `InstallGuard`/`InstalledGuard`, and `SetOffHeapMappedBytes` are safe for concurrent use (atomic loads on steady-state admit paths). |
| `resultformat` | Immutable constants only; safe for concurrent use. |
| `rowlock` | Pure value types and helper functions; `SetAcquired`/`Acquired` require external sync if sharing a bitmap across writers. |
| `runtimeopt` | `PinCore` operates on the calling goroutine's OS thread and returns an idempotent `unlock` func. `Tune` calls `debug.SetMemoryLimit`/`SetGCPercent`. |
| `saslprep` | Pure stateless function (`Normalize`); safe for concurrent use with zero-allocation printable ASCII fast path. |
| `sequence` | `Sequence` is safe for concurrent use across sessions; `Session` uses atomic `lastVal` for concurrent reads and is intended for one session at a time. |
| `serviceerrors` | Pure stateless helper (`Without`); safe for concurrent use. |
| `settings` | Registry (`Lookup`, `All`, `ParseBool`, `CheckSet`, `CheckAlter`) is immutable and safe for concurrent use. `Catalog` requires external synchronization for concurrent mutation. |
| `storekey` | Persistent immutable nodes: `Lookup` is safe for concurrent use; `Insert`/`Delete` return new roots via path copying. |
| `suspendclock` | Safe for concurrent use. |
| `systemkey` | Immutable constants and pure lookup helpers; safe for concurrent use. |
| `tablename` | Pure stateless functions; safe for concurrent use. |
| `telemetry` | `Tracer`, `InMemoryExporter`, and `OTLPExporter` are safe for concurrent use; disabled/nil `Tracer` uses a zero-allocation noop path. |
| `textscan` | Pure read-only scanners and byte helpers; safe for concurrent use. |
| `txnmarker` | Single-writer `TxnMarker` (not safe for concurrent use); `FaultTxnMarker` synchronizes fault-plan bookkeeping via mutex. |
