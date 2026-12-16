#!/usr/bin/env python3
"""Generate 细品得到 logo concepts logo-1..4.svg (viewBox 0 0 1024)."""
import math, os

OUT = os.path.dirname(os.path.abspath(__file__))
AMBER, AMBER_L, INK = "#D96814", "#E8893A", "#1B1917"


def squircle(cx=512, cy=512, half=412, n=5.0, steps=360):
    pts = []
    for i in range(steps):
        t = 2 * math.pi * i / steps
        c, s = math.cos(t), math.sin(t)
        x = cx + half * math.copysign(abs(c) ** (2 / n), c)
        y = cy + half * math.copysign(abs(s) ** (2 / n), s)
        pts.append(f"{x:.1f},{y:.1f}")
    return "M" + " L".join(pts) + " Z"


PLATE = squircle()


def wrap(body, bg_top, bg_bot, extra_defs=""):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="{bg_top}"/><stop offset="1" stop-color="{bg_bot}"/>
    </linearGradient>
    <linearGradient id="amber" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="{AMBER_L}"/><stop offset="1" stop-color="{AMBER}"/>
    </linearGradient>
    <filter id="shadow" x="-20%" y="-20%" width="140%" height="140%">
      <feDropShadow dx="0" dy="14" stdDeviation="16" flood-color="#3A2A18" flood-opacity="0.16"/>
    </filter>
    <clipPath id="plate"><path d="{PLATE}"/></clipPath>
{extra_defs}  </defs>
  <path d="{PLATE}" fill="url(#bg)" filter="url(#shadow)"/>
  <path d="{PLATE}" fill="none" stroke="#000" stroke-opacity="0.06" stroke-width="2"/>
  <g clip-path="url(#plate)">
{body}
  </g>
</svg>
'''


PAPER = ("#FCFAF5", "#F4EFE4")
FROST = ("#F5F6F9", "#E8EBF1")

# 1. 「品」字印章：顶部琥珀印 + 下方两页翻开的书
logo1 = wrap(f'''    <rect x="397" y="248" width="230" height="214" rx="44" fill="url(#amber)"/>
    <g transform="rotate(-7 497 770)"><rect x="262" y="516" width="228" height="246" rx="44" fill="{INK}"/></g>
    <g transform="rotate(7 527 770)"><rect x="534" y="516" width="228" height="246" rx="44" fill="#6B625A"/></g>''',
             *PAPER)

# 2. 书与茶烟：翻开的书，书脊升起一缕琥珀热气
logo2 = wrap(f'''    <path d="M512 610 C 446 566 338 560 236 590 L 236 760 C 338 732 446 738 512 782 Z" fill="{INK}"/>
    <path d="M512 610 C 578 566 686 560 788 590 L 788 760 C 686 732 578 738 512 782 Z" fill="{INK}"/>
    <path d="M512 612 L 512 780" stroke="{PAPER[0]}" stroke-width="10" stroke-linecap="round"/>
    <path d="M512 548 C 452 494 452 440 512 390 C 568 344 560 284 516 236" fill="none" stroke="url(#amber)" stroke-width="46" stroke-linecap="round"/>
    <path d="M612 524 C 588 494 590 466 614 440" fill="none" stroke="{AMBER_L}" stroke-opacity="0.55" stroke-width="22" stroke-linecap="round"/>''',
             *PAPER)

# 3. 篆刻方印：琥珀印章，阴刻书页 + 耳机
rough = '''    <filter id="rough" x="-5%" y="-5%" width="110%" height="110%">
      <feTurbulence type="fractalNoise" baseFrequency="0.045" numOctaves="2" seed="7" result="n"/>
      <feDisplacementMap in="SourceGraphic" in2="n" scale="7" xChannelSelector="R" yChannelSelector="G"/>
    </filter>
'''
carve = "#FAF7F0"
logo3 = wrap(f'''    <rect x="232" y="232" width="560" height="560" rx="56" fill="url(#amber)" filter="url(#rough)"/>
    <g transform="translate(0 -14)">
      <path d="M318 556 A 194 194 0 0 1 706 556" fill="none" stroke="{carve}" stroke-width="38" stroke-linecap="round"/>
      <rect x="290" y="536" width="66" height="132" rx="28" fill="{carve}"/>
      <rect x="668" y="536" width="66" height="132" rx="28" fill="{carve}"/>
      <path d="M512 560 C 478 538 428 532 386 546 L 386 682 C 428 668 478 672 512 696 Z" fill="{carve}"/>
      <path d="M512 560 C 546 538 596 532 638 546 L 638 682 C 596 668 546 672 512 696 Z" fill="{carve}"/>
    </g>''', *FROST, extra_defs=rough)

# 4. 书签与墨滴：自顶垂下的琥珀书签，V 口下坠一滴墨
logo4 = wrap(f'''    <path d="M422 60 L 602 60 L 602 596 L 512 520 L 422 596 Z" fill="url(#amber)"/>
    <rect x="422" y="60" width="180" height="70" fill="#000" fill-opacity="0.06"/>
    <path d="M512 626 C 542 680 590 706 590 756 A 78 78 0 0 1 434 756 C 434 706 482 680 512 626 Z" fill="{INK}"/>
    <ellipse cx="486" cy="752" rx="13" ry="22" fill="#fff" fill-opacity="0.22" transform="rotate(18 486 752)"/>''',
             *PAPER)

for i, s in enumerate([logo1, logo2, logo3, logo4], 1):
    with open(os.path.join(OUT, f"logo-{i}.svg"), "w") as f:
        f.write(s)
print("ok")
