#!/bin/zsh
# Render final logo sizes. logo.svg for >=128px, logo-small.svg for <=64px.
set -e
cd "$(dirname "$0")"
CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
python3 final.py
shot() { "$CHROME" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=1 \
  --default-background-color=00000000 --window-size=1024,1024 --screenshot="$PWD/$2" "file://$PWD/$1" >/dev/null 2>&1; }
shot logo.svg logo-1024.png
shot logo-small.svg .small-1024.png
for s in 512 256; do magick logo-1024.png -filter Lanczos -resize ${s}x${s} logo-$s.png; done
for s in 64 32 16; do magick .small-1024.png -filter Lanczos -resize ${s}x${s} logo-$s.png; done
rm -f .small-1024.png
# final preview: big + sizes, light & dark bg for mark
magick -size 1200x620 xc:'#ECE8DF' \
  \( logo-1024.png -resize 520x520 \) -geometry +40+50 -composite \
  logo-256.png -geometry +600+50 -composite \
  logo-64.png -geometry +880+50 -composite \
  logo-32.png -geometry +970+50 -composite \
  logo-16.png -geometry +1030+50 -composite \
  \( logo-32.png -filter point -resize 128x128 \) -geometry +880+180 -composite \
  \( logo-16.png -filter point -resize 128x128 \) -geometry +1030+180 -composite \
  +repage final-preview.png
echo done
