// 完整 ASSA (.asc) 脚本引擎、内置任务脚本库与 WebAudio 提示音
// 支持经典 ASSA 脚本指令（兼容原版 .asc/.txt 语法，给导入脚本用），另加单机端的 qwarp、questhint、heal、ride 等。

import type { InvItem, PetInfo, S2CNpcWindow, S2CShopWindow, S2CStatus } from "./proto.gen.ts";
import { pickFieldHeal } from "./ai.ts";
import { expandSnippets } from "./scripts/snippets.ts";
import { BUILTIN_SCRIPTS as BUILTIN_FOR_RUN } from "./scripts/index.ts";
import { bgClearTimer, bgSetInterval, type BgTimer } from "./bgtimer.ts";

export { expandSnippets, SHARED_SNIPPETS } from "./scripts/snippets.ts";

export interface NearbyNpc {
  id: number;
  name: string;
  x: number;
  y: number;
  kind: string;
}

export interface ScriptEnv {
  status: () => S2CStatus | null;
  inv: () => InvItem[];
  gold: () => number;
  floor: () => number;
  floorEntry?: () => number; // EnterFloor 序号，同层传送也更新
  plainWalkable?: (x: number, y: number) => boolean;
  pos: () => [number, number];
  isBattle: () => boolean;
  isMoving: () => boolean;
  pets: () => PetInfo[];
  partyCount: () => number;
  nearbyNpcs: () => NearbyNpc[];
  currentNpcWin: () => S2CNpcWindow | null;
  currentShopWin: () => S2CShopWindow | null;

  walkTo: (x: number, y: number, avoidWarps?: boolean) => void;
  turn: (dir: number) => void;
  talk: (id: number) => void;
  replyNpc: (win: S2CNpcWindow, button: number, data: string) => void;
  replyShop: (win: S2CShopWindow, data: string) => void;
  useItem: (slot: number, target: number) => void;
  moveItem: (from: number, to: number) => void;
  dropItem: (slot: number) => void;
  useMagic: (slot: number, target: number) => void;
  pickUp: (dir: number) => void;
  petState: (slot: number, state: string) => void;
  petRide: (slot: number) => void;
  petRename: (slot: number, name: string) => void;
  dropPet: (slot: number) => void;
  returnHome: () => void;

  autoEncount: () => boolean;
  setAutoEncount: (on: boolean) => void;
  setFlag: (key: string, on: boolean) => void;
  /** 文字型的脚本开关（`set 只打,灵兽`）：改的是外挂面板上的对应设定，脚本这次运行结束后改回；不认得的开关忽略 */
  setText?: (key: string, value: string) => void;
  /** 读 ASSA 开关现在的状态（set 能设的那些，如「自动清包」）；不认得的开关回 undefined。check 用它让脚本记下原设定、结束时恢复 */
  getFlag?: (key: string) => boolean | undefined;
  setLockPet: (name: string) => void;
  /** equip 要把道具栏里名字叫 name 的装备换到装备位 slot 上（换之前呼叫，这时装备位上还是原来的）：外挂记下原来的，脚本结束后换回来 */
  onEquip?: (slot: number, name: string) => void;
  /** 脚本停下了（跑完、出错、手动停止都走这里）：外挂把脚本改过的设定改回开跑前的值 */
  onStop?: () => void;
  /** 外挂把骑宠放下来出战了（set 骑宠出战，抓非 1 级宠的准备）：这期间 ride 不再骑上去，免得和它打架（头目战前的 ride） */
  stanceHeld?: () => boolean;
  sendChat: (text: string) => void;
  /** ASSA 面板的战后连补正在吃肉 / 放精灵：脚本 heal 先等它补完，免得两边同时补、连吃两块 */
  healBusy?: () => boolean;
  lastChat?: () => string;
  lastBattle?: () => { result: string; at: number } | null; // 最近一场战斗的结果（win / lose / escape …）与结束时间
  lostCount?: () => number; // 到现在为止人物一共战败了几场（check 战败次数 取「这次脚本开始之后」的差）
  quests?: () => { name: string; state: string; hint?: string }[];
  /** 寄放栏里的玛蕾菲雅等宠物（服务端 /petpool 回的 PetPool，最近一次的）：pool 是寄放栏第几只（从 1 起，petfetch 用）、成长率 体 腕 耐 敏 */
  poolPets?: () => { pool: number; name: string; level: number; alloc: number[]; custom: string; limit?: number }[];
  /** 脚本自己记下的小纸条（一键喂满记「脚本存进寄放的是哪些道具」，重跑、断线重登还认得）：按角色存在浏览器里 */
  loadMemo?: (key: string) => string | null;
  saveMemo?: (key: string, value: string) => void;
  log: (text: string, cls?: string) => void;
}

// 内置任务脚本的内容搬到 scripts/*.ts（按版本分档），这里照旧导出
export { BUILTIN_SCRIPTS } from "./scripts/index.ts";

/** WebAudio 清脆双音提示（抓到极品宠 / 脚本 beep 报警，无需外部音频文件） */
export function playAssaBeep(freq = 880) {
  try {
    const Ctx = (globalThis as unknown as { AudioContext?: typeof AudioContext; webkitAudioContext?: typeof AudioContext }).AudioContext
      ?? (globalThis as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctx) return;
    const ctx = new Ctx();
    const playTone = (start: number, f: number, dur: number) => {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = "triangle";
      osc.frequency.setValueAtTime(f, start);
      gain.gain.setValueAtTime(0.22, start); // 提示音音量：原 0.14，用户 2026-11-27 说好听但不容易听到，收敛地调大一档（约 +4 分贝）
      gain.gain.exponentialRampToValueAtTime(0.001, start + dur);
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(start);
      osc.stop(start + dur);
    };
    const now = ctx.currentTime;
    playTone(now, freq, 0.14);
    playTone(now + 0.16, freq * 1.25, 0.22);
    setTimeout(() => { ctx.close().catch(() => {}); }, 600);
  } catch { /* ignore in headless/node */ }
}

/** 宠物的等级上限：服务端写 0 = 不限（脚本里当 999，比任何关口都高） */
function petLimit(n: number | undefined): number {
  return n && n > 0 ? n : 999;
}

function cmpVal(a: number, op: string, b: number): boolean {
  switch (op.trim()) {
    case "=": case "==": return a === b;
    case "!=": case "<>": return a !== b;
    case ">": return a > b;
    case ">=": return a >= b;
    case "<": return a < b;
    case "<=": return a <= b;
    default: return false;
  }
}

/** 通配符 LIKE 匹配（支持 * 任意串、? 单字符；无通配符时回退为包含匹配） */
function matchWild(text: string, pat: string): boolean {
  const p = pat.trim();
  if (!p || p === "*" || p === "?") return true;
  if (!p.includes("*") && !p.includes("?")) return text.includes(p);
  let re = WILD_RE.get(p);
  if (!re) {
    // 每拍都会用同几个写法去比对（waitdlg、waitsay……）：编译一次存起来
    re = new RegExp(p.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*").replace(/\?/g, "."), "i");
    WILD_RE.set(p, re);
  }
  return re.test(text);
}
const WILD_RE = new Map<string, RegExp>();

/** 道具名比对：照 matchWild（包含 / 通配）；名字前面写 = 就要整个名字一模一样（例：「=项链」只认玛蕾菲雅喜欢的项链，不认「地灵项链」） */
function itemNameIs(name: string, spec: string): boolean {
  const t = spec.trim();
  return t.startsWith("=") ? name === t.slice(1).trim() : matchWild(name, t);
}

/** 宠物名比对：照 matchWild，改过名的（freeName）也认 */
function petNameIs(p: PetInfo, spec: string): boolean {
  return matchWild(p.name, spec) || (!!p.freeName && matchWild(p.freeName, spec));
}

/** 成长率四项（体 腕 耐 敏）的下标：petvar / poolvar / ifpet 成长点 共用 */
const ALLOC_ITEMS = ["体", "腕", "耐", "敏"];
/** 背包一共 15 格（slot 9 起） */
const BAG_CAP = 15;

/** 「保留1|保留2」这类用 | 隔开的名单 */
function splitBar(s: string): string[] {
  return s.split("|").map((x) => x.trim()).filter((x) => x);
}

/** 脚本里的标签（label 名 / 名:）→ 行号；大小写两种写法都存 */
function labelMap(lines: string[]): Map<string, number> {
  const labels = new Map<string, number>();
  lines.forEach((raw, idx) => {
    const t = raw.trim();
    let nm: string | null = null;
    if (t.toLowerCase().startsWith("label ")) nm = t.slice(6).trim();
    else if (t.endsWith(":") && !t.includes(" ")) nm = t.slice(0, -1).trim();
    if (nm !== null) { labels.set(nm, idx); labels.set(nm.toLowerCase(), idx); }
  });
  return labels;
}

/** 单坐标或区间匹配：支持 "14"、"10..20"、"10-20" */
function matchCoordSpec(spec: string, cur: number, resolveNum: (s: string) => number): boolean {
  const m = /^(-?\d+)\s*(?:\.\.|-)\s*(-?\d+)$/.exec(spec.trim());
  if (m) {
    const a = Number(m[1]), b = Number(m[2]);
    return cur >= Math.min(a, b) && cur <= Math.max(a, b);
  }
  return cur === resolveNum(spec);
}

function parseDir(s: string): number {
  const t = s.trim().toUpperCase();
  const map: Record<string, number> = {
    "0": 0, "1": 1, "2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7,
    "A": 0, "B": 1, "C": 2, "D": 3, "E": 4, "F": 5, "G": 6, "H": 7,
    "下": 0, "左下": 1, "左": 2, "左上": 3, "上": 4, "右上": 5, "右": 6, "右下": 7,
  };
  return map[t] ?? -1;
}

/** exchangeman.go 的 seqExNowEvent：进行中的委托"要不要放弃"窗口，脚本自动对话时一律答"否" */
const SEQ_EX_GIVE_UP = 232;

/** buy 在清单里最多往下走几层（分类 → 清单 → …） */
const PS_BUY_MAX_DEPTH = 3;

/** buy 在原版道具店样式的清单（24H 大厅的任务行商等）里的状态机：找项 → 进下一层 → 回传「第几项|1」→ 清单重开后看钱 / 背包有没有变 */
interface PsBuyState {
  name: string; // 要买的名字（包含比对）；数字行号时为空
  rowNo: number; // > 0：按行号买第一张表里的那一行
  left: number; // 还要买几件（清单里一次买一件）
  bought: number;
  wait: null | "enter" | "back" | "settle" | "buyplain"; // 刚回传了什么、在等新窗口；null = 手上有窗口可以看（buyplain：在清单里回传了「第几项|个数」）
  sentShop: S2CShopWindow | null; // 刚回传过的旧清单（客户端还没把它清掉时别再当新窗口）
  deadline: number;
  trail: number[]; // 进过的行号（要退回上一层时用）
  visited: Set<string>;
  lastRow: number;
  before: string; // 按「确定」前的钱 / 声望 / 背包
  steps: number;
}

const DIR_DELTA: [number, number][] = [[0, 1], [-1, 1], [-1, 0], [-1, -1], [0, -1], [1, -1], [1, 0], [1, 1]];
/** 脚本的方向（parseDir：0 下、2 左、4 上、6 右，DIR_DELTA）换成服务端 / 客户端的方向（MOVE：3 上、5 右、7 下、1 左）。
 *  以前直接把脚本方向送给 Turn，人物会朝错的方向（「上」变成右上），面向才算的东西（坐飞机、放在面前的宠物）就对不上 */
export function toServerDir(d: number): number {
  return (d + 7) % 8;
}

export class AssaScriptEngine {
  private env: ScriptEnv;
  private lines: string[] = [];
  private labels = new Map<string, number>();
  private callStack: number[] = [];
  private vars = new Map<string, number>();
  // 文字变量：脚本开头的设定（例如 let 奖励=问我、let 奖励=浦鲁德），if 用 = / != 比对，右边可用 | 列几个说法
  private svars = new Map<string, string>();

  running = false;
  paused = false;
  pc = 0;
  status = "已停止";

  private inEndHook = false;
  private waitUntil = 0;
  /** 暂停（手动、pause、waituser）或战斗开始的时间：这段时间不算进各种等待的期限，回来时一起顺延（shiftDeadlines） */
  private frozenAt = 0;
  private waitWalk: [number, number] | null = null;
  private waitWalkDeadline = 0;
  private waitWalkLastPos: [number, number] | null = null;
  private waitWalkNearAt = 0; // 走到目标旁边 1 格、停住的时间（目标格走不上去时用）
  private waitWalkSoft = false; // talk 先靠近一格：走不到就算了（不报错、不跳 .err.）
  private waitMap: { floor: number; deadline: number; failJump: string; anyChangeFrom?: number; entryFrom?: number } | null = null;
  private waitPos: { xSpec: string; ySpec: string; radius?: number; deadline: number; failJump: string } | null = null;
  private waitDlg: { keyword: string; deadline: number; failJump: string } | null = null;
  private dlgAuto: {
    confirm: "YES" | "OK" | "NO";
    deadline: number;
    failJump: string;
    seenAny: boolean;
    steps: number;
    lastKey: string;
    closedAt: number;
  } | null = null;
  private waitSay: { keyword: string; deadline: number; failJump: string } | null = null;
  // waituser：脚本停下来让玩家自己在对话框里选（选奖励、选宠物……）。玩家跟 NPC 的对话框出现过又关掉、或点「续跑」就接着跑
  private waitUser: { prompt: string; seenDlg: boolean; closedAt: number } | null = null;
  // heal：打头目前 / 输了重打前把人物和出战宠补到血线（先放补血精灵，没有或气不够再吃肉）
  private healSt: { pct: number; steps: number } | null = null;
  // buy 的进度（见 PsBuyState）
  private psBuy: PsBuyState | null = null;
  // talk 在距离 2 时先靠近一格的那一行（走过一次就别再走：目标格走不上去时直接发话）
  private softApproachPc = -1;
  // 脚本存进随身寄放的道具（名字 → 件数，stashbag 记，unstashbag / itemfetch 销）；存在 env.saveMemo 里，重跑还在
  private stashRec: Record<string, number> = {};
  // stashbag / unstashbag / itemfetch 一件一件送指令的进度（每条指令之间等一下，等服务端办完再数背包）
  private job: { kind: "store" | "fetch" | "drop"; steps: { name: string; n: number; before: number }[]; i: number; nextAt: number; keep: string[]; setLeft: boolean; norec?: boolean; tries?: number; left?: number } | null = null;
  // runscript：跑另一套内置脚本时，上一层脚本（行、标签、call 栈、行号）存在这里，那一套 end / 跑到尾就回到这一层
  private frames: { lines: string[]; labels: Map<string, number>; callStack: number[]; pc: number; inEndHook: boolean; title: string }[] = [];
  private frameTitle = "";
  // poolinfo：等服务端回一行寄放现况（暗号对得上才算这一次的回答）
  private poolQ: { token: number; deadline: number } | null = null;
  private poolSeq = 0;
  // 平时看到的出战宠、骑宠（战斗外记下）：倒下后服务端会把它放回休息、血剩 1（原版 BATTLE_Exit / 落马），heal 要认得它们
  private outPets: { battle: { slot: number; name: string } | null; ride: { slot: number; name: string } | null } = { battle: null, ride: null };
  private timer: BgTimer | null = null;

  constructor(env: ScriptEnv) {
    this.env = env;
  }

  private memoKey(): string { return `stash:${this.env.status()?.name ?? ""}`; }
  private saveRec() {
    for (const k of Object.keys(this.stashRec)) if (!(this.stashRec[k] > 0)) delete this.stashRec[k];
    this.env.saveMemo?.(this.memoKey(), JSON.stringify(this.stashRec));
  }
  /** 脚本存在寄放里、还没取回的道具一共几件 */
  private stashTotal(): number { return Object.values(this.stashRec).reduce((a, b) => a + b, 0); }
  /** 背包（slot 9 起）里的道具 */
  private bagItems(): InvItem[] { return this.env.inv().filter((it) => it.slot >= 9); }
  /** 背包还空着几格 */
  private bagFree(): number { return Math.max(0, BAG_CAP - this.bagItems().length); }
  /** 背包里名字一模一样的道具有几格 */
  private bagCount(name: string): number { return this.bagItems().filter((it) => it.name === name).length; }
  private isKept(name: string, keep: string[]): boolean { return keep.some((k) => itemNameIs(name, k)); }
  /** 背包里名字对不上「保留」的道具 */
  private bagNotKept(keep: string[]): InvItem[] { return this.bagItems().filter((it) => !this.isKept(it.name, keep)); }

  /** 脚本正在 heal（ASSA 面板看到就不另外战后补血，免得两边同时吃肉） */
  get healing(): boolean { return this.running && this.healSt !== null; }

  /** 清掉所有等待中的状态（start / stop / 断线重连跳 .log. 共用） */
  private resetWaits() {
    this.waitUntil = 0;
    this.frozenAt = 0;
    this.waitWalk = null;
    this.waitWalkDeadline = 0;
    this.waitWalkLastPos = null;
    this.waitWalkNearAt = 0;
    this.waitWalkSoft = false;
    this.waitMap = null;
    this.waitPos = null;
    this.waitDlg = null;
    this.dlgAuto = null;
    this.waitSay = null;
    this.waitUser = null;
    this.healSt = null;
    this.psBuy = null;
    this.softApproachPc = -1;
  }

  /** 把等待中的期限一起往后顺延 dt 毫秒（暂停、战斗耗掉的时间不算超时） */
  private shiftDeadlines(dt: number) {
    if (dt <= 0) return;
    if (this.waitUntil > 0) this.waitUntil += dt;
    if (this.waitMap) this.waitMap.deadline += dt;
    if (this.waitPos) this.waitPos.deadline += dt;
    if (this.waitDlg) this.waitDlg.deadline += dt;
    if (this.dlgAuto) this.dlgAuto.deadline += dt;
    if (this.waitSay) this.waitSay.deadline += dt;
    if (this.waitWalkDeadline > 0) this.waitWalkDeadline += dt;
    if (this.psBuy) this.psBuy.deadline += dt;
    if (this.poolQ) this.poolQ.deadline += dt;
  }

  /** 第几次开跑（每次 start 加一）：外挂靠它认「这次脚本运行」，脚本改过的面板设定在这次运行结束后还原 */
  runSeq = 0;

  start(source: string) {
    this.runSeq++;
    // 共用片段（call @boss_on 这类）接在脚本尾巴；用到不存在的片段就报错不开跑
    const ex = expandSnippets(source);
    if (ex.missing.length) {
      this.stop(`用到不存在的共用片段 ${ex.missing.join("、")}，没有开跑`);
      return;
    }
    this.lines = ex.text.split(/\r?\n/);
    this.labels = labelMap(this.lines);
    this.frames = [];
    this.frameTitle = "";
    this.poolQ = null;
    this.callStack = [];
    this.vars.clear();
    this.svars.clear();
    this.resetWaits();
    this.job = null;
    this.stashRec = {};
    try { this.stashRec = JSON.parse(this.env.loadMemo?.(this.memoKey()) ?? "{}") ?? {}; } catch { this.stashRec = {}; }
    this.lastTalkAt = 0;
    this.lostBase = this.lostNow(); // check 战败次数 从这次开跑算起
    this.eoLostSeen = this.lostBase;
    this.outPets = { battle: null, ride: null };
    this.notePets();
    this.running = true;
    this.paused = false;
    this.inEndHook = false;
    this.pc = 0;
    this.status = "运行中...";
    this.env.log("ASSA 脚本开始运行", "gold");
    if (this.timer !== null) bgClearTimer(this.timer);
    this.timer = bgSetInterval(() => this.tick(), 120);
  }

  pause() {
    if (this.running && !this.paused) {
      this.paused = true;
      this.status = "已暂停（点击续跑继续）";
      this.env.log("ASSA 脚本已暂停", "muted");
    }
  }

  resume() {
    if (this.running && this.paused) {
      this.paused = false;
      this.waitUser = null; // 停下来等玩家自己选时，点「续跑」= 选好了
      this.status = "续跑中...";
      this.env.log("ASSA 脚本恢复继续运行", "gold");
    }
  }

  /** 断线重登/状态恢复回调：若脚本定义了 .log. 保留标签则自动跳入恢复分支 */
  onReconnect() {
    if (!this.running) return;
    if (this.hasLabel(".log.")) {
      // 断线前走到一半的旧状态（上一个位置、超时期限、补血、delay）全部清掉，不然 .log. 后第一个 walkpos 会马上判超时
      this.resetWaits();
      this.jump(".log.");
      this.env.log("ASSA 脚本触发 .log. 断线重连恢复标签", "gold");
    }
  }

  /** 这次脚本运行设过「够数停遇敌」（服务端 /eo stopitem）：脚本停下时要取消，不然下次自己挂机打到那个数也会被停 */
  private stopItemSet = false;

  stop(reason = "已停止") {
    if (this.stopItemSet) { this.stopItemSet = false; this.env.sendChat("/eo stopitem off"); }
    this.running = false;
    this.paused = false;
    this.resetWaits();
    this.status = reason;
    if (this.timer !== null) { bgClearTimer(this.timer); this.timer = null; }
    this.env.log(`ASSA 脚本${reason}`, "muted");
    this.env.onStop?.();
  }

  private hasLabel(name: string): boolean {
    const t = name.trim();
    return this.labels.has(t) || this.labels.has(t.toLowerCase());
  }

  private jump(target: string) {
    const t = target.trim();
    if (!t) return;
    if (t.startsWith("+") || t.startsWith("-")) {
      this.pc = Math.max(0, Math.min(this.lines.length, this.pc - 1 + Number(t)));
    } else if (this.labels.has(t)) {
      this.pc = this.labels.get(t)! + 1;
    } else if (this.labels.has(t.toLowerCase())) {
      this.pc = this.labels.get(t.toLowerCase())! + 1;
    }
  }

  private jumpOrErr(failJump: string) {
    if (failJump && this.hasLabel(failJump)) {
      this.jump(failJump);
    } else if (failJump && (failJump.startsWith("+") || failJump.startsWith("-"))) {
      this.jump(failJump);
    } else if (this.hasLabel(".err.")) {
      this.jump(".err.");
    } else {
      // 未定义目标失败标签与 .err. 时直接报错停在故障行，绝不静默穿透打印假成功！
      this.stop("等待超时/条件失败（未定义错误跳转标签）");
    }
  }

  private finishScript(reason = "执行完毕") {
    if (!this.inEndHook && this.hasLabel(".end.")) {
      this.inEndHook = true;
      this.jump(".end.");
      return;
    }
    if (this.frames.length > 0) { this.popFrame(); return; } // runscript 跑的那一套完了：回上一层接着走（不是整个停下）
    this.stop(reason);
  }

  /** runscript 跑的那一套结束：恢复上一层脚本（行、标签、call 栈、runscript 的下一行） */
  private popFrame() {
    const f = this.frames.pop()!;
    this.env.log(`[脚本] 「${this.frameTitle}」跑完了，回到上一层脚本接着走`, "muted");
    this.lines = f.lines;
    this.labels = f.labels;
    this.callStack = f.callStack;
    this.pc = f.pc;
    this.inEndHook = f.inEndHook;
    this.frameTitle = f.title;
  }

  private resolveNum(tok: string): number {
    const t = tok.trim();
    if (this.vars.has(t)) return this.vars.get(t)!;
    return Number(t) || 0;
  }

  private evalExpr(expr: string): number {
    const m = /^(.+?)\s*([+\-*/])\s*(.+)$/.exec(expr.trim());
    if (m) {
      const a = this.resolveNum(m[1]), b = this.resolveNum(m[3]);
      switch (m[2]) {
        case "+": return a + b;
        case "-": return a - b;
        case "*": return a * b;
        case "/": return b !== 0 ? Math.trunc(a / b) : 0;
      }
    }
    return this.resolveNum(expr);
  }

  private findBagItems(spec: string): InvItem[] {
    const bag = this.bagItems();
    const t = spec.trim();
    // 范围格式 "1-5" 或单格 "3"（ASSA 习惯 1..45 背包位）
    const rng = /^(\d+)-(\d+)$/.exec(t);
    if (rng) {
      const a = Number(rng[1]) + 8, b = Number(rng[2]) + 8;
      return bag.filter((it) => it.slot >= a && it.slot <= b);
    }
    if (/^\d+$/.test(t)) {
      const sl = Number(t) + 8;
      return bag.filter((it) => it.slot === sl);
    }
    const kw = t.startsWith("?") && !t.includes("*") ? t.slice(1) : t;
    return bag.filter((it) => itemNameIs(it.name, kw));
  }

  /** 变量的文字值：文字变量照填的字，数字变量转成字，都不是就当字面上的字 */
  private strVal(tok: string): string {
    const t = tok.trim();
    if (this.svars.has(t)) return this.svars.get(t)!;
    if (this.vars.has(t)) return String(this.vars.get(t));
    return t;
  }

  /** let / dim 赋值：右边是数字、算式或数字变量就照旧算成数字；其余（例如「问我」「浦鲁德」）存成文字 */
  private assignVar(k: string, rhs: string) {
    const r = rhs.trim();
    if (this.svars.has(r)) {
      this.svars.set(k, this.svars.get(r)!);
      this.vars.delete(k);
      return;
    }
    const numeric = r === "" || /^-?\d+(\.\d+)?$/.test(r) || this.vars.has(r) || /^(.+?)\s*([+\-*/])\s*(.+)$/.test(r);
    if (numeric) {
      this.vars.set(k, this.evalExpr(r));
      this.svars.delete(k);
    } else {
      this.svars.set(k, r);
      this.vars.delete(k);
    }
  }

  /** 宠物栏里按写法找一只宠物：「宠名」= 第一只这个名字的；「#3」= 第 3 格（从 1 起，可以写变量 #ms）；「宠名#3」= 第 3 格、而且名字对得上才算（不是这只宠物就当没有）。
   *  同时有好几只玛蕾菲雅时要指定喂哪一只，只能写格位 */
  private petBySpec(spec: string): PetInfo | undefined {
    const t = spec.trim();
    const m = /^(.*)#(.+)$/.exec(t);
    if (m) {
      const slot = this.resolveNum(m[2]) - 1;
      const p = this.env.pets().find((x) => (x.slot ?? 0) === slot);
      return p && (!m[1] || petNameIs(p, m[1])) ? p : undefined;
    }
    return this.env.pets().find((p) => petNameIs(p, t));
  }

  /** 栏位参数：写数字或变量就是它的值；写宠物名就是宠物栏里第一只这个名字的宠物的格号 + 1（useitem 的目标、chpet 的栏位）；宠物栏里没有这只宠物回 null */
  private petNumArg(tok: string): number | null {
    if (/^-?\d+$/.test(tok) || this.vars.has(tok)) return this.resolveNum(tok);
    const pet = this.env.pets().find((p) => petNameIs(p, tok));
    return pet ? (pet.slot ?? 0) + 1 : null;
  }

  /** 战斗外记下现在的出战宠、骑宠（只在看得到时更新：倒下变休息后还记得是哪一只） */
  private notePets() {
    for (const p of this.env.pets()) {
      if (p.state === "battle") this.outPets.battle = { slot: p.slot ?? 0, name: p.name };
      else if (p.state === "ride") this.outPets.ride = { slot: p.slot ?? 0, name: p.name };
    }
  }

  /** heal 的一步：人物、出战宠、骑宠谁低于血线就补谁（补血精灵优先，滋润能补宠物；没有就吃肉；上一场倒下被放回休息的出战宠先叫回来、落马的骑宠也补）。补了回 true，补完或没东西可补回 false */
  private healStep(): boolean {
    const hs = this.healSt;
    if (!hs) return false;
    if (++hs.steps > 30) return false;
    const st = this.env.status();
    const inv = this.env.inv();
    const mp = st?.mp ?? 0;
    const low = (hp: number, max: number) => max > 0 && hp > 0 && (hp / max) * 100 < hs.pct;
    const use = (forPet: boolean, target: number) => {
      const h = pickFieldHeal(inv, mp, forPet);
      if (!h) return false;
      if (h.kind === "magic") this.env.useMagic(h.it.slot, target); else this.env.useItem(h.it.slot, target);
      return true;
    };
    if (st && low(st.hp, st.maxHp) && use(false, 0)) return true;
    const pets = this.env.pets();
    // 出战宠在上一场倒下（休息、血剩 1）而现在没有别的出战宠：先叫它回来出战，下一拍再补它的血
    const ob = this.outPets.battle;
    const fainted = ob && pets.find((p) => (p.slot ?? 0) === ob.slot && p.name === ob.name && p.state === "rest" && p.hp <= 1);
    if (fainted && !pets.some((p) => p.state === "battle")) {
      this.env.petState(ob.slot, "battle");
      return true;
    }
    // 骑宠倒下会落马（休息）：没在骑别的就照样补它，接下来的 ride 才不会骑上 1 滴血的
    const or = this.outPets.ride;
    const riding = pets.some((p) => p.state === "ride");
    for (const p of pets) {
      const fell = !riding && !!or && (p.slot ?? 0) === or.slot && p.name === or.name && p.state === "rest";
      if ((p.state !== "battle" && p.state !== "ride" && !fell) || !low(p.hp, p.maxHp)) continue;
      if (use(true, (p.slot ?? 0) + 1)) return true;
    }
    if ((st && low(st.hp, st.maxHp)) && hs.steps === 1) {
      this.env.log("[脚本] 血不满，但身上没有补血精灵（或气不够）也没有肉可吃", "warn");
    }
    return false;
  }

  /** 现在开着的窗口的文字（旧式 NPC 窗、道具店；waitdlg、ifdlg、check 对话 比对关键字用）；没有窗口回 null */
  private winText(): string | null {
    const nw = this.env.currentNpcWin();
    if (nw) return nw.text;
    const sw = this.env.currentShopWin();
    if (sw) return `${sw.title}\n${sw.msg}\n${sw.main}`;
    return null;
  }

  // ---------------------------------------------------------------- buy：原版道具店样式的清单（24H 大厅的单机 NPC：任务行商等）

  /** 钱、声望、点券、背包的签名：按「确定」前后一比，就知道成交了没有（背包满、钱不够时服务端照样重开表，窗口看不出来） */
  private walletSig(): string {
    const st = this.env.status();
    return [this.env.gold(), st?.fame ?? 0, st?.vouchers ?? 0, this.env.inv().map((it) => `${it.slot}:${it.id}:${it.pile}`).join(",")].join("|");
  }

  /** buy 收尾：印一行结果，窗口留着（旧式道具店成交后也是留着清单，脚本后面自己 button 0 / 离开） */
  private psBuyEnd(now: number, ok: boolean, why: string) {
    const b = this.psBuy!;
    this.psBuy = null;
    this.waitUntil = now + 250;
    const what = b.name || `第 ${b.rowNo} 行`;
    if (ok) this.env.log(`[脚本] buy「${what}」成交 ${b.bought} 件`, "gold");
    else {
      const chat = this.env.lastChat?.() ?? "";
      this.env.log(`[脚本] buy「${what}」没买成：${why}${chat ? `（聊天栏：${chat.length > 60 ? chat.slice(0, 60) + "…" : chat}）` : ""}`, "warn");
    }
  }

  /** buy 推进一步（tick 里 psBuy 不是空时每拍调用；清单还没来就等到期限） */
  private psBuyStep(now: number) {
    const b = this.psBuy!;
    let sw = this.env.currentShopWin();
    if (sw && sw === b.sentShop) sw = null; // 刚回传过的旧清单，客户端还没清掉
    if (sw && sw.mode === "buy" && sw.plain) { this.psBuyShopStep(now, sw); return; }
    // 没有可看的清单：等到期限，到了按刚才回传了什么给原因（成交后清单没再开就看钱 / 背包）
    if (now < b.deadline) return;
    switch (b.wait) {
      case "settle": this.psBuySettle(now); return;
      case "enter": case "back": this.psBuyEnd(now, false, "进 / 退一层后没有收到新的清单"); return;
      case "buyplain": this.psBuyEnd(now, false, "选了那一项，清单却没有重开"); return;
      default: this.psBuyEnd(now, false, "购买窗口不见了"); return;
    }
  }

  /** 成交后清单重开了：看钱 / 声望 / 背包变了没有。变了 = 成交一件，还有没买完的接着买 */
  private psBuySettle(now: number) {
    const b = this.psBuy!;
    if (this.walletSig() === b.before) { this.psBuyEnd(now, false, "买了之后钱、声望、背包都没变（钱不够、背包满、版本没到……）"); return; }
    b.bought++;
    b.left--;
    if (b.left > 0) { b.wait = null; b.deadline = now + 4000; return; }
    this.psBuyEnd(now, true, "");
  }

  /** buy 手上是一张原版道具店样式的清单（单机 NPC 买道具的窗口：任务行商、素材行商的清单等）：
   *  在清单里按名字找一项（包含比对，同旧式 buy；数字 = 第几项）→ 直接回传「第几项|1」（数量窗、确认窗是给真人点的，脚本不经过它们；一次买一件，qty 件就重复 qty 次）
   *  → 清单重开后比对钱 / 声望 / 背包。这一张里没有 → 往下一层（分类行）找，找不到按「0」退回上一层换下一类，最上一层就失败。
   *  锁住的项（版本未到、没去过）、钱不够、背包满：不卡死，印原因，脚本接着往下，由后面的 ifitem 判断 */
  private psBuyShopStep(now: number, sw: S2CShopWindow) {
    const b = this.psBuy!;
    const send = (data: string, wait: PsBuyState["wait"], ms = 4000) => {
      this.env.replyShop(sw, data);
      b.sentShop = sw;
      b.wait = wait;
      b.deadline = now + ms;
      this.waitUntil = now + 250;
    };
    switch (b.wait) {
      case "buyplain": b.wait = "settle"; b.deadline = now + 500; b.sentShop = null; return; // 清单重开了，等背包的更新送到
      case "settle": if (now < b.deadline) return; this.psBuySettle(now); return;
      case "enter": b.trail.push(b.lastRow); break;
      default: break;
    }
    b.wait = null;
    if (++b.steps > 40) { this.psBuyEnd(now, false, "来回找了太多步，放弃"); return; }
    // 锁住的原因：旧写法在 state 里；单机清单的说明区第一行是版本行（「版本 X，未达到。」），其他原因写在第二行
    const why = (it: S2CShopWindow["items"][number]) => {
      if (it.state) return it.state;
      const ls = it.info.split("\n").map((l) => l.trim()).filter((l) => l);
      if (ls[0]?.includes("未达到")) return ls[0];
      return ls[1] ?? "不能买";
    };
    const needAsk = (it: S2CShopWindow["items"][number]) => `「${it.name}」要先确认（交宠物或花点券的兑换），脚本不替玩家决定`;
    if (b.rowNo > 0) {
      const it = sw.items[b.rowNo - 1];
      if (!it) { this.psBuyEnd(now, false, `清单里没有第 ${b.rowNo} 项`); return; }
      if (it.sealed) { this.psBuyEnd(now, false, `第 ${b.rowNo} 项（${it.name}）被锁住：${why(it)}`); return; }
      if (it.act === "deal") { this.psBuyEnd(now, false, needAsk(it)); return; }
      if (it.act === "enter") { this.psBuyEnd(now, false, `第 ${b.rowNo} 项（${it.name}）是进下一层，请写货品名字`); return; }
      b.lastRow = b.rowNo - 1;
      b.before = this.walletSig();
      send(`${b.rowNo}|1`, "buyplain");
      return;
    }
    const hits = sw.items.map((it, i) => (it.name.includes(b.name) ? i : -1)).filter((i) => i >= 0);
    const isGoods = (i: number) => !sw.items[i].act; // 分类行（act = enter）与要确认的兑换（act = deal）不是脚本能直接买的货
    const buyHit = hits.find((i) => !sw.items[i].sealed && isGoods(i));
    if (buyHit !== undefined) {
      b.lastRow = buyHit;
      b.before = this.walletSig();
      send(`${buyHit + 1}|1`, "buyplain");
      return;
    }
    const lockedHit = hits.find((i) => isGoods(i));
    if (lockedHit !== undefined) { const it = sw.items[lockedHit]; this.psBuyEnd(now, false, `「${it.name}」被锁住：${why(it)}`); return; }
    const dealHit = hits.find((i) => sw.items[i].act === "deal");
    if (dealHit !== undefined) { this.psBuyEnd(now, false, needAsk(sw.items[dealHit])); return; }
    // 这一层没有这个货：往下一层找（分类行：素材行商的分组），都找完了退回上一层换一个分类
    if (b.trail.length < PS_BUY_MAX_DEPTH) {
      const path = b.trail.join(",");
      const cats = sw.items.map((it, i) => (it.act === "enter" && !it.sealed && !b.visited.has(`${path}/${i}`) ? i : -1)).filter((i) => i >= 0);
      if (cats.length) {
        const pick = cats.find((i) => hits.includes(i)) ?? cats[0];
        b.visited.add(`${path}/${pick}`);
        b.lastRow = pick;
        send(`${pick + 1}|1`, "enter");
        return;
      }
    }
    if (b.trail.length > 0 && !sw.sellOnly) { b.trail.pop(); send("0", "back"); return; }
    this.psBuyEnd(now, false, `「${sw.title || "这张清单"}」里找不到「${b.name}」（版本没到的行商不卖，或名字不对）`);
  }

  /** 停下来等玩家自己操作：对话框出现过、又关掉 1 秒后接着跑（点「续跑」也会接着跑，见 resume） */
  private pollWaitUser(now: number) {
    const wu = this.waitUser;
    if (!wu) return;
    if (this.env.isBattle()) return;
    const open = !!(this.env.currentNpcWin() || this.env.currentShopWin());
    if (open) {
      wu.seenDlg = true;
      wu.closedAt = 0;
      return;
    }
    if (!wu.seenDlg) return;
    if (wu.closedAt === 0) { wu.closedAt = now; return; }
    if (now - wu.closedAt < 1000) return; // 多页对话换页之间会有一下没有窗口
    this.waitUser = null;
    this.paused = false;
    this.status = "对话框已关掉，接着跑...";
    this.env.log("ASSA 脚本：看到你关掉对话框了，接着跑", "gold");
  }

  /** 这次脚本开跑时人物已经战败过的场数（check 战败次数 的起点） */
  private lostBase = 0;
  /** 上一次 eo / stopeo 的时候人物一共战败了几场；之后又战败过，客户端记的「原地遇敌开着」就不可信了（服务端战败时关掉它不通知） */
  private eoLostSeen = 0;
  private lostNow(): number { return this.env.lostCount?.() ?? 0; }
  private eoDesynced(): boolean { return this.lostNow() > this.eoLostSeen; }
  /** 上一次 talk 的时间（iflost 只认这之后结束的战斗） */
  private lastTalkAt = 0;

  /** 单步调度（支持直接在 Node 单元测试中手动调用 tick(now)） */
  tick(now = Date.now()) {
    if (!this.running) return;
    if (this.paused) {
      // 暂停期间等待的期限停表（手动暂停太久，续跑第一拍不能判超时）
      if (this.frozenAt === 0) this.frozenAt = now;
      if (this.waitUser) this.pollWaitUser(now);
      return;
    }
    if (this.env.isBattle()) {
      // 战斗期间暂停超时时钟；但允许当前行是 iffight 时立即执行战斗分支跳转！
      if (this.frozenAt === 0) this.frozenAt = now;
      if (this.pc < this.lines.length) {
        let peek = this.pc;
        while (peek < this.lines.length) {
          const r = this.lines[peek].trim();
          if (!r || r.startsWith("'") || r.startsWith(";") || r.startsWith("//") || r.toLowerCase().startsWith("label ") || (r.endsWith(":") && !r.includes(" "))) {
            peek++;
            continue;
          }
          if (r.toLowerCase().startsWith("iffight ")) {
            const target = r.slice(8).trim().split(/[,，]/)[0]?.trim() ?? "";
            this.pc = peek + 1;
            if (target) this.jump(target);
          }
          break;
        }
      }
      return;
    }
    this.notePets();
    // 刚续跑 / 刚打完：把暂停、战斗的耗时顺延到全部等待期限上，避免误判窗口 / 切图超时
    if (this.frozenAt > 0) {
      this.shiftDeadlines(now - this.frozenAt);
      this.frozenAt = 0;
    }
    if (now < this.waitUntil) return;

    // 寄放道具：一个名字一条指令，每条之后等 1.5 秒；全送完之后数背包记账（存进去几件、取回几件），stash_left 说还剩多少没办完
    if (this.job) {
      const j = this.job;
      if (now < j.nextAt) return;
      if (j.kind === "drop") {
        // dropbag：背包里名字对不上「保留」的一件一件丢到地上（身边八格被刚丢的东西占着时，丢不出去，等几秒再丢，等了十几次还丢不出去就算了）
        const rest = this.bagNotKept(j.keep);
        if (rest.length === 0 || (j.tries ?? 0) > 12) { this.job = null; this.vars.set("stash_left", rest.length); return; }
        if (j.left !== undefined && rest.length >= j.left) j.tries = (j.tries ?? 0) + 1; else j.tries = 0;
        j.left = rest.length;
        this.env.dropItem(rest[0].slot);
        j.nextAt = now + ((j.tries ?? 0) > 0 ? 4000 : 700);
        return;
      }
      if (j.i < j.steps.length) {
        const st = j.steps[j.i++];
        st.before = this.bagCount(st.name);
        this.env.sendChat(j.kind === "store" ? `/itemstore ${st.name}` : `/itemfetch ${st.name}${st.n > 0 ? ` ${st.n}` : ""}`);
        j.nextAt = now + 1500;
        return;
      }
      this.job = null;
      for (const st of j.steps) {
        const after = this.bagCount(st.name);
        if (j.kind === "store") { const done = st.before - after; if (done > 0 && !j.norec) this.stashRec[st.name] = (this.stashRec[st.name] ?? 0) + done; }
        else if (st.name in this.stashRec) { const got = after - st.before; if (got > 0) this.stashRec[st.name] -= got; }
      }
      this.saveRec();
      if (j.setLeft) {
        const left = j.kind === "store"
          ? this.bagNotKept(j.keep).length
          : this.stashTotal();
        this.vars.set("stash_left", left);
      }
    }

    // poolinfo：等服务端回「道具寄放 已存/上限 件，宠物寄放 已存/上限 只。（#暗号）」（/poolinfo 的一行系统讯息）；等不到就都存 -1
    if (this.poolQ) {
      const m = /道具寄放 (\d+)\/(\d+) 件，宠物寄放 (\d+)\/(\d+) 只。.*#(\d+)/.exec(this.env.lastChat?.() ?? "");
      if (m && Number(m[5]) === this.poolQ.token) {
        this.poolQ = null;
        ["pool_items", "pool_items_max", "pool_pets", "pool_pets_max"].forEach((k, i) => this.vars.set(k, Number(m[i + 1])));
      } else if (now >= this.poolQ.deadline) {
        this.poolQ = null;
      } else {
        return;
      }
    }

    // 等待切图完成（支持指定目标楼层，或 chmap 等待离开原楼层）
    if (this.waitMap) {
      const curFl = this.env.floor();
      const { entryFrom, anyChangeFrom, floor } = this.waitMap;
      const [px, py] = this.env.pos();
      const reachedPlainTile = this.waitWalk?.[0] === px && this.waitWalk[1] === py && this.env.plainWalkable?.(px, py) && !this.env.isMoving();
      const done = entryFrom !== undefined ? this.env.floorEntry?.() !== entryFrom || reachedPlainTile
        : anyChangeFrom !== undefined ? curFl !== anyChangeFrom : curFl === floor;
      if (done) {
        this.waitMap = null;
        this.waitWalk = null;
      } else if (now >= this.waitMap.deadline) {
        const fj = this.waitMap.failJump;
        this.waitMap = null;
        this.waitWalk = null;
        this.jumpOrErr(fj);
      } else {
        if (this.waitWalk && !this.env.isMoving()) this.env.walkTo(this.waitWalk[0], this.waitWalk[1], entryFrom !== undefined);
        return;
      }
    }

    // 等待抵达指定坐标或坐标范围
    if (this.waitPos) {
      const [px, py] = this.env.pos();
      const ok = this.waitPos.radius !== undefined
        ? Math.max(Math.abs(px - this.resolveNum(this.waitPos.xSpec)), Math.abs(py - this.resolveNum(this.waitPos.ySpec))) <= this.waitPos.radius
        : matchCoordSpec(this.waitPos.xSpec, px, (s) => this.resolveNum(s)) && matchCoordSpec(this.waitPos.ySpec, py, (s) => this.resolveNum(s));
      if (ok) {
        this.waitPos = null;
      } else if (now >= this.waitPos.deadline) {
        const fj = this.waitPos.failJump;
        this.waitPos = null;
        this.jumpOrErr(fj);
      } else {
        return;
      }
    }

    // 等待 NPC 弹窗出现（支持 * / ? 通配符）
    if (this.waitDlg) {
      const txt = this.winText();
      const kw = this.waitDlg.keyword;
      const matched = txt !== null && matchWild(txt, kw);
      if (matched) {
        this.waitDlg = null;
      } else if (now >= this.waitDlg.deadline) {
        const fj = this.waitDlg.failJump;
        this.waitDlg = null;
        this.jumpOrErr(fj);
      } else {
        return;
      }
    }

    // buy 的多步流程（找项、进下一层、回传、看钱 / 背包）
    if (this.psBuy) {
      this.psBuyStep(now);
      return;
    }

    // 智能多页对话自动推进（支持 ExChangeMan 的 BtnNext→BtnYesNo→BtnNext→BtnOK 全流程，并自动避开放弃任务陷阱）
    if (this.dlgAuto) {
      const da = this.dlgAuto;
      const nw = this.env.currentNpcWin();
      if (nw) {
        da.seenAny = true;
        da.closedAt = 0;
        const winKey = `${nw.id}:${nw.seq}:${nw.buttons}:${nw.text.slice(0, 32)}`;
        if (winKey !== da.lastKey) {
          da.lastKey = winKey;
          da.steps++;
          let btn = 1;
          const b = nw.buttons || 1;
          // 任务进行中再找派任务的人，服务端送的是"要不要放弃委托"窗口（exchangeman.go seqExNowEvent = 232）：一律按"否"。
          // 用窗口编号认，比认文字可靠（各任务的问法都不一样："还是不行吗？""怎么样都没办法吗？"……）
          const isAbandonTrap = (b & 8) !== 0 && (nw.seq === SEQ_EX_GIVE_UP || /是不是不太可能|放弃任务|取消任务|不再帮忙|要放弃/.test(nw.text));
          if ((b & 32) !== 0) {
            btn = 32; // BtnNext：先翻下一页
          } else if ((b & 4) !== 0) {
            if (isAbandonTrap || (da.confirm === "NO" && (b & 8) !== 0)) btn = 8; // BtnNo：防误放弃
            else btn = 4; // BtnYes：确认接取/交付/传送/挑战
          } else if ((b & 1) !== 0) {
            btn = 1; // BtnOK
          } else if ((b & 2) !== 0) {
            btn = 2; // BtnCancel
          }
          this.env.replyNpc(nw, btn, "");
          da.deadline = now + 3000;
          if (da.steps >= 16) {
            this.dlgAuto = null;
          } else {
            this.waitUntil = now + 180;
            return;
          }
        } else if (now >= da.deadline) {
          this.dlgAuto = null;
        } else {
          return;
        }
      } else if (da.seenAny) {
        if (da.closedAt === 0) {
          da.closedAt = now;
          return;
        }
        if (now - da.closedAt >= 180) {
          this.dlgAuto = null;
        } else {
          return;
        }
      } else if (now >= da.deadline) {
        const fj = da.failJump;
        this.dlgAuto = null;
        if (fj && fj.toLowerCase() !== "none") {
          this.jumpOrErr(fj);
          return;
        }
      } else {
        return;
      }
    }

    // 等待聊天/系统提示关键字
    if (this.waitSay) {
      const last = this.env.lastChat?.() ?? "";
      if (last && matchWild(last, this.waitSay.keyword)) {
        this.waitSay = null;
      } else if (now >= this.waitSay.deadline) {
        const fj = this.waitSay.failJump;
        this.waitSay = null;
        this.jumpOrErr(fj);
      } else {
        return;
      }
    }

    // 补血：一次放一个精灵或吃一块肉，等 500ms 再看，补到血线或没东西可补为止
    if (this.healSt) {
      if (this.env.healBusy?.()) { this.waitUntil = now + 300; return; } // 面板的战后连补还在吃：等它补完再看血线
      if (this.healStep()) {
        this.waitUntil = now + 500;
        return;
      }
      this.healSt = null;
    }

    // 等待寻路抵达（附 15 秒无位移超时，避免不可达坐标死循环重走）
    if (this.waitWalk) {
      const [px, py] = this.env.pos();
      if (px === this.waitWalk[0] && py === this.waitWalk[1]) {
        this.waitWalk = null;
        this.waitWalkDeadline = 0;
        this.waitWalkLastPos = null;
        this.waitWalkSoft = false;
      } else {
        const near1 = Math.max(Math.abs(px - this.waitWalk[0]), Math.abs(py - this.waitWalk[1])) <= 1;
        if (!this.waitWalkLastPos || this.waitWalkLastPos[0] !== px || this.waitWalkLastPos[1] !== py) {
          this.waitWalkLastPos = [px, py];
          this.waitWalkDeadline = now + (this.waitWalkSoft ? 3000 : 15000);
          this.waitWalkNearAt = near1 ? now : 0;
        } else if (near1 && !this.env.isMoving() && this.waitWalkNearAt > 0 && now - this.waitWalkNearAt > 1500) {
          // 目标格被 NPC、物件挡住走不上去：已经贴在旁边 1.5 秒没动，就当到了（不然要等 15 秒超时才报错）
          this.waitWalk = null;
          this.waitWalkDeadline = 0;
          this.waitWalkLastPos = null;
          this.waitWalkNearAt = 0;
          this.waitWalkSoft = false;
          return; // 这一拍到此为止、下一拍接着往下跑（以前漏了这句，掉进下面的 walkTo(this.waitWalk[0]) 读到 null，每次都抛一个 TypeError）
        } else if (this.waitWalkDeadline > 0 && now >= this.waitWalkDeadline) {
          this.waitWalk = null;
          this.waitWalkDeadline = 0;
          this.waitWalkLastPos = null;
          if (this.waitWalkSoft) { this.waitWalkSoft = false; return; } // talk 先靠近一格没走到：不算出错，下一拍照样发话
          this.jumpOrErr("");
          return;
        }
        if (!this.env.isMoving()) this.env.walkTo(this.waitWalk[0], this.waitWalk[1]);
        return;
      }
    }

    for (let guard = 0; guard < 50 && this.running; guard++) {
      if (this.pc >= this.lines.length) { this.finishScript("执行完毕"); return; }
      const raw = this.lines[this.pc++].trim();
      if (!raw || raw.startsWith("'") || raw.startsWith(";") || raw.startsWith("//")) continue;
      const low = raw.toLowerCase();
      if (low.startsWith("label ") || (raw.endsWith(":") && !raw.includes(" "))) continue;

      this.status = `${this.frames.length ? `（${this.frameTitle}）` : ""}第 ${this.pc} 行：${raw}`;
      const sp = raw.indexOf(" ");
      const cmd = (sp < 0 ? raw : raw.slice(0, sp)).toLowerCase();
      const argStr = sp < 0 ? "" : raw.slice(sp + 1).trim();
      const args = argStr ? argStr.split(/[,，]/).map((x) => x.trim()) : [];

      switch (cmd) {
        case "end":
        case "exit":
          // 脚本正常跑完时身上还带着分身（打头目叫的 5 人队，打赢后要等下一场遇敌逃跑才会解散），就先收掉，免得下一个单人任务卡在「请先离开队伍」
          if (this.env.partyCount() > 1) this.env.sendChat("/clone clear");
          this.finishScript("执行完毕");
          return;

        case "pause":
          // pause [提示文字]：停下来等玩家确认，点「续跑」才接着跑（用在要玩家点头才做的事：交出宠物、花钱……）
          this.paused = true;
          if (argStr) {
            this.status = `⏸ 等你确认：${argStr}（确认就点「续跑」，不要就停止脚本）`;
            this.env.log(`[脚本] ⏸ ${argStr}`, "gold");
            playAssaBeep();
          } else {
            this.status = "已暂停(可续跑)";
            this.env.log("ASSA 脚本已暂停（可随时续跑）", "gold");
          }
          return;

        case "heal": {
          // heal [血线%]：把人物和出战宠 / 骑宠补到血线（默认 80%；上一场倒下的出战宠先叫回来出战、落马的骑宠也补）。先放补血精灵，没有或气不够就吃肉；都没有就照样往下跑
          const pct = Math.max(1, Math.min(100, this.resolveNum(args[0] ?? "") || 80));
          this.healSt = { pct, steps: 0 };
          return;
        }

        case "waituser": {
          // waituser 提示文字：停下来让玩家自己在对话框里选（脚本不替玩家做有得失的选择）。
          // 玩家跟 NPC 说话、对话框关掉后自动接着跑；也可以点「续跑」。提示文字整行都算（可以有逗号）
          const prompt = argStr || "请自己操作";
          this.paused = true;
          this.waitUser = { prompt, seenDlg: !!(this.env.currentNpcWin() || this.env.currentShopWin()), closedAt: 0 };
          this.status = `⏸ 等你自己选：${prompt}（选完、对话框关掉后会自动接着跑，也可以点「续跑」）`;
          this.env.log(`[脚本] ⏸ ${prompt}`, "gold");
          playAssaBeep();
          return;
        }

        case "eo":
          // 人物战败后服务端会悄悄关掉原地遇敌、不通知客户端（fight.go endMember）：这边还以为开着，eo 就不会再送 /eo on，人站着不遇敌。
          // 所以上一次 eo / stopeo 之后又战败过，就先关再开，把两边对齐
          if (this.eoDesynced()) this.env.setAutoEncount(false);
          if (!this.env.autoEncount()) this.env.setAutoEncount(true);
          this.eoLostSeen = this.lostNow();
          return;

        case "stopeo":
          if (this.env.autoEncount()) this.env.setAutoEncount(false);
          this.eoLostSeen = this.lostNow();
          break;

        case "delay": {
          const ms = Math.max(50, this.resolveNum(argStr) || 500);
          this.waitUntil = now + ms;
          return;
        }

        case "print":
          // 文字里写 {变量名} 会换成那个变量现在的值（只换脚本里定义过的变量，别的原样留着）
          this.env.log(`[脚本] ${argStr.replace(/^"|"$/g, "").replace(/\{([^{}]+)\}/g, (m, k: string) => this.svars.has(k.trim()) || this.vars.has(k.trim()) ? this.strVal(k) : m)}`, "gold");
          break;

        case "questhint": {
          const hint = this.env.quests?.().find((q) => q.name === argStr)?.hint;
          if (hint) this.env.log(`[脚本] ${hint}`, "gold");
          else this.env.log(`[脚本] 暂无「${argStr}」的阶段指引，请确认已登录并刷新任务日志。`, "warn");
          break;
        }

        case "beep":
          playAssaBeep();
          this.env.log("🔔 [脚本提示音]", "gold");
          break;

        case "walkpos": {
          const tx = this.resolveNum(args[0] ?? ""), ty = this.resolveNum(args[1] ?? "");
          if (args.length >= 2) {
            this.waitWalk = [tx, ty];
            this.env.walkTo(tx, ty);
            return;
          }
          break;
        }

        case "w": {
          const tx = this.resolveNum(args[0] ?? ""), ty = this.resolveNum(args[1] ?? "");
          const d = args[2] ? parseDir(args[2]) : -1;
          const [px, py] = this.env.pos();
          if (args.length >= 2 && (px !== tx || py !== ty)) {
            this.waitWalk = [tx, ty];
            this.env.walkTo(tx, ty);
            if (d >= 0) this.env.turn(toServerDir(d));
            return;
          }
          if (d >= 0) this.env.turn(toServerDir(d));
          break;
        }

        case "turn": {
          const d = parseDir(argStr);
          if (d >= 0) this.env.turn(toServerDir(d));
          break;
        }

        case "qwarp": {
          if (args.length >= 3) {
            this.env.sendChat(`/qwarp ${this.resolveNum(args[0])} ${this.resolveNum(args[1])} ${this.resolveNum(args[2])}`);
            this.waitUntil = now + 350;
            return;
          }
          break;
        }

        case "home":
          this.env.returnHome();
          this.waitUntil = now + 500;
          return;

        case "waitmap": {
          const fl = this.resolveNum(args[0] ?? "0");
          const sec = Math.max(1, this.resolveNum(args[1] ?? "5"));
          this.waitMap = { floor: fl, deadline: now + sec * 1000, failJump: args[2] ?? "" };
          return;
        }

        case "walkwarp":
        case "chmap": {
          // walkwarp x,y[,秒[,错跳]]：避开其它传送点，走到普通站位或等服务端确认传送（包括同层）。
          if (args.length >= 2) {
            const tx = this.resolveNum(args[0]), ty = this.resolveNum(args[1]);
            const sec = Math.max(1, this.resolveNum(args[2] ?? "6"));
            const entryFrom = cmd === "walkwarp" ? this.env.floorEntry?.() : undefined;
            this.waitWalk = [tx, ty];
            this.waitMap = { floor: -1, entryFrom, anyChangeFrom: this.env.floor(), deadline: now + sec * 1000, failJump: args[3] ?? "" };
            this.env.walkTo(tx, ty, cmd === "walkwarp");
            return;
          }
          break;
        }

        case "waitpos": {
          // waitpos x,y,秒[,错跳] 或 waitpos x1..x2,y1..y2,秒[,错跳]
          if (args.length >= 3) {
            const sec = Math.max(1, this.resolveNum(args[2]));
            this.waitPos = { xSpec: args[0], ySpec: args[1], deadline: now + sec * 1000, failJump: args[3] ?? "" };
            return;
          }
          break;
        }

        case "waitsay": {
          // waitsay 关键字,秒[,错跳]
          const kw = args[0] ?? "*";
          const sec = Math.max(1, this.resolveNum(args[1] ?? "5"));
          this.waitSay = { keyword: kw, deadline: now + sec * 1000, failJump: args[2] ?? "" };
          return;
        }

        case "ifsay": {
          const last = this.env.lastChat?.() ?? "";
          if (args.length >= 2 && last && matchWild(last, args[0])) this.jump(args[1]);
          break;
        }

        case "talk": {
          this.lastTalkAt = now;
          // talk 宠:玛蕾菲雅：跟地上的宠物说话（溜出来的、放在地上的宠物，服务端 PET_Talkfunc）；没有「宠:」就只找 NPC
          const petTalk = argStr.startsWith("宠:");
          const npcs = this.env.nearbyNpcs().filter((o) => petTalk ? o.kind === "pet" : o.kind === "npc");
          const [px, py] = this.env.pos();
          const argName = petTalk ? argStr.slice(2).trim() : argStr;
          const d = petTalk ? -1 : parseDir(argStr);
          let target: NearbyNpc | undefined;
          if (d >= 0) {
            const [dx, dy] = DIR_DELTA[d];
            target = npcs.find((n) => n.x === px + dx && n.y === py + dy)
              ?? npcs.find((n) => Math.max(Math.abs(n.x - px), Math.abs(n.y - py)) <= 2);
            this.env.turn(toServerDir(d));
          } else if (argName) {
            // 名字完全一样的优先（「强恩」不要找成「强恩的妻子」），没有才找名字里有这几个字的，同名取最近的
            const near = (list: NearbyNpc[]) => list.sort((a, b) => (Math.abs(a.x - px) + Math.abs(a.y - py)) - (Math.abs(b.x - px) + Math.abs(b.y - py)))[0];
            target = near(npcs.filter((n) => n.name === argName)) ?? near(npcs.filter((n) => n.name.includes(argName)));
          } else {
            target = npcs.sort((a, b) => (Math.abs(a.x - px) + Math.abs(a.y - py)) - (Math.abs(b.x - px) + Math.abs(b.y - py)))[0];
          }
          if (target) {
            const dist = Math.max(Math.abs(target.x - px), Math.abs(target.y - py));
            // 隔柜台的 NPC（24H 大厅的地方特产品贩卖员：站在柜台那一头，柜台那一格走不上去）：
            // 服务端只认「2 格内同一直线、玩家面向它（或它面向玩家）」，所以不能走到「紧贴一格」，要走到正前方（斜着也行）隔一格的平地、转向它再发话
            const counterStand = (): [number, number] | null => {
              if (!this.env.plainWalkable) return null;
              let best: [number, number] | null = null, bestKey = Infinity;
              DIR_DELTA.forEach(([ex, ey], k) => {
                const sx = target.x + ex * 2, sy = target.y + ey * 2;
                if (!this.env.plainWalkable!(sx, sy)) return;
                const key = Math.max(Math.abs(sx - px), Math.abs(sy - py)) * 2 + (k % 2); // 同样远时正上下左右排在斜角前面
                if (key < bestKey) { bestKey = key; best = [sx, sy]; }
              });
              return best;
            };
            const approachBlocked = (ax: number, ay: number) => !!this.env.plainWalkable && !this.env.plainWalkable(ax, ay);
            if (dist > 2) {
              // 距离超过 NPC 交互半径时走向 NPC 相邻可站格（而非 NPC 脚下阻挡格），下一拍再执行 talk
              let ax = target.x - Math.sign(target.x - px);
              let ay = target.y - Math.sign(target.y - py);
              if (d < 0 && approachBlocked(ax, ay)) {
                const cs = counterStand();
                if (cs) [ax, ay] = cs;
              }
              this.waitWalk = [ax, ay];
              this.waitWalkLastPos = [px, py];
              this.waitWalkDeadline = now + 15000;
              this.env.walkTo(ax, ay);
              this.pc--;
              return;
            }
            if (dist === 2 && d < 0 && this.softApproachPc !== this.pc - 1) {
              // 距离 2：战斗型 NPC（PC 团盗贼、PC 团老大……）服务端要玩家「紧贴着且面对」才开战（npcEnemyTalk 的 inFront），一般 NPC 在 2 格内就能说话。
              // 所以先往目标靠一格（那一格是平地才走：柜台、障碍在中间时照旧直接发话，免得走不过去卡住）；只靠一次，没走到也照样发话
              const ax = target.x - Math.sign(target.x - px);
              const ay = target.y - Math.sign(target.y - py);
              if (this.env.plainWalkable?.(ax, ay) && !(ax === px && ay === py)) {
                this.softApproachPc = this.pc - 1;
                this.waitWalk = [ax, ay];
                this.waitWalkLastPos = [px, py];
                this.waitWalkDeadline = now + 3000;
                this.waitWalkSoft = true;
                this.env.walkTo(ax, ay);
                this.pc--;
                return;
              }
            }
            if (dist === 2 && d < 0) {
              // 紧贴的那一格走不上去（柜台）：站在同一直线隔一格的地方，转向它再发话；没对齐就先走到对齐的格子（只走一次）
              const ddx = target.x - px, ddy = target.y - py;
              const aligned = ddx === 0 || ddy === 0 || Math.abs(ddx) === Math.abs(ddy);
              if (aligned) {
                const di = DIR_DELTA.findIndex(([ex, ey]) => ex === Math.sign(ddx) && ey === Math.sign(ddy));
                if (di >= 0) this.env.turn(toServerDir(di));
              } else if (this.softApproachPc !== this.pc - 1) {
                const cs = counterStand();
                if (cs && !(cs[0] === px && cs[1] === py)) {
                  this.softApproachPc = this.pc - 1;
                  this.waitWalk = [cs[0], cs[1]];
                  this.waitWalkLastPos = [px, py];
                  this.waitWalkDeadline = now + 3000;
                  this.waitWalkSoft = true;
                  this.env.walkTo(cs[0], cs[1]);
                  this.pc--;
                  return;
                }
              }
            }
            if (dist === 1 && d < 0) {
              // 紧贴着：先转向它（战斗型 NPC 要「面对」才开战；一般 NPC 无害）
              const ddx = Math.sign(target.x - px), ddy = Math.sign(target.y - py);
              const di = DIR_DELTA.findIndex(([ex, ey]) => ex === ddx && ey === ddy);
              if (di >= 0) this.env.turn(toServerDir(di));
            }
            this.softApproachPc = -1;
            this.env.talk(target.id);
            this.waitUntil = now + 250;
            return;
          } else {
            this.env.log(`[脚本] 未找到附近 NPC：${argStr || "(最近)"}`, "warn");
          }
          break;
        }

        case "waitdlg": {
          // 原版格式：waitdlg 关键字,行号,秒[,错跳]；也接受少了行号的 waitdlg 关键字,秒,错跳（第三个不是数字时）
          const kw = args[0] ?? "?";
          const short = args.length === 3 && !/^\s*-?\d+(\.\d+)?\s*$/.test(args[2] ?? "");
          const sec = Math.max(1, this.resolveNum((short ? args[1] : args[2] ?? args[1]) ?? "5"));
          const fj = (short ? args[2] : args[3]) ?? "";
          this.waitDlg = { keyword: kw, deadline: now + sec * 1000, failJump: fj };
          return;
        }

        case "dlgauto": {
          // dlgauto [YES|OK|NO][,超时秒][,失败跳转(none=静默继续)]：全自动推进 NPC 单页/多页对话直到窗口关闭
          const cTok = (args[0] ?? "YES").trim().toUpperCase();
          const confirm: "YES" | "OK" | "NO" = cTok === "NO" ? "NO" : cTok === "OK" ? "OK" : "YES";
          const sec = Math.max(1, this.resolveNum(args[1] ?? "4"));
          const fj = (args[2] ?? "").trim();
          this.dlgAuto = { confirm, deadline: now + sec * 1000, failJump: fj, seenAny: false, steps: 0, lastKey: "", closedAt: 0 };
          return;
        }

        case "ifdlg": {
          const txt = this.winText() ?? "";
          if (args.length >= 2 && matchWild(txt, args[0])) this.jump(args[1]);
          break;
        }

        case "button": {
          const nw = this.env.currentNpcWin();
          const sw = this.env.currentShopWin();
          const tok = argStr.trim().toLowerCase();
          if (nw) {
            let btn = 1, data = "";
            if (tok === "ok" || tok === "确定") btn = 1;
            else if (tok === "cancel" || tok === "取消") btn = 2;
            else if (tok === "yes" || tok === "是") btn = 4;
            else if (tok === "no" || tok === "否") btn = 8;
            else if (tok === "prev" || tok === "上一页") btn = 16;
            else if (tok === "next" || tok === "下一页") btn = 32;
            else if (/^\d+$/.test(tok)) { btn = 0; data = tok; }
            else { btn = 1; data = argStr; }
            this.env.replyNpc(nw, btn, data);
            this.waitUntil = now + 250;
            return;
          } else if (sw) {
            // 单机 NPC 买道具的清单（原版道具店样式）：没有「选中的项」，确定 / 买 / 进入这类字不动（成交用 buy 名字；免得买完多按一下，被服务端当成返回而退到上一层）
            if (sw.plain && ["ok", "确定", "yes", "是", "enter", "进入", "买", "buy"].includes(tok)) {
              this.env.log(`[脚本] 道具清单里没有选中的项，button ${argStr} 没动（买东西用 buy 名字；关窗用 button 0）`, "warn");
              return;
            }
            // 「离开」：只有买 / 卖 / 离开的选单是 "3"（shop.ts 选单的离开钮）；买、卖、寄放、取回各清单的返回钮都是 "0"。
            // 在清单回传 "3" 会被当成买第 3 项、寄放第 2 格、取回第 3 件（实测 3.0任务行商多买一封推荐函）
            const leave = sw.mode === "menu" ? "3" : "0";
            const val = tok === "buy" || tok === "买" ? "1" : tok === "sell" || tok === "卖" ? "2" : tok === "exit" || tok === "离开" ? leave : argStr;
            this.env.replyShop(sw, val);
            this.waitUntil = now + 250;
            return;
          }
          break;
        }

        case "buy": {
          const sw = this.env.currentShopWin();
          if (sw && sw.mode === "buy" && sw.plain) {
            // 单机 NPC 买道具的清单（原版道具店样式）：按名字找项、一次一件、清单重开后核对有没有成交，见 psBuyShopStep
            const qty = Math.max(1, this.resolveNum(args[1] ?? "1"));
            const num = /^\d+$/.test(args[0] ?? "") ? Number(args[0]) : 0;
            if (!args[0]) { this.env.log("[脚本] buy 后面要写货品名字或行号", "warn"); break; }
            this.psBuy = { name: num ? "" : args[0], rowNo: num, left: qty, bought: 0, wait: null, sentShop: null, deadline: now + 4000, trail: [], visited: new Set(), lastRow: -1, before: "", steps: 0 };
            return;
          }
          if (sw && sw.mode === "buy") {
            const qty = Math.max(1, this.resolveNum(args[1] ?? "1"));
            let idx = /^\d+$/.test(args[0] ?? "") ? Number(args[0]) : -1;
            if (idx < 0 && args[0]) {
              const pos = sw.items.findIndex((it) => it.name.includes(args[0]));
              if (pos >= 0) idx = pos + 1;
            }
            if (idx > 0) {
              this.env.replyShop(sw, `${idx}|${qty}`);
              this.waitUntil = now + 350;
              return;
            }
            this.env.log(`[脚本] buy：清单里找不到「${args[0] ?? ""}」`, "warn");
            break;
          }
          const chat = this.env.lastChat?.() ?? "";
          this.env.log(`[脚本] buy：没有打开的购买窗口（${args[0] ?? ""}）${chat ? `（聊天栏：${chat.length > 60 ? chat.slice(0, 60) + "…" : chat}）` : ""}`, "warn");
          break;
        }

        case "sell": {
          // sell 名字|清单第几项[,个数]：服务端要的是「背包格位|个数」（shop.go shopSell，同 shop.ts 卖的那一下），不是清单序号
          const sw = this.env.currentShopWin();
          if (sw && sw.mode === "sell") {
            const qty = Math.max(1, this.resolveNum(args[1] ?? "1"));
            const pos = /^\d+$/.test(args[0] ?? "") ? Number(args[0]) - 1 : args[0] ? sw.items.findIndex((it) => it.name.includes(args[0])) : -1;
            const it = pos >= 0 ? sw.items[pos] : undefined;
            if (it) {
              this.env.replyShop(sw, `${it.slot}|${qty}`);
              this.waitUntil = now + 350;
              return;
            }
          }
          break;
        }

        case "useitem": {
          const found = this.findBagItems(args[0] ?? "");
          // 目标可以写宠物名（useitem 灵石项链,玛蕾菲雅）：对宠物栏里第一只这个名字的宠物用；找不到宠物就当没这回事（不用掉道具）
          let tgt = 0;
          if (args[1] !== undefined) {
            const t1 = args[1].trim();
            const n = this.petNumArg(t1);
            if (n === null) { this.env.log(`[脚本] 宠物栏里没有「${t1}」，没有使用 ${args[0] ?? ""}`, "warn"); break; }
            tgt = n;
          }
          if (found[0]) {
            this.env.useItem(found[0].slot, tgt);
            this.waitUntil = now + 250;
            return;
          }
          break;
        }

        case "petvar": {
          // petvar 变量,宠名,项：把宠物栏里第一只这个名字的宠物的一个数值存进数字变量（之后用 let / if 比大小）。
          // 项：体 腕 耐 敏 合（成长率，ext.alloc）、等级、血、血%、经验、出战、骑乘、上限（等级上限：玛蕾菲雅每看一处风景加 5，不限的存 999）；宠物栏里没有这只宠物就存 -1。
          // 例：玛蕾菲雅倒下一次成长率合计至少掉 4（体 1~8 加腕耐敏各 1~4），升级的 20 / 40 / 60 级最多掉 3，脚本靠前后两次读数的差发现她倒下过
          if (args.length >= 3) {
            const nm = args[1].trim(), item = args[2].trim();
            // 宠名写「空位」= 宠物栏里第一个空格是第几格（从 1 起，满了是 0）
            if (nm === "空位") {
              const used = new Set(this.env.pets().map((p) => p.slot ?? 0));
              let free = 0;
              for (let i = 0; i < 5 && !free; i++) if (!used.has(i)) free = i + 1;
              this.vars.set(args[0].trim(), free);
              break;
            }
            const pt = this.petBySpec(nm);
            const al = pt?.ext?.alloc ?? [];
            const ix = ALLOC_ITEMS.indexOf(item);
            let v = -1;
            if (pt) {
              if (ix >= 0) v = al.length >= 4 ? al[ix] : -1;
              else if (item === "合") v = al.length >= 4 ? al[0] + al[1] + al[2] + al[3] : -1;
              else if (item === "等级") v = pt.level;
              else if (item === "血") v = pt.hp;
              else if (item === "血%") v = pt.maxHp > 0 ? Math.floor((pt.hp * 100) / pt.maxHp) : 0;
              else if (item === "经验") v = pt.exp ?? 0;
              else if (item === "出战") v = pt.state === "battle" ? 1 : 0;
              else if (item === "骑乘") v = pt.state === "ride" ? 1 : 0;
              else if (item === "上限") v = petLimit(pt.ext?.limit); // 等级上限（玛蕾菲雅恢复记忆的进度，每看一处风景加 5）；服务端写 0 = 不限
            }
            this.vars.set(args[0].trim(), v);
          }
          break;
        }

        case "memoset":
        case "memoget": {
          // memoset 键,数值 / memoget 键,变量：把一个数记在浏览器里（按角色名分开，env.saveMemo），脚本停了、重跑还在；memoget 没记过存 -1。
          // 一条龙用它记「开跑前出战的是哪一格、有没有骑着」：手动点停止不跑结尾，重跑时靠它才知道最后该把谁换回来
          if (args.length >= 2) {
            const key = `m:${this.env.status()?.name ?? ""}:${args[0].trim()}`;
            if (cmd === "memoset") this.env.saveMemo?.(key, String(this.resolveNum(args[1])));
            else {
              const raw = this.env.loadMemo?.(key);
              const n = raw === null || raw === undefined || raw === "" ? NaN : Number(raw);
              this.vars.set(args[1].trim(), Number.isFinite(n) ? n : -1);
            }
          }
          break;
        }

        case "lostreset": {
          // lostreset：「战败次数」从现在起重新数（check 战败次数 本来从脚本开跑算起；一条龙一跑几个小时，每一段练级 / 打灵石开头各清一次，不然几个小时里倒两次就停了）
          this.lostBase = this.lostNow();
          break;
        }

        case "petstore": {
          // petstore 栏位：把宠物栏里第几格（从 1 起，可以是变量）的宠物放进寄放栏（服务端 /petstore，同 ESC 随身寄放的宠物寄放：收寄放费、骑乘中的不行……）。
          // 成没成功自己用 ifpet / petvar 看，原因在聊天栏
          const n = this.resolveNum(argStr);
          if (n >= 1 && n <= 5) { this.env.sendChat(`/petstore ${n}`); this.waitUntil = now + 900; return; }
          this.env.log(`[脚本] petstore 要写宠物栏第几格（1~5）：${argStr}`, "warn");
          break;
        }

        case "petpool": {
          // petpool [名字]：向服务端要寄放栏里的宠物清单（写了名字只要名字含它的，例如 petpool 玛蕾菲雅），之后用 poolvar 读。每次寄放 / 取回之后要重新要一次
          this.env.sendChat(`/petpool${argStr ? ` ${argStr}` : ""}`);
          this.waitUntil = now + 900;
          return;
        }

        case "poolvar": {
          // poolvar 变量,第几只,项：读最近一次 petpool 清单里第几只（从 1 起）的数：项 序号（寄放栏里第几只，petfetch 用）、等级、体 腕 耐 敏、合（四项合计）、上限（等级上限）、名:xxx（自订的名字里有 xxx 就是 1，否则 0）；
          // 第几只写 0、项写「数量」= 清单里一共几只。没有那一只存 -1
          if (args.length >= 3) {
            const list = this.env.poolPets?.() ?? [];
            const i = this.resolveNum(args[1]), item = args[2].trim();
            let v = -1;
            if (item === "数量") v = list.length;
            else if (i >= 1 && i <= list.length) {
              const r = list[i - 1], ix = ALLOC_ITEMS.indexOf(item);
              if (ix >= 0) v = r.alloc[ix] ?? -1;
              else if (item === "合") v = r.alloc.reduce((a, b) => a + b, 0);
              else if (item === "等级") v = r.level;
              else if (item === "序号") v = r.pool;
              else if (item === "上限") v = petLimit(r.limit);
              else if (item.startsWith("名:")) v = r.custom && r.custom.includes(item.slice(2)) ? 1 : 0; // 改过名、名字里有这几个字（满石玛蕾菲雅）：1
            }
            this.vars.set(args[0].trim(), v);
          }
          break;
        }

        case "petfetch": {
          // petfetch 序号：从寄放栏领回第几只（序号用 poolvar 读；服务端 /petfetch，同 ESC 随身寄放的领回，领回免费；宠物栏要有空格）。
          // 她会放进宠物栏第一个空格（petvar 变量,空位,栏位 先读出来）。成没成功自己看宠物栏
          const n = this.resolveNum(argStr);
          if (n >= 1) { this.env.sendChat(`/petfetch ${n}`); this.waitUntil = now + 900; return; }
          break;
        }

        case "stashbag": {
          // stashbag 保留1|保留2|…：背包里名字对不上「保留」的道具全部存进随身寄放（每种名字一条 /itemstore，每件收寄放费、寄放有件数上限），并记下存了哪些、几件
          // （unstashbag 取回；记在 env.saveMemo 里，重跑还认得）。保留的写法同 ifitem（名字前写 = 要一模一样）。存完变量 stash_left = 背包里还有几格没存进去的（寄放满了、石币不够）；
          // 放不下的不丢，留在背包里
          const keep = splitBar(argStr);
          const names: string[] = [];
          for (const it of this.bagNotKept(keep)) if (!names.includes(it.name)) names.push(it.name);
          this.job = { kind: "store", steps: names.map((name) => ({ name, n: 0, before: 0 })), i: 0, nextAt: 0, keep, setLeft: true };
          this.vars.set("stash_left", 0);
          return;
        }

        case "unstashbag": {
          // unstashbag：把 stashbag 存进寄放的道具照记下的名字与件数取回背包（寄放里原来就有的不碰；道具栏满了就取到满为止）。stash_left = 还没取回的件数
          const names = Object.keys(this.stashRec).filter((k) => this.stashRec[k] > 0);
          this.job = { kind: "fetch", steps: names.map((name) => ({ name, n: this.stashRec[name], before: 0 })), i: 0, nextAt: 0, keep: [], setLeft: true };
          this.vars.set("stash_left", names.reduce((a, k) => a + this.stashRec[k], 0));
          return;
        }

        case "dropbag": {
          // dropbag 保留1|保留2|…：背包里名字对不上「保留」的道具全部丢到地上（保留的写法同 stashbag）；丢完 stash_left = 没丢掉的件数。
          // 一条龙用来清掉练级掉的战利品（任务道具类，自动清包丢不掉；开跑时背包里原有的东西早就存进寄放了，不会丢到）
          const keep = splitBar(argStr);
          this.job = { kind: "drop", steps: [], i: 0, nextAt: 0, keep, setLeft: false, tries: 0 };
          this.vars.set("stash_left", 0);
          return;
        }

        case "stashforget": {
          // stashforget 名字：把这种道具从「stashbag 存进寄放、跑完要取回」的记录里划掉（它留在寄放里，unstashbag 不会再去取；不动寄放里的东西）。
          // 例：一条龙把任务道具「玛蕾菲雅喜欢的花」存进寄放后划掉，免得跑完被当成杂物取回背包
          const nm = argStr.trim();
          if (nm && nm in this.stashRec) { delete this.stashRec[nm]; this.saveRec(); }
          break;
        }

        case "stashvar": {
          // stashvar 变量：脚本存在寄放里、还没取回的道具一共几件
          if (args[0]) this.vars.set(args[0].trim(), this.stashTotal());
          break;
        }

        case "itemvar": {
          // itemvar 变量,道具名：背包里这种道具一共几件（名字比对同 ifitem，叠起来的算件数）
          if (args.length >= 2) {
            const spec = args.slice(1).join(",");
            // itemvar 变量,空位：背包还空着几格（同 ifitem 空位）
            if (spec.trim() === "空位") this.vars.set(args[0].trim(), this.bagFree());
            else this.vars.set(args[0].trim(), this.bagItems().filter((it) => itemNameIs(it.name, spec)).reduce((a, b) => a + Math.max(1, b.pile ?? 1), 0));
          }
          break;
        }

        case "itemfetch": {
          // itemfetch 道具名[,件数]：从寄放取回名字一模一样的道具（先存的先取，免费；不写件数 = 全部；道具栏满了就停；服务端 /itemfetch）；stashbag 存进去记过的，取回几件就销几件
          if (args[0]) {
            const n = args[1] !== undefined ? this.resolveNum(args[1]) : 0;
            this.job = { kind: "fetch", steps: [{ name: args[0], n, before: 0 }], i: 0, nextAt: 0, keep: [], setLeft: false };
            return;
          }
          break;
        }

        case "petinfo": {
          // petinfo 玛蕾菲雅：把这只宠物的等级和成长率（体腕耐敏，服务端 PetExt.alloc）写进脚本日志，让玩家看得到喂到哪了；宠物栏里没有就说一声
          const nm = argStr.trim();
          const pt = this.petBySpec(nm);
          const al = pt?.ext?.alloc ?? [];
          if (!pt) this.env.log(`[脚本] 宠物栏里没有「${nm}」`, "warn");
          else if (al.length < 4) this.env.log(`[脚本] ${pt.name} Lv${pt.level}（看不到成长率）`, "gold");
          else this.env.log(`[脚本] ${pt.name} Lv${pt.level}：成长率 体 ${al[0]}　腕 ${al[1]}　耐 ${al[2]}　敏 ${al[3]}（合计 ${al[0] + al[1] + al[2] + al[3]}，每项最高 50）`, "gold");
          break;
        }

        case "doffitem": {
          // doffitem 名字[,件数]：不写件数就丢掉全部同名的；写了只丢前几件（例如 doffitem 不可思议的贝壳,1）
          const lim = args.length >= 2 && /^\d+$/.test(args[args.length - 1]) ? Number(args[args.length - 1]) : -1;
          const spec = lim >= 0 ? args.slice(0, -1).join(",") : argStr;
          const all = this.findBagItems(spec);
          const list = lim >= 0 ? all.slice(0, lim) : all;
          for (const it of list) this.env.dropItem(it.slot);
          if (list.length) { this.waitUntil = now + 200; return; }
          break;
        }

        case "equip": {
          const found = this.findBagItems(argStr);
          if (found[0] && (found[0].equip ?? -1) >= 0) {
            this.env.onEquip?.(found[0].equip ?? 0, found[0].name);
            this.env.moveItem(found[0].slot ?? 0, found[0].equip ?? 0);
            this.waitUntil = now + 200;
            return;
          }
          break;
        }

        case "unequip": {
          const eqSlot = this.resolveNum(argStr);
          const used = new Set(this.env.inv().map((it) => it.slot));
          let free = -1;
          for (let i = 9; i < 54; i++) if (!used.has(i)) { free = i; break; }
          if (eqSlot >= 0 && eqSlot < 9 && free >= 9) {
            this.env.moveItem(eqSlot, free);
            this.waitUntil = now + 200;
            return;
          }
          break;
        }

        case "pickup": {
          for (let d = 0; d < 8; d++) this.env.pickUp(d);
          this.waitUntil = now + 200;
          return;
        }

        case "usemagic": {
          const kw = args[0] ?? "";
          const tgt = args[1] !== undefined ? this.resolveNum(args[1]) : 0;
          const m = this.env.inv().find((it) => (it.slot ?? 0) < 9 && it.magic && it.magic.includes(kw));
          if (m) {
            this.env.useMagic(m.slot ?? 0, tgt);
            this.waitUntil = now + 300;
            return;
          }
          break;
        }

        case "ride": {
          // ride [宠名]：骑上骑宠（头目战前：补满血 → ride → 叫分身）。已经骑着就不动；不写名字就骑能骑、还有血的那只（出战宠排最后）
          const plist = this.env.pets();
          if (plist.some((p) => p.state === "ride")) break;
          if (this.env.stanceHeld?.()) { this.env.log("[脚本] 抓宠换装中，骑宠先不骑（抓完会骑回去）", "muted"); break; }
          const key = argStr.trim();
          const cand = plist
            .filter((p) => p.rideable && p.hp > 0 && (!key || petNameIs(p, key)))
            .sort((a, b) => (a.state === "battle" ? 1 : 0) - (b.state === "battle" ? 1 : 0))[0];
          if (!cand) {
            this.env.log(`[脚本] 没有能骑的骑宠${key ? `（${key}）` : ""}，不骑接着走`, "warn");
            break;
          }
          this.env.petRide(cand.slot ?? 0);
          this.waitUntil = now + 800;
          return;
        }

        case "chpet": {
          // chpet 宠栏1..5[,模式]：0 = 出战宠休息；模式 0 休息、1 出战（默认）、2 / ride 骑乘、3 待命
          // 栏位可以写宠物名（chpet 玛蕾菲雅,1）：对宠物栏里第一只这个名字的宠物；找不到就当没这回事
          const key = (args[0] ?? "0").trim();
          const num = this.petNumArg(key);
          if (num === null) { this.env.log(`[脚本] 宠物栏里没有「${key}」，没有改变出战状态`, "warn"); break; }
          const mode = args[1] !== undefined ? this.resolveNum(args[1]) : 1;
          if (num === 0) {
            const bp = this.env.pets().find((p) => p.state === "battle");
            if (bp) this.env.petState(bp.slot ?? 0, "rest");
          } else {
            const slot = num - 1;
            if (mode === 2 || mode === 1 && args[1]?.toLowerCase() === "ride") this.env.petRide(slot);
            else if (mode === 0) this.env.petState(slot, "rest");
            else if (mode === 3) this.env.petState(slot, "standby");
            else this.env.petState(slot, "battle");
          }
          this.waitUntil = now + 250;
          return;
        }

        case "chname": {
          const num = this.resolveNum(args[0] ?? "1");
          const nm = args[1] ?? "";
          if (num >= 1 && num <= 5 && nm) {
            this.env.petRename(num - 1, nm);
            this.waitUntil = now + 200;
            return;
          }
          break;
        }

        case "droppet": {
          // droppet 宠栏1..5：把那一格的宠物放到地上
          const num = this.resolveNum((args[0] ?? "0").trim());
          if (num >= 1 && num <= 5) {
            this.env.dropPet(num - 1);
            this.waitUntil = now + 250;
            return;
          }
          break;
        }

        case "goto":
          this.jump(argStr);
          break;

        case "call":
          if (this.labels.has(argStr)) {
            if (this.callStack.length >= 64) {
              this.stop("调用栈溢出(>64)");
              return;
            }
            this.callStack.push(this.pc);
            this.pc = this.labels.get(argStr)! + 1;
          } else if (argStr.startsWith("@")) {
            this.stop(`第 ${this.pc} 行 call 的共用片段 ${argStr} 不存在`);
            return;
          }
          break;

        case "return":
          if (this.callStack.length > 0) this.pc = this.callStack.pop()!;
          break;

        case "dim": {
          const k = args[0] ?? "";
          if (k) this.assignVar(k, args[1] ?? "");
          break;
        }

        case "let": {
          const eq = argStr.indexOf("=");
          if (eq > 0) {
            const k = argStr.slice(0, eq).trim();
            this.assignVar(k, argStr.slice(eq + 1));
          }
          break;
        }

        case "inc": {
          const k = args[0] ?? "";
          const d = args[1] !== undefined ? this.resolveNum(args[1]) : 1;
          if (k) this.vars.set(k, (this.vars.get(k) ?? 0) + d);
          break;
        }

        case "dec": {
          const k = args[0] ?? "";
          const d = args[1] !== undefined ? this.resolveNum(args[1]) : 1;
          if (k) this.vars.set(k, (this.vars.get(k) ?? 0) - d);
          break;
        }

        case "if": {
          if (args.length < 4) break;
          const op = args[1].trim();
          const eqOp = op === "=" || op === "==" || op === "!=" || op === "<>";
          // 文字比对：左右有文字变量、或右边写的是中文 / 用 | 列了几个说法（if 奖励,=,5|浦鲁德|布鲁顿,pick5）
          if (eqOp && (this.svars.has(args[0]) || this.svars.has(args[2]) || args[2].includes("|") || /[^\x00-\x7f]/.test(args[2]))) {
            const left = this.strVal(args[0]);
            const hit = args[2].split("|").some((alt) => this.strVal(alt) === left);
            if (hit === (op === "=" || op === "==")) this.jump(args[3]);
          } else if (cmpVal(this.resolveNum(args[0]), op, this.resolveNum(args[2]))) {
            this.jump(args[3]);
          }
          break;
        }

        case "ifpos": {
          // 支持三种格式：
          // 1) 精确单点：ifpos x,y,label
          // 2) 矩形范围：ifpos x1..x2,y1..y2,label（也支持 x1-x2,y1-y2）
          // 3) 半径容差：ifpos x,y,r,label（切比雪夫距离 ≤ r）
          const [px, py] = this.env.pos();
          if (args.length >= 4) {
            const tx = this.resolveNum(args[0]), ty = this.resolveNum(args[1]), rad = Math.max(0, this.resolveNum(args[2]));
            if (Math.max(Math.abs(px - tx), Math.abs(py - ty)) <= rad) this.jump(args[3]);
          } else if (args.length >= 3) {
            if (matchCoordSpec(args[0], px, (s) => this.resolveNum(s)) && matchCoordSpec(args[1], py, (s) => this.resolveNum(s))) {
              this.jump(args[2]);
            }
          }
          break;
        }

        case "iflost": {
          // iflost 跳转：上一次 talk 之后打的那一场不是打赢（输了、逃了）就跳。头目打赢后常常还站在原地（dieact:1），
          // 不能用 ifnpc 判断输赢。talk 后 8 秒内战斗还没开始也没结束，就再等一下（重跑这一行）；8 秒都没打起来算没打赢。
          // iflost 输了跳,没打起来跳：有第二个标签时，8 秒都没打起来（头目不在、对方不肯打）改跳第二个，
          // 免得脚本当成打输、原地反复叫出 / 解散分身队重打
          if (args.length >= 1) {
            const lb = this.env.lastBattle?.();
            const fought = !!lb && lb.at >= this.lastTalkAt;
            if (!fought && now - this.lastTalkAt < 8000) { this.pc--; this.waitUntil = now + 300; return; }
            if (!fought && args[1]) this.jump(args[1]);
            else if (!fought || lb!.result !== "win") this.jump(args[0]);
          }
          break;
        }

        case "ifnpc": {
          // ifnpc 名字[,方向],跳转：给出方向时，只看紧邻的那一格。
          if (args.length >= 2) {
            const nm = args[0];
            const directional = args.length === 3;
            const d = directional ? parseDir(args[1]) : -1;
            if (directional && d < 0) break;
            const [px, py] = this.env.pos();
            const cell = d >= 0 ? DIR_DELTA[d] : undefined;
            const present = this.env.nearbyNpcs().some((n) => n.kind === "npc" && n.name.includes(nm)
              && (!cell || (n.x === px + cell[0] && n.y === py + cell[1])));
            if (present) this.jump(args[directional ? 2 : 1]);
          }
          break;
        }

        case "ifmap": {
          if (args.length >= 2 && this.env.floor() === this.resolveNum(args[0])) {
            this.jump(args[1]);
          }
          break;
        }

        case "iffight": {
          if (args.length >= 1 && this.env.isBattle()) this.jump(args[0]);
          break;
        }

        case "ifstone": {
          if (args.length >= 3 && cmpVal(this.env.gold(), args[0], this.resolveNum(args[1]))) {
            this.jump(args[2]);
          }
          break;
        }

        case "ifitem": {
          // ifitem 空位|物品名(支持*通配)|精灵:关键字|装备:物品名, 运算符, 数值, 跳转
          // 精灵:猛毒 = 身上装备着的、带「猛毒」精灵的装备有几件（抓宠前确认有没有能磨血的毒精灵）
          // 装备:贝诺美斯Lv4棍棒 = 这件正装备着的有几件（名字比对同物品名；道具栏里的不算，两边都要算就两个 ifitem）
          if (args.length >= 4) {
            const key = args[0];
            const bag = this.bagItems();
            const cur = key === "空位" ? this.bagFree()
              : key.startsWith("精灵:") ? this.env.inv().filter((it) => (it.slot ?? 0) < 9 && !!it.magic && it.magic.includes(key.slice(3).trim())).length
              : key.startsWith("装备:") ? this.env.inv().filter((it) => (it.slot ?? 0) < 9 && itemNameIs(it.name, key.slice(3))).length
              : bag.filter((it) => itemNameIs(it.name, key)).reduce((a, b) => a + Math.max(1, b.pile ?? 1), 0);
            if (cmpVal(cur, args[1], this.resolveNum(args[2]))) this.jump(args[3]);
          }
          break;
        }

        case "ifpet": {
          // ifpet 空位|宠名(支持*通配)|等级|成长, 运算符, 数值, 跳转
          if (args.length >= 4) {
            const key = args[0];
            const plist = this.env.pets();
            let cur = 0;
            if (key === "空位") cur = Math.max(0, 5 - plist.length);
            else if (key === "数量") cur = plist.length;
            else if (key === "等级") cur = plist.find((p) => p.state === "battle")?.level ?? 0;
            else if (key === "成长") {
              const bp = plist.find((p) => p.state === "battle");
              cur = (bp?.ext?.rate ?? 0) / 100; // 成长率（三围每级成长，服务端算好；1 级没有 = 0）
            } else if (key.startsWith("成长点:")) {
              // ifpet 成长点:玛蕾菲雅.腕,<,50,跳转：宠物的成长率（ALLOCPOINT，服务端 PetExt.alloc；玛蕾菲雅每项最高 50）。项：体 腕 耐 敏，写「合」或不写项是四项相加。
              // 宠物栏里没有这只宠物回 -1（脚本要先用 ifpet 宠名 确认她在）
              const spec = key.slice(4).trim(), dot = spec.lastIndexOf(".");
              const nm = dot >= 0 ? spec.slice(0, dot) : spec, item = dot >= 0 ? spec.slice(dot + 1) : "合";
              const pet = this.petBySpec(nm);
              const al = pet?.ext?.alloc ?? [];
              const ix = ALLOC_ITEMS.indexOf(item);
              cur = al.length >= 4 ? (ix >= 0 ? al[ix] : al[0] + al[1] + al[2] + al[3]) : -1;
            } else if (key.startsWith("技能:")) {
              // ifpet 技能:料理,>=,1,跳转：身上会这个技能的宠物有几只
              const sn = key.slice(3).trim();
              cur = plist.filter((p) => p.skills.some((s) => s.name === sn)).length;
            } else if (key.startsWith("经验满:")) {
              // ifpet 经验满:玛蕾菲雅,>=,1,跳转：这个名字、本级经验已经满了（经验 ≥ 升级所需，升不上去：等级到了上限）的有几只
              const nm = key.slice(4).trim();
              cur = plist.filter((p) => (p.nextExp ?? 0) > 0 && (p.exp ?? 0) >= p.nextExp && petNameIs(p, nm)).length;
            } else if (key.startsWith("出战:")) {
              // ifpet 出战:玛蕾菲雅,>=,1,跳转：这个名字、正在出战（战斗中会上场）的有几只
              const nm = key.slice(3).trim();
              cur = plist.filter((p) => p.state === "battle" && petNameIs(p, nm)).length;
            } else if (key.startsWith("可交:")) {
              // ifpet 可交:宠名,>=,1,跳转：这个名字、不是出战中也不是骑乘中的有几只（任务交宠只交这些，服务端也不收出战 / 骑乘中的那只）
              const nm = key.slice(3).trim();
              cur = plist.filter((p) => p.state !== "battle" && p.state !== "ride" && petNameIs(p, nm)).length;
            } else if (/@\d+\+?$/.test(key)) {
              // ifpet 宠名@等级,>=,1,跳转：这个名字、刚好这个等级的有几只（例：卡坦要刚好 25 级的恐龙）
              // ifpet 宠名@等级+,>=,1,跳转：这个名字、这个等级以上的有几只（例：恐龙博士要 15 级以上的鲁尼帖斯）
              const at = key.lastIndexOf("@"), nm = key.slice(0, at), up = key.endsWith("+"), lv = Number(key.slice(at + 1).replace("+", ""));
              cur = plist.filter((p) => (up ? p.level >= lv : p.level === lv) && petNameIs(p, nm)).length;
            } else {
              cur = plist.filter((p) => petNameIs(p, key)).length;
            }
            if (cmpVal(cur, args[1], this.resolveNum(args[2]))) this.jump(args[3]);
          }
          break;
        }

        case "ifquest": {
          // ifquest 任务名关键字,进行中|已完成|未接,跳转：照任务日志（jobdaily.txt 的 NOWEV / ENDEV 旗标）判断进度，
          // 比看背包里有没有某样道具可靠（同一种道具别的任务也会给）
          if (args.length >= 3) {
            const kw = args[0].trim(), want = args[1].trim();
            const hits = (this.env.quests?.() ?? []).filter((q) => q.name.includes(kw));
            const has = (st: string) => hits.some((q) => q.state.includes(st));
            const state = has("已完成") ? "已完成" : has("进行中") ? "进行中" : "未接";
            if (state === want || (want === "已接" && state !== "未接")) this.jump(args[2].trim());
          }
          break;
        }

        case "check": {
          const key = args[0] ?? "";
          const [px, py] = this.env.pos();
          const fl = this.env.floor();
          const st = this.env.status();
          const bp = this.env.pets().find((p) => p.state === "battle");
          let matched = false, jmp = "";
          if ((key === "座标" || key === "坐标") && args.length >= 5) {
            const inRange = matchCoordSpec(args[2], px, (s) => this.resolveNum(s)) && matchCoordSpec(args[3], py, (s) => this.resolveNum(s));
            matched = (args[1] === "=" || args[1] === "==") ? inRange : !inRange;
            jmp = args[4];
          } else if (key === "地图" && args.length >= 4) {
            const tf = this.resolveNum(args[2]);
            matched = (args[1] === "=" || args[1] === "==") ? (fl === tf) : (fl !== tf);
            jmp = args[3];
          } else if ((key === "对话" || key === "说话") && args.length >= 4) {
            const txt = key === "对话" ? (this.winText() ?? "") : (this.env.lastChat?.() ?? "");
            const hit = matchWild(txt, args[2]);
            matched = (args[1] === "=" || args[1] === "==" || args[1].toUpperCase() === "LIKE") ? hit : !hit;
            jmp = args[3];
          } else if (args.length >= 4) {
            let cur = 0;
            if (key === "人物血") cur = st?.hp ?? 0;
            else if (key === "人物气") cur = st?.mp ?? 0;
            else if (key === "人物等级") cur = st?.level ?? 0;
            else if (key === "转数" || key === "人物转数") cur = st?.trans ?? 0; // 人物现在转生了几次（check 转数,=,2,跳转）
            else if (key === "石币") cur = this.env.gold();
            else if (key === "战宠血") cur = bp?.hp ?? 0;
            // 血量百分比（四舍五入前取整）：check 战宠血%,<,50,跳转。没有出战宠物算 0%
            else if (key === "战宠血%") cur = bp && bp.maxHp > 0 ? Math.floor((bp.hp * 100) / bp.maxHp) : 0;
            else if (key === "人物血%") cur = st && st.maxHp > 0 ? Math.floor((st.hp * 100) / st.maxHp) : 0;
            else if (key === "战宠等级") cur = bp?.level ?? 0;
            else if (key === "战宠忠") cur = bp?.loyalty ?? 0;
            else if (key === "队伍人数" || key === "队伍") cur = this.env.partyCount();
            else if (key === "原地遇敌") cur = this.env.autoEncount() && !this.eoDesynced() ? 1 : 0; // ASSA 的安全设置（血少、宠物阵亡……）会把它关掉
            // 这次脚本开始之后人物战败了几场：人物倒下后服务端就地复活、血回到 1，脚本补完血会接着打，不数这个就会一直倒下去
            else if (key === "战败次数") cur = Math.max(0, this.lostNow() - this.lostBase);
            else cur = this.env.getFlag?.(key) ? 1 : 0; // ASSA 开关（check 自动清包,=,1,跳转）：开 = 1、关或不认得 = 0
            matched = cmpVal(cur, args[1], this.resolveNum(args[2]));
            jmp = args[3];
          }
          if (matched && jmp) this.jump(jmp);
          break;
        }

        case "set": {
          // set 只打,地灵兽|灵兽：战斗设定里的「只打」（场上没有这些敌人就逃跑），脚本这次运行结束后改回开跑前的值；写 0 就是不限
          if (args.length >= 2 && args[0].trim() === "只打") {
            const v = args.slice(1).join(",").trim();
            this.env.setText?.("只打", v === "0" ? "" : v);
            break;
          }
          // set 够数停遇敌,地灵石,14：背包里的地灵石到 14 个，战斗一收场服务端就关原地遇敌（脚本在战斗中不跑，自己数要过好几场才轮到）；
          // 写 0 取消。停一次就失效；脚本停下时自动取消
          if (args.length >= 2 && args[0].trim() === "够数停遇敌") {
            const nm = args[1].trim(), n = args.length >= 3 ? Math.floor(this.resolveNum(args[2])) : 0;
            if (nm === "0" || n <= 0) { this.stopItemSet = false; this.env.sendChat("/eo stopitem off"); }
            else { this.stopItemSet = true; this.env.sendChat(`/eo stopitem ${nm} ${n}`); }
            break;
          }
          // set 敌人上限,2：一场敌人超过 2 只就逃跑；set 宠物血线停遇敌,60：每场战后出战宠血量低于 60% 就关原地遇敌；
          // set 宠物残血防御,50：出战宠血量低于 50% 就自动防御保命。改的都是外挂面板上看得到的那一项，脚本这次运行结束后改回开跑前的值；写 0 就是不管
          // set 捉宠方案,1：战设页「捉宠方案」（1 磨血加放毒 / 2 直接放毒 / 3 直接抓），同上，脚本结束或抓完后改回
          if (args.length >= 2 && ["敌人上限", "宠物血线停遇敌", "宠物残血防御", "捉宠方案"].includes(args[0].trim())) {
            this.env.setText?.(args[0].trim(), String(Math.max(0, Math.min(100, this.resolveNum(args[1])))));
            break;
          }
          if (args.length >= 2) {
            const on = args[1] === "1" || args[1].toLowerCase() === "true" || args[1] === "开";
            this.env.setFlag(args[0], on);
          }
          break;
        }

        case "lockpet":
          this.env.setLockPet(argStr);
          break;

        case "say": {
          // 玩家自己能用的斜杠指令（快捷传送、分身、原地遇敌……）照送；其余斜杠指令是 GM 指令，脚本不送
          const lowSay = argStr.toLowerCase();
          const playerSlash = /^\/(ps_|eo\b|stay\b|qwarp\b|clone\b|era\b|mapinfo\b|pokedex|petrecycle\b|petbox\b|clan\b|tell\b)/.test(lowSay);
          if (argStr.startsWith("/") && !playerSlash) this.env.log(`[脚本] 不送 GM 指令，已跳过：${argStr.length > 40 ? argStr.slice(0, 40) + "…" : argStr}`, "warn");
          else this.env.sendChat(argStr);
          break;
        }

        case "runscript": {
          // runscript 内置脚本标题（写标题里独一无二的一段就行，例：runscript 琉璃洞窟·大地的羁绊）：跑另一套内置脚本，它 end / 跑到尾（含 .end.）就回到这一行的下一行接着走；
          // 那一套有自己的行、标签、call 栈（标签不会和这一层撞名），变量和 ASSA 开关是共用的。它半路停下（打输、超时）也是回到这里，要不要往下做由这一层看任务日志自己判断。
          // 找不到、不止一套、嵌套超过 3 层都直接停下说原因，不会静默略过
          const key = argStr.trim();
          const titles = Object.keys(BUILTIN_FOR_RUN);
          const hit = key ? (titles.includes(key) ? [key] : titles.filter((t) => t.includes(key))) : [];
          if (hit.length !== 1) { this.stop(`runscript 找不到唯一的内置脚本「${key}」（对上 ${hit.length} 套）`); return; }
          if (this.frames.length >= 3) { this.stop("runscript 嵌套太深（超过 3 层）"); return; }
          const ex = expandSnippets(BUILTIN_FOR_RUN[hit[0]]);
          if (ex.missing.length) { this.stop(`「${hit[0]}」用到不存在的共用片段 ${ex.missing.join("、")}，没有开跑`); return; }
          this.lostBase = this.lostNow(); // 进一套子脚本：「战败次数」从这里重新数（连做里后面的洞窟不把前面洞窟倒下的次数算进去）
          this.frames.push({ lines: this.lines, labels: this.labels, callStack: this.callStack, pc: this.pc, inEndHook: this.inEndHook, title: this.frameTitle });
          this.lines = ex.text.split(/\r?\n/);
          this.labels = labelMap(this.lines);
          this.callStack = [];
          this.pc = 0;
          this.inEndHook = false;
          this.frameTitle = hit[0].replace(/^【[^】]*】/, "").split(/[（( ]/)[0];
          this.env.log(`[脚本] 开始跑「${hit[0]}」`, "gold");
          return;
        }

        case "itemstore": {
          // itemstore 名字1|名字2…：背包里名字对得上的道具存进随身寄放（每种名字一条 /itemstore，每件收寄放费，同名的整批存；名字前写 = 要一模一样，同 ifitem）。
          // 和 stashbag 不同：只存点名的，不记进 unstashbag 的清单（以后别的脚本 unstashbag 不会把它们取回来）；存得进几件看背包，说不清的用 ifitem 复查
          const specs = splitBar(argStr);
          const names: string[] = [];
          for (const it of this.bagItems()) if (specs.some((sp) => itemNameIs(it.name, sp)) && !names.includes(it.name)) names.push(it.name);
          this.job = { kind: "store", steps: names.map((name) => ({ name, n: 0, before: 0 })), i: 0, nextAt: 0, keep: [], setLeft: false, norec: true };
          return;
        }

        case "poolinfo": {
          // poolinfo：问服务端随身寄放现在存了多少（/poolinfo）。回来后变量 pool_items（道具已存几件）、pool_items_max（上限）、pool_pets、pool_pets_max（宠物）；4 秒没回话这四个都是 -1
          ["pool_items", "pool_items_max", "pool_pets", "pool_pets_max"].forEach((k) => this.vars.set(k, -1));
          this.poolQ = { token: ++this.poolSeq, deadline: now + 4000 };
          this.env.sendChat(`/poolinfo ${this.poolQ.token}`);
          this.waitUntil = now + 300;
          return;
        }
      }
    }
  }
}
