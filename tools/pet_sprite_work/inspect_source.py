import json
from pathlib import Path
from PIL import Image, ImageDraw
root=Path(".")
anim=json.loads((root/"assets/anim/100354.json").read_text())
# image index shards are based on 4096-id chunks
def image_meta(image_id):
    shard=(image_id//4096)*4096
    p=root/"assets/images"/f"{shard//4096:04d}.json"
    data=json.loads(p.read_text())
    base=data.get("base", shard)
    arr=data.get("img", [])
    return arr[image_id-base]
def get_frames(action):
    return action.get("frames", [])
# Show stand animation in all directions, first frame per direction
stand=[a for a in anim["actions"] if a.get("type")==3]
cells=[]
for a in sorted(stand,key=lambda x:x.get("dir",0)):
    fr=get_frames(a)
    if not fr: continue
    image_id=int(fr[0][0])
    m=image_meta(image_id)
    set_id,page,x,y,w,h=m[:6]
    page_path=root/"assets/pages"/("i8" if set_id==0 else "rgba")/f"{page:05d}.webp"
    atlas=Image.open(page_path).convert("RGBA")
    crop=atlas.crop((x,y,x+w,y+h))
    cells.append((a.get("dir"),image_id,crop))
if not cells: raise SystemExit("No stand frames found")
W,H=320,240
sheet=Image.new("RGBA",(W*4,H*((len(cells)+3)//4)),(25,29,38,255))
d=ImageDraw.Draw(sheet)
for i,(direction,image_id,img) in enumerate(cells):
    x=(i%4)*W; y=(i//4)*H
    scale=min((W-30)/img.width,(H-55)/img.height,3)
    img=img.resize((max(1,int(img.width*scale)),max(1,int(img.height*scale))),Image.Resampling.NEAREST)
    sheet.alpha_composite(img,(x+(W-img.width)//2,y+35+(H-45-img.height)//2))
    d.text((x+10,y+10),f"dir={direction} image={image_id}",fill="white")
out=Path("salinthes_source_stand.png")
sheet.save(out)
print(f"created {out} with {len(cells)} direction frames")
