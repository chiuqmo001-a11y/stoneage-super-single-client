import json
from pathlib import Path
from PIL import Image, ImageDraw

root = Path(".")
anim = json.loads((root / "assets/anim/100354.json").read_text())
palette = Image.open(root / "assets/palettes.png").convert("RGBA")
palette_pixels = list(palette.getdata())

def image_meta(image_id):
    shard = (image_id // 4096) * 4096
    p = root / "assets/images" / f"{shard // 4096:04d}.json"
    data = json.loads(p.read_text())
    return data["img"][image_id - data.get("base", shard)]

stand = [a for a in anim["actions"] if a.get("type") == 3]
cells = []
for action in sorted(stand, key=lambda a: a.get("dir", 0)):
    frames = action.get("frames", [])
    if not frames:
        continue
    image_id = int(frames[0][0])
    set_id, page, x, y, w, h, *offsets = image_meta(image_id)
    page_path = root / "assets/pages" / ("i8" if set_id == 0 else "rgba") / f"{page:05d}.webp"
    atlas = Image.open(page_path).convert("RGBA")
    crop = atlas.crop((x, y, x + w, y + h))
    if set_id == 0:
        # i8 atlas stores palette indices in the red channel; index 0 is transparent.
        indexed = crop.getchannel("R")
        rgba = Image.new("RGBA", crop.size, (0, 0, 0, 0))
        src = indexed.load()
        dst = rgba.load()
        for py in range(h):
            for px in range(w):
                index = src[px, py]
                if index:
                    dst[px, py] = palette_pixels[index]
        crop = rgba
    cells.append((action.get("dir"), image_id, crop, offsets))

if not cells:
    raise SystemExit("No stand frames found")

W, H = 320, 240
sheet = Image.new("RGBA", (W * 4, H * ((len(cells) + 3) // 4)), (25, 29, 38, 255))
draw = ImageDraw.Draw(sheet)
for i, (direction, image_id, img, offsets) in enumerate(cells):
    x, y = (i % 4) * W, (i // 4) * H
    scale = min((W - 30) / img.width, (H - 55) / img.height, 3)
    img = img.resize((max(1, int(img.width * scale)), max(1, int(img.height * scale))), Image.Resampling.NEAREST)
    sheet.alpha_composite(img, (x + (W - img.width) // 2, y + 35 + (H - 45 - img.height) // 2))
    draw.text((x + 10, y + 10), f"dir={direction} image={image_id}", fill="white")

out = Path("salinthes_source_stand.png")
sheet.save(out)
print(f"created {out} with {len(cells)} palette-decoded direction frames")
