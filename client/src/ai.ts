// 自动战斗与 ASSA 战斗设置数据结构、多方案预设与持久化（localStorage `sa.ai.<角色名>`）。
// 战斗决策由 aismart.ts 执行；设定窗口在 ASSA 面板（assa.ts，游戏内旧版简化窗口 aisetting.ts 已删）。
// 也放补血时「用哪个精灵 / 哪块肉」的共用判断（脚本 heal、ASSA 原地补 / 战后补、智能战斗都用这一份）。

import type { InvItem } from "./proto.gen.ts";

export type AiTarget = "auto" | "self" | "pet" | "owner" | "enemy" | "allies" | "enemies" | "all";
export const TARGET_LABEL: Record<AiTarget, string> = {
  auto: "自动", self: "自己", pet: "宠物", owner: "主人", enemy: "敌人", allies: "我方全体", enemies: "敌方全体", all: "全体",
};

// 「智能评估」原本和「前排优先」完全一样（敌方前排从上到下 → 后排，分身队才打得出合击），已并入前排优先；旧存档的 auto 读成 front
export type TargetPolicy = "front" | "lowestHp" | "highestHp" | "highestLv" | "lowestLv" | "back";
export const TARGET_POLICY_LABEL: Record<TargetPolicy, string> = {
  front: "前排优先",
  lowestHp: "优先残血",
  highestHp: "优先高血",
  highestLv: "优先高等级",
  lowestLv: "优先低等级",
  back: "后排优先",
};

/** 捉宠方案：1 先普攻压血再放毒磨血（三段式）、2 不普攻直接放毒磨血、3 不打不放毒直接抓 */
export type CapturePlan = 1 | 2 | 3;

/** 一个回合的行动：kind 是 auto（智能判断）、attack（普通攻击）、guard（防御）、magic（人物的精灵，name 是咒术名）、skill（宠物的技能，name 是技能名） */
export interface AiAction { kind: "auto" | "attack" | "guard" | "magic" | "skill"; name: string; target: AiTarget }

export interface AiSettings {
  v: 2;
  healAt: number;          // 人物/骑宠补血时机（0..100%）
  petHealAt: number;       // 战宠独立补血时机（0..100%）
  allyHealAt: number;      // 队友独立补血时机（0..100%）
  mpAt: number;            // 人物自动补气时机（0..100%）
  escape: boolean;         // 打不过就逃跑
  escapeOnFall: boolean;   // 落马立即逃跑
  magic: boolean;          // 用精灵进攻：勾了智能判断才会拿攻击精灵和集火普攻比，划算（例如全体精灵多打几只）才放；默认不勾，只集火普攻
  capture: boolean;        // 自动抓宠
  captureName: string;     // ASSA 锁定宠物名称（支持逗号分隔多个宠名，空为不限）
  captureAnyLv: boolean;   // 允许抓非1级宠（否则只抓1级）
  captureHpPct: number;    // 控血：捉宠方案 1、2 把血压到这条线（%）与可抓线里较低的那个以下才丢捕捉；方案 3 不看（默认 50）
  capturePlan: CapturePlan;// 捉宠方案：1 磨血 + 放毒（默认）/ 2 直接放毒 / 3 直接抓
  captureOne?: boolean;    // 一场只抓一只：抓到之后这场就不再抓（面板「一场只抓一只」；任务脚本 `set 抓一只,1` 改的也是它）
  meat: boolean;           // 战斗结束时把肉丢掉
  targetPolicy: TargetPolicy; // 战斗集火目标策略
  focusName: string;       // 指定优先集火的怪物名（逗号分隔）
  escapeNames: string;     // 遇到就逃：场上有这些敌人立即逃跑（逗号分隔）
  onlyFightNames: string;  // 只打：场上没有这些敌人就逃跑（逗号分隔，留空不限；例：刷灵石只打「灵兽」）
  escapeEnemyCount: number;// 敌人数量 ≥ N 时自动逃跑（0=关闭）
  escapeNonLv1: boolean;   // 非抓宠模式下，场内无1级怪也自动逃跑
  escapeAll: boolean;      // 赶路：普通遇敌一律逃跑（抓宠时不算；NPC 开的战斗、PK 本来就不能逃）
  petGuardAt: number;      // 战宠血量低于该%自动防御保命（0=关闭）
  first: AiAction;         // 人物：第一回合
  intervalEvery: number;   // 人物：每隔 N 回合释放一次指定行动（0=关闭）
  interval: AiAction;      // 人物：间隔回合行动
  then: AiAction;          // 人物：之后每回合
  petFirst: AiAction;      // 宠物：第一回合
  petIntervalEvery: number;// 宠物：每隔 N 回合释放一次指定技能（0=关闭）
  petInterval: AiAction;   // 宠物：间隔回合行动
  petThen: AiAction;       // 宠物：之后每回合
}

export const AUTO: AiAction = { kind: "auto", name: "", target: "auto" };
export const ATTACK: AiAction = { kind: "attack", name: "", target: "auto" };

export function defaultAi(): AiSettings {
  return {
    v: 2,
    healAt: 35,
    petHealAt: 35,
    allyHealAt: 35,
    mpAt: 20,
    escape: true,
    escapeOnFall: false,
    magic: false,
    capture: false,
    captureName: "",
    captureAnyLv: false,
    captureHpPct: 50,
    capturePlan: 1,
    meat: false,
    targetPolicy: "front",
    focusName: "",
    escapeNames: "",
    onlyFightNames: "",
    escapeEnemyCount: 0,
    escapeNonLv1: false,
    escapeAll: false,
    captureOne: false,
    petGuardAt: 0,
    first: { ...ATTACK },
    intervalEvery: 0,
    interval: { ...ATTACK },
    then: { ...ATTACK },
    petFirst: { ...ATTACK },
    petIntervalEvery: 0,
    petInterval: { ...ATTACK },
    petThen: { ...ATTACK },
  };
}

function action(x: unknown): AiAction {
  const a = x as Partial<AiAction> | undefined;
  const kinds = ["attack", "guard", "magic", "skill"], targets = Object.keys(TARGET_LABEL);
  const tgt = a && typeof a === "object" && targets.includes(a.target as string) ? a.target as AiTarget : "auto";
  if (!a || typeof a !== "object" || !kinds.includes(a.kind as string)) return { kind: "attack", name: "", target: tgt };
  return { kind: a.kind as AiAction["kind"], name: typeof a.name === "string" ? a.name : "", target: tgt };
}

export function normalizeAi(s: unknown): AiSettings {
  const d = defaultAi();
  if (!s || typeof s !== "object") return d;
  const o = s as Record<string, unknown>;
  if (o.v === 2) {
    const pct = (v: unknown, def: number) => typeof v === "number" && v >= 0 && v <= 100 ? Math.round(v / 5) * 5 : def;
    const b = (v: unknown, def: boolean) => typeof v === "boolean" ? v : def;
    const str = (v: unknown, def = "") => typeof v === "string" ? v : def;
    const pol = typeof o.targetPolicy === "string" && o.targetPolicy in TARGET_POLICY_LABEL ? o.targetPolicy as TargetPolicy : d.targetPolicy;
    const cnt = typeof o.escapeEnemyCount === "number" && o.escapeEnemyCount >= 0 && o.escapeEnemyCount <= 10 ? Math.round(o.escapeEnemyCount) : 0;
    // 捉宠方案：新存档直接读；旧存档（还是捉宠魔法）一律换成默认的方案 1——用户定「默认 1」，
    // 而旧字段的「关闭」正是旧默认值，分不出是没设过还是特意选的，照控血 100 → 50 的同一个道理当作没设过
    const hasPlan = o.capturePlan === 1 || o.capturePlan === 2 || o.capturePlan === 3;
    const plan: CapturePlan = hasPlan ? o.capturePlan as CapturePlan : d.capturePlan;
    // 控血：旧默认是 100，分不出「没设过」和「特意设成 100」，旧存档读到 100 一律当没设过，换成新默认 50；旧存档里设过别的值保留
    const hp = pct(o.captureHpPct, d.captureHpPct);
    const iv = (v: unknown) => typeof v === "number" && v >= 2 && v <= 20 ? Math.round(v) : 0;
    return {
      v: 2,
      healAt: pct(o.healAt, d.healAt),
      petHealAt: pct(o.petHealAt, pct(o.healAt, d.petHealAt)),
      allyHealAt: pct(o.allyHealAt, pct(o.healAt, d.allyHealAt)),
      mpAt: pct(o.mpAt, d.mpAt),
      escape: b(o.escape, d.escape),
      escapeOnFall: b(o.escapeOnFall, false),
      magic: b(o.magic, d.magic),
      capture: b(o.capture, d.capture),
      captureName: str(o.captureName),
      captureAnyLv: b(o.captureAnyLv, false),
      captureHpPct: !hasPlan && hp === 100 ? d.captureHpPct : hp,
      capturePlan: plan,
      meat: b(o.meat, d.meat),
      targetPolicy: pol,
      focusName: str(o.focusName),
      escapeNames: str(o.escapeNames),
      onlyFightNames: str(o.onlyFightNames),
      escapeEnemyCount: cnt,
      escapeNonLv1: b(o.escapeNonLv1, false),
      escapeAll: b(o.escapeAll, false),
      captureOne: b(o.captureOne, false),
      petGuardAt: pct(o.petGuardAt, 0),
      first: action(o.first),
      intervalEvery: iv(o.intervalEvery),
      interval: action(o.interval),
      then: action(o.then),
      petFirst: action(o.petFirst),
      petIntervalEvery: iv(o.petIntervalEvery),
      petInterval: action(o.petInterval),
      petThen: action(o.petThen),
    };
  }
  // 旧格式兼容
  if (Array.isArray(o.limit) && Array.isArray(o.other)) {
    const lim = Number(o.limit[0]);
    if (lim >= 0 && lim <= 100) d.healAt = d.petHealAt = d.allyHealAt = Math.round(lim / 5) * 5;
    d.meat = !!o.other[0]; d.capture = !!o.other[1];
    if (o.other.length > 3) d.escape = !!o.other[3];
    if (o.other.length > 4) d.magic = !!o.other[4];
  }
  return d;
}

export function loadAi(name: string): AiSettings {
  try {
    return normalizeAi(JSON.parse(localStorage.getItem(`sa.ai.${name}`) ?? "null"));
  } catch {
    return defaultAi();
  }
}

export function saveAi(name: string, s: AiSettings) {
  try { localStorage.setItem(`sa.ai.${name}`, JSON.stringify(s)); } catch { /* ignore */ }
}

// 多套战斗方案预设（ASSA 经典方案切换）
export const BUILTIN_AI_PROFILES: Record<string, AiSettings> = {
  // 日常效率练级：人物与战宠全部普通攻击，战斗内补血全部 35%、补气 30%、战宠残血防御 10%、目标策略前排
  "日常效率练级": { ...defaultAi(), healAt: 35, petHealAt: 35, allyHealAt: 35, mpAt: 30, petGuardAt: 10, targetPolicy: "front", escape: true, magic: true,
    first: { ...ATTACK }, intervalEvery: 0, interval: { ...ATTACK }, then: { ...ATTACK },
    petFirst: { ...ATTACK }, petIntervalEvery: 0, petInterval: { ...ATTACK }, petThen: { ...ATTACK } },
  "高难Boss/爬塔": { ...defaultAi(), healAt: 55, petHealAt: 50, allyHealAt: 50, mpAt: 30, targetPolicy: "highestLv", escape: false, magic: true, petGuardAt: 25 },
  "精准抓1级宠(控血)": { ...defaultAi(), healAt: 45, petHealAt: 40, capture: true, captureAnyLv: false, captureHpPct: 45, magic: false, escape: true },
};

/**
 * 方案里一并保存的「平时」页设定（补给与清包那一框；键名与取值范围由 assa.ts 的 PROFILE_DAILY_KEYS / parseBotOpts 管，这里只负责存取）。
 * 内置方案只写用户点名的几项，没写的加载时不动。
 */
export type ProfileDaily = Record<string, unknown>;
export const BUILTIN_AI_DAILY: Record<string, ProfileDaily> = {
  "日常效率练级": { postHpPct: 100, postPetHpPct: 100 },
};

const PROFILE_KEY = "sa.assa.ai.profiles";

export function loadAiProfiles(): Record<string, AiSettings> {
  const out: Record<string, AiSettings> = { ...BUILTIN_AI_PROFILES };
  for (const [k, v] of Object.entries(loadCustomProfiles())) out[k] = normalizeAi(v);
  return out;
}

/** 这个方案带的「平时」页设定；没带（旧版存的自订方案）回 null，加载时平时页不动 */
export function aiProfileDaily(name: string): ProfileDaily | null {
  const custom = loadCustomProfiles();
  if (name in custom) {
    const d = (custom[name] as { daily?: unknown } | null)?.daily;
    return d && typeof d === "object" ? d as ProfileDaily : null;
  }
  return BUILTIN_AI_DAILY[name] ?? null;
}

export function saveAiProfile(name: string, s: AiSettings, daily?: ProfileDaily) {
  const custom = loadCustomProfiles();
  custom[name] = daily ? { ...normalizeAi(s), daily } : normalizeAi(s);
  try { localStorage.setItem(PROFILE_KEY, JSON.stringify(custom)); } catch { /* ignore */ }
}

function loadCustomProfiles(): Record<string, unknown> {
  try {
    const raw = JSON.parse(localStorage.getItem(PROFILE_KEY) ?? "null");
    if (raw && typeof raw === "object") return raw as Record<string, unknown>;
  } catch { /* ignore */ }
  return {};
}

/** 能不能删：只有自订方案能删。内置方案写在程序里删不掉（另存同名的自订方案会盖过它，删掉自订的就回到内置的） */
export function aiProfileDeletable(name: string): boolean {
  return name in loadCustomProfiles();
}

/** 删自订方案；真的删掉了回 true（内置方案、不存在的回 false） */
export function deleteAiProfile(name: string): boolean {
  const raw = loadCustomProfiles();
  if (!(name in raw)) return false;
  delete raw[name];
  try { localStorage.setItem(PROFILE_KEY, JSON.stringify(raw)); } catch { return false; }
  return true;
}

// ---------------- 补血用什么：共用判断 ----------------

/** 任务道具（服务端在 flags 加 64）：要交给 NPC 的东西，自动吃、丢肉、自动清包都跳过 */
export function isQuestItem(it: InvItem): boolean {
  return ((it.flags ?? 0) & 64) !== 0;
}

/** 回耐久力（血）的道具：肉、补血药。在背包、能用、不是任务道具（flags 64，要交给 NPC 的）、说明写着回复耐久力 / 体力 */
export function isHealItem(it: InvItem): boolean {
  const memo = it.memo ?? "";
  return it.slot >= 9 && !!it.usable && !isQuestItem(it) && /耐久力|体力/.test(memo) && memo.includes("回复");
}

/** 道具说明上写的回复量（「回复…N」的 N；没写数字当 100） */
export function healAmount(it: InvItem): number {
  const memo = it.memo ?? "";
  const m = /回复\D*(\d+)/.exec(memo) ?? /(\d+)/.exec(memo);
  return m ? Number(m[1]) : 100;
}

/** 回气的道具（不回耐久力的那种） */
export function isMpItem(it: InvItem): boolean {
  const memo = it.memo ?? "";
  return it.slot >= 9 && !!it.usable && !isQuestItem(it) && memo.includes("气") && memo.includes("回复") && !memo.includes("耐久力");
}

/**
 * 装备上的补血精灵。forPet：要补宠物只能用滋润（MAGIC_OtherRecovery），治愈（MAGIC_Recovery）只能补自己。
 * inBattle：战斗中不能用「只能平时用」的（magicField 2）；平时不能用「只能战斗用」的（magicField 1）
 */
export function isHealMagic(it: InvItem, forPet: boolean, inBattle: boolean): boolean {
  if (it.slot >= 9) return false;
  if (it.magicField === (inBattle ? 2 : 1)) return false;
  return it.magicFunc === "MAGIC_OtherRecovery" || (!forPet && it.magicFunc === "MAGIC_Recovery");
}

/**
 * 平时补一口血：先放补血精灵（气够才放，滋润优先），没有再吃一块回耐久力的道具。
 * magic / item 设成 false 就不用那一种；skip 是这一轮已经拿去补别人的道具格。都没有回 null
 */
export function pickFieldHeal(inv: InvItem[], mp: number, forPet: boolean,
  opt: { magic?: boolean; item?: boolean; skip?: Set<number> } = {}): { kind: "magic" | "item"; it: InvItem } | null {
  if (opt.magic !== false) {
    const ok = (it: InvItem) => (it.magicMp ?? 0) <= mp;
    const m = inv.find((it) => isHealMagic(it, true, false) && ok(it)) ?? inv.find((it) => isHealMagic(it, forPet, false) && ok(it));
    if (m) return { kind: "magic", it: m };
  }
  if (opt.item !== false) {
    const it = inv.find((x) => isHealItem(x) && !opt.skip?.has(x.slot));
    if (it) return { kind: "item", it };
  }
  return null;
}

/** 送出的指令（battle.ts 换成 BattleCommand / BattlePetCommand） */
export interface AiCommand {
  kind: "magic" | "item" | "attack" | "guard" | "capture" | "escape" | "none" | "skip";
  target: number;
  item: number;
  label: string;         // 播放时右下角显示的字
  chat: string[];        // 聊天栏的提示
  pet: [number, number]; // "W|技能|目标"，-1 是 FF
  key?: string;          // 学习用：这次行动的种类（aismart.ts AiMemory）
  petKey?: string;
}
