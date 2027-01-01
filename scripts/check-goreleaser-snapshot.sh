#!/usr/bin/env bash
# check-goreleaser-snapshot.sh — confere o dist/ do release simulado
# (`goreleaser release --snapshot --clean`), job goreleaser-snapshot do quality.yml.
#
# USAGE
#   scripts/check-goreleaser-snapshot.sh dist             # execução no CI
#   scripts/check-goreleaser-snapshot.sh --no-exec dist   # fora de Linux x86_64
#   scripts/check-goreleaser-snapshot.sh --self-test
#
# Exige: exatamente os 6 pacotes; binário não vazio na raiz de cada um; checksums.txt
# com os 6 e conferindo; fórmula do Homebrew; binário linux_amd64 do pacote executando
# `version` com a versão de dist/metadata.json.
#
# O binário só roda em Linux x86_64. Em outro host o script REPROVA, a não ser com
# --no-exec (que diz o que deixou de conferir). --any-host executa sem olhar o host e
# existe para o --self-test, cujo "binário" é um script. O teste Go
# internal/generators/goreleaser_pin_test.go exige que o CI chame sem flag nenhuma.
#
# Os extra_files do .goreleaser.yaml são conferidos pelo mesmo teste Go, não aqui.
#
# BASH: compatível com /bin/bash 3.2 (sem mapfile, sem declare -A).

set -euo pipefail
export PYTHONIOENCODING=utf-8

SELF=${BASH_SOURCE[0]##*/}
SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=scripts/lib-crlf-normalize.sh
. "$SCRIPT_DIR/lib-crlf-normalize.sh"

PLATFORMS="linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64 windows_arm64"

die() {
  printf '%s: ::error::%s\n' "$SELF" "$*" >&2
  exit 1
}

MODE=run
EXEC=host
case "${1:-}" in
  --self-test) MODE=self-test; shift ;;
  --no-exec)   EXEC=none; shift ;;
  --any-host)  EXEC=any; shift ;;
  -*)          die "unknown argument: $1" ;;
esac

for tool in python3 tar awk; do
  command -v "$tool" >/dev/null 2>&1 || die "$tool is not available"
done
if command -v sha256sum >/dev/null 2>&1; then
  SHA_CHECK="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
  SHA_CHECK="shasum -a 256"
else
  die "neither sha256sum nor shasum is available"
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# ---------------------------------------------------------------------------
# Conferência
# ---------------------------------------------------------------------------
if [ "$MODE" = "run" ]; then
  [ $# -eq 1 ] || die "usage: $SELF [--no-exec] <dist>"
  dist=$1
  [ -d "$dist" ] || die "dist directory not found: $dist"
  [ -s "$dist/metadata.json" ] || die "metadata.json is missing or empty"

  version=$(python3 -I -c 'import json,sys; print(json.load(open(sys.argv[1], encoding="utf-8"))["version"])' \
    "$dist/metadata.json" | strip_cr) || die "cannot read the version from metadata.json"
  case "$version" in
    ''|*[!0-9A-Za-z.+-]*) die "unexpected version in metadata.json: '$version'" ;;
  esac

  total=0
  for f in "$dist"/*.tar.gz; do
    [ -e "$f" ] && total=$((total + 1))
  done
  [ "$total" -eq 6 ] || die "expected 6 packages, found $total"

  [ -s "$dist/checksums.txt" ] || die "checksums.txt is missing or empty"

  for platform in $PLATFORMS; do
    name="trackfw_${version}_${platform}.tar.gz"
    [ -f "$dist/$name" ] || die "missing package: $name"

    listed=$(awk -v n="$name" 'NF == 2 && length($1) == 64 && $2 == n { c++ } END { print c + 0 }' "$dist/checksums.txt")
    [ "$listed" -eq 1 ] || die "checksums.txt does not list $name exactly once"
  done

  # O checksum vem antes da extração: o GNU tar recusa pacote com bytes a mais e o
  # bsdtar aceita; extraindo primeiro, a corrupção vira "binário fora da raiz".
  # $SHA_CHECK sem aspas de propósito: "shasum -a 256" são três palavras.
  sums=$(cd "$dist" && $SHA_CHECK -c checksums.txt 2>&1) || die "checksum mismatch: $sums"

  for platform in $PLATFORMS; do
    name="trackfw_${version}_${platform}.tar.gz"
    binary=trackfw
    case "$platform" in windows_*) binary=trackfw.exe ;; esac
    mkdir "$work/$platform"
    tar -xzf "$dist/$name" -C "$work/$platform" "$binary" 2>/dev/null \
      || die "$name: $binary is not at the root of the package"
    if [ -L "$work/$platform/$binary" ] || [ ! -f "$work/$platform/$binary" ] || [ ! -s "$work/$platform/$binary" ]; then
      die "$name: $binary is not a non-empty regular file"
    fi
  done

  [ -s "$dist/homebrew/Formula/trackfw.rb" ] || die "Homebrew formula is missing or empty"

  if [ "$EXEC" = "none" ]; then
    printf '%s: NOT CHECKED (--no-exec): the linux_amd64 binary was not executed\n' "$SELF"
  else
    if [ "$EXEC" = "host" ]; then
      host="$(uname -s) $(uname -m)"
      [ "$host" = "Linux x86_64" ] \
        || die "cannot execute the linux_amd64 binary on '$host'; use --no-exec to skip that check"
    fi
    out=$("$work/linux_amd64/trackfw" version 2>&1) || die "linux_amd64 binary failed: $out"
    case "$out" in
      *"$version"*) ;;
      *) die "linux_amd64 binary reports '$out', expected version $version" ;;
    esac
  fi

  printf '%s: OK (version %s, 6 packages, checksums, formula)\n' "$SELF" "$version"
  exit 0
fi

# ---------------------------------------------------------------------------
# Self-test: dist sintético, cada braço negativo com o motivo esperado.
# A saída dos braços é capturada: um ::error:: emitido viraria anotação no job.
# ---------------------------------------------------------------------------
VERSION=9.9.9-SNAPSHOT-abc1234
export COPYFILE_DISABLE=1

# fake_binary FILE BODY
fake_binary() {
  printf '#!/bin/sh\n%s\n' "$2" > "$1"
  chmod +x "$1"
}

# resum DIST — refaz o checksums.txt a partir dos pacotes presentes.
resum() {
  (cd "$1" && $SHA_CHECK *.tar.gz > checksums.txt)
}

# repack DIST PLATFORM MEMBER BODY — recria um pacote com um único membro.
repack() {
  local stage="$work/stage.$$.$RANDOM"
  mkdir -p "$stage/$(dirname "$3")"
  fake_binary "$stage/$3" "$4"
  [ -n "$4" ] || : > "$stage/$3"
  tar -czf "$1/trackfw_${VERSION}_$2.tar.gz" -C "$stage" "$3"
  resum "$1"
}

base="$work/base"
mkdir -p "$base/homebrew/Formula"
printf '{"version":"%s"}\n' "$VERSION" > "$base/metadata.json"
printf 'class Trackfw < Formula\nend\n' > "$base/homebrew/Formula/trackfw.rb"
: > "$base/checksums.txt"
for platform in $PLATFORMS; do
  case "$platform" in
    windows_*) repack "$base" "$platform" trackfw.exe "exit 0" ;;
    *)         repack "$base" "$platform" trackfw "echo trackfw version $VERSION" ;;
  esac
done

failed=0
case_n=0

# new_dist — cópia nova do dist bom em $d.
new_dist() {
  case_n=$((case_n + 1))
  d="$work/case$case_n"
  cp -R "$base" "$d"
}

# expect LABEL RC(0|1) SUBSTRING ARGS...
expect() {
  local label=$1 want=$2 needle=$3 out rc=0
  shift 3
  out=$("${BASH:-bash}" "$0" "$@" 2>&1) || rc=$?
  if [ "$rc" -eq "$want" ]; then
    case "$out" in
      *"$needle"*)
        printf 'ok   %s\n' "$label"
        return 0
        ;;
    esac
  fi
  failed=$((failed + 1))
  printf 'FAIL %s: rc=%s (want %s), output does not match %s\n' "$label" "$rc" "$want" "$needle"
  printf '%s\n' "$out" | awk '{ sub(/::error::/, "error: "); print "     | " $0 }'
}

new_dist; expect "good dist" 0 "OK (version $VERSION" --any-host "$d"
new_dist; expect "no-exec says what it skipped" 0 "NOT CHECKED" --no-exec "$d"

new_dist; rm "$d/trackfw_${VERSION}_darwin_arm64.tar.gz"; resum "$d"
expect "package missing" 1 "expected 6 packages, found 5" --any-host "$d"
new_dist; cp "$d/trackfw_${VERSION}_linux_arm64.tar.gz" "$d/trackfw_${VERSION}_linux_386.tar.gz"; resum "$d"
expect "package extra" 1 "expected 6 packages, found 7" --any-host "$d"
new_dist; mv "$d/trackfw_${VERSION}_linux_arm64.tar.gz" "$d/trackfw_${VERSION}_linux_386.tar.gz"; resum "$d"
expect "package swapped for another platform" 1 "missing package" --any-host "$d"

new_dist; repack "$d" darwin_amd64 other "exit 0"
expect "binary absent" 1 "is not at the root" --any-host "$d"
new_dist; repack "$d" darwin_amd64 bin/trackfw "exit 0"
expect "binary not at the root" 1 "is not at the root" --any-host "$d"
new_dist; repack "$d" windows_amd64 trackfw "exit 0"
expect "windows binary without .exe" 1 "is not at the root" --any-host "$d"
new_dist; repack "$d" linux_arm64 trackfw ""
expect "binary empty" 1 "not a non-empty regular file" --any-host "$d"

new_dist; rm "$d/checksums.txt"
expect "checksums absent" 1 "checksums.txt is missing" --any-host "$d"
new_dist; awk '!/windows_arm64/' "$base/checksums.txt" > "$d/checksums.txt"
expect "checksums incomplete" 1 "does not list" --any-host "$d"
new_dist; printf 'tampered' >> "$d/trackfw_${VERSION}_windows_arm64.tar.gz"
expect "package tampered" 1 "checksum mismatch" --any-host "$d"

new_dist; rm "$d/homebrew/Formula/trackfw.rb"
expect "formula absent" 1 "formula is missing" --any-host "$d"
new_dist; : > "$d/homebrew/Formula/trackfw.rb"
expect "formula empty" 1 "formula is missing" --any-host "$d"

new_dist; repack "$d" linux_amd64 trackfw "echo trackfw version $VERSION; exit 3"
expect "binary exits with error" 1 "binary failed" --any-host "$d"
new_dist; repack "$d" linux_amd64 trackfw "echo trackfw version 0.0.1"
expect "binary reports another version" 1 "expected version" --any-host "$d"

new_dist; rm "$d/metadata.json"
expect "metadata absent" 1 "metadata.json is missing" --any-host "$d"
new_dist; printf '{"tag":"v1"}\n' > "$d/metadata.json"
expect "metadata without version" 1 "cannot read the version" --any-host "$d"
expect "dist absent" 1 "dist directory not found" --any-host "$work/absent"
expect "no dist argument" 1 "usage:" --any-host
expect "unknown flag" 1 "unknown argument" --skip-checks

# O host é simulado por um uname falso, para os dois braços valerem em qualquer máquina.
mkdir "$work/linux" "$work/darwin"
fake_binary "$work/linux/uname" '[ "$1" = "-s" ] && echo Linux || echo x86_64'
fake_binary "$work/darwin/uname" '[ "$1" = "-s" ] && echo Darwin || echo arm64'
real_path=$PATH
new_dist
PATH="$work/linux:$real_path"
expect "default mode executes on Linux x86_64" 0 "OK (version" "$d"
PATH="$work/darwin:$real_path"
expect "default mode refuses another host" 1 "cannot execute" "$d"
PATH=$real_path

if [ "$failed" -ne 0 ]; then
  printf '%s: self-test: %d case(s) failed\n' "$SELF" "$failed" >&2
  exit 1
fi
printf '%s: self-test OK\n' "$SELF"
