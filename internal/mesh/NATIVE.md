# Native 3MF runtime

The release tasks generate one local ZIP for the target architecture in `internal/mesh/native/`. Git ignores these build outputs. [lib3mf Go bindings 2.5.0](https://github.com/3MFConsortium/lib3mf.go/tree/v2.5.0) · [lib3mf 2.5.0 source with submodules](https://github.com/3MFConsortium/lib3mf/releases/tag/v2.5.0)

- `just linux` and `just test` use the Linux amd64 shared library from the authenticated Go module. The devcontainer also prepares this archive on creation for direct `go test ./...` and `go build` calls.
- `just windows` builds lib3mf for Windows x64 from source using MinGW-w64. It links the compiler runtimes statically and checks the DLL imports against the Windows system libraries. The build enables wide Windows paths for the reader and writer so Unicode filenames work. It embeds the resulting DLL with its license texts. `./build/windows-from-source.sh` invokes the same release task.
- To prepare only a native archive for a direct Go command, run `bash internal/mesh/prepare.sh linux` or `bash internal/mesh/prepare.sh windows`. A direct cross-build of the full application also needs the frontend and GridFlock assets prepared by the release task.

The preparation script checks the lib3mf version against `go.mod` and verifies the upstream source archive by SHA-256. From that archive it assembles `lib3mf-2.5.0-build-source.zip` in `$XDG_CACHE_HOME/printshelf-build` (default `~/.cache/printshelf-build`). This source kit contains the library, its compiled dependencies, ACT generator sources, generated C++ and build scripts. The recipe omits upstream's precompiled helper programs, unused LibreSSL tree and optional binary test data. Both release tasks verify the kit checksum and use it for native preparation.

For offline preparation set `PRINTSHELF_LIB3MF_SOURCE` to the matching `lib3mf-2.5.0-build-source.zip` from the release and retain the Go module cache. Windows compilation also needs the pinned CMake and Ninja wheels in the uv cache.

Both archives contain the separate license notices for the native library, Go bindings, libzip, zlib, cpp-base64 and fast_float. The Windows archive also includes the MinGW-w64 and GCC runtime notices from the devcontainer toolchain. The first time PrintShelf reads or writes model geometry, it installs the archive contents under `PrintShelf/lib3mf/2.5.0-<digest>` in the user's cache.
