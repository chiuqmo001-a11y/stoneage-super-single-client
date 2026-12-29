// 游戏画面里的菜单窗口，按原客户端 menu.cpp 的 MenuProc 实现：
//   状态窗口（Ctrl+S / C / 画面上方的钮，statusWndNo 0）
//   宠物窗口（Ctrl+P / D / 画面上方的钮，pets.ts）
//   系统窗口（Esc，systemWndNo 0）及其子窗口：原地登出（7 确认窗）、聊天设定（2）、音效设定（3）、背景音乐（4）、滑鼠设定（6），
//   以及单机版加的快捷传送、复制建队、任务一览（questlist.ts，取代任务追踪与版本进度）；骑宠资质、宠物图鉴是服务端送的只看窗口（pswindow.ts）
// 坐标都是原版 800×600 模式下的值（这些窗口原版用 lpDraw->xSize 居中或固定在左上角，不再平移）。

import type { PartyMember, S2CCloneRoster, S2CNpcWindow, S2CPets, S2CStatus, S2CStatusSync } from "./proto.gen.ts";
import { FONT, HIDE_POST25_UI, SYS, byteLen, measure, type Ui, InputBox } from "./ui.ts";
import { ItemWindow } from "./items.ts";
import { TradeWindow } from "./trade.ts";
import { ActionWindow } from "./actions.ts";
import { FamilyWindow } from "./family.ts";
import { PetWindow } from "./pets.ts";
import { VISIBLE_WARP_CATEGORIES, eraShortVer, floorRequiredEra } from "./quickwarp.ts";
import type { Field } from "./field.ts";
import { QuestWindow } from "./quests.ts";
import { QuestList } from "./questlist.ts";
import { album } from "./album.ts";
import { CloneBench } from "./clonewnd.ts";

// 原版图号（anim_tbl.h，按 VER25_RELEASE 求值）
const CG = {
  WND_TITLE_SYSTEM: 26010, WND_TITLE_LOGOUT: 26011, WND_TITLE_CHAT: 26015, WND_TITLE_BGM: 26016, WND_TITLE_SE: 26017,
  WND_TITLE_MOUSE: 26030, WND_TITLE_RESULT: 26018, CLOSE_BTN: 26042, STATUS_GROUP_BTN: 26080,
  STATUS_WND: 26073, STATUS_LV_UP_POINT: 26075, STATUS_UP_BTN: 26076, // directdraw.cpp SetAnimTbl 的 8 位图分支（_NEW_CHARDATA_ 的 55266 不在这套资源里）
};

/** 原版文字调色 FONT_PAL_0..9 的顺序（聊天文字颜色用下标） */
export const FONT_PAL = [FONT.WHITE, FONT.AQUA, FONT.PURPLE, FONT.BLUE, FONT.YELLOW, FONT.GREEN, FONT.RED, FONT.GRAY, FONT.BLUE2, FONT.GREEN2];

// 原版 menu.cpp TransmigrationStr（_TRANS_6 未定义时的 6 项版本）
const ALL_WARP_ENTRIES = VISIBLE_WARP_CATEGORIES.flatMap((c) => c.entries);
const WARP_SHORT_TAB: Record<string, string> = {
  towns: "村庄",
  manors: "九大庄园",
  grind: "练级",
  caves: "特殊区",
  mm: "MM记忆",
};
const WARP_CLICK_GUARD_MS = 450; // 快捷传送窗刚打开时不接受条目点击（见 warpOpenedAt）
const TRANS_STR = ["零", "壹", "贰", "参", "肆", "伍"];

// ---------------------------------------------------------------------------
// 用户设定（原版 saveUserSetting 存在本机文件里，这里存 localStorage）

export interface Settings {
  chatLines: number;   // 显示的聊天行数 0..20（NowMaxChatLine）
  chatColor: number;   // 自己发言的文字颜色 0..9（MyChatBuffer.color）
  voice: number;       // 发言音量 1..10（NowMaxVoice，决定附近频道听得到的范围）
  bgmVolume: number;   // 1..15（t_music_bgm_volume）
  bgmPitches: Record<number, number>; // 每首背景音乐各自的节奏 -8..8（t_music_bgm_pitch[曲子编号]）
  seVolume: number;    // 1..15（t_music_se_volume）
  stereo: boolean;     // stereo_flg
  mute: boolean;       // MuteFlag
  smoothCursor: boolean; // MouseCursorFlag：平滑 = 用系统光标
  hideOthers: boolean; // 人物屏蔽开关
  autoBattle: boolean; // 自动战斗（原版 AI_SELECT）
  quickBattle: boolean; // 快速战斗（额外新功能）：不进战斗画面，照战斗设定自动打完
  showExp: boolean;    // ESC 菜单「战斗奖励」（存档键沿用旧名 showExp，旧设定照旧生效）：开着才在战后提示点券与实际拿到的道具
  names: boolean;      // F11：头顶名字（nameOverTheHeadFlag；原版预设关，这里预设开）
}

const DEFAULTS: Settings = {
  chatLines: 6, chatColor: 0, voice: 3, bgmVolume: 15, bgmPitches: {}, seVolume: 15,
  stereo: true, mute: false, smoothCursor: false, hideOthers: false, autoBattle: false, quickBattle: false,
  showExp: true, names: true,
};
const KEY = "sa.settings";

function loadSettings(): Settings {
  try { return { ...DEFAULTS, ...JSON.parse(localStorage.getItem(KEY) ?? "{}") }; } catch { return { ...DEFAULTS }; }
}
export const settings: Settings = loadSettings();
export function saveSettings() {
  try { localStorage.setItem(KEY, JSON.stringify(settings)); } catch { /* 隐私模式等存不了就算了 */ }
}

const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));

// 手機橫向資訊視窗放大；只作用在各個選單視窗，不縮放地圖與固定 HUD。
const PHONE_LANDSCAPE_WINDOWS = matchMedia("(orientation: landscape) and (pointer: coarse) and (max-height: 600px)");

// ---------------------------------------------------------------------------
// 记录文字（chat.cpp：MAX_CHAT_REGISTY_STR 8 句、每句 26 字节，原版存 data\chatreg.dat）：F1~F8 说出 / 插入预存的话。
// 存 localStorage；原版 F8 预设 "Hi"（面向 NPC 按 F8 就能开对话窗）

const PHRASE_KEY = "sa.chatreg";
const PHRASE_MAX = 26; // 每句最多 26 字节（中文算 2）
const phrases: string[] = (() => {
  const def = ["", "", "", "", "", "", "", "Hi"];
  try {
    const a = JSON.parse(localStorage.getItem(PHRASE_KEY) ?? "null");
    if (Array.isArray(a)) return def.map((d, i) => (typeof a[i] === "string" ? a[i] : d));
  } catch { /* 存不了、读不到就用预设 */ }
  return def;
})();
/** 第 i 句记录文字（0..7 对应 F1..F8），没有就是空字串 */
export function chatPhrase(i: number): string { return (phrases[i] ?? "").trim(); }
function setChatPhrase(i: number, text: string) {
  let out = "", n = 0;
  for (const ch of text) { const w = byteLen(ch); if (n + w > PHRASE_MAX) break; out += ch; n += w; }
  phrases[i] = out;
  try { localStorage.setItem(PHRASE_KEY, JSON.stringify(phrases)); } catch { /* 隐私模式等存不了就算了 */ }
}

// ---------------------------------------------------------------------------

/** 菜单需要的外部操作（由 main.ts 的 FieldScreen 提供） */
export interface MenuHost {
  status: S2CStatus | null;
  party(): (PartyMember | null)[];             // 队伍（0 是队长）
  selfId(): number;
  trade(cmd: string, slot: number, amount: number): void; // lssproto_TD_send
  action(no: number): void;                   // lssproto_AC_send（并换自己的姿势）
  emote(spr: number): void;                   // 打呼 / 冷场（只在自己画面上）
  chat(text: string, color: string): void;   // 原版 StockChatBufferLine
  confirm(text: string, then: (yes: boolean) => void): void; // 原版 commonYesNoWindow
  returnHome(): void;                         // 回记录点
  statUp(stat: number): void;                 // 分配升级点数（0 体力、1 腕力、2 耐力、3 敏捷）
  itemMove(from: number, to: number): void;
  itemUse(slot: number, target: number): void;
  magicUse(slot: number, target: number): void; // 地图上用咒术（lssproto_MU_send）
  dropGold(amount: number): void;               // 丢石币（lssproto_DG_send）
  itemDrop(slot: number, name: string): void;
  petItem(pet: number, from: number, to: number): void; // 宠物身上的道具（lssproto_PetItemEquip_send）
  petSkill(pet: number, skill: number, data: string): void; // 地图上用宠物技能（lssproto_PS_send）
  petState(slot: number, state: string): void;  // 宠物窗口的状态钮（rest / standby / battle）
  petRename(slot: number, name: string): void;
  petDrop(slot: number): void;                  // 由主程序弹确认框
  petRide(slot: number): void;                  // 宠物窗口状态钮循环到「骑乘」时送出；ASSA 也用（lssproto_FM "R|P|格位"，-1 或已骑着时就是下骑）
  canvas: HTMLCanvasElement;                    // 宠物改名的输入框叠在画布上
  logout(): void;                             // 原地登出 → 角色选择
  settingsChanged(): void;
  field(): Field | null;                        // 快捷传送窗显示目前的楼层名（还没进地图时为 null）
  family(text: string): void;                   // lssproto_FM_send
  fmReply(win: S2CNpcWindow, button: number, data: string): void; // 家族窗口的 WN 回传
  walking(): boolean;
  esc(): boolean;                               // 本帧按了 Esc
  currentBgm(): number;                         // 正在播的背景音乐编号（节奏设定用）
  uiSe(no: number): void;                       // 界面音效（这一帧就不再放点击声 217）
  questReq(): void;                             // 任务日志（QuestReq，打开任务窗口时要一次）
  partyKick(slot: number): void;                // 状态窗口队伍页的踢人（lssproto_KTEAM_send）
  sendCmd(text: string): void;                  // 快捷指令（/qwarp、/clone、/ps_info 等）
  sendCloneConfig(slot: number, field: string, value: string): void; // 复制建队的头目配置定制（CloneConfig，服务端校验）
  clearChat(): void;                            // 清空聊天栏记录
  place(): [number, number, number];            // 楼层、x、y
}

type SystemPage = "main" | "questlist" | "warp" | "clone" | "logout" | "chat" | "chatreg" | "se" | "bgm" | "mouse";

/** 战斗结果窗口里的一只宠物 */
export interface ResultPet { name: string; exp: number; lvUp: boolean; }

export class Menus {
  statusOpen = false;  // MenuToggleFlag & JOY_CTRL_S
  systemOpen = false;  // MenuToggleFlag & JOY_ESC
  private page: SystemPage = "main";
  private upHold = { id: "", at: 0, last: 0, sent: 0, max: 0 }; // 状态窗口的加点钮按住不放

  private result: { name: string; exp: number; lvUp: boolean; items: string[]; pets: ResultPet[]; at: number } | null = null;
  pets: S2CPets | null = null; // 宠物栏（宠物窗口用）
  /** 本帧画出的窗口范围。头顶名字画在 2D 覆盖层上，会盖住窗口图，main.ts 用它把窗口下的名字略去 */
  rects: [number, number, number, number][] = [];
  private ui: Ui;
  private host: MenuHost;

  readonly items: ItemWindow;
  readonly trade: TradeWindow;
  readonly actions: ActionWindow;
  readonly family: FamilyWindow;
  readonly petWnd: PetWindow;
  readonly quests: QuestWindow;
  readonly questList: QuestList;
  private cloneBench: CloneBench;

  constructor(ui: Ui, host: MenuHost) {
    this.ui = ui; this.host = host;
    this.cloneBench = new CloneBench({
      ui, sendCmd: (t) => host.sendCmd(t), sendConfig: (s, f, v) => host.sendCloneConfig(s, f, v),
      party: () => host.party(), status: () => host.status, pets: () => this.pets,
      confirmTwice: (id) => this.confirmTwice(id), isArmed: (id) => this.isArmed(id),
    });
    try { album.load(localStorage.getItem("sa-account") ?? ""); } catch { album.load(""); }
    this.items = new ItemWindow({
      ui, level: () => host.status?.level ?? 1, trans: () => host.status?.trans ?? 0,
      mp: () => host.status?.mp ?? 0,
      move: (f, t) => host.itemMove(f, t), use: (s, t) => host.itemUse(s, t), drop: (s, n) => host.itemDrop(s, n),
      magicUse: (s, t) => host.magicUse(s, t), dropGold: (n) => host.dropGold(n), canvas: host.canvas,
      petList: () => this.pets?.pets ?? [], ridePet: () => this.pets?.ride ?? -1,
      petItem: (p, f, t) => host.petItem(p, f, t), notice: (text) => host.chat(text, FONT.YELLOW),
      petSkill: (p, s, d) => host.petSkill(p, s, d),
    });
    this.quests = new QuestWindow({ ui, chat: (t, c) => host.chat(t, c), se: (no) => host.uiSe(no), refresh: () => host.questReq() });
    this.questList = new QuestList({
      ui, catalog: () => this.quests.catalog, era: () => this.quests.era, refresh: () => host.questReq(),
    });
    this.actions = new ActionWindow({ ui, act: (no) => host.action(no), emote: (spr) => host.emote(spr) });
    this.family = new FamilyWindow({
      ui, canvas: host.canvas, send: (t) => host.family(t), reply: (w, b, d) => host.fmReply(w, b, d), chat: (t, c) => host.chat(t, c),
      name: () => host.status?.name ?? "", face: () => host.status?.face ?? 0, pets: () => this.pets?.pets ?? [],
      gold: () => this.items.inv.gold, maxGold: () => this.maxGold, walking: () => host.walking(),
    });
    this.trade = new TradeWindow({
      ui, canvas: host.canvas, items: () => this.items.inv.items, pets: () => this.pets?.pets ?? [], ridePet: () => this.pets?.ride ?? -1,
      gold: () => this.items.inv.gold, send: (cmd, slot = 0, amount = 0) => host.trade(cmd, slot, amount),
    });
    this.petWnd = new PetWindow({
      ui, canvas: host.canvas, pets: () => this.pets,
      setState: (s, st) => host.petState(s, st), rename: (s, n) => host.petRename(s, n), drop: (s) => host.petDrop(s),
      ride: (s) => host.petRide(s),
      todo: (name) => host.chat(`${name}功能尚未开放。`, FONT.RED),
      snap: (p) => { const msg = album.snap(p); if (msg) host.chat(msg, FONT.WHITE); },
      // 标记不够就打开道具窗口（原版 MenuToggleFlag |= JOY_CTRL_I、itemWndNo = 0）
      fieldSkill: (p, sk) => { if (!this.items.startMix(p, sk) && !this.items.open) this.toggleItems(); },
    });
  }

  /** 有窗口开着（CheckMenuFlag 等：这时画面上方的按钮不画） */
  windowOpen(): boolean {
    return this.statusOpen || this.systemOpen || this.petWnd.open || this.items.open || album.open
      || this.actions.open || this.trade.open || this.family.open || this.quests.open;
  }

  /** 开着几个窗口（主程序按它的增减放开窗口 202 / 关窗口 203 的声音） */
  openCount(): number {
    return [this.statusOpen, this.systemOpen, this.petWnd.open, this.items.open, album.open, this.actions.open,
      this.trade.open, this.family.open, this.quests.open].filter(Boolean).length;
  }

  /** 按 Esc 关闭当前最上层打开的任意菜单窗口（含背包、宠物、状态、系统等）；关掉了返回 true */
  closeTop(): boolean {
    if (this.quests.open) { this.quests.toggle(); return true; }
    if (this.items.open) { this.items.toggle(); return true; }
    if (this.petWnd.open) { this.petWnd.close(); return true; }
    if (this.statusOpen) { this.statusOpen = false; return true; }
    if (album.open) { album.open = false; return true; }
    if (this.actions.open) { this.actions.toggle(); return true; }
    if (this.family.open) { this.family.close(); return true; }
    if (this.trade.open) { this.trade.close(); return true; }
    if (this.systemOpen) { this.systemOpen = false; this.go("main"); return true; }
    return false;
  }

  toggleItems() { this.items.toggle(); }

  // 原版：打开状态（Ctrl+S）、宠物（Ctrl+P）、系统（Esc）窗口时 MenuToggleFlag &= JOY_CTRL_I | JOY_CTRL_M，
  // 只留下道具窗口，其他窗口和战斗结果窗口（BattleResultWndFlag）都关掉，所以这三个窗口互斥
  private closeOthers() { this.statusOpen = false; this.systemOpen = false; this.petWnd.close(); this.result = null; album.open = false; this.quests.open = false; }
  /** 画面上方的"任务查询"钮：任务窗口，和状态 / 宠物 / 系统窗口一样互斥 */
  toggleQuests() { const open = !this.quests.open; if (open) this.closeOthers(); this.quests.toggle(); }
  // 相簿（Ctrl+A / 画面上方的钮）：打开时关掉道具以外的窗口（MenuToggleFlag &= JOY_CTRL_I | JOY_CTRL_M）
  toggleAlbum() { const open = !album.open; if (open) this.closeOthers(); album.open = open; }
  albumOpen() { return album.open; }
  toggleStatus() { const open = !this.statusOpen; if (open) this.closeOthers(); this.statusOpen = open; this.statusPage = 0; }
  togglePets() { const open = !this.petWnd.open; if (open) this.closeOthers(); this.petWnd.toggle(); }
  toggleSystem() { const open = !this.systemOpen; if (open) this.closeOthers(); this.systemOpen = open; this.go("main"); }
  openClone() { this.closeOthers(); this.systemOpen = true; this.go("clone"); }

  /** 离开地图画面（进战斗、登出）：清理所有菜单子窗口的 DOM 输入框 */
  leave() { this.petWnd.leave(); this.items.leave(); this.family.close(); this.trade.close(); this.removePhraseBoxes(); }

  /** 战斗胜利后的结果窗口（menu.cpp BattleResultWndFlag），RESULT_WND_CLOSE_TIME 300 帧后自动关闭 */
  showResult(name: string, exp: number, lvUp: boolean, items: string[], pets: ResultPet[] = []) {
    this.result = { name, exp, lvUp, items, pets, at: performance.now() };
    this.resultTick = performance.now();
  }
  private resultTick = 0;

  setPets(m: S2CPets) { this.pets = m; }

  /** TD C：打开交易窗口，其他窗口都关掉（DeathMenuAction） */
  openTrade(name: string) {
    this.closeOthers(); if (this.items.open) this.items.toggle();
    this.trade.start(name);
  }

  /** 縮放單一視窗群組：圖、文字、按鈕熱區一起變大，並把窗口邊界限制在 800×600 邏輯畫面內。 */
  private drawScaledWindow(draw: () => void, phoneScale = 1.25) {
    const start = this.ui.markGroup(), rectStart = this.rects.length;
    draw();
    if (!PHONE_LANDSCAPE_WINDOWS.matches) return;
    const added = this.rects.slice(rectStart);
    if (!added.length) return;
    const bounds = added.reduce((a, r) => [
      Math.min(a[0], r[0]), Math.min(a[1], r[1]), Math.max(a[2], r[2]), Math.max(a[3], r[3]),
    ] as [number, number, number, number], [Infinity, Infinity, -Infinity, -Infinity] as [number, number, number, number]);
    const scale = phoneScale, cx = (bounds[0] + bounds[2]) / 2, cy = (bounds[1] + bounds[3]) / 2;
    let dx = cx * (1 - scale), dy = cy * (1 - scale);
    dx += Math.max(0, 4 - (bounds[0] * scale + dx)) - Math.max(0, bounds[2] * scale + dx - 796);
    dy += Math.max(0, 4 - (bounds[1] * scale + dy)) - Math.max(0, bounds[3] * scale + dy - 596);
    this.ui.transformGroup(start, scale, dx, dy);
    // 放大後使用較清晰的半粗體與較細描邊，避免小字被黑色外框糊住。
    this.ui.clarifyTextGroup(start, 500, scale, 1.2);
    for (let i = rectStart; i < this.rects.length; i++) {
      const r = this.rects[i];
      this.rects[i] = [r[0] * scale + dx, r[1] * scale + dy, r[2] * scale + dx, r[3] * scale + dy];
    }
  }

  frame() {
    this.rects = [];
    if (!this.systemOpen && this.phraseBoxes.length) this.go("main"); // 系统窗口被别的窗口关掉时，记录文字的输入框也拿掉
    if (this.trade.open) { this.drawScaledWindow(() => this.trade.frame(this.rects)); return; } // 交易中只有交易窗口
    // 狀態、寵物、背包、相簿、系統及其他資訊窗在手機橫向統一放大；地圖和固定 HUD 不受影響。
    if (this.result) this.drawScaledWindow(() => this.resultWindow());
    if (this.duel) this.drawScaledWindow(() => this.duelWindow());
    if (this.statusOpen) this.drawScaledWindow(() => this.statusWindow());
    this.drawScaledWindow(() => this.petWnd.frame(this.rects));
    this.drawScaledWindow(() => album.frame(this.ui, this.rects));
    this.drawScaledWindow(() => this.items.frame(this.rects));
    if (this.systemOpen && !this.systemAbove) this.drawScaledWindow(() => this.systemWindow(), this.page === "clone" ? 0.88 : 1.25);
    this.drawScaledWindow(() => this.actions.frame(this.rects));
    this.drawScaledWindow(() => this.family.frame(this.rects, this.host.esc()));
    this.drawScaledWindow(() => this.quests.frame(this.rects, this.host.esc()));
  }


  /** 家族功能钮（FIELD_FUNC_CHANNEL）：还没加入家族时"请先加入家族。"，否则开关家族选单 */
  openFamily() { this.family.toggle(); }

  // ---------------- 状态窗口 ----------------
  // MakeWindowDisp(4, 4, 272, 360, 0, -1)：无边框窗口，中心 (mx, my) = (140, 184)，底图 CG_STATUS_WND 画在中心。
  // 字段位置按 _CHARTITLE_STR_ 定义、_NEW_CHARDATA_ 不用时的分支。
  private statusPage = 0; // statusWndNo：0 状态、1 队伍
  private statusWindow() {
    if (this.statusPage === 1) { this.statusPartyWindow(); return; }
    const ui = this.ui, st = this.host.status;
    const wx = 4, wy = 4, mx = wx + 136, my = wy + 180;
    ui.hitBox(wx, wy, wx + 272, wy + 360, "status-wnd", false);
    this.rects.push([wx, wy, wx + 272, wy + 360]);
    ui.image(CG.STATUS_WND, mx, my);
    if (!st) return;
    const num = (v: number, w: number) => String(v).padStart(w, " "); // 原版 sprintf "%8d" 等（宋体半角等宽）
    let x = wx + 20, y = wy + 28;
    // CenteringStr(pc.name, CHAR_NAME_LEN)：名字在 16 个半角宽度里居中
    ui.text(x - 6 + Math.max(0, (16 * 7 - measure(st.name)) / 2), y - 2, st.name, FONT.WHITE);
    ui.text(x + 170, y - 2, num(st.dp, 8), FONT.WHITE);
    y += 21;
    if (st.trans >= 1 && st.trans <= 5) ui.text(x + 190, y + 2, `转生${TRANS_STR[st.trans]}`, FONT.AQUA);
    y += 19; // _CHARTITLE_STR_：称号栏占 19
    ui.text(x + 50, y, num(st.level, 3), FONT.WHITE); y += 21;
    ui.text(x + 48, y, num(st.exp, 8), FONT.WHITE); y += 21;
    ui.text(x + 48, y, num(st.nextExp, 8), FONT.WHITE); y += 21;
    ui.text(x + 48, y, num(st.hp, 4), FONT.WHITE);
    ui.text(x + 98, y, num(st.maxHp, 4), FONT.WHITE); y += 21;
    for (const v of [st.mp, st.atk, st.def, st.agi, st.charm]) { ui.text(x + 50, y, num(v, 3), FONT.WHITE); y += 21; }
    y += 29;
    ui.text(x + 61, y, num(st.vital, 3), FONT.WHITE);
    ui.text(x + 61 + 120, y, num(st.str, 3), FONT.WHITE); y += 20;
    ui.text(x + 61, y, num(st.tgh, 3), FONT.WHITE);
    ui.text(x + 61 + 120, y, num(st.dex, 3), FONT.WHITE); y += 20;
    y += 17;
    if (ui.image(CG.STATUS_GROUP_BTN, x + 59, y, "st-group") && ui.clicked("st-group")) { this.statusPage = 1; this.host.uiSe(202); } // statusWndNo = 1
    if (ui.image(CG.CLOSE_BTN, x + 173, y, "st-close") && ui.clicked("st-close")) this.statusOpen = false;
    // 头像：_CHARTITLE_STR_ 的 (209+1, 118+13) 是配 _NEW_CHARDATA_ 底图 55266 的，导出资源里没有那张图，
    // 用的是 CG_STATUS_WND，所以取配它的 (209, 118)（量过底图头像框中心在 (210, 119)）
    ui.image(st.face, wx + 209, wy + 118);
    // 升级点数（StatusUpPoint）：有点数时显示剩余点数和四个 ▲ 按钮，点一下加一点（lssproto_SKUP）
    // 位置用的是配 CG_STATUS_WND 的那一支（不加称号栏的位移）：_CHARTITLE_STR_ 的 +31 是配 55266 底图的，用在这张底图上会低一截
    if (st.points > 0) {
      const py = my;
      ui.image(CG.STATUS_LV_UP_POINT, mx, py);
      ui.text(mx + 50, my + 88, String(st.points).padStart(2, " "), FONT.YELLOW);
      const pos: [number, number][] = [[mx, py], [mx + 120, py], [mx, py + 20], [mx + 120, py + 20]];
      const now = performance.now(), h = this.upHold;
      pos.forEach(([bx, by], i) => {
        const id = `st-up${i}`;
        // 显式登记热区（CG 26076 ox=-26, oy=109, w=25, h=16）并直接绘制原版升级加点贴图
        const hx1 = bx - 26, hy1 = by + 109, hx2 = bx - 1, hy2 = by + 125;
        const hov = ui.hitBox(hx1, hy1, hx2, hy2, id, true);
        const down = hov && ui.mouse.down;
        ui.image(CG.STATUS_UP_BTN + (down ? 1 : 0), bx, by);
        if (hov) ui.bottomLine = "按一下加 1 点，按住不放连续加点。";
        if (ui.clicked(id)) {
          this.host.statUp(i);
          this.upHold = { id, at: now, last: now, sent: 1, max: st.points };
        } else if (down && h.id === id) {
          const t = now - h.at;
          if (t >= 300 && now - h.last >= (t >= 900 ? 45 : 100) && h.sent < h.max) {
            this.host.statUp(i);
            h.last = now; h.sent++;
          }
        }
      });
      if (!ui.mouse.down || !pos.some((_, i) => ui.hovered(`st-up${i}`))) this.upHold.id = "";
    }
    // 四属性条（PET_WND_ATTR_X/Y = 159/5），长度 = 属性值 × 0.8，三层方框做出立体感
    x = wx + 19; y = wy + 174;
    const bars: [number, string, string][] = [[st.attrs[0], SYS.GREEN, SYS.GREEN2], [st.attrs[1], SYS.AQUA, SYS.AQUA2],
      [st.attrs[2], SYS.RED, SYS.RED2], [st.attrs[3], SYS.YELLOW, SYS.YELLOW2]];
    for (const [v, c1, c2] of bars) {
      if (v > 0) {
        const bx = x + 159, by = y + 5, w = Math.floor(v * 0.8);
        ui.box(bx + 2, by + 2, bx + 2 + w + 1, by + 11, c2, false);
        ui.box(bx + 1, by + 1, bx + 1 + w + 1, by + 10, c2, false);
        ui.box(bx, by, bx + w, by + 8, c1, true);
      }
      y += 20;
    }
  }

  // statusWndNo 1：队伍页（menu.cpp：MakeWindowDisp(4, 0, 256, 456) 配底图 CG_STATUS_WND_GROUP_WND，那张图不在这套资源里，自己画）：
  // 自己与宠物的 ＭＰ / ＨＰ，下面是队员的 ＭＰ / ＨＰ；队长每个队员旁有踢人钮（_TEAM_KICKPARTY：CG_MAIL_WND_DELETE_BTN → lssproto_KTEAM_send）
  private statusPartyWindow() {
    const ui = this.ui, st = this.host.status, wx = 4, wy = 4;
    ui.window(wx, wy, 4, 7, "status-party");
    this.rects.push([wx, wy, wx + 256, wy + 336]);
    ui.box(wx + 22, wy + 10, wx + 234, wy + 326, "rgba(0,0,0,0.45)", true);
    if (!st) return;
    const x = wx + 26;
    let y = wy + 18;
    ui.text(x, y, "队伍", FONT.YELLOW); ui.text(x + 104, y, "ＭＰ", FONT.AQUA); ui.text(x + 146, y, "ＨＰ", FONT.AQUA); y += 20;
    const row = (name: string, mp: number | null, hp: number, maxHp: number, color: string) => {
      ui.text(x, y, name.length > 7 ? name.slice(0, 7) : name, color);
      if (mp !== null) ui.text(x + 104, y, String(mp), FONT.WHITE);
      ui.text(x + 146, y, `${hp}/${maxHp}`, FONT.WHITE);
      y += 18;
    };
    row(st.name, st.mp, st.hp, st.maxHp, FONT.WHITE);
    for (const p of (this.pets?.pets ?? []).filter((p) => p.slot >= 0 && p.slot < 5).sort((a, b) => a.slot - b.slot)) row("　" + (p.freeName || p.name), null, p.hp, p.maxHp, FONT.GRAY);
    y += 6; ui.box(x, y, x + 204, y + 1, "rgba(255,255,255,0.25)", true); y += 10;
    const party = this.host.party(), me = this.host.selfId(), leader = party[0]?.id === me;
    const members = party.map((m, slot) => ({ m, slot })).filter((v): v is { m: PartyMember; slot: number } => !!v.m && v.m.id !== me);
    if (members.length === 0) ui.text(x, y, "没有组队。", FONT.GRAY);
    for (const { m, slot } of members) {
      const ry = y;
      row(m.name, m.mp, m.hp, m.maxHp, FONT.WHITE);
      // 踢人（_TEAM_KICKPARTY）是 4.0 的：HIDE_POST25_UI 时不画、不能按
      if (!HIDE_POST25_UI && leader && ui.text(x + 190, ry, "踢", FONT.RED, `st-kick${slot}`)) this.host.partyKick(slot);
      if (!HIDE_POST25_UI && ui.hovered(`st-kick${slot}`)) ui.bottomLine = `把 ${m.name} 踢出队伍。`;
    }
    if (ui.image(CG.CLOSE_BTN, wx + 128, wy + 300, "st-pclose") && ui.clicked("st-pclose")) { this.statusPage = 0; this.host.uiSe(203); }
  }

  // MakeWindowDisp(320-160, 240-120, 5, 6, CG_WND_TITLE_RESULT) 在 800 模式下平移到 (240, 180)
  /** 决斗的 DP 结果（RD）：MakeWindowDisp(224, 168, 3, 3, CG_WND_TITLE_RESULT)，300 帧后自动关 */
  showDuelResult(delta: number, dp: number) { this.duel = { delta, dp, at: performance.now() }; }
  private duel: { delta: number; dp: number; at: number } | null = null;
  private duelWindow() {
    const ui = this.ui, d = this.duel!;
    if (performance.now() - d.at > 300 * 1000 / 60) { this.duel = null; return; }
    const wx = 224, wy = 168;
    ui.window(wx, wy, 3, 3, "duel-wnd");
    ui.image(CG.WND_TITLE_RESULT, wx + 96, wy + 27);
    this.rects.push([wx, wy, wx + 192, wy + 144]);
    const sign = d.delta >= 0 ? "+" : "-";
    ui.text(wx + 17, wy + 48, ` Ｄ  Ｐ  ${(sign + Math.abs(d.delta)).padStart(8, " ")}`, FONT.WHITE);
    ui.text(wx + 17, wy + 76, ` 合  计  ${String(d.dp).padStart(8, " ")}`, FONT.WHITE);
    if (ui.image(CG.CLOSE_BTN, wx + 96, wy + 120, "duel-close") && ui.clicked("duel-close")) this.duel = null;
  }

  private resultWindow() {
    const ui = this.ui, r = this.result!;
    // 讨伐打赢后领奖窗（NPC 窗口）马上弹出：结算窗先让位，不画、也不走自动关闭的时间，领奖窗关掉后接着显示剩下的时间
    // （不然半透明的领奖窗下面会露出结算窗的框与「RESULT」标题）
    const tick = performance.now();
    if (this.systemAbove) { r.at += tick - this.resultTick; this.resultTick = tick; return; }
    this.resultTick = tick;
    if (tick - r.at > 300 * 1000 / 60) { this.result = null; return; }
    const wx = 240, wy = 180, mx = wx + 160;
    ui.window(wx, wy, 5, 6, "result-wnd");
    ui.image(CG.WND_TITLE_RESULT, wx + 5 * 32, wy + 27);
    this.rects.push([wx, wy, wx + 320, wy + 288]);
    const x = wx + 12, y = wy + 44;
    ui.text(x + Math.max(0, (16 * 7 - measure(r.name)) / 2), y, r.name, FONT.WHITE);
    if (r.lvUp) ui.text(x + 152, y, "LvUp!", FONT.YELLOW);
    ui.text(x + 148 + 58, y, `Exp ${(r.exp >= 0 ? "+" : "") + r.exp}`.padEnd(4), FONT.WHITE);
    // 出战与待命的宠物，每只一行（y += 20）
    r.pets.slice(0, 5).forEach((p, i) => {
      const py = y + 20 * (i + 1);
      ui.text(x + Math.max(0, (16 * 7 - measure(p.name)) / 2), py, p.name, FONT.WHITE);
      if (p.lvUp) ui.text(x + 152, py, "LvUp!", FONT.YELLOW);
      ui.text(x + 148 + 58, py, `Exp +${p.exp}`, FONT.WHITE);
    });
    ui.text(x, wy + 134 + 30, "  道具 ：", FONT.WHITE);
    if (r.items.length === 0) ui.text(x + 85, wy + 134 + 30, "没有得到任何道具。", FONT.WHITE);
    r.items.slice(0, 3).forEach((n, i) => ui.text(x + 85, wy + 134 + 30 + i * 22, n, FONT.WHITE));
    if (ui.image(CG.CLOSE_BTN, mx, wy + 216 + 30, "result-close") && ui.clicked("result-close")) this.result = null;
  }

  // ---------------- 系统窗口 ----------------

  /** 原版 StockFontBuffer(..., 2)：可点的文字，返回本帧是否被点 */
  private item(x: number, y: number, text: string, id: string, color: string = FONT.WHITE): boolean {
    return this.ui.text(x, y, text, color, id);
  }

  /** MakeWindowDisp(x, y, w, h, title, 1)：九宫格窗口，标题图画在 (x + w*32, y + 27) */
  private frameWnd(x: number, y: number, w: number, h: number, title: number) {
    this.ui.window(x, y, w, h, "sys-wnd");
    this.rects.push([x, y, x + w * 64, y + h * 48]);
    this.ui.image(title, x + w * 32, y + 27);
  }

  private go(page: SystemPage) {
    this.page = page;
    if (page === "chatreg") this.openPhrases(); else this.removePhraseBoxes();
    if (page === "clone") { this.cloneBench.reset(); this.host.sendCloneConfig(0, "info", ""); }
    if (page === "questlist") this.questList.open();
    if (page === "warp") this.warpOpenedAt = performance.now();
  }

  private warpCat = 0;
  private warpPage = 0;
  /**
   * 快捷传送窗打开的时刻。ESC 菜单上的「快捷传送」和传送窗里的某个条目叠在同一个屏幕位置，
   * 习惯性连点两下时，第二下会直接落在条目上把人传走；窗口刚打开的这一小段时间内，条目与 ☆ 不接受点击。
   */
  private warpOpenedAt = 0;
  currentEra = 1;
  onEraSync(era: number) { if (era >= 1 && era <= 8) this.currentEra = era; }
  /** 身上石币的携带上限（服务端 StatusSync 的 maxGold；还没收到时是 0，家族银行就不在画面上先挡，交给服务端判断） */
  maxGold = 0;
  /** StatusSync（上线时送，ASSA 每分钟要一次 /ps_overview）：这里只用版本纪元（快捷传送锁）与携带上限（家族银行） */
  onStatusSync(m: S2CStatusSync) {
    this.onEraSync(m.era);
    if (m.maxGold > 0) this.maxGold = m.maxGold;
  }
  /** 服务端回传的复制建队名册（定位、装备、宠物、可选清单；clonewnd.ts） */
  onCloneRoster(m: S2CCloneRoster) { this.cloneBench.onRoster(m); }

  /** 战斗画面中按 ESC 打开系统菜单时调用（只画系统窗口并屏蔽地图专属跳转项） */
  battleSystemFrame() {
    this.rects = [];
    if (!this.systemOpen && this.phraseBoxes.length) this.go("main");
    if (this.systemOpen && !this.systemAbove) this.systemWindow(true);
  }

  /**
   * NPC 对话窗口（main.ts 的 modal）开着时，ESC 系统菜单要盖在它上面：主程序把 systemAbove 设成 true，
   * frame() / battleSystemFrame() 就先不画系统窗口，等 modal 画完再由 frameSystemAbove() 画（后画的热区在最上层，点击不会穿透到下面的对话窗口）。
   * beginModalLayer：把下面对话窗口落在系统窗口范围里的字、框拿掉（2D 覆盖层的字会穿过后画的窗口底图）。
   */
  systemAbove = false;
  frameSystemAbove(inBattle: boolean) {
    if (!this.systemOpen || !this.systemAbove) return;
    this.ui.beginModalLayer();
    this.drawScaledWindow(() => this.systemWindow(inBattle));
    this.ui.endModalLayer();
  }
  /** 关掉 ESC 系统菜单（回到主页）：NPC 窗口开着时按 Esc 先关它 */
  closeSystem() { this.systemOpen = false; this.go("main"); }

  private systemWindow(inBattle = false) {
    switch (this.page) {
      case "main": return this.systemMain(inBattle);
      case "questlist": return this.questList.frame(this.rects, () => this.go("main"), () => { this.systemOpen = false; this.go("main"); });
      case "warp": return inBattle ? this.systemMain(true) : this.warpWnd();
      case "clone": return inBattle ? this.systemMain(true) : this.cloneWnd();
      case "logout": return inBattle ? this.systemMain(true) : this.confirmWnd(() => { this.systemOpen = false; this.go("main"); this.host.logout(); });
      case "chat": return this.chatWnd();
      case "chatreg": return this.phraseWnd();
      case "se": return this.seWnd();
      case "bgm": return this.bgmWnd();
      case "mouse": return this.mouseWnd();
    }
  }

  // 精简去重后的游戏内 ESC 系统主菜单（7×8 三栏布局，wy=28 避开聊天栏；EO/自动战斗/快战/战设全部归属外挂，战斗内同样可按 ESC 使用）：
  private systemMain(inBattle = false) {
    const W = 7, H = 8, wx = (800 - W * 64) / 2, wy = 28;
    this.frameWnd(wx, wy, W, H, CG.WND_TITLE_SYSTEM);
    this.ui.box(wx + 22, wy + 44, wx + W * 64 - 22, wy + H * 48 - 14, "rgba(0,0,0,0.42)", true);

    const c1 = wx + 32, c2 = wx + 178, c3 = wx + 314;
    const headY = wy + 52;
    this.ui.text(c1, headY, "【出行与队伍】", FONT.YELLOW);
    this.ui.text(c2, headY, "【信息与服务】", FONT.YELLOW);
    this.ui.text(c3, headY, "【设定与系统】", FONT.YELLOW);
    this.ui.box(wx + 28, headY + 20, wx + W * 64 - 28, headY + 21, "rgba(255,255,255,0.2)", true);

    const partyCnt = this.host.party().filter(Boolean).length;
    const teamTag = partyCnt > 0 ? `${partyCnt}/5` : "单人";
    const fieldOnly = (label: string, id: string, color: string, hint: string, action: () => void, y: number) => {
      if (this.item(c1, y, label, id, inBattle ? FONT.GRAY : color)) {
        if (inBattle) this.host.chat("战斗中无法使用此功能。", FONT.RED);
        else action();
      }
      if (this.ui.hovered(id)) this.ui.bottomLine = inBattle ? `${hint}（战斗中不可用）` : hint;
    };

    // 符号一律用「◆」；颜色按功能分（三栏通用，快捷传送窗、状态总览窗底部的钮也照这一套）：
    //   水色 = 传送（会离开这里）；黄色 = 打开功能窗口 / 服务；绿色 = 查询（结果写在聊天栏）；白色 = 设定与开关
    // ---- 左栏：出行与队伍（已移除与外挂重复的 EO/自动战斗/快速战斗/战斗设定） ----
    let y1 = headY + 30;
    fieldOnly("◆ 回记录点      ", "sys-home-top", FONT.AQUA, "直接返回已登记的记录点。", () => {
      this.host.returnHome(); // 用户要求：点了直接回，不再弹确认
      this.systemOpen = false;
    }, y1);
    y1 += 36;

    fieldOnly("◆ 回渔村24H大厅 ", "sys-hall", FONT.AQUA, "一键直达渔村 24H 便利商店商业大厅（全套贩卖与养成 NPC 室内集中）。", () => {
      this.host.sendCmd("/qwarp 2009 13 25");
      this.systemOpen = false;
    }, y1);
    y1 += 36;

    fieldOnly("◆ 快捷传送      ", "sys-warp", FONT.AQUA, "分类快捷传送：村庄城镇、分级练级、特殊区域门口。抓宠请到外挂的宠物百科里按「传送」。", () => { this.warpPage = 0; this.go("warp"); }, y1);
    y1 += 36;

    fieldOnly(`◆ 复制建队(${teamTag})`, "sys-clone", FONT.YELLOW, "复制自己建立单机分身队伍（最多 5 人满编自动跟随与托管参战）。", () => this.go("clone"), y1);
    y1 += 36;

    fieldOnly("◆ 随身寄放/银行 ", "sys-storage", FONT.YELLOW, "随身存取道具寄放、宠物寄放、个人石币银行与家族银行账户。", () => {
      this.host.sendCmd("/storage");
      this.systemOpen = false;
    }, y1);
    y1 += 36;

    if (this.item(c1, y1, settings.showExp ? "◆ 战斗奖励：开  " : "◆ 战斗奖励：关  ", "sys-exp", FONT.WHITE)) {
      settings.showExp = !settings.showExp;
      this.host.chat(settings.showExp ? "开启战斗奖励提示！" : "关闭战斗奖励提示！", FONT.RED);
      this.changed();
    }
    if (this.ui.hovered("sys-exp")) this.ui.bottomLine = "是否在聊天栏提示战斗获得的点券与掉落道具。";
    y1 += 32;

    if (this.item(c1, y1, settings.hideOthers ? "◆ 周边人物：隐藏" : "◆ 周边人物：显示", "sys-hide", FONT.WHITE)) {
      settings.hideOthers = !settings.hideOthers;
      this.host.chat(settings.hideOthers ? "屏蔽周边人物！" : "显示周边人物！", FONT.RED);
      this.changed();
    }
    if (this.ui.hovered("sys-hide")) this.ui.bottomLine = "切换是否隐藏地图上的其他玩家。";

    // ---- 中栏：信息与服务（查看类相邻：任务一览、骑宠资质、宠物图鉴；再是声望↔点券）----
    let y2 = headY + 30;
    if (this.item(c2, y2, "◆ 任务一览  ", "sys-questlist", FONT.YELLOW)) this.go("questlist");
    if (this.ui.hovered("sys-questlist")) this.ui.bottomLine = "一张表看全部任务：已完成、进行中、还没做的；顶上有版本纪元进度。";
    y2 += 36;
    if (this.item(c2, y2, "◆ 骑宠资质  ", "sys-rideinfo", inBattle ? FONT.GRAY : FONT.YELLOW)) {
      if (inBattle) this.host.chat("战斗中无法查看骑宠资质。", FONT.RED);
      else {
        this.host.sendCmd("/rideinfo");
        this.systemOpen = false;
      }
    }
    if (this.ui.hovered("sys-rideinfo")) this.ui.bottomLine = inBattle ? "查看你能骑哪些宠物（战斗中不可用）" : "查看你能骑哪些宠物：可骑、未取得、未开放（只看不改）。";
    y2 += 36;
    if (this.item(c2, y2, "◆ 宠物图鉴  ", "sys-pokedex", inBattle ? FONT.GRAY : FONT.YELLOW)) {
      if (inBattle) this.host.chat("战斗中无法查看宠物图鉴。", FONT.RED);
      else {
        this.host.sendCmd("/pokedexwin");
        this.systemOpen = false;
      }
    }
    if (this.ui.hovered("sys-pokedex")) this.ui.bottomLine = inBattle ? "查看宠物图鉴（战斗中不可用）" : "按系别看宠物图鉴：已收录、未收录、图鉴加成与下一档（只看不改）。";
    y2 += 36;
    if (this.item(c2, y2, "◆ 声望↔点券 ", "sys-fameex", inBattle ? FONT.GRAY : FONT.YELLOW)) {
      if (inBattle) this.host.chat("战斗中无法使用声望点券互换。", FONT.RED);
      else {
        this.host.sendCmd("/fameex");
        this.systemOpen = false;
      }
    }
    if (this.ui.hovered("sys-fameex")) this.ui.bottomLine = inBattle ? "声望与点券双向互换（战斗中不可用）" : "随身打开声望 ↔ 点券双向互换窗口（10% 税率）。";

    // ---- 右栏：设定与系统（登出、清理聊天，再是影音设定；战斗内外均可即时调节）----
    let y3 = headY + 30;
    if (this.item(c3, y3, "◆ 原地登出  ", "sys-logout", inBattle ? FONT.GRAY : FONT.WHITE)) {
      if (inBattle) this.host.chat("战斗中无法原地登出。", FONT.RED);
      else this.go("logout");
    }
    y3 += 34;
    if (this.item(c3, y3, "◆ 清理聊天  ", "sys-clearchat", FONT.WHITE)) {
      this.host.clearChat();
      this.systemOpen = false;
    }
    if (this.ui.hovered("sys-clearchat")) this.ui.bottomLine = "立即清空游戏画面左下角的全部聊天记录（聊天记录清零）。";
    y3 += 34;
    if (this.item(c3, y3, "◆ 聊天设定  ", "sys-chat")) this.go("chat"); y3 += 34;
    if (this.item(c3, y3, "◆ 背景音乐  ", "sys-bgm")) this.go("bgm"); y3 += 34;
    if (this.item(c3, y3, "◆ 音效设定  ", "sys-se")) this.go("se"); y3 += 34;
    if (this.item(c3, y3, "◆ 滑鼠设定  ", "sys-mouse")) this.go("mouse"); y3 += 34;
    if (this.item(c3, y3, settings.mute ? "◆ 开启声音  " : "◆ 关闭声音  ", "sys-mute")) {
      settings.mute = !settings.mute;
      this.host.chat(settings.mute ? "关闭声音！" : "开启声音！", FONT.RED);
      this.changed();
    }

    if (this.item(wx + W * 32 - 36, wy + H * 48 - 38, "  关　　闭  ", "sys-close", FONT.AQUA)) this.systemOpen = false;
  }

  private warpFavCache: string[] | null = null;
  private warpFavKey(e: { floor: number; x: number; y: number }): string { return `${e.floor}:${e.x}:${e.y}`; }
  private loadWarpFavs(): string[] {
    if (this.warpFavCache) return this.warpFavCache;
    try {
      const a = JSON.parse(localStorage.getItem("sa.warp.favs") ?? "[]");
      this.warpFavCache = Array.isArray(a) ? a.filter((x): x is string => typeof x === "string") : [];
    } catch { this.warpFavCache = []; }
    return this.warpFavCache;
  }
  private toggleWarpFav(key: string) {
    const cur = [...this.loadWarpFavs()];
    const idx = cur.indexOf(key);
    if (idx >= 0) cur.splice(idx, 1);
    else { cur.unshift(key); if (cur.length > 16) cur.pop(); }
    this.warpFavCache = cur;
    try { localStorage.setItem("sa.warp.favs", JSON.stringify(cur)); } catch { /* ignore */ }
  }

  // ESC 子窗口：分类快捷传送（含 ★收藏 + 5 大分类 × 2 列每页 16 项，全队一键传送）
  private warpWnd() {
    const ui = this.ui, W = 9, H = 10;
    const wx = (800 - W * 64) / 2, wy = 24;
    this.frameWnd(wx, wy, W, H, CG.WND_TITLE_SYSTEM);
    ui.box(wx + 22, wy + 44, wx + W * 64 - 22, wy + H * 48 - 14, "rgba(0,0,0,0.52)", true);

    ui.text(wx + 32, wy + 52, "快捷传送", FONT.YELLOW);
    const [, curX, curY] = this.host.place();
    const curInfo = `当前：${this.host.field()?.floorName || "—"} (${curX},${curY})`; // 显示地图名，不露内部楼层号
    ui.text(wx + W * 64 - 32 - measure(curInfo), wy + 52, curInfo, FONT.GRAY);

    const favKeys = this.loadWarpFavs();
    const favEntries = favKeys.map((k) => ALL_WARP_ENTRIES.find((e) => this.warpFavKey(e) === k)).filter((x): x is (typeof ALL_WARP_ENTRIES)[number] => !!x);
    const tabs = [
      ...VISIBLE_WARP_CATEGORIES.map((c) => ({ ...c, short: WARP_SHORT_TAB[c.id] ?? c.label })),
      { id: "fav", label: "★收藏", short: "★收藏", entries: favEntries },
    ];

    // 顶部分类标签（紧凑排布 6 个标签，确保在 576px 窗口内绝不溢出）
    let tx = wx + 28;
    const ty = wy + 76;
    tabs.forEach((cat, idx) => {
      const label = `${cat.short}(${cat.entries.length})`;
      const tw = measure(label) + 12;
      const active = idx === this.warpCat;
      const id = `qw-cat-${idx}`;
      if (ui.hitBox(tx, ty - 2, tx + tw, ty + 20, id, false)) {
        ui.box(tx, ty - 2, tx + tw, ty + 20, "rgba(255,255,255,0.14)", true);
      }
      ui.box(tx, ty - 2, tx + tw, ty + 20, active ? "#ffd84a" : "rgba(255,255,255,0.28)", false);
      if (active) ui.box(tx + 1, ty - 1, tx + tw - 1, ty + 19, "rgba(255,216,74,0.18)", true);
      ui.text(tx + 5, ty + 2, label, active ? FONT.YELLOW : FONT.WHITE);
      if (ui.clicked(id)) { this.warpCat = idx; this.warpPage = 0; }
      tx += tw + 5;
    });
    ui.box(wx + 28, ty + 26, wx + W * 64 - 28, ty + 27, "rgba(255,255,255,0.22)", true);

    const cat = tabs[this.warpCat] ?? tabs[0];
    const perPage = 16; // 2 列 × 8 行
    const maxPage = Math.max(0, Math.ceil(cat.entries.length / perPage) - 1);
    if (this.warpPage > maxPage) this.warpPage = maxPage;
    const slice = cat.entries.slice(this.warpPage * perPage, (this.warpPage + 1) * perPage);

    const colW = 252, rowH = 34;
    const listY = ty + 36;
    if (slice.length === 0) {
      ui.text(wx + 36, listY + 12, "还没有收藏任何传送点，可在其他分类点击地名左侧的 ☆ 收藏！", FONT.GRAY);
    }
    slice.forEach((e, i) => {
      const col = i >= 8 ? 1 : 0;
      const row = i % 8;
      const rx = wx + 32 + col * (colW + 12);
      const ry = listY + row * rowH;
      const fk = this.warpFavKey(e);
      const isFav = favKeys.includes(fk);
      const reqEra = Math.max(e.minEra ?? 1, floorRequiredEra(e.floor));
      const locked = reqEra > this.currentEra;
      // 左侧 22px 星星收藏按钮
      const favId = `qw-fav-${i}`;
      const favHov = ui.hitBox(rx, ry, rx + 22, ry + rowH - 5, favId, false);
      const id = `qw-go-${i}`;
      const hov = !favHov && ui.hitBox(rx + 22, ry, rx + colW, ry + rowH - 5, id, false);
      ui.box(rx, ry, rx + colW, ry + rowH - 5, locked ? "rgba(255,255,255,0.02)" : hov ? "rgba(88,214,255,0.22)" : "rgba(255,255,255,0.06)", true);
      ui.box(rx, ry, rx + colW, ry + rowH - 5, locked ? "rgba(255,120,120,0.24)" : hov ? "#58d6ff" : "rgba(255,255,255,0.2)", false);
      ui.text(rx + 5, ry + 7, isFav ? "★" : "☆", isFav || favHov ? FONT.YELLOW : FONT.GRAY);
      ui.text(rx + 24, ry + 7, e.name, locked ? FONT.GRAY : hov ? FONT.YELLOW : FONT.WHITE);
      const rightTxt = locked ? `[需${eraShortVer(reqEra)}]` : e.note;
      ui.text(rx + colW - 8 - measure(rightTxt), ry + 7, rightTxt, locked ? FONT.RED : FONT.AQUA);
      if (favHov) ui.bottomLine = isFav ? `取消收藏 ${e.name}` : `收藏 ${e.name} 到 ★收藏夹`;
      else if (hov) ui.bottomLine = locked
        ? `🔒 ${e.name} 需先推进至 ${eraShortVer(reqEra)} 版本纪元方可前往（当前 ${eraShortVer(this.currentEra)}）`
        : `传送至 ${e.name}（${e.note} · 坐标 ${e.x},${e.y}）`;
      const armed = performance.now() - this.warpOpenedAt >= WARP_CLICK_GUARD_MS;
      if (armed && ui.clicked(favId)) {
        this.toggleWarpFav(fk);
      } else if (armed && !locked && ui.clicked(id)) {
        this.host.sendCmd(`/qwarp ${e.floor} ${e.x} ${e.y}`);
        this.systemOpen = false;
        this.go("main");
      }
    });

    // 底部分页与返回
    const footY = wy + H * 48 - 42;
    if (this.warpPage > 0 && this.item(wx + 32, footY, "◀ 上一页", "qw-prev", FONT.WHITE)) this.warpPage--;
    if (maxPage > 0) {
      const pText = `第 ${this.warpPage + 1}/${maxPage + 1} 页`;
      ui.text(wx + 114, footY, pText, FONT.GRAY);
    }
    if (this.warpPage < maxPage && this.item(wx + 190, footY, "下一页 ▶", "qw-next", FONT.WHITE)) this.warpPage++;
    if (this.item(wx + W * 64 - 160, footY, "返　回", "qw-back", FONT.YELLOW)) this.go("main");
    if (this.item(wx + W * 64 - 88, footY, "关　闭", "qw-close", FONT.AQUA)) { this.systemOpen = false; this.go("main"); }
  }

  // ESC 子窗口：复制建队工作台（11×11，两栏：左名册、右配置；画法在 clonewnd.ts）
  private cloneWnd() {
    const W = 11, H = 11, wx = (800 - W * 64) / 2, wy = 20;
    this.frameWnd(wx, wy, W, H, CG.WND_TITLE_SYSTEM);
    this.cloneBench.frame(wx, wy, W, H, () => this.go("main"), () => { this.systemOpen = false; this.go("main"); });
  }

  /** 按两下确认（删除、解散这类救不回来的操作）：第一下只「上膛」，3 秒内同一个钮再按一下才回传 true */
  private armed = { id: "", at: 0 };
  private isArmed(id: string): boolean { return this.armed.id === id && performance.now() - this.armed.at < 3000; }
  private confirmTwice(id: string): boolean {
    if (this.isArmed(id)) { this.armed = { id: "", at: 0 }; return true; }
    this.armed = { id, at: performance.now() };
    return false;
  }

  // systemWndNo 7：3×3 确认窗（原地登出），确定 / 不要
  private confirmWnd(yes: () => void) {
    const wx = (800 - 3 * 64) / 2, wy = (600 - 3 * 48) / 2;
    this.frameWnd(wx, wy, 3, 3, CG.WND_TITLE_LOGOUT);
    const x = wx + 38, y = wy + 56;
    if (this.item(x, y, "     确  定     ", "sys-yes")) yes();
    else if (this.item(x, y + 40, "     不  要     ", "sys-no")) this.go("main");
  }

  // systemWndNo 2：聊天设定：行数、文字颜色、记录文字（F1~F8 预存的 8 句话）、音量
  private chatWnd() {
    const wx = (800 - 4 * 64) / 2, wy = (600 - 8 * 48) / 2;
    this.frameWnd(wx, wy, 4, 8, CG.WND_TITLE_CHAT);
    const x = wx + 56;
    let y = wy + 56;
    this.ui.text(x - 16, y, `◆目前显示的行数${String(settings.chatLines).padStart(3)} 行◆`, FONT.YELLOW); y += 32;
    if (this.item(x, y, "      增    加      ", "chat-more")) { settings.chatLines = clamp(settings.chatLines + 1, 0, 20); this.changed(); } y += 32;
    if (this.item(x, y, "      减    少      ", "chat-less")) { settings.chatLines = clamp(settings.chatLines - 1, 0, 20); this.changed(); } y += 32;
    // 这一项用当前颜色显示，悬停时只加框、不变白，否则看不到选的是什么颜色
    const label = "    改变文字颜色    ";
    this.ui.text(x, y, label, FONT_PAL[settings.chatColor]);
    this.ui.hitBox(x - 2, y - 1, x + measure(label) + 2, y + 16, "chat-color");
    if (this.ui.clicked("chat-color")) { settings.chatColor = (settings.chatColor + 1) % FONT_PAL.length; this.changed(); }
    y += 32;
    if (this.item(x, y, "      记录文字      ", "chat-reg")) this.go("chatreg");
    if (this.ui.hovered("chat-reg")) this.ui.bottomLine = "预存 8 句话，在地图上按 F1～F8 说出来（输入中按则插进输入行）。";
    y += 40;
    this.ui.text(x - 16, y, `◆目前的音量${String(settings.voice).padStart(3)} ◆`, FONT.YELLOW); y += 32;
    if (this.item(x, y, "     增    加     ", "voice-more")) { settings.voice = clamp(settings.voice + 1, 1, 10); this.changed(); } y += 32;
    if (this.item(x, y, "     减    少     ", "voice-less")) { settings.voice = clamp(settings.voice - 1, 1, 10); this.changed(); } y += 44;
    if (this.item(x, y, "     回上一页     ", "chat-back", FONT.AQUA)) this.go("main");
    if (this.ui.hovered("voice-more") || this.ui.hovered("voice-less")) this.ui.bottomLine = "音量越大，附近频道的话传得越远；句末加！可临时加大，以...结尾是悄悄话。";
  }

  // 聊天设定 → 记录文字：F1~F8 各一行输入框（DOM），改了就存
  private phraseBoxes: InputBox[] = [];
  private static readonly PHRASE_WX = (800 - 5 * 64) / 2;
  private static readonly PHRASE_WY = (600 - 8 * 48) / 2;
  private openPhrases() {
    this.removePhraseBoxes();
    const wx = Menus.PHRASE_WX, wy = Menus.PHRASE_WY;
    this.phraseBoxes = Array.from({ length: 8 }, (_, i) => {
      const b = new InputBox(this.host.canvas, wx + 84, wy + 76 + i * 32, 200, 16, { maxLength: PHRASE_MAX });
      b.value = chatPhrase(i);
      b.el.addEventListener("input", () => setChatPhrase(i, b.value));
      b.el.addEventListener("keydown", (e) => {
        e.stopPropagation(); // 打字不能让地图上的热键动作
        if (e.key === "Enter" || e.key === "Tab") { e.preventDefault(); this.phraseBoxes[(i + 1) % 8]?.focus(); }
        if (e.key === "Escape") this.go("chat");
      });
      return b;
    });
  }
  private removePhraseBoxes() { for (const b of this.phraseBoxes) b.remove(); this.phraseBoxes = []; }
  private phraseWnd() {
    const ui = this.ui, wx = Menus.PHRASE_WX, wy = Menus.PHRASE_WY;
    this.frameWnd(wx, wy, 5, 8, CG.WND_TITLE_CHAT);
    ui.text(wx + 40, wy + 48, "◆记录文字（F1～F8）◆", FONT.YELLOW);
    for (let i = 0; i < 8; i++) {
      const ry = wy + 76 + i * 32;
      ui.text(wx + 44, ry, `F${i + 1}`, FONT.WHITE);
      ui.box(wx + 80, ry - 3, wx + 288, ry + 18, "rgba(255,255,255,0.35)", false);
      if (ui.hitBox(wx + 80, ry - 3, wx + 288, ry + 18, `reg-f${i}`, false) && ui.clicked(`reg-f${i}`)) this.phraseBoxes[i]?.focus();
    }
    if (this.item(wx + 104, wy + 8 * 48 - 52, "  回上一页  ", "reg-back", FONT.AQUA)) this.go("chat");
  }

  // systemWndNo 3：音效设定
  private seWnd() {
    const wx = (800 - 4 * 64) / 2, wy = (600 - 6 * 48) / 2;
    this.frameWnd(wx, wy, 4, 6, CG.WND_TITLE_SE);
    const x = wx + 56;
    let y = wy + 64;
    this.ui.text(x - 8, y, `◆  目前的音量${String(settings.seVolume).padStart(3)}   ◆`, FONT.YELLOW); y += 40;
    if (this.item(x, y, "     增     加     ", "se-more")) { this.step("seVolume", 1, 1, 15); } y += 40;
    if (this.item(x, y, "     减     少     ", "se-less")) { this.step("seVolume", -1, 1, 15); } y += 40;
    if (this.item(x, y, settings.stereo ? "       立体声       " : "       单声道       ", "se-stereo")) { settings.stereo = !settings.stereo; this.changed(); }
    y += 52;
    if (this.item(x, y, "      回上一页      ", "se-back", FONT.AQUA)) this.go("main");
  }

  /** 音量加减：到上下限时是 SE 220（原版），否则照常 */
  private step(key: "seVolume" | "bgmVolume", d: number, lo: number, hi: number) {
    const v = clamp(settings[key] + d, lo, hi);
    if (v === settings[key]) { this.host.uiSe(220); return; }
    settings[key] = v;
    this.changed();
  }

  // systemWndNo 4：背景音乐
  private bgmWnd() {
    const wx = (800 - 4 * 64) / 2, wy = (600 - 8 * 48) / 2;
    this.frameWnd(wx, wy, 4, 8, CG.WND_TITLE_BGM);
    const x = wx + 56;
    let y = wy + 64;
    this.ui.text(x - 8, y, `◆  目前的音量 ${String(settings.bgmVolume).padStart(3)}  ◆`, FONT.YELLOW); y += 40;
    if (this.item(x, y, "     增      加     ", "bgm-more")) { this.step("bgmVolume", 1, 1, 15); } y += 40;
    if (this.item(x, y, "     减      少     ", "bgm-less")) { this.step("bgmVolume", -1, 1, 15); } y += 48;
    // 节奏是正在播的那一首的（t_music_bgm_pitch[t_music_bgm_no]）
    const no = this.host.currentBgm(), p = settings.bgmPitches[no] ?? 0;
    const setPitch = (d: number) => {
      const v = clamp(p + d, -8, 8);
      if (v === p || no < 0) { this.host.uiSe(220); return; } // 到底了（原版 SE 220）
      settings.bgmPitches = { ...settings.bgmPitches, [no]: v };
      this.changed();
    };
    this.ui.text(x - 8, y, p === 0 ? "◆ 目前的节奏   0 ◆" : `◆ 目前的节奏 ${(p > 0 ? "+" : "") + p} ◆`, FONT.YELLOW); y += 40;
    if (this.item(x, y, "      加    快      ", "bgm-fast")) setPitch(1); y += 40;
    if (this.item(x, y, "      减    慢      ", "bgm-slow")) setPitch(-1); y += 52;
    if (this.item(x, y, "      回上一页      ", "bgm-back", FONT.AQUA)) this.go("main");
  }

  // systemWndNo 6：滑鼠设定。正常 = 原版游戏光标；平滑 = 系统光标（原版说明"两色的滑鼠游标，反应较快"）
  private mouseWnd() {
    const wx = (800 - 3 * 64) / 2, wy = (600 - 4 * 48) / 2;
    this.frameWnd(wx, wy, 3, 4, CG.WND_TITLE_MOUSE);
    const x = wx + 38;
    let y = wy + 56;
    this.ui.text(x, y, "◆  游标设定  ◆", FONT.YELLOW); y += 40;
    if (this.item(x, y, settings.smoothCursor ? "     平  滑     " : "     正  常     ", "mouse-mode")) { settings.smoothCursor = !settings.smoothCursor; this.changed(); }
    if (this.ui.hovered("mouse-mode")) this.ui.bottomLine = settings.smoothCursor ? "普通的滑鼠游标。" : "两色的滑鼠游标，反应较快。";
    y += 40;
    if (this.item(x, y, "    回上一页    ", "mouse-back", FONT.AQUA)) this.go("main");
  }

  private changed() { saveSettings(); this.host.settingsChanged(); }
}
