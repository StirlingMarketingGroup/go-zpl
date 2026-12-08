# AGENTS.md

Instructions for AI agents working on this codebase.

## Project Philosophy

**This is a production-grade, local replacement for services like Labelary.**

### The Standard of Correctness

The reference is a real Zebra printer. Rendering that differs from what a Zebra prints is a **bug**. We strive for pixel-perfect accuracy.

- **How to check a rule:** print the ZPL on a Zebra-brand printer, scan the label, and compare the scan with our render. `cmd/zplprint` sends a `.zpl` file raw to the printer.
- **Labelary is not the reference.** It is useful for a first look, and it is wrong in places: it spaces `^TB` lines 1.25 font heights apart, and a Zebra spaces them one font height apart. Never settle a rule on Labelary alone, and do not add its pictures as references.
- **Keep the scan.** Save it beside the fixture as `testdata/visual/<label>/scan.png`. Fixture labels hold made-up names, addresses and tracking numbers, never a real one.
- **A barcode must scan.** A test reads it back with a barcode reader and gets the data the ZPL asked for.
- Write down any known difference from the print and treat it as something to fix, not an acceptable tradeoff.

## Project Overview

This is a native Go library for ZPL (Zebra Programming Language) generation, parsing, and **rendering**. The goal is to provide a pure Go implementation without relying on external services like Labelary.

## Architecture Goals

- **No external service dependencies** - everything runs locally
- **Pixel-perfect rendering** - match real Zebra printer output
- **Idiomatic Go** - implement standard interfaces where appropriate
- **Builder pattern** - ergonomic label construction
- **Modular design** - separate packages for generation, parsing, rendering, and validation
- **Comprehensive ZPL support** - cover all commonly used ZPL commands

## Standard Go Interfaces to Implement

Where appropriate, types should implement:

- `fmt.Stringer` - for ZPL string output
- `io.Reader` / `io.Writer` - for streaming ZPL
- `io.WriterTo` / `io.ReaderFrom` - for efficient I/O
- `encoding.TextMarshaler` / `encoding.TextUnmarshaler` - for text serialization
- `encoding/json.Marshaler` / `encoding/json.Unmarshaler` - for JSON serialization
- `image.Image` - for rendered label output
- `draw.Image` - for label rendering target

## Key ZPL Commands to Support

### Label Control
- `^XA` / `^XZ` - Start/end label format
- `^PW` - Print width
- `^LL` - Label length
- `^LH` - Label home position
- `^PQ` - Print quantity
- `^PO` - Print orientation

### Field Positioning & Data
- `^FO` - Field origin (positioning)
- `^FT` - Field typeset (baseline positioning)
- `^FD` / `^FS` - Field data / field separator
- `^FR` - Field reverse print
- `^FN` - Field number (for variable data)

### Fonts & Text
- `^A` - Scalable/bitmapped fonts (A-Z, 0-9)
- `^CF` - Change default font
- `^FB` - Field block (text wrapping)
- `^FP` - Field parameter (text direction)
- `^CI` - Change international character set

### Barcodes (1D)
- `^BC` - Code 128
- `^B3` - Code 39
- `^BE` - EAN-13
- `^BU` - UPC-A
- `^BI` - Industrial 2 of 5
- `^B2` - Interleaved 2 of 5
- `^BY` - Barcode field default

### Barcodes (2D)
- `^BQ` - QR code
- `^BX` - DataMatrix
- `^B7` - PDF417
- `^BD` - MaxiCode

### Graphics
- `^GB` - Graphic box
- `^GC` - Graphic circle
- `^GD` - Graphic diagonal line
- `^GE` - Graphic ellipse
- `^GF` - Graphic field (bitmap images)
- `^GS` - Graphic symbol

### Image Handling
- `^IL` - Image load
- `^IS` - Image save
- `~DG` - Download graphics
- `~DY` - Download objects

## Code Style

- Follow standard Go conventions (gofmt, golint, go vet)
- Use table-driven tests
- Document all exported types and functions
- Keep the public API minimal and intuitive
- Error messages should be actionable
- No panics in library code; always return errors

## The Go source test

**Every piece of Go here follows a pattern the Go source already uses. Find that pattern and name it.**

- Before you write or reshape a piece of Go (a function, a type and its methods, an option, a wrapper, a test helper), look for the same shape in the Go standard library and open the file. The source is at `$(go env GOROOT)/src`.
- Match the shape, not the subject: what the piece takes and returns, who owns the state, where the decision is made, how an error leaves. `parse.go` splits the text into commands and then builds labels from them, the way `text/template/parse` lexes and then parses.
- **If you cannot name an example, find out why before you go on.** It usually means the piece does something in an odd way. The nearest shape the Go source does have is usually the rewrite.
- A piece that differs from its example needs a reason you can give in one sentence. A branch, a helper, a flag or a layer that the Go source does without is the first thing to take out.
- A review lists the example for each new piece: our `file:line`, the Go source `package/file.go:line`, and one sentence on how the two match or differ.

## Testing

- **Every change is fully covered by tests.** Each Go line a pull request adds or changes runs in a test, and Codecov's patch coverage on the pull request reads 100%. CI fails the pull request when one does not (`internal/patchcover`).
  - Run the same check before you push: `make patch-coverage`. It reads `git diff`, so `git add` a new file first.
  - CI measures a package with its own tests only. A line in the root package needs a test in the root package: a `render` test does not count for it.
  - A line that no test can reach is a line to delete.
  - The commands under `cmd/` and the examples are outside the check, because no test can run a `main` function. Keep a `main` thin, and put what it does in a package that has tests.
- **A test that needs a tool outside Go fails in CI when the tool is missing.** On your own machine it skips. A test that skips in CI runs nowhere, and the job stays green. The test tells CI apart by the `CI` environment variable, which GitHub sets on every runner.
  - The PDF417 round trips need `ZXingReader`: `apt install zxing-cpp-tools`, or `brew install zxing-cpp`.
  - The MaxiCode round trips need `cargo`.
  - A workflow job that runs the Go tests installs `ZXingReader` first. `ci.yml`'s `test` job and `release.yml`'s `plan` job do. `ci.yml`'s `fuzz` job runs the fuzz tests only, and none of them reads a barcode back, so it installs no reader.
- Unit tests for all ZPL command generators
- Unit tests for all ZPL command parsers
- **Visual regression tests** comparing rendered output to reference images. After a render change you mean to keep, update the baselines: `UPDATE_VISUAL_BASELINE=1 go test ./render/ -run TestVisualRegression`
- Integration tests that validate output against ZPL spec
- **Fuzz tests for parser robustness.** `make fuzz` fuzzes each fuzz test of each package for 30 seconds, and CI's Fuzz Test job runs it. `make fuzz FUZZTIME=5m` fuzzes for longer.
  - It finds the fuzz tests itself, so a new one needs no entry anywhere.
  - When fuzzing finds an input that fails, `go test` saves it in the package's `testdata/fuzz/<test>/`, and a plain `go test` runs that input from then on. CI keeps the file in the run's artifact `fuzz-failing-inputs`: unpack it at the top of the repo. Commit the file with the fix.
  - `make fuzz` gives `go test` one second to shrink an input, so a saved input can be far longer than it needs to be. To shrink it, move the file to `$(go env GOCACHE)/fuzz/<package import path>/<test>/` and fuzz that test with go's own limit: `go test -run '^$' -fuzz '^<test>$' <package>`. The run fails on that input, shrinks it, and saves the short input in `testdata/fuzz/<test>/`.
  - A seed that fails saves no new file, because the checkout already holds it: an `f.Add` input, or a file in `testdata/fuzz/`. A plain `go test` fails on it too.
  - Fuzzing is random, so the job can fail on a pull request that did not cause the bug. The bug is real: fix it there, or file it with the input.
- Benchmark tests for performance-critical paths
- Example tests for documentation

## Releasing

A release starts by hand, from `master`:

    gh workflow run release.yml
    gh workflow run release.yml -f bump=minor

The first form releases the next patch version. The workflow picks the next version from the newest `v1.2.3` tag, so no file holds the version and two pull requests never conflict on one.

What `.github/workflows/release.yml` does:

1. `plan` picks the version and runs the tests. When a version tag is already on the commit, it keeps that version, so running the workflow again on the same commit finishes a release that failed halfway. After `master` has moved, re-run the failed jobs of that run instead: a new run releases the next version.
2. Five jobs build `libzpl`, one per platform. Each library reports the release's version (`zpl_version`). The Linux amd64 job runs the C test on its library, which checks that.
3. `publish` creates the tag and the GitHub release, uploads the archives, and publishes `zpl-rs` to crates.io with the same version.

Rules a workflow change must keep:

- **The repo is given no credential as a secret.** A pushed branch brings its own workflow file, so it can read every secret the repo holds or the org shares with it. What a job must sign in to goes through the `release` environment, which only `master` can use.
- **crates.io takes a publish only from `release.yml` in the `release` environment** (trusted publishing). No token is stored.
- **No workflow pushes to `master`**, and the ruleset's bypass list names no app. What must reach `master` goes in a pull request. The README's example label is the visual test baseline `testdata/visual/ups_import_control/baseline.png`.
- **The `publish` job names a third-party action by commit**, never by tag. A tag can move, and the action runs with the job's sign-in.
- **A release job restores no cache.** Any job on `master` can write one.

## File Structure

```
go-zpl/
├── label.go            # Label: the builder, and what a label writes
├── command.go          # Command interface, orientations, units
├── field.go            # ^FO, ^FT, ^FD, ^FB, ^TB, ^FR, ^FW, ^FX
├── font.go             # ^A, ^CF, ^CI
├── barcode.go          # barcode commands
├── graphic.go          # ^GB, ^GC, ^GD, ^GE, ^GF, ^GS
├── image.go            # image.Image to ^GF
├── helpers.go          # one-call builder helpers (TextField, Code128, Box)
├── parse.go            # Parse, ParseAll: splits ZPL into commands, builds labels
├── source.go           # a parsed label's source: Fields and the edit methods
├── render/             # Label to image
│   ├── render.go       # the renderer
│   ├── font.go         # fonts and text
│   └── barcode.go, qrcode.go, datamatrix.go, pdf417.go, maxicode.go, aztec.go
├── internal/           # DataMatrix, PDF417 and MaxiCode encoders, what the zplrender command and the C library do, and the patch coverage check
├── cmd/                # zplrender, zplprint, libzpl (the C library)
├── rust/               # zpl-rs, the Rust crate over libzpl, and maxicode-decode, the reader the MaxiCode tests run (never shipped)
├── site/               # the demo site (WebAssembly)
├── testdata/           # label fixtures, visual baselines, scans
├── examples/           # usage examples
└── tools/              # font extraction tools
```

## Rendering Requirements

### DPI Support
- 203 DPI (8 dots/mm) - most common
- 300 DPI (12 dots/mm)
- 600 DPI (24 dots/mm)

### Font Rendering
All built-in ZPL fonts (A-Z, 0-9) must be implemented with exact bitmap data matching real printers. Font scaling must match Zebra's scaling algorithms.

### Barcode Rendering
All barcodes must be rendered to match the exact output of real Zebra printers. This includes:
- Correct bar widths
- Correct quiet zones
- Correct human-readable text positioning (when enabled)
- Support for all barcode-specific parameters

### Image Output
The renderer should produce `image.Image` output that can be:
- Saved as PNG, JPEG, etc.
- Displayed in GUI applications
- Used for visual comparison testing
