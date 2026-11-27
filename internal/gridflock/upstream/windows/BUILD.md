# OpenSCAD for the PrintShelf Windows download

These sources accompany the OpenSCAD 2026.11.26 Windows x64 snapshot. Its portable ZIP has SHA-256 `da29c6365aaef1d81a6874691bf4f9f80c272a0f7430df94bc38f8e65b1d63c5`. Build 37650 records this checksum, the five submodule revisions, the compiler options and the final linker invocation. The container layer IDs in the job match the pinned image below. Its MXE checkout was `90e8f05874b943a5ed535d3e59f640753af07065`. [Public build record](https://circleci.com/gh/openscad/openscad/37650) · [OpenSCAD](https://github.com/openscad/openscad/tree/fc4b81fc5fa4552407502caac1b96b0203259c56) · [MXE recipes and patches](https://github.com/openscad/mxe/tree/90e8f05874b943a5ed535d3e59f640753af07065)

## Build the application

On Linux x86-64, extract the source ZIP into an empty directory. From that directory run:

```bash
bash restore.sh
docker run --rm -v "$PWD/openscad:/root/project" -w /root/project \
  -e MXEDIR=/mxe -e LC_ALL=C.UTF-8 -e NUMCPU=4 \
  -e PKG_CONFIG_PATH=/mxe/usr/x86_64-w64-mingw32.static.posix/lib/pkgconfig \
  -e OPENSCAD_CPACK_EXECUTABLE=/usr/bin/cpack \
  openscad/mxe-x86_64-gui@sha256:a704e7e9fd023b96953f81efe2e9bf90d179102377977c4f3498902589c4dae3 \
  ./scripts/release-common.sh -v 2026.11.26 -c fc4b81fc mingw64 snapshot
```

The pinned image supplies the compiler and built Windows dependencies. The archive contains OpenSCAD, its five submodules, the MXE tree, Docker recipes, and the upstream source packages for the complete dependency closure of the package list in the image. This includes build tools as well as linked libraries. Installation of Docker and the initial pull of the image are separate from unpacking the source bundle. The output is under `openscad/mingw64.static.posix/`. Timestamps and packaging tool versions can affect the output bytes.

## Build the cross-toolchain and libraries from these sources

The matching host package list is in `docker-openscad/mxe/mxe-requirements/Dockerfile`. Provide those build tools on Debian trixie or use the corresponding requirements image. Put the restored `mxe` tree at `/mxe` and make it writable by the build user. From the directory above run:

```bash
recipe="$PWD/docker-openscad/mxe"
cd /mxe
eval "$(bash "$recipe/packages.lst")"
make -j4 JOBS=4 MXE_SETTINGS_FILE="$recipe/settings.mk" MXE_PLUGIN_DIRS="$PLUGIN_DIRS" \
  MXE_TARGETS="$TARGET_64" $PKG_MXE_GCC $PKG_MXE_DEP $PKG_MXE_GUI
```

The input archives are already in `/mxe/pkg`. From the restored `openscad` tree run the same release script with the environment variables shown above. Source dates, optional caching and the CI packaging steps are recorded in `openscad/.circleci/config.yml`.

## Licenses and source contents

OpenSCAD is licensed under GPL-2.0-or-later with its documented CGAL exception. The snapshot links QScintilla under GPLv3. The `notices/` directory contains upstream copyright and license texts from the sources, including Qt and the linked libraries. Files in the source trees retain their individual notices and exceptions. OpenSCAD ships Liberation fonts under the SIL Open Font License and its examples include a CC0 dedication. The FFmpeg configuration in `mxe/src/ffmpeg.mk` enables GPL and version 3. It does not enable the nonfree configuration. [OpenSCAD license](https://github.com/openscad/openscad/blob/fc4b81fc5fa4552407502caac1b96b0203259c56/COPYING) · [QScintilla licensing](https://www.riverbankcomputing.com/software/qscintilla/intro)

`sources.tsv` identifies the downloaded archives and their original hashes. `SHA256SUMS` identifies the files actually supplied. From three source archives we omit the upstream precompiled ACT generators, mimalloc DLL injection utilities and the libsndfile sample DLL/import library. These files are unused by the snapshot build. The generated patch updates two MXE archive checksums to accept the supplied source copies. Every compiled library's build recipe and source files are preserved.
