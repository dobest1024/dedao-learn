#!/usr/bin/env python3
"""Final logo (方案 2「书与茶烟」): logo.svg, logo-small.svg, mark.svg."""
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from gen import wrap, PAPER, INK, AMBER_L, OUT  # noqa: E402

LEFT = "M512 610 C 446 566 338 560 236 590 L 236 760 C 338 732 446 738 512 782 Z"
RIGHT = "M512 610 C 578 566 686 560 788 590 L 788 760 C 686 732 578 738 512 782 Z"
STEAM = "M512 540 C 446 488 446 432 512 384 C 572 340 562 280 514 234"


def book(gap, fill=INK, gap_color=PAPER[0]):
    s = f'    <path d="{LEFT}" fill="{fill}"/>\n    <path d="{RIGHT}" fill="{fill}"/>\n'
    if gap_color is None:  # cut the spine out so it stays transparent
        h = gap / 2
        s = (f'    <path d="{LEFT}" fill="{fill}" transform="translate({-h} 0)"/>\n'
             f'    <path d="{RIGHT}" fill="{fill}" transform="translate({h} 0)"/>\n')
    else:
        s += f'    <path d="M512 606 L 512 784" stroke="{gap_color}" stroke-width="{gap}"/>\n'
    return s


# 定稿（≥128px）：主烟 70，浅色短烟 32，书脊缝 16
logo = wrap(book(16) +
            f'    <path d="{STEAM}" fill="none" stroke="url(#amber)" stroke-width="70" stroke-linecap="round"/>\n'
            f'    <path d="M620 528 C 594 498 596 468 622 440" fill="none" stroke="{AMBER_L}" stroke-opacity="0.6" stroke-width="32" stroke-linecap="round"/>',
            *PAPER)

# 小尺寸（16/32/64px）：省略短烟，主烟 92，书脊缝 34，书略抬高
small = wrap('  <g transform="translate(0 -10)">\n' + book(34) +
             f'    <path d="{STEAM}" fill="none" stroke="url(#amber)" stroke-width="92" stroke-linecap="round"/>\n  </g>',
             *PAPER)

# 无底板标志：书 currentColor，热气琥珀（React 组件里可改为 var(--accent-dot)）
mark = f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="206 184 612 612" width="64" height="64">
{book(36, fill="currentColor", gap_color=None)}  <path d="{STEAM}" fill="none" stroke="#D96814" stroke-width="88" stroke-linecap="round"/>
</svg>
'''

for name, s in [("logo.svg", logo), ("logo-small.svg", small), ("mark.svg", mark)]:
    with open(os.path.join(OUT, name), "w") as f:
        f.write(s)
print("ok")
