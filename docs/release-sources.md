# Release sources

Download the PrintShelf source archive, the source index and the license notices from the same release as the executable. The archive contains the PrintShelf source, the frontend, the generator templates and the build scripts for both platforms. The README has the build commands. The release records its Git commit and compiler version in `BUILD.txt`.

## Application dependencies

The following links lead to the original sources used in the release. The Go modules and frontend packages are pinned in `go.sum` and `frontend/package-lock.json`. The source of the Go standard library and runtime for the release compiler is linked in `BUILD.txt`.

| Component | Source |
| --- | --- |
| lib3mf 2.5.0, including native dependencies | The release includes `lib3mf-2.5.0-build-source.zip`. Set `PRINTSHELF_LIB3MF_SOURCE` to its absolute path to use that copy. The Windows Unicode path adjustment, toolchain flags and source checksums are in `internal/mesh/prepare.sh`. [Original archive with submodules](https://github.com/3MFConsortium/lib3mf/releases/download/v2.5.0/lib3mf-2.5.0-source-with-submodules.zip) |
| lib3mf Go bindings 2.5.0 | [3MF Consortium](https://github.com/3MFConsortium/lib3mf.go/tree/d01e14b4f82c8bb0291efab8240e222086f33cee) |
| Wails 3.1.0, including the TypeScript runtime and WebView2 loader | [Wails](https://github.com/wailsapp/wails/tree/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3) |
| EXIF, x/image and x/sys | [EXIF](https://github.com/jotadrilo/exif/tree/524bef4235dd461d65364861fa6d062b92331639), [Go image](https://github.com/golang/image/tree/3ebddc7c54bd879f8d84d11db82892726f5192fd), [Go system packages](https://github.com/golang/sys/tree/613e2570718ecde85c04e69ebd5585c3881c442c) |
| Windows OLE and Linux D-Bus | [go-ole](https://github.com/go-ole/go-ole/tree/de26f2b218c772f7a1000022d58d2df1d2428a2d), [godbus](https://github.com/godbus/dbus/tree/a8ac15ba63645f02ffd57f4b443203279ab40b30) |
| React 19.3.1, React DOM 19.3.1 and Scheduler 0.28.0 | [React and React DOM](https://github.com/react/react/tree/61aa00df822d0eb76d0362eb8b6fdd3527693efe), [Scheduler](https://github.com/react/react/tree/1d34f91dfde6bba84d08b683aaba164c7194dacb/packages/scheduler) |
| Three.js 0.187.0, including OrbitControls | [Three.js](https://github.com/mrdoob/three.js/tree/7e89746a687bb88271253698fa108b1dd59825d0) |
| Lucide React 1.81.0 and Tailwind CSS 4.3.5 | [Lucide](https://github.com/lucide-icons/lucide/tree/9fcde889d8ed0c6f739cff76e086c27e072e83ec), [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss/tree/9b2c925c19aae46ff4f9cf54a2fa6d2dbac7fa19) |
| Vite 8.3.8 and Rolldown 1.2.19 runtime helpers | [Vite](https://github.com/vitejs/vite/tree/b39e6e63dcbfc3cf4be871acf3554efbd6d0e268), [Rolldown](https://github.com/rolldown/rolldown/tree/b9c75ddc8bd50f2c1a4c7be0b548bdab5cba85ab) |
| Barlow and IBM Plex Mono, Fontsource 5.3.0 | [Barlow](https://github.com/fontsource/font-files/tree/02b28c06b126c852a5b966b44aef777ca923f6f6/fonts/google/barlow), [IBM Plex Mono](https://github.com/fontsource/font-files/tree/02b28c06b126c852a5b966b44aef777ca923f6f6/fonts/google/ibm-plex-mono) |

## Gridfinity generators

The PrintShelf source archive includes the original Gridfinity Rebuilt 2.0.0 bin generator, the GridFlock baseplate templates, their dependencies and licenses, and the openGrid model credits. The upstream revisions and changes to GridFlock are described in `internal/gridflock/SOURCES.md`.

The Windows executable also contains OpenSCAD. Its release assets include the source archives and a separate OpenSCAD source index with the exact upstream build, dependencies, patches and build instructions. Keep the source downloads and this index available alongside the executable. For Linux, the user supplies the OpenSCAD installation.
