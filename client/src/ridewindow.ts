// ESC 选单「骑宠资质」（样本，待用户确认）：只看不改的资质表，回答「我现在能骑什么、哪些有资质、哪些能取得但现在还没资质」。
// 数据来自服务端 /rideinfo 送的 NpcWindow kind "psride"（server/internal/world/rideinfo.go）：判定全在服务端，用的就是
// PetRide 同一个 mountSprite，客户端只管画（pswindow.ts 接手收窗口、回传关窗）。文字每行一栏，栏位用 | 分开：
//   foot|取得地点说明
//   row|分组|宠物名|状态|说明|持有        状态 ok / need / locked；持有 "" / have / ride / pool（只在宠物寄放处）

import { FONT, measure, type Ui } from "./ui.ts";

export type RideState = "ok" | "need" | "locked";
export interface RideRow { group: string; name: string; state: RideState; note: string; held: "" | "have" | "ride" | "pool" }
export interface RideInfo { foot: string; rows: RideRow[] }

export const RIDE_STATE_LABEL: Record<RideState, string> = { ok: "可骑", need: "未取得", locked: "未开放" };
export const RIDE_STATE_COLOR: Record<RideState, string> = { ok: FONT.GREEN, need: FONT.YELLOW, locked: "#ff7a5a" }; // 原版红字在石纹底上太暗，用亮一点的红（同 pswindow.ts 的拒绝说明）
const HELD_LABEL = { "": "—", have: "有", ride: "骑乘中", pool: "寄放中" } as const;

export function parseRide(text: string): RideInfo {
  const info: RideInfo = { foot: "", rows: [] };
  for (const line of text.split("\n")) {
    const f = line.split("|");
    if (f[0] === "foot") info.foot = f[1] ?? "";
    else if (f[0] === "row" && f.length >= 6) {
      const state = (["ok", "need", "locked"] as const).find((s) => s === f[3]);
      if (!state) continue;
      info.rows.push({ group: f[1], name: f[2], state, note: f[4], held: f[5] === "have" || f[5] === "ride" || f[5] === "pool" ? f[5] : "" });
    }
  }
  return info;
}

/** 顶上的小结：每种状态几种 */
export function rideCounts(info: RideInfo): Record<RideState, number> {
  const c: Record<RideState, number> = { ok: 0, need: 0, locked: 0 };
  for (const r of info.rows) c[r.state]++;
  return c;
}

/** 画面上的行：可骑、未取得照列；未开放的纪元整组折成最后一行「未开放 N 种」（行数少，一屏放得下） */
export function rideLayout(info: RideInfo): { rows: RideRow[]; lockedCount: number; lockedVers: string[] } {
  const rows = info.rows.filter((r) => r.state !== "locked");
  const locked = info.rows.filter((r) => r.state === "locked");
  return { rows, lockedCount: locked.length, lockedVers: [...new Set(locked.map((r) => r.group))] };
}

const fit = (text: string, width: number) => {
  if (measure(text) <= width) return text;
  let t = text;
  while (t && measure(t + "…") > width) t = t.slice(0, -1);
  return t + "…";
};

const W = 10, H = 11, RH = 18, GAP = 4;

/** 画资质表；点「关　闭」回 true */
export function drawRide(ui: Ui, info: RideInfo, rects?: [number, number, number, number][]): boolean {
  const x = (800 - W * 64) / 2, y = (600 - H * 48) / 2;
  ui.window(x, y, W, H, "ps-ride");
  rects?.push([x, y, x + W * 64, y + H * 48]);
  ui.box(x + 22, y + 38, x + W * 64 - 22, y + H * 48 - 44, "rgba(0,0,0,0.5)", true); // 压暗一层，字才看得清
  const left = x + 28, right = x + W * 64 - 28;
  const title = "＝＝＝　骑宠资质　＝＝＝";
  ui.text(x + (W * 64 - measure(title)) / 2, y + 18, title, FONT.WHITE);

  const c = rideCounts(info);
  const sum = `可骑 ${c.ok} 种　未取得 ${c.need} 种`;
  ui.text(left, y + 42, sum, FONT.YELLOW);
  const rest = `未开放 ${c.locked} 种`;
  ui.text(right - measure(rest), y + 42, rest, FONT.GRAY);

  const cx = { era: left, name: left + 76, state: left + 196, held: left + 268, note: left + 340 };
  ui.text(cx.era, y + 64, "纪元", FONT.AQUA);
  ui.text(cx.name, y + 64, "骑宠", FONT.AQUA);
  ui.text(cx.state, y + 64, "资质", FONT.AQUA);
  ui.text(cx.held, y + 64, "持有", FONT.AQUA);
  ui.text(cx.note, y + 64, "说明（怎么取得）", FONT.AQUA);
  ui.box(left, y + 83, right, y + 84, "rgba(255,255,255,0.25)", true);

  let ry = y + 90, prev = "";
  const lay = rideLayout(info);
  for (const r of lay.rows) {
    if (r.group !== prev) {
      if (prev) { ry += GAP; ui.box(left, ry - 3, right, ry - 2, "rgba(255,255,255,0.12)", true); }
      ui.text(cx.era, ry, r.group, FONT.YELLOW);
      prev = r.group;
    }
    ui.text(cx.name, ry, r.name, r.state === "ok" ? FONT.GREEN : r.state === "need" ? FONT.WHITE : FONT.GRAY);
    ui.text(cx.state, ry, RIDE_STATE_LABEL[r.state], RIDE_STATE_COLOR[r.state]);
    ui.text(cx.held, ry, HELD_LABEL[r.held], r.held === "ride" ? FONT.AQUA : r.held === "have" ? FONT.WHITE : r.held === "pool" ? FONT.YELLOW : FONT.GRAY);
    ui.text(cx.note, ry, fit(r.note, right - cx.note), r.state === "need" ? FONT.WHITE : FONT.GRAY);
    ry += RH;
  }
  if (lay.lockedCount) {
    ry += GAP; ui.box(left, ry - 3, right, ry - 2, "rgba(255,255,255,0.12)", true);
    ui.text(cx.era, ry, fit(`◆ 未开放 ${lay.lockedCount} 种（${lay.lockedVers.join("、")}），纪元到了才会列出`, right - cx.era), RIDE_STATE_COLOR.locked);
  }
  if (!info.rows.length) ui.text(left + 8, y + 100, "没有收到骑宠资料。", FONT.GRAY);

  if (info.foot) ui.text(left, y + H * 48 - 64, fit(info.foot, right - left), FONT.GRAY);
  return ui.text(x + W * 32 - measure("关　闭") / 2, y + H * 48 - 34, "关　闭", FONT.AQUA, "ps-ride-close");
}
