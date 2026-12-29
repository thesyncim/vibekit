# vibekit Documentation

Technical reference for `github.com/thesyncim/vibekit`, a zero-cgo, zero-`unsafe` Go 1.27 collection of data-structure, codec, scanning, OS/IO, and concurrency primitives.

## Contents

- [Architecture](architecture.md) — memory layouts, SIMD dispatch (`simd/archsimd`), `ClearAVXUpperBits()`, allocation guarantees, and concurrency contracts.
- [API Reference](api.md) — exported types, constants, errors, functions, and methods across all 26 packages.
- [Testing & Benchmarks](testing.md) — unit tests, `-race`, `-tags bufpoison`, `GOEXPERIMENT=simd`, runnable examples, fuzz targets, benchmarks, and cross-compilation matrix.
