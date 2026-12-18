// 任务查询（画面上方的"任务查询"钮，原版 _JOBDAILY：客户端按钮送 lssproto_JOBDAILY，服务端 CHAR_JobDaily 照
// data/jobdaily.txt 把条件成立的行送回来，窗口每页 10 项列"编号 / 说明 / 状态"）。服务端这里上线就送、任务旗标一变就重送（QuestLog），
// 客户端和上一份比，新接到 / 完成的任务在聊天栏提示。
// 任务追踪（右上角钉选、任务一览的「追踪」钮、窗口里的打勾）整个取消了（用户 2026-11-27）：看任务状态只用 ESC「任务一览」。

import type { QuestEntry } from "./proto.gen.ts";
import { FONT, measure, type Ui } from "./ui.ts";

/** 清册的名字带「[2.0] 」这种版本前缀：拆成 [版本, 名字] */
export function splitEra(name: string): [string, string] {
  const m = /^\[([0-9.]+)\]\s*(.*)$/.exec(name);
  return m ? [m[1], m[2]] : ["", name];
}
/** 提示拆成「找谁」与「还差什么」 */
export function splitHint(hint: string): [string, string] {
  const [who, need = ""] = (hint ?? "").split("　还差：");
  return [who, need];
}
/** 纪元进度：当前纪元、晋级条件、状态（ready 已具备 / todo 还没有 / max 已通关），任务一览顶上那一行用 */
export interface EraProgress { now: string; goal: string; state: string }

export interface QuestHost {
  ui: Ui;
  chat(text: string, color: string): void;
  se(no: number): void;     // 界面音效
  refresh(): void;          // 向服务端要一次（QuestReq）
}

const W = 8, H = 8;         // 窗口 512×384
const X = 16, Y = 84;       // 靠左放，右边留给任务的详细说明框（DW 格宽）
const DW = 4, DX = X + W * 64 + 8; // 说明框 256 宽，放在任务窗口右边
const PAGE = 10, ROW = 24;
const SE_ACCEPT = 202, SE_DONE = 211;

const isDone = (q: QuestEntry) => q.state.includes("完成") || q.state.includes("结束") || q.state === "[已做]";
const ERA_FILTERS = ["全部", "1.82", "2.0", "2.5", "3.0", "4.0"] as const; // 同服务端 quest.go questEraInfo 的官方版本标签（只到开放的 4.0；5.0 以后的任务不出现）

export class QuestWindow {
  open = false;
  quests: QuestEntry[] = [];
  private page = 0;
  private name = "";
  private loaded = false; // 收过第一份清单（之后的差异才提示）
  private host: QuestHost;

  constructor(host: QuestHost) { this.host = host; }

  /** 进地图画面：清掉旧版存的追踪资料（编号、钉选的任务）；读不到、读到什么都不出错 */
  load(name: string) {
    this.name = name; this.loaded = false;
    try {
      localStorage.removeItem(`sa.quest.track.${name}`);
      localStorage.removeItem(`sa.quest.pin.${name}`);
    } catch { /* 没有就算了 */ }
  }

  /** 服务端送来的任务日志：和上一份比，新出现的行提示 */
  set(list: QuestEntry[], available: QuestEntry[] = [], catalog: QuestEntry[] = [], era: EraProgress = this.era) {
    this.available = available;
    this.catalog = catalog;
    this.era = era;
    const before = new Set(this.quests.map((q) => `${q.id}|${q.state}`));
    if (this.loaded) {
      for (const q of list) {
        if (before.has(`${q.id}|${q.state}`)) continue;
        if (isDone(q)) {
          this.host.chat(`任务完成：${q.name}`, FONT.GREEN);
          this.host.se(SE_DONE);
        } else {
          this.host.chat(`接到任务：${q.name}（${q.state}）${q.hint ? "　→ " + q.hint : ""}`, FONT.YELLOW);
          this.host.se(SE_ACCEPT);
        }
      }
    }
    this.quests = list; this.loaded = true;
    this.page = Math.min(this.page, Math.max(0, Math.ceil(list.length / PAGE) - 1));
  }

  toggle() { this.open = !this.open; if (this.open) { this.page = 0; this.host.refresh(); } }
  available: QuestEntry[] = []; // 可以接的任务（服务端 availableQuests）
  era: EraProgress = { now: "", goal: "", state: "" }; // 纪元进度（QuestLog.eraNow / eraGoal / eraState，服务端 eraprogress.go）
  catalog: QuestEntry[] = [];   // 全部大版本任务清册（分版本打标：[已做]/[进行中]/[可做]/[差前置]/[锁·需X.0]）
  tab = 0;                      // 0 我的任务、1 可接任务、2 版本总览
  eraFilter = 0;                // 版本总览筛选芯片下标（ERA_FILTERS）

  frame(rects: [number, number, number, number][], esc: boolean) {
    if (!this.open) return;
    if (esc) { this.open = false; return; }
    const ui = this.host.ui, x = X, y = Y;
    ui.window(x, y, W, H, "quest-wnd");
    rects.push([x, y, x + W * 64, y + H * 48]);
    const avail = this.tab === 1, catMode = this.tab === 2;
    const eraKey = ERA_FILTERS[this.eraFilter];
    const catFiltered = eraKey === "全部" ? this.catalog : this.catalog.filter((q) => q.name.startsWith(`[${eraKey}]`));
    const list = this.tab === 0 ? this.quests : avail ? this.available : catFiltered;
    const perPage = catMode ? 9 : PAGE;
    let hover = null as QuestEntry | null;
    const pages = Math.max(1, Math.ceil(list.length / perPage));
    this.page = Math.min(this.page, pages - 1);
    const canTake = this.available.filter((q) => q.state === "可接").length;
    const catDone = this.catalog.filter((q) => q.state === "[已做]").length;
    const tabs: [string, number][] = [
      ["我的任务", x + 22],
      [`可接(${canTake})`, x + 112],
      [`版本总览(${catDone}/${this.catalog.length})`, x + 206],
    ];
    tabs.forEach(([t, tx], k) => {
      if (ui.text(tx, y + 16, k === this.tab ? `【${t}】` : ` ${t} `, k === this.tab ? FONT.YELLOW : FONT.AQUA, `quest-tab${k}`) && k !== this.tab) {
        this.tab = k; this.page = 0;
      }
    });
    const sub = `${this.page + 1}/${pages}页`;
    ui.text(x + W * 64 - 24 - measure(sub), y + 16, sub, FONT.GRAY);

    let listTop = y + 70;
    if (catMode) {
      // 版本筛选条：点击按 1.82 / 2.0 / 2.5 / 3.0 / 4.0 切换
      let fx = x + 24;
      ERA_FILTERS.forEach((f, idx) => {
        const lbl = idx === this.eraFilter ? `[${f}]` : ` ${f} `;
        if (ui.text(fx, y + 40, lbl, idx === this.eraFilter ? FONT.YELLOW : FONT.AQUA, `quest-ef${idx}`) && idx !== this.eraFilter) {
          this.eraFilter = idx; this.page = 0;
        }
        fx += measure(lbl) + 6;
      });
      ui.box(x + 24, y + 60, x + W * 64 - 24, y + 61, "rgba(255,255,255,0.25)", true);
      listTop = y + 68;
    } else {
      ui.text(x + 28, y + 44, "编号", FONT.AQUA);
      ui.text(x + 92, y + 44, "任务", FONT.AQUA); ui.text(x + W * 64 - 28 - measure("状态"), y + 44, "状态", FONT.AQUA);
      ui.box(x + 24, y + 62, x + W * 64 - 24, y + 63, "rgba(255,255,255,0.25)", true);
    }
    if (list.length === 0) ui.text(x + 28, listTop, avail ? "现在没有可以接的任务。" : catMode ? "当前版本筛选项暂无任务。" : "目前没有任务记录。", FONT.GRAY);
    list.slice(this.page * perPage, this.page * perPage + perPage).forEach((q, i) => {
      const ry = listTop + i * ROW, done = isDone(q);
      const locked = q.state.startsWith("[锁");
      const unmet = (avail && q.state === "未满足") || q.state === "[差前置]";
      const inProg = q.state === "[进行中]";
      const rowId = `quest-r${i}`;
      if (ui.hitBox(x + 24, ry - 3, x + W * 64 - 24, ry + ROW - 5, rowId, false)) {
        ui.box(x + 24, ry - 3, x + W * 64 - 24, ry + ROW - 5, "rgba(255,255,255,0.08)", true);
        const who = (q.hint ?? "").split("　还差：")[0];
        ui.bottomLine = who ? `${q.name}：找 ${who}` : done ? `${q.name}：已经完成了。` : `${q.name}：还没有相关的提示。`;
        hover = q;
      }
      if (catMode) {
        ui.text(x + 28, ry, `#${q.id}`, FONT.GRAY);
        ui.text(x + 74, ry, q.name, done ? FONT.GREEN : locked ? FONT.GRAY : inProg ? FONT.AQUA : unmet ? FONT.GRAY : FONT.WHITE);
        const stColor = done ? FONT.GREEN : locked ? FONT.RED : inProg ? FONT.AQUA : unmet ? FONT.GRAY : FONT.YELLOW;
        ui.text(x + W * 64 - 26 - measure(q.state), ry, q.state, stColor);
      } else {
        ui.text(x + 32, ry, String(q.id), FONT.WHITE);
        ui.text(x + 92, ry, q.name, done || unmet ? FONT.GRAY : FONT.WHITE);
        ui.text(x + W * 64 - 28 - measure(q.state), ry, q.state, done ? FONT.GREEN : unmet ? FONT.GRAY : FONT.YELLOW);
      }
    });
    const by = y + H * 48 - 60;
    if (this.page > 0 && ui.text(x + 28, by, "《 上一页", FONT.AQUA, "quest-prev")) this.page--;
    if (this.page < pages - 1 && ui.text(x + W * 64 - 28 - measure("下一页 》"), by, "下一页 》", FONT.AQUA, "quest-next")) this.page++;
    if (ui.text(x + W * 32 - 28, y + H * 48 - 36, "关　闭", FONT.AQUA, "quest-close")) this.open = false;
    if (hover) this.detail(hover, rects);
  }

  /** 滑鼠停着的那一项：右边的说明框列任务名、状态、找谁（每个 NPC 一行）、还差什么（每样一行，太长就折行） */
  private detail(q: QuestEntry, rects: [number, number, number, number][]) {
    const ui = this.host.ui, inner = DW * 64 - 40;
    const [who, need] = (q.hint ?? "").split("　还差：");
    const lines: [string, string][] = [];
    const add = (text: string, color: string, indent = "") => {
      let line = "";
      for (const ch of text) {
        if (line && measure(line + ch) > inner) { lines.push([line, color]); line = indent; }
        line += ch;
      }
      if (line) lines.push([line, color]);
    };
    add(q.name, FONT.YELLOW);
    add(`状态：${q.state}`, isDone(q) ? FONT.GREEN : q.state === "未满足" ? FONT.GRAY : FONT.WHITE);
    if (who) {
      lines.push(["找：", FONT.AQUA]);
      for (const n of who.split("、")) add(`　${n}`, FONT.WHITE, "　　");
    }
    if (need) {
      lines.push(["还差：", FONT.AQUA]);
      for (const n of need.split("；")) add(`・${n}`, FONT.WHITE, "　");
    }
    const rows = Math.max(2, Math.ceil((lines.length * 18 + 36) / 48));
    ui.window(DX, Y, DW, rows, "quest-detail");
    rects.push([DX, Y, DX + DW * 64, Y + rows * 48]);
    lines.forEach(([t, c], i) => ui.text(DX + 20, Y + 18 + i * 18, t, c));
  }
}
