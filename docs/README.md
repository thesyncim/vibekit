# vibekit Documentation

Technical reference for `github.com/thesyncim/vibekit`, a zero-cgo, zero-`unsafe`, zero-dependency Go 1.27 collection of data-structure, codec, and scanning primitives.

## Contents

- [Architecture](architecture.md) — memory layouts, SIMD dispatch (`simd/archsimd`), `ClearAVXUpperBits()`, allocation guarantees, and concurrency contracts.
- [API Reference](api.md) — exported types, constants, errors, functions, and methods across all 11 packages.
- [Testing & Benchmarks](testing.md) — unit tests, `-race`, `-tags bufpoison`, `GOEXPERIMENT=simd`, runnable examples, fuzz targets, benchmarks, and cross-compilation matrix.
