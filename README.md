# zig-project-template

Reusable Zig project template and scaffolding tool for systems/networking labs.

## Build

```sh
go build -o build/zproj ./cmd/zproj
```

## Create Netlab

```sh
zproj new netlab --kind modular --modules core/frame,core/pcap,core/io,core/pool,core/pretty,tap,tools --executables sniffer,switch,router
```

Generated projects include:

- `build.zig`
- `zig fmt` workflow
- `zig build test`
- module-level tests
- executable entry points
- local Windows/MSYS2 helper scripts
- GitHub Actions CI
