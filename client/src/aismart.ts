// 智能自动战斗（整合完整 ASSA 战斗设置：独立人物/战宠/队友/气力阈值、集火目标策略、遇怪黑白名单逃跑、控血精准抓宠、战宠残血防御保命）。

import type { InvItem, PetSkill } from "./proto.gen.ts";
import { healAmount, isHealItem, isHealMagic, isMpItem, type AiCommand, type AiSettings, type AiTarget, type TargetPolicy } from "./ai.ts";

export interface SmartFighter {
  slot: number; name: string; hp: number; maxHp: number; mp: number; maxMp?: number; level: number; status: number; gone: boolean;
  rideHp?: number; rideMaxHp?: number;
}

export interface SmartContext {
  me: number;
  first: boolean;
  turn?: number;
  fighters: Map<number, SmartFighter>;
  inv: InvItem[];
  myAtk: number;
  pet: { name: string; atk: number; skills: PetSkill[] } | null;
  capturePlace: boolean;
  /** 宠物栏满了（5 只）：服务端不收，抓不了。和 capturePlace 分开传：这不是「这里不抓」，目标还在场上，要提示并（指定了宠名时）逃跑，别当普通怪打死 */
  petFull?: boolean;
  noEscape: boolean;
  mem: AiMemory;
  /** 猛毒抓宠这一场的状态（battle.ts 每场战斗新建一份；不传就当没有记忆，防呆的 6 次上限就不会累计） */
  capState?: CaptureState;
}

/** 猛毒抓宠（压血 → 放毒 → 抓）每场战斗要记的事：连续放毒几次、是不是已经放弃放毒直接抓 */
export interface CaptureState {
  target: number;   // 正在放毒的目标站位
  casts: number;    // 对这个目标连续放毒几次（见到它中毒就归零）
  castTurn: number; // 最近一次放毒是第几回合（同一回合被问两次不重复计数）
  fallback: boolean; // 身上没有可用的毒精灵（没带或气不够）的提示这一场已经说过了
  fbGrabs?: number;  // 没有毒可放、血还在可抓线以上时直接抓了几次（到 FALLBACK_GRAB_LIMIT 还没抓到就逃，不在一场里硬抓几百回合）
  fbTurn?: number;   // 最近一次这样抓是第几回合（同一回合被问两次不重复计数）
  giveUp: boolean;   // 连放 6 次毒都没中：血在可抓线以下照常抓，还在线上就逃跑（不能逃的战斗才直接抓）
  fullTold?: boolean; // 宠物栏满了的提示这一场已经说过了（每场最多一次）
}
export const newCaptureState = (): CaptureState => ({ target: -1, casts: 0, castTurn: -1, fallback: false, giveUp: false, fullTold: false });
/** 连续放毒这么多次都没让目标中毒，就放弃放毒直接抓 */
export const POISON_TRY_LIMIT = 6;
/** 没有毒可放、目标的血还在可抓线以上：直接抓这么多次还没抓到就逃跑（血太多时成功率是 0，抓再久也没用） */
export const FALLBACK_GRAB_LIMIT = 10;

/**
 * 猛毒抓宠的「可抓线」（客户端估算，比服务端 CaptureRate 略保守）：
 * 服务端 (10 − HP²/最大HP + (我等级 − 它等级)/2 + …) > 0 才抓得到，这里把「10 + 敏捷/难度/运气」保守看成 8，
 * HP ≤ floor(sqrt(最大HP × (8 + 等级差/2))) 视为有机会；括号内 ≤ 0 时线取 1。
 * 我等级 + 5 < 它等级 时服务端恒为 0（不能抓），回 -1。
 */
export function captureLine(maxHp: number, myLevel: number, targetLevel: number): number {
  if (myLevel + 5 < targetLevel) return -1;
  const k = 8 + (myLevel - targetLevel) / 2;
  if (k <= 0) return 1;
  return Math.max(1, Math.floor(Math.sqrt(Math.max(0, maxHp) * k)));
}

const DISABLED = new Set([2, 3, 4, 9]);
const STATUS_CHAR: Record<number, string> = { 1: "毒", 2: "麻", 3: "眠", 4: "石", 5: "醉", 6: "乱", 8: "毒" };
const ME_WEIGHT = 1.3, PLAYER_WEIGHT = 1.15, PET_WEIGHT = 1.0;

const PET_GUARD = new Set(["PETSKILL_Guardian"]);
const PET_DEFEND = new Set(["PETSKILL_NormalGuard", "PETSKILL_SetDuck", "PETSKILL_Barrier"]);
const PET_MERCY = "PETSKILL_ShowMercy";
const PET_AVOID = new Set(["PETSKILL_Retrace", "PETSKILL_Steal", "PETSKILL_Steal2", "PETSKILL_StealMoney", "PETSKILL_Abduct",
  "PETSKILL_Temptation", "PETSKILL_BecomePig", "PETSKILL_Vary", "PETSKILL_Ride", "PETSKILL_Merge", "PETSKILL_Inslay", "PETSKILL_Upinslay",
  "PETSKILL_Sacrifice", "PETSKILL_ProvokeFight", "PETSKILL_None", "PETSKILL_Regret", "PETSKILL_Take", "PETSKILL_Relifeact", "PETSKILL_Nocast",
  "PETSKILL_SetMagicPet", "PETSKILL_BattleModel", "PETSKILL_Hector", "PETSKILL_Lighttakeed", "PETSKILL_Mucus", "PETSKILL_Sars", PET_MERCY]);

function splitWords(s: string | undefined): string[] {
  return (s ?? "").split(/[,，、;；|]+/).map((x) => x.trim()).filter(Boolean);
}

function matchAny(name: string, words: string[]): boolean {
  return words.some((w) => name.includes(w));
}

function petSkillPrior(sk: PetSkill): number {
  const m = /攻%([+-]\d+)/.exec(sk.option);
  let k = m ? 1 + Number(m[1]) / 100 : 1;
  if (sk.func === "PETSKILL_ContinuationAttack") k *= Math.max(1, Number(sk.option) || 2) * 0.6;
  if (sk.func === "PETSKILL_AttackMagic") k *= 0.8;
  return k;
}

/**
 * 攻击精灵一下打多少的预估（还没放过、AiMemory 没学到时用）：参数「火|200|4」是属性、威力、魔法等级，
 * 服务端伤害约 威力 × (1 + 等级/10) × 熟练度系数（magic.go attackMagic），熟练度看不到，先抓一半；放过之后改用实际打出来的平均值
 */
function magicPrior(m: InvItem, atkPrior: number): number {
  const [, pw, lv] = (m.magicOption ?? "").split("|").map((x) => Number(x) || 0);
  return Math.max(atkPrior * 0.8, pw > 0 ? pw * (1 + lv / 10) * 0.5 : 0);
}

type Stat = [number, number];

export class AiMemory {
  readonly name: string;
  private key: string;
  enemyHit: Record<string, Stat> = {};
  act: Record<string, Stat> = {};
  /** 每种行动打出过的最大单下伤害（会心一击也算）：猛毒抓宠的「压血」用它判断再打一下会不会把目标打死（平均值太乐观） */
  maxHit: Record<string, number> = {};
  constructor(name: string) {
    this.name = name;
    this.key = `sa.ai.learn.${name}`;
    try {
      const j = JSON.parse(localStorage.getItem(this.key) ?? "null");
      if (j) { this.enemyHit = j.enemyHit ?? {}; this.act = j.act ?? {}; this.maxHit = j.maxHit ?? {}; }
    } catch { /* ignore */ }
  }
  private static add(t: Record<string, Stat>, k: string, v: number) {
    const s = t[k] ?? [v, 0];
    s[1] = Math.min(s[1] + 1, 30);
    s[0] += (v - s[0]) / s[1];
    t[k] = s;
  }
  get(k: string, prior: number): number { return this.act[k]?.[0] ?? prior; }
  /** 打出过的最大单下伤害；没有记录返回 undefined */
  getMax(k: string): number | undefined { return this.maxHit[k]; }
  threat(name: string, prior: number): number { return this.enemyHit[name]?.[0] ?? prior; }
  observe(events: { actor: number; target: number; damage: number; result: string; kind: string }[],
    names: (slot: number) => string, mySide: (slot: number) => boolean, me: number, actKey: string, petKey: string) {
    for (const e of events) {
      if (e.actor < 0 || e.target < 0 || !["attack", "counter", "magic", "skill"].includes(e.kind)) continue;
      const missed = e.result === "dodge" || e.result === "miss";
      if (!mySide(e.actor) && mySide(e.target)) {
        if (!missed && e.damage > 0) AiMemory.add(this.enemyHit, names(e.actor), e.damage);
      } else if (e.actor === me && actKey && !mySide(e.target)) {
        AiMemory.add(this.act, actKey, missed ? 0 : e.damage);
        if (!missed && e.damage > (this.maxHit[actKey] ?? 0)) this.maxHit[actKey] = e.damage;
      }
      else if (e.actor === me + 5 && petKey && !mySide(e.target)) AiMemory.add(this.act, petKey, missed ? 0 : e.damage);
    }
  }
  save() { try { localStorage.setItem(this.key, JSON.stringify({ enemyHit: this.enemyHit, act: this.act, maxHit: this.maxHit })); } catch { /* */ } }
}

// 屏幕视觉攻击顺序：敌方前排从上到下 (19,17,15,16,18) → 敌方后排从上到下 (14,12,10,11,13)
const VISUAL_ORDER_ENEMY = [19, 17, 15, 16, 18, 14, 12, 10, 11, 13];
const VISUAL_ORDER_ALLY = [9, 7, 5, 6, 8, 4, 2, 0, 1, 3];
function visualRank(slot: number, me: number): number {
  const order = me < 10 ? VISUAL_ORDER_ENEMY : VISUAL_ORDER_ALLY;
  const idx = order.indexOf(slot);
  return idx >= 0 ? idx : 99;
}

/** 按 ASSA 目标策略与指定优先怪名排序敌方候选（预设「前排优先」严格按前排从上到下 → 后排从上到下） */
function pickEnemyByPolicy(list: SmartFighter[], policy: TargetPolicy, focusWords: string[], me: number): SmartFighter | undefined {
  if (!list.length) return undefined;
  const focused = focusWords.length ? list.filter((e) => matchAny(e.name, focusWords)) : [];
  const pool = focused.length ? focused : list;
  const enemyBase = me < 10 ? 10 : 0;
  const sorted = [...pool].sort((a, b) => {
    switch (policy) {
      case "lowestHp": return a.hp - b.hp || visualRank(a.slot, me) - visualRank(b.slot, me);
      case "highestHp": return b.hp - a.hp || visualRank(a.slot, me) - visualRank(b.slot, me);
      case "highestLv": return b.level - a.level || visualRank(a.slot, me) - visualRank(b.slot, me);
      case "lowestLv": return a.level - b.level || visualRank(a.slot, me) - visualRank(b.slot, me);
      case "back": {
        const ab = a.slot < enemyBase + 5 ? 0 : 1;
        const bb = b.slot < enemyBase + 5 ? 0 : 1;
        return ab - bb || visualRank(a.slot, me) - visualRank(b.slot, me);
      }
      default: return visualRank(a.slot, me) - visualRank(b.slot, me); // front
    }
  });
  return sorted[0];
}

interface Plan { value: number; kind: AiCommand["kind"]; target: number; item: number; label: string; key: string; hits: Map<number, number> }

export function smartChoose(s: AiSettings, c: SmartContext): AiCommand & { key: string; petKey: string } {
  const out: AiCommand & { key: string; petKey: string } = { kind: "none", target: -1, item: -1, label: "", chat: [], pet: [-1, -1], key: "", petKey: "" };
  const me = c.me, pet = me + 5, mine = (i: number) => (i < 10) === (me < 10);
  const side = me < 10 ? 20 : 21, otherSide = me < 10 ? 21 : 20;
  const f = (i: number) => { const x = c.fighters.get(i); return x && !x.gone ? x : undefined; };
  const meF = f(me);
  if (!meF) { out.kind = "skip"; return out; }
  // 主人倒下：人这回合没有指令（skip）——下面人的部分全部跳过（done），直接走到宠物决策。
  // 注意（2026-11-30）：战斗画面里人物倒下后已不再调用本函数、不发任何指令（宠物由服务端随机行动）；这里只保留纯决策的行为
  const ownerDown = meF.hp <= 0;
  if (ownerDown) out.kind = "skip";
  const allies = [...c.fighters.values()].filter((x) => !x.gone && mine(x.slot));
  const aliveAllies = allies.filter((x) => x.hp > 0);
  const enemies = [...c.fighters.values()].filter((x) => !x.gone && !mine(x.slot) && x.hp > 0);
  if (enemies.length === 0) { out.kind = ownerDown ? "skip" : "attack"; return out; }

  let done = ownerDown;
  const send = (kind: AiCommand["kind"], target: number, item: number, label: string, key = "") => {
    out.kind = kind; out.target = target; out.item = item; out.label = label; out.key = key; done = true;
  };

  // ASSA 遇怪条件逃跑（落马逃跑 / 遇到就逃 / 只打指定敌人 / 敌人数 / 非1级逃跑）：人倒下了逃不了，不判断
  if (!c.noEscape && !ownerDown) {
    if (s.escapeOnFall && (meF.rideMaxHp ?? 0) > 0 && (meF.rideHp ?? 0) <= 0) {
      send("escape", -1, -1, "落马，立即逃跑");
      return out;
    }
    const escWords = splitWords(s.escapeNames);
    if (escWords.length && enemies.some((e) => matchAny(e.name, escWords))) {
      send("escape", -1, -1, `遇到 ${escWords.join("、")}，逃跑`);
      return out;
    }
    const onlyWords = splitWords(s.onlyFightNames);
    if (onlyWords.length && !enemies.some((e) => matchAny(e.name, onlyWords))) {
      send("escape", -1, -1, `没有要打的敌人（${onlyWords.join("、")}），逃跑`);
      return out;
    }
    if ((s.escapeEnemyCount ?? 0) > 0 && enemies.length >= s.escapeEnemyCount) {
      send("escape", -1, -1, `敌人数 ${enemies.length} ≥ ${s.escapeEnemyCount}，逃跑`);
      return out;
    }
    if (s.escapeAll && !s.capture) {
      send("escape", -1, -1, "赶路中，逃跑");
      return out;
    }
    if (s.escapeNonLv1 && !s.capture && !enemies.some((e) => e.level === 1)) {
      send("escape", -1, -1, "无 1 级宠，逃跑");
      return out;
    }
  }

  // 抓宠目标匹配（支持逗号分隔多宠名）
  const capWords = splitWords(s.captureName);
  const capMatch = (e: SmartFighter) => (s.captureAnyLv || e.level === 1) && (!capWords.length || matchAny(e.name, capWords));
  // 宠物栏满了：场上有符合条件的抓宠目标，但抓不了。
  //   指定了宠名：提示一句，这一场逃跑，不去打它（不能逃的战斗才照旧打）；没指定宠名：提示一句「这场不抓」，行为照旧。每场最多提示一次。
  const fullTarget = s.capture && c.capturePlace && c.petFull ? enemies.find(capMatch) : undefined;
  if (fullTarget) {
    const told = c.capState?.fullTold ?? false;
    if (c.capState) c.capState.fullTold = true;
    if (capWords.length) {
      if (!told) out.chat.push(`[ASSA] 宠物栏满了，抓不了：${fullTarget.name}`);
      if (!c.noEscape && !ownerDown) { send("escape", -1, -1, `宠物栏满了，抓不了(${fullTarget.name})，逃跑`); out.pet = [-1, -1]; return out; }
    } else if (!told) out.chat.push("[ASSA] 宠物栏满了，这场不抓");
  }

  const threat = (e: SmartFighter) => DISABLED.has(e.status) ? 0 : c.mem.threat(e.name, e.level * 2.5 + 10);
  const totalThreat = enemies.reduce((a, e) => a + threat(e), 0), maxThreat = Math.max(...enemies.map(threat));
  const incoming = totalThreat / Math.max(1, aliveAllies.length) + maxThreat * 0.5;
  const weight = (x: SmartFighter) => x.slot === me ? ME_WEIGHT : x.slot % 10 < 5 ? PLAYER_WEIGHT : PET_WEIGHT;
  const limitFor = (x: SmartFighter) => {
    if (x.slot === me) return s.healAt / 100;
    if (x.slot === pet) return (s.petHealAt ?? s.healAt) / 100;
    return (s.allyHealAt ?? s.healAt) / 100;
  };
  const needs = aliveAllies.map((x) => {
    const lim = limitFor(x);
    const riding = (x.rideMaxHp ?? 0) > 0 && (x.rideHp ?? 0) > 0;
    const injured = x.maxHp > 0 && x.hp < x.maxHp * 0.70;
    const lethal = injured && x.hp - incoming * 1.2 <= 0;
    const low = x.hp < x.maxHp * lim || (riding && x.rideHp! < x.rideMaxHp! * (s.healAt / 100));
    const deficit = x.maxHp - x.hp + (riding ? x.rideMaxHp! - x.rideHp! : 0);
    return { x, lethal, deficit, need: lethal || low ? deficit * weight(x) * (lethal ? 2 : 1) : 0 };
  }).filter((n) => n.need > 0).sort((a, b) => b.need - a.need);

  const spells = c.inv.filter((it) => it.magic && it.magicField !== 2 && it.magicMp <= meF.mp);
  // 任务道具（服务端 flags 64）不拿来吃：那是要交给 NPC 的
  const items = c.inv.filter((it) => it.slot >= 9 && !((it.flags ?? 0) & 64));
  const healItems = c.inv.filter(isHealItem);

  // 补血
  if (!done && needs.length) {
    const heals = spells.filter((m) => isHealMagic(m, false, true));
    const group = heals.filter((m) => m.magicTarget === 2 || m.magicTarget === 8).sort((a, b) => Number(b.magicOption) - Number(a.magicOption))[0];
    if (needs.length >= 2 && group) send("magic", side, group.slot, `全体补血：${group.magic}`);
    else {
      const t = needs[0].x, deficit = needs[0].deficit;
      const single = heals.filter((m) => m.magicTarget === 1 || (m.magicTarget === 0 && t.slot === me));
      const meat = healItems.find((it) => it.name.includes("肉"));
      const pick = <T,>(list: T[], amount: (x: T) => number) =>
        [...list].sort((a, b) => amount(a) - amount(b)).find((x) => amount(x) >= deficit) ?? [...list].sort((a, b) => amount(b) - amount(a))[0];
      const m = pick(single, (x) => Number(x.magicOption) || 0), it = meat ?? pick(healItems, healAmount);
      if (m) send("magic", t.slot, m.slot, `补血：${t.name}`);
      else if (it) send("item", t.slot, it.slot, `补血：${t.name}（${it.name}）`);
      else if (group) send("magic", side, group.slot, `全体补血：${group.magic}`);
      else out.chat.push("智能战斗：有人耐久力低于补血时机，但身上没有补血的精灵或道具");
    }
  }

  // 复活
  if (!done) {
    const dead = allies.filter((x) => x.hp <= 0 && x.slot !== me).sort((a, b) => weight(b) - weight(a))[0];
    if (dead) {
      const m = spells.find((x) => x.magicFunc === "MAGIC_Ressurect" || x.magicFunc === "MAGIC_ResAndDef");
      const it = items.find((x) => x.memo.includes("气绝回复"));
      if (m) send("magic", dead.slot, m.slot, `复活：${dead.name}`);
      else if (it) send("item", dead.slot, it.slot, `复活：${dead.name}（${it.name}）`);
    }
  }

  // 解状态
  if (!done) {
    const cures = spells.filter((m) => m.magicFunc === "MAGIC_StatusRecovery");
    for (const x of aliveAllies) {
      const bad = (DISABLED.has(x.status) && x.slot !== me) || ((x.status === 1 || x.status === 8) && x.hp < x.maxHp * 0.3);
      if (!bad) continue;
      const ch = STATUS_CHAR[x.status];
      const m = cures.find((m) => m.magicOption === "全" || (ch && m.magicOption.includes(ch)));
      if (m) { send("magic", m.magicTarget === 2 || m.magicTarget === 8 ? side : x.slot, m.slot, `解除状态：${x.name}`); break; }
    }
  }

  // 补气（支持 ASSA 独立 mpAt% 阈值 + 放不了补血精灵兜底）
  if (!done) {
    const mpItem = c.inv.find(isMpItem);
    if (mpItem) {
      const allHeals = c.inv.filter((it) => it.magicFunc === "MAGIC_Recovery");
      const cheapest = allHeals.length ? Math.min(...allHeals.map((m) => Math.floor(m.magicMp * 80 / 100))) : 0;
      const maxMp = meF.maxMp && meF.maxMp > 0 ? meF.maxMp : 100;
      const lowMp = (s.mpAt ?? 20) > 0 && meF.mp < maxMp * ((s.mpAt ?? 20) / 100);
      if ((allHeals.length && meF.mp < cheapest) || lowMp) {
        send("item", me, mpItem.slot, `补气(${mpItem.name})`);
      }
    }
  }

  const captureTarget = s.capture && c.capturePlace && !c.petFull ? enemies.find(capMatch) : undefined;

  // 进攻候选
  const hp = new Map(enemies.map((e) => [e.slot, e.hp]));
  const atkPrior = Math.max(1, c.myAtk * 0.5);
  const focusWords = splitWords(s.focusName);
  const value = (hits: Map<number, number>, cost: number) => {
    let v = -cost;
    for (const [slot, d] of hits) {
      const e = f(slot)!, left = hp.get(slot) ?? 0;
      const focusBonus = focusWords.length && matchAny(e.name, focusWords) ? 1e4 : 0;
      v += focusBonus + Math.min(d, left) + (d >= left ? threat(e) * 2 + 5 : 0) + threat(e) * 0.3;
    }
    return v;
  };
  const plans: Plan[] = [];
  for (const e of enemies) {
    if (captureTarget && e.slot === captureTarget.slot) continue;
    const d = c.mem.get("me:attack", atkPrior);
    plans.push({ value: value(new Map([[e.slot, d]]), 0), kind: "attack", target: e.slot, item: -1, label: `攻击：${e.name}`, key: "me:attack", hits: new Map([[e.slot, d]]) });
  }
  const mpReserve = Math.min(...c.inv.filter((it) => it.magicFunc === "MAGIC_Recovery").map((m) => m.magicMp), 1e9);
  for (const m of s.magic ? spells.filter((m) => m.magicFunc === "MAGIC_AttMagic") : []) {
    const key = `me:magic:${m.magic}`, d = c.mem.get(key, magicPrior(m, atkPrior));
    const cost = m.magicMp * (meF.mp - m.magicMp < mpReserve ? 1.5 : 0.3);
    const groups: [number, SmartFighter[], string][] = [];
    if (m.magicTarget === 3 || m.magicTarget === 11) groups.push([otherSide, enemies, "全体"]);
    else if (m.magicTarget === 4) groups.push([22, enemies, "全体"]);
    else if (m.magicTarget === 10) {
      const lo = me < 10 ? 10 : 0;
      // 敌方 lo..lo+4 是后排、lo+5..lo+9 是前排（battle.ts 站位表：10..14 敌方后排、15..19 敌方前排）；目标编号不变，只是标签以前写反了
      groups.push([me < 10 ? 23 : 25, enemies.filter((e) => e.slot < lo + 5), "后排"], [me < 10 ? 24 : 26, enemies.filter((e) => e.slot >= lo + 5), "前排"]);
    } else for (const e of enemies) groups.push([e.slot, [e], e.name]);
    for (const [t, list, name] of groups) {
      if (!list.length || list.some((e) => captureTarget && e.slot === captureTarget.slot)) continue;
      const hits = new Map(list.map((e) => [e.slot, d]));
      plans.push({ value: value(hits, cost), kind: "magic", target: t, item: m.slot, label: `${m.magic}：${name}`, key, hits });
    }
  }

  // 打不过逃跑
  if (!done && !c.noEscape && s.escape) {
    const myHp = aliveAllies.reduce((a, x) => a + x.hp, 0), best = Math.max(0, ...plans.map((p) => [...p.hits.values()].reduce((a, b) => a + b, 0)));
    const enemyHp = enemies.reduce((a, e) => a + e.hp, 0);
    const lost = needs.some((n) => n.lethal && n.x.slot === me) || (totalThreat * 2 > myHp && best * 2 * aliveAllies.length < enemyHp);
    if (lost) { send("escape", -1, -1, "打不过，逃跑"); out.pet = [-1, -1]; return out; }
  }

  // 抓宠（ASSA 捉宠方案：1 磨血 + 放毒 / 2 直接放毒 / 3 直接抓；控血线 = 压血目标，方案 3 不看）
  //   1：再打一下肯定打不死 → 先普攻压血；再打可能打死 → 放毒；已中毒 → 防御等毒掉血；血到可抓线以下 → 丢捕捉
  //   2：不普攻；没中毒 → 放毒；已中毒 → 防御等毒掉血；血到「控血线与可抓线里较低的那个」以下 → 丢捕捉
  //   3：不打、不放毒，每回合直接丢捕捉
  //   三个方案共用：人物比目标低 5 级以上抓不了 → 逃；毒放不上 / 没有毒精灵 / 气不够的退路；出战宠带手下留情时的配合打法
  //   没有毒可放时（方案 1、2）：方案 1 能安全普攻的照样先普攻压血；压不下去就直接抓，抓 10 次没抓到就逃
  if (!done && captureTarget) {
    const plan = s.capturePlan ?? 1;
    // 毒不会让目标不能动，也不会把它毒死（原版中毒扣血不扣死），只是每回合掉血帮忙磨血；已经中毒就不再放
    const already = captureTarget.status === 1;
    const hpPct = captureTarget.maxHp > 0 ? (captureTarget.hp / captureTarget.maxHp) * 100 : 100;
    const petHasMercy = !!c.pet?.skills.some((sk) => sk.func === PET_MERCY && sk.field !== 2);
    const estDmg = c.mem.get("me:attack", atkPrior); // 自己一下打多少：打过之后就是实际打出来的平均值
    // 压血另用「打出过的最大单下伤害 × 1.2 < 当前血」：单下伤害浮动大（0–400），平均值 × 1.5 实测会把目标打死；
    // 还没有记录时用平均预估 × 2 当最大值。1 级宠血太少，从不普攻
    const maxHit = c.mem.getMax("me:attack") ?? estDmg * 2;
    const safeHitMax = captureTarget.level > 1 && maxHit * 1.2 < captureTarget.hp;
    // 毒的挑法术：优先单体（猛毒），没有单体的才用全体那种（毒雾……）
    const pickCaster = () => {
      const fits = spells.filter((m) => m.magicFunc === "MAGIC_StatusChange" && m.magicOption.includes("毒"));
      return fits.find((m) => ![2, 3, 4, 8].includes(m.magicTarget)) ?? fits[0];
    };
    const castTo = (cm: InvItem) => send("magic", cm.magicTarget === 3 || cm.magicTarget === 11 ? otherSide : captureTarget.slot, cm.slot, `放毒：${cm.magic}`);
    const tNo = c.turn ?? (c.first ? 1 : 2);

    if (meF.level + 5 < captureTarget.level) {
      // 服务端 CaptureRate：我等级 + 5 < 它等级 恒为 0，打了也白打；照「没有目标」的做法：该逃就逃
      out.chat.push(`[ASSA] 等级差太多，抓不了：${captureTarget.name} Lv${captureTarget.level}（人物 Lv${meF.level}）`);
      if (!c.noEscape) { send("escape", -1, -1, `等级差太多(${captureTarget.name})，逃跑`); out.pet = [-1, -1]; return out; }
    } else if (plan === 3 || petHasMercy) {
      // 方案 3：每回合直接丢捕捉（控血不起作用）。出战宠带手下留情时（方案 1、2 也一样）人物不普攻：
      // 手下留情的宠物每回合自己打目标（打不死），方案 1、2 在毒没上、血还在 25% 以上时先放毒帮着磨血，其余回合都抓
      if (plan !== 3 && !already && hpPct > 25) {
        const cm = pickCaster();
        if (cm) castTo(cm);
      }
      if (!done) send("capture", captureTarget.slot, -1, petHasMercy ? `配合手下留情抓宠：${captureTarget.name}` : `抓宠：${captureTarget.name}`);
    } else {
      const st = c.capState ?? newCaptureState();
      if (st.target !== captureTarget.slot) { st.target = captureTarget.slot; st.casts = 0; }
      if (captureTarget.status === 1) st.casts = 0; // 见到中毒了：连续失败的次数从头算
      const line = captureLine(captureTarget.maxHp, meF.level, captureTarget.level);
      // 控血线：取它和可抓线里较低的那个（控血 100% = 不控血）
      const target = Math.max(1, Math.min(line, captureTarget.maxHp * (s.captureHpPct ?? 50) / 100));
      // 方案 2 要磨到控血线以下才抓；方案 1 压血压到控血线，抓宠看可抓线。1 级的宠血太少，不等控血线，到可抓线就抓
      const grabAt = plan === 2 && captureTarget.level > 1 ? target : line;
      const hit = () => send("attack", captureTarget.slot, -1, `压血：${captureTarget.name}`, "me:attack");
      const grab = (why = "") => send("capture", captureTarget.slot, -1, `${why}抓宠：${captureTarget.name}`);
      const giveUpNow = () => { // 毒一直放不上：血已经在可抓线以下照常抓；还在线上就逃跑（不能逃的战斗才直接抓）
        if (captureTarget.hp <= line || c.noEscape) { grab("放弃放毒，直接"); return; }
        send("escape", -1, -1, `毒放不上，放弃(${captureTarget.name})，逃跑`); out.pet = [-1, -1];
      };
      // 没有毒可放（没带毒精灵、气不够）：血在可抓线以下照常抓；还在线上先直接抓几次碰运气，到上限还没抓到就逃（不能逃的战斗才一直抓）
      const noPoisonGrab = () => {
        if (captureTarget.hp <= line || c.noEscape) { grab("放弃放毒，直接"); return; }
        const sameTurn = st.fbTurn === tNo;
        if ((st.fbGrabs ?? 0) >= FALLBACK_GRAB_LIMIT && !sameTurn) {
          out.chat.push(`[ASSA] 没有毒可放，${captureTarget.name}的血压不下去，直接抓了 ${FALLBACK_GRAB_LIMIT} 次都没抓到，这一场放弃`);
          send("escape", -1, -1, `没有毒、血压不下去，放弃(${captureTarget.name})，逃跑`); out.pet = [-1, -1];
          return;
        }
        if (!sameTurn) { st.fbGrabs = (st.fbGrabs ?? 0) + 1; st.fbTurn = tNo; }
        grab("放弃放毒，直接");
      };
      if (st.giveUp) giveUpNow();
      else if (plan === 1 && captureTarget.hp > target && safeHitMax) hit(); // 1. 再打一下肯定打不死：先普攻把血压下去（顺便摸清自己一下打多少）
      else if (captureTarget.hp <= grabAt) grab(); // 2. 血到抓宠线以下：丢捕捉
      else if (already) send("guard", -1, -1, "防御，等毒掉血"); // 3a. 再打可能打死、已经中毒：防御等毒磨血，不丢捕捉
      else {
        // 3b. 再打可能打死、还没中毒：放毒；连放 6 次没中 → 放弃（血在线下才抓，否则逃跑）；
        //     没有毒精灵 / 气不够 → 这一回合直接抓（每回合重新看：气补回来了就接着放毒；直接抓到上限还没抓到就逃，见 noPoisonGrab）
        const cm = pickCaster();
        const same = st.castTurn === tNo; // 同一回合被问第二次（人物、宠物各问一次）不重复计数
        if (!cm) {
          if (!st.fallback) {
            st.fallback = true;
            out.chat.push(`[ASSA] 没有可用的毒精灵（没带或气不够），改成直接抓宠`);
          }
          noPoisonGrab();
        } else if (st.casts >= POISON_TRY_LIMIT && !same) {
          st.giveUp = true;
          out.chat.push(`[ASSA] 毒一直放不上，这一场放弃（连放 ${POISON_TRY_LIMIT} 次毒都没让${captureTarget.name}中毒）`);
          giveUpNow();
        } else {
          if (!same) { st.casts++; st.castTurn = tNo; }
          castTo(cm);
        }
      }
    }
  } else if (!done && s.capture && c.capturePlace && !c.petFull && !c.noEscape) {
    send("escape", -1, -1, capWords.length ? `没有目标(${capWords.join("/")})，逃跑` : "没有 1 级的，逃跑");
    return out;
  }

  // 按目标策略选定首选敌人（默认严格按敌方前排从上到下 → 后排从上到下，确保稳定合击）
  const nonCapEnemies = enemies.filter((e) => !(captureTarget && e.slot === captureTarget.slot));
  const policyTarget = pickEnemyByPolicy(nonCapEnemies.length ? nonCapEnemies : enemies, s.targetPolicy ?? "front", focusWords, me);
  const bestEnemy = () => policyTarget?.slot ?? enemies[0]?.slot ?? -1;

  // 固定行动（支持 首回合 / 每隔 N 回合 / 常规回合 三段配置）
  const turnNo = c.turn ?? (c.first ? 1 : 2);
  // 「每 N 回」选智能判断也算数：那一回合不照「常规」的固定行动，改由智能判断出手（以前选智能判断等于没设，照常规走）
  const useInterval = !c.first && (s.intervalEvery ?? 0) >= 2 && (turnNo - 1) % s.intervalEvery === 0 && !!s.interval;
  const act = c.first ? s.first : useInterval ? s.interval : s.then;
  let onlyAttack = false;
  if (!done && act.kind !== "auto") {
    if (act.kind === "attack") onlyAttack = !s.magic; // 「智能判断」选项拿掉后（2026-12-01），勾了「用精灵进攻」的普通攻击照旧会拿攻击精灵来比，不勾就只普攻
    // 防御（例如人物防御、让宠物自己打来练宠）：自己这边没有别人还站着（宠物倒下、没带宠物）就不防御，
    // 不然没人出手，战斗会一直打不完；改用智能判断
    else if (act.kind === "guard") {
      if (aliveAllies.some((x) => x.slot !== me)) send("guard", -1, -1, "防御");
      else out.chat.push("自己这边只剩自己，不防御，改用智能判断");
    }
    else if (act.kind === "magic") {
      const m = spells.find((x) => x.magic === act.name);
      const pf = f(pet), t = m ? magicTargetSlot(m.magicTarget, act.target, me, pet, !!pf && pf.hp > 0, side, otherSide, bestEnemy) : -1;
      if (m && t >= 0) send("magic", t, m.slot, `${m.magic}`, `me:magic:${m.magic}`);
      else out.chat.push(`无法使用 ${act.name}，改用智能判断`);
    }
  }

  // 人物出手：预设照目标策略集火普攻（分身队稳定合击）；勾了「用精灵进攻」才拿攻击精灵来比，比集火那一下划算（例如全体精灵多打几只）才放
  let mine0: Plan | undefined;
  if (!done) {
    const atk = plans.find((p) => p.kind === "attack" && p.target === policyTarget?.slot);
    const magic = onlyAttack ? undefined : plans.filter((p) => p.kind === "magic").sort((a, b) => b.value - a.value)[0];
    if (magic && (!atk || magic.value > atk.value)) {
      mine0 = magic;
      send(magic.kind, magic.target, magic.item, magic.label, magic.key);
    } else if (policyTarget) {
      const d = c.mem.get("me:attack", atkPrior);
      mine0 = { value: 1, kind: "attack", target: policyTarget.slot, item: -1, label: `集火：${policyTarget.name}`, key: "me:attack", hits: new Map([[policyTarget.slot, d]]) };
      send("attack", policyTarget.slot, -1, mine0.label, mine0.key);
    } else send("attack", bestEnemy(), -1, "攻击");
  }
  // 注：不提前扣光合击目标虚拟血量，让战宠优先跟主人一起集火同一个前排目标打出合击！
  if (mine0 && mine0.kind !== "attack") for (const [slot, d] of mine0.hits) hp.set(slot, Math.max(0, (hp.get(slot) ?? 0) - d));

  // 宠物决策
  const petF = f(pet);
  if (c.pet && petF && petF.hp > 0) {
    // 1. 抓宠防误杀：若正在抓宠且有手下留情就用，否则若只剩抓宠目标直接防御！
    if (captureTarget) {
      const mercy = c.pet.skills.find((sk) => sk.func === PET_MERCY && sk.field !== 2);
      if (mercy) {
        out.pet = [mercy.slot, captureTarget.slot];
        out.petKey = `pet:${c.pet.name}:${mercy.id}`;
        return out;
      }
      if (!nonCapEnemies.length) {
        const defSk = c.pet.skills.find((sk) => PET_DEFEND.has(sk.func) && sk.field !== 2);
        out.pet = [defSk ? defSk.slot : -1, defSk ? pet : -1];
        return out;
      }
    }
    // 2. ASSA 战宠残血自动防御保命
    if ((s.petGuardAt ?? 0) > 0 && petF.maxHp > 0 && (petF.hp / petF.maxHp) * 100 < s.petGuardAt) {
      const defSk = c.pet.skills.find((sk) => PET_DEFEND.has(sk.func) && sk.field !== 2);
      if (defSk) {
        out.pet = [defSk.slot, pet];
        return out;
      }
    }
    // 3. 宠物固定行动（支持 首回合 / 每隔 N 回合 / 常规回合 三段配置）
    const usePetIv = !c.first && (s.petIntervalEvery ?? 0) >= 2 && (turnNo - 1) % s.petIntervalEvery === 0 && !!s.petInterval;
    const pact = c.first ? s.petFirst : usePetIv ? s.petInterval : s.petThen;
    if (pact.kind !== "auto") {
      const skills = c.pet.skills.filter((x) => x.field !== 2);
      const sk = pact.kind === "attack" ? skills.find((x) => x.id === 1) : pact.kind === "guard" ? skills.find((x) => x.id === 2) : skills.find((x) => x.name === pact.name);
      const live = enemies.filter((e) => (hp.get(e.slot) ?? 0) > 0 && !(captureTarget && e.slot === captureTarget.slot));
      const petEnemy = () => {
        const picked = pickEnemyByPolicy(live.length ? live : nonCapEnemies, s.targetPolicy ?? "front", focusWords, me);
        return (picked ?? live.sort((a, b) => threat(b) - threat(a))[0] ?? nonCapEnemies[0] ?? enemies[0])?.slot ?? -1;
      };
      const t = sk ? petTargetSlot(sk.target, pact.target, me, pet, side, otherSide, petEnemy) : -1;
      if (sk && t >= 0) { out.pet = [sk.slot, t]; out.petKey = `pet:${c.pet.name}:${sk.id}`; return out; }
      out.chat.push(`宠物无法使用 ${pact.kind === "attack" ? "攻击" : pact.kind === "guard" ? "防御" : pact.name}，改用智能判断`);
    }
    const pplans: { value: number; slot: number; target: number; key: string }[] = [];
    const petPrior = Math.max(1, c.pet.atk * 0.5);
    const meDanger = needs.find((n) => n.x.slot === me);
    for (const sk of c.pet.skills) {
      if (sk.field === 2 || (PET_AVOID.has(sk.func) && sk.func !== PET_MERCY)) continue;
      const key = `pet:${c.pet.name}:${sk.id}`;
      if (sk.func === PET_MERCY) {
        if (captureTarget && out.kind === "capture") pplans.push({ value: 1e6, slot: sk.slot, target: captureTarget.slot, key });
        continue;
      }
      if (PET_GUARD.has(sk.func)) { pplans.push({ value: meDanger ? meDanger.need * 0.8 : 0, slot: sk.slot, target: me, key: "" }); continue; }
      if (PET_DEFEND.has(sk.func)) {
        const pn = needs.find((n) => n.x.slot === pet);
        pplans.push({ value: pn?.lethal ? pn.need * 0.5 : 0, slot: sk.slot, target: pet, key: "" });
        continue;
      }
      const d = c.mem.get(key, petPrior * petSkillPrior(sk));
      const live = enemies.filter((e) => (hp.get(e.slot) ?? 0) > 0 && !(captureTarget && e.slot === captureTarget.slot));
      if (!live.length) continue;
      if (sk.target === 3 || sk.target === 4) {
        let v = 0;
        for (const e of live) v += Math.min(d, hp.get(e.slot)!) + (d >= hp.get(e.slot)! ? threat(e) * 2 : 0);
        pplans.push({ value: v, slot: sk.slot, target: sk.target === 4 ? 22 : otherSide, key });
      } else {
        for (const e of live) {
          const left = hp.get(e.slot)!;
          const bonus = policyTarget && e.slot === policyTarget.slot ? 5000 : 0;
          const v = bonus + Math.min(d, left) + (d >= left ? threat(e) * 2 + 5 : 0) + threat(e) * 0.3;
          pplans.push({ value: v, slot: sk.slot, target: e.slot, key });
        }
      }
    }
    const bestP = pplans.sort((a, b) => b.value - a.value)[0];
    if (bestP) { out.pet = [bestP.slot, bestP.target]; out.petKey = bestP.key; }
  }
  return out;
}

function magicTargetSlot(mt: number, want: AiTarget, me: number, pet: number, hasPet: boolean, side: number, otherSide: number, bestEnemy: () => number): number {
  if (mt === 0) return me;
  if (mt === 2 || mt === 8) return side;
  if (mt === 3 || mt === 11) return otherSide;
  if (mt === 4) return 22;
  if (mt === 10) return me < 10 ? 23 : 25;
  if (want === "self") return me;
  if (want === "pet") return hasPet ? pet : me;
  if (want === "allies") return side;
  if (want === "enemies") return otherSide;
  if (want === "all") return 22;
  return mt === 1 ? me : bestEnemy();
}

function petTargetSlot(pt: number, want: AiTarget, me: number, pet: number, side: number, otherSide: number, bestEnemy: () => number): number {
  if (pt === 0) return pet;
  if (pt === 2) return side;
  if (pt === 3) return otherSide;
  if (pt === 4) return 22;
  if (want === "owner") return me;
  if (want === "self" || want === "pet") return pet;
  if (want === "allies") return side;
  if (want === "enemies") return otherSide;
  if (want === "all") return 22;
  return bestEnemy();
}
