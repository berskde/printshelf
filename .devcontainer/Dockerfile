FROM openscad/openscad:trixie

COPY --from=golang:1-trixie /usr/local/go /usr/local/go
COPY --from=ghcr.io/astral-sh/uv:latest /uv /usr/local/bin/uv

ENV PATH="/usr/local/go/bin:/home/dev/go/bin:${PATH}"

RUN apt-get update \
  && apt-get install --yes --no-install-recommends \
      build-essential \
      ca-certificates \
      chromium \
      curl \
      dbus-daemon \
      g++-mingw-w64-x86-64-posix \
      git \
      just \
      less \
      libgl1-mesa-dri \
      libgtk-4-dev \
      libwebkitgtk-6.0-dev \
      nano \
      openssh-client \
      pkg-config \
      procps \
      python3 \
      ripgrep \
      unzip \
      vim-tiny \
      xauth \
      xvfb \
  && rm -rf /var/lib/apt/lists/*

# lib3mf uses cgo, so Windows builds need a C cross-compiler.
COPY --chmod=0755 <<'SH' /usr/local/bin/go-windows-amd64
#!/bin/sh
export GOOS=windows GOARCH=amd64 CGO_ENABLED=1
export CC=x86_64-w64-mingw32-gcc-posix
export CXX=x86_64-w64-mingw32-g++-posix
exec go "$@"
SH

RUN groupadd --gid 1000 dev \
  && useradd \
    --uid 1000 \
    --gid dev \
    --create-home \
    --shell /bin/bash \
    --no-log-init \
    dev \
  && install \
    -d \
    -m 0700 \
    -o dev \
    -g dev \
    /home/dev/.claude \
    /home/dev/.codex

USER dev
