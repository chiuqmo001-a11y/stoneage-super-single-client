// ESC 选单「宠物图鉴」：和「任务一览」同一种风格的只看不改的图鉴窗口。
// 数据来自服务端 /pokedexwin 送的 NpcWindow kind "psdex"（server/internal/world/pokedexwin.go）：已收录、名册（共几种）、
// 加成与下一档、没开放纪元的数量、每一种的属性与在哪能得到——都是服务端现成的资料，客户端只管排版（pswindow.ts 接手收窗口、回传关窗）。
// 系别分组用原版相簿表（petfamily.ts 的 groupByFamily，和 ASSA 宠物百科共用）。文字格式：
//   head|已收录|共|目前加成%|下一档需要种数|下一档加成%|当前纪元版本
//   lock|没开放的种数|最早开放的版本
//   row|模板编号|名字|1已收录/0未收录|收录时的名字|地,水,火,风|开放版本|来源(w野外 x兑换 o其他)|在哪能得到

import { FONT, boxColor, measure, type Ui } from "./ui.ts";
import { groupByFamily } from "./petfamily.ts";
import { petStillFrame } from "./petsprite.ts";
import { wrapText } from "./questlist.ts";

const ATTR_NAMES = ["地", "水", "火", "风"];

export interface DexRow { temp: number; name: string; got: boolean; gotName: string; attr: number[]; ver: string; src: string; where: string; sprite: number }
export interface DexInfo { n: number; total: number; pct: number; need: number; nextPct: number; ver: string; lockCount: number; lockVer: string; rows: DexRow[] }

export function parseDex(text: string): DexInfo {
  const d: DexInfo = { n: 0, total: 0, pct: 0, need: 0, nextPct: 0, ver: "", lockCount: 0, lockVer: "", rows: [] };
  const num = (s: string | undefined) => { const v = Number(s); return Number.isFinite(v) ? v : 0; };
  for (const line of text.split("\n")) {
    const f = line.split("|");
    if (f[0] === "head") Object.assign(d, { n: num(f[1]), total: num(f[2]), pct: num(f[3]), need: num(f[4]), nextPct: num(f[5]), ver: f[6] ?? "" });
    else if (f[0] === "lock") { d.lockCount = num(f[1]); d.lockVer = f[2] ?? ""; }
    else if (f[0] === "row" && f.length >= 9) {
      d.rows.push({ temp: num(f[1]), name: f[2], got: f[3] === "1", gotName: f[4], attr: (f[5] ?? "").split(",").map(num), ver: f[6], src: f[7], where: f[8], sprite: num(f[9]) });
    }
  }
  return d;
}

/** 名字相同的不同种（模板编号不同，属性不同）：列表里在名字后面补属性，免得看起来是重复的一行 */
export function dupLabels(rows: readonly DexRow[]): Map<number, string> {
  const count = new Map<string, number>();
  for (const r of rows) count.set(r.name, (count.get(r.name) ?? 0) + 1);
  const out = new Map<number, string>();
  for (const r of rows) {
    if ((count.get(r.name) ?? 0) < 2) continue;
    const a = r.attr.map((v, k) => (v > 0 ? `${ATTR_NAMES[k]}${v}` : "")).filter(Boolean).join("");
    out.set(r.temp, `（${a ? a + " " : ""}#${r.temp}）`);
  }
  return out;
}

export type DexFilter = "all" | "got" | "miss";
export const DEX_FILTERS: { key: DexFilter; label: string }[] = [{ key: "all", label: "全部" }, { key: "got", label: "已收录" }, { key: "miss", label: "未收录" }];

export type DexLine =
  | { kind: "group"; label: string; got: number; total: number }
  | { kind: "pet"; row: DexRow }
  | { kind: "fold"; ver: string; count: number };

/** 按系别分组（系别的先后照原版相簿的顺序），组内照模板编号；筛选时只留符合的宠物，没有宠物的组不出现；没开放纪元的折成一行（只在「全部」里） */
export function buildDexLines(info: DexInfo, filter: DexFilter): DexLine[] {
  const lines: DexLine[] = [];
  for (const g of groupByFamily(info.rows)) {
    const keep = g.rows.filter((r) => filter === "all" || (filter === "got" ? r.got : !r.got));
    if (!keep.length) continue;
    lines.push({ kind: "group", label: g.label, got: g.rows.filter((r) => r.got).length, total: g.rows.length });
    for (const row of keep) lines.push({ kind: "pet", row });
  }
  if (filter === "all" && info.lockCount > 0) lines.push({ kind: "fold", ver: info.lockVer, count: info.lockCount });
  return lines;
}

const ATTR_COLORS = ["#d8b070", FONT.AQUA, "#ff7a5a", FONT.GREEN];
const SRC_LABEL: Record<string, string> = { w: "野外", x: "兑换", o: "其他来源" };

const W = 8, H = 10, PER = 8, RH = 22; // 每页 8 行：底下留够高度放头像

export class DexView {
  private filter: DexFilter = "all";
  private scroll = 0;
  private sel = -1;
  readonly info: DexInfo;

  constructor(info: DexInfo) { this.info = info; }

  /** 画图鉴；点「关　闭」回 true */
  draw(ui: Ui): boolean {
    const wx = (800 - W * 64) / 2, wy = 28, info = this.info;
    ui.window(wx, wy, W, H, "dex-wnd");
    ui.box(wx + 22, wy + 8, wx + W * 64 - 22, wy + H * 48 - 44, "rgba(0,0,0,0.5)", true);
    const left = wx + 28, right = wx + W * 64 - 28;
    ui.text(left, wy + 16, "◆ 宠物图鉴", FONT.YELLOW);
    const era = `当前纪元 ${info.ver}`;
    ui.text(right - measure(era), wy + 16, era, FONT.GRAY);
    const s1 = `已收录 ${info.n} / ${info.total} 种`;
    ui.text(left, wy + 40, s1, FONT.GREEN);
    const s1b = `图鉴加成 全队血攻防敏 +${info.pct}%`;
    ui.text(left + measure(s1) + 28, wy + 40, s1b, FONT.YELLOW);
    ui.text(left, wy + 60, info.need > 0 ? `距下一档（+${info.nextPct}%）还差 ${Math.max(0, info.need - info.n)} 种` : "已满档，不再增加", FONT.AQUA);

    let tx = left;
    const ty = wy + 84;
    for (const f of DEX_FILTERS) {
      const tw = measure(f.label) + 20, id = `dex-f-${f.key}`, on = f.key === this.filter;
      if (ui.hitBox(tx, ty - 3, tx + tw, ty + 19, id, false)) ui.box(tx, ty - 3, tx + tw, ty + 19, "rgba(255,255,255,0.14)", true);
      ui.box(tx, ty - 3, tx + tw, ty + 19, on ? "#ffd84a" : "rgba(255,255,255,0.28)", false);
      ui.text(tx + 10, ty, f.label, on ? FONT.YELLOW : FONT.WHITE);
      if (ui.clicked(id) && !on) { this.filter = f.key; this.scroll = 0; }
      tx += tw + 8;
    }
    ui.box(left, wy + 112, right, wy + 113, "rgba(255,255,255,0.22)", true);

    const lines = buildDexLines(info, this.filter);
    const dups = dupLabels(info.rows);
    const mx = ui.mouse.x, my = ui.mouse.y, over = mx >= wx && mx < wx + W * 64 && my >= wy && my < wy + H * 48;
    const maxScroll = Math.max(0, lines.length - PER);
    if (over) this.scroll += ui.wheel;
    this.scroll = Math.max(0, Math.min(maxScroll, this.scroll));

    const listY = wy + 120;
    if (!lines.length) ui.text(left + 8, listY + 8, info.rows.length ? "这一项下面没有宠物。" : "还没有收到图鉴资料。", FONT.GRAY);
    lines.slice(this.scroll, this.scroll + PER).forEach((ln, i) => {
      const ry = listY + i * RH;
      if (ln.kind === "group") {
        ui.text(left, ry + 3, `◆ ${ln.label}`, FONT.YELLOW);
        const t = `已收录 ${ln.got} / ${ln.total}`;
        ui.text(right - 8 - measure(t), ry + 3, t, ln.got === ln.total ? FONT.GREEN : FONT.GRAY);
        ui.box(left, ry + RH - 3, right, ry + RH - 2, "rgba(255,255,255,0.12)", true);
      } else if (ln.kind === "fold") {
        ui.text(left, ry + 3, `◆ ${ln.ver} 以后：未开放`, FONT.GRAY);
        const t = `共 ${ln.count} 种`;
        ui.text(right - 8 - measure(t), ry + 3, t, FONT.GRAY);
      } else {
        const r = ln.row, id = `dex-r${i}`, on = r.temp === this.sel;
        const hov = ui.hitBox(left, ry, right, ry + RH - 2, id, false);
        if (on || hov) ui.box(left, ry, right, ry + RH - 2, on ? "rgba(255,216,74,0.16)" : "rgba(88,214,255,0.14)", true);
        if (on) ui.box(left, ry, right, ry + RH - 2, "#ffd84a", false); else if (hov) ui.box(left, ry, right, ry + RH - 2, boxColor(), false);
        ui.text(left + 18, ry + 3, r.name, r.got ? FONT.GREEN : FONT.WHITE);
        let nx = left + 18 + measure(r.name) + 6;
        const dup = dups.get(r.temp);
        if (dup) { ui.text(nx, ry + 5, dup, FONT.GRAY, undefined, 12); nx += measure(dup, 12) + 6; }
        // 收录时叫什么（和种名不同才写）
        if (r.got && r.gotName && r.gotName !== r.name) ui.text(nx, ry + 5, `（收录时：${r.gotName}）`, FONT.GRAY, undefined, 12);
        const st = r.got ? "已收录" : "未收录";
        ui.text(right - 8 - measure(st), ry + 3, st, r.got ? FONT.GREEN : FONT.YELLOW);
        if (ui.clicked(id)) this.sel = r.temp;
      }
    });

    // 底部：被点的宠物（头像、属性、在哪能得到）
    const dy = listY + PER * RH + 6;
    ui.box(left, dy - 4, right, dy - 3, "rgba(255,255,255,0.22)", true);
    const picked = info.rows.find((r) => r.temp === this.sel);
    if (!picked) {
      ui.text(left + 4, dy + 8, "点一只宠物，这里显示它的头像、属性和在哪能得到。", FONT.GRAY);
    } else {
      // 游戏贴图（petsprite.ts，和 ASSA 宠物百科同一个取图函数）：站立朝前一帧，框在左边这格里；取不到就留空白
      const f = petStillFrame(ui.assets, picked.sprite);
      if (f) ui.imageClip(f[0], left + 54 + f[1], dy + 100 + f[2], left + 2, dy - 2, left + 106, dy + 112, true);
      const tx0 = left + 112;
      ui.text(tx0, dy + 2, `${picked.name}　${picked.got ? "已收录" : "未收录"}　[${picked.ver}]`, picked.got ? FONT.GREEN : FONT.YELLOW);
      let ax = tx0;
      const attrs = picked.attr.map((v, k) => [ATTR_NAMES[k], v, ATTR_COLORS[k]] as const).filter(([, v]) => v > 0);
      if (!attrs.length) ui.text(ax, dy + 22, "属性：无", FONT.GRAY);
      else {
        ui.text(ax, dy + 22, "属性：", FONT.GRAY); ax += measure("属性：");
        for (const [nm, v, c] of attrs) { const t = `${nm} ${v}　`; ui.text(ax, dy + 22, t, c); ax += measure(t); }
      }
      const where = picked.where ? picked.where : `（资料里没有它的${SRC_LABEL[picked.src] ?? ""}来源）`;
      wrapText(where, right - tx0 - 4, 2).forEach((l, k) => ui.text(tx0, dy + 42 + k * 18, l, picked.where ? FONT.AQUA : FONT.GRAY));
    }

    const footY = wy + H * 48 - 36, n = lines.length;
    if (this.scroll > 0 && ui.text(left, footY, "《 上一页", FONT.AQUA, "dex-prev")) this.scroll = Math.max(0, this.scroll - PER);
    if (this.scroll < maxScroll && ui.text(left + 96, footY, "下一页 》", FONT.AQUA, "dex-next")) this.scroll = Math.min(maxScroll, this.scroll + PER);
    if (n > PER) ui.text(left + 196, footY, `${this.scroll + 1}–${Math.min(n, this.scroll + PER)}／${n}`, FONT.GRAY);
    return ui.text(right - 56, footY, "关　闭", FONT.AQUA, "dex-close");
  }
}
