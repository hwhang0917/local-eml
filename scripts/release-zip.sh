#!/bin/sh
# Packs one release binary into local-eml-<os>-<arch>.zip together with the
# texts its licenses ask to travel with it: the project's GPL-3.0 LICENSE, the
# notices of every bundled npm package and Go module, and a README that says
# where the source code for this exact version lives.
#
# The bare binaries still ship next to the zips: install.sh, install.ps1, the
# in-app updater, Homebrew, Scoop, AUR and winget all fetch them by name.
#
# usage: release-zip.sh <binary> <os> <arch> <version> <notices> <out.zip>
set -eu

BIN=$1
OS=$2
ARCH=$3
VERSION=$4
NOTICES=$5
OUT=$6

ROOT=$(cd "$(dirname "$0")/.." && pwd)
REPO=${GITHUB_REPOSITORY:-hwhang0917/local-eml}
NAME=local-eml
EXE=$NAME
[ "$OS" = windows ] && EXE=$NAME.exe

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
DIR="$WORK/$NAME-$OS-$ARCH"
mkdir "$DIR"

install -m 0755 "$BIN" "$DIR/$EXE"

# Text files get the platform's line endings (CRLF on Windows, so older
# Notepad shows the line breaks).
crlf() {
  if [ "$OS" = windows ]; then sed 's/\r$//; s/$/\r/' "$1"; else sed 's/\r$//' "$1"; fi
}

crlf "$ROOT/LICENSE" > "$DIR/LICENSE.txt"
crlf "$NOTICES" > "$DIR/THIRD_PARTY_NOTICES.txt"

if [ "$OS" = windows ]; then
  RUN="Double-click $EXE. Run \"$EXE --help\" in a terminal for the other commands."
else
  RUN="Run ./$EXE from this folder (it opens in its own window), or ./$EXE --help
for the other commands."
fi

cat > "$WORK/README.txt" <<EOF
Local Eml v$VERSION ($OS/$ARCH)
Private, local archive and viewer for .eml email files.

$RUN

Copyright (C) 2026 hwhang0917

This program is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation, version 3. It is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY
or FITNESS FOR A PARTICULAR PURPOSE. See LICENSE.txt for the full license.

Source code for this exact version:
  https://github.com/$REPO/tree/v$VERSION
  (also attached to the release as "Source code (zip)" and "(tar.gz)")
Build instructions: docs/DEVELOPMENT.md in the source.

THIRD_PARTY_NOTICES.txt lists the open-source components built into Local
Eml, with their copyright notices and license texts. The app shows the same
files under Settings > Attributions, and "local-eml license" prints them.

Documentation: https://local-eml.runfridge.dev/
EOF
crlf "$WORK/README.txt" > "$DIR/README.txt"

# Info-ZIP keeps the executable bit on Linux, so the binary runs as unzipped.
# -X drops extra attributes (uid/gid, timestamps beyond mtime).
rm -f "$OUT"
OUT_ABS=$(cd "$(dirname "$OUT")" && pwd)/$(basename "$OUT")
(cd "$WORK" && zip -q -r -X -9 "$OUT_ABS" "$NAME-$OS-$ARCH")
ls -lh "$OUT"
