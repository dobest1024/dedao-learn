#!/bin/zsh
# Render logo-N.svg -> logo-N.png (1024) + logo-N-32.png, then preview.png
set -e
cd "$(dirname "$0")"
CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
python3 gen.py
for i in 1 2 3 4; do
  "$CHROME" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=1 \
    --default-background-color=00000000 --window-size=1024,1024 \
    --screenshot="$PWD/logo-$i.png" "file://$PWD/logo-$i.svg" >/dev/null 2>&1
  magick logo-$i.png -resize 32x32 logo-$i-32.png
done
# preview: 4 x 380px tiles + 32px (shown at native and 2x-nearest) row
tiles=()
for i in 1 2 3 4; do
  magick -size 400x520 xc:'#ECE8DF' \
    \( logo-$i.png -resize 360x360 \) -geometry +20+10 -composite \
    \( logo-$i-32.png \) -geometry +150+420 -composite \
    \( logo-$i-32.png -filter point -resize 64x64 \) -geometry +200+404 -composite \
    -font Helvetica -pointsize 22 -fill '#6B625A' -gravity south -annotate +0+18 "$i" \
    tile-$i.png
  tiles+=(tile-$i.png)
done
magick $tiles +append +repage -bordercolor '#ECE8DF' -border 0x20 preview.png
rm -f tile-*.png
echo done
