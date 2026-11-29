# -*- coding: utf-8 -*-
"""生成 fengmian-gui.exe 的图标（深底 + 金色描边"封"字，呼应封面风格）"""
from PIL import Image, ImageDraw, ImageFont
import os

BASE = os.path.dirname(os.path.abspath(__file__))
FONT = os.path.join(BASE, "..", "fonts", "WangHanZongWeiBei.ttf")
S = 512  # 主画布
GOLD = (248, 216, 0, 255)
GOLD_LIGHT = (255, 236, 120, 255)
DARK_TOP = (58, 26, 20)
DARK_BOT = (26, 13, 10)

img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
draw = ImageDraw.Draw(img)

# 竖向渐变底
grad = Image.new("RGBA", (S, S), (0, 0, 0, 0))
gd = ImageDraw.Draw(grad)
for y in range(S):
    t = y / (S - 1)
    c = (
        int(DARK_TOP[0] + (DARK_BOT[0] - DARK_TOP[0]) * t),
        int(DARK_TOP[1] + (DARK_BOT[1] - DARK_TOP[1]) * t),
        int(DARK_TOP[2] + (DARK_BOT[2] - DARK_TOP[2]) * t),
        255,
    )
    gd.line([(0, y), (S, y)], fill=c)

# 圆角遮罩
mask = Image.new("L", (S, S), 0)
ImageDraw.Draw(mask).rounded_rectangle([0, 0, S - 1, S - 1], radius=104, fill=255)
img.paste(grad, (0, 0), mask)

# 金色细边框
draw.rounded_rectangle([10, 10, S - 11, S - 11], radius=96, outline=GOLD, width=7)
# 内层暗金描边，增加层次
draw.rounded_rectangle([26, 26, S - 27, S - 27], radius=82, outline=(180, 140, 20, 110), width=3)

# 中央"封"字：金色 + 黑描边
try:
    font = ImageFont.truetype(FONT, 300)
    text = "封"
except Exception:
    font = ImageFont.load_default()
    text = "F"

bbox = draw.textbbox((0, 0), text, font=font, stroke_width=14)
tw, th = bbox[2] - bbox[0], bbox[3] - bbox[1]
tx = (S - tw) / 2 - bbox[0]
ty = (S - th) / 2 - bbox[1]
draw.text((tx, ty), text, font=font, fill=GOLD, stroke_width=14, stroke_fill=(0, 0, 0, 255))

out = os.path.join(BASE, "app.ico")
sizes = [(256, 256), (128, 128), (64, 64), (48, 48), (32, 32), (16, 16)]
img.save(out, format="ICO", sizes=sizes)
img.resize((256, 256), Image.LANCZOS).save(os.path.join(BASE, "_icon_preview.png"))
print("已生成:", out, os.path.getsize(out), "字节")
