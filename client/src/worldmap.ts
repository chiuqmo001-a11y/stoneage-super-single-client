// 地图图号的平均色（原版自动地图 map.cpp createAutoMap / getAutoMapColor 的取色）：ASSA 外挂的地图页（Ctrl+M）用它画格子。
// 游戏内原版的自动地图窗口（CG_MAP_WND 26081，MapWindow）已删：Ctrl+M 改开外挂的地图页后它再也打不开（要找回看 git 历史）。

import type { Assets } from "./assets.ts";

type Rgb = [number, number, number] | null;

/** 地图图号 → 平均色（原版 getAutoMapColor：不透明像素在 0 号调色板下的平均 RGB） */
export class TileColors {
  version = 0;
  private colors = new Map<number, Rgb>();
  private queue = new Map<string, Set<number>>();
  private busy = false;
  private palette: ImageData | null = null;
  private readonly assets: Assets;
  private readonly root: string;

  constructor(assets: Assets, root: string) { this.assets = assets; this.root = root; }

  color(mapNumber: number): Rgb {
    if (!mapNumber) return null;
    const c = this.colors.get(mapNumber);
    if (c !== undefined) return c;
    const idx = mapNumber >= 1000000 ? mapNumber : this.assets.tile(mapNumber);
    if (idx === undefined) { this.colors.set(mapNumber, null); return null; }
    const e = this.assets.image(idx);
    if (!e) { this.version++; return null; }
    if (e.page < 0) { this.colors.set(mapNumber, null); return null; }
    const key = `${e.set}/${e.page}`;
    let q = this.queue.get(key);
    if (!q) this.queue.set(key, (q = new Set()));
    q.add(mapNumber);
    this.colors.set(mapNumber, null);
    this.pump();
    return null;
  }

  private async pump() {
    if (this.busy) return;
    this.busy = true;
    try {
      this.palette ??= await this.decode(`${this.root}palettes.png`);
      while (this.queue.size) {
        const [key, nums] = this.queue.entries().next().value!;
        this.queue.delete(key);
        const [set, page] = key.split("/").map(Number);
        const data = await this.decode(`${this.root}pages/${set === 0 ? "i8" : "rgba"}/${String(page).padStart(5, "0")}.${this.assets.pageFormat}`);
        for (const n of nums) {
          const idx = n >= 1000000 ? n : this.assets.tile(n)!;
          const e = this.assets.image(idx)!;
          this.colors.set(n, average(data, e.x, e.y, e.w, e.h, set === 0 ? this.palette : null));
        }
        this.version++;
      }
    } catch (err) {
      console.warn("原版自动地图取色失败", err);
    } finally {
      this.busy = false;
    }
  }

  private async decode(url: string): Promise<ImageData> {
    const bmp = await createImageBitmap(await (await fetch(url)).blob(), { colorSpaceConversion: "none", premultiplyAlpha: "none" });
    const c = new OffscreenCanvas(bmp.width, bmp.height), g = c.getContext("2d")!;
    g.drawImage(bmp, 0, 0);
    bmp.close();
    return g.getImageData(0, 0, c.width, c.height);
  }
}

function average(page: ImageData, x0: number, y0: number, w: number, h: number, pal: ImageData | null): Rgb {
  let r = 0, g = 0, b = 0, n = 0;
  for (let y = y0; y < y0 + h; y++) for (let x = x0; x < x0 + w; x++) {
    const s = (y * page.width + x) * 4;
    if (pal) {
      const k = page.data[s];
      if (k === 0) continue;
      r += pal.data[k * 4]; g += pal.data[k * 4 + 1]; b += pal.data[k * 4 + 2];
    } else {
      if (page.data[s + 3] === 0) continue;
      r += page.data[s]; g += page.data[s + 1]; b += page.data[s + 2];
    }
    n++;
  }
  return n ? [Math.round(r / n), Math.round(g / n), Math.round(b / n)] : null;
}
