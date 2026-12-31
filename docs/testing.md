# Testing & Benchmarks

Requires Go 1.27 or newer.

## Standard Verification

```bash
go vet ./...
go test -race -count=1 ./...
GOEXPERIMENT=simd go test -count=1 ./...
go test -tags bufpoison -count=1 ./bufpoison
```

Runnable `Example*` doc tests are included in `binaryblit`, `bitmap`, `bytemap`, `coremesh`, `cpuwait`, `crc32c`, `delta`, `filelock`, `filterset`, `flatmap`, `freeext`, `histcheck`, `holepunch`, `iouring`, `keyhash`, `nodemem`, `orderedkey`, `pagechecksum`, `pageio`, `pgcopy`, `pgproto`, `pgscan`, `pgscram`, `pgstat`, `pgv3enc`, `ratelimit`, `reactor`, `resourceguard`, `resultformat`, `rowlock`, `saslprep`, `sequence`, `serviceerrors`, `settings`, `storekey`, `systemkey`, `tablename`, `telemetry`, `textscan`, and `txnmarker`, and execute as part of `go test ./...`.

## Fuzz Targets

| Package | Target | Properties Verified |
| --- | --- | --- |
| `binaryblit` | `FuzzSwapAndFrame` | SIMD/scalar parity for LE→BE byte swapping and PostgreSQL binary field framing |
| `bitmap` | `FuzzBitmapOps` | VBM1 marshal/unmarshal round-trip, `AndInto` vs set intersection oracle, fail-closed decode of arbitrary bytes |
| `filterset` | `FuzzFilterSetSIMD` | SIMD/scalar parity across word lengths and operations |
| `flatmap` | `FuzzFlatMapModel` | Differential model test of `Table[uint64, uint64]` against Go `map[uint64]uint64` (including key `0`, `PutIfAbsent`, `DeleteGet`, `Reserve`, `Reset`) |
| `holepunch` | `FuzzAppendOffsetWindow` | Cursor monotonicity and limit bounds for offset-sorted extent windowing |
| `keyhash` | `FuzzKeyHashBytes` | Differential parity of SipHash-1-3 against an independent reference implementation |
| `orderedkey` | `FuzzDecodeKey` | Fail-closed decoding of arbitrary byte slices |
| `orderedkey` | `FuzzSmallInteger` | `SmallInteger` parity with decimal encoding |
| `orderedkey` | `FuzzOrderedKeyRoundTrip` | String and number round-trips in both `Ascending` and `Descending` directions, `AppendInt64Ascending`, `AscendingNumberEnd`, and fail-closed decoding |
| `pagechecksum` | `FuzzChecksum` | Bit-identical parity between SIMD/PMULL/PCLMUL/VPCLMUL and `crc32c.Checksum` across arbitrary inputs |
| `pgcopy` | `FuzzCopyParsers` | Fail-closed `ParseCommand`, SWAR integer/float parsing, CSV/TEXT scanning, and `ColumnarStage` across all three formats |
| `pgproto` | `FuzzFrontendMessage` | Panic-free, fail-closed `FrontendMessage.Decode` and zero-copy `BindView` parsing on arbitrary bytes |
| `pgscan` | `FuzzScannerAndRewrite` | Panic-free scanning, statement iteration, and byte-offset preservation in `RewriteNumberedParameters` |
| `tablename` | `FuzzTablenameRoundTrip` | Canonical hex filename round-trip, validity parity, and fail-closed `Decode`/`DecodeJournal`/`*CaseAlias` handling |
| `telemetry` | `FuzzTraceContext` | Fail-closed W3C `traceparent`/`tracestate` parsing and binary RPC carrier round-trip |

Run short smoke passes:

```bash
go test -run=^$ -fuzz=FuzzFlatMapModel -fuzztime=2s ./flatmap
go test -run=^$ -fuzz=FuzzOrderedKeyRoundTrip -fuzztime=2s ./orderedkey
go test -run=^$ -fuzz=FuzzBitmapOps -fuzztime=2s ./bitmap
go test -run=^$ -fuzz=FuzzFilterSetSIMD -fuzztime=2s ./filterset
go test -run=^$ -fuzz=FuzzDecodeKey -fuzztime=2s ./orderedkey
go test -run=^$ -fuzz=FuzzSmallInteger -fuzztime=2s ./orderedkey
go test -run=^$ -fuzz=FuzzTablenameRoundTrip -fuzztime=2s ./tablename
go test -run=^$ -fuzz=FuzzTraceContext -fuzztime=2s ./telemetry
go test -run=^$ -fuzz=FuzzKeyHashBytes -fuzztime=2s ./keyhash
go test -run=^$ -fuzz=FuzzChecksum -fuzztime=2s ./pagechecksum
go test -run=^$ -fuzz=FuzzAppendOffsetWindow -fuzztime=2s ./holepunch
go test -run=^$ -fuzz=FuzzSwapAndFrame -fuzztime=2s ./binaryblit
go test -run=^$ -fuzz=FuzzFrontendMessage -fuzztime=2s ./pgproto
go test -run=^$ -fuzz=FuzzScannerAndRewrite -fuzztime=2s ./pgscan
go test -run=^$ -fuzz=FuzzCopyParsers -fuzztime=2s ./pgcopy
```

## Benchmarks

```bash
GOEXPERIMENT=simd go test -run=^$ -bench=. -benchmem ./...
```

Targeted suite matching the summary table in the root [README](../README.md):

```bash
GOEXPERIMENT=simd go test -run=^$ \
  -bench='^(BenchmarkFlatmapVsGoMap|BenchmarkBytemapVsGoMap|BenchmarkBytesTableVsGoMap|BenchmarkDense|BenchmarkMVCCBitset1MScan|BenchmarkFilterSetSIMD|BenchmarkEncodeInteger|BenchmarkDecodeInteger|BenchmarkEncodeStringShort|BenchmarkEncodeComposite3)$' \
  -benchmem -benchtime=250ms \
  ./flatmap ./bytemap ./bitmap ./delta ./filterset ./orderedkey
```

## Cross-Compilation Matrix

```bash
GOOS=linux GOARCH=amd64 GOEXPERIMENT=simd go build ./...
GOOS=linux GOARCH=arm64 go build ./...
GOOS=linux GOARCH=386 go build ./...
GOOS=windows GOARCH=386 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
GOOS=windows GOARCH=arm64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

## CI

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) runs `go vet ./...`, `go test -race -count=1 ./...`, `GOEXPERIMENT=simd go test -count=1 ./...`, `go test -tags bufpoison -count=1 ./bufpoison`, 2-second fuzz smoke runs for `FuzzFlatMapModel`, `FuzzOrderedKeyRoundTrip`, and `FuzzBitmapOps`, and the cross-compilation matrix above on every push and pull request.

## Reactor socket ownership

Run `go test -race -count=3 ./reactor` on Linux or a supported BSD host.
The socket pair tests cover failed adoption, polling between worker turns,
deadline recovery, release of borrowed buffers and EOF after close.
`go test -run '^$' -bench '^BenchmarkWaiterHandoff$' -benchmem ./reactor`
measures a one-byte peer write and worker read on an established socket.
