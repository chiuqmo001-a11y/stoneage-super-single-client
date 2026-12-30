import json
from pathlib import Path
from PIL import Image, ImageDraw

root = Path(".")
out_dir = root / "salinthes_source_frames"
out_dir.mkdir(exist_ok=True)

anim = json.loads((root / "assets/anim/100354.json").read_text())
palette = Image.open(root / "assets/palettes.png").convert("RGBA")
if palette.size != (256, 16):
    raise SystemExit(f"Unexpected palette size: {palette.size}; expected (256, 16)")
# Renderer uses palette row 0: texelFetch(uPal, ivec2(index, 0), 0).
palette_row0 = [palette.getpixel((i, 0)) for i in range(256)]

def image_meta(image_id):
    shard = (image_id // 4096) * 4096
    p = root / "assets/images" / f"{shard // 4096:04d}.json"
    data = json.loads(p.read_text())
    return data["img"][image_id - data.get("base", shard)]

stand = [a for a in anim["actions"] if a.get("type") == 3]
cells = []
metadata = []
for action in sorted(stand, key=lambda a: a.get("dir", 0)):
    frames = action.get("frames", [])
    if not frames:
        continue
    image_id = int(frames[0][0])
    meta = image_meta(image_id)
    set_id, page, x, y, w, h, ox, oy, *extra = meta
    page_path = root / "assets/pages" / ("i8" if set_id == 0 else "rgba") / f"{page:05d}.webp"
    atlas = Image.open(page_path).convert("RGBA")
    crop = atlas.crop((x, y, x + w, y + h))
    if set_id == 0:
        # Indexed atlas: red channel is palette index; index 0 is transparent.
        indexed = crop.getchannel("R")
        rgba = Image.new("RGBA", crop.size, (0, 0, 0, 0))
        src, dst = indexed.load(), rgba.load()
        for py in range(h):
            for px in range(w):
                index = src[px, py]
                if index:
                    dst[px, py] = palette_row0[index]
        crop = rgba
    name = f"stand_dir_{action.get('dir', 0)}_image_{image_id}.png"
    crop.save(out_dir / name)
    cells.append((action.get("dir"), image_id, crop, ox, oy))
    metadata.append({
        "direction": action.get("dir"), "action": "stand", "type": 3,
        "image_id": image_id, "page_set": "i8" if set_id == 0 else "rgba",
        "page": page, "atlas_rect": [x, y, w, h],
        "offset": [ox, oy], "canvas_size": [w, h], "source_extra": extra,
        "file": name, "ticks": action.get("ticks", 0)
    })

if not cells:
    raise SystemExit("No stand frames found")

W, H = 320, 240
sheet = Image.new("RGBA", (W * 4, H * ((len(cells) + 3) // 4)), (25, 29, 38, 255))
draw = ImageDraw.Draw(sheet)
for i, (direction, image_id, img, ox, oy) in enumerate(cells):
    x, y = (i % 4) * W, (i // 4) * H
    scale = min((W - 30) / img.width, (H - 55) / img.height, 3)
    preview = img.resize((max(1, int(img.width * scale)), max(1, int(img.height * scale))), Image.Resampling.NEAREST)
    sheet.alpha_composite(preview, (x + (W - preview.width) // 2, y + 35 + (H - 45 - preview.height) // 2))
    draw.text((x + 10, y + 10), f"dir={direction} image={image_id} offset={ox},{oy}", fill="white")

sheet.save(root / "salinthes_source_stand.png")
(out_dir / "frames.json").write_text(json.dumps(metadata, ensure_ascii=False, indent=2))
print(f"Created {len(cells)} original-size transparent stand frames and metadata in {out_dir}")
