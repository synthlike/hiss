#!/bin/sh
# Regenerates the README's screenshots: internal/ui/shots_test.go draws each
# scene with the real editor as an HTML terminal window, in both themes, and
# headless Chrome takes it. Set CHROME to use another Chrome or Chromium.
set -eu
cd "$(dirname "$0")/../.."
chrome=${CHROME:-"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

for theme in dark light; do
	go test -tags shots -run TestShots ./internal/ui -args -out "$tmp" -theme "$theme"
done
# Each row is 22px, plus 70px for window chrome and padding.
for f in "$tmp"/*.html; do
	rows=$(grep -c '<div class="r">' "$f")
	height=$((70 + 22 * rows))
	"$chrome" --headless=new --disable-gpu --hide-scrollbars --user-data-dir="$tmp/chrome" \
		--force-device-scale-factor=2 --window-size=1039,"$height" \
		--screenshot="docs/screenshots/$(basename "$f" .html).png" "file://$f" >/dev/null 2>&1
done
ls docs/screenshots/*.png
