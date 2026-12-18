// ESC「复制建队」工作台（用户 2026-12-02 定，见 reports/建队与手控_定稿_2026-12-02.md 第 3 节）：
//   左边是名册（队长 + 1~4 号队友），右边是选中那一位的配置；点装备、宠物的格子，右边原地展开成选择格，右键或「返回」退出。
//   头目配置（/clone preset boss）才有定制区：定位、加点方案、四属性、武器、铠甲、饰品 ×2、出战宠、备用宠；
//   刷怪配置只有名册与定位（定制区整块不出现，写一句「头目配置才能改」）。
//   可选的装备、宠物都是服务端扫玩家自己的东西送来的（CloneRoster.weapons / armors / decos / pets），这里不写死任何清单；
//   每一格另有一项「默认」（装备）或「随机」（宠物）。选好送 CloneConfig，服务端校验后回传新名册。
//   界面少字：标题短、没有引导长句，按钮只写短词，解释放悬停说明（ui.bottomLine）。

import type { CloneProfileOpt, CloneSlot, PartyMember, S2CCloneRoster, S2CPets, S2CStatus } from "./proto.gen.ts";
import { FONT, SYS, measure, type Ui } from "./ui.ts";

export type PickKind = "weapon" | "armor" | "deco1" | "deco2" | "pet" | "spare" | "ride" | "ride_all" | "profile";

/** 加点方案（键与服务端 cloneStatProfiles 一一对应；权重写在悬停说明里） */
export const STAT_OPTS: { key: string; label: string; hint: string }[] = [
  { key: "auto", label: "默认", hint: "沿用档案的配点" },
  { key: "spd_ctrl", label: "全敏精灵", hint: "体20 腕0 耐10 敏70（比例）" },
  { key: "spd_atk", label: "高敏攻人", hint: "体15 腕40 耐5 敏40（比例）" },
  { key: "pwr_atk", label: "重攻暴力", hint: "体15 腕65 耐5 敏15（比例）" },
  { key: "bal_atk", label: "攻敏均衡", hint: "体25 腕40 耐10 敏25（比例）" },
  { key: "fast_doc", label: "高敏医生", hint: "体40 腕0 耐15 敏45（比例）" },
  { key: "slow_doc", label: "慢敏血医", hint: "体50 腕0 耐30 敏20（比例）" },
  { key: "tank_doc", label: "铁盾血防", hint: "体55 腕0 耐35 敏10（比例）" },
];

/** 四属性（键与服务端 cloneElemProfiles 一一对应） */
export const ELEM_OPTS: { key: string; label: string; hint: string; color: string }[] = [
  { key: "auto", label: "跟本体", hint: "地水火风和你一样", color: FONT.WHITE },
  { key: "e10", label: "纯地10", hint: "地 10", color: FONT.YELLOW },
  { key: "w10", label: "纯水10", hint: "水 10", color: FONT.BLUE2 },
  { key: "f10", label: "纯火10", hint: "火 10", color: FONT.RED },
  { key: "a10", label: "纯风10", hint: "风 10", color: FONT.GREEN },
  { key: "e5w5", label: "地5水5", hint: "地 5 水 5", color: FONT.WHITE },
  { key: "w5f5", label: "水5火5", hint: "水 5 火 5", color: FONT.WHITE },
  { key: "f5a5", label: "火5风5", hint: "火 5 风 5", color: FONT.WHITE },
  { key: "a5e5", label: "风5地5", hint: "风 5 地 5", color: FONT.WHITE },
];

export const ROLES: { key: string; label: string; color: string; hint: string }[] = [
  { key: "dps", label: "输出", color: FONT.YELLOW, hint: "输出合击：自动合击集火" },
  { key: "healer", label: "奶妈", color: FONT.GREEN, hint: "奶妈辅助：救人、解控、补血" },
  { key: "control", label: "控场", color: FONT.PURPLE, hint: "控场精灵：用精灵放异常与场地" },
];

export const roleLabel = (r: string) => ROLES.find((x) => x.key === r)?.label ?? "输出";
export const statLabel = (k: string) => STAT_OPTS.find((x) => x.key === (k || "auto"))?.label ?? "默认";
export const elemLabel = (k: string) => ELEM_OPTS.find((x) => x.key === (k || "auto"))?.label ?? "跟本体";

/** 选择格里的一项 */
export interface PickEntry { value: string; label: string; info: string; tag: string; on: boolean }

export const PICK_TITLE: Record<PickKind, string> = { weapon: "武器", armor: "铠甲", deco1: "饰品1", deco2: "饰品2", pet: "出战宠", spare: "备用宠", ride: "坐骑", ride_all: "统一坐骑", profile: "方案存档" };

/** 选择格的内容：第一项是「默认」（装备/坐骑）/「随机」（宠物），后面是服务端送来的、玩家自己有的东西；on 标出现在选着的那一项 */
export function pickEntries(r: S2CCloneRoster, s: CloneSlot, kind: PickKind): PickEntry[] {
  if (kind === "ride" || kind === "ride_all") {
    const slots = r.slots ?? [];
    const cur = kind === "ride"
      ? (s.ride ?? "")
      : (slots.length > 0 && slots.every((x) => (x.ride ?? "") === (slots[0].ride ?? "")) ? (slots[0].ride ?? "") : "__mixed__");
    const out: PickEntry[] = [{
      value: "auto",
      label: kind === "ride_all" ? "全部默认" : "默认",
      info: kind === "ride_all" ? "4 名队友全部恢复默认坐骑" : "沿用默认坐骑",
      tag: "",
      on: !cur,
    }];
    for (const p of r.rides ?? []) out.push({ value: p.ref, label: `${p.name} Lv.${p.level}`, info: p.info, tag: p.where, on: !!cur && cur === p.ref });
    return out;
  }
  if (kind === "pet" || kind === "spare") {
    const cur = kind === "pet" ? s.pet : s.spare;
    const out: PickEntry[] = [{ value: "auto", label: "随机", info: "照旧从同版本的宠物里随机抽", tag: "", on: !cur }];
    for (const p of r.pets ?? []) out.push({ value: p.ref, label: `${p.name} Lv.${p.level}`, info: p.info, tag: p.where, on: cur === p.ref });
    return out;
  }
  const list = kind === "weapon" ? r.weapons : kind === "armor" ? r.armors : r.decos;
  const cur = kind === "weapon" ? s.weapon : kind === "armor" ? s.armor : kind === "deco1" ? s.deco1 : s.deco2;
  const out: PickEntry[] = [{ value: "auto", label: "默认", info: "沿用档案的装备", tag: "", on: !cur }];
  for (const o of list ?? []) out.push({ value: String(o.id), label: o.name, info: o.info, tag: o.where, on: cur === o.id });
  return out;
}

/** 超过 maxPx 宽的字截短（measure 量宽，末尾补「…」） */
export function clipText(text: string, maxPx: number, width: (s: string) => number = measure): string {
  if (width(text) <= maxPx) return text;
  let s = text;
  while (s.length > 1 && width(s + "…") > maxPx) s = s.slice(0, -1);
  return s + "…";
}

export interface BenchDeps {
  ui: Ui;
  sendCmd(text: string): void;
  sendConfig(slot: number, field: string, value: string): void;
  party(): (PartyMember | null)[];
  status(): S2CStatus | null;
  pets(): S2CPets | null;
  /** 按两下确认（menus.ts 的 confirmTwice / isArmed） */
  confirmTwice(id: string): boolean;
  isArmed(id: string): boolean;
}

const PICK_COLS = 2;
const PICK_ROWS = 11;

export class CloneBench {
  roster: S2CCloneRoster | null = null;
  private sel = 1;
  private picker: { kind: PickKind; page: number } | null = null;

  private d: BenchDeps;
  constructor(d: BenchDeps) { this.d = d; }

  /** 服务端回传的名册（每次改动、每次 /clone info 都会送） */
  onRoster(m: S2CCloneRoster) { this.roster = m; }

  /** 打开面板时：回到主视图 */
  reset() { this.picker = null; }

  private slotOf(i: number): CloneSlot | undefined { return this.roster?.slots?.find((s) => s.slot === i); }

  /** left：文字靠左（选择格里一项一行）；reserve：右边留给标签的宽度 */
  private btn(x: number, y: number, w: number, h: number, label: string, id: string, color: string, hint: string, on: boolean, onClick: () => void, opts?: { left?: boolean; reserve?: number }) {
    const ui = this.d.ui;
    const hov = ui.hitBox(x, y, x + w, y + h, id, false);
    ui.box(x, y, x + w, y + h, on ? "rgba(132,82,16,0.92)" : hov ? "rgba(255,216,74,0.22)" : "rgba(255,255,255,0.07)", true);
    ui.box(x, y, x + w, y + h, on ? "#ffd84a" : hov ? "#ffd84a" : "rgba(255,255,255,0.26)", false);
    const text = clipText(label, w - 8 - (opts?.reserve ?? 0));
    ui.text(opts?.left ? x + 8 : x + Math.max(4, Math.floor((w - measure(text)) / 2)), y + Math.floor((h - 14) / 2), text, on ? FONT.YELLOW : color);
    if (hov && hint) ui.bottomLine = clipText(hint, 780);
    if (ui.clicked(id)) onClick();
  }

  /** 画在窗口内衬里（外框由 menus.ts 画）：(wx, wy) 是窗口左上角 */
  frame(wx: number, wy: number, W: number, H: number, back: () => void, close: () => void) {
    const ui = this.d.ui;
    const r = this.roster;
    const boss = r?.mode === "boss";
    const x = wx + 28, innerW = W * 64 - 56;
    ui.box(wx + 20, wy + 44, wx + W * 64 - 20, wy + H * 48 - 16, "rgba(18,12,7,0.86)", true);
    ui.box(wx + 20, wy + 44, wx + W * 64 - 20, wy + H * 48 - 16, "#7b5e36", false);

    // 标题行：短标题 + 配置标签与人数
    ui.text(x, wy + 51, "复制建队", FONT.YELLOW);
    const count = this.d.party().filter((m) => !!m).length || 1;
    const tag = `${boss ? "头目 5转140" : "刷怪"}　队伍 ${count}/5`;
    ui.text(x + innerW - measure(tag), wy + 51, tag, boss ? FONT.AQUA : FONT.WHITE);

    // 操作行：加一名 / 满编 / 同步 / 解散 / 集火 / 照抄本人（说明放悬停）
    const bw = Math.floor((innerW - 5 * 6) / 6);
    const yAct = wy + 72;
    const act = (i: number, label: string, id: string, color: string, hint: string, on: boolean, fn: () => void) =>
      this.btn(x + i * (bw + 6), yAct, bw, 22, label, id, color, hint, on, fn);
    act(0, "＋1 名", "cb-add", FONT.GREEN, "召唤 1 名陪打队友。", false, () => this.d.sendCmd("/clone add"));
    act(1, "★ 满编", "cb-full", FONT.YELLOW, "补齐 4 名陪打队友，5 人满编。", false, () => this.d.sendCmd("/clone full"));
    act(2, "↻ 同步", "cb-sync", FONT.AQUA, "队友马上对齐你的现况并满血满气（开打前也会自动对齐）。", false, () => this.d.sendCmd("/clone sync"));
    const clearArmed = this.d.isArmed("cb-clear");
    this.btn(x + 3 * (bw + 6), yAct, bw, 22, clearArmed ? "确认？" : "✕ 解散", "cb-clear", clearArmed ? SYS.RED : FONT.RED,
      clearArmed ? "3 秒内再按一下才会解散并收回所有分身队友。" : "解散并收回所有分身队友（要按两下确认）。配置会记住。", false,
      () => { if (this.d.confirmTwice("cb-clear")) this.d.sendCmd("/clone clear"); });
    const focus = r?.focus ?? true, mirror = r?.mirror ?? false;
    act(4, focus ? "集火: 开" : "集火: 关", "cb-focus", focus ? FONT.GREEN : FONT.GRAY, "开启后输出队友集火你攻击的同一个目标。", false, () => this.d.sendCmd(`/clone focus ${focus ? "off" : "on"}`));
    act(5, mirror ? "照抄: 开" : "照抄: 关", "cb-mirror", mirror ? FONT.GREEN : FONT.GRAY, "开启后队友的人物、战宠、骑宠都和你一样；一改头目配置会自动关掉。", false, () => this.d.sendCmd(`/clone mirror ${mirror ? "off" : "on"}`));

    // 预设行
    const yPre = wy + 98;
    const savedProfs = (r?.profiles ?? []).filter((p) => p.saved).length;
    const profOpen = this.picker?.kind === "profile";
    this.btn(x, yPre, 100, 22, "标准刷怪", "cb-p-grind", FONT.WHITE, "刷怪配置：队友和你同等级、同装备。3 输出 + 1 奶妈。", !boss, () => this.d.sendCmd("/clone preset grind"));
    this.btn(x + 106, yPre, 100, 22, "高难Boss", "cb-p-boss", FONT.WHITE, "头目配置：队友 5 转 140 级，可以逐位定制。2 输出 + 1 控场 + 1 奶妈。", boss, () => this.d.sendCmd("/clone preset boss"));
    if (!boss) {
      this.btn(x + 212, yPre, 100, 22, savedProfs > 0 ? `方案(${savedProfs}/4)` : "方案存档", "cb-prof", FONT.AQUA,
        "保存或一键读取建队方案（最多 4 组，含刷怪与头目全套配置）。", profOpen,
        () => { this.picker = profOpen ? null : { kind: "profile", page: 0 }; });
      // 刷怪配置的队友装备：抄本体（默认）/ 普通套（用户 2026-12-02 批准；头目配置与照抄本人时不生效）
      const plain = r?.plain ?? false;
      this.btn(x + innerW - 100, yPre, 100, 22, plain ? "装备:普通" : "装备:抄本", "cb-gear", plain ? FONT.AQUA : FONT.WHITE,
        plain ? "队友按你的等级带商店货（爪斧枪棍、铠、头盔），一律有骑宠。点一下改回抄本体。"
          : "队友抄你身上穿的装备。点一下改成普通套：按你的等级带商店货，一律有骑宠。",
        plain, () => this.d.sendCmd(`/clone gear ${plain ? "copy" : "plain"}`));
    }
    if (boss) {
      const slots = r?.slots ?? [];
      const unifiedRide = slots.length > 0 && !!(slots[0].ride) && slots.every((x) => x.ride === slots[0].ride);
      this.btn(x + 212, yPre, 100, 22, "统一坐骑", "cb-ride-all", FONT.AQUA,
        "一键把 4 名头目战队友的坐骑统一换成你宠物栏或寄放里的一只坐骑。", unifiedRide,
        () => { this.picker = { kind: "ride_all", page: 0 }; });
      this.btn(x + 318, yPre, 100, 22, savedProfs > 0 ? `方案(${savedProfs}/4)` : "方案存档", "cb-prof", FONT.AQUA,
        "保存或一键读取建队方案（最多 4 组，含刷怪与头目全套配置）。", profOpen,
        () => { this.picker = profOpen ? null : { kind: "profile", page: 0 }; });
      const armed = this.d.isArmed("cb-reset");
      this.btn(x + innerW - 100, yPre, 100, 22, armed ? "确认？" : "重置", "cb-reset", armed ? SYS.RED : FONT.RED,
        armed ? "3 秒内再按一下才会清掉四位的定制与存档。" : "四位队友回到默认档案，并清掉记住的配置（要按两下确认）。", false,
        () => { if (this.d.confirmTwice("cb-reset")) this.d.sendConfig(0, "reset", ""); });
    }

    this.roster_(wx, wy, x, boss);
    this.panel(wx, wy, boss);

    const footY = wy + H * 48 - 42;
    if (ui.text(wx + W * 32 - 80, footY, "返　回", FONT.YELLOW, "cb-back")) back();
    if (ui.text(wx + W * 32 + 20, footY, "关　闭", FONT.AQUA, "cb-close")) close();
  }

  // ---------------- 左：名册 ----------------

  private roster_(wx: number, wy: number, x: number, boss: boolean) {
    const ui = this.d.ui;
    const cw = 192, y0 = wy + 128;
    const st = this.d.status();
    ui.box(x, y0, x + cw, y0 + 38, "rgba(255,216,74,0.10)", true);
    ui.text(x + 6, y0 + 4, clipText(`队长 ${st?.name ?? "自己"}`, cw - 12), FONT.YELLOW);
    const bp = (this.d.pets()?.pets ?? []).find((p) => p.state === "battle");
    ui.text(x + 6, y0 + 21, clipText(`Lv.${st?.level ?? 1}　宠:${bp ? bp.freeName || bp.name : "无"}`, cw - 12), FONT.WHITE);

    for (let i = 1; i <= 4; i++) {
      const cy = y0 + 44 + (i - 1) * 74, ch = 68;
      const s = this.slotOf(i);
      const id = `cb-card-${i}`;
      if (!s) {
        const hov = ui.hitBox(x, cy, x + cw, cy + ch, id, false);
        ui.box(x, cy, x + cw, cy + ch, hov ? "rgba(255,216,74,0.18)" : "rgba(255,255,255,0.04)", true);
        ui.box(x, cy, x + cw, cy + ch, hov ? "#ffd84a" : "rgba(255,255,255,0.14)", false);
        ui.text(x + 8, cy + 25, `${i}. 空位`, FONT.GRAY);
        if (hov) ui.bottomLine = "点一下召唤 1 名陪打队友。";
        if (ui.clicked(id)) this.d.sendCmd("/clone add");
        continue;
      }
      const on = this.sel === i;
      const hov = ui.hitBox(x, cy, x + cw, cy + ch, id, false);
      ui.box(x, cy, x + cw, cy + ch, on ? "rgba(132,82,16,0.55)" : hov ? "rgba(255,216,74,0.16)" : "rgba(255,255,255,0.05)", true);
      ui.box(x, cy, x + cw, cy + ch, on ? "#ffd84a" : hov ? "#e6be58" : "rgba(255,255,255,0.18)", false);
      ui.text(x + 6, cy + 4, clipText(`${i}. ${s.name}`, cw - 70), FONT.WHITE);
      const lv = `Lv.${s.level}`;
      ui.text(x + cw - 6 - measure(lv), cy + 4, lv, FONT.GRAY);
      const role = ROLES.find((q) => q.key === s.role) ?? ROLES[0];
      ui.text(x + 6, cy + 24, clipText(boss ? `${role.label} · ${statLabel(s.stat)} · ${elemLabel(s.elem)}` : role.label, cw - 12), role.color);
      ui.text(x + 6, cy + 44, clipText(`宠:${s.petName}`, cw - 12), FONT.AQUA);
      if (ui.clicked(id)) { this.sel = i; this.picker = null; }
    }
  }

  // ---------------- 右：配置 / 选择格 ----------------

  private panel(wx: number, wy: number, boss: boolean) {
    const ui = this.d.ui;
    const px = wx + 232, py = wy + 128, pw = 448, ph = 330;
    ui.box(px, py, px + pw, py + ph, "rgba(255,255,255,0.04)", true);
    ui.box(px, py, px + pw, py + ph, "rgba(255,255,255,0.16)", false);
    const r = this.roster;
    if (!r) return;
    if (this.picker?.kind === "profile") {
      this.profileGrid(px, py, pw, r);
      return;
    }
    let s = this.slotOf(this.sel);
    if (!s) { // 选中的位置没人：换到第一个有人的
      const first = r.slots?.[0];
      if (first) { this.sel = first.slot; s = first; }
    }
    if (boss && this.picker?.kind === "ride_all") {
      this.pickGrid(px, py, pw, ph, r, s ?? { slot: 0, name: "", level: 140, role: "dps", stat: "", elem: "", weapon: 0, armor: 0, deco1: 0, deco2: 0, weaponName: "", armorName: "", deco1Name: "", deco2Name: "", pet: "", petName: "", spare: "", spareName: "", ride: "", rideName: "", vital: 0, str: 0, tgh: 0, dex: 0, atk: 0, def: 0, quick: 0, hp: 0, maxHp: 0, mp: 0, maxMp: 0, earth: 0, water: 0, fire: 0, wind: 0 });
      return;
    }
    if (!s) { ui.text(px + 12, py + 12, "先召唤队友", FONT.GRAY); return; }

    if (boss && this.picker) { this.pickGrid(px, py, pw, ph, r, s); return; }
    this.picker = null;

    ui.text(px + 10, py + 8, clipText(`${s.slot}号 ${s.name}`, 300), FONT.YELLOW);
    const lv = `Lv.${s.level}`;
    ui.text(px + pw - 10 - measure(lv), py + 8, lv, FONT.WHITE);

    // 实时面板条
    ui.text(px + 10, py + 28, `耐${s.hp}/${s.maxHp}　气${s.mp}/${s.maxMp}`, FONT.GREEN);
    ui.text(px + 10, py + 46, `体${s.vital} 腕${s.str} 耐${s.tgh} 敏${s.dex}　攻${s.atk} 防${s.def} 敏${s.quick}`, FONT.GRAY);

    // 定位（两种配置都有）
    let y = py + 70;
    ui.text(px + 10, y + 4, "定位", FONT.GRAY);
    const rw = 96;
    ROLES.forEach((ro, k) =>
      this.btn(px + 56 + k * (rw + 6), y, rw, 22, ro.label, `cb-role-${k}`, ro.color, ro.hint, s!.role === ro.key, () => this.d.sendCmd(`/clone role ${s!.slot} ${ro.key}`)));

    if (!boss) {
      ui.text(px + 10, y + 40, "头目配置才能改", FONT.GRAY);
      return;
    }

    // 加点：默认 + 7 种，两行四列
    y += 34;
    ui.text(px + 10, y + 4, "加点", FONT.GRAY);
    const sw = 92;
    STAT_OPTS.forEach((o, k) => {
      const col = k % 4, row = Math.floor(k / 4);
      this.btn(px + 56 + col * (sw + 4), y + row * 26, sw, 22, o.label, `cb-stat-${k}`, FONT.WHITE, o.hint, (s!.stat || "auto") === o.key, () => this.d.sendConfig(s!.slot, "stat", o.key));
    });

    // 属性：跟本体 + 8 种
    y += 64;
    ui.text(px + 10, y + 4, "属性", FONT.GRAY);
    const ew = 72;
    ELEM_OPTS.forEach((o, k) => {
      const col = k % 5, row = Math.floor(k / 5);
      this.btn(px + 56 + col * (ew + 4), y + row * 26, ew, 22, o.label, `cb-elem-${k}`, o.color, o.hint, (s!.elem || "auto") === o.key, () => this.d.sendConfig(s!.slot, "elem", o.key));
    });

    // 装备：武器 / 铠甲 / 饰品1 / 饰品2
    y += 64;
    ui.text(px + 10, y + 4, "装备", FONT.GRAY);
    const gw = 184;
    const gear: [PickKind, string, number][] = [["weapon", s.weaponName, s.weapon], ["armor", s.armorName, s.armor], ["deco1", s.deco1Name, s.deco1], ["deco2", s.deco2Name, s.deco2]];
    gear.forEach(([kind, name, id], k) => {
      const col = k % 2, row = Math.floor(k / 2);
      this.btn(px + 56 + col * (gw + 6), y + row * 26, gw, 22, `${PICK_TITLE[kind]}: ${name}`, `cb-gear-${kind}`, FONT.WHITE,
        id ? "自选的装备；点开更换。" : "档案的默认装备；点开从你自己有的装备里选。", id !== 0, () => { this.picker = { kind, page: 0 }; });
    });

    // 宠物：出战宠 / 备用宠 / 坐骑
    y += 64;
    ui.text(px + 10, y + 4, "宠物", FONT.GRAY);
    const ptW = 122;
    const pets: [PickKind, string, string][] = [["pet", s.petName, s.pet], ["spare", s.spareName, s.spare], ["ride", s.rideName || "默认", s.ride || ""]];
    pets.forEach(([kind, name, ref], k) => {
      const hint = kind === "ride"
        ? (ref ? "自选的坐骑；点开更换（上方「统一坐骑」可一键同步 4 人）。" : "默认坐骑；点开可单独选，或点上方「统一坐骑」同步全队。")
        : (ref ? "自选的宠物；点开更换。" : "随机：从同版本的宠物里抽；点开从你自己的宠物里选。");
      this.btn(px + 56 + k * (ptW + 5), y, ptW, 22, `${PICK_TITLE[kind]}: ${name}`, `cb-pet-${kind}`, FONT.AQUA,
        hint, !!ref, () => { this.picker = { kind, page: 0 }; });
    });
  }

  private profileGrid(px: number, py: number, pw: number, r: S2CCloneRoster) {
    const ui = this.d.ui;
    ui.text(px + 10, py + 8, "建队方案存档（4 组）", FONT.YELLOW);
    this.btn(px + pw - 112, py + 4, 102, 22, "← 返回", "cb-pf-back", FONT.AQUA, "右键也可以返回。", false, () => { this.picker = null; });
    if (ui.mouse.rightClicked) { this.picker = null; return; }

    const list: CloneProfileOpt[] = r.profiles && r.profiles.length > 0
      ? r.profiles
      : [1, 2, 3, 4].map((slot) => ({ slot, saved: false, mode: "", count: 0, summary: "" }));
    list.slice(0, 4).forEach((p, idx) => {
      const cy = py + 38 + idx * 70, ch = 62, bx = px + 10, bw = pw - 20;
      ui.box(bx, cy, bx + bw, cy + ch, p.saved ? "rgba(132,82,16,0.22)" : "rgba(255,255,255,0.04)", true);
      ui.box(bx, cy, bx + bw, cy + ch, p.saved ? "rgba(255,216,74,0.45)" : "rgba(255,255,255,0.16)", false);

      const tag = p.saved ? (p.mode === "boss" ? "高难Boss" : "标准刷怪") : "空槽位";
      ui.text(bx + 10, cy + 8, `方案 ${p.slot}`, p.saved ? FONT.YELLOW : FONT.GRAY);
      ui.text(bx + 70, cy + 8, tag, p.saved ? (p.mode === "boss" ? FONT.AQUA : FONT.GREEN) : FONT.GRAY);
      ui.text(bx + 10, cy + 34, clipText(p.saved ? p.summary : "点击右侧「保存」记下当前全队配置", bw - 210), p.saved ? FONT.WHITE : FONT.GRAY);

      const btnY = cy + 20;
      if (p.saved) {
        this.btn(bx + bw - 194, btnY, 58, 24, "读取", `cb-pf-load-${p.slot}`, FONT.GREEN,
          `一键恢复「方案 ${p.slot}」（${p.summary}），自动调齐人数与全套配置。`, false,
          () => { this.d.sendConfig(p.slot, "profile_load", ""); this.picker = null; });
      }
      this.btn(bx + bw - 130, btnY, 58, 24, "保存", `cb-pf-save-${p.slot}`, FONT.YELLOW,
        p.saved ? `用当前全队配置覆盖「方案 ${p.slot}」。` : `把当前全队配置（模式/人数/定位/加点/属性/装备/宠物/坐骑）存入「方案 ${p.slot}」。`, false,
        () => { this.d.sendConfig(p.slot, "profile_save", ""); });
      if (p.saved) {
        const delId = `cb-pf-del-${p.slot}`;
        const armed = this.d.isArmed(delId);
        this.btn(bx + bw - 66, btnY, 58, 24, armed ? "确认?" : "清空", delId, armed ? SYS.RED : FONT.RED,
          armed ? `3 秒内再按一下才会清空「方案 ${p.slot}」。` : `清空「方案 ${p.slot}」（按两下确认）。`, false,
          () => { if (this.d.confirmTwice(delId)) this.d.sendConfig(p.slot, "profile_del", ""); });
      }
    });
  }

  private pickGrid(px: number, py: number, pw: number, ph: number, r: S2CCloneRoster, s: CloneSlot) {
    const ui = this.d.ui;
    const pk = this.picker!;
    const entries = pickEntries(r, s, pk.kind);
    const per = PICK_COLS * PICK_ROWS;
    const pages = Math.max(1, Math.ceil(entries.length / per));
    pk.page = Math.min(pk.page, pages - 1);

    ui.text(px + 10, py + 8, pk.kind === "ride_all" ? "全队 统一坐骑" : `${s.slot}号 ${PICK_TITLE[pk.kind]}`, FONT.YELLOW);
    if (pages > 1) {
      const pg = `${pk.page + 1}/${pages}`;
      ui.text(px + pw - 190 - measure(pg), py + 8, pg, FONT.GRAY);
      if (pk.page > 0) this.btn(px + pw - 180, py + 4, 28, 22, "◀", "cb-pk-prev", FONT.WHITE, "", false, () => { pk.page--; });
      if (pk.page < pages - 1) this.btn(px + pw - 148, py + 4, 28, 22, "▶", "cb-pk-next", FONT.WHITE, "", false, () => { pk.page++; });
    }
    this.btn(px + pw - 112, py + 4, 102, 22, "← 返回", "cb-pk-back", FONT.AQUA, "右键也可以返回。", false, () => { this.picker = null; });
    if (ui.mouse.rightClicked) { this.picker = null; return; }

    const cw = Math.floor((pw - 20 - 6) / PICK_COLS), rh = 24;
    entries.slice(pk.page * per, (pk.page + 1) * per).forEach((e, k) => {
      const col = k % PICK_COLS, row = Math.floor(k / PICK_COLS);
      const bx = px + 10 + col * (cw + 6), by = py + 36 + row * (rh + 2);
      this.btn(bx, by, cw, rh, e.label, `cb-pk-${k}`, e.value === "auto" ? FONT.GRAY : FONT.WHITE, e.info ? `${e.info}${e.tag ? `（${e.tag}）` : ""}` : e.tag, e.on, () => {
        this.d.sendConfig(pk.kind === "ride_all" ? 0 : s.slot, pk.kind, e.value);
        this.picker = null;
      }, { left: true, reserve: e.tag ? measure(e.tag) + 6 : 0 });
      if (e.tag) ui.text(bx + cw - 6 - measure(e.tag), by + 5, e.tag, FONT.GRAY);
    });
    if (entries.length === 1) {
      const emptyMsg = pk.kind === "ride" || pk.kind === "ride_all"
        ? "没有可选的坐骑（需已学骑乘证或基础坐骑）"
        : pk.kind === "pet" || pk.kind === "spare"
          ? "没有可选的宠物"
          : "没有可选的装备";
      ui.text(px + 12, py + 66, emptyMsg, FONT.GRAY);
    }
  }
}
