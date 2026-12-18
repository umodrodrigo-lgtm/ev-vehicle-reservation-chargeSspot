#!/usr/bin/env bash
# Converts the ChargeSpot IVR recordings into Asterisk's formats (8 kHz mono WAV and A-law)
# and installs them in /var/lib/asterisk/sounds/en/chargespot.
#
# Usage (as root): ./convert-sounds.sh /path/to/recordings
# Expected input names (any format ffmpeg reads: wav, m4a, mp3...):
#   intro, press-any-key, repeat-menu, invalid, goodbye, and 0 .. 9 for the digits.
# Output names: intro.alaw, ..., digit-0.alaw ... digit-9.alaw (plus .wav copies).
set -euo pipefail

src="${1:?usage: $0 /path/to/recordings}"
dst=/var/lib/asterisk/sounds/en/chargespot
mkdir -p "$dst"

convert() { # $1 = input file, $2 = output base name
  ffmpeg -nostdin -y -loglevel error -i "$1" -ar 8000 -ac 1 -c:a pcm_s16le "$dst/$2.wav"
  ffmpeg -nostdin -y -loglevel error -i "$1" -ar 8000 -ac 1 -c:a pcm_alaw -f alaw "$dst/$2.alaw"
  echo "ok  $2"
}

find_input() { # first file in $src whose name starts with "$1."
  find "$src" -maxdepth 1 -type f -name "$1.*" | head -n1
}

for name in intro press-any-key repeat-menu invalid goodbye; do
  f="$(find_input "$name")"
  if [ -n "$f" ]; then convert "$f" "$name"; else echo "MISSING $name" >&2; fi
done
for d in 0 1 2 3 4 5 6 7 8 9; do
  f="$(find_input "$d")"
  if [ -n "$f" ]; then convert "$f" "digit-$d"; else echo "MISSING digit $d" >&2; fi
done

chown -R asterisk:asterisk "$dst"
echo "Installed $(ls "$dst"/*.alaw | wc -l) prompts in $dst (expected 15)."
