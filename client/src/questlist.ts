// ESC 选单「任务一览」：任务总表——哪些做完了、哪些正在做、哪些还没做；取代原来的「任务追踪」与「版本进度」。
// 数据就是服务端随任务日志送来的 QuestLog.catalog（server/internal/world/quest.go questCatalog：[已做] / [进行中] /
// [可做] / [差前置] / [锁·需X]，每项带提示与「可重复」标记），和 ASSA「任务」页同一份，客户端不另算状态。
// 排法：顶上是纪元进度（QuestLog.eraNow / eraGoal / eraState，服务端 eraprogress.go，和 /era 同一套资料），再是统计、
// 一排筛选（打开时停在「未完成」），下面按版本分组、每个任务一行（简称 + 状态），点一个任务底部显示它的提示。
// 每个版本的标题行可以点开 / 收起（2026-11-28 用户定）；还没开放的版本也各自列出标题（写「未开放」，默认收起，点开看得到里面有哪些任务），
// 不再把后面的版本并成一行「X 以后：未开放」——那样 3.0、4.0 在晋级前整个看不到。（任务追踪 2026-11-27 取消，这里不再有「追踪」钮。）

import type { QuestEntry } from "./proto.gen.ts";
import { FONT, boxColor, measure, type Ui } from "./ui.ts";
import { splitEra, splitHint, type EraProgress } from "./quests.ts";

export type QStatus = "done" | "going" | "todo" | "unmet" | "locked";

export const STATUS_LABEL: Record<QStatus, string> = { done: "已完成", going: "进行中", todo: "未完成", unmet: "差前置", locked: "未开放" };
export const STATUS_COLOR: Record<QStatus, string> = { done: FONT.GREEN, going: FONT.AQUA, todo: FONT.YELLOW, unmet: FONT.GRAY, locked: FONT.RED };

/** 清册状态 → 一览上的五种状态字样 */
export function statusOf(q: QuestEntry): QStatus {
  const s = q.state;
  if (s === "[已做]") return "done";
  if (s === "[进行中]") return "going";
  if (s === "[差前置]") return "unmet";
  if (s.startsWith("[锁")) return "locked";
  return "todo"; // [可做]
}

/** 名字太长的任务给简称（8 个全角字以内），其余照任务名 */
const SHORT_NAMES: Record<string, string> = {
  "弥生与日美子的友谊": "弥生与日美子",
  "亚姆亚姆的斧头(一)": "亚姆斧头(一)",
  "亚姆亚姆的斧头(二)": "亚姆斧头(二)",
  "哥亚山小猪传情任务(一)": "小猪传情(一)",
  "哥亚山小猪传情任务(二)": "小猪传情(二)",
  "玛蕾菲雅全新宠物力量之谜": "宠物力量之谜",
};
/** 字宽（全角字算 1、半角算 0.5），简称要不超过 8 */
export const nameUnits = (s: string) => [...s].reduce((n, c) => n + (c.charCodeAt(0) < 128 ? 0.5 : 1), 0);
export const MAX_SHORT = 8;
/** 清册里带版本前缀的任务名（「[2.0] 萨姆吉尔任务」）→ 简称 */
export function shortName(full: string): string {
  const name = splitEra(full)[1];
  const s = SHORT_NAMES[name] ?? name;
  if (nameUnits(s) <= MAX_SHORT) return s;
  let t = "";
  for (const c of s) { if (nameUnits(t + c) > MAX_SHORT - 0.5) break; t += c; }
  return t + "…";
}

export type FilterKey = "all" | "todo" | "going" | "done";
export const FILTERS: { key: FilterKey; label: string }[] = [
  { key: "all", label: "全部" }, { key: "todo", label: "未完成" }, { key: "going", label: "进行中" }, { key: "done", label: "已完成" },
];

export type OverviewRow =
  | { kind: "group"; ver: string; done: number; total: number; locked: boolean; open: boolean; count: number }
  | { kind: "task"; q: QuestEntry; status: QStatus; key: string };

export interface Overview { rows: OverviewRow[]; done: number; going: number; todo: number; locked: number }

/** 选中任务用的键：编号＋不带版本的名字（水城爱情故事 A / B 同编号） */
export const taskKey = (q: QuestEntry) => `${q.id}|${splitEra(q.name)[1]}`;

/**
 * 照清册（已按纪元与版本排好）分组出一览的行。每个版本一行标题，标题下面是这个版本在目前筛选里的任务（收起时不列）。
 * filter：全部 = 每个版本都列；未完成 = 有可做 / 差前置任务的版本，加上还没开放的版本（它们也是没做的）；进行中 / 已完成 = 只列有那种任务的版本。
 * fold：玩家点过的版本（true 收起、false 展开）；没点过的照预设——还没开放的收起；已开放的里面，有进行中任务的、
 * 以及最前面一个还有任务没做完的版本展开，其余收起（一打开就看到手上该做的，别的版本只占一行）。
 */
export function buildOverview(catalog: readonly QuestEntry[], filter: FilterKey, fold: ReadonlyMap<string, boolean> = new Map()): Overview {
  const groups: { ver: string; list: QuestEntry[] }[] = [];
  for (const q of catalog) {
    const ver = splitEra(q.name)[0];
    let g = groups.find((x) => x.ver === ver);
    if (!g) { g = { ver, list: [] }; groups.push(g); }
    g.list.push(q);
  }
  const ov: Overview = { rows: [], done: 0, going: 0, todo: 0, locked: 0 };
  for (const q of catalog) {
    const s = statusOf(q);
    if (s === "done") ov.done++; else if (s === "going") ov.going++; else if (s === "locked") ov.locked++; else ov.todo++; // 未完成 = 可做 + 差前置
  }
  const isLocked = (g: { list: QuestEntry[] }) => g.list.every((q) => statusOf(q) === "locked");
  const unfinished = (g: { list: QuestEntry[] }) => g.list.some((q) => { const s = statusOf(q); return s === "todo" || s === "unmet" || s === "going"; });
  const firstOpen = groups.find((g) => !isLocked(g) && unfinished(g))?.ver;
  for (const g of groups) {
    const locked = isLocked(g);
    const keep = g.list.filter((q) => {
      const s = statusOf(q);
      if (filter === "all") return true;
      if (filter === "todo") return s === "todo" || s === "unmet" || (locked && s === "locked");
      return s === filter;
    });
    if (!keep.length) continue;
    const def = locked ? false : g.ver === firstOpen || g.list.some((q) => statusOf(q) === "going");
    const open = fold.has(g.ver) ? !fold.get(g.ver) : def;
    ov.rows.push({ kind: "group", ver: g.ver, done: g.list.filter((q) => statusOf(q) === "done").length, total: g.list.length, locked, open, count: keep.length });
    if (open) for (const q of keep) ov.rows.push({ kind: "task", q, status: statusOf(q), key: taskKey(q) });
  }
  return ov;
}

/** 字串折行：每行不超过 width 像素，最多 maxLines 行，放不下的最后补「…」 */
export function wrapText(text: string, width: number, maxLines: number, m: (t: string) => number = measure): string[] {
  const lines: string[] = [];
  let line = "";
  for (const ch of text) {
    if (line && m(line + ch) > width) { lines.push(line); line = ""; }
    line += ch;
  }
  if (line) lines.push(line);
  if (lines.length <= maxLines) return lines;
  const out = lines.slice(0, maxLines);
  let last = out[maxLines - 1];
  while (last && m(last + "…") > width) last = last.slice(0, -1);
  out[maxLines - 1] = last + "…";
  return out;
}

export interface QuestListHost {
  ui: Ui;
  catalog(): readonly QuestEntry[];
  era(): EraProgress;                    // 纪元进度（服务端送的）
  refresh(): void;                       // 向服务端要一份新的任务日志（QuestReq）
}

const W = 8, H = 11, PER = 11, RH = 22, LIST_TOP = 156; // 列表离窗口上缘的距离（上面是标题、纪元进度、统计、筛选）

export class QuestList {
  private filter: FilterKey = "todo";
  private scroll = 0;
  private sel = "";
  private fold = new Map<string, boolean>(); // 玩家点过的版本：true 收起、false 展开（游戏开着的时候记着，重开窗口不重置）
  private readonly host: QuestListHost;

  constructor(host: QuestListHost) { this.host = host; }

  /** 从 ESC 选单打开：停在「未完成」最上面，要一份新的任务日志 */
  open() { this.filter = "todo"; this.scroll = 0; this.sel = ""; this.host.refresh(); }

  frame(rects: [number, number, number, number][], back: () => void, close: () => void) {
    const host = this.host, ui = host.ui, wx = (800 - W * 64) / 2, wy = 28;
    ui.window(wx, wy, W, H, "ql-wnd");
    rects.push([wx, wy, wx + W * 64, wy + H * 48]);
    ui.box(wx + 22, wy + 8, wx + W * 64 - 22, wy + H * 48 - 44, "rgba(0,0,0,0.5)", true); // 压暗一层，字才看得清
    const left = wx + 28, right = wx + W * 64 - 28;
    const catalog = host.catalog();
    const ov = buildOverview(catalog, this.filter, this.fold);
    const all = buildOverview(catalog, "all", this.fold);

    ui.text(left, wy + 16, "◆ 任务一览", FONT.YELLOW);
    // 纪元进度：当前纪元、晋级下一纪元的条件、现在具备了没有（服务端算好的，和 /era 同一套资料）
    const era = host.era();
    if (era.now) {
      // max：已经是开放的最高纪元，没有下一个（服务端 goal 是空的）：不写状态，也不提后面的版本
      const st = era.state === "ready" ? "已具备晋级条件" : era.state === "max" ? (era.goal ? "已全版本通关" : "") : "尚未具备晋级条件";
      const sc = era.state === "todo" ? FONT.YELLOW : FONT.GREEN;
      ui.text(left, wy + 40, `当前纪元：${era.now}`, FONT.WHITE);
      ui.text(right - measure(st), wy + 40, st, sc);
      wrapText(era.goal, right - left, 2).forEach((l, i) => ui.text(left, wy + 58 + i * 18, l, FONT.GRAY));
    }
    // 统计：已完成 / 进行中 / 未完成（还没开放的不算）
    let sx = left;
    for (const [label, n, color] of [["已完成", all.done, FONT.GREEN], ["进行中", all.going, FONT.AQUA], ["未完成", all.todo, FONT.YELLOW]] as const) {
      const t = `${label} ${n}`;
      ui.text(sx, wy + 96, t, color);
      sx += measure(t) + 28;
    }
    if (all.locked) ui.text(right - measure(`未开放 ${all.locked} 项`), wy + 96, `未开放 ${all.locked} 项`, FONT.GRAY);

    // 筛选
    let tx = left;
    const ty = wy + 120;
    for (const f of FILTERS) {
      const tw = measure(f.label) + 20, id = `ql-f-${f.key}`, on = f.key === this.filter;
      if (ui.hitBox(tx, ty - 3, tx + tw, ty + 19, id, false)) ui.box(tx, ty - 3, tx + tw, ty + 19, "rgba(255,255,255,0.14)", true);
      ui.box(tx, ty - 3, tx + tw, ty + 19, on ? "#ffd84a" : "rgba(255,255,255,0.28)", false);
      ui.text(tx + 10, ty, f.label, on ? FONT.YELLOW : FONT.WHITE);
      if (ui.clicked(id) && !on) { this.filter = f.key; this.scroll = 0; }
      tx += tw + 8;
    }
    ui.box(left, wy + 148, right, wy + 149, "rgba(255,255,255,0.22)", true);

    // 滚轮
    const mx = ui.mouse.x, my = ui.mouse.y, over = mx >= wx && mx < wx + W * 64 && my >= wy && my < wy + H * 48;
    const maxScroll = Math.max(0, ov.rows.length - PER);
    if (over) this.scroll += ui.wheel;
    this.scroll = Math.max(0, Math.min(maxScroll, this.scroll));

    // 列表
    const listY = wy + LIST_TOP;
    if (!ov.rows.length) ui.text(left + 8, listY + 8, catalog.length ? "这一项下面没有任务。" : "还没有收到任务资料。", FONT.GRAY);
    let picked: QuestEntry | null = null;
    ov.rows.slice(this.scroll, this.scroll + PER).forEach((r, i) => {
      const ry = listY + i * RH;
      if (r.kind === "group") {
        // 版本标题：点一下展开 / 收起；还没开放的写「未开放」
        const id = `ql-g${i}`;
        const hov = ui.hitBox(left, ry, right, ry + RH - 2, id, false);
        if (hov) ui.box(left, ry, right, ry + RH - 2, "rgba(255,255,255,0.10)", true);
        ui.text(left, ry + 3, `${r.open ? "▼" : "▶"} ${r.ver} 版`, r.locked ? FONT.GRAY : FONT.YELLOW);
        const t = r.locked ? `未开放　共 ${r.total} 项` : `${r.done}/${r.total} 完成`;
        ui.text(right - 8 - measure(t), ry + 3, t, FONT.GRAY);
        ui.box(left, ry + RH - 3, right, ry + RH - 2, "rgba(255,255,255,0.12)", true);
        if (ui.clicked(id)) this.fold.set(r.ver, r.open);
        if (hov) ui.bottomLine = r.open ? `收起 ${r.ver} 版` : `展开 ${r.ver} 版（${r.count} 项）`;
      } else {
        const id = `ql-r${i}`, on = r.key === this.sel;
        const hov = ui.hitBox(left, ry, right, ry + RH - 2, id, false);
        if (on || hov) ui.box(left, ry, right, ry + RH - 2, on ? "rgba(255,216,74,0.16)" : "rgba(88,214,255,0.14)", true);
        if (on) ui.box(left, ry, right, ry + RH - 2, "#ffd84a", false); else if (hov) ui.box(left, ry, right, ry + RH - 2, boxColor(), false);
        ui.text(left + 18, ry + 3, shortName(r.q.name), r.status === "done" ? FONT.GREEN : r.status === "going" ? FONT.AQUA : r.status === "todo" ? FONT.WHITE : FONT.GRAY);
        const st = STATUS_LABEL[r.status], stx = right - 150;
        ui.text(stx, ry + 3, st, STATUS_COLOR[r.status]);
        if (r.q.repeat) ui.text(stx + measure(st) + 6, ry + 5, "可重复", FONT.GRAY, undefined, 12);
        if (ui.clicked(id)) this.sel = r.key;
        if (hov) ui.bottomLine = `${splitEra(r.q.name)[1]}（${STATUS_LABEL[r.status]}）`;
      }
    });
    picked = catalog.find((q) => taskKey(q) === this.sel) ?? null;

    // 底部：被点的任务的提示
    const dy = listY + PER * RH + 6;
    ui.box(left, dy - 4, right, dy - 3, "rgba(255,255,255,0.22)", true);
    if (!picked) {
      ui.text(left + 4, dy + 6, "点一个任务，这里显示它的下一步。", FONT.GRAY);
    } else {
      const st = statusOf(picked), [who, need] = splitHint(picked.hint);
      ui.text(left + 4, dy + 2, `${splitEra(picked.name)[1]}　${STATUS_LABEL[st]}`, STATUS_COLOR[st]);
      const lines: [string, string][] = [];
      if (st === "done") lines.push(["已经完成了。", FONT.GRAY]);
      else {
        if (who) wrapText(`→ ${who}`, right - left - 8, 2).forEach((l) => lines.push([l, FONT.AQUA]));
        if (need) wrapText(`还差：${need}`, right - left - 8, 2).forEach((l) => lines.push([l, FONT.WHITE]));
        if (!who && !need) lines.push(["（还没有相关的提示）", FONT.GRAY]);
      }
      lines.slice(0, 3).forEach(([l, c], i) => ui.text(left + 4, dy + 22 + i * 18, l, c));
    }

    // 底部：翻页、返回、关闭
    const footY = wy + H * 48 - 36, n = ov.rows.length;
    if (this.scroll > 0 && ui.text(left, footY, "《 上一页", FONT.AQUA, "ql-prev")) this.scroll = Math.max(0, this.scroll - PER);
    if (this.scroll < maxScroll && ui.text(left + 96, footY, "下一页 》", FONT.AQUA, "ql-next")) this.scroll = Math.min(maxScroll, this.scroll + PER);
    if (n > PER) ui.text(left + 196, footY, `${this.scroll + 1}–${Math.min(n, this.scroll + PER)}／${n}`, FONT.GRAY);
    if (ui.text(right - 132, footY, "返　回", FONT.YELLOW, "ql-back")) back();
    if (ui.text(right - 56, footY, "关　闭", FONT.AQUA, "ql-close")) close();
  }
}
