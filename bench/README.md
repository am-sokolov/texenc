# Benchmarks: Go vs upstream C++

This folder contains a small harness to compare **BC3/BC5 encode + decode** performance between:

- this repo (Go): `github.com/am-sokolov/texenc`
- upstream reference code (C++), expected to be checked out in the parent folder: `../` (e.g. `../crnlib`)

## Requirements

- Go toolchain
- `clang++` (or any C++17 compiler)
- Upstream `crunch` sources available at `../` (must contain `crnlib/`)

## Run

From the repo root:

```sh
bash bench/run.sh --codec all --w 1024 --h 1024 --iters 25
```

You can select a subset:

```sh
bash bench/run.sh --codec bc3enc --w 1024 --h 1024 --iters 25
bash bench/run.sh --codec bc3dec --w 1024 --h 1024 --iters 25
bash bench/run.sh --codec bc5enc --w 1024 --h 1024 --iters 25
bash bench/run.sh --codec bc5dec --w 1024 --h 1024 --iters 25
```

## Notes

- Width/height must be multiples of 4 for these benchmarks.
- The C++ BC5 encoder uses upstream `crnlib::dxt_fast::compress_alpha_block()` twice (R then G), matching the Go `AlphaQualityFast` path.
- The printed `checksum` is primarily there to keep the compiler from optimizing the work away, but it also acts as a light sanity check.
  - In this harness, checksums should match between C++ and Go (same input, same reference algorithms).
