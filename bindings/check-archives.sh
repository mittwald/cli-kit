#!/usr/bin/env bash
# Verify a GoReleaser build on the Linux amd64 release runner before publishing.
set -euo pipefail

cd dist
sha256sum --check --strict checksums.txt
for target in linux-{amd64,arm64,armv7} darwin-{amd64,arm64} freebsd-{amd64,arm64} windows-{amd64,arm64}; do
    if [[ $target == windows-* ]]; then
        files=$(unzip -Z1 cli-notice-*-"$target".zip)
        binary=cli-notice.exe
    else
        files=$(tar -tzf cli-notice-*-"$target".tar.gz)
        binary=cli-notice
    fi
    diff -u <(printf '%s\n' "$binary" lib-notice cli_notice.py README.md LICENSE | sort) \
            <(sort <<<"$files")
done
mkdir -p preview
tar -xzf cli-notice-*-linux-amd64.tar.gz -C preview
preview/cli-notice --version
cd ..
NOTICE_DIR=dist/preview python3 bindings/test_notice.py
