# vibekit

Zero-cgo, zero-dependency Go 1.27 data-structure and scanning primitives extracted from [VibeDB](https://github.com/thesyncim/vibedb).

- **Zero cgo**, **zero `unsafe`**, **zero external dependencies** (standard library only).
- **Go 1.27 SIMD**: optional `GOEXPERIMENT=simd` acceleration via `simd/archsimd` on `amd64` and `arm64`, with pure-Go fallbacks everywhere else. On `amd64`, SIMD kernels call `archsimd.ClearAVXUpperBits()` on exit to avoid AVX/SSE transition penalties.
- **Zero-GC hot paths**: pointer-free flat hash tables, SWAR byte-keyed arenas, bitsets, ordered key codecs, and zero-allocation numeric/text helpers.

## Install

```bash
go get github.com/thesyncim/vibekit@v0.1.0
```

Requires Go 1.27 or newer.

## Packages

| Package | Description | SIMD (`GOEXPERIMENT=simd`) |
| --- | --- | --- |
| `bitmap` | Pointer-free 64K-doc adaptive container bitmap with CRC-32C codec and dense ops | `amd64`, `arm64` |
| `bufpoison` | Optional buffer-poisoning helper enabled under `-race` or `-tags bufpoison` | — |
| `bytemap` | Pointer-free 8-way SWAR hash table, `BytesTable`, `Set`, and `OrderedSlab` keyed by `[]byte`, with optional pluggable `ArenaBackend`/`ArenaRegion` | — |
| `cores` | Processor count helpers for partitioning parallel work | — |
| `crc32c` | Shared Castagnoli CRC-32C table and checksum helpers | — |
| `delta` | MVCC bitset with CRC-32C framing and int64/uint64 slice sum kernels | `amd64`, `arm64` |
| `fastconv` | Zero-allocation numeric formatting/parsing, calendar, and SWAR byte-scanning helpers (used by `orderedkey`) | — |
| `filterset` | Flat, dense-ordinal `uint64` bitset with O(1) operations | `amd64`, `arm64` |
| `flatmap` | Pure-Go, zero-unsafe open-addressed hash table, set, and small set | — |
| `orderedkey` | Order-preserving byte encoding/decoding for typed JSON scalars | — |
| `textscan` | Read-only byte scanners, escape handling, and ASCII primitives | `amd64`, `arm64` |

## Testing

```bash
go vet ./...
go test -race -count=1 ./...
GOEXPERIMENT=simd go test -count=1 ./...
```

## Notes

- Off-heap memory allocation lives in [`github.com/thesyncim/vibemem`](https://github.com/thesyncim/vibemem). `bytemap` defines the minimal `ArenaBackend` and `ArenaRegion` interfaces so callers can plug in off-heap or tracked heap arenas without adding any dependency here.

## License

MIT — see [LICENSE](LICENSE).
