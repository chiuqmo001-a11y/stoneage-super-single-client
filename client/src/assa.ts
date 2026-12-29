// ASSA / STA 外挂面板（6 页）：
// 1. 战斗：三个开关、实时战况（双方等级与血量）、状态卡（人物两行 + 宠物栏 5 格每格一行，[战] 出战 [骑] 骑乘）、道具栏（点选、使用、丢弃）
// 2. 战设：多方案预设、人物/战宠行动、补血补气阈值、集火与遇怪过滤、精准抓宠与算档筛选
// 3. 平时：升级自动加点（5 转极品人目标）、满级换宠、补给与清包、批量料理/合成
// 4. 任务：内置任务脚本（版本 → 类别 → 任务名，启动前检查前置任务）、状态与完整的进行回馈
// 5. 宠物：成长计算器（实际成长、140 级预测）、宠物百科（服务端名册，按系别分组，成长范围由服务端照官方规则算）
// 6. 地图：这一层的完整地图（写脚本取坐标）

import type { BattleEvent, InvItem, PetInfo, PetSkill, S2CBattleEnd, S2CBattleJoin, S2CBattleStart, S2CBattleTurn, S2CNpcWindow, S2CPetDex, S2CShopWindow, S2CStatus, S2CStatusSync } from "./proto.gen.ts";
import {
  TARGET_LABEL, TARGET_POLICY_LABEL,
  aiProfileDaily, aiProfileDeletable, deleteAiProfile, healAmount, isHealItem, isMpItem, isQuestItem, loadAi, loadAiProfiles, pickFieldHeal, saveAi, saveAiProfile,
  type AiAction, type AiSettings, type AiTarget, type TargetPolicy,
} from "./ai.ts";
import {
  AssaScriptEngine, BUILTIN_SCRIPTS, playAssaBeep,
  type NearbyNpc, type ScriptEnv,
} from "./assascript.ts";
import { eraShortVer } from "./quickwarp.ts";
import { qwarpAllowedFloor } from "./qwarpfloors.ts";
import { groupByFamily } from "./petfamily.ts";
export { petFamilyOf } from "./petfamily.ts"; // 宠物系别（ASSA 宠物百科与 ESC 宠物图鉴共用，petfamily.ts）
import { groupScriptTree, missingPrereqs, scriptShortName, taskDone, taskMetaOf } from "./scriptmeta.ts";
import { bgClearTimer, bgSetInterval, bgSetTimeout, type BgTimer } from "./bgtimer.ts";

/**
 * 道具栏的「不能丢」（服务端 flags 128，world/questitems.go itemFlagNoDrop）：只有任务道具里「丢了不能自己再弄到」的才标，
 * 野外打得到的合成素材（天空的三连贝）、料理成品虽然是任务道具（flags 64，自动清包跳过），手动丢是允许的。
 */
export function isNoDrop(it: InvItem): boolean {
  return ((it.flags ?? 0) & 128) !== 0;
}

/**
 * 道具栏「使用」钮：能不能用、怎么用，照道具窗口双击的规则（items.ts useItem）：
 * 服务端说能用（usable）、不是战斗专用（field 1）、不是拼图（图号 25150..25240，要先开底版）、
 * 目标是自己（target%100 = 0）直接用，是「其他人」（1）要选对象；全体类的（2..4）地图上本来就没反应。
 */
export function bagUseKind(it: InvItem): "none" | "self" | "pick" {
  if (!it.usable || it.field === 1 || (it.image >= 25150 && it.image <= 25240)) return "none";
  const t = it.target % 100;
  return t === 0 ? "self" : t === 1 ? "pick" : "none";
}

/** 玛蕾菲雅（原名；改过名的也是）：倒下一次会扣成长率，任何自动换宠都不该把她推上去顶替 */
export function isMarefiaPet(p: { name: string }): boolean {
  return p.name.includes("玛蕾菲雅");
}

/** 「战宠阵亡换宠」挑备用宠：不是正在出战的、不在骑乘、血大于 1，而且不是玛蕾菲雅 */
export function pickBackupPet<T extends { slot: number; state: string; hp: number; name: string }>(all: T[], cur: { slot: number }): T | undefined {
  return all.find((p) => p.slot !== cur.slot && p.state !== "ride" && p.hp > 1 && !isMarefiaPet(p));
}

/** 肉（「肉全吃掉」开关、清包用）：肉的图号或名字有「肉」，回气力的肉也算。任务道具由调用处另外挡着，不会动。 */
export function isMeat(it: Pick<InvItem, "image" | "name">): boolean {
  return (it.image >= 24000 && it.image <= 24044) || it.name.includes("肉");
}

/**
 * 这块肉在战斗外怎么吃：hp 补耐久力（人物、宠物都能吃），mp 只补气力（人物吃），none 战斗外吃不了
 *（解除状态的、只能战斗中用的 field 1、服务端说不能用的）。
 */
export function meatUse(it: InvItem): "hp" | "mp" | "none" {
  if (it.field === 1) return "none";
  return isHealItem(it) ? "hp" : isMpItem(it) ? "mp" : "none";
}

function escHtml(s: string): string {
  return String(s ?? "").replace(/[&<>"']/g, (c) => (
    c === "&" ? "&amp;" : c === "<" ? "&lt;" : c === ">" ? "&gt;" : c === "\"" ? "&quot;" : "&#39;"
  ));
}

/** 地图页用的资料：这层每一格（0 资料还没到、1 不可走、2 可走、3 传送点）和画面上的人物；version 是资料到了几批 */
export interface AssaFloorMap {
  floor: number; name: string; w: number; h: number; version: number;
  walk: Uint8Array;
  tiles: Uint16Array; objs: Uint16Array; // 地块 / 物件的地图图号，配 tileColor 画出地形颜色
  self: [number, number] | null;
  marks: { name: string; x: number; y: number; kind: string }[];
}

export interface AssaHost {
  floorMap?: () => AssaFloorMap | null;
  /** 向服务端要这一层某一块（最多 64×64）的地图资料（MapReq）：地图页要显示整层，没去过的格子也要有资料 */
  mapReq?: (floor: number, x1: number, y1: number, x2: number, y2: number) => void;
  tileColor?: (mapNumber: number) => [number, number, number] | null;
  tileColorVersion?: () => number;
  charName: () => string;
  quests?: ScriptEnv["quests"];
  status: () => S2CStatus | null;
  inv: () => InvItem[];
  gold: () => number;
  floor: () => number;
  floorEntry?: ScriptEnv["floorEntry"];
  plainWalkable?: ScriptEnv["plainWalkable"];
  pos: () => [number, number];
  isBattle: () => boolean;
  isMoving: () => boolean;
  partyCount: () => number;
  nearbyNpcs: () => NearbyNpc[];
  currentNpcWin: () => S2CNpcWindow | null;
  currentShopWin: () => S2CShopWindow | null;
  /** 脚本的 petpool / poolvar：寄放栏里的宠物清单（最近一次 PetPool） */
  poolPets?: ScriptEnv["poolPets"];
  loadMemo?: ScriptEnv["loadMemo"];
  saveMemo?: ScriptEnv["saveMemo"];

  walkTo: ScriptEnv["walkTo"];
  turn: (dir: number) => void;
  talk: (id: number) => void;
  replyNpc: (win: S2CNpcWindow, button: number, data: string) => void;
  replyShop: (win: S2CShopWindow, data: string) => void;
  useItem: (slot: number, target: number) => void;
  /** 道具栏的「使用」：跟道具窗口双击同一套（直接用 / 请服务端开「要对谁使用？」的清单选对象，items.ts usePanelItem） */
  usePanelItem?: (slot: number) => void;
  moveItem: (from: number, to: number) => void;
  dropItem: (slot: number) => void;
  useMagic: (slot: number, target: number) => void;
  pickUp: (dir: number) => void;
  statUp: (stat: number) => void;
  petState: (slot: number, state: string) => void;
  petRide: (slot: number) => void;
  petRename: (slot: number, name: string) => void;
  dropPet: (slot: number) => void;
  petSkillUse: (petSlot: number, skillSlot: number, arg: string) => void;
  returnHome: () => void;

  autoBattle: () => boolean;
  setAutoBattle: (on: boolean) => void;
  quickBattle: () => boolean;
  setQuickBattle: (on: boolean) => void;
  autoEncount: () => boolean;
  setAutoEncount: (on: boolean) => void;
  sendChat: (text: string) => void;
  pets: () => PetInfo[];
  log: (text: string) => void;
  /** 画面最下面状态行的临时提示（同时写进聊天栏） */
  notice?: (text: string) => void;
  /** 现在这层的地图名（界面上不露内部楼层号） */
  floorName?: () => string;
  /** 宠物的游戏贴图（站立朝前的静态一帧，petsprite.ts）解码成画布，宠物百科点开一只显示图片用；取不到就空白 */
  petSprite?: (sprite: number) => Promise<[HTMLCanvasElement, number, number] | null>;
}

/** 宠物百科的一行（服务端 PetDex.rows，/petdex 送的）：成长三个数是每级「攻+防+敏」×100 */
export interface PetDexRow { temp: number; name: string; ver: string; attr: number[]; lo: number; avg: number; hi: number; got: boolean; locked: boolean; src: string; sprite: number;
  /** 去哪抓的一句话（1 级抓宠点、任务奖励、兑换处……；没开放的是空的），和能不能按「传送」（服务端 dexspot.go） */
  where: string; warp: boolean }
export function parsePetDexRow(line: string): PetDexRow | null {
  const f = line.split("|");
  if (f.length < 10) return null;
  const n = (v: string) => { const x = Number(v); return Number.isFinite(x) ? x : 0; };
  return { temp: n(f[0]), name: f[1], ver: f[2], attr: f[3].split(",").map(n), lo: n(f[4]), avg: n(f[5]), hi: n(f[6]), got: f[7] === "1", locked: f[8] === "1", src: f[9], sprite: n(f[10] ?? "0"), where: f[11] ?? "", warp: f[12] === "1" };
}
/** 属性：「地6水4」（服务端是 0~100，÷10）；全 0 写「无」 */
export function dexAttrText(attr: readonly number[]): string {
  const t = ["地", "水", "火", "风"].map((nm, k) => ((attr[k] ?? 0) > 0 ? `${nm}${Math.round(attr[k] / 10)}` : "")).join("");
  return t || "无";
}
/** 成长范围一行：最低/最高/平均（每级 攻+防+敏，一位小数），例「4.2/4.9/4.6」 */
export function dexGrowText(r: Pick<PetDexRow, "lo" | "avg" | "hi">, digits = 1): string {
  return [r.lo, r.hi, r.avg].map((v) => (v / 100).toFixed(digits)).join("/");
}

/**
 * 按两下确认（删方案、删脚本这类救不回来的操作）：第一下按钮变红字「确认？」，3 秒内再按一下才回传 true；过时恢复原样
 */
function armConfirm(btn: HTMLButtonElement): boolean {
  if (btn.dataset.armed === "1") {
    btn.dataset.armed = ""; clearTimeout(Number(btn.dataset.armTimer));
    btn.textContent = btn.dataset.armLabel ?? btn.textContent; btn.style.color = "";
    return true;
  }
  btn.dataset.armed = "1"; btn.dataset.armLabel = btn.textContent ?? "";
  btn.textContent = "确认？"; btn.style.color = "#ff5d52";
  btn.dataset.armTimer = String(setTimeout(() => {
    btn.dataset.armed = ""; btn.textContent = btn.dataset.armLabel ?? ""; btn.style.color = "";
  }, 3000));
  return false;
}

/**
 * 宠物评级只有一处实现：服务端（server/internal/world/petgrade.go）算好成长率（ext.rate，×100 的整数）与档位（ext.grade，1 垃圾 … 6 超极品，
 * 0 = 没有：1 级、玛蕾菲雅），随宠物资料发来；客户端只显示，不再自己算。六档的名字与颜色集中写在这里，要调颜色只改这一处。
 * 下标 = ext.grade - 1，由低到高。
 */
export const PET_GRADES: { grade: string; color: string }[] = [
  { grade: "垃圾", color: "#ff7b72" },
  { grade: "次品", color: "#ffa657" },
  { grade: "普通", color: "#e6edf3" },
  { grade: "上等", color: "#7ee787" },
  { grade: "极品", color: "#ffd84a" },
  { grade: "超极品", color: "#c77dff" },
];

/** 抓宠筛选「评级≥」的选项：值是档位下标（0 = 不限，1 次品以上 … 5 超极品） */
export const MIN_GRADE_OPTIONS: [number, string][] = [[0, "不限"], [1, "次品"], [2, "普通"], [3, "上等"], [4, "极品"], [5, "超极品"]];

/** 服务端发来的档位下标（0 垃圾 … 5 超极品）；没有评级回 -1 */
export function petGradeIdx(p: PetInfo): number {
  const g = p.ext?.grade ?? 0;
  return g >= 1 && g <= PET_GRADES.length ? g - 1 : -1;
}

const EQUIP_SLOTS = 9; // 背包格从第 9 号起（0~8 是身上装备）
const BAG_CAP = 15;    // 背包：原版单页 15 格

/** 状态卡石币：不足 1 万照写数字；1 万以上以「万」为单位只写到万位（去掉零头，不四舍五入），例 1,884,321 → 188万 */
export function fmtWan(n: number): string {
  if (Math.abs(n) < 10000) return String(n);
  return `${Math.trunc(n / 10000)}万`;
}

/** 状态卡的版本：3.0 与 4.0 已合并，卡上只写「4.0」（别处的纪元名称照旧） */
function cardVer(era: number): string {
  const v = eraShortVer(era);
  return v === "3.0-4.0" ? "4.0" : v;
}

// ---------------- 宠物百科的系别标记（浏览器本地，不分角色；读写都包 try/catch，读不到当作没有标记） ----------------
// 标记的是「系别」（标题行上的星号，例如「老虎系」），不是某只宠物；旧的按单只收藏的键 assa_dex_fav 不再读
const DEX_FAMILY_MARK_KEY = "assa_dex_fam_mark";
export function loadDexFamilyMarks(): string[] {
  try {
    const raw = localStorage.getItem(DEX_FAMILY_MARK_KEY);
    const a = raw ? JSON.parse(raw) : [];
    return Array.isArray(a) ? a.filter((x) => typeof x === "string" && x !== "") : [];
  } catch { return []; }
}
export function saveDexFamilyMarks(marks: Iterable<string>) {
  try { localStorage.setItem(DEX_FAMILY_MARK_KEY, JSON.stringify([...marks])); } catch { /* 存不了就算了：只是这次没记住 */ }
}
/** 被标记的系别整组排到最前面；标记的之间、没标记的之间都保持原来的相对顺序 */
export function orderFamilyGroups<T extends { label: string }>(groups: readonly T[], marks: ReadonlySet<string>): T[] {
  return [...groups.filter((g) => marks.has(g.label)), ...groups.filter((g) => !marks.has(g.label))];
}

interface LiveFighter {
  slot: number;
  name: string;
  level: number;
  hp: number;
  maxHp: number;
  mp: number;
  maxMp: number;
  rideName?: string;
  rideHp: number;
  rideMaxHp: number;
  dead: boolean;
  captured: boolean;
}

const ALL_TARGETS: AiTarget[] = ["auto", "enemy", "self", "pet", "owner", "allies", "enemies", "all"];

/**
 * 5转140 极品人各转加点目标（照本服转生公式 server/internal/world/transmigration.go 的单机规则推演，见 reports/marathon_tools/logs/impl_tensei.md）：
 * 公式：四项总和（扣掉英雄的祝福点）÷12 + 任务累计 ÷ 4 + (等级累计 − 85 × 转生数) ÷ 4，等级每转只算到 130；红利 10 × 转生数。
 * 条件：每转做完 8 个必做任务（任务项拿满 20）+ 每转吃 5 个英雄的祝福（龙王点，累计到 30，转生后原数补回）
 * → 5转140 满点 625。前 4 转练到 131 级就够转，4 转升 5 转那一世练到 140（至少 134）。
 * 目标值 = 转生前一刻四项合计（含这一转的祝福 5 点）：415 / 460 / 495 / 528 / 588，毕业 625。
 */
const PERFECT5_TARGETS: { trans: number; label: string; target: [number, number, number, number]; tip: string }[] = [
  { trans: 0, label: "0转 Lv131 再转 · 92/132/52/139", target: [92, 132, 52, 139], tip: "0转练到 131 级、做完 8 个必做任务、吃 5 个英雄的祝福后再转 → 1转底子50" },
  { trans: 1, label: "1转 Lv131 再转 · 105/144/67/144", target: [105, 144, 67, 144], tip: "1转练到 131 级再转 → 2转底子70" },
  { trans: 2, label: "2转 Lv131 再转 · 112/161/57/165", target: [112, 161, 57, 165], tip: "2转练到 131 级再转 → 3转底子88" },
  { trans: 3, label: "3转 Lv131 再转 · 115/172/66/175", target: [115, 172, 66, 175], tip: "3转练到 131 级再转 → 4转底子106" },
  { trans: 4, label: "4转 Lv140 再转 · 132/190/72/194", target: [132, 190, 72, 194], tip: "4转要练到 140 级（至少 134）再转 → 5转底子128" },
  { trans: 5, label: "5转 Lv140 攻敏战神 · 136/241/21/227", target: [136, 241, 21, 227], tip: "5转140 满点625：高敏高攻带血，通吃Boss与挂机" },
  { trans: 5, label: "5转 Lv140 PK血敏医 · 273/0/84/268", target: [273, 0, 84, 268], tip: "5转140 满点625：高血高敏精控，PK/高难队医" },
];

/**
 * 任务页两颗钮现在是什么：主钮（运行 / 停止 / 续跑）、副钮（暂停 / 停止 / 不显示）。
 * 脚本停在 pause、waituser（交宠、花钱前问你）时主钮是「续跑」、副钮是「停止」：不想做就能直接停，不用先续跑
 */
export function scriptCtrlState(running: boolean, paused: boolean): { main: "run" | "stop" | "resume"; second: "pause" | "stop" | null } {
  if (!running) return { main: "run", second: null };
  return paused ? { main: "resume", second: "stop" } : { main: "stop", second: "pause" };
}

/** StatusSync 里状态卡要用的几项（倍率服务端是 ×10 的整数，协议没有小数） */
export function overviewFromSync(m: S2CStatusSync): { maxGold: number; exp: number; effExp: number; era: number } {
  return { maxGold: m.maxGold, exp: m.expX10 / 10, effExp: m.effExpX10 / 10, era: m.era };
}

/** 宠物每级成长（攻 防 敏 血，×100）：升过级的用实测值，刚到手的用出生时的 */
function petGrowRow(p: PetInfo): number[] {
  const grow = p.ext?.grow ?? [];
  const real = p.ext?.real ?? [];
  return real.length >= 4 && p.level > (p.ext?.getLevel ?? 1) ? real : grow;
}

/**
 * 宠物的成长率与评级（状态卡、宠物页共用）。**凡是要显示评级、评级颜色的地方都从这里拿**，不要各写各的。
 * 数都来自服务端（ext.rate / ext.grade）；1 级没有成长率与评级，写「—」，颜色白色。
 */
function petGradeInfo(p: PetInfo): { sum3: string; grade: string; color: string } {
  const rate = p.ext?.rate ?? 0;
  const sum3 = rate > 0 ? (rate / 100).toFixed(2) : "—";
  const i = petGradeIdx(p);
  if (i < 0) return { sum3, grade: "—", color: "#fff" };
  return { sum3, grade: PET_GRADES[i].grade, color: PET_GRADES[i].color };
}

/**
 * 玛蕾菲雅的四项成长率（喂灵石项链加减的就是它：体、腕、耐、敏，每项 0..50）。喂的时候她只说「大幅提高」「略为提高」，
 * 看不到数字（2026-11-28 用户问「我怎么知道吃到了多少」），所以算档卡上直接写出来；合计 148 以上转宠时加值拿满。别的宠物不显示。
 */
export function marefiaAllocLine(p: PetInfo): string {
  const a = p.ext?.alloc ?? [];
  if (!isMarefiaPet(p) || a.length < 4) return "";
  const sum = a[0] + a[1] + a[2] + a[3];
  // 宠物页的字一律白色，只有总成长数字和评级跟着评级的颜色（用户 2026-11-29）；到 50 的那一项用粗体，不另外上色
  const one = (label: string, v: number) => `${label}${v >= 50 ? `<b>${v}</b>` : v}`;
  return `<div class="assa-pet-line" style="color:#fff">成长率：${one("体", a[0])} ${one("腕", a[1])} ${one("耐", a[2])} ${one("敏", a[3])}　合计 ${sum}／200</div>\n        `;
}

/**
 * 宠物页（成长计算器）的卡片 HTML。按钮带 data-act / data-slot，由外框统一接 click（事件委派）；
 * 0.5 秒刷新时内容没变就不重画，按下、放开之间按钮不会被换掉（以前每次整块重建，click 常常丢掉）
 */
export function calcCardsHtml(list: PetInfo[]): string {
  if (!list.length) return `<div class="assa-hint">当前没有携带宠物。</div>`;
  return list.map((p) => {
    const use = petGrowRow(p);
    const fmt = (arr: number[]) => arr.length >= 4
      ? `攻${(arr[0] / 100).toFixed(2)} 防${(arr[1] / 100).toFixed(2)} 敏${(arr[2] / 100).toFixed(2)} 血${(arr[3] / 100).toFixed(2)}`
      : "—";
    const remLv = Math.max(0, 140 - p.level);
    const pred140 = use.length >= 4
      ? `血${Math.round(p.maxHp + remLv * (use[3] / 100))} 攻${Math.round(p.atk + remLv * (use[0] / 100))} 防${Math.round(p.def + remLv * (use[1] / 100))} 敏${Math.round(p.agi + remLv * (use[2] / 100))}`
      : "—";
    const stTag = p.state === "battle" ? "[出战]" : p.state === "ride" ? "[骑乘]" : "";
    const g = petGradeInfo(p);
    const mm = isMarefiaPet(p); // 玛蕾菲雅不评级
    const btn = (act: string, txt: string) => `<button class="assa-mini-btn" data-act="${act}" data-slot="${p.slot}">${txt}</button>`;
    const acts = [btn("state", p.state === "battle" ? "休息" : "出战")];
    if (p.rideable) acts.push(btn("ride", p.state === "ride" ? "下马" : "骑乘"));
    if (g.sum3 !== "—") acts.push(btn("rename", "标成长改名"));
    // Lv120+ 的回收一律去 NPC（精华回收所），外挂不放分解钮；未满 120 级才有放生
    if (p.state !== "battle" && p.state !== "ride" && p.level < 120) acts.push(btn("recycle", "放生(+100石)"));
    return `<div class="assa-box">
        <div class="assa-box-title" style="display:flex;justify-content:space-between;align-items:center;gap:4px;color:#fff">
          <span>${stTag}${escHtml(p.freeName || p.name)} <small>Lv.${p.level} · 成长率 <b style="color:${g.color}">${g.sum3}</b></small></span>
          ${mm ? "" : `<span class="assa-sc-grade" style="color:${g.color};border-color:${g.color}">${g.grade}</span>`}
        </div>
        <div class="assa-pet-line" style="color:#fff">当前：血${p.maxHp} 攻${p.atk} 防${p.def} 敏${p.agi} 忠${p.loyalty}</div>
        ${marefiaAllocLine(p)}<div class="assa-pet-line" style="color:#fff">每级成长：${fmt(use)}</div>
        <div class="assa-pet-line" style="color:#fff">140级预测：${pred140}</div>
        <div class="assa-btn-row">${acts.join("")}</div>
      </div>`;
  }).join("");
}

type Quad = [number, number, number, number];

/** 外挂的挂机设定（平时页、战设页的快速战斗延迟与抓宠筛选……）：预设值。localStorage 按角色存（loadBotStore） */
export const BOT_DEFAULTS = {
  postHeal: true, postMagicHeal: false, postHpPct: 100, postMpPct: 40, postPetHpPct: 100, // 人物、战宠回血默认补满（用户 2026-11-28）
  postV: 2, // 回血线的版本：1（没有这个键）= 旧预设 80 / 80 的年代，读到时换成新预设
  safeStopEo: true, autoReturnHeal: false, autoExpFruit: false, autoUseItemName: "",
  autoRemount: false, autoPickup: false, autoSwapPet: false, minLoyalty: 0, petStopEoPct: 0,
  autoStat: false, autoStatPerfect5: false, statRatio: [1, 2, 0, 1] as Quad, statTarget: [0, 0, 0, 0] as Quad,
  quickFirstMs: 220, quickAttackMs: 260, quickMinMs: 500, quickEncountMs: 350,
  autoRotatePet: false, rotateTargetLv: 140, rotateSlotLvs: [140, 140, 140, 140, 140] as [number, number, number, number, number], stopWhenAllRotated: true,
  autoFilterPet: false, minPetGrade: 2, minPetHp: 0, minPetAtk: 0, minPetAgi: 0,
  stopOnGoodPet: false, autoRenameGood: false, beepOnGoodPet: true, stopOnPetFull: false,
  autoLootFilter: false, lootKeepWords: "肉,灵石,智慧,果,羽毛,首饰,宝石,铠,兜,斧,枪,棒,爪,骑乘,证,蛋,秘籍", lootDropWords: "",
};
export type BotOpts = typeof BOT_DEFAULTS;

/** 战斗方案里一并保存的「平时」页设定：补给与清包那一框。自动加点不可逆、满级换宠跟着这个角色的宠物，都不放进方案 */
export const PROFILE_DAILY_KEYS = ["postHeal", "postMagicHeal", "postHpPct", "postMpPct", "postPetHpPct", "autoReturnHeal", "autoRemount", "autoPickup",
  "autoExpFruit", "autoLootFilter", "autoUseItemName", "lootKeepWords", "lootDropWords"] as const;

/** 从现在的设定里取出要存进方案的那几项 */
export function pickProfileDaily(cur: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const k of PROFILE_DAILY_KEYS) out[k] = cur[k];
  return out;
}

/** 把方案带的「平时」页设定套到现在的设定上：只认 PROFILE_DAILY_KEYS 里的键，方案没写的不动，不合法的值照 parseBotOpts 的规则退回预设 */
export function applyProfileDaily(cur: BotOpts, daily: Record<string, unknown>): BotOpts {
  const merged: Record<string, unknown> = { ...cur };
  for (const k of PROFILE_DAILY_KEYS) if (k in daily) merged[k] = daily[k];
  return parseBotOpts(merged);
}

/**
 * 旧版存的抓宠筛选「个体≥」（开局分配点比模板多几点，-99 = 不限）换成新的「评级≥」（档位下标）：
 * 旧的极品 / 上等 / 普通 / 次品（+6 / +3 / -1 / -4，更早的 +4 / +1 / -2 / -5 先按新线算）→ 极品 / 上等 / 普通 / 次品，不限 → 不限；别的值取不高于它的最高一档。
 */
const OLD_GRADE_MINS: Record<number, number> = { 4: 6, 1: 3, [-2]: -1, [-5]: -4 };
export function migrateMinPetDelta(v: number): number {
  const d = OLD_GRADE_MINS[v] ?? v;
  return d >= 6 ? 4 : d >= 3 ? 3 : d >= -1 ? 2 : d >= -4 ? 1 : 0;
}

/** 存档读出来的设定逐项检查，缺的、不合法的用预设（换角色时整份换掉，不会留着上一个角色的值） */
export function parseBotOpts(raw: unknown): BotOpts {
  const o = (raw && typeof raw === "object" ? raw : {}) as Record<string, unknown>;
  const d = BOT_DEFAULTS;
  const b = (k: string, def: boolean) => typeof o[k] === "boolean" ? o[k] as boolean : def;
  const n = (k: string, def: number, lo: number, hi: number) => typeof o[k] === "number" && (o[k] as number) >= lo && (o[k] as number) <= hi ? o[k] as number : def;
  const s = (k: string, def: string) => typeof o[k] === "string" ? o[k] as string : def;
  const arr = <T extends number[]>(k: string, def: T, lo: number, hi: number): T =>
    (Array.isArray(o[k]) && (o[k] as unknown[]).length === def.length ? (o[k] as unknown[]).map((x) => Math.max(lo, Math.min(hi, Number(x) || 0))) : [...def]) as T;
  // 旧版偏慢的快战预设（350/450/800/600）换成新版预设；旧存档只有 quickDelayMs 的当成攻击延迟
  const oldQuick = o.quickFirstMs === 350 && o.quickAttackMs === 450 && o.quickMinMs === 800 && o.quickEncountMs === 600;
  const q = (k: string, def: number, lo: number) => oldQuick ? def : n(k, def, lo, 9900);
  const rotateTargetLv = n("rotateTargetLv", d.rotateTargetLv, 2, 140);
  return {
    postHeal: b("postHeal", d.postHeal), postMagicHeal: b("postMagicHeal", d.postMagicHeal),
    // 上限原来写 95，滑杆却拉得到 100：存了 100 再读会被当成不合法、退回预设。现在 0..100 都认。
    // 旧预设是人物 80 / 战宠 80：没有 postV 的旧存档里两项都还是 80 的，当作没设过，换成新预设 100（特意调过的值不动）
    ...(() => {
      const hp = n("postHpPct", d.postHpPct, 0, 100), pet = n("postPetHpPct", d.postPetHpPct, 0, 100);
      const old = o.postV !== 2 && o.postHpPct === 80 && o.postPetHpPct === 80;
      return { postHpPct: old ? d.postHpPct : hp, postPetHpPct: old ? d.postPetHpPct : pet };
    })(),
    postMpPct: n("postMpPct", d.postMpPct, 0, 100), postV: 2,
    safeStopEo: b("safeStopEo", d.safeStopEo), autoReturnHeal: b("autoReturnHeal", d.autoReturnHeal), autoExpFruit: b("autoExpFruit", d.autoExpFruit),
    autoUseItemName: s("autoUseItemName", d.autoUseItemName),
    autoRemount: b("autoRemount", d.autoRemount), autoPickup: b("autoPickup", d.autoPickup), autoSwapPet: b("autoSwapPet", d.autoSwapPet),
    minLoyalty: n("minLoyalty", d.minLoyalty, 0, 100),
    petStopEoPct: n("petStopEoPct", d.petStopEoPct, 0, 100),
    autoStat: b("autoStat", d.autoStat), autoStatPerfect5: b("autoStatPerfect5", d.autoStatPerfect5),
    statRatio: arr("statRatio", d.statRatio, 0, 9), statTarget: arr("statTarget", d.statTarget, 0, 999),
    quickFirstMs: q("quickFirstMs", d.quickFirstMs, 100), quickAttackMs: q("quickAttackMs", oldQuick ? d.quickAttackMs : n("quickDelayMs", d.quickAttackMs, 100, 2000), 100),
    quickMinMs: q("quickMinMs", d.quickMinMs, 200), quickEncountMs: q("quickEncountMs", d.quickEncountMs, 100),
    autoRotatePet: b("autoRotatePet", d.autoRotatePet), rotateTargetLv,
    rotateSlotLvs: Array.isArray(o.rotateSlotLvs) && o.rotateSlotLvs.length === 5
      ? arr("rotateSlotLvs", d.rotateSlotLvs, 0, 140) : [rotateTargetLv, rotateTargetLv, rotateTargetLv, rotateTargetLv, rotateTargetLv],
    stopWhenAllRotated: b("stopWhenAllRotated", d.stopWhenAllRotated),
    // 旧版存的「分解/放生」（petFilterMode 有值且不是 drop）= 自动分解，现已取消：读进来当成关闭，不转成自动放生
    autoFilterPet: b("autoFilterPet", d.autoFilterPet) && !(o.petFilterMode !== undefined && o.petFilterMode !== "drop"), minPetGrade: o.minPetGrade === undefined && o.minPetDelta !== undefined ? migrateMinPetDelta(n("minPetDelta", -1, -99, 99)) : n("minPetGrade", d.minPetGrade, 0, 5),
    minPetHp: n("minPetHp", d.minPetHp, 0, 999), minPetAtk: n("minPetAtk", d.minPetAtk, 0, 999), minPetAgi: n("minPetAgi", d.minPetAgi, 0, 999),
    stopOnGoodPet: b("stopOnGoodPet", d.stopOnGoodPet), autoRenameGood: b("autoRenameGood", d.autoRenameGood),
    beepOnGoodPet: b("beepOnGoodPet", d.beepOnGoodPet), stopOnPetFull: b("stopOnPetFull", d.stopOnPetFull),
    autoLootFilter: b("autoLootFilter", d.autoLootFilter), lootKeepWords: s("lootKeepWords", d.lootKeepWords), lootDropWords: s("lootDropWords", d.lootDropWords),
  };
}

/** 以前全帐号共用一份（自动加点的目标会套到别的角色身上，加点又不可逆），现在 `sa.assa.bot.<角色名>` 一个角色一份 */
const OLD_BOT_KEY = "sa.assa.bot";
export function botStoreKey(charName: string): string { return `${OLD_BOT_KEY}.${charName}`; }

/** 读这个角色的设定。还没存过、又有旧的共用设定：迁移给这个角色（只迁一次，迁完删掉旧的；之后别的角色从预设开始） */
export function loadBotStore(charName: string): unknown {
  if (!charName) return null;
  try {
    const own = localStorage.getItem(botStoreKey(charName));
    if (own !== null) return JSON.parse(own);
    const old = localStorage.getItem(OLD_BOT_KEY);
    if (old !== null) {
      localStorage.setItem(botStoreKey(charName), old);
      localStorage.removeItem(OLD_BOT_KEY);
      return JSON.parse(old);
    }
  } catch { /* ignore */ }
  return null;
}

export function saveBotStore(charName: string, o: Record<string, unknown>) {
  if (!charName) return; // 还没进游戏：不存
  try { localStorage.setItem(botStoreKey(charName), JSON.stringify(o)); } catch { /* ignore */ }
}

export class AssaPanel {
  private host: AssaHost;
  private root: HTMLDivElement;
  private body: HTMLDivElement;
  private toggleBtn!: HTMLButtonElement;
  private applyZoomFn: () => void = () => {};
  private collapsed = false;
  private tab: "monitor" | "combat" | "daily" | "script" | "calc" | "map" = "monitor";

  // 实时战斗监控状态
  private inBattle = false;
  private isQuick = false;
  private mySlot = 0;
  private turn = 0;
  private activeActorSlot = -1;
  private activeAction = "";
  private panelZoom = 1.2;
  private quickFirstMs = BOT_DEFAULTS.quickFirstMs;
  private quickAttackMs = BOT_DEFAULTS.quickAttackMs;
  private quickMinMs = BOT_DEFAULTS.quickMinMs;
  private quickEncountMs = BOT_DEFAULTS.quickEncountMs;
  private lastChatText = "";
  private fighters = new Map<number, LiveFighter>();
  private battleLogs: { at: string; text: string; cls: string }[] = [];
  /** 本轮原地遇敌从什么时候开始（0 = 没在挂）；中途关掉不到 1 分钟又开（回村补给之类）算同一轮 */
  private eoSince = 0;
  private eoOffAt = 0;
  /** 服务端的状态总览（StatusSync，上线时与 /ps_overview 送）里状态卡要用的几项 */
  private overview = { loaded: false, maxGold: 0, exp: 0, effExp: 0, era: 0, at: 0 };
  private battleHtml = "";              // 实时战况上次画的内容（同上，没变就不重画）
  private bagHtml = "";                 // 道具栏上次画的内容（没变就不重画，按钮才按得到）
  private cardHtml = "";                // 状态卡上次画的内容（同上：「战」「骑」按钮在按下和放开之间被重画的话，浏览器收不到 click）
  private bagSel = -1;                  // 道具栏里点选的格号
  /** 状态卡「战」「骑」要先离开原状态再切时，等宠物栏回来后补发的第二步（3 秒没等到就放弃） */
  private petPending: { slot: number; kind: "battle" | "ride"; until: number } | null = null;

  // ASSA 平时/挂机/抓宠精细配置（自动持久化到 localStorage）
  private postHeal = BOT_DEFAULTS.postHeal; // 战后自动吃肉/喝气药
  private postMagicHeal = BOT_DEFAULTS.postMagicHeal; // 战后优先用装备上的滋润精灵回血（省肉）
  private postV = BOT_DEFAULTS.postV; // 看似没人读：botOptsNow 按 BOT_DEFAULTS 的键逐项读 this，存档里的 postV 靠它写出去，不能删
  private postHpPct = BOT_DEFAULTS.postHpPct; // 战后人物补血比例 (%)
  private postMpPct = BOT_DEFAULTS.postMpPct; // 战后人物补气比例 (%)
  private postPetHpPct = BOT_DEFAULTS.postPetHpPct; // 战后战宠补血比例 (%)
  private lastPostHealAt = 0;
  private battleToken = 0;            // 每场战斗递增令牌，防止过期延时回调跨场/切角串台
  private safeStopEo = BOT_DEFAULTS.safeStopEo; // 危险保命停 EO
  private autoReturnHeal = BOT_DEFAULTS.autoReturnHeal; // 自动回渔村护士满血满气再传回续 EO
  private autoExpFruit = BOT_DEFAULTS.autoExpFruit; // 自动续吃智慧之果
  private autoUseItemName = BOT_DEFAULTS.autoUseItemName; // 自动续用指定消耗品名（如恶魔宝石/驱魔香）
  private autoRemount = BOT_DEFAULTS.autoRemount; // 落马后自动重新上马
  private lastMountSlot = -1;
  private autoPickup = BOT_DEFAULTS.autoPickup; // 战后自动拾取周边地上物品
  private autoSwapPet = BOT_DEFAULTS.autoSwapPet; // 战宠阵亡自动切换待命/备用宠出战
  private minLoyalty = BOT_DEFAULTS.minLoyalty; // 防掉忠门槛（0=关；战宠忠诚 < N 停止 EO）
  private petStopEoPct = BOT_DEFAULTS.petStopEoPct; // 战宠血量低于 N% 停止原地遇敌（0=关）

  // 升级自动加点（支持比例权重 + 四维目标值上限 + 5转140极品人自动跟随转生）
  private autoStat = BOT_DEFAULTS.autoStat;
  /**
   * 任务脚本改过的外挂设定（用户 2026-11-29 定：「不能有暗开关，想调整只能通过调整外挂」）。
   * 脚本的 set 赶路逃跑 / 只打 / 敌人上限 / 宠物防御 / 人物防御 / 宠物残血防御 / 宠物血线停遇敌 / 抓一只，改的都是面板上看得到的那一项
   *（战设页的赶路全逃、只打、敌人数量逃跑、人物与宠物的行动、战宠残血防御、一场只抓一只，平时页的战宠血线停遇敌），没有另外一层只在脚本里生效的开关。
   * 这里只记「脚本把哪一项从什么改成了什么」：这次脚本运行结束（跑完、出错、手动停止都算）后把它们改回开跑前的值；
   * 运行中用户自己又改过的那一项不动（现在的值已经不是脚本设的那个了）。
   * 脚本 set 能改的每一项都走这里（战设页、平时页的开关，自动战斗、快速战斗，捉宠方案，锁定宠名……），脚本里再没有「改了就不管」的开关；
   * 记下的是这一次开跑前的真实原值：同一项在一次运行里被脚本改好几次，原值只记第一次的。
   * 脚本用 equip 换上的武器也一样（touchEquip）。
   */
  private scriptTouched: { run: number; items: Map<string, { get: () => unknown; set: (v: unknown) => void; orig: unknown; val: unknown; still?: () => boolean }> } | null = null;
  /** still：还原前问一句「脚本改的还在不在」（不写就拿现在的值和脚本设的值比）；出战宠 / 骑乘这类一项里有好几样的用它 */
  private scriptTouch(key: string, get: () => unknown, set: (v: unknown) => void, val: unknown, applyNow = true, still?: () => boolean) {
    const run = this.scriptEngine.runSeq;
    if (this.scriptTouched && this.scriptTouched.run !== run) this.restoreScriptTouched();
    if (!this.scriptTouched) this.scriptTouched = { run, items: new Map() };
    const it = this.scriptTouched.items.get(key);
    if (it) it.val = val; else this.scriptTouched.items.set(key, { get, set, orig: get(), val, still });
    if (applyNow) set(val);
    if (!this.collapsed && (this.tab === "combat" || this.tab === "daily")) this.render(); // 面板上马上看得到脚本改了什么
  }
  /** 脚本不再要求这一项：改回开跑前的值 */
  private scriptUntouch(key: string) {
    const it = this.scriptTouched?.items.get(key);
    if (!it) return;
    it.set(it.orig);
    this.scriptTouched!.items.delete(key);
    if (!this.collapsed && (this.tab === "combat" || this.tab === "daily")) this.render();
  }
  private restoreScriptTouched() {
    const t = this.scriptTouched;
    if (!t) return;
    this.scriptTouched = null;
    this.captureWant = null;
    this.captureCut = false;
    const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
    for (const it of t.items.values()) if (it.still ? it.still() : same(it.get(), it.val)) it.set(it.orig);
    if (!this.collapsed && (this.tab === "combat" || this.tab === "daily")) this.render();
  }
  /** 定时看一眼：这次脚本运行结束了，就把它改过的设定改回去 */
  private tickScriptTouched() {
    const t = this.scriptTouched;
    if (t && (!this.scriptEngine.running || this.scriptEngine.runSeq !== t.run)) this.restoreScriptTouched();
  }
  /** 改面板上的一项战斗设定（AiSettings 的一个字段）并存档 */
  private touchAi<K extends keyof AiSettings>(key: K, val: AiSettings[K]) {
    this.scriptTouch(`ai.${String(key)}`, () => this.ai()[key], (v) => { const s = this.ai(); s[key] = v as AiSettings[K]; this.saveAi(s); }, val);
  }
  /** 改平时页的一项开关（战后吃肉、自动清包……，BotOpts 的一个布尔字段）并存档 */
  private touchBot(field: "postHeal" | "autoReturnHeal" | "autoStat" | "autoRotatePet" | "autoFilterPet" | "autoLootFilter" | "autoPickup" | "autoRemount", on: boolean) {
    this.scriptTouch(`bot.${field}`, () => this[field], (v) => { this[field] = !!v; this.saveBotOpts(); }, on);
  }
  /**
   * 「自动抓宠」：脚本 set 自动抓宠 要的值（还没设过是 null）。引擎在「一场只抓一只」抓到第一只后会把它关掉（captureCut），
   * 脚本把「抓一只」关掉时，引擎这一层的覆盖就结束：改回脚本自己要的值（脚本没设过就改回开跑前的）。
   * 三处写的是同一项（ai.capture），原值始终是开跑前的那一个，结束时一次还原。
   */
  private captureWant: boolean | null = null;
  private captureCut = false;
  private endCaptureCut() {
    if (!this.captureCut) return;
    this.captureCut = false;
    if (this.captureWant === null) this.scriptUntouch("ai.capture");
    else this.touchAi("capture", this.captureWant);
  }
  /**
   * 脚本的 equip 换上了武器 / 饰品：记下这个装备位原来是什么（名字，空 = 原来没装），脚本结束后换回来（脚本换上的还在才动；战斗中等打完，试几次）。
   * 引擎在换之前呼叫，所以这时装备位上还是原来的。
   */
  private equipBack: { slot: number; want: string; tries: number }[] = [];
  private equipName(slot: number): string { return this.host.inv().find((it) => it.slot === slot)?.name ?? ""; }
  private touchEquip(slot: number, cur: string) {
    this.scriptTouch(`equip.${slot}`, () => this.equipName(slot), (v) => {
      this.equipBack = this.equipBack.filter((r) => r.slot !== slot);
      this.equipBack.push({ slot, want: String(v ?? ""), tries: 0 });
      this.tickEquipBack();
    }, cur, false);
  }
  private tickEquipBack() {
    if (!this.equipBack.length || this.host.isBattle()) return;
    this.equipBack = this.equipBack.filter((r) => {
      const now = this.equipName(r.slot);
      if (now === r.want || ++r.tries > 10) return false; // 换回来了 / 试了十次还没换回来：不再试（装备条件不够、道具栏满……）
      if (r.want) {
        const it = this.host.inv().find((x) => x.slot >= EQUIP_SLOTS && x.name === r.want);
        if (!it) return false; // 原来那件不在道具栏里了（被丢掉、被存起来）：不动
        this.host.moveItem(it.slot, r.slot);
      } else {
        this.host.moveItem(r.slot, -1); // 原来这个位置是空的：脱下来放进道具栏第一个空格
      }
      return true;
    });
  }
  /**
   * 脚本的「宠物防御 / 人物防御」：战设页那一边三格行动（首回合、之后、每 N 回合）全改成防御，每 N 回合那格关掉；on = false 改回开跑前的。
   * fields = 那一边在 AiSettings 里的四个字段（首回合、之后、间隔行动、间隔回合数）
   */
  private touchGuard(key: string, on: boolean, fields: readonly [string, string, string, string]) {
    if (!on) { this.scriptUntouch(key); return; }
    const g: AiAction = { kind: "guard", name: "", target: "auto" };
    const [f1, f2, f3, fe] = fields;
    this.scriptTouch(key, () => { const x = this.ai() as unknown as Record<string, unknown>; return [x[f1], x[f2], x[f3], x[fe]]; },
      (v) => { const x = this.ai() as unknown as Record<string, unknown>; const a = v as [AiAction, AiAction, AiAction, number]; x[f1] = { ...a[0] }; x[f2] = { ...a[1] }; x[f3] = { ...a[2] }; x[fe] = a[3]; this.saveAi(x as unknown as AiSettings); },
      [g, g, g, 0]);
  }
  /**
   * 脚本的「骑宠出战」（set 骑宠出战,1）：抓不是 1 级的宠物时，骑着的骑宠下来、改成出战宠（人物没了骑宠的加成，一下打不死目标）。
   * 没骑宠就什么都不做。改之前记下谁在骑、谁在出战（petSnap），脚本结束或 set 骑宠出战,0 / set 抓宠设定,0 时换回：
   * 骑宠重新骑上、原来的出战宠重新出战；战斗中等打完，每一步发出去后等一阵再看，试几次。
   * 同时把「落马重骑」关掉（平时页的开关，不然下骑后打完一场它又骑上去），跟着一起还原。引擎的 ride（头目战前骑上骑宠）在这期间不骑。
   */
  private petSnap() {
    const pets = this.host.pets();
    const rd = pets.find((p) => p.state === "ride"), bt = pets.find((p) => p.state === "battle");
    return { rideSlot: rd?.slot ?? -1, rideName: rd?.name ?? "", battleSlot: bt?.slot ?? -1, battleName: bt?.name ?? "" };
  }
  private stanceGo: { slot: number; name: string; until: number; sentAt: number } | null = null; // 下骑之后，等骑宠下来再叫它出战
  private petsBack: { orig: ReturnType<AssaPanel["petSnap"]>; tries: number; nextAt: number } | null = null; // 还原：骑宠骑回去、出战宠叫回来
  private touchPetStance(on: boolean) {
    if (!on) { // 抓完：换回
      this.stanceGo = null;
      this.scriptUntouch("pets.stance");
      this.scriptUntouch("bot.autoRemount");
      return;
    }
    const rd = this.host.pets().find((p) => p.state === "ride");
    if (!rd) return; // 没在骑：没有要换的（已经换过的话，骑宠已经是出战宠，也不用再动）
    // 先记原样再动：这一次运行里只记第一次（骑回去时脚本才会再骑，再记也是同一份）
    this.scriptTouch("pets.stance", () => this.petSnap(), (v) => { this.petsBack = { orig: v as ReturnType<AssaPanel["petSnap"]>, tries: 0, nextAt: 0 }; this.tickPetsBack(); },
      null, false, () => !this.host.pets().some((p) => p.state === "ride"));
    this.touchBot("autoRemount", false);
    this.petsBack = null;
    this.host.petRide(-1);
    this.stanceGo = { slot: rd.slot, name: rd.name, until: Date.now() + 6000, sentAt: 0 };
  }
  /** 下骑之后：骑宠下来了（休息）就叫它出战；6 秒没成就放弃（血是 0 叫不出战，等脚本 heal） */
  private tickStanceGo() {
    const g = this.stanceGo;
    if (!g) return;
    if (this.host.isBattle()) return;
    if (Date.now() > g.until) { this.stanceGo = null; return; }
    const pets = this.host.pets();
    if (pets.some((p) => p.state === "ride")) return; // 还没下来
    const p = pets.find((x) => x.slot === g.slot && x.name === g.name);
    if (!p || p.state === "battle" || p.hp <= 0) { this.stanceGo = null; return; }
    const now = Date.now();
    if (now - g.sentAt < 1500) return; // 刚发过：等宠物栏回来
    g.sentAt = now;
    this.host.petState(g.slot, "battle");
  }
  private tickPetsBack() {
    const pb = this.petsBack;
    if (!pb || this.host.isBattle()) return;
    const now = Date.now();
    if (now < pb.nextAt) return;
    const pets = this.host.pets();
    const o = pb.orig;
    const stop = (why: string) => { this.petsBack = null; if (why) this.pushLog(`[脚本] ${why}`, "warn"); };
    const send = (f: () => void) => { if (++pb.tries > 8) { stop("骑宠 / 出战宠换了几次都没换回来，不再试了（看看骑宠的忠诚是不是够 100）"); return; } pb.nextAt = now + 1500; f(); };
    const riding = pets.find((p) => p.state === "ride");
    if (o.rideSlot >= 0) {
      if (riding) { if (riding.slot !== o.rideSlot) { stop(""); return; } } // 骑着别的了（玩家自己换的）：不动
      else {
        const p = pets.find((x) => x.slot === o.rideSlot && x.name === o.rideName);
        if (!p) { stop(""); return; } // 那只不在了（放生、寄放）
        if (!p.rideable || p.hp <= 0) { stop(`骑宠「${p.name}」现在骑不上（${p.hp <= 0 ? "没有血" : "忠诚不够等"}），没有换回去`); return; }
        send(() => this.host.petRide(p.slot));
        return;
      }
    }
    if (o.battleSlot >= 0) {
      const b = pets.find((x) => x.slot === o.battleSlot && x.name === o.battleName);
      if (b && b.state !== "battle" && b.state !== "ride" && b.hp > 0) { send(() => this.host.petState(b.slot, "battle")); return; }
    }
    this.petsBack = null;
  }
  /** 脚本问「换装还没换完吗」（check 抓宠换装中）：武器、出战宠、骑乘还有没换完的 */
  private stanceBusy(): boolean {
    return !!this.stanceGo || !!this.petsBack || this.equipBack.length > 0;
  }

  private autoStatPerfect5 = BOT_DEFAULTS.autoStatPerfect5;
  private statRatio: [number, number, number, number] = [...BOT_DEFAULTS.statRatio]; // 体/腕/耐/敏权重
  private statTarget: [number, number, number, number] = [...BOT_DEFAULTS.statTarget]; // 目标体/腕/耐/敏 (0=按权重不设上限)
  private statCursor = 0;

  // 满级换宠（支持按 1~5 号宠栏独立目标等级，兼容原版 转换战宠 1:n..5:n）
  private autoRotatePet = BOT_DEFAULTS.autoRotatePet;
  private rotateTargetLv = BOT_DEFAULTS.rotateTargetLv;
  private rotateSlotLvs: [number, number, number, number, number] = [...BOT_DEFAULTS.rotateSlotLvs];
  private stopWhenAllRotated = BOT_DEFAULTS.stopWhenAllRotated;

  // 抓宠精准筛选
  private autoFilterPet = BOT_DEFAULTS.autoFilterPet;
  private minPetGrade = BOT_DEFAULTS.minPetGrade; // 抓宠筛选「评级≥」：档位下标（PET_GRADES），2 = 普通以上，0 = 不限；1 级的还没有评级，不筛
  private minPetHp = BOT_DEFAULTS.minPetHp;
  private minPetAtk = BOT_DEFAULTS.minPetAtk;
  private minPetAgi = BOT_DEFAULTS.minPetAgi;
  private stopOnGoodPet = BOT_DEFAULTS.stopOnGoodPet;
  private autoRenameGood = BOT_DEFAULTS.autoRenameGood;
  private beepOnGoodPet = BOT_DEFAULTS.beepOnGoodPet;
  private stopOnPetFull = BOT_DEFAULTS.stopOnPetFull;

  // 掉落白/黑名单清包
  private autoLootFilter = BOT_DEFAULTS.autoLootFilter;
  private lootKeepWords = BOT_DEFAULTS.lootKeepWords;
  private lootDropWords = BOT_DEFAULTS.lootDropWords;

  // 批量料理 / 装备合成工坊状态
  private craftPetSlot = 0;
  private craftMats: string[] = ["", ""];
  private craftTarget = 10;
  private craftDone = 0;
  private craftRunning = false;
  private craftTimer: BgTimer | null = null;

  // 挂机闭环运行态
  private preBattlePetSlots = new Set<number>();
  private capturedThisFight = false;
  private pendingEvents: BattleEvent[] = []; // 画面战斗里还没播到的事件（播到才更新实时战况）
  private lastExpFruitAt = 0;
  private lastCustomUseAt = 0;
  private lastStatTickAt = 0;
  private healLoop: {
    stage: "toVillage" | "healing" | "returning";
    retFloor: number;
    retX: number;
    retY: number;
    resumeEo: boolean;
    startedAt: number;
  } | null = null;

  // 完整 .asc 任务脚本引擎
  private scriptText = Object.values(BUILTIN_SCRIPTS)[0] ?? "";
  private scriptKey = Object.keys(BUILTIN_SCRIPTS)[0] ?? ""; // 下拉单选的脚本（导入的是空字串）：启动前查它的前置任务
  private prereqArmUntil = 0;  // 前置没做完：按第一下只提示，这个时间前再按一下才真的启动
  private prereqMsg = "";
  private scriptTree: ReturnType<typeof groupScriptTree> | null = null;
  private scriptEngine: AssaScriptEngine;

  // 宠物百科（服务端 /petdex 送的名册：全部宠物，没开放纪元的带锁）
  private calcSubTab: "calc" | "radar" = "calc";
  private currentEra = 1;
  private petDex: { era: number; got: number; pct: number; rows: PetDexRow[] } | null = null;
  private dexOpen = new Set<string>(); // 百科里展开着的系别（预设全部收起）
  private dexSel = -1;                 // 百科里点开的宠物（模板编号）
  private dexMarks: string[] = loadDexFamilyMarks(); // 标记的系别（系别名，浏览器本地）

  getQuickDelays() {
    return { first: this.quickFirstMs, attack: this.quickAttackMs, minTime: this.quickMinMs, encount: this.quickEncountMs };
  }

  constructor(host: AssaHost) {
    this.host = host;
    this.scriptEngine = new AssaScriptEngine({
      status: () => this.host.status(),
      inv: () => this.host.inv(),
      gold: () => this.host.gold(),
      floor: () => this.host.floor(),
      floorEntry: this.host.floorEntry,
      plainWalkable: this.host.plainWalkable,
      pos: () => this.host.pos(),
      isBattle: () => this.host.isBattle(),
      isMoving: () => this.host.isMoving(),
      pets: () => this.host.pets(),
      partyCount: () => this.host.partyCount(),
      nearbyNpcs: () => this.host.nearbyNpcs(),
      lastBattle: () => this.lastBattleEnd,
      lostCount: () => this.lostBattles,
      currentNpcWin: () => this.host.currentNpcWin(),
      currentShopWin: () => this.host.currentShopWin(),
      poolPets: this.host.poolPets ? () => this.host.poolPets!() : undefined,
      loadMemo: this.host.loadMemo ? (k) => this.host.loadMemo!(k) : undefined,
      saveMemo: this.host.saveMemo ? (k, v) => this.host.saveMemo!(k, v) : undefined,
      walkTo: (x, y, avoidWarps) => this.host.walkTo(x, y, avoidWarps),
      turn: (d) => this.host.turn(d),
      talk: (id) => this.host.talk(id),
      replyNpc: (w, b, d) => this.host.replyNpc(w, b, d),
      replyShop: (w, d) => this.host.replyShop(w, d),
      useItem: (s, t) => this.host.useItem(s, t),
      moveItem: (f, t) => this.host.moveItem(f, t),
      dropItem: (s) => this.host.dropItem(s),
      useMagic: (s, t) => this.host.useMagic(s, t),
      pickUp: (d) => this.host.pickUp(d),
      petState: (s, st) => this.host.petState(s, st),
      petRide: (s) => this.host.petRide(s),
      petRename: (s, n) => this.host.petRename(s, n),
      dropPet: (s) => this.host.dropPet(s),
      returnHome: () => this.host.returnHome(),
      autoEncount: () => this.host.autoEncount(),
      setAutoEncount: (on) => this.host.setAutoEncount(on),
      setFlag: (k, on) => this.applyScriptFlag(k, on),
      getFlag: (k) => this.readScriptFlag(k),
      setText: (k, v) => this.applyScriptText(k, v),
      setLockPet: (name) => this.touchAi("captureName", name),
      onEquip: (slot, name) => this.touchEquip(slot, name),
      onStop: () => this.restoreScriptTouched(),
      stanceHeld: () => !!this.scriptTouched?.items.has("pets.stance"),
      sendChat: (t) => this.host.sendChat(t),
      healBusy: () => this.healChainActive,
      lastChat: () => this.lastChatText,
      quests: () => this.host.quests?.() ?? [],
      log: (t, cls) => this.pushLog(t, cls ?? "info"),
    });

    this.root = document.createElement("div");
    this.root.id = "assa-panel";
    this.injectStyles();

    const header = document.createElement("div");
    header.className = "assa-header";
    header.innerHTML = `<span>🦕 ASSA 外挂 <small>(F9 · 自动存档)</small></span>`;
    const hdrBtns = document.createElement("div");
    hdrBtns.style.display = "flex";
    hdrBtns.style.gap = "5px";
    // 外掛視窗位置獨立保存；拖曳標題列即可移動，縮放或收合不會把它彈回右上角。
    let savedPanelPos: { x: number; y: number } | null = null;
    try {
      const rawPos = localStorage.getItem("sa.assa.position");
      if (rawPos) {
        const p = JSON.parse(rawPos) as { x?: number; y?: number };
        if (Number.isFinite(p.x) && Number.isFinite(p.y)) savedPanelPos = { x: Number(p.x), y: Number(p.y) };
      }
    } catch { /* ignore */ }
    try {
      const savedZoom = localStorage.getItem("sa.assa.zoom");
      const z = parseFloat(savedZoom ?? "1.2");
      if (z >= 0.95 && z <= 1.55) this.panelZoom = z;
      // 手機橫向若仍停在 100%，預設提升至 150%；使用者之後仍可用標題列按鈕自行切換。
      if (window.matchMedia("(orientation: landscape) and (pointer: coarse)").matches && (!savedZoom || z <= 1.0)) {
        this.panelZoom = 1.5;
      }
    } catch { /* ignore */ }
    const zoomSteps = [1.0, 1.2, 1.35, 1.5];
    const zoomBtn = document.createElement("button");
    zoomBtn.className = "assa-toggle";
    zoomBtn.title = "点击切换外挂界面缩放（100% / 120% / 135% / 150%）";
    const applyZoom = () => {
      const z = this.panelZoom;
      this.root.style.setProperty("--assa-zoom", String(z));
      (this.root.style as unknown as Record<string, string>).zoom = String(z);
      const edge = Math.max(4, Math.round(8 / z));
      if (savedPanelPos) {
        this.root.style.left = `${savedPanelPos.x}px`;
        this.root.style.top = `${savedPanelPos.y}px`;
        this.root.style.right = "auto";
      } else {
        this.root.style.left = "auto";
        this.root.style.top = `${edge}px`;
        this.root.style.right = `${edge}px`;
      }
      if (this.collapsed) {
        this.root.style.width = "auto";
        this.root.style.height = "auto";
        this.root.style.maxHeight = "none";
      } else {
        const availW = Math.min(430, Math.max(260, Math.floor((window.innerWidth - 20) / z)));
        const availH = Math.max(260, Math.floor((window.innerHeight - 18) / z));
        this.root.style.width = `${availW}px`;
        this.root.style.height = `${availH}px`;
        this.root.style.maxHeight = `${availH}px`;
      }
      document.body.style.setProperty("--assa-reserve", `${Math.round(Math.min(430, (window.innerWidth - 20) / z) * z + 20)}px`);
      zoomBtn.textContent = `${Math.round(z * 100)}%`;
      try { localStorage.setItem("sa.assa.zoom", String(z)); } catch { /* ignore */ }
    };
    this.applyZoomFn = applyZoom;
    zoomBtn.onclick = () => {
      const curIdx = zoomSteps.findIndex((s) => Math.abs(s - this.panelZoom) < 0.05);
      this.panelZoom = zoomSteps[(curIdx + 1) % zoomSteps.length];
      applyZoom();
    };
    const toggleBtn = document.createElement("button");
    toggleBtn.className = "assa-toggle";
    toggleBtn.textContent = "收起";
    toggleBtn.onclick = () => this.toggle();
    this.toggleBtn = toggleBtn;
    hdrBtns.append(zoomBtn, toggleBtn);
    header.appendChild(hdrBtns);
    this.root.appendChild(header);

    // 拖曳標題列移動整個外掛；按鈕仍保留原本點擊行為，觸控與滑鼠皆可使用。
    let dragPointer: number | null = null;
    let dragStartX = 0, dragStartY = 0, panelStartX = 0, panelStartY = 0;
    const clampPanelPosition = (x: number, y: number) => {
      const rect = this.root.getBoundingClientRect();
      const maxX = Math.max(0, window.innerWidth - rect.width);
      const maxY = Math.max(0, window.innerHeight - rect.height);
      return { x: Math.max(0, Math.min(maxX, x)), y: Math.max(0, Math.min(maxY, y)) };
    };
    header.title = "按住此標題列拖曳，可移動 ASSA 外掛";
    header.addEventListener("pointerdown", (ev) => {
      if ((ev.target as HTMLElement).closest("button")) return;
      const rect = this.root.getBoundingClientRect();
      dragPointer = ev.pointerId;
      dragStartX = ev.clientX; dragStartY = ev.clientY;
      panelStartX = rect.left; panelStartY = rect.top;
      header.setPointerCapture(ev.pointerId);
      ev.preventDefault();
    });
    header.addEventListener("pointermove", (ev) => {
      if (dragPointer !== ev.pointerId) return;
      const p = clampPanelPosition(panelStartX + ev.clientX - dragStartX, panelStartY + ev.clientY - dragStartY);
      this.root.style.left = `${p.x}px`;
      this.root.style.top = `${p.y}px`;
      this.root.style.right = "auto";
      savedPanelPos = p;
    });
    const finishPanelDrag = (ev: PointerEvent) => {
      if (dragPointer !== ev.pointerId) return;
      dragPointer = null;
      try { localStorage.setItem("sa.assa.position", JSON.stringify(savedPanelPos)); } catch { /* ignore */ }
    };
    header.addEventListener("pointerup", finishPanelDrag);
    header.addEventListener("pointercancel", finishPanelDrag);
    window.addEventListener("resize", () => {
      if (!savedPanelPos) return;
      const p = clampPanelPosition(savedPanelPos.x, savedPanelPos.y);
      savedPanelPos = p;
      this.root.style.left = `${p.x}px`;
      this.root.style.top = `${p.y}px`;
      this.root.style.right = "auto";
      try { localStorage.setItem("sa.assa.position", JSON.stringify(p)); } catch { /* ignore */ }
    });

    const tabs = document.createElement("div");
    tabs.className = "assa-tabs";
    const tabDefs: [AssaPanel["tab"], string][] = [
      ["monitor", "战斗"],
      ["combat", "战设"],
      ["daily", "平时"],
      ["script", "任务"],
      ["calc", "宠物"],
      ["map", "地图"],
    ];
    for (const [id, label] of tabDefs) {
      const b = document.createElement("button");
      b.textContent = label;
      b.dataset.tab = id;
      b.onclick = () => { this.tab = id; this.render(); };
      tabs.appendChild(b);
    }
    this.root.appendChild(tabs);

    this.body = document.createElement("div");
    this.body.className = "assa-body";
    this.root.appendChild(this.body);

    this.root.addEventListener("keydown", (e) => {
      if (e.key !== "F9") e.stopPropagation();
    });
    window.addEventListener("keydown", (e) => {
      if (e.key === "F9") { e.preventDefault(); this.toggle(); }
    });
    window.addEventListener("resize", () => applyZoom());

    this.root.style.display = "none"; // 进游戏之前不显示（setVisible）
    document.body.appendChild(this.root);
    if (window.innerWidth < 1120) {
      this.collapsed = true;
      this.root.classList.add("collapsed");
      toggleBtn.textContent = "展开";
    }
    applyZoom();
    this.syncBotChar();
    this.render();
    bgSetInterval(() => {
      if (!this.host.charName()) return; // 未进入角色（登录 / 选线 / 选角 / 登出后）不跑任何挂机轮询，防止未选角期间继续发包
      this.syncBotChar();
      this.stepHealLoop();
      this.tickAutoStat();
      this.tickEoRound();
      this.tickScriptTouched();
      this.tickEquipBack();
      this.tickStanceGo();
      this.tickPetsBack();
      // 战后连补、脚本 heal 正在补的时候不另外补（以前三边同时跑，状态包还没回来就会连吃两块）
      if (!this.host.isBattle() && (this.postHeal || this.postMagicHeal) && !this.healChainActive && !this.scriptEngine.healing) {
        this.tryPostBattleHeal(false);
      }
      if (this.collapsed) return;
      if (this.tab === "monitor") {
        this.updateMonitorDom();
        this.autoQueryMonitorData();
      } else if (this.tab === "calc" || this.tab === "script") {
        this.updateLiveInfo();
        if (this.tab === "script") this.refreshRunBtn();
      }
      else if (this.tab === "map") this.tickMap();
    }, 500);
  }

  /** 脚本是否正在运行（给 battle.ts 判断是否让出手动指挥用） */
  isScriptRunning(): boolean { return this.scriptEngine.running; }

  /** 任务页「运行 / 停止 / 续跑」与「暂停 / 停止」两颗钮：脚本自己暂停（pause、waituser）或结束时也要跟着变（每 0.5 秒对一次） */
  private runBtnEl: HTMLButtonElement | null = null;
  private secBtnEl: HTMLButtonElement | null = null;
  private refreshRunBtn() {
    const b = this.runBtnEl;
    if (!b) return; // 刚建好、还没放进页面也要先设好字（不然要等 0.5 秒定时器才有字）
    const st = scriptCtrlState(this.scriptEngine.running, this.scriptEngine.paused);
    const armed = st.main === "run" && Date.now() < this.prereqArmUntil;
    const text = st.main === "resume" ? "▶ 续跑 .asc 脚本" : st.main === "stop" ? "⏹ 停止脚本"
      : armed ? "⚠ 前置没做完，仍要启动？" : "▶ 运行 .asc 脚本";
    if (b.textContent !== text) b.textContent = text;
    b.style.background = armed ? "#7a2e2e" : "";
    b.style.borderColor = armed ? "#ff7b72" : "";
    const sb = this.secBtnEl;
    if (sb) {
      const t2 = st.second === "pause" ? "⏸ 暂停" : st.second === "stop" ? "⏹ 停止" : "";
      if (sb.textContent !== t2) sb.textContent = t2;
      sb.style.display = st.second ? "" : "none";
    }
  }

  /** Ctrl+M：打开外挂并切到地图页（原本的游戏内地图窗口已移到这里） */
  openMap() {
    this.tab = "map";
    if (this.collapsed) this.toggle(); else this.render();
  }

  /** 进入游戏后才显示侧栏（登录、选线路、选人物的画面藏起来）；main.ts 换画面时呼叫 */
  private visible = false;
  setVisible(on: boolean) {
    if (on === this.visible) return;
    this.visible = on;
    if (on) this.syncBotChar();
    this.root.style.display = on ? "" : "none";
    document.body.classList.toggle("assa-open", on && !this.collapsed);
    if (on) this.applyZoomFn();
  }

  toggle() {
    if (!this.visible) return; // 还没进游戏：F9 不做事
    this.collapsed = !this.collapsed;
    this.root.classList.toggle("collapsed", this.collapsed);
    document.body.classList.toggle("assa-open", !this.collapsed);
    this.toggleBtn.textContent = this.collapsed ? "展开" : "收起";
    this.applyZoomFn();
    if (!this.collapsed) this.render();
  }

  private applyScriptFlag(k: string, on: boolean) {
    // 脚本 set 的每一项都改面板上看得到的那一项，并记进还原名单（scriptTouch）：脚本运行结束（跑完、出错、手动停止）后改回开跑前的值；没有只在脚本里生效的暗开关
    if (k === "快速战斗") this.scriptTouch("host.quickBattle", () => this.host.quickBattle(), (v) => this.host.setQuickBattle(!!v), on);
    else if (k === "自动战斗") this.scriptTouch("host.autoBattle", () => this.host.autoBattle(), (v) => this.host.setAutoBattle(!!v), on);
    else if (k === "自动抓宠") { this.captureWant = on; this.touchAi("capture", on); }
    // 赶路：路上的普通遇敌一律逃跑（NPC 开的战斗不能逃，照打）；要打怪拿东西、抓宠的段落脚本会先关掉
    else if (k === "赶路逃跑") this.touchAi("escapeAll", on); // 战设页「赶路全逃」
    else if (k === "宠物防御") this.touchGuard("ai.petActs", on, ["petFirst", "petThen", "petInterval", "petIntervalEvery"]); // 战设页宠物的三格行动：开 = 都改成防御；关 = 改回开跑前的
    else if (k === "人物防御") this.touchGuard("ai.humanActs", on, ["first", "then", "interval", "intervalEvery"]); // 战设页人物的三格行动
    else if (k === "抓一只") { // 战设页「一场只抓一只」；脚本打开它时，抓到那一只之后连「自动抓宠」也关掉（onBattleTurn）；关掉它时这一层覆盖结束（endCaptureCut）
      this.touchAi("captureOne", on);
      if (!on) this.endCaptureCut();
    }
    // 「抓宠设定」：写 0 = 抓宠这一段做完了，脚本改过的自动抓宠、抓非 1 级宠、捉宠方案（控血 / 猛毒抓宠）、锁定宠名、一场只抓一只、宠物防御、
    // 换上的武器、骑宠出战（出战宠与骑乘）立刻全部改回开跑前的值（写 1 什么都不做）
    else if (k === "抓宠设定") {
      if (!on) {
        for (const key of ["ai.capture", "ai.captureAnyLv", "ai.capturePlan", "ai.captureName", "ai.captureOne", "ai.petActs"]) this.scriptUntouch(key);
        // 这一段换的武器（equip）、出战宠与骑乘（骑宠出战）也一起换回：后面还要走路、打头目，不能拿着抓宠的棍棒去
        for (const key of [...(this.scriptTouched?.items.keys() ?? [])]) if (key.startsWith("equip.")) this.scriptUntouch(key);
        this.touchPetStance(false);
        this.captureWant = null; this.captureCut = false;
      }
    }
    else if (k === "抓非1级宠") this.touchAi("captureAnyLv", on); // 战设页「抓非 1 级宠」
    else if (k === "骑宠出战") this.touchPetStance(on); // 骑着的骑宠下骑、改成出战宠（抓非 1 级宠的准备）；写 0 换回
    // 脚本快捷开关（旧脚本在用）：开 = 用毒抓（捉宠方案 1 磨血 + 放毒；已经是方案 2 就不动），关 = 方案 3 直接抓。
    // 「控血抓宠」是同一个意思的别名（控血现在是方案里自带的滑杆，不再被脚本改写）。两个名字写的是同一项（捉宠方案），原值只记开跑前的那一个
    else if (k === "猛毒抓宠" || k === "控血抓宠") {
      const plan = this.ai().capturePlan;
      this.touchAi("capturePlan", on ? (plan === 3 ? 1 : plan) : 3);
    }
    else if (k === "丢非血肉") { this.touchAi("meat", on); if (on) this.dropAllMeat(); } // 战设页「肉全吃掉」；脚本打开时马上处理一次（任务道具不丢），之后每场战斗收尾再丢
    else if (k === "自动吃肉") this.touchBot("postHeal", on);
    else if (k === "自动回村") this.touchBot("autoReturnHeal", on);
    else if (k === "自动加点") this.touchBot("autoStat", on);
    else if (k === "自动换宠") this.touchBot("autoRotatePet", on);
    else if (k === "自动算档") this.touchBot("autoFilterPet", on);
    else if (k === "自动清包") this.touchBot("autoLootFilter", on);
    else if (k === "自动拾取") this.touchBot("autoPickup", on);
  }

  private applyScriptText(k: string, v: string) {
    // 都是面板上的设定，脚本运行结束后改回开跑前的值
    if (k === "只打") this.touchAi("onlyFightNames", v); // 战设页「只打」
    else if (k === "捉宠方案") this.touchAi("capturePlan", ([1, 2, 3].includes(Number(v)) ? Number(v) : 1) as 1 | 2 | 3); // 战设页「捉宠方案」：1 磨血加放毒 / 2 直接放毒 / 3 直接抓；脚本结束或抓完（抓宠设定,0）改回
    else if (k === "敌人上限") this.touchAi("escapeEnemyCount", Number(v) > 0 ? Number(v) + 1 : 0); // 战设页「敌人数量 ≥ N 逃跑」，N = 上限 + 1；0 = 不限
    else if (k === "宠物残血防御") this.touchAi("petGuardAt", Math.max(0, Number(v) || 0)); // 战设页「战宠残血防御」
    else if (k === "宠物血线停遇敌") { // 平时页「战宠血低于…停遇敌」
      this.scriptTouch("bot.petStopEoPct", () => this.petStopEoPct, (x) => { this.petStopEoPct = Number(x) || 0; this.saveBotOpts(); }, Math.max(0, Math.min(100, Number(v) || 0)));
    }
  }

  /** 脚本 check 读开关现在的状态（同 applyScriptFlag 那些名字）；不认得回 undefined */
  private readScriptFlag(k: string): boolean | undefined {
    const s = this.ai();
    switch (k) {
      case "快速战斗": return this.host.quickBattle();
      case "自动战斗": return this.host.autoBattle();
      case "自动抓宠": return !!s.capture;
      case "赶路逃跑": return !!s.escapeAll;
      case "宠物防御": return s.petFirst.kind === "guard" && s.petThen.kind === "guard";
      // 战设页宠物的首回合、之后每回合是「普通攻击」或「智能判断」：出战的宠物会出手（一条龙练级靠它：玛蕾菲雅只防御、不出手就拿不到经验）；只读，set 不改它
      case "宠物攻击": return ["auto", "attack"].includes(s.petFirst.kind) && ["auto", "attack"].includes(s.petThen.kind);
      case "人物防御": return s.first.kind === "guard" && s.then.kind === "guard";
      case "抓一只": return !!s.captureOne;
      // 骑宠出战：换好了（没人在骑，下来的骑宠已经出战或叫不出战）。没骑宠的人一直是 true
      case "骑宠出战": return !this.host.pets().some((p) => p.state === "ride") && !this.stanceGo;
      // 抓宠换装中：武器、出战宠、骑乘还有没换完的（脚本换完等它变 0 再往下走）
      case "抓宠换装中": return this.stanceBusy();
      case "抓非1级宠": return !!s.captureAnyLv;
      case "控血抓宠": case "猛毒抓宠": return s.capturePlan !== 3;
      case "丢非血肉": return !!s.meat;
      case "自动吃肉": return this.postHeal;
      case "自动回村": return this.autoReturnHeal;
      case "自动加点": return this.autoStat;
      case "自动换宠": return this.autoRotatePet;
      case "自动算档": return this.autoFilterPet;
      case "自动清包": return this.autoLootFilter;
      case "自动拾取": return this.autoPickup;
    }
    return undefined;
  }

  // ---------------- 接收游戏实时战斗与系统消息 ----------------

  private nowStr(): string {
    const d = new Date();
    const p = (n: number) => String(n).padStart(2, "0");
    return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
  }

  /** 外挂动态（脚本 print、抓宠、换宠……）：任务页「动态」列最后几条。战斗流水不记（实时战况已改成状态卡） */
  private pushLog(text: string, cls = "info") {
    this.battleLogs.push({ at: this.nowStr(), text, cls });
    if (this.battleLogs.length > 400) this.battleLogs.shift();
    this.logsHtml = null;
  }

  /** 平时页等外挂设定按角色各存一份：换了角色就读那个角色的（没存过就是预设） */
  private botChar = "";
  private syncBotChar() {
    const name = this.host.charName();
    if (name === this.botChar) return;
    this.botChar = name;
    Object.assign(this, parseBotOpts(loadBotStore(name)));
    this.statCursor = 0;
    if (!this.collapsed && (this.tab === "daily" || this.tab === "combat")) this.render();
  }
  /** 现在面板上的挂机设定（BOT_DEFAULTS 的每一项） */
  private botOptsNow(): BotOpts {
    const o: Record<string, unknown> = {};
    for (const k of Object.keys(BOT_DEFAULTS)) o[k] = (this as unknown as Record<string, unknown>)[k];
    return o as BotOpts;
  }
  private saveBotOpts() {
    if (this.host.charName() !== this.botChar) return; // 刚换角色、还没读那个角色的设定：不要把上一个角色的设定写过去
    saveBotStore(this.botChar, this.botOptsNow());
  }

  onBattleActor(slot: number, action: string) {
    if (this.activeActorSlot === slot && this.activeAction === action) return;
    this.activeActorSlot = slot;
    this.activeAction = action;
    if (!this.collapsed && this.tab === "monitor") this.updateMonitorDom();
  }

  /** 视觉战斗彻底播完回到地图时由 main.ts 调用，兜底清理监控面板残留的「战斗中」状态 */
  /** 战斗画面（含快速战斗）播完。resume：画面战斗要回报服务端可以开下一场，补完血才叫 */
  /**
   * 上一场战斗里倒下的出战宠的格位（-1 没有）。倒下的宠物战后血是 1 不是 0，只看血认不出来，所以战斗收场时记下；
   * 它的血补到 1 以上、或换了别的出战宠，就不再算倒下。
   */
  private petFell = -1;
  /** 这只出战宠现在算不算「倒下」：血是 0，或上一场倒下后血还停在 1 */
  private petIsDown(p: { slot: number; hp: number }): boolean {
    if (this.petFell >= 0 && (this.petFell !== p.slot || p.hp > 1)) this.petFell = -1;
    return p.hp <= 0 || this.petFell === p.slot;
  }
  /** 这次脚本运行期间人物战败了几场（脚本的 check 战败次数 用；人物倒下后服务端就地复活，不看这个脚本不知道） */
  private lostBattles = 0;

  onBattleVisualFinish(resume?: () => void, petDown = false) {
    if (petDown) this.petFell = this.host.pets().find((p) => p.state === "battle")?.slot ?? -1;
    this.flushPendingEvents();
    this.inBattle = false;
    this.activeActorSlot = -1;
    this.activeAction = "";
    if (!this.collapsed && this.tab === "monitor") this.updateMonitorDom();
    // 「肉全吃掉」（平时页的开关）只在这里执行一次：战斗画面（含快速战斗）收尾、isBattle 已经为假时，先吃肉再走补给（任务道具 flags&64 不动）
    if (this.ai().meat) this.dropAllMeat();
    // 平时页「战宠血低于…停遇敌」（脚本的 set 宠物血线停遇敌 改的也是它）：每场战斗收尾，出战宠血量低于线就马上停原地遇敌
    if (this.petStopEoPct > 0 && this.host.autoEncount()) {
      const bp = this.host.pets().find((p) => p.state === "battle");
      if (bp && bp.maxHp > 0 && (bp.hp / bp.maxHp) * 100 < this.petStopEoPct) {
        this.host.setAutoEncount(false);
        this.pushLog(`⏸️ 战宠血量低于 ${this.petStopEoPct}%，已停止原地遇敌`, "gold");
      }
    }
    this.runHealChain(resume);
  }

  onReconnect() {
    this.battleToken++;
    this.inBattle = false;
    this.scriptEngine.onReconnect();
  }

  /** 登出 / 断线：停掉脚本与批量工坊，清空角色级运行态，防止选人界面继续发包或切号串数据 */
  onLogout() {
    this.battleToken++;
    if (this.scriptEngine.running || this.scriptEngine.paused) this.scriptEngine.stop();
    this.restoreScriptTouched();
    if (this.craftRunning || this.craftTimer !== null) this.stopBatchCraft("已登出");
    this.inBattle = false;
    this.isQuick = false;
    this.activeActorSlot = -1;
    this.activeAction = "";
    this.fighters.clear();
    this.pendingEvents = [];
    this.preBattlePetSlots.clear();
    this.healLoop = null;
    this.healChainActive = false;
    this.equipBack = [];
    this.stanceGo = null;
    this.petsBack = null;
    this.petPending = null;
    this.petFell = -1;
    this.lostBattles = 0;
    this.lastMountSlot = -1;
    this.eoSince = 0;
    this.eoOffAt = 0;
    this.eoSafeSent = null;
    this.botChar = "";
    this.overview = { loaded: false, maxGold: 0, exp: 0, effExp: 0, era: 0, at: 0 };
  }

  onBattleStart(m: S2CBattleStart, quick: boolean) {
    this.battleToken++;
    this.inBattle = true;
    this.isQuick = quick;
    this.mySlot = m.mySlot;
    this.turn = 0;
    this.activeActorSlot = -1;
    this.activeAction = "";
    this.capturedThisFight = false;
    this.pendingEvents = [];
    const curPets = this.host.pets();
    this.preBattlePetSlots = new Set(curPets.map((p) => p.slot));
    const ride = curPets.find((p) => p.state === "ride");
    if (ride) this.lastMountSlot = ride.slot;

    this.fighters.clear();
    for (const f of m.fighters ?? []) {
      this.fighters.set(f.slot, {
        slot: f.slot, name: f.name, level: f.level,
        hp: f.hp, maxHp: f.maxHp, mp: f.mp, maxMp: f.maxMp,
        rideName: f.rideName, rideHp: f.rideHp, rideMaxHp: f.rideMaxHp,
        dead: f.hp <= 0, captured: false,
      });
    }
    if (!this.collapsed && this.tab === "monitor") this.updateMonitorDom();
  }

  /**
   * 收到一回合的结果。快速战斗没有演出，直接套用；画面战斗要等战斗画面播到那一下（battle.ts onEventsShown）
   * 才更新实时战况，免得还没轮到出手就先显示血量变化、捕捉还在走过去就先把敌人灰掉。
   */
  onBattleTurn(m: S2CBattleTurn) {
    this.turn = m.turn;
    const evs = m.events ?? [];
    // 脚本「抓一只」：抓到一只就记下来，之后（下一场也一样）不再抓，直到脚本重新打开；
    // 不能等脚本看到宠物栏多一只才停——快速战斗一场接一场，脚本还没看到下一场就开始了
    if (this.scriptEngine.running && this.scriptTouched?.items.has("ai.captureOne")
      && evs.some((e) => e.kind === "capture" && e.ok && e.actor === this.mySlot)) {
      const a = this.ai();
      if (a.captureOne && a.capture) { this.captureCut = true; this.touchAi("capture", false); }
    }
    if (this.isQuick) { this.applyBattleEvents(evs); return; }
    this.pendingEvents.push(...evs);
  }

  /** 战斗画面播到这几个事件时由 main.ts 转来（battle.ts onEventsShown） */
  onBattleEventsShown(evs: BattleEvent[]) {
    if (!evs.length) return;
    const shown = new Set(evs);
    this.pendingEvents = this.pendingEvents.filter((e) => !shown.has(e));
    this.applyBattleEvents(evs);
  }

  /** 还没播到的事件（战斗提前结束、演出被跳过）一次补上 */
  private flushPendingEvents() {
    if (!this.pendingEvents.length) return;
    const rest = this.pendingEvents;
    this.pendingEvents = [];
    this.applyBattleEvents(rest);
  }

  onBattleJoin(m: S2CBattleJoin) {
    for (const f of m.fighters ?? []) {
      this.fighters.set(f.slot, {
        slot: f.slot, name: f.name, level: f.level,
        hp: f.hp, maxHp: f.maxHp, mp: f.mp, maxMp: f.maxMp,
        rideName: f.rideName, rideHp: f.rideHp, rideMaxHp: f.rideMaxHp,
        dead: f.hp <= 0, captured: false,
      });
    }
    if (!this.collapsed && this.tab === "monitor") this.updateMonitorDom();
  }

  private applyBattleEvents(evs: BattleEvent[]) {
    const mpCarrying = new Set(["magic", "heal", "revive", "item", "field", "status", "barrier", "reverse", "cure"]);
    for (const ev of evs) {
      if (ev.kind === "petin") {
        this.fighters.delete(ev.target);
        continue;
      }
      if (ev.kind === "petout") {
        this.fighters.set(ev.target, {
          slot: ev.target, name: ev.name, level: ev.level,
          hp: ev.hp, maxHp: ev.maxHp, mp: 0, maxMp: 0,
          rideName: "", rideHp: 0, rideMaxHp: 0,
          dead: ev.hp <= 0, captured: false,
        });
        continue;
      }
      const actor = this.fighters.get(ev.actor);
      if (ev.kind === "field") {
        if (actor && ev.actorMp >= 0 && ev.actorMp <= actor.maxMp) actor.mp = ev.actorMp;
        continue;
      }
      const target = ev.target >= 0 ? this.fighters.get(ev.target) : undefined;
      const victim = ev.guardian >= 0 ? (this.fighters.get(ev.guardian) ?? target) : target;
      if (victim) {
        if (ev.hp >= 0) victim.hp = ev.hp;
        if (ev.dead) { victim.hp = 0; victim.dead = true; }
        else if ((ev.kind === "revive" || ev.result === "revive") && ev.hp > 0) victim.dead = false;
        if (ev.mpDamage > 0 && victim !== actor && victim.maxMp > 0) victim.mp = Math.min(victim.maxMp, victim.mp + ev.mpDamage);
        if (ev.rideHp >= 0 && victim.rideMaxHp > 0) victim.rideHp = ev.rideHp;
      } else if (actor && ev.target < 0) {
        // 仅对带血量结算的自身事件（如中毒、状态结算或明确死亡）更新血量，避免空事件将施法者血条归零
        if (ev.dead) { actor.hp = 0; actor.dead = true; }
        else if (ev.hp > 0) actor.hp = ev.hp;
      }
      if (actor) {
        // actorHp 只有攻击类事件才带（吸血、被镜反射）；其余事件这栏是 0，不能当成行动者倒下
        if (ev.actorHp > 0) actor.hp = ev.actorHp;
        else if (ev.result === "reflect" && (ev.kind === "attack" || ev.kind === "counter")) { actor.hp = 0; actor.dead = true; }
        if (ev.actorMp >= 0 && ev.actorMp <= actor.maxMp && (ev.actorMp > 0 || mpCarrying.has(ev.kind))) actor.mp = ev.actorMp;
      }
      if (ev.kind === "capture" && ev.ok) {
        if (target) target.captured = true;
        this.capturedThisFight = true;
        this.pushLog(`成功捕获 ${target?.name ?? ""}(Lv${target?.level ?? "?"})`, "good");
      }
    }
    if (!this.collapsed && this.tab === "monitor") this.updateMonitorDom();
  }

  /** 最近一场战斗的结果（脚本 iflost 用） */
  private lastBattleEnd: { result: string; at: number } | null = null;
  onBattleEnd(m: S2CBattleEnd, pvp: boolean) {
    if (this.isQuick) this.flushPendingEvents();
    this.inBattle = false;
    this.lastBattleEnd = { result: m.result, at: Date.now() };
    if (m.result === "lose" && !pvp) this.lostBattles++;
    if (!pvp) {
      const tok = ++this.battleToken;
      const charAtEnd = this.host.charName();
      // 战后补给改在战斗画面（含快速战斗）结束时连补：onBattleVisualFinish → runHealChain。
      // 原本在这里 100ms 后补一次，画面战斗那时还在收尾（isBattle 仍为真），精灵补血根本不会放
      bgSetTimeout(() => {
        if (this.battleToken !== tok || this.inBattle || this.host.charName() !== charAtEnd) return;
        if (this.autoFilterPet && this.capturedThisFight) this.runCapturedPetFilter(this.host.pets());
        if (this.stopOnPetFull && this.host.pets().length >= 5 && this.host.autoEncount()) {
          this.host.setAutoEncount(false);
          playAssaBeep(660);
          this.pushLog(`⏸️ 宠物栏已满 5/5，已自动停止原地遇敌！`, "gold");
        }
        if (this.autoLootFilter) this.runLootCleanup();
        if (this.autoPickup) { for (let d = 0; d < 8; d++) this.host.pickUp(d); }
        if (this.autoExpFruit) this.tryAutoExpFruit();
        if (this.autoUseItemName.trim()) this.tryAutoCustomItem();
        if (this.autoRotatePet) this.tryAutoRotatePet();
        if (this.autoRemount) this.tryAutoRemount();
      }, 320);
    }
    if (!this.collapsed && this.tab === "monitor") this.updateMonitorDom();
  }

  onPetsUpdate(list: PetInfo[]) {
    if (this.autoFilterPet && this.capturedThisFight && !this.host.isBattle()) {
      this.runCapturedPetFilter(list);
    }
  }

  /** 升级自动加点（若勾选 5转140 极品人自动跟随转生则按当前转生自动切换目标；目标>0 优先补齐目标，全 0 按比例） */
  private tickAutoStat() {
    if (!this.autoStat || this.host.isBattle()) return;
    const st = this.host.status();
    if (!st) return;
    if (this.autoStatPerfect5) {
      const stage = PERFECT5_TARGETS.find((p) => p.trans === Math.min(5, Math.max(0, st.trans)));
      if (stage && stage.target.some((v, i) => this.statTarget[i] !== v)) {
        this.statTarget = [...stage.target];
        this.saveBotOpts();
      }
    }
    if (st.points <= 0) return;
    const now = Date.now();
    if (now - this.lastStatTickAt < 450) return;

    const cur = [st.vital, st.str, st.tgh, st.dex];
    const hasTarget = this.statTarget.some((t) => t > 0);
    if (hasTarget) {
      let remPts = st.points;
      let added = 0;
      const simCur = [...cur];
      while (added < 3 && remPts > 0) {
        let pick = -1;
        let maxGap = 0;
        for (let k = 0; k < 4; k++) {
          const tgt = this.statTarget[k];
          if (tgt > 0 && simCur[k] < tgt) {
            const gap = tgt - simCur[k];
            if (gap > maxGap) { maxGap = gap; pick = k; }
          }
        }
        if (pick < 0) break; // 所有已设定的目标值均已达成！
        simCur[pick]++;
        remPts--;
        added++;
        this.host.statUp(pick);
      }
      if (added > 0) this.lastStatTickAt = now;
      return;
    }

    const total = this.statRatio[0] + this.statRatio[1] + this.statRatio[2] + this.statRatio[3];
    if (total <= 0) return;
    const seq: number[] = [];
    for (let k = 0; k < 4; k++) for (let c = 0; c < this.statRatio[k]; c++) seq.push(k);
    const batch = Math.min(3, st.points);
    for (let i = 0; i < batch; i++) {
      const statIdx = seq[this.statCursor % seq.length];
      this.statCursor = (this.statCursor + 1) % seq.length;
      this.host.statUp(statIdx);
    }
    this.lastStatTickAt = now;
  }

  /** 满级换宠（支持 1~5 号宠栏各自独立目标等级，0 表示跳过该格） */
  private tryAutoRotatePet() {
    if (this.host.isBattle()) return;
    // 任务脚本在跑时不动：脚本自己管出战的是谁（一键喂满、一条龙打灵石要用玛蕾菲雅以外的战宠，练级才让她出战；这里换宠会把 1 级的玛蕾菲雅推上去）
    if (this.scriptEngine.running) return;
    const list = this.host.pets();
    const cur = list.find((p) => p.state === "battle");
    const targetFor = (slot: number) => this.rotateSlotLvs[slot] ?? this.rotateTargetLv;
    const curTarget = cur ? targetFor(cur.slot) : 0;
    if (!cur || curTarget <= 0 || cur.level < curTarget) return;
    const next = list.find((p) => {
      const tgt = targetFor(p.slot);
      return p.slot !== cur.slot && p.state !== "ride" && p.hp > 0 && tgt > 0 && p.level < tgt;
    });
    if (next) {
      this.host.petState(next.slot, "battle");
      this.pushLog(`🔄 自动换宠：「${cur.freeName || cur.name}」已达 Lv.${cur.level}/${curTarget}，切换 #${next.slot + 1}「${next.freeName || next.name}」(Lv.${next.level}/${targetFor(next.slot)})出战！`, "gold");
    } else if (this.stopWhenAllRotated && this.host.autoEncount()) {
      this.host.setAutoEncount(false);
      playAssaBeep(1046);
      this.pushLog(`🎉 所有设定的宠物均已达到各自目标等级，已自动停止 EO！`, "gold");
    }
  }

  /** 落马后自动重新上马 */
  private tryAutoRemount() {
    if (this.host.isBattle() || this.lastMountSlot < 0) return;
    const list = this.host.pets();
    if (list.some((p) => p.state === "ride")) return;
    const m = list.find((p) => p.slot === this.lastMountSlot && p.rideable && p.hp > 0);
    if (m) {
      this.host.petRide(m.slot);
      this.pushLog(`🐎 自动重新骑乘「${m.freeName || m.name}」`, "good");
    }
  }

  /** 精细抓宠算档筛选（评级 + 初始血/攻/敏 + 自动改名标成长 + 提示音报警） */
  private runCapturedPetFilter(list: PetInfo[]) {
    if (!this.capturedThisFight || this.host.isBattle()) return;
    const newcomers = list.filter((p) => !this.preBattlePetSlots.has(p.slot) && p.state !== "battle" && p.state !== "ride");
    if (!newcomers.length) return;
    this.capturedThisFight = false;
    for (const p of newcomers) {
      if (!p.ext) continue;
      const gi = petGradeIdx(p), gInfo = petGradeInfo(p);
      const name = p.freeName || p.name;
      const failReasons: string[] = [];
      // 评级由服务端算好（ext.grade）：野外抓来不是 1 级的马上就有，照设定筛；1 级的还没有评级，这一项不筛、留着
      if (gi >= 0 && gi < this.minPetGrade) failReasons.push(`评级${gInfo.grade}`);
      if (this.minPetHp > 0 && p.maxHp < this.minPetHp) failReasons.push(`血${p.maxHp}<${this.minPetHp}`);
      if (this.minPetAtk > 0 && p.atk < this.minPetAtk) failReasons.push(`攻${p.atk}<${this.minPetAtk}`);
      if (this.minPetAgi > 0 && p.agi < this.minPetAgi) failReasons.push(`敏${p.agi}<${this.minPetAgi}`);

      if (failReasons.length > 0) {
        this.host.dropPet(p.slot);
        this.pushLog(`🗑️ 自动算档放生：${name}（${failReasons.join("/")}）`, "warn");
      } else {
        if (this.autoRenameGood) {
          if (gi >= 0) this.host.petRename(p.slot, `${gInfo.sum3}_${gInfo.grade}`);
        }
        if (this.beepOnGoodPet) playAssaBeep(988);
        const gTxt = gi >= 0 ? `评级${gInfo.grade}/成长率${gInfo.sum3}` : "1级，还没有评级";
        this.pushLog(`🌟 抓到${name}(${gTxt}/血${p.maxHp})，已保留！`, "gold");
        this.host.log(`🌟 抓到「${name}」(${gTxt})，已保留在第 ${p.slot + 1} 格！`);
        if (this.stopOnGoodPet && this.host.autoEncount()) {
          this.host.setAutoEncount(false);
          this.pushLog(`⏸️ 已按设定抓到极品宠后自动暂停原地遇敌。`, "gold");
        }
      }
    }
  }

  /**
   * 自动丢弃（丢肉、清包）用的：整叠销毁、不落地（服务端 /trash）。手动的「丢弃1个」仍照原版丢到地上。
   * 以前自动丢也是丢到地上：一次只丢一叠里的一个，还要身边有空格，原地遇敌时地面很快占满就丢不出去了。
   */
  private trashItem(slot: number) { this.host.sendChat(`/trash ${slot}`); }

  /**
   * 「肉全吃掉」开关（脚本里叫「丢非血肉」）：战斗一收场就把背包里的肉处理掉，免得塞满背包（任务道具不动）。
   * 用户 2026-11-29 定：不要丢肉——能补血的吃掉补血，能补气的吃掉补气，只有战斗外吃不了的（解除状态的那些）才销毁。
   * 补血的肉一块一块喂给当下血量比例最低的（人物、宠物栏里的宠物），吃下去的量照说明上的数字先记在帐上再挑下一个；
   * 大家都满了、还剩下的肉也销毁（吃下去也是补 0，留着背包照样会满）。
   */
  private dropAllMeat() {
    if (this.host.isBattle()) return;
    const st = this.host.status();
    if (!st) return;
    const who: { target: number; hp: number; max: number }[] = [{ target: 0, hp: st.hp, max: st.maxHp }];
    for (const p of this.host.pets()) if (p.maxHp > 0 && p.hp > 0) who.push({ target: p.slot + 1, hp: p.hp, max: p.maxHp });
    let mp = st.mp;
    const eaten: Record<string, number> = {}, gone: Record<string, number> = {};
    for (const it of this.host.inv()) {
      if (it.slot < 9 || isQuestItem(it) || !isMeat(it)) continue;
      const kind = meatUse(it);
      let left = Math.max(1, it.pile);
      const amt = Math.max(1, healAmount(it));
      for (; left > 0 && kind !== "none"; left--) {
        if (kind === "hp") {
          const t = who.filter((x) => x.hp < x.max).sort((a, b) => a.hp / a.max - b.hp / b.max)[0];
          if (!t) break;
          this.host.useItem(it.slot, t.target);
          t.hp = Math.min(t.max, t.hp + amt);
        } else {
          if (mp >= st.maxMp) break;
          this.host.useItem(it.slot, 0);
          mp = Math.min(st.maxMp, mp + amt);
        }
        eaten[it.name] = (eaten[it.name] ?? 0) + 1;
      }
      if (left > 0) { this.trashItem(it.slot); gone[it.name] = (gone[it.name] ?? 0) + left; }
    }
    const list = (m: Record<string, number>) => Object.entries(m).map(([n, c]) => (c > 1 ? `${n} ×${c}` : n)).join("、");
    if (Object.keys(eaten).length) this.pushLog(`🍖 吃掉：${list(eaten)}`, "muted");
    if (Object.keys(gone).length) this.pushLog(`🍖 清掉（吃不了或都满了）：${list(gone)}`, "muted");
  }

  /** 掉落白名单 / 黑名单自动清包 */
  private runLootCleanup() {
    if (this.host.isBattle()) return;
    const bag = this.host.inv().filter((it) => it.slot >= EQUIP_SLOTS && !isQuestItem(it));
    const keepWords = this.lootKeepWords.split(/[,，、\s]+/).map((s) => s.trim()).filter(Boolean);
    const dropWords = this.lootDropWords.split(/[,，、\s]+/).map((s) => s.trim()).filter(Boolean);
    const aiS = this.ai();
    const shouldDrop = (it: InvItem) => {
      if (isMeat(it)) return !!aiS.meat;
      if (it.memo.includes("耐久力") && it.memo.includes("回复")) return false;
      if (it.memo.includes("气") && it.memo.includes("回复")) return false;
      if (dropWords.length && dropWords.some((kw) => it.name.includes(kw))) return true;
      return !keepWords.some((kw) => it.name.includes(kw));
    };
    let dropped = 0;
    for (const it of bag) {
      if (!shouldDrop(it)) continue;
      this.trashItem(it.slot);
      this.pushLog(`🧹 自动清包丢弃：${it.name}`, "muted");
      dropped++;
      if (dropped >= 5) break;
    }
  }

  private tryAutoExpFruit() {
    if (this.host.isBattle()) return;
    const now = Date.now();
    if (now - this.lastExpFruitAt < 10 * 60 * 1000) return;
    const fruit = this.host.inv().find((it) => it.slot >= EQUIP_SLOTS && it.usable && /智慧之果|智慧果/.test(it.name));
    if (fruit) {
      this.lastExpFruitAt = now;
      this.host.useItem(fruit.slot, 0);
      this.pushLog(`🍎 自动续吃经验果：${fruit.name}`, "gold");
    }
  }

  private tryAutoCustomItem() {
    if (this.host.isBattle()) return;
    const now = Date.now();
    if (now - this.lastCustomUseAt < 5 * 60 * 1000) return;
    const kw = this.autoUseItemName.trim();
    const it = this.host.inv().find((x) => x.slot >= EQUIP_SLOTS && x.usable && x.name.includes(kw));
    if (it) {
      this.lastCustomUseAt = now;
      this.host.useItem(it.slot, 0);
      this.pushLog(`💊 自动使用道具：${it.name}`, "good");
    }
  }

  /** target：传不回来时就地补谁（0 = 自己，宠物格 + 1 = 那只宠物；null = 就地补不了，例如没气、宠物阵亡） */
  private startReturnHealLoop(reason: string, target: number | null = 0) {
    if (this.healLoop || this.host.isBattle()) return;
    const fl = this.host.floor();
    const [rx, ry] = this.host.pos();
    if (fl < 0) return;
    // 原楼层不在快捷传送白名单（迷宫深层等）：回村之后 /qwarp 传不回来，人会停在村里。
    // 这时不回村，改成就地吃肉 / 放精灵补血（不管「战后自动吃肉」「优先精灵回血」开没开）；都没有就停 EO 并在状态行提示
    // 照服务端 qwarpAllowedFloor 白名单判断（不能只看快捷传送清单：清单删掉的练级点、任务脚本会去的楼层服务端照样放行）
    if (fl !== 2000 && !qwarpAllowedFloor(fl)) {
      if (target !== null && this.healInPlace(target)) {
        this.pushLog(`🍖 ${reason}：这一层传不回来，不回村，改为就地补血`, "warn");
        return;
      }
      if (this.host.autoEncount()) this.host.setAutoEncount(false);
      const where = this.host.floorName?.() || "这一层";
      const msg = `自动回村补给：${where}回村后传不回来，${target === null ? "就地也补不了" : "身上也没有肉和补血精灵"}，已停止原地遇敌`;
      this.pushLog(`⚠️ ${msg}`, "bad");
      if (this.host.notice) this.host.notice(msg); else this.host.log(msg);
      return;
    }
    const resumeEo = this.host.autoEncount();
    if (resumeEo) this.host.setAutoEncount(false);
    this.healLoop = { stage: "toVillage", retFloor: fl, retX: rx, retY: ry, resumeEo, startedAt: Date.now() };
    this.pushLog(`🏥 触发自动回村补给（${reason}）：记录 ${fl}(${rx},${ry}) → 返回渔村`, "gold");
    this.host.sendChat("/qwarp 2000 62 58");
  }

  /**
   * 就地补一口（target 0 = 自己，宠物格 + 1 = 宠物）：先放补血精灵（气够才放；治愈只能补自己，宠物要滋润），
   * 没有再吃一块回耐久力的肉（任务道具不吃）；补了回传 true
   */
  private healInPlace(target: number): boolean {
    const st = this.host.status();
    if (!st) return false;
    const h = pickFieldHeal(this.host.inv(), st.mp, target !== 0);
    if (!h) return false;
    if (h.kind === "magic") this.host.useMagic(h.it.slot, target); else this.host.useItem(h.it.slot, target);
    this.lastPostHealAt = Date.now();
    return true;
  }

  private stepHealLoop() {
    const lp = this.healLoop;
    if (!lp) return;
    if (Date.now() - lp.startedAt > 15000) {
      this.pushLog(`⚠️ 自动回村补给超时，已退出补给流程。`, "bad");
      this.healLoop = null;
      return;
    }
    if (this.host.isBattle()) return;
    const fl = this.host.floor();
    if (lp.stage === "toVillage") {
      if (fl === 2000) {
        lp.stage = "healing";
        this.host.sendChat("/ps_nurseheal");
        this.pushLog(`💉 已抵达渔村，正在护士处满血满气满宠恢复...`, "good");
      }
    } else if (lp.stage === "healing") {
      const st = this.host.status();
      if (st && st.maxHp > 0 && st.hp >= st.maxHp * 0.95) {
        lp.stage = "returning";
        if (lp.retFloor !== 2000) {
          this.host.sendChat(`/qwarp ${lp.retFloor} ${lp.retX} ${lp.retY}`);
          this.pushLog(`🚀 恢复完成！正在传回挂机点 ${lp.retFloor}(${lp.retX},${lp.retY})...`, "good");
        } else {
          this.healLoop = null;
        }
      }
    } else if (lp.stage === "returning") {
      if (fl === lp.retFloor) {
        const resume = lp.resumeEo;
        this.healLoop = null;
        if (resume) {
          this.host.setAutoEncount(true);
          this.pushLog(`💎 已回到原挂机点，自动恢复原地遇敌(EO)！`, "gold");
        }
      }
    }
  }

  onChat(_from: string, text: string) {
    this.lastChatText = text;
    if (/获得点券 \+(\d+)/.test(text)) this.pushLog(`🎫 ${text}`, "gold");
  }

  // ---------------- 战斗页用的资料：状态总览同步、本图遇敌表、经验估算、本轮挂机 ----------------

  /** 服务端的 StatusSync（正式讯息，不再解析聊天文字） */
  onStatusSync(m: S2CStatusSync) {
    Object.assign(this.overview, overviewFromSync(m), { loaded: true });
    if (this.overview.era >= 1) this.currentEra = this.overview.era;
    if (!this.collapsed && this.tab === "monitor") this.updateMonitorDom();
  }

  /** 服务端的 EraSync（上线、晋级） */
  onEraSync(era: number) {
    if (era >= 1) this.currentEra = era;
  }

  /** 服务端的 PetDex（/petdex 的回覆：宠物百科的名册） */
  onPetDex(m: S2CPetDex) {
    if (m.era >= 1) this.currentEra = m.era;
    const rows: PetDexRow[] = [];
    for (const line of m.rows) { const r = parsePetDexRow(line); if (r) rows.push(r); }
    this.petDex = { era: m.era, got: m.got, pct: m.pct, rows };
    if (!this.collapsed && this.tab === "calc" && this.calcSubTab === "radar") this.render();
  }

  /** 战斗页开着时：状态总览每分钟静默同步一次 */
  private autoQueryMonitorData() {
    if (this.host.isBattle() || this.inBattle) return;
    if (Date.now() - this.overview.at > 60000) {
      this.overview.at = Date.now();
      this.host.sendChat("/ps_overview");
    }
  }

  /** 把「危险时停止遇敌」开关告诉服务端（/eo safe 0|1）：原地遇敌开着、而且和上次送的不一样才送；遇敌关掉后下次开再送一遍 */
  private eoSafeSent: boolean | null = null;
  private syncEoSafe() {
    if (!this.host.autoEncount()) { this.eoSafeSent = null; return; }
    if (this.eoSafeSent === this.safeStopEo) return;
    this.eoSafeSent = this.safeStopEo;
    this.host.sendChat(`/eo safe ${this.safeStopEo ? 1 : 0}`);
  }

  private tickEoRound() {
    this.syncEoSafe();
    const now = Date.now();
    if (this.host.autoEncount()) {
      if (!this.eoSince || (this.eoOffAt && now - this.eoOffAt > 60000)) this.eoSince = now;
      this.eoOffAt = 0;
    } else if (this.eoSince && !this.eoOffAt) {
      this.eoOffAt = now;
    } else if (this.eoOffAt && now - this.eoOffAt > 60000) {
      this.eoSince = 0; this.eoOffAt = 0;
    }
  }

  private tryPostBattleHeal(immediate = true): boolean {
    if (this.host.isBattle() || this.healLoop) return false;
    const now = Date.now();
    if (!immediate && now - this.lastPostHealAt < 450) return false;
    const st = this.host.status();
    if (!st || st.maxHp <= 0) return false;
    const inv = this.host.inv();
    const ratio = (st.hp / st.maxHp) * 100;
    let mpLeft = st.mp;
    let acted = false;
    const usedItems = new Set<number>();
    // 补一口（target 0 = 自己，宠物格 + 1 = 宠物）：照「战后优先精灵回血」「战后自动吃肉」两个开关挑精灵或肉（共用 pickFieldHeal：治愈只能补自己，滋润才能补宠物）
    const heal = (target: number): boolean => {
      const h = pickFieldHeal(inv, mpLeft, target !== 0, { magic: this.postMagicHeal, item: this.postHeal, skip: usedItems });
      if (!h) return false;
      if (h.kind === "magic") { this.host.useMagic(h.it.slot, target); mpLeft -= h.it.magicMp; }
      else { this.host.useItem(h.it.slot, target); usedItems.add(h.it.slot); }
      acted = true;
      return true;
    };

    // 1. 人物补血（按「平时」设定的战后人物回血线触发，支持优先放滋润/治愈精灵省肉）
    if (this.postHpPct > 0 && ratio < this.postHpPct) {
      if (heal(0)) { /* 补了 */ }
      else if (this.autoReturnHeal && ratio < Math.min(this.postHpPct, 48)) {
        this.startReturnHealLoop("人物血量过低且无补给");
        return;
      } else if (this.safeStopEo && ratio < 40 && this.host.autoEncount()) {
        this.host.setAutoEncount(false);
        return;
      }
    }
    // 1.5 人物补气（按「平时」设定的战后人物回气线触发）
    const mpPct = st.maxMp > 0 ? (st.mp / st.maxMp) * 100 : 100;
    if (st.maxMp > 0 && this.postMpPct > 0 && mpPct < this.postMpPct) {
      const mpItem = this.postHeal ? inv.find(isMpItem) : undefined;
      if (mpItem) {
        this.host.useItem(mpItem.slot, 0);
        acted = true;
      } else if (this.autoReturnHeal && st.mp < 15) {
        this.startReturnHealLoop("气力不足且无气药", null);
        return;
      }
    }
    // 2. 出战宠 & 骑宠补血、防掉忠、阵亡自动换备用宠
    const allPets = this.host.pets();
    const battlePet = allPets.find((p) => p.state === "battle");
    const ridePet = allPets.find((p) => p.state === "ride");
    if (battlePet) {
      if (this.minLoyalty > 0 && battlePet.loyalty < this.minLoyalty && this.host.autoEncount()) {
        this.host.setAutoEncount(false);
        playAssaBeep(520);
        return;
      }
      // 出战宠倒下了（petIsDown：服务端战后把它的血写成 1，以前这里只认血 0，所以这一段从来不成立——换宠、回村、停遇敌都不会发生）。
      // 顺序：开了「战宠阵亡换宠」就换一只；否则先试着补它（它已经站起来了、只是血是 1）；补不了才回村补给或停掉原地遇敌，免得它一场场倒下去
      const down = this.petIsDown(battlePet);
      if (down && this.autoSwapPet) {
        const backup = pickBackupPet(allPets, battlePet);
        if (backup) {
          this.petFell = -1;
          this.host.petState(backup.slot, "battle");
          this.lastPostHealAt = now;
          return acted;
        }
      }
      const petLow = battlePet.maxHp > 0 && (battlePet.hp / battlePet.maxHp) * 100 < this.postPetHpPct;
      if (battlePet.hp > 0 && this.postPetHpPct > 0 && petLow && heal(battlePet.slot + 1)) { /* 补了 */ }
      else if (down) {
        if (this.autoReturnHeal) {
          this.startReturnHealLoop(`出战宠「${battlePet.freeName || battlePet.name}」阵亡`, null);
          return acted;
        }
        if (this.safeStopEo && this.host.autoEncount()) this.host.setAutoEncount(false);
      } else if (this.postPetHpPct > 0 && petLow && this.autoReturnHeal && (battlePet.hp / battlePet.maxHp) * 100 < 35) {
        this.startReturnHealLoop(`战宠血量过低且无补给`, battlePet.slot + 1);
        return acted;
      }
    }
    if (ridePet && ridePet.hp > 0 && ridePet.maxHp > 0 && this.postPetHpPct > 0 && (ridePet.hp / ridePet.maxHp) * 100 < this.postPetHpPct) {
      heal(ridePet.slot + 1);
    }
    if (acted) this.lastPostHealAt = now;
    return acted;
  }

  /**
   * 战后补给连补：一回合放一次精灵／吃一块肉，480ms 后再看，补到设定的血线（或没东西补）为止，最多 15 轮。
   * 画面战斗：服务端在客户端回报 /eo_resume 之前不开下一场，所以补完才回报（resume）。
   * 快速战斗＋原地遇敌：要补的时候先 /eo_hold 停住遇敌，补完 /eo_resume，免得只补一口就又被拉进战斗。
   * 连补期间（healChainActive）0.5 秒定时的补血不动、脚本的 heal 也先等；脚本正在 heal 就交给脚本补，这里不吃，免得连吃两块。
   */
  private healChainId = 0;
  private healChainActive = false;
  private runHealChain(resume?: () => void) {
    const need = this.postHeal || this.postMagicHeal || this.autoReturnHeal || this.safeStopEo || this.autoSwapPet || this.minLoyalty > 0;
    if (!need) { resume?.(); return; }
    const tok = this.battleToken;
    let rounds = 0, held = false;
    const id = ++this.healChainId;
    this.healChainActive = true;
    const end = () => {
      if (this.healChainId === id) this.healChainActive = false; // 新的一轮连补已经开始就留给它关
      if (held) this.host.sendChat("/eo_resume");
      resume?.();
    };
    const step = () => {
      if (this.battleToken !== tok || this.host.isBattle() || this.scriptEngine.healing) { end(); return; }
      const acted = this.tryPostBattleHeal(true);
      if (acted && !held && !resume && this.host.autoEncount()) {
        this.host.sendChat("/eo_hold");
        held = true;
      }
      if (acted && ++rounds < 15) bgSetTimeout(step, 480);
      else end();
    };
    step();
  }

  // ---------------- 批量料理 / 装备合成自动化引擎 ----------------

  private startBatchCraft() {
    if (this.craftRunning) return;
    const names = this.craftMats.map((x) => x.trim()).filter(Boolean);
    if (names.length < 2) {
      this.pushLog("⚠️ 料理/合成至少需填写 2 种背包材料名！", "bad");
      return;
    }
    this.craftDone = 0;
    this.craftRunning = true;
    this.pushLog(`🍳 开始批量料理/合成（材料：${names.join(" + ")}，目标 ${this.craftTarget || "直到耗尽"} 次）`, "gold");
    if (this.craftTimer !== null) bgClearTimer(this.craftTimer);
    this.craftTimer = bgSetInterval(() => this.stepBatchCraft(), 900);
    this.render();
  }

  private stopBatchCraft(reason = "已停止") {
    this.craftRunning = false;
    if (this.craftTimer !== null) { bgClearTimer(this.craftTimer); this.craftTimer = null; }
    this.pushLog(`🍳 批量料理/合成${reason}（已完成 ${this.craftDone} 次）`, "muted");
    if (!this.collapsed && this.tab === "daily") this.render();
  }

  private stepBatchCraft() {
    if (!this.craftRunning || this.host.isBattle()) return;
    if (this.craftTarget > 0 && this.craftDone >= this.craftTarget) {
      playAssaBeep(880);
      this.stopBatchCraft("达成目标数量");
      return;
    }
    const pet = this.host.pets().find((p) => p.slot === this.craftPetSlot);
    const sk = pet?.skills.find((s) => s.func === "PETSKILL_Merge" || s.func === "PETSKILL_Alchemist");
    if (!pet || !sk) {
      this.stopBatchCraft("（所选宠物无料理/加工技能）");
      return;
    }
    const bag = this.host.inv().filter((it) => it.slot >= EQUIP_SLOTS);
    if (bag.length >= BAG_CAP) {
      this.stopBatchCraft("（道具栏已满，至少需留 1 空格）");
      return;
    }
    const used = new Set<number>();
    const picked: number[] = [];
    for (const kw of this.craftMats.map((x) => x.trim()).filter(Boolean)) {
      const it = bag.find((x) => !used.has(x.slot) && x.name.includes(kw));
      if (!it) {
        this.stopBatchCraft(`（材料「${kw}」已耗尽）`);
        return;
      }
      used.add(it.slot);
      picked.push(it.slot);
    }
    this.host.petSkillUse(pet.slot, sk.slot, picked.join("|"));
    this.craftDone++;
    const el = document.getElementById("assa-craft-stat");
    if (el) el.textContent = `状态：运行中（已完成 ${this.craftDone}${this.craftTarget > 0 ? "/" + this.craftTarget : ""} 次）`;
  }

  private ai(): AiSettings { return loadAi(this.host.charName() || "default"); }
  private saveAi(s: AiSettings) { saveAi(this.host.charName() || "default", s); }

  render() {
    this.root.querySelectorAll<HTMLButtonElement>(".assa-tabs button").forEach((b) => {
      b.classList.toggle("active", b.dataset.tab === this.tab);
    });
    this.body.innerHTML = "";
    if (this.tab === "monitor") this.renderMonitor();
    else if (this.tab === "combat") this.renderCombatSettings();
    else if (this.tab === "daily") this.renderDailyAndCraft();
    else if (this.tab === "script") this.renderScript();
    else if (this.tab === "map") this.renderMap();
    else this.renderCalc();
  }

  // ---------------- 地图页：这一层的完整地图（没去过的地方也显示，参考用，写脚本时看坐标） ----------------
  // 与游戏画面同一个方向（格子 x 往右下、y 往左下）：可走的地、传送点、NPC、其他玩家、自己。
  // 只是看，不会自己走过去；点一下把「walkpos x,y」复制起来，写脚本时贴上。
  // 整层的地形先画进一张底图（资料一变才重画），每 0.5 秒只在上面叠人物，大地图也不卡。
  private mapCanvas: HTMLCanvasElement | null = null;
  private mapInfo: HTMLDivElement | null = null;
  private mapHover = "";
  private mapView = { s: 1, ox: 0, oy: 0, floor: -1 };
  private mapBase: { key: string; at: number; cv: HTMLCanvasElement | null } = { key: "", at: 0, cv: null };
  /** 整层资料补要的进度：还缺资料的块、已经要过几轮 */
  private mapLoad = { floor: -1, queue: [] as [number, number, number, number][], rounds: 0, total: 0, rescanAt: 0 };

  private renderMap() {
    const box = document.createElement("div");
    box.className = "assa-box";
    box.innerHTML = `<div class="assa-box-title">地图</div>`;
    const title = document.createElement("div");
    title.style.cssText = "font-size:12px;margin:2px 0 4px;color:#ffd84a";
    title.id = "assa-map-title";
    box.appendChild(title);
    const cv = document.createElement("canvas");
    cv.width = 420; cv.height = 340;
    cv.style.cssText = "width:100%;background:#0b0f14;border:1px solid #3a3a3a;border-radius:4px;cursor:crosshair;display:block";
    box.appendChild(cv);
    const info = document.createElement("div");
    info.style.cssText = "font-size:12px;min-height:34px;margin-top:4px;line-height:17px";
    box.appendChild(info);
    this.body.appendChild(box);
    this.mapCanvas = cv;
    this.mapInfo = info;
    this.mapBase = { key: "", at: 0, cv: null };
    this.mapLoad.rounds = 0; // 打开地图页：这一层缺的资料重新点一次名
    const toGrid = (ev: MouseEvent): [number, number] | null => {
      const r = cv.getBoundingClientRect();
      const px = (ev.clientX - r.left) * (cv.width / r.width), py = (ev.clientY - r.top) * (cv.height / r.height);
      const { s, ox, oy } = this.mapView;
      const a = (px - ox) / s, b = (py - oy) / (s * 0.75); // a = x + y、b = y − x
      return [Math.round((a - b) / 2), Math.round((a + b) / 2)];
    };
    const describe = (g: [number, number] | null) => {
      const m = this.host.floorMap?.();
      if (!g || !m || g[0] < 0 || g[1] < 0 || g[0] >= m.w || g[1] >= m.h) return "";
      const k = g[1] * m.w + g[0];
      const what = !m.walk[k] ? "资料读取中" : m.walk[k] === 3 ? "传送点" : m.walk[k] === 2 ? "可走" : "不能走";
      const near = m.marks.filter((o) => Math.max(Math.abs(o.x - g[0]), Math.abs(o.y - g[1])) <= 1).map((o) => o.name).filter(Boolean);
      return `坐标 <b>${g[0]},${g[1]}</b>　${what}${near.length ? `　<span style="color:#ffd84a">${escHtml(near.join("、"))}</span>` : ""}`;
    };
    let lastHoverCell = "";
    cv.onmousemove = (ev) => {
      const g = toGrid(ev);
      const cell = g ? `${g[0]},${g[1]}` : "";
      if (cell === lastHoverCell) return; // 同一格内移动鼠标不重复全量重绘 420×340 画布
      lastHoverCell = cell;
      this.mapHover = describe(g);
      this.drawMap();
    };
    cv.onmouseleave = () => { lastHoverCell = ""; this.mapHover = ""; this.drawMap(); };
    cv.onclick = (ev) => {
      const g = toGrid(ev);
      const m = this.host.floorMap?.();
      if (!g || !m || g[0] < 0 || g[1] < 0 || g[0] >= m.w || g[1] >= m.h) return;
      const text = `walkpos ${g[0]},${g[1]}`;
      try { void navigator.clipboard?.writeText(text); } catch { /* 复制不了就只显示 */ }
      this.mapHover = `${describe(g)}<br><span style="color:#7ee787">已复制「${text}」</span>`;
      this.drawMap();
    };
    this.tickMap();
  }

  /** 把这一层还缺资料的块（64×64）排进队列；每次画图时放出几个（别一次几百个请求） */
  private pumpMapLoad(m: AssaFloorMap) {
    const L = this.mapLoad;
    const now = Date.now();
    if (L.floor !== m.floor) { L.floor = m.floor; L.queue = []; L.rounds = 0; L.total = 0; L.rescanAt = 0; }
    const scan = () => {
      const q: [number, number, number, number][] = [];
      for (let by = 0; by < m.h; by += 64) {
        for (let bx = 0; bx < m.w; bx += 64) {
          const ex = Math.min(m.w, bx + 64), ey = Math.min(m.h, by + 64);
          let miss = false;
          for (let y = by; y < ey && !miss; y++) for (let x = bx; x < ex; x++) if (!m.walk[y * m.w + x]) { miss = true; break; }
          if (miss) q.push([bx, by, ex, ey]);
        }
      }
      return q;
    };
    if (L.rounds === 0) { L.queue = scan(); L.total = L.queue.length; L.rounds = 1; L.rescanAt = 0; }
    for (let i = 0; i < 12 && L.queue.length; i++) {
      const [x1, y1, x2, y2] = L.queue.shift()!;
      this.host.mapReq?.(m.floor, x1, y1, x2, y2);
    }
    // 队列放完 3 秒后再点一次名：还缺的（请求丢了）补要，最多 3 轮
    if (!L.queue.length && L.rounds < 4) {
      if (!L.rescanAt) L.rescanAt = now + 3000;
      else if (now >= L.rescanAt) {
        const q = scan();
        L.rescanAt = 0;
        if (q.length) { L.queue = q; L.total += q.length; L.rounds++; } else L.rounds = 9;
      }
    }
  }

  /** 每 0.5 秒一次（鼠标移动不算）：整层资料补要一点、再重画 */
  private tickMap() {
    const m = this.host.floorMap?.();
    if (m) this.pumpMapLoad(m);
    this.drawMap();
  }

  private drawMap() {
    const cv = this.mapCanvas, info = this.mapInfo;
    if (!cv || !info || !cv.isConnected) return;
    const ctx = cv.getContext("2d");
    if (!ctx) return;
    const m = this.host.floorMap?.();
    ctx.fillStyle = "#0b0f14";
    ctx.fillRect(0, 0, cv.width, cv.height);
    const title = document.getElementById("assa-map-title");
    if (!m) { if (title) title.textContent = "不在地图上"; info.innerHTML = ""; return; }
    const loading = this.mapLoad.queue.length;
    if (title) title.textContent = `${m.name}（${m.floor}）　${m.w}×${m.h}${m.self ? `　自己 ${m.self[0]},${m.self[1]}` : ""}${loading ? `　读取中 ${Math.max(0, Math.round((1 - loading / Math.max(1, this.mapLoad.total)) * 100))}%` : ""}`;
    // 整层放进画布；画面方向 a = x + y 往右、b = y − x 往下（同游戏画面）
    const aMin = -2, aMax = m.w + m.h + 2, bMin = -m.w - 2, bMax = m.h + 2;
    const s = Math.min(cv.width / (aMax - aMin), cv.height / ((bMax - bMin) * 0.75), 14);
    const ox = (cv.width - (aMax - aMin) * s) / 2 - aMin * s, oy = (cv.height - (bMax - bMin) * 0.75 * s) / 2 - bMin * 0.75 * s;
    this.mapView = { s, ox, oy, floor: m.floor };
    const at = (x: number, y: number): [number, number] => [ox + (x + y) * s, oy + (y - x) * 0.75 * s];
    // 地形底图：资料或颜色变了才重画（资料还在陆续到的时候最多每秒一次）。每格用原版自动地图的地形色（有物件的格子用物件的颜色），不能走的暗一点
    const key = `${m.floor}|${m.version}|${this.host.tileColorVersion?.() ?? 0}|${m.w}x${m.h}`;
    const now = Date.now();
    if (this.mapBase.key !== key && (!this.mapBase.cv || now - this.mapBase.at > 900)) {
      this.mapBase = { key, at: now, cv: this.paintMapBase(m, cv.width, cv.height, s, ox, oy) };
    }
    if (this.mapBase.cv) ctx.drawImage(this.mapBase.cv, 0, 0);
    const r = Math.max(2, Math.min(5, s * 0.7));
    for (const o of m.marks) {
      const [px, py] = at(o.x, o.y);
      ctx.fillStyle = o.kind === "npc" ? "#ffd84a" : "#ffffff";
      ctx.beginPath(); ctx.arc(px, py, r, 0, Math.PI * 2); ctx.fill();
    }
    if (m.self) {
      const [px, py] = at(m.self[0], m.self[1]);
      ctx.fillStyle = "#ff4d4d";
      ctx.beginPath(); ctx.arc(px, py, r + 1.5, 0, Math.PI * 2); ctx.fill();
    }
    info.innerHTML = this.mapHover;
  }

  /** 整层地形画成一张底图：每格一块 bw×bh 像素（大地图一格不到一个像素，就几格叠在一块）；传送点是青色 */
  private paintMapBase(m: AssaFloorMap, cw: number, ch: number, s: number, ox: number, oy: number): HTMLCanvasElement {
    const cv = document.createElement("canvas");
    cv.width = cw; cv.height = ch;
    const g = cv.getContext("2d")!;
    const img = g.createImageData(cw, ch);
    const px = img.data;
    const bw = Math.max(1, Math.round(s * 2)), bh = Math.max(1, Math.round(s * 1.5));
    const tc = this.host.tileColor;
    const cache = new Map<number, [number, number, number] | null>();
    const colorOf = (n: number) => {
      if (n <= 0) return null;
      let c = cache.get(n);
      if (c === undefined) { c = tc?.(n) ?? null; cache.set(n, c); }
      return c;
    };
    for (let y = 0; y < m.h; y++) {
      for (let x = 0; x < m.w; x++) {
        const k = y * m.w + x, wk = m.walk[k];
        if (!wk) continue;
        let r0: number, g0: number, b0: number;
        if (wk === 3) { r0 = 56; g0 = 242; b0 = 255; }
        else {
          const o = m.objs[k];
          const c = (o > 99 ? colorOf(o) : null) ?? colorOf(m.tiles[k]);
          const walkable = wk === 2;
          [r0, g0, b0] = c ?? (walkable ? [176, 156, 112] : [70, 62, 50]);
          if (!walkable) { r0 *= 0.55; g0 *= 0.55; b0 *= 0.55; }
        }
        const cx = Math.round(ox + (x + y) * s - bw / 2), cy = Math.round(oy + (y - x) * 0.75 * s - bh / 2);
        for (let yy = Math.max(0, cy); yy < Math.min(ch, cy + bh); yy++) {
          for (let xx = Math.max(0, cx); xx < Math.min(cw, cx + bw); xx++) {
            const i = (yy * cw + xx) * 4;
            px[i] = r0; px[i + 1] = g0; px[i + 2] = b0; px[i + 3] = 255;
          }
        }
      }
    }
    g.putImageData(img, 0, 0);
    return cv;
  }

  // ---------------- Tab 1: ASSA 战斗信息监控（3 大开关 + 固定10行无滚动双栏战况 + 人物/战宠/骑宠状态卡） ----------------

  private renderMonitor() {
    const wrap = document.createElement("div");
    wrap.className = "assa-section";

    const pillBar = document.createElement("div");
    pillBar.className = "assa-pill-bar";
    const mkPill = (id: string, title: string, sub: string, active: boolean, onToggle: () => void) => {
      const b = document.createElement("button");
      b.id = id;
      b.type = "button";
      b.className = `assa-pill ${active ? "on" : ""}`;
      b.innerHTML = `<span class="pt">${title}</span><span class="ps">${sub}</span>`;
      b.onclick = () => { onToggle(); this.updateMonitorDom(); };
      pillBar.appendChild(b);
    };
    mkPill("assa-cb-auto", "⚔️ 画面自动战斗", "保留战斗画面自动出招", this.host.autoBattle(), () => this.host.setAutoBattle(!this.host.autoBattle()));
    mkPill("assa-cb-quick", "⚡ 快速战斗", "跳过演出留回合间隔", this.host.quickBattle(), () => this.host.setQuickBattle(!this.host.quickBattle()));
    mkPill("assa-cb-eo", "💎 原地遇敌", "原地恶魔宝石自动刷怪", this.host.autoEncount(), () => {
      const next = !this.host.autoEncount();
      this.host.setAutoEncount(next);
    });
    wrap.appendChild(pillBar);

    const battleBox = document.createElement("div");
    battleBox.id = "assa-mon-battle"; battleBox.className = "assa-box";
    const cardBox = document.createElement("div");
    cardBox.id = "assa-mon-card"; cardBox.className = "assa-box";
    cardBox.onclick = (ev) => this.onCardPetClick(ev);
    // 道具栏：内容只在变了才重画（bagHtml），点选与「丢弃」用事件委派，0.5 秒刷新也按得到
    const bagBox = document.createElement("div");
    bagBox.id = "assa-mon-bag"; bagBox.className = "assa-box";
    this.bagHtml = ""; this.cardHtml = ""; this.battleHtml = "";
    bagBox.onclick = (ev) => this.onBagClick(ev);
    wrap.append(battleBox, cardBox, bagBox);
    this.body.appendChild(wrap);
    if (Date.now() - this.overview.at > 10000) this.overview.at = 0; // 打开战斗页就同步一次状态总览（10 秒内重画不重复要）
    this.updateMonitorDom();
    this.autoQueryMonitorData();
  }

  private barHtml(label: string, cur: number, max: number, color: string): string {
    const pct = max > 0 ? Math.max(0, Math.min(100, Math.round((cur / max) * 100))) : 0;
    return `<div class="assa-bar-row"><span>${escHtml(label)}</span><span>${cur}/${max}</span></div>
      <div class="assa-bar"><div style="width:${pct}%;background:${color}"></div></div>`;
  }

  private updateMonitorDom() {
    const battleBox = document.getElementById("assa-mon-battle");
    const cardBox = document.getElementById("assa-mon-card");
    const bagBox = document.getElementById("assa-mon-bag");
    if (!battleBox || !cardBox || !bagBox) return;

    const syncPill = (id: string, val: boolean) => {
      const el = document.getElementById(id);
      if (el) el.classList.toggle("on", val);
    };
    syncPill("assa-cb-auto", this.host.autoBattle());
    syncPill("assa-cb-quick", this.host.quickBattle());
    syncPill("assa-cb-eo", this.host.autoEncount());

    this.resolvePetPending();
    const st = this.host.status();
    const allPets = this.host.pets();
    const myPet = allPets.find((p) => p.state === "battle");
    const ridePet = allPets.find((p) => p.state === "ride");
    const stateBadge = this.inBattle
      ? `<span class="badge active">${this.isQuick ? "⚡快战" : "⚔️战斗"} R${this.turn + 1}</span>`
      : this.host.autoEncount()
        ? `<span class="badge eo">💎 原地遇敌</span>`
        : `<span class="badge">🕊️ 待机 (${escHtml(this.host.floorName?.() || "—")} ${this.host.pos().join(",")})</span>`;

    // 经典 ASSA 固定 10 行双栏战况（高度绝对固定、零滚动条）：
    // 左栏：敌方严格按前排右上→左下、后排右上→左下排满 10 格；右栏：我方 5 人(同行附骑血) + 5 战宠排满 10 格
    const enemyOrder = [19, 17, 15, 16, 18, 14, 12, 10, 11, 13];
    const allyOrder = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9];
    const rankOf = (slot: number, order: number[]) => {
      const idx = order.indexOf(slot);
      return idx >= 0 ? idx : 99;
    };
    const enemies = [...this.fighters.values()]
      .filter((f) => (f.slot < 10) !== (this.mySlot < 10))
      .sort((a, b) => rankOf(a.slot, enemyOrder) - rankOf(b.slot, enemyOrder));
    const allies = [...this.fighters.values()]
      .filter((f) => (f.slot < 10) === (this.mySlot < 10))
      .sort((a, b) => rankOf(a.slot % 10, allyOrder) - rankOf(b.slot % 10, allyOrder));

    // 每行：名字（放不下就省略号）＋等级＋血量；等级一律显示（1 级宠标黄）
    const compactRow = (dot: string, name: string, lv: number, hpHtml: string, cls = ""): string =>
      `<div class="assa-btl-row ${cls}"><span class="assa-dot">${dot}</span><span class="assa-bname" title="${escHtml(name)} Lv${lv}">${escHtml(name)}</span><span class="assa-blv${lv === 1 ? " one" : ""}">${lv > 0 ? lv : ""}</span><span class="assa-bhp">${hpHtml}</span></div>`;
    const emptyRow = (hint = ""): string =>
      `<div class="assa-btl-row empty"><span class="assa-dot">·</span><span class="assa-bname">${escHtml(hint)}</span><span class="assa-bhp"></span></div>`;

    const leftArr: string[] = [];
    if (this.inBattle && enemies.length) {
      for (const e of enemies.slice(0, 10)) {
        const acting = this.activeActorSlot === e.slot;
        const dead = e.dead || e.captured;
        const dot = acting ? "★" : "•";
        const tag = e.captured ? "捕" : `${e.hp}/${e.maxHp}`;
        leftArr.push(compactRow(dot, e.name, e.level, escHtml(tag), `${acting ? "acting" : ""} ${dead ? "dead" : ""} enemy`));
      }
    } else {
      leftArr.push(emptyRow("未在战斗中"));
    }
    while (leftArr.length < 10) leftArr.push(emptyRow());

    const rightArr: string[] = [];
    if (this.inBattle && allies.length) {
      for (const a of allies.slice(0, 10)) {
        const acting = this.activeActorSlot === a.slot;
        const isPetSlot = (a.slot % 10) >= 5;
        const dot = acting ? "★" : "•";
        const label = isPetSlot ? `🐾${a.name}` : a.name;
        const ridePart = !isPetSlot && a.rideMaxHp > 0 ? ` <span class="assa-ride-inline">骑${a.rideHp}</span>` : "";
        const valHtml = isPetSlot
          ? escHtml(`${a.hp}/${a.maxHp}`)
          : `${escHtml(`${a.hp} 气${a.mp}`)}${ridePart}`;
        rightArr.push(compactRow(dot, label, a.level, valHtml, `${acting ? "acting" : ""} ${a.dead ? "dead" : ""} ally`));
      }
    } else {
      if (st) {
        const rPart = ridePet ? ` <span class="assa-ride-inline">骑${ridePet.hp}</span>` : "";
        // 和战斗中同一种写法（血、气、骑宠血）：不写血量上限，上限在下面的状态卡里；写上去这一行放不下，名字会被挤没、数字挤成一团
        rightArr.push(compactRow("•", st.name, st.level, `${escHtml(`${st.hp} 气${st.mp}`)}${rPart}`, "ally"));
      }
      if (myPet) {
        rightArr.push(compactRow("•", `🐾${myPet.freeName || myPet.name}`, myPet.level, escHtml(`${myPet.hp}/${myPet.maxHp}`), "ally"));
      }
    }
    while (rightArr.length < 10) rightArr.push(emptyRow());

    const eAlive = enemies.filter((e) => !e.dead && !e.captured).length;
    const aAlive = allies.filter((a) => !a.dead).length;
    const battleHtml = `
      <div class="assa-box-title" style="display:flex;justify-content:space-between;align-items:center">
        <span>⚔️ 实时战况</span>${stateBadge}
      </div>
      <div class="assa-btl-cols">
        <div class="assa-btl-col">
          <div class="assa-col-hdr">👹 敌方${this.inBattle ? ` (${eAlive}/${enemies.length})` : ""}<span class="assa-col-lv">等级</span></div>
          ${leftArr.join("")}
        </div>
        <div class="assa-btl-col">
          <div class="assa-col-hdr">🛡️ 我方${this.inBattle ? ` (${aAlive}/${allies.length})` : ""}<span class="assa-col-lv">等级</span></div>
          ${rightArr.join("")}
        </div>
      </div>
    `;
    if (battleHtml !== this.battleHtml) { // 0.5 秒一次：内容没变就不重画（同状态卡、道具栏）
      this.battleHtml = battleHtml;
      battleBox.innerHTML = battleHtml;
    }

    // 状态卡：人物两行（名字等级血气、最右边版本 / 石币、声望、精华、点券、经验倍数；版本正好在经验上面，用户 2026-11-30 定），宠物栏 5 格每格一行（空格显示「—」）；
    // 战宠最前面写 [战]、骑宠写 [骑]，其余写格号；人物与宠物都不放图示、头像
    const inBattleNow = this.host.isBattle(); // 战斗中不能换出战 / 骑乘，但按钮外观不随战斗变（点了不生效）
    const petRow = (slot: number): string => {
      const p = allPets.find((x) => x.slot === slot);
      if (!p) return `<div class="assa-sc-pet empty"><span class="tg">#${slot + 1}</span><span class="nm">—</span><span class="lv"></span><span class="hp"></span><span class="gr"></span><span class="tr"></span><span></span><span></span></div>`;
      const g = petGradeInfo(p);
      const tag = p === ridePet ? "[骑]" : p === myPet ? "[战]" : `#${slot + 1}`;
      const pName = p.freeName || p.name;
      return `<div class="assa-sc-pet"><span class="tg${p === ridePet || p === myPet ? " on" : ""}">${tag}</span>`
        + `<span class="nm" title="${escHtml(pName)}">${escHtml(pName)}</span>`
        + `<span class="lv">Lv.${p.level}</span><span class="hp">血${p.hp}/${p.maxHp}</span>`
        + `<span class="gr" style="color:${g.color}" title="成长 ${g.sum3}">${g.sum3}</span>`
        + `<span class="tr${p.trans > 0 ? " on" : ""}" title="转生次数">${p.trans}转</span>`
        // 「战」「骑」按钮的亮暗不跟战斗状态走（战斗中点了本来就不生效，onCardPetClick 里挡掉）；
        // 战宠阵亡才变暗的判断只在非战斗时做，免得战斗中一倒下按钮就闪一下
        + `<button class="assa-sc-btn${p === myPet ? " on" : ""}" data-act="pet-battle" data-slot="${p.slot}" title="出战 / 休息"${inBattleNow || p === myPet || p.hp > 0 ? "" : " disabled"}>战</button>`
        + `<button class="assa-sc-btn${p === ridePet ? " on" : ""}" data-act="pet-ride" data-slot="${p.slot}" title="骑乘 / 下骑"${p === ridePet || p.rideInfo === "ok" ? "" : " disabled"}>骑</button></div>`;
    };
    const petCardsHtml = [0, 1, 2, 3, 4].map(petRow);

    const ov = this.overview;
    const gold = this.host.gold();
    const goldTxt = fmtWan(gold); // 只写现有石币，不写携带上限
    const x = (v: number) => (Number.isInteger(v) ? String(v) : v.toFixed(1));
    // 经验一栏 = 当前经验倍数：服务端算好的（规则倍率 × 智慧果等生效中的加成），吃果、效果结束时服务端会立刻重送
    // 写成「100x」，不带「倍」字（用户 2026-11-30 定）
    const expTxt = ov.loaded ? `${x(ov.effExp)}x` : "—";
    const ver = cardVer(ov.loaded && ov.era > 0 ? ov.era : this.currentEra);
    const cardHtml = `
      <div class="assa-box-title">状态卡</div>
      <div class="assa-sc-block assa-sc-grid">
        <span class="assa-sc-name"><b>${escHtml(st?.name ?? "未登录")}</b> <small>Lv.${st?.level ?? 0}${st && st.trans > 0 ? ` · ${st.trans}转` : ""}${st ? ` · 血${st.hp}/${st.maxHp} 气${st.mp}/${st.maxMp}` : ""}</small></span>
        <span class="assa-sc-cell">版本 <b style="color:#ffd84a">${ver}</b></span>
        <span class="assa-sc-cell">石币 <b>${goldTxt}</b></span>
        <span class="assa-sc-cell">声望 <b>${st?.fame ?? 0}</b></span>
        <span class="assa-sc-cell">精华 <b style="color:#79c0ff">${st?.essence ?? 0}</b></span>
        <span class="assa-sc-cell">点券 <b style="color:#ffd84a">${st?.vouchers ?? 0}</b></span>
        <span class="assa-sc-cell">经验 <b>${expTxt}</b></span>
      </div>
      <div class="assa-sc-pets">${petCardsHtml.join("")}</div>
    `;
    // 内容没变就不重画：0.5 秒一次的刷新若把按钮换成新节点，按着鼠标的人在按下与放开之间碰上重画，这一下点击就丢了
    if (cardHtml !== this.cardHtml) {
      this.cardHtml = cardHtml;
      cardBox.innerHTML = cardHtml;
    }

    // 道具栏：背包里的道具（名称、数量），点一件再按「丢弃」
    const bag = this.host.inv().filter((it) => it.slot >= EQUIP_SLOTS).sort((a, b) => a.slot - b.slot);
    if (!bag.some((it) => it.slot === this.bagSel)) this.bagSel = -1;
    const sel = bag.find((it) => it.slot === this.bagSel);
    // 背包 15 格全部画出来（空格占位），按格号排：3 列 5 行
    const cells = Array.from({ length: BAG_CAP }, (_, i) => {
      const it = bag.find((b) => b.slot === EQUIP_SLOTS + i);
      if (!it) return `<div class="assa-bag-it empty"></div>`;
      const q = isNoDrop(it) ? `<i title="任务道具，不能丢">任</i>` : "";
      return `<button class="assa-bag-it${it.slot === this.bagSel ? " sel" : ""}" data-act="bag-sel" data-slot="${it.slot}" title="${escHtml(it.name)}"><span class="n">${q}${escHtml(it.name)}</span><span class="c">${it.pile > 1 ? `×${it.pile}` : ""}</span></button>`;
    }).join("");
    const bagHtml = `
      <div class="assa-box-title" style="display:flex;justify-content:space-between;align-items:center;gap:6px">
        <span>道具栏 <small style="color:#9aa5b5;font-weight:400">${bag.length}/${BAG_CAP}</small></span>
        <span style="display:flex;align-items:center;gap:6px;font-size:11px;font-weight:400;color:#9aa5b5;min-width:0"><span style="min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${sel ? `已选 ${escHtml(sel.name)}` : "点一件道具"}</span>
          <button class="assa-mini-btn use" data-act="bag-use" ${sel && bagUseKind(sel) !== "none" ? "" : "disabled"}>使用</button>
          <button class="assa-mini-btn" data-act="bag-drop" ${sel ? "" : "disabled"} >丢弃1个</button></span>
      </div>
      <div class="assa-bag-grid">${cells}</div>
    `;
    if (bagHtml !== this.bagHtml) {
      this.bagHtml = bagHtml;
      bagBox.innerHTML = bagHtml;
    }
  }

  /** 状态卡宠物行的「战」「骑」：跟宠物窗口同一套操作（petState / petRide）；骑着的要改出战、或换骑，先下来再补发第二步 */
  private onCardPetClick(ev: MouseEvent) {
    const btn = (ev.target as HTMLElement).closest("button");
    const act = btn?.dataset.act;
    if (!btn || btn.disabled || (act !== "pet-battle" && act !== "pet-ride") || this.host.isBattle()) return;
    const slot = Number(btn.dataset.slot);
    const pets = this.host.pets();
    const p = pets.find((x) => x.slot === slot);
    if (!p) return;
    const riding = pets.find((x) => x.state === "ride");
    this.petPending = null;
    if (act === "pet-battle") {
      if (p.state === "battle") this.host.petState(slot, "rest");
      else if (p.state === "ride") { this.host.petState(slot, "rest"); this.petPending = { slot, kind: "battle", until: Date.now() + 3000 }; }
      else if (p.hp > 0) this.host.petState(slot, "battle");
    } else if (p.state === "ride") this.host.petRide(-1);
    else if (p.rideInfo === "ok") {
      if (riding) { this.host.petRide(-1); this.petPending = { slot, kind: "ride", until: Date.now() + 3000 }; }
      else this.host.petRide(slot);
    }
  }

  /** 补发第二步：宠物栏回来、原来的骑乘已经解除后才发 */
  private resolvePetPending() {
    const pd = this.petPending;
    if (!pd) return;
    if (Date.now() > pd.until || this.host.isBattle()) { this.petPending = null; return; }
    const pets = this.host.pets();
    const p = pets.find((x) => x.slot === pd.slot);
    if (!p) { this.petPending = null; return; }
    if (pd.kind === "battle" ? p.state === "ride" : pets.some((x) => x.state === "ride")) return; // 还没下来
    this.petPending = null;
    if (pd.kind === "battle") { if (p.hp > 0) this.host.petState(pd.slot, "battle"); }
    else if (p.rideInfo === "ok") this.host.petRide(pd.slot);
  }

  /** 道具栏的点击（事件委派）：点一件选中；「丢弃1个」按一下就丢（走游戏现有的 ItemDrop，一次一个；2026-11-28 用户定不要确认） */
  private onBagClick(ev: MouseEvent) {
    const btn = (ev.target as HTMLElement).closest("button");
    if (!btn) return;
    if (btn.dataset.act === "bag-sel") {
      this.bagSel = Number(btn.dataset.slot);
    } else if (btn.dataset.act === "bag-use") {
      const it = this.host.inv().find((i) => i.slot === this.bagSel && i.slot >= EQUIP_SLOTS);
      if (!it || bagUseKind(it) === "none") return;
      if (this.host.isBattle()) { this.host.log("战斗中不能使用道具。"); }
      else {
        if (this.host.usePanelItem) this.host.usePanelItem(it.slot);
        else if (bagUseKind(it) === "self") this.host.useItem(it.slot, 0);
        else return;
        this.pushLog(bagUseKind(it) === "pick" ? `使用道具：${it.name}（请在弹出的清单里选对象）` : `使用道具：${it.name}`, "muted");
      }
    } else if (btn.dataset.act === "bag-drop") {
      const it = this.host.inv().find((i) => i.slot === this.bagSel && i.slot >= EQUIP_SLOTS);
      if (!it) return;
      if (isNoDrop(it)) {
        const msg = `【${it.name}】是任务道具，不能丢弃。`;
        if (this.host.notice) this.host.notice(msg); else this.host.log(msg);
      } else if (this.host.isBattle()) { this.host.log("战斗中不能丢弃道具。"); }
      else { this.host.dropItem(it.slot); this.pushLog(`丢弃道具：${it.name}`, "muted"); } // 按一下就丢，不再要按第二下确认（2026-11-28 用户定）
    }
    this.bagHtml = "";
    this.updateMonitorDom();
  }

  /** 勾选框一行（战设页、平时页共用） */
  private mkChk(parent: HTMLElement, label: string, checked: boolean, fn: (v: boolean) => void) {
    const row = document.createElement("label"); row.className = "assa-check";
    const cb = document.createElement("input"); cb.type = "checkbox"; cb.checked = checked;
    cb.onchange = () => fn(cb.checked);
    row.append(cb, document.createTextNode(label));
    parent.appendChild(row);
  }

  // ---------------- Tab 2: 完整 ASSA 战斗设置（含多方案/独立阈值/集火/遇怪逃跑/精准抓宠） ----------------

  private renderCombatSettings() {
    const s = this.ai();
    const wrap = document.createElement("div");
    wrap.className = "assa-section";

    // 0. 多套战斗方案一键切换
    const profBox = document.createElement("div");
    profBox.className = "assa-box";
    profBox.innerHTML = `<div class="assa-box-title">📋 战斗方案预设</div>`;
    const profRow = document.createElement("div");
    profRow.className = "assa-combat-row";
    const profSel = document.createElement("select");
    profSel.className = "assa-input";
    const profiles = loadAiProfiles();
    for (const k of Object.keys(profiles)) {
      const op = document.createElement("option");
      op.value = k; op.textContent = k;
      profSel.appendChild(op);
    }
    const loadBtn = document.createElement("button");
    loadBtn.className = "assa-mini-btn"; loadBtn.textContent = "加载";
    loadBtn.onclick = () => {
      const picked = profiles[profSel.value];
      if (!picked) return;
      this.saveAi(picked);
      // 方案带着「平时」页补给与清包的设定就一并套上（旧版存的自订方案没带，平时页不动）
      const daily = aiProfileDaily(profSel.value);
      if (daily) { Object.assign(this, applyProfileDaily(this.botOptsNow(), daily)); this.saveBotOpts(); }
      this.pushLog(`📋 已加载战斗方案「${profSel.value}」${daily ? "（含平时页的补给设定）" : ""}`, "gold");
      this.render();
    };
    const saveBtn = document.createElement("button");
    saveBtn.className = "assa-mini-btn"; saveBtn.textContent = "另存";
    saveBtn.onclick = () => {
      const nm = window.prompt("输入新战斗方案名称：", profSel.value || "我的挂机方案")?.trim();
      if (nm) { saveAiProfile(nm, s, pickProfileDaily(this.botOptsNow())); this.pushLog(`💾 已保存战斗方案「${nm}」（含平时页的补给设定）`, "good"); this.render(); }
    };
    const delBtn = document.createElement("button");
    delBtn.className = "assa-mini-btn"; delBtn.textContent = "删";
    // 内置方案写在程序里删不掉：选到内置的就把「删」反灰（以前按两下确认后什么也没发生）
    const syncDel = () => {
      const can = aiProfileDeletable(profSel.value);
      delBtn.disabled = !can;
      delBtn.title = can ? "删掉这个自订方案" : "内置方案不能删";
    };
    profSel.onchange = syncDel;
    syncDel();
    delBtn.onclick = () => {
      if (!profSel.value || !armConfirm(delBtn)) return;
      if (deleteAiProfile(profSel.value)) this.pushLog(`🗑️ 已删掉战斗方案「${profSel.value}」`, "muted");
      this.render();
    };
    profRow.append(profSel, loadBtn, saveBtn, delBtn);
    profBox.appendChild(profRow);
    // 原版 ASSA 4 项快速战斗延迟（首次 / 攻击 / 最少 / 遇敌，单位秒，单行紧凑排布不占高度）
    const delayRow = document.createElement("div");
    delayRow.className = "assa-combat-row";
    delayRow.style.gap = "4px";
    const mkDelayInp = (lbl: string, msVal: number, onSet: (ms: number) => void) => {
      const sp = document.createElement("span"); sp.textContent = lbl; sp.style.fontSize = "11px";
      const inp = document.createElement("input");
      inp.type = "number"; inp.step = "0.1"; inp.min = "0.1"; inp.max = "9.9";
      inp.className = "assa-input"; inp.style.width = "42px"; inp.style.padding = "2px 3px";
      inp.value = (msVal / 1000).toFixed(1);
      inp.title = `快速战斗${lbl}延迟（秒，0.1~9.9）`;
      const applyDelay = (norm: boolean) => {
        const ms = Math.max(100, Math.min(9900, Math.round((Number(inp.value) || 0.4) * 1000)));
        if (norm) inp.value = (ms / 1000).toFixed(1);
        onSet(ms);
        this.saveBotOpts();
      };
      inp.oninput = () => applyDelay(false);
      inp.onchange = () => applyDelay(true);
      delayRow.append(sp, inp);
    };
    mkDelayInp("首", this.quickFirstMs, (v) => { this.quickFirstMs = v; });
    mkDelayInp("攻", this.quickAttackMs, (v) => { this.quickAttackMs = v; });
    mkDelayInp("少", this.quickMinMs, (v) => { this.quickMinMs = v; });
    mkDelayInp("遇", this.quickEncountMs, (v) => {
      this.quickEncountMs = v;
      if (this.host.autoEncount()) this.host.sendChat(`/eo delay ${v}`);
    });
    profBox.appendChild(delayRow);
    const spdRow = document.createElement("div");
    spdRow.className = "assa-btn-row";
    spdRow.style.gap = "4px";
    const mkSpdPre = (lbl: string, f: number, a: number, m: number, e: number) => {
      const b = document.createElement("button");
      b.className = "assa-mini-btn";
      b.textContent = lbl;
      b.onclick = () => {
        this.quickFirstMs = f; this.quickAttackMs = a; this.quickMinMs = m; this.quickEncountMs = e;
        this.saveBotOpts();
        if (this.host.autoEncount()) this.host.sendChat(`/eo delay ${e}`);
        this.render();
      };
      spdRow.appendChild(b);
    };
    mkSpdPre("流畅(推荐)", 220, 260, 500, 350);
    mkSpdPre("稳健观察", 350, 450, 800, 600);
    mkSpdPre("疾风刷怪", 140, 180, 350, 250);
    profBox.appendChild(spdRow);
    wrap.appendChild(profBox);

    // 1. 人物与出战宠行动（首回合 / 每隔 N 回合 / 常规）
    const inv = this.host.inv();
    const magics = inv.filter((x) => x.magic && x.magicField !== 2);
    const petSkills: PetSkill[] = (this.host.pets().find((p) => p.state === "battle")?.skills ?? []).filter((x) => x.field !== 2);

    const renderActorConfig = (
      title: string,
      isPet: boolean,
      firstKey: "first" | "petFirst",
      ivEveryKey: "intervalEvery" | "petIntervalEvery",
      ivActKey: "interval" | "petInterval",
      thenKey: "then" | "petThen",
    ) => {
      const box = document.createElement("div");
      box.className = "assa-box";
      box.innerHTML = `<div class="assa-box-title">${title}</div>`;
      const addRow = (label: string, act: AiAction, ivKey?: "intervalEvery" | "petIntervalEvery") => {
        const row = document.createElement("div");
        row.className = "assa-combat-row";
        const lb = document.createElement("span"); lb.textContent = label;
        const selAct = document.createElement("select"); selAct.className = "assa-input";
        const opts: { val: string; label: string; kind: AiAction["kind"]; name: string }[] = [];
        if (!isPet) {
          opts.push({ val: "attack:", label: "普通攻击", kind: "attack", name: "" }, { val: "guard:", label: "防御", kind: "guard", name: "" });
          for (const m of magics) opts.push({ val: `magic:${m.magic}`, label: `精灵:${m.magic}`, kind: "magic", name: m.magic });
        } else {
          opts.push({ val: "attack:", label: "普通攻击", kind: "attack", name: "" }); // 不认技能名（换了宠物也有效），内置方案用它
          for (const sk of petSkills) opts.push({ val: `skill:${sk.name}`, label: sk.name, kind: "skill", name: sk.name });
        }
        if (act.kind === "auto") { act.kind = "attack"; act.name = ""; }
        const curVal = `${act.kind}:${act.name}`;
        if (!opts.some((o) => o.val === curVal)) opts.push({ val: curVal, label: act.name || act.kind, kind: act.kind, name: act.name });
        for (const o of opts) {
          const op = document.createElement("option");
          op.value = o.val; op.textContent = o.label; if (o.val === curVal) op.selected = true;
          selAct.appendChild(op);
        }
        const selTgt = document.createElement("select"); selTgt.className = "assa-input"; selTgt.style.width = "72px";
        for (const t of ALL_TARGETS) {
          const op = document.createElement("option");
          op.value = t; op.textContent = TARGET_LABEL[t]; if (t === act.target) op.selected = true;
          selTgt.appendChild(op);
        }
        selAct.onchange = () => { const f = opts.find((o) => o.val === selAct.value); if (f) { act.kind = f.kind; act.name = f.name; this.saveAi(s); } };
        selTgt.onchange = () => { act.target = selTgt.value as AiTarget; this.saveAi(s); };
        if (ivKey) {
          const ivInp = document.createElement("input");
          ivInp.type = "number"; ivInp.min = "0"; ivInp.max = "20"; ivInp.className = "assa-input"; ivInp.style.width = "38px"; ivInp.style.padding = "2px 3px";
          ivInp.value = String(s[ivKey]);
          ivInp.title = "每隔 N 回合换成这一行的行动（0=关闭，如填 3 表示第4/7/10回合）";
          ivInp.onchange = () => { const v = Number(ivInp.value) || 0; s[ivKey] = v >= 2 ? Math.min(20, Math.round(v)) : 0; ivInp.value = String(s[ivKey]); this.saveAi(s); };
          row.append(lb, ivInp, selAct, selTgt);
        } else {
          row.append(lb, selAct, selTgt);
        }
        box.appendChild(row);
      };
      addRow("首回合", s[firstKey]);
      addRow("每N回", s[ivActKey], ivEveryKey);
      addRow("常规", s[thenKey]);
      wrap.appendChild(box);
    };
    renderActorConfig("⚔️ 人物战斗设定", false, "first", "intervalEvery", "interval", "then");
    renderActorConfig("🦖 出战宠设定", true, "petFirst", "petIntervalEvery", "petInterval", "petThen");

    // 2. 独立补血 / 补气 / 战宠保护阈值
    const prot = document.createElement("div");
    prot.className = "assa-box";
    prot.innerHTML = `<div class="assa-box-title">❤️ 独立补血 / 补气 / 保命阈值</div>`;
    const addSlider = (label: string, val: number, onChg: (v: number) => void, parent: HTMLElement = prot) => {
      const row = document.createElement("div");
      row.className = "assa-combat-row";
      const lb = document.createElement("span"); lb.style.width = "88px"; lb.textContent = label;
      const r = document.createElement("input");
      r.type = "range"; r.min = "5"; r.max = "100"; r.step = "5"; r.value = String(Math.max(5, Math.min(100, val))); r.style.flex = "1";
      const vb = document.createElement("b"); vb.style.width = "36px"; vb.style.fontSize = "11px"; vb.textContent = `${Math.max(5, Math.min(100, val))}%`;
      r.oninput = () => { const v = Number(r.value); vb.textContent = `${v}%`; onChg(v); };
      row.append(lb, r, vb);
      parent.appendChild(row);
      return { row, lb, r };
    };
    addSlider("人物/骑宠补血", s.healAt, (v) => { s.healAt = v; this.saveAi(s); });
    addSlider("战宠独立补血", s.petHealAt, (v) => { s.petHealAt = v; this.saveAi(s); });
    addSlider("队友独立补血", s.allyHealAt, (v) => { s.allyHealAt = v; this.saveAi(s); });
    addSlider("人物自动补气", s.mpAt, (v) => { s.mpAt = v; this.saveAi(s); });
    addSlider("战宠残血防御", s.petGuardAt, (v) => { s.petGuardAt = v; this.saveAi(s); });

    const loyRow = document.createElement("div");
    loyRow.className = "assa-combat-row";
    loyRow.innerHTML = `<span style="width:110px">战宠防掉忠停EO(&lt;)</span>`;
    const loyInp = document.createElement("input");
    loyInp.type = "number"; loyInp.min = "0"; loyInp.max = "100"; loyInp.className = "assa-input"; loyInp.style.width = "60px";
    loyInp.value = String(this.minLoyalty);
    loyInp.onchange = () => { this.minLoyalty = Math.max(0, Math.min(100, Number(loyInp.value) || 0)); this.saveBotOpts(); };
    loyRow.appendChild(loyInp);
    prot.appendChild(loyRow);

    const pseRow = document.createElement("div");
    pseRow.className = "assa-combat-row";
    pseRow.innerHTML = `<span style="width:110px">战宠血低于%停EO</span>`;
    const pseInp = document.createElement("input");
    pseInp.type = "number"; pseInp.min = "0"; pseInp.max = "100"; pseInp.className = "assa-input"; pseInp.style.width = "60px";
    pseInp.value = String(this.petStopEoPct);
    pseInp.onchange = () => { this.petStopEoPct = Math.max(0, Math.min(100, Number(pseInp.value) || 0)); this.saveBotOpts(); };
    pseRow.appendChild(pseInp);
    prot.appendChild(pseRow);

    const pGrid = document.createElement("div"); pGrid.className = "assa-grid";
    this.mkChk(pGrid, "打不过逃跑", s.escape, (v) => { s.escape = v; this.saveAi(s); });
    this.mkChk(pGrid, "落马立即逃跑", s.escapeOnFall, (v) => { s.escapeOnFall = v; this.saveAi(s); });
    this.mkChk(pGrid, "用精灵进攻", s.magic, (v) => { s.magic = v; this.saveAi(s); });
    this.mkChk(pGrid, "战宠阵亡换宠", this.autoSwapPet, (v) => { this.autoSwapPet = v; this.saveBotOpts(); });
    // 危险保命：会自动关掉原地遇敌的三种情况都归它管——外挂这边「人物血不到四成又没东西补」；服务端那边「耐久力低于 20%」与「战败」
    // （后两种用 /eo safe 告诉服务端，syncEoSafe）。以前没有开关、一律会停（2026-11-29 用户问怎么取消）。
    // 注意：出战宠倒下后服务端把它的血写成 1，外挂判「血 ≤ 0 才算倒下」那一段其实从来不会成立。
    this.mkChk(pGrid, "危险时停止遇敌", this.safeStopEo, (v) => { this.safeStopEo = v; this.saveBotOpts(); this.syncEoSafe(); });
    prot.appendChild(pGrid);
    wrap.appendChild(prot);

    // 3. 目标策略与「只打」（常显）+ 优先目标、遇到就逃等（折叠）
    const tgtBox = document.createElement("div");
    tgtBox.className = "assa-box";
    tgtBox.innerHTML = `<div class="assa-box-title">🎯 目标与遇敌</div>`;
    const polRow = document.createElement("div"); polRow.className = "assa-combat-row";
    polRow.innerHTML = `<span style="width:62px">目标策略</span>`;
    const polSel = document.createElement("select"); polSel.className = "assa-input";
    for (const [k, lb] of Object.entries(TARGET_POLICY_LABEL)) {
      const op = document.createElement("option");
      op.value = k; op.textContent = lb; if (k === s.targetPolicy) op.selected = true;
      polSel.appendChild(op);
    }
    polSel.onchange = () => { s.targetPolicy = polSel.value as TargetPolicy; this.saveAi(s); };
    polRow.appendChild(polSel);
    tgtBox.appendChild(polRow);
    // 只打指定的敌人（例：刷灵石只打「灵兽」），场上没有就逃跑。常用，放在外面不折叠（2026-11-28 用户：找不到这个功能）
    const onlyRow = document.createElement("div"); onlyRow.className = "assa-combat-row";
    onlyRow.innerHTML = `<span style="width:62px">只打</span>`;
    const onlyInp = document.createElement("input");
    onlyInp.className = "assa-input"; onlyInp.style.flex = "1"; onlyInp.placeholder = "敌人名，逗号分隔；场上没有就逃跑";
    onlyInp.value = s.onlyFightNames;
    onlyInp.onchange = () => { s.onlyFightNames = onlyInp.value.trim(); this.saveAi(s); };
    onlyRow.appendChild(onlyInp);
    tgtBox.appendChild(onlyRow);

    const addText = (parent: HTMLElement, placeholder: string, value: string, onChg: (v: string) => void) => {
      const inp = document.createElement("input");
      inp.className = "assa-input"; inp.placeholder = placeholder; inp.value = value;
      inp.onchange = () => onChg(inp.value.trim());
      parent.appendChild(inp);
    };
    const tgtFold = document.createElement("details");
    tgtFold.className = "assa-fold";
    if (s.focusName || s.escapeNames || s.escapeEnemyCount > 0 || s.escapeNonLv1 || s.escapeAll) tgtFold.open = true;
    tgtFold.innerHTML = `<summary>优先目标与遇敌逃跑</summary>`;
    const tgtBody = document.createElement("div"); tgtBody.className = "assa-fold-body";
    addText(tgtBody, "优先打的敌人（逗号分隔，如 巴朵兰恩,扬奇洛斯）", s.focusName, (v) => { s.focusName = v; this.saveAi(s); });
    addText(tgtBody, "遇到就逃的敌人（逗号分隔）", s.escapeNames, (v) => { s.escapeNames = v; this.saveAi(s); });

    const ecRow = document.createElement("div"); ecRow.className = "assa-combat-row";
    ecRow.innerHTML = `<span style="width:94px">敌人数≥N逃跑</span>`;
    const ecInp = document.createElement("input");
    ecInp.type = "number"; ecInp.min = "0"; ecInp.max = "10"; ecInp.className = "assa-input"; ecInp.style.width = "54px";
    ecInp.value = String(s.escapeEnemyCount);
    ecInp.onchange = () => { s.escapeEnemyCount = Math.max(0, Math.min(10, Number(ecInp.value) || 0)); this.saveAi(s); };
    ecRow.appendChild(ecInp);
    this.mkChk(ecRow, "无1级怪逃跑", s.escapeNonLv1, (v) => { s.escapeNonLv1 = v; this.saveAi(s); });
    this.mkChk(ecRow, "赶路全逃", s.escapeAll, (v) => { s.escapeAll = v; this.saveAi(s); });
    tgtBody.appendChild(ecRow);
    tgtFold.appendChild(tgtBody);
    tgtBox.appendChild(tgtFold);
    wrap.appendChild(tgtBox);

    // 4. 精准抓宠（高频核心常显 + 算档筛选默认折叠）
    const capBox = document.createElement("div");
    capBox.className = "assa-box";
    capBox.innerHTML = `<div class="assa-box-title">🐾 精准抓宠</div>`;
    this.mkChk(capBox, "开启自动抓宠（无目标自动逃跑）", s.capture, (v) => { s.capture = v; this.saveAi(s); });
    this.mkChk(capBox, "允许抓非 1 级宠", s.captureAnyLv, (v) => { s.captureAnyLv = v; this.saveAi(s); });
    this.mkChk(capBox, "一场只抓一只", !!s.captureOne, (v) => { s.captureOne = v; this.saveAi(s); });
    addText(capBox, "锁定多宠名（逗号分隔，如 乌力,扬奇洛斯，留空不限）", s.captureName, (v) => { s.captureName = v; this.saveAi(s); });
    // 捉宠方案：1 磨血 + 放毒（默认）/ 2 直接放毒 / 3 直接抓；下面的「控血」只管方案 1、2，选方案 3 时灰掉
    const cmRow = document.createElement("div"); cmRow.className = "assa-combat-row";
    cmRow.innerHTML = `<span style="width:62px">捉宠方案</span>`;
    const cmSel = document.createElement("select"); cmSel.className = "assa-input";
    for (const [val, lbl] of [[1, "磨血 + 放毒"], [2, "直接放毒"], [3, "直接抓"]] as const) {
      const op = document.createElement("option");
      op.value = String(val); op.textContent = `${val}. ${lbl}`; if (s.capturePlan === val) op.selected = true;
      cmSel.appendChild(op);
    }
    cmRow.appendChild(cmSel);
    capBox.appendChild(cmRow);
    const hpCtl = addSlider("控血", s.captureHpPct, (v) => { s.captureHpPct = v; this.saveAi(s); }, capBox);
    const syncHpCtl = () => {
      const off = s.capturePlan === 3;
      hpCtl.r.disabled = off; hpCtl.row.style.opacity = off ? "0.4" : "";
      hpCtl.lb.textContent = off ? "控血(不生效)" : "控血";
      hpCtl.row.title = "把血压到这个百分比（与可抓线取较低者）以下才丢捕捉；方案 3 直接抓，不看";
    };
    cmSel.onchange = () => { s.capturePlan = Number(cmSel.value) as 1 | 2 | 3; this.saveAi(s); syncHpCtl(); };
    syncHpCtl();

    const capFold = document.createElement("details");
    capFold.className = "assa-fold";
    if (this.autoFilterPet) capFold.open = true;
    capFold.innerHTML = `<summary>高级抓宠四围算档与自动放生筛选</summary>`;
    const capBody = document.createElement("div"); capBody.className = "assa-fold-body";
    this.mkChk(capBody, "抓后自动算档筛选（低于条件自动放生）", this.autoFilterPet, (v) => { this.autoFilterPet = v; this.saveBotOpts(); });
    const gRow = document.createElement("div"); gRow.className = "assa-combat-row";
    gRow.innerHTML = `<span style="width:40px">评级≥</span>`;
    // 评级由服务端算好：不限 / 次品 / 普通 / 上等 / 极品 / 超极品；1 级的宠物还没有评级，不筛
    const gInp = document.createElement("select");
    gInp.className = "assa-input"; gInp.style.width = "72px";
    gInp.title = "低于这一级就放生；1 级的宠物还没有评级，不筛";
    gInp.innerHTML = MIN_GRADE_OPTIONS
      .map(([v, t]) => `<option value="${v}" ${v === this.minPetGrade ? "selected" : ""}>${t}</option>`).join("");
    gInp.onchange = () => { this.minPetGrade = Number(gInp.value); this.saveBotOpts(); };
    gRow.append(gInp);
    capBody.appendChild(gRow);

    const sRow = document.createElement("div"); sRow.className = "assa-combat-row";
    const mkMiniNum = (lbl: string, val: number, fn: (v: number) => void) => {
      const sp = document.createElement("span"); sp.style.width = "26px"; sp.textContent = lbl;
      const inp = document.createElement("input");
      inp.type = "number"; inp.min = "0"; inp.max = "999"; inp.className = "assa-input"; inp.style.width = "52px";
      inp.value = String(val); inp.onchange = () => fn(Math.max(0, Number(inp.value) || 0));
      sRow.append(sp, inp);
    };
    mkMiniNum("血≥", this.minPetHp, (v) => { this.minPetHp = v; this.saveBotOpts(); });
    mkMiniNum("攻≥", this.minPetAtk, (v) => { this.minPetAtk = v; this.saveBotOpts(); });
    mkMiniNum("敏≥", this.minPetAgi, (v) => { this.minPetAgi = v; this.saveBotOpts(); });
    capBody.appendChild(sRow);

    const cGrid = document.createElement("div"); cGrid.className = "assa-grid";
    this.mkChk(cGrid, "极品自动停EO", this.stopOnGoodPet, (v) => { this.stopOnGoodPet = v; this.saveBotOpts(); });
    this.mkChk(cGrid, "极品改名标成长", this.autoRenameGood, (v) => { this.autoRenameGood = v; this.saveBotOpts(); });
    this.mkChk(cGrid, "极品声音报警", this.beepOnGoodPet, (v) => { this.beepOnGoodPet = v; this.saveBotOpts(); });
    this.mkChk(cGrid, "宠栏满5停EO", this.stopOnPetFull, (v) => { this.stopOnPetFull = v; this.saveBotOpts(); });
    capBody.appendChild(cGrid);
    capFold.appendChild(capBody);
    capBox.appendChild(capFold);
    wrap.appendChild(capBox);

    this.body.appendChild(wrap);
  }

  // ---------------- Tab 3: 平时挂机增强 + 自动批量料理/合成 ----------------

  private renderDailyAndCraft() {
    const wrap = document.createElement("div");
    wrap.className = "assa-section";

    // 1. 升级自动加点（支持四维目标上限 + 比例权重，实时自动保存到本地）
    const stBox = document.createElement("div");
    stBox.className = "assa-box";
    const curSt = this.host.status();
    const curStatTxt = curSt ? `体${curSt.vital} 腕${curSt.str} 耐${curSt.tgh} 敏${curSt.dex} · 剩${curSt.points}点` : "未进入游戏";
    stBox.innerHTML = `<div class="assa-box-title">自动加点</div><div class="assa-hint">${curStatTxt}</div>`;
    this.mkChk(stBox, "升级自动加点", this.autoStat, (v) => { this.autoStat = v; this.saveBotOpts(); });
    this.mkChk(stBox, "🌟 5转140极品人·自动跟随当前转生切换目标", this.autoStatPerfect5, (v) => {
      this.autoStatPerfect5 = v;
      if (v) {
        this.autoStat = true;
        const tr = Math.min(5, Math.max(0, curSt?.trans ?? 0));
        const stage = PERFECT5_TARGETS.find((p) => p.trans === tr);
        if (stage) this.statTarget = [...stage.target];
      }
      this.saveBotOpts();
      this.render();
    });

    // 5转140 极品人各转目标选择器（照本服转生公式推演）
    const p5Row = document.createElement("div"); p5Row.className = "assa-combat-row";
    const p5Sel = document.createElement("select"); p5Sel.className = "assa-input";
    const p5Def = document.createElement("option"); p5Def.value = ""; p5Def.textContent = "— 5转极品人：选这一转的目标（等级 · 体/腕/耐/敏）—";
    p5Sel.appendChild(p5Def);
    PERFECT5_TARGETS.forEach((p, i) => {
      const op = document.createElement("option");
      op.value = String(i);
      op.textContent = p.label;
      op.title = p.tip;
      if (p.target.every((v, idx) => this.statTarget[idx] === v)) op.selected = true;
      p5Sel.appendChild(op);
    });
    p5Sel.onchange = () => {
      const idx = Number(p5Sel.value);
      if (p5Sel.value !== "" && PERFECT5_TARGETS[idx]) {
        const picked = PERFECT5_TARGETS[idx];
        this.statTarget = [...picked.target];
        this.autoStat = true;
        this.saveBotOpts();
        this.pushLog(`🌟 已套用「${picked.label}」(${picked.tip})`, "gold");
        this.render();
      }
    };
    p5Row.appendChild(p5Sel);
    stBox.appendChild(p5Row);
    const p5Hint = document.createElement("div");
    p5Hint.className = "assa-hint";
    p5Hint.style.fontSize = "11px";
    p5Hint.style.whiteSpace = "pre-wrap";
    p5Hint.textContent = [
      "极品人（5转140 满点625）：",
      "1. 前4转练到131级就转；4转升5转那一世练到140（至少134）。",
      "2. 每转做完8个必做任务：成人礼、琉璃、深红、玄黄、碧青四洞窟、漆黑洞窟、萨姆吉尔、四圣石。16楼先找考古家换精灵王之弓，再下去转生。",
      "3. 每转再做一次萨姆吉尔任务，拿5个英雄的祝福并吃掉：转生后原数还你，累计到30点。",
      "4. 转生前点数要加完。",
    ].join("\n");
    stBox.appendChild(p5Hint);

    const tRow = document.createElement("div"); tRow.className = "assa-combat-row";
    const tLb = document.createElement("span"); tLb.style.width = "38px"; tLb.textContent = "目标";
    tRow.appendChild(tLb);
    ["体", "腕", "耐", "敏"].forEach((lb, idx) => {
      const sp = document.createElement("span"); sp.style.width = "14px"; sp.textContent = lb;
      const inp = document.createElement("input");
      inp.type = "number"; inp.min = "0"; inp.max = "999"; inp.className = "assa-input"; inp.style.width = "48px";
      inp.title = `目标${lb}数值 (0=不限)`;
      inp.value = String(this.statTarget[idx]);
      const saveT = () => { this.statTarget[idx] = Math.max(0, Math.min(999, Number(inp.value) || 0)); this.saveBotOpts(); };
      inp.oninput = saveT; inp.onchange = saveT;
      tRow.append(sp, inp);
    });
    stBox.appendChild(tRow);

    const rRow = document.createElement("div"); rRow.className = "assa-combat-row";
    const rLb = document.createElement("span"); rLb.style.width = "38px"; rLb.textContent = "比例";
    rRow.appendChild(rLb);
    ["体", "腕", "耐", "敏"].forEach((lb, idx) => {
      const sp = document.createElement("span"); sp.style.width = "14px"; sp.textContent = lb;
      const inp = document.createElement("input");
      inp.type = "number"; inp.min = "0"; inp.max = "9"; inp.className = "assa-input"; inp.style.width = "42px";
      inp.value = String(this.statRatio[idx]);
      const saveR = () => { this.statRatio[idx] = Math.max(0, Math.min(9, Number(inp.value) || 0)); this.saveBotOpts(); };
      inp.oninput = saveR; inp.onchange = saveR;
      rRow.append(sp, inp);
    });
    stBox.appendChild(rRow);
    wrap.appendChild(stBox);

    // 2. 满级换宠（支持 1~5 号宠栏各自独立目标等级，0=跳过该格；输入即自动保存）
    const rotBox = document.createElement("div");
    rotBox.className = "assa-box";
    rotBox.innerHTML = `<div class="assa-box-title">满级换宠 <small style="color:#9aa5b5;font-weight:400">1~5号宠各自的满级等级，0=跳过</small></div>`;
    const rotHdr = document.createElement("div"); rotHdr.className = "assa-grid";
    this.mkChk(rotHdr, "满级自动换宠", this.autoRotatePet, (v) => { this.autoRotatePet = v; this.saveBotOpts(); });
    this.mkChk(rotHdr, "全满后停EO", this.stopWhenAllRotated, (v) => { this.stopWhenAllRotated = v; this.saveBotOpts(); });
    rotBox.appendChild(rotHdr);
    const rotRow = document.createElement("div"); rotRow.className = "assa-combat-row"; rotRow.style.gap = "3px";
    for (let i = 0; i < 5; i++) {
      // .assa-combat-row span 预设 48px 宽，5 组排不下会横向溢出：这里标签用自身宽度、输入框平分剩下的宽度
      const sp = document.createElement("span"); sp.textContent = `${i + 1}:`; sp.style.fontSize = "11px"; sp.style.width = "auto";
      const inp = document.createElement("input");
      inp.type = "number"; inp.min = "0"; inp.max = "140"; inp.className = "assa-input"; inp.style.padding = "2px 2px";
      inp.style.width = "0"; inp.style.flex = "1 1 0"; inp.style.minWidth = "0";
      inp.title = `${i + 1}号宠的满级等级（0=跳过）`;
      inp.value = String(this.rotateSlotLvs[i] ?? this.rotateTargetLv);
      const saveRot = () => {
        const v = Math.max(0, Math.min(140, Number(inp.value) || 0));
        this.rotateSlotLvs[i] = v;
        if (v > 0) this.rotateTargetLv = v;
        this.saveBotOpts();
      };
      inp.oninput = saveRot; inp.onchange = saveRot;
      rotRow.append(sp, inp);
    }
    rotBox.appendChild(rotRow);
    wrap.appendChild(rotBox);

    // 3. 平时补给、骑乘、拾取与丢弃无用道具/肉类
    const aiDaily = this.ai();
    const normBox = document.createElement("div");
    normBox.className = "assa-box";
    normBox.innerHTML = `<div class="assa-box-title">补给与清包</div>`;
    const nGrid = document.createElement("div"); nGrid.className = "assa-grid";
    this.mkChk(nGrid, "优先精灵回血", this.postMagicHeal, (v) => { this.postMagicHeal = v; this.saveBotOpts(); if (v) this.tryPostBattleHeal(true); });
    this.mkChk(nGrid, "自动吃肉/气药", this.postHeal, (v) => { this.postHeal = v; this.saveBotOpts(); if (v) this.tryPostBattleHeal(true); });
    this.mkChk(nGrid, "回村补给", this.autoReturnHeal, (v) => { this.autoReturnHeal = v; this.saveBotOpts(); });
    this.mkChk(nGrid, "落马重骑", this.autoRemount, (v) => { this.autoRemount = v; this.saveBotOpts(); });
    this.mkChk(nGrid, "自动拾取", this.autoPickup, (v) => { this.autoPickup = v; this.saveBotOpts(); });
    this.mkChk(nGrid, "续吃智慧果", this.autoExpFruit, (v) => { this.autoExpFruit = v; this.saveBotOpts(); });
    this.mkChk(nGrid, "肉全吃掉", aiDaily.meat, (v) => { aiDaily.meat = v; this.saveAi(aiDaily); if (v) this.dropAllMeat(); });
    this.mkChk(nGrid, "自动清包", this.autoLootFilter, (v) => { this.autoLootFilter = v; this.saveBotOpts(); });
    normBox.appendChild(nGrid);

    const addPostSlider = (label: string, val: number, onChg: (v: number) => void) => {
      const row = document.createElement("div");
      row.className = "assa-combat-row";
      const lb = document.createElement("span"); lb.style.width = "62px"; lb.textContent = label;
      const r = document.createElement("input");
      r.type = "range"; r.min = "5"; r.max = "100"; r.step = "5"; r.value = String(Math.max(5, Math.min(100, val))); r.style.flex = "1";
      const vb = document.createElement("b"); vb.style.width = "36px"; vb.style.fontSize = "11px"; vb.textContent = `${Math.max(5, Math.min(100, val))}%`;
      r.oninput = () => { const v = Number(r.value); vb.textContent = `${v}%`; onChg(v); this.saveBotOpts(); };
      row.append(lb, r, vb);
      normBox.appendChild(row);
    };
    addPostSlider("人物回血", this.postHpPct, (v) => { this.postHpPct = v; });
    addPostSlider("人物回气", this.postMpPct, (v) => { this.postMpPct = v; });
    addPostSlider("战宠回血", this.postPetHpPct, (v) => { this.postPetHpPct = v; });

    const cleanFold = document.createElement("details");
    cleanFold.className = "assa-fold";
    if (this.autoUseItemName || this.lootDropWords) cleanFold.open = true;
    cleanFold.innerHTML = `<summary>清包名单 / 定时用道具</summary>`;
    const cleanBody = document.createElement("div"); cleanBody.className = "assa-fold-body";
    const cusInp = document.createElement("input");
    cusInp.className = "assa-input"; cusInp.placeholder = "定时用道具（如 驱魔香，空=关）";
    cusInp.value = this.autoUseItemName;
    const saveCus = () => { this.autoUseItemName = cusInp.value.trim(); this.saveBotOpts(); };
    cusInp.oninput = saveCus; cusInp.onchange = saveCus;
    cleanBody.appendChild(cusInp);

    const keepInp = document.createElement("input");
    keepInp.className = "assa-input"; keepInp.placeholder = "保留词（逗号分隔）"; keepInp.value = this.lootKeepWords;
    const saveKeep = () => { this.lootKeepWords = keepInp.value.trim(); this.saveBotOpts(); };
    keepInp.oninput = saveKeep; keepInp.onchange = saveKeep;
    const dropInp = document.createElement("input");
    dropInp.className = "assa-input"; dropInp.placeholder = "必丢词（逗号分隔）"; dropInp.value = this.lootDropWords;
    const saveDrop = () => { this.lootDropWords = dropInp.value.trim(); this.saveBotOpts(); };
    dropInp.oninput = saveDrop; dropInp.onchange = saveDrop;
    cleanBody.append(keepInp, dropInp);
    cleanFold.appendChild(cleanBody);
    normBox.appendChild(cleanFold);
    wrap.appendChild(normBox);

    // 4. 自动批量料理 / 装备合成工坊（默认折叠，运行中自动展开，大幅提升 150% 缩放清爽度）
    const cFold = document.createElement("details");
    cFold.className = "assa-box assa-fold";
    if (this.craftRunning) cFold.open = true;
    cFold.innerHTML = `<summary class="assa-box-title">批量料理合成${this.craftRunning ? "（运行中）" : ""}</summary>`;
    const cBox = document.createElement("div");
    cBox.className = "assa-fold-body";
    const cPets = this.host.pets();
    const petSel = document.createElement("select"); petSel.className = "assa-input";
    const crafters = cPets.filter((p) => p.skills.some((s) => s.func === "PETSKILL_Merge" || s.func === "PETSKILL_Alchemist"));
    const pool = crafters.length ? crafters : cPets;
    if (!pool.length) {
      const op = document.createElement("option"); op.value = "0"; op.textContent = "（没有会料理的宠物）"; petSel.appendChild(op);
    } else {
      if (!pool.some((p) => p.slot === this.craftPetSlot)) this.craftPetSlot = pool[0].slot;
      for (const p of pool) {
        const sk = p.skills.find((s) => s.func === "PETSKILL_Merge" || s.func === "PETSKILL_Alchemist");
        const op = document.createElement("option");
        op.value = String(p.slot);
        op.textContent = `#${p.slot + 1} ${p.freeName || p.name}${sk ? ` [${sk.name}]` : " [无技能]"}`;
        if (p.slot === this.craftPetSlot) op.selected = true;
        petSel.appendChild(op);
      }
    }
    petSel.onchange = () => { this.craftPetSlot = Number(petSel.value); };
    cBox.appendChild(petSel);

    // 背包已有可加工/料理材料名列表（用于快捷下拉填入）
    const bagNames = [...new Set(this.host.inv().filter((it) => it.slot >= EQUIP_SLOTS).map((it) => it.name))];
    this.craftMats.forEach((val, idx) => {
      const row = document.createElement("div"); row.className = "assa-combat-row";
      const sp = document.createElement("span"); sp.style.width = "40px"; sp.textContent = `材料${idx + 1}`;
      const inp = document.createElement("input");
      inp.className = "assa-input"; inp.placeholder = "材料名"; inp.value = val;
      inp.onchange = () => { this.craftMats[idx] = inp.value.trim(); };
      const pick = document.createElement("select"); pick.className = "assa-input"; pick.style.width = "88px";
      pick.innerHTML = `<option value="">背包</option>` + bagNames.map((n) => `<option value="${escHtml(n)}">${escHtml(n)}</option>`).join("");
      pick.onchange = () => { if (pick.value) { this.craftMats[idx] = pick.value; inp.value = pick.value; } };
      row.append(sp, inp, pick);
      cBox.appendChild(row);
    });

    const cActRow = document.createElement("div"); cActRow.className = "assa-btn-row";
    const addMatBtn = document.createElement("button"); addMatBtn.className = "assa-mini-btn"; addMatBtn.textContent = "+材料格";
    addMatBtn.onclick = () => { if (this.craftMats.length < 5) { this.craftMats.push(""); this.render(); } };
    const cntInp = document.createElement("input");
    cntInp.type = "number"; cntInp.min = "0"; cntInp.max = "999"; cntInp.className = "assa-input"; cntInp.style.width = "64px";
    cntInp.title = "次数（0=做到材料用完）"; cntInp.value = String(this.craftTarget);
    cntInp.onchange = () => { this.craftTarget = Math.max(0, Number(cntInp.value) || 0); };
    const goBtn = document.createElement("button");
    goBtn.className = "assa-btn primary";
    goBtn.textContent = this.craftRunning ? "停止" : "开始";
    goBtn.onclick = () => { if (this.craftRunning) this.stopBatchCraft(); else this.startBatchCraft(); };
    cActRow.append(addMatBtn, cntInp, goBtn);
    cBox.appendChild(cActRow);
    const cStat = document.createElement("div");
    cStat.id = "assa-craft-stat"; cStat.className = "assa-hint";
    cStat.textContent = this.craftRunning ? `状态：运行中（已完成 ${this.craftDone} 次）` : `次数填 0 = 做到材料用完`;
    cBox.appendChild(cStat);
    cFold.appendChild(cBox);
    wrap.appendChild(cFold);

    this.body.appendChild(wrap);
  }

  // ---------------- Tab 4: 任务（内置任务脚本：版本 → 类别 → 任务名） ----------------

  private renderScript() {
    const wrap = document.createElement("div");
    wrap.className = "assa-section";

    // 内置任务脚本：先选版本，再选任务（同版本里按类别分组、只显示任务名；做完的打 ✓）
    const allScripts: Record<string, string> = BUILTIN_SCRIPTS;
    const tree = (this.scriptTree ??= groupScriptTree(Object.keys(BUILTIN_SCRIPTS))); // 内置清单不会变，分一次组就够
    // 上次选的那一套已经不在清单里了（清单整理后被连做 / 一条龙取代的）：改选清单里的第一套，免得下拉显示的和要跑的不是同一套
    if (!tree.some((g) => g.cats.some((c) => c.titles.includes(this.scriptKey))) && this.scriptKey in allScripts && !this.scriptEngine.running) {
      const first = tree[0]?.cats[0]?.titles[0];
      if (first) { this.scriptKey = first; this.scriptText = allScripts[first] ?? ""; }
    }
    const curTree = tree.find((g) => g.cats.some((c) => c.titles.includes(this.scriptKey))) ?? tree[0];
    const ctx = this.prereqCtx();
    const libRow = document.createElement("div"); libRow.className = "assa-combat-row";
    const verSel = document.createElement("select"); verSel.className = "assa-input"; verSel.style.width = "88px"; verSel.style.flex = "0 0 auto";
    for (const g of tree) {
      const opt = document.createElement("option");
      opt.value = g.ver; opt.textContent = g.label;
      verSel.appendChild(opt);
    }
    if (curTree) verSel.value = curTree.ver;
    const sel = document.createElement("select"); sel.className = "assa-input";
    for (const c of curTree?.cats ?? []) {
      const og = document.createElement("optgroup");
      og.label = c.label;
      for (const k of c.titles) {
        const opt = document.createElement("option");
        const meta = taskMetaOf(k);
        const done = meta ? taskDone(meta.id, ctx) : null;
        opt.value = k;
        opt.textContent = `${done ? "✓ " : "　"}${scriptShortName(k)}`;
        og.appendChild(opt);
      }
      sel.appendChild(og);
    }
    if (this.scriptKey in allScripts) sel.value = this.scriptKey;
    const pick = (key: string) => {
      this.scriptKey = key;
      this.scriptText = allScripts[key] ?? "";
      this.prereqArmUntil = 0;
      this.render();
    };
    sel.onchange = () => pick(sel.value);
    verSel.onchange = () => {
      const g = tree.find((x) => x.ver === verSel.value);
      const first = g?.cats[0]?.titles[0];
      if (first) pick(first);
    };
    libRow.append(verSel, sel);
    wrap.appendChild(libRow);

    const ctrlRow = document.createElement("div");
    ctrlRow.className = "assa-btn-row";
    const runBtn = document.createElement("button");
    runBtn.className = "assa-btn primary";
    this.runBtnEl = runBtn;
    runBtn.onclick = () => {
      if (this.scriptEngine.paused) this.scriptEngine.resume();
      else if (this.scriptEngine.running) this.scriptEngine.stop();
      else {
        // 启动前看前置任务：没做的先提示（状态行＋聊天栏），再按一次才启动（不硬挡：可能是要测试）
        const miss = this.scriptKey in BUILTIN_SCRIPTS ? missingPrereqs(this.scriptKey, this.prereqCtx()) : [];
        if (miss.length && Date.now() >= this.prereqArmUntil) {
          this.prereqMsg = `还没做：${miss.join("、")}`;
          this.prereqArmUntil = Date.now() + 10000;
          const msg = `${this.prereqMsg}。仍要启动请在 10 秒内再按一次。`;
          if (this.host.notice) this.host.notice(msg); else this.host.log(msg);
          this.pushLog(`⚠️ ${msg}`, "warn");
          setTimeout(() => { if (!this.collapsed && this.tab === "script" && !this.scriptEngine.running) this.render(); }, 10100);
          this.render();
          return;
        }
        this.prereqArmUntil = 0;
        this.scriptEngine.start(this.scriptText);
      }
      this.render();
    };
    // 副钮：跑着是「暂停」，停在 pause / waituser / 手动暂停时是「停止」（不想交宠、花钱就直接停）
    const secBtn = document.createElement("button");
    secBtn.className = "assa-btn";
    secBtn.onclick = () => {
      const st = scriptCtrlState(this.scriptEngine.running, this.scriptEngine.paused);
      if (st.second === "stop") this.scriptEngine.stop();
      else if (st.second === "pause") this.scriptEngine.pause();
      this.render();
    };
    this.secBtnEl = secBtn;
    ctrlRow.append(runBtn, secBtn);
    this.refreshRunBtn();
    wrap.appendChild(ctrlRow);

    // 第一行状态；状态下面是脚本进行时的回馈（脚本 print、抓宠、换宠等动态）：完整显示、自动换行、可卷动、新内容自动卷到底
    const status = document.createElement("div");
    status.id = "assa-script-status"; status.className = "assa-hint";
    status.textContent = this.scriptStatusText();
    wrap.appendChild(status);
    const logs = document.createElement("div");
    logs.id = "assa-script-logs"; logs.className = "assa-flog";
    logs.innerHTML = this.logsPainted = this.scriptLogsHtml();
    wrap.appendChild(logs);

    this.body.appendChild(wrap);
    logs.scrollTop = logs.scrollHeight;
  }

  // ---------------- Tab 5: 宠物算档器 + 图鉴抓宠雷达 ----------------

  private renderCalc() {
    const wrap = document.createElement("div");
    wrap.className = "assa-section";
    const swRow = document.createElement("div");
    swRow.className = "assa-btn-row";
    const mkSub = (id: "calc" | "radar", label: string) => {
      const b = document.createElement("button");
      b.className = this.calcSubTab === id ? "assa-btn primary" : "assa-btn";
      b.textContent = label;
      b.onclick = () => {
        this.calcSubTab = id;
        if (id === "radar") this.host.sendChat("/petdex");
        this.render();
      };
      return b;
    };
    swRow.append(mkSub("calc", "📊 成长计算器"), mkSub("radar", "📖 宠物百科"));
    wrap.appendChild(swRow);

    const listWrap = document.createElement("div");
    listWrap.className = "assa-section";
    listWrap.id = "assa-calc-list";
    if (this.calcSubTab === "radar") this.fillPokedexRadar(listWrap);
    else {
      this.calcHtml = "";
      listWrap.onclick = (ev) => this.onCalcClick(ev);
      this.fillCalc(listWrap);
    }
    wrap.appendChild(listWrap);
    this.body.appendChild(wrap);
  }

  private fillPokedexRadar(wrap: HTMLElement) {
    wrap.innerHTML = "";
    const dex = this.petDex;
    if (!dex) {
      wrap.innerHTML = `<div class="assa-hint">正在读取宠物资料…</div>`;
      this.host.sendChat("/petdex");
      return;
    }
    const hdr = document.createElement("div");
    hdr.className = "assa-box";
    hdr.innerHTML = `
      <div class="assa-box-title" style="display:flex;justify-content:space-between;align-items:center">
        <span>宠物百科 <small style="color:#9aa5b5;font-weight:400">${dex.rows.length}种 · 当前${eraShortVer(dex.era)}</small></span>
        <button id="assa-dex-sync" class="assa-mini-btn">刷新</button>
      </div>
      ${this.barHtml(`已收录 · 全队属性 +${dex.pct}%`, dex.got, dex.rows.length, "#ffd84a")}
    `;
    wrap.appendChild(hdr);
    setTimeout(() => {
      const btn = document.getElementById("assa-dex-sync");
      if (btn) btn.onclick = () => this.host.sendChat("/petdex");
    }, 0);

    // 按系别分组（和 ESC 宠物图鉴同一个 groupByFamily：原版相簿的家族与正式叫法），每组可展开收起，预设收起；
    // 系别标题行上有个星号，点了标记这个系，被标记的系整组排到最前面（再点取消）
    const markSet = new Set(this.dexMarks);
    for (const g of orderFamilyGroups(groupByFamily(dex.rows), markSet)) {
      const det = document.createElement("details");
      det.className = "assa-dex-grp";
      det.open = this.dexOpen.has(g.label);
      det.ontoggle = () => { if (det.open) this.dexOpen.add(g.label); else this.dexOpen.delete(g.label); };
      const marked = markSet.has(g.label);
      det.innerHTML = `<summary><span>${escHtml(g.label)}</span><span class="rt"><small>已收录 ${g.rows.filter((r) => r.got).length}/${g.rows.length}</small>`
        + `<button class="fv${marked ? " on" : ""}" title="${marked ? "取消标记" : "标记这个系（排到最前面）"}">${marked ? "★" : "☆"}</button></span></summary>`;
      (det.querySelector(".fv") as HTMLElement).onclick = (ev) => { ev.preventDefault(); ev.stopPropagation(); this.toggleDexMark(g.label); };
      for (const r of g.rows) {
        const row = document.createElement("div");
        row.className = `assa-dex-row${r.locked ? " lock" : ""}${r.temp === this.dexSel ? " sel" : ""}`;
        row.innerHTML = `<span class="mk">${r.locked ? "🔒" : r.got ? "✓" : ""}</span><b class="nm">${escHtml(r.name)}</b><span class="vr">[${escHtml(r.ver)}]</span><span class="at">${dexAttrText(r.attr)}</span><span class="gr">${dexGrowText(r)}</span>`;
        row.onclick = () => { this.dexSel = this.dexSel === r.temp ? -1 : r.temp; this.render(); };
        det.appendChild(row);
        if (r.temp === this.dexSel) det.appendChild(this.dexDetail(r));
      }
      wrap.appendChild(det);
    }
  }

  /** 标记 / 取消标记一个系别（记在浏览器本地，不分角色） */
  private toggleDexMark(label: string) {
    const i = this.dexMarks.indexOf(label);
    if (i >= 0) this.dexMarks.splice(i, 1); else this.dexMarks.push(label);
    saveDexFamilyMarks(this.dexMarks);
    this.render();
  }

  /** 点开一只：游戏贴图（站立朝前一帧；资料里没有就留空白）、名字、属性、成长范围（最低、最高、平均） */
  private dexDetail(r: PetDexRow): HTMLElement {
    const box = document.createElement("div");
    box.className = "assa-dex-detail";
    const face = document.createElement("div");
    face.className = "assa-dex-face";
    box.appendChild(face);
    if (r.sprite > 0 && this.host.petSprite) {
      void this.host.petSprite(r.sprite).then((res) => {
        if (!res || !face.isConnected) return;
        const [cv] = res;
        cv.style.cssText = "max-width:72px;max-height:72px;image-rendering:pixelated";
        face.appendChild(cv);
      });
    }
    const txt = document.createElement("div");
    txt.className = "assa-dex-info";
    txt.innerHTML = `<div class="t"><b>${escHtml(r.name)}</b> <small>[${escHtml(r.ver)}]${r.locked ? " 未开放" : ""}</small></div>`
      + `<div>属性　${dexAttrText(r.attr)}</div>`
      + `<div>成长　最低 <b>${(r.lo / 100).toFixed(2)}</b>　最高 <b>${(r.hi / 100).toFixed(2)}</b>　平均 <b>${(r.avg / 100).toFixed(2)}</b></div>`
      + (r.where ? `<div class="w">来源　${escHtml(r.where)}</div>` : "");
    box.appendChild(txt);
    if (r.warp) { // 有能直接送的 1 级抓宠点：送过去（服务端 /dexwarp 再查版本、洞口守人的资格）
      const go = document.createElement("button");
      go.className = "assa-dex-warp";
      go.textContent = "传送";
      go.title = "送到 1 级抓宠点";
      go.onclick = (ev) => { ev.stopPropagation(); this.host.sendChat(`/dexwarp ${r.temp}`); };
      box.appendChild(go);
    }
    return box;
  }

  /** 宠物页：内容变了才重画（calcHtml），按钮由外框的 click 委派处理 */
  private calcHtml = "";
  private fillCalc(wrap: HTMLElement) {
    const h = calcCardsHtml(this.host.pets());
    if (h === this.calcHtml && wrap.childElementCount > 0) return;
    this.calcHtml = h;
    wrap.innerHTML = h;
  }

  private onCalcClick(ev: MouseEvent) {
    const btn = (ev.target as HTMLElement).closest("button");
    if (!btn?.dataset.act) return;
    const p = this.host.pets().find((x) => x.slot === Number(btn.dataset.slot));
    if (!p) return;
    const sum3 = petGradeInfo(p).sum3;
    if (btn.dataset.act === "state") this.host.petState(p.slot, p.state === "battle" ? "rest" : "battle");
    else if (btn.dataset.act === "ride") this.host.petRide(p.slot);
    else if (btn.dataset.act === "rename" && sum3 !== "—") this.host.petRename(p.slot, `${sum3}_${petGradeInfo(p).grade}`);
    else if (btn.dataset.act === "recycle" && p.state !== "battle" && p.state !== "ride" && p.level < 120) this.host.sendChat(`/petrecycle ${p.slot}`);
  }

  private updateLiveInfo() {
    if (this.tab === "calc" && this.calcSubTab === "calc") {
      const el = document.getElementById("assa-calc-list");
      if (el) this.fillCalc(el);
    } else if (this.tab === "script") {
      const el = document.getElementById("assa-script-status");
      if (el) el.textContent = this.scriptStatusText();
      const lg = document.getElementById("assa-script-logs");
      if (lg) {
        const h = this.scriptLogsHtml();
        if (h !== this.logsPainted) { // 比对上次画的字串（读 innerHTML 要把 400 行 DOM 再序列化一遍，0.5 秒一次不划算）
          // 你正看着最底下就跟着卷到底；往上翻着看旧内容时不抢滚动
          const atEnd = lg.scrollHeight - lg.scrollTop - lg.clientHeight < 24;
          lg.innerHTML = h;
          this.logsPainted = h;
          if (atEnd) lg.scrollTop = lg.scrollHeight;
        }
      }
    }
  }

  private scriptStatusText(): string {
    if (!this.scriptEngine.running && Date.now() < this.prereqArmUntil) return `状态：${this.prereqMsg}（10 秒内再按一次照样启动）`;
    return `状态：${this.scriptEngine.status}`;
  }

  /** 脚本回馈区：全部保留的动态（不截断），一条一行、自动换行 */
  private logsPainted = ""; // 任务页「动态」区现在画的字串
  private logsHtml: string | null = null; // scriptLogsHtml 的结果；有新动态（pushLog）才重算
  private scriptLogsHtml(): string {
    return this.logsHtml ??= this.battleLogs.map((l) =>
      `<div class="assa-flog-line ${l.cls}"><span class="t">${l.at}</span> ${escHtml(l.text)}</div>`
    ).join("") || `<div class="assa-flog-line muted">脚本的提示、抓宠、换宠等动态会显示在这里</div>`;
  }

  /** 前置检查用：任务日志 + 身上宠物的名字 */
  private prereqCtx() {
    return { quests: this.host.quests?.() ?? [], petNames: this.host.pets().map((p) => p.name) };
  }

  private injectStyles() {
    if (document.getElementById("assa-style")) return;
    const style = document.createElement("style");
    style.id = "assa-style";
    style.textContent = `
      #assa-panel, #assa-panel * { box-sizing: border-box; }
      #assa-panel {
        --assa-zoom: 1.2;
        position: fixed; right: 8px; top: 8px;
        width: min(430px, calc((100vw - 24px) / var(--assa-zoom)));
        height: calc((100dvh - 18px) / var(--assa-zoom));
        max-height: calc((100dvh - 18px) / var(--assa-zoom));
        background: rgba(16, 20, 30, 0.96); border: 1.5px solid #c8a060; border-radius: 8px;
        color: #eaecef; font: 13px/1.42 system-ui, -apple-system, sans-serif; z-index: 9999;
        display: flex; flex-direction: column; overflow: hidden; box-shadow: 0 8px 28px rgba(0,0,0,0.75);
      }
      #assa-panel.collapsed { width: auto !important; height: auto !important; max-height: none !important; }
      #assa-panel.collapsed .assa-tabs, #assa-panel.collapsed .assa-body { display: none; }
      .assa-header {
        flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; gap: 10px;
        padding: 7px 10px; background: rgba(200, 160, 96, 0.18); border-bottom: 1px solid rgba(200,160,96,0.38);
        font-weight: 700; font-size: 14px; color: #ffd84a;
        cursor: grab; touch-action: none; user-select: none; -webkit-user-select: none;
      }
      .assa-header:active { cursor: grabbing; }
      .assa-toggle {
        background: #2b3245; color: #ffd84a; border: 1px solid #c8a060; border-radius: 4px;
        padding: 2px 8px; cursor: pointer; font-size: 12px; font-weight: 600;
      }
      .assa-tabs { flex: 0 0 auto; display: flex; border-bottom: 1px solid rgba(255,255,255,0.14); }
      .assa-tabs button {
        flex: 1; padding: 7px 4px; background: transparent; border: none; color: #b8c0cf;
        cursor: pointer; font-size: 12.5px; border-bottom: 2px solid transparent; white-space: nowrap;
      }
      .assa-tabs button.active { color: #ffd84a; border-bottom-color: #ffd84a; font-weight: 700; }
      .assa-body { flex: 1 1 auto; min-height: 0; padding: 9px 9px 22px; overflow-y: auto; overscroll-behavior: contain; }
      .assa-section { display: flex; flex-direction: column; gap: 8px; }
      .assa-pill-bar { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; }
      .assa-pill {
        display: flex; flex-direction: column; align-items: center; text-align: center;
        padding: 6px 4px; border-radius: 6px; cursor: pointer;
        background: rgba(255,255,255,0.06); border: 1px solid rgba(255,255,255,0.18); color: #cfd6e2;
      }
      .assa-pill .pt { font-size: 12px; font-weight: 700; white-space: nowrap; }
      .assa-pill .ps { font-size: 10px; color: #8b949e; margin-top: 1px; }
      .assa-pill.on { background: rgba(31, 92, 58, 0.85); border-color: #56f092; color: #ffd84a; }
      .assa-pill.on .ps { color: #a7f3d0; }
      .assa-btl-cols { display: grid; grid-template-columns: 9fr 11fr; gap: 6px; height: 186px; min-height: 186px; max-height: 186px; overflow: hidden; }
      .assa-btl-col { display: flex; flex-direction: column; gap: 1px; min-width: 0; min-height: 0; height: 100%; overflow: hidden; background: rgba(0,0,0,0.24); border-radius: 4px; padding: 3px 5px; }
      .assa-col-hdr { flex: 0 0 18px; height: 18px; line-height: 16px; font-size: 11px; font-weight: 700; color: #8b949e; border-bottom: 1px solid rgba(255,255,255,0.1); padding-bottom: 2px; margin-bottom: 2px; }
      .assa-btl-row { flex: 0 0 15.5px; height: 15.5px; line-height: 15.5px; display: flex; align-items: center; gap: 3px; font-size: 11px; color: #edf2f7; white-space: nowrap; overflow: hidden; }
      .assa-btl-row.empty { opacity: 0.25; }
      .assa-btl-row.acting { background: rgba(255, 216, 74, 0.22); border-radius: 3px; color: #ffd84a; font-weight: 700; }
      .assa-btl-row.dead { opacity: 0.42; text-decoration: line-through; }
      .assa-btl-row.ride { color: #d2a8ff; }
      .assa-ride-inline { color: #d2a8ff; font-size: 9.5px; }
      .assa-dot { width: 10px; flex: 0 0 10px; text-align: center; color: #ffd84a; font-weight: 900; }
      .assa-btl-row.enemy .assa-dot { color: #ff7b72; }
      .assa-btl-row.ally .assa-dot { color: #56f092; }
      .assa-bname { flex: 1 1 0; min-width: 3.2em; overflow: hidden; text-overflow: ellipsis; } /* 数字先放全，名字用剩下的宽度，放不下才省略 */
      .assa-bhp { flex: 0 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 10px; color: #cfd6e2; }
      .assa-blv { flex: 0 0 auto; min-width: 18px; text-align: right; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 10px; color: #9aa5b5; }
      .assa-blv.one { color: #ffd84a; font-weight: 700; }
      .assa-col-lv { float: right; font-weight: 400; font-size: 10px; color: #6e7781; }
      .assa-bag-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 2px 4px; }
      .assa-bag-it.empty { cursor: default; background: rgba(0,0,0,0.12); border: 1px dashed rgba(255,255,255,0.08); }
      .assa-bag-it { display: flex; align-items: center; justify-content: space-between; gap: 3px; height: 20px; padding: 0 4px; font-size: 11px; color: #edf2f7; background: rgba(0,0,0,0.2); border: 1px solid transparent; border-radius: 3px; cursor: pointer; text-align: left; }
      .assa-bag-it:hover { background: rgba(88,214,255,0.14); }
      .assa-bag-it.sel { background: rgba(255,216,74,0.16); border-color: #ffd84a; }
      .assa-bag-it .n { flex: 1 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      .assa-bag-it .n i { font-style: normal; font-size: 9.5px; color: #ff9d57; border: 1px solid #ff9d57; border-radius: 2px; padding: 0 2px; margin-right: 3px; }
      .assa-bag-it .c { flex: 0 0 auto; color: #9aa5b5; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 11px; }
      .assa-mini-btn:disabled { opacity: 0.4; cursor: default; }
      .assa-mini-btn.use:not(:disabled) { color: #ffd84a; border-color: #c8a060; font-weight: 700; }
      .assa-sc-pets { display: flex; flex-direction: column; gap: 1px; }
      .assa-sc-pet { display: grid; grid-template-columns: 26px minmax(0, 1fr) 44px 86px 34px 26px 17px 17px; align-items: center; column-gap: 5px; height: 19px; padding: 0 6px; font-size: 11px; color: #edf2f7; background: rgba(0,0,0,0.16); border-radius: 3px; white-space: nowrap; overflow: hidden; }
      .assa-sc-pet.empty { color: #6e7781; }
      .assa-sc-pet .tg { color: #8b949e; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 10.5px; }
      .assa-sc-pet .tg.on { color: #ffd84a; font-weight: 700; }
      .assa-sc-pet .tr { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 10.5px; color: #6e7781; text-align: right; }
      .assa-sc-pet .tr.on { color: #7ee787; }
      .assa-sc-pet .nm { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
      .assa-sc-pet .lv, .assa-sc-pet .hp, .assa-sc-pet .gr { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 10.5px; color: #cfd6e2; text-align: right; overflow: hidden; }
      .assa-sc-btn { width: 17px; height: 15px; padding: 0; font-size: 10px; line-height: 13px; color: #cfd6e2; background: rgba(255,255,255,0.06); border: 1px solid #3a4352; border-radius: 3px; cursor: pointer; }
      .assa-sc-btn.on { color: #1b1b1b; background: #ffd84a; border-color: #ffd84a; font-weight: 700; }
      .assa-sc-btn:disabled { opacity: 0.3; cursor: default; }
      .assa-dex-grp { border: 1px solid rgba(255,255,255,0.13); border-radius: 6px; background: rgba(255,255,255,0.04); }
      .assa-dex-grp > summary { cursor: pointer; list-style: none; padding: 5px 8px; font-size: 12.5px; font-weight: 700; color: #7ee787; user-select: none; display: flex; justify-content: space-between; }
      .assa-dex-grp > summary::-webkit-details-marker { display: none; }
      .assa-dex-grp > summary > span:first-child::before { content: "▸ "; color: #8b949e; }
      .assa-dex-grp[open] > summary > span:first-child::before { content: "▾ "; color: #ffd84a; }
      .assa-dex-grp > summary small { color: #9aa5b5; font-weight: 400; }
      .assa-dex-grp > summary .rt { display: flex; align-items: center; gap: 6px; }
      .assa-dex-grp > summary .fv { width: 18px; height: 18px; padding: 0; font-size: 13px; line-height: 16px; color: #6e7781; background: none; border: none; cursor: pointer; }
      .assa-dex-grp > summary .fv.on, .assa-dex-grp > summary .fv:hover { color: #ffd84a; }
      .assa-dex-row { display: flex; align-items: center; gap: 6px; padding: 3px 8px; border-top: 1px solid rgba(255,255,255,0.06); font-size: 12px; cursor: pointer; white-space: nowrap; }
      .assa-dex-row:hover { background: rgba(88,214,255,0.1); }
      .assa-dex-row.sel { background: rgba(255,216,74,0.14); }
      .assa-dex-row.lock { color: #7d8794; }
      .assa-dex-row .mk { flex: 0 0 16px; text-align: center; color: #7ee787; font-size: 11px; }
      .assa-dex-row .nm { flex: 1 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; font-weight: 600; }
      .assa-dex-row .vr { flex: 0 0 auto; color: #8b949e; font-size: 11px; }
      .assa-dex-row .at { flex: 0 0 auto; color: #d8b070; font-size: 11.5px; min-width: 40px; }
      .assa-dex-row .gr { flex: 0 0 auto; color: #cfd6e2; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 11.5px; }
      .assa-dex-row.lock .at, .assa-dex-row.lock .gr { color: #7d8794; }
      .assa-dex-detail { display: flex; gap: 10px; align-items: center; padding: 6px 10px; background: rgba(0,0,0,0.25); border-top: 1px solid rgba(255,255,255,0.06); font-size: 12px; line-height: 1.6; }
      .assa-dex-face { flex: 0 0 76px; height: 76px; display: flex; align-items: center; justify-content: center; background: rgba(0,0,0,0.3); border-radius: 4px; color: #6e7781; }
      .assa-dex-info b { color: #ffd84a; }
      .assa-dex-info .w { color: #cfd6e2; white-space: normal; }
      .assa-dex-warp { flex: none; margin-left: auto; padding: 3px 10px; font-size: 12px; color: #1b1b1b; background: #ffd84a; border: 1px solid #ffd84a; border-radius: 3px; cursor: pointer; }
      .assa-dex-info .t b { color: #7ee787; font-size: 13px; }
      .assa-dex-info small { color: #8b949e; }
      .assa-sc-block { background: rgba(0,0,0,0.22); border-radius: 4px; padding: 5px 7px; display: flex; flex-direction: column; gap: 3px; }
      .assa-flog { height: 280px; overflow-y: auto; overscroll-behavior: contain; padding: 4px 6px; background: rgba(0,0,0,0.28); border: 1px solid rgba(255,255,255,0.1); border-radius: 4px; }
      .assa-flog-line { font-size: 11.5px; line-height: 1.5; color: #cfd6e2; white-space: pre-wrap; overflow-wrap: anywhere; }
      .assa-flog-line .t { color: #6e7781; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; margin-right: 4px; }
      .assa-flog-line.gold { color: #ffd84a; }
      .assa-flog-line.good { color: #7ee787; }
      .assa-flog-line.warn { color: #ffa657; }
      .assa-flog-line.bad { color: #ff7b72; }
      .assa-flog-line.muted { color: #8b949e; }
      .assa-sc-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      /* 人物两行排在同一张五栏的格子里：名字占前四栏，版本在第五栏，正好压在下一行的经验上面；第一栏石币按内容给足宽度（等分时「302万」会被截成「302…」） */
      .assa-sc-block.assa-sc-grid { display: grid; grid-template-columns: max-content repeat(4, minmax(0, 1fr)); column-gap: 8px; row-gap: 3px; align-items: baseline; }
      .assa-sc-grid > .assa-sc-name { grid-column: 1 / span 4; font-size: 12px; color: #edf2f7; }
      .assa-sc-cell { font-size: 10.2px; color: #9aa5b5; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
      .assa-sc-cell b { color: #e6edf3; font-weight: 600; }
      .assa-sc-name small { color: #9aa5b5; font-weight: 400; }
      .assa-sc-grade { font-size: 10.5px; font-weight: 700; padding: 0 5px; border: 1px solid; border-radius: 3px; line-height: 15px; }
      .assa-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }
      .assa-check { display: flex; align-items: center; gap: 5px; cursor: pointer; user-select: none; font-size: 12.5px; }
      .assa-check input { width: 14px; height: 14px; }
      .assa-box {
        background: rgba(255,255,255,0.05); border: 1px solid rgba(255,255,255,0.13);
        border-radius: 6px; padding: 7px 9px; display: flex; flex-direction: column; gap: 5px;
      }
      .assa-box-title { font-weight: 700; color: #7ee787; font-size: 13px; align-items: center; }
      .assa-pet-line { font-size: 12.5px; color: #c7d0dd; }
      .assa-combat-row { display: flex; align-items: center; gap: 6px; }
      .assa-combat-row span { width: 48px; flex-shrink: 0; font-size: 12.5px; color: #c7d0dd; }
      .assa-input {
        width: 100%; box-sizing: border-box; padding: 5px 7px; background: #0e121b;
        border: 1px solid #3c465e; border-radius: 4px; color: #fff; font-size: 12.5px;
      }
      .assa-btn-row { display: flex; flex-wrap: wrap; gap: 6px; }
      .assa-btn {
        flex: 1 1 auto; padding: 6px 10px; background: #262e40; border: 1px solid #495672;
        border-radius: 4px; color: #eaecef; cursor: pointer; font-size: 12.5px;
      }
      .assa-btn:hover { background: #323c54; }
      .assa-btn.primary { background: #9e6b22; border-color: #ffd84a; color: #fff; font-weight: 700; }
      .assa-mini-btn {
        background: #222938; color: #cfd6e2; border: 1px solid #3f4a63; border-radius: 3px;
        padding: 3px 8px; font-size: 11.5px; cursor: pointer; white-space: nowrap;
      }
      .assa-mini-btn:hover { background: #313b52; color: #fff; }
      .assa-bar-row { display: flex; justify-content: space-between; font-size: 12.5px; color: #dbe2ee; }
      .assa-bar { height: 6px; background: rgba(255,255,255,0.12); border-radius: 3px; overflow: hidden; margin: 2px 0 3px; }
      .assa-bar > div { height: 100%; transition: width 0.12s; }
      .badge { font-size: 11.5px; padding: 2px 7px; border-radius: 10px; background: #2b3245; color: #cfd6e2; }
      .badge.active { background: #7a2e2e; color: #ffd84a; }
      .badge.eo { background: #1f5c3a; color: #7ee787; }
      .assa-hint { font-size: 12.5px; color: #9aa5b5; line-height: 1.5; }
      .assa-hint code { background: rgba(255,255,255,0.1); padding: 1px 4px; border-radius: 3px; word-break: break-all; }
      .assa-fold { margin-top: 2px; }
      .assa-fold > summary { cursor: pointer; font-size: 12px; color: #ffd84a; user-select: none; padding: 3px 2px; list-style: none; }
      .assa-fold > summary::before { content: "▸ "; color: #8b949e; }
      .assa-fold[open] > summary::before { content: "▾ "; color: #ffd84a; }
      .assa-fold-body { display: flex; flex-direction: column; gap: 5px; padding-top: 5px; }
    `;
    document.head.appendChild(style);
  }
}
