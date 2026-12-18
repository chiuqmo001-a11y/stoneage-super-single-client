// 玛蕾菲雅·一条龙（v25mm.ts dragonScript，2026-11-29）的全流程测试：用一个照服务端规则动的假世界
// （宠物栏 / 寄放栏、等级与等级上限、练级升级与 20 / 40 / 60 级扣点、倒下扣成长、祖母镶项链 / 祖父验品质 / 项链改成长率、
//  放宠物出来说话（风景点：楼层 + 等级正好等于上限 + 血够）、改名、道具寄放）把整套脚本从头跑到尾。
// 重点：按节点「一批一批」推进（某个节点所有的玛蕾菲雅都到齐之前，没有任何一只进下一个节点）；战宠一只不动；跳过的不碰；
// 倒下（73 级以下就地补石、74 级以上立刻停）；中途停下重跑靠重新清点接着做；每个节点的存取次数。
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS as RAW_SCRIPTS, type ScriptEnv, type NearbyNpc } from "../src/assascript.ts";
import type { InvItem, PetInfo, S2CNpcWindow, S2CStatus } from "../src/proto.gen.ts";

const TITLE = Object.keys(RAW_SCRIPTS).find((t) => t.startsWith("【2.5主线】玛蕾菲雅·一条龙"))!;
assert.ok(TITLE, "一条龙要在");
const SRC = RAW_SCRIPTS[TITLE];

const NAMED = "满石玛蕾菲雅", NAMED79 = "满石79玛蕾菲雅";
const QUALITY = ["很好", "还好", "普通", "稍差", "很差", "很好", "还好", "还好", "普通"];
const GOOD: Record<string, string> = { 很好: "这是很好的宝石", 还好: "还好嘛", 普通: "普普通通", 稍差: "质地有点差", 很差: "质地很差" };
const KIND: Record<string, { main: number; side: number }> = { 地: { main: 2, side: 1 }, 水: { main: 0, side: 3 }, 火: { main: 1, side: 2 }, 风: { main: 3, side: 0 } };
const EFFECT: Record<string, [number, number]> = { 很好: [2, 0], 还好: [2, -1], 普通: [1, -1], 稍差: [-1, 0], 很差: [-2, 0] };
const CAVE_OF: Record<number, string> = { 21001: "地", 21201: "水", 30001: "火", 11201: "风" };
const ORDER = ["地", "水", "火", "风"];
// 十四处风景：等级上限 → 楼层；下一个上限
const SPOT_FLOOR: Record<number, number> = { 10: 1000, 15: 1400, 20: 1200, 25: 5542, 30: 4000, 35: 20301, 40: 3300, 45: 21201, 50: 20105, 55: 6000, 60: 31901, 65: 30703, 70: 31201, 75: 40 };
const NEXT_CAP = (c: number) => (c === 75 ? 79 : c + 5);
const GRIND_FLOORS = new Set([100, 11001, 10001, 10006, 31401, 300, 31901, 21013]);
const gbkLen = (s: string) => [...s].reduce((a, ch) => a + (ch.charCodeAt(0) > 127 ? 2 : 1), 0);

type MM = PetInfo & { id?: number };
const sumOf = (p: PetInfo) => (p.ext.alloc as number[]).reduce((a, b) => a + b, 0);
const isFull = (p: PetInfo) => (p.ext.alloc as number[]).every((x) => x === 50);
let uid = 0;
const mkMM = (level: number, alloc: number[], o: { limit?: number; named?: string; name?: string } = {}): MM =>
  ({ id: ++uid, slot: 0, name: o.name ?? "玛蕾菲雅", freeName: o.named ?? "", level, state: "rest", hp: 100, maxHp: 100, exp: 0, nextExp: 100,
    ext: { alloc: [...alloc], limit: o.limit ?? (level <= 10 ? 10 : Math.ceil(level / 5) * 5) } as PetInfo["ext"] } as MM);
const other = (slot: number, name: string, state: string, level = 140): MM => ({ id: ++uid, slot, name, level, state, hp: 100, maxHp: 100, exp: 0, nextExp: 100, rideable: true, ext: { alloc: [] } } as unknown as MM);

interface Opt {
  bar?: (MM | null)[]; pool?: MM[]; inv?: string[]; gold?: number; seed?: number;
  /** 一场练级战斗里她拿多少经验（默认 60，升一级要 100） */
  gain?: (lv: number) => number;
  /** 第 fightNo 场战斗她倒下 */
  fall?: (mm: MM, fightNo: number) => boolean;
  /** 她升到某级时额外扣点（模拟「中间被扣过」：只扣一次） */
  deduct?: { at: number; n: number };
  dropPerTrip?: number;
  /** 练级每隔几场掉一件练级战利品（任务道具类：自动清包丢不掉，会把背包占满） */
  junkEvery?: number;
  /** 外挂「满级自动换宠」开跑前是开的（默认）还是关的 */
  rotateOn?: boolean;
  /** 面板上宠物的行动是防御（玛蕾菲雅出战也不出手、拿不到经验）；默认是普通攻击 */
  petGuard?: boolean;
  /** 随身寄放：道具 / 宠物各自的上限（预设 30 件、60 只，和服务端一样）；服务端不回话 */
  poolItemsMax?: number; poolPetsMax?: number; poolSilent?: boolean;
  /** 人物等级（预设 140） */
  level?: number;
  /** 第几趟打灵石（从 1 数）人物在洞里倒下：被送回渔村、原地遇敌被关、战败次数加一 */
  dieTrips?: number[];
}

interface Ev { t: string; mm?: number; a?: number; b?: number; text?: string }

function world(o: Opt = {}) {
  let seed = o.seed ?? 5;
  const rng = () => { seed = (seed * 1664525 + 1013904223) % 4294967296; return seed / 4294967296; };
  const rint = (a: number, b: number) => a + Math.floor(rng() * (b - a + 1));
  const st = {
    floor: 2000, x: 50, y: 50, gold: o.gold ?? 2_000_000, eo: false, battle: false, inv: [] as InvItem[], pets: [] as MM[], npcs: [] as NearbyNpc[],
    npcWin: null as S2CNpcWindow | null, chats: [] as string[], logs: [] as string[], flags: {} as Record<string, boolean>, party: 1,
  };
  if (o.rotateOn !== false) st.flags["自动换宠"] = true;
  else st.flags["自动换宠"] = false;
  st.pets = (o.bar ?? [mkMM(1, [50, 50, 50, 50], { named: NAMED })]).map((p, i) => (p ? Object.assign(p, { slot: i }) : null)).filter((p): p is MM => !!p);
  const w = {
    st, pool: o.pool ?? [], poolItems: [] as string[], ev: [] as Ev[], ops: [] as string[], nid: 1000, fights: 0, ground: null as MM | null, stoneFarmed: 0,
    farmTrips: 0, last: "", flagLog: [] as string[], memo: {} as Record<string, string>, maxBag: 0, env: null as unknown as ScriptEnv, falls: 0, fedBad: 0, talks: [] as { mm: number; cap: number; ok: boolean }[],
    petStates: [] as string[], partyLog: [] as number[], storeLog: [] as string[], fetchLog: [] as string[], dropLog: [] as string[],
  };
  const add = (name: string, memo = "") => {
    const used = new Set(st.inv.map((i) => i.slot)); let sl = 9; while (used.has(sl)) sl++;
    st.inv.push({ slot: sl, id: ++w.nid, name, pile: 1, memo } as InvItem); w.maxBag = Math.max(w.maxBag, st.inv.length);
  };
  for (const n of o.inv ?? ["项链"]) add(n);
  const barOf = (slot: number) => st.pets.find((p) => p.slot === slot);
  const mmIn = () => st.pets.find((p) => p.name === "玛蕾菲雅" && p.state === "battle");
  const poolRows = () => w.pool.map((p, i) => ({ pool: i + 1, name: p.name, level: p.level, alloc: [...(p.ext.alloc as number[])], custom: p.freeName ?? "", limit: p.ext.limit }));
  let lastPool: ReturnType<typeof poolRows> = [];
  let lost = 0, dying = 0;
  const env: ScriptEnv = {
    status: () => ({ level: o.level ?? 140, hp: 2500, maxHp: 2500, mp: 100, maxMp: 100, name: "测试侠" } as S2CStatus),
    inv: () => st.inv, gold: () => st.gold, floor: () => st.floor, pos: () => [st.x, st.y], isBattle: () => st.battle, isMoving: () => false,
    pets: () => st.pets, partyCount: () => st.party,
    nearbyNpcs: () => (st.floor === 2000 ? [{ id: 1, name: "愿藏的祖母", x: 49, y: 47, kind: "npc" } as NearbyNpc, { id: 2, name: "愿藏的祖父", x: 49, y: 48, kind: "npc" } as NearbyNpc, ...st.npcs] : st.npcs), currentNpcWin: () => st.npcWin, currentShopWin: () => null,
    walkTo: (x, y) => { st.x = x; st.y = y; }, turn: () => {}, moveItem: () => {}, useMagic: () => {},
    replyShop: () => {}, returnHome: () => { st.floor = 2000; },
    log: (t) => { st.logs.push(t); w.ev.push({ t: "log", text: t }); },
    setFlag: (k, on) => { st.flags[k] = on; w.flagLog.push(`${k}:${on ? 1 : 0}`); },
    setLockPet: () => {},
    getFlag: (k) => (k in st.flags ? st.flags[k] : k === "自动换宠" ? o.rotateOn !== false : k === "宠物攻击" ? !o.petGuard : false),
    lastChat: () => w.last,
    dropPet: () => {},
    petRename: (slot, name) => { const p = barOf(slot); if (p && gbkLen(name) <= 16 && !/[|\\]/.test(name)) { p.freeName = name; w.ev.push({ t: "rename", mm: p.id }); } },
    petState: (slot, state) => {
      const p = barOf(slot); if (!p) return;
      if (p.state === "ride") { p.state = "rest"; return; }
      if (state === "battle") { for (const q of st.pets) if (q.state === "battle") q.state = "rest"; p.state = "battle"; if (p.hp <= 1) p.hp = p.maxHp; }
      else p.state = state as PetInfo["state"];
      if (p.name !== "玛蕾菲雅") w.petStates.push(`${p.slot}:${p.name}:${state}`);
    },
    petRide: (slot) => { const p = barOf(slot); if (!p) return; for (const q of st.pets) if (q.state === "ride") q.state = "rest"; p.state = "ride"; },
    quests: () => [{ name: "成人礼", state: "已完成" }],
    poolPets: () => lastPool,
    loadMemo: (k) => w.memo[k] ?? null, saveMemo: (k, v) => { w.memo[k] = v; },
    lostCount: () => lost,
    talk: (id) => {
      const text = (n: string, buttons: number): S2CNpcWindow => ({ t: "NpcWindow", id, kind: "message", buttons, seq: 1, text: n });
      if (id === 1) st.npcWin = text("祖母：要用灵石做项链吗？", 4 | 8);
      else if (id === 2) { const neck = st.inv.find((i) => /灵项链/.test(i.name)); st.npcWin = text(neck ? `祖父：${GOOD[neck.memo.split("|")[0]]}。` : "祖父：你没有项链。", 1); }
      else if (id === 900 && w.ground) {
        // 宠物说话（pettalk.go）：等级到了上限、楼层对、等级正好等于上限、她和人物的血够，才提高上限；否则说别的话
        const g = w.ground, lim = g.ext.limit as number, spotFloor = SPOT_FLOOR[lim];
        const ok = g.level >= lim && st.floor === spotFloor && g.level === lim && g.hp * 100 >= g.maxHp * 51;
        w.talks.push({ mm: g.id!, cap: lim, ok });
        if (ok) { g.ext.limit = NEXT_CAP(lim); w.ev.push({ t: "talk", mm: g.id, a: lim, b: g.ext.limit as number }); if (lim === 65) for (let k = 0; k < 3; k++) add("玛蕾菲雅喜欢的花"); st.npcWin = text("她想起来了。", 1); }
        else st.npcWin = text("．．．．", 1);
      }
    },
    replyNpc: (win, button) => {
      st.npcWin = null;
      if (win.id === 1 && button === 4) {
        if (!st.inv.some((i) => i.name === "项链") && !st.inv.some((i) => /灵项链/.test(i.name))) { add("项链"); return; }
        if (st.inv.some((i) => /灵项链/.test(i.name)) || !st.inv.some((i) => i.name === "项链")) return;
        for (const k of ORDER) {
          const stone = st.inv.find((i) => i.name === `${k}灵石`);
          if (!stone) continue;
          st.inv.splice(st.inv.indexOf(stone), 1);
          add(`${k}灵项链`, `${QUALITY[Math.floor(rng() * 9)]}|${k}`);
          return;
        }
      }
    },
    useItem: (slot, target) => {
      const it = st.inv.find((i) => i.slot === slot);
      if (!it) return;
      const pet = barOf(target - 1);
      if (it.name === "项链") { // 放她出来（溜宠）：离开宠物栏、站在人物身边
        if (pet && pet.name === "玛蕾菲雅" && pet.level < 80 && !w.ground) {
          st.pets.splice(st.pets.indexOf(pet), 1); w.ground = pet;
          st.npcs.push({ id: 900, name: pet.freeName || pet.name, x: st.x + 1, y: st.y, kind: "pet" });
        }
        return;
      }
      if (!/灵项链/.test(it.name)) return;
      st.inv.splice(st.inv.indexOf(it), 1);
      if (!pet || pet.name !== "玛蕾菲雅" || pet.level >= 74) { w.fedBad++; return; }
      const [q, k] = it.memo.split("|");
      const a = pet.ext.alloc as number[];
      const [dm, ds] = EFFECT[q];
      a[KIND[k].main] = Math.max(0, Math.min(50, a[KIND[k].main] + dm));
      if (ds) a[KIND[k].side] = Math.max(0, Math.min(50, a[KIND[k].side] + ds));
      w.ev.push({ t: "feed", mm: pet.id, a: pet.level, b: sumOf(pet) });
    },
    pickUp: () => {
      const g = w.ground; if (!g) return;
      const used = new Set(st.pets.map((p) => p.slot)); let free = 0; while (used.has(free)) free++;
      if (free >= 5) return;
      g.slot = free; g.state = "rest"; st.pets.push(g); w.ground = null; st.npcs = st.npcs.filter((n) => n.id !== 900);
    },
    dropItem: (slot) => { const it = st.inv.find((i) => i.slot === slot); if (it) { st.inv.splice(st.inv.indexOf(it), 1); w.dropLog.push(it.name); } },
    setAutoEncount: (on) => {
      st.eo = on;
      if (on && CAVE_OF[st.floor]) { trip = 0; w.ev.push({ t: "farm", text: st.pets.filter((p) => p.state === "battle" && p.name !== "玛蕾菲雅").map((p) => p.name).join(","), a: st.pets.filter((p) => p.state === "battle" && p.name === "玛蕾菲雅").length }); }
    },
    autoEncount: () => st.eo,
    sendChat: (text) => {
      st.chats.push(text);
      let m: RegExpExecArray | null;
      if ((m = /^\/qwarp\s+(\d+)\s+(\d+)\s+(\d+)/.exec(text))) {
        st.floor = Number(m[1]); st.x = Number(m[2]); st.y = Number(m[3]); st.eo = false;
        if (CAVE_OF[st.floor]) { w.farmTrips++; dying = o.dieTrips?.includes(w.farmTrips) ? 3 : 0; }
        return;
      }
      if ((m = /^\/poolinfo (\d+)$/.exec(text))) { if (!o.poolSilent) w.last = `【随身寄放】道具寄放 ${w.poolItems.length}/${o.poolItemsMax ?? 30} 件，宠物寄放 ${w.pool.length}/${o.poolPetsMax ?? 60} 只。（#${m[1]}）`; return; }
      if (text === "/clone full") { st.party = 5; return; }
      if (text === "/clone clear") { st.party = 1; return; }
      if ((m = /^\/petstore (\d+)$/.exec(text))) {
        const p = barOf(Number(m[1]) - 1);
        if (p && p.state !== "ride" && w.pool.length < 100 && st.gold >= 50 + 140 * 4) { st.pets.splice(st.pets.indexOf(p), 1); p.state = "rest"; w.pool.push(p); st.gold -= 50 + 140 * 4; w.ops.push(`store:${p.id}`); w.ev.push({ t: "store", mm: p.id }); }
        return;
      }
      if (text.startsWith("/petpool")) { const kw = text.slice(9).trim(); lastPool = poolRows().filter((r) => !kw || r.name.includes(kw) || r.custom.includes(kw)); return; }
      if ((m = /^\/petfetch (\d+)$/.exec(text))) {
        const i = Number(m[1]) - 1, used = new Set(st.pets.map((p) => p.slot)); let free = -1;
        for (let s2 = 0; s2 < 5 && free < 0; s2++) if (!used.has(s2)) free = s2;
        if (i >= 0 && i < w.pool.length && free >= 0) { const p = w.pool.splice(i, 1)[0]; p.slot = free; st.pets.push(p); w.ops.push(`fetch:${p.id}`); w.ev.push({ t: "fetch", mm: p.id }); }
        return;
      }
      if ((m = /^\/itemstore (\S+)$/.exec(text))) {
        for (const it of [...st.inv]) if (it.name === m[1] && w.poolItems.length < 30 && st.gold >= 50) { st.inv.splice(st.inv.indexOf(it), 1); w.poolItems.push(it.name); w.storeLog.push(it.name); st.gold -= 50; }
        return;
      }
      if ((m = /^\/itemfetch (\S+)(?: (\d+))?$/.exec(text))) {
        let want = m[2] ? Number(m[2]) : 1e9;
        while (want > 0 && st.inv.length < 15) { const k = w.poolItems.indexOf(m[1]); if (k < 0) break; w.poolItems.splice(k, 1); add(m[1]); w.fetchLog.push(m[1]); want--; }
        return;
      }
    },
  };
  let trip = 0;
  let deducted = false;
  const fight = () => {
    const p = mmIn();
    if (!p) return; // 她不出战：没有经验（本机 shareExp: false）
    w.fights++; w.partyLog.push(st.party);
    if (o.fall?.(p, w.fights)) { // 倒下：体扣 1~8、其他各 1~4；战后血回到 1；服务端的「血线停遇敌」把原地遇敌关了
      const a = p.ext.alloc as number[], sub = [rint(1, 8), rint(1, 4), rint(1, 4), rint(1, 4)];
      for (let i = 0; i < 4; i++) a[i] = Math.max(0, a[i] - sub[i]);
      p.hp = 1; p.state = "rest"; st.eo = false; w.falls++; w.ev.push({ t: "fall", mm: p.id, a: p.level }); return;
    }
    if (o.junkEvery && w.fights % o.junkEvery === 0 && st.inv.length < 15) add("超级姆依");
    p.exp += (o.gain ?? (() => 60))(p.level);
    const lim = p.ext.limit as number;
    while (p.level < lim && p.exp >= 100) {
      p.exp -= 100;
      if (p.level % 20 === 0) { const a = p.ext.alloc as number[]; for (let j = 0; j < 3; j++) { const k = rint(0, 3); a[k] = Math.max(0, a[k] - 1); } }
      p.level++;
      w.ev.push({ t: "lvl", mm: p.id, a: p.level });
      if (o.deduct && !deducted && p.level === o.deduct.at) { deducted = true; (p.ext.alloc as number[])[0] -= o.deduct.n; }
    }
  };
  // 战斗是和脚本各走各的（真实游戏里原地遇敌一开，战斗按时间一场一场打，脚本只是每 3 秒看一眼）：每隔几拍打一场
  const step = (i: number) => {
    if (!st.eo || i % 5 !== 0) return;
    const k = CAVE_OF[st.floor];
    if (k && dying > 0) { if (--dying === 0) { st.floor = 2000; st.eo = false; lost++; } return; }
    if (k) { if (trip < (o.dropPerTrip ?? 40) && st.inv.length < 15) { add(`${k}灵石`); w.stoneFarmed++; trip++; } return; }
    if (GRIND_FLOORS.has(st.floor)) fight();
  };
  w.env = env;
  return Object.assign(w, { step });
}
type World = ReturnType<typeof world>;

const run = (w: World, ticks = 400000, src = SRC) => {
  const eng = new AssaScriptEngine(w.env);
  eng.start(src);
  let now = 1_000_000, i = 0;
  for (; i < ticks && eng.running; i++) { w.step(i); eng.tick(now); now += 600; }
  const wasRunning = eng.running;
  if (eng.running) eng.stop("test");
  return { eng, wasRunning, ticks: i };
};
const said = (w: World, kw: string) => w.st.logs.some((l) => l.includes(kw));
const lastLog = (w: World, kw: string) => [...w.st.logs].reverse().find((l) => l.includes(kw)) ?? "";
const all = (w: World): MM[] => [...w.st.pets, ...w.pool, ...(w.ground ? [w.ground] : [])].filter((p) => p.name === "玛蕾菲雅");


// ---------------------------------------------------------------------------------------------------------------------
// 静态
// ---------------------------------------------------------------------------------------------------------------------
{
  const nodes = (kind: number) => (SRC.match(new RegExp(`^let nkind=${kind}$`, "gm")) ?? []).length;
  assert.equal(nodes(1), 14, "十四个风景节点");
  assert.equal(nodes(2), 1, "61 级补石一个节点");
  assert.equal(nodes(3), 1, "复查一个节点");
  assert.equal(nodes(4), 1, "收尾一个节点");
  assert.deepEqual([...SRC.matchAll(/^let tl=(\d+)$/gm)].map((m) => Number(m[1])), [10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60, 61, 65, 70, 70, 75, 79], "节点表的练级等级：十四个关口、61 补石、70 复查、79 收尾（顺序）");
  assert.ok(!/^say \/(?!clone|qwarp)/m.test(SRC) && !/^(buy|sell|trash)\b/m.test(SRC), "不送 GM 指令、不买卖");
  assert.ok(!/^pause\b/m.test(SRC) && !/^waituser\b/m.test(SRC), "中间不停下来问人");
  assert.ok(/^call @flags_save$/m.test(SRC) && /^label \.end\.\n/m.test(SRC) && /^call @flags_restore$/m.test(SRC) && /^call @trip_on$/m.test(SRC), "开关记下、结束恢复、开头三开关");
  assert.ok(/^chname ms,满石79玛蕾菲雅$/m.test(SRC), "收尾改名满石79");
  assert.ok(gbkLen(NAMED79) <= 16, "改名要求最多 16 个字节：「满石79玛蕾菲雅」14 个字节");
  assert.ok(!/^set 宠物防御,1$/m.test(SRC.slice(SRC.indexOf("label grind_go"), SRC.indexOf("label spot_one"))), "练级时她不能一直防御（shareExp: false，防御拿不到经验）");
  assert.ok(/^set 宠物残血防御,50$/m.test(SRC) && /^set 宠物血线停遇敌,60$/m.test(SRC), "练级的几道防倒下的关（不逃跑的那几道）");
  assert.ok(!SRC.includes("一场最多") && !/^set 敌人上限,[^0]/m.test(SRC), "练级不再「一场最多几只、多了逃」");
}

// ---------------------------------------------------------------------------------------------------------------------
// 按节点一批一批：从事件流里验顺序
// ---------------------------------------------------------------------------------------------------------------------
const CAPS = [10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60, 65, 70, 75];
function assertBatchOrder(w: World, ids: number[], initial: Record<number, number>) {
  const idx = (f: (e: Ev) => boolean) => w.ev.findIndex(f);
  for (const c of CAPS) {
    const talks = w.ev.map((e, i) => (e.t === "talk" && e.a === c ? i : -1)).filter((i) => i >= 0);
    if (!talks.length) continue;
    const first = Math.min(...talks), last = Math.max(...talks);
    assert.equal(talks.length, ids.length, `上限 ${c} 这一处风景每只看一次`);
    for (const id of ids) {
      const reached = initial[id] >= c ? -1 : idx((e) => e.t === "lvl" && e.mm === id && (e.a ?? 0) >= c);
      assert.ok(reached < first, `节点 ${c}：第 ${id} 只在任何一只去看风景之前就已经到 ${c} 级（到齐了才去）`);
      const above = idx((e) => e.t === "lvl" && e.mm === id && (e.a ?? 0) > c);
      assert.ok(above < 0 || above > last, `节点 ${c}：第 ${id} 只没有在所有的风景都看完之前就往 ${c} 级以上练（${above} vs ${last}）`);
    }
    // 去看风景的是一只一只（每只各一次 talk）；中间不要求存回：做完一步不马上存，宠物栏放得下就一直留在宠物栏里（用户 2026-11-29）
  }
}

/** 每个节点（日志里「===== 节点 N（共」到下一个）里的取出 / 存回次数 */
function nodeOps(w: World): { fetch: number; store: number }[] {
  const out: { fetch: number; store: number }[] = [];
  let cur = -1;
  for (const e of w.ev) {
    if (e.t === "log" && /===== 节点 \d+（共/.test(e.text!)) { cur = Number(/节点 (\d+)/.exec(e.text!)![1]); out[cur] = { fetch: 0, store: 0 }; }
    else if (cur >= 0 && e.t === "fetch") out[cur].fetch++;
    else if (cur >= 0 && e.t === "store") out[cur].store++;
  }
  return out;
}

// ---------------------------------------------------------------------------------------------------------------------
// 1) 用户的真实开局：战宠 + 骑宠 + 一只 1 级满石玛蕾菲雅在宠物栏；寄放里一只 1 级满石的、一只 2 级没改名的（要跳过）
// ---------------------------------------------------------------------------------------------------------------------
{
  const skip = mkMM(2, [30, 30, 30, 30]);
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED }), m2 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const fighter = other(0, "战宠甲", "battle"), rider = other(1, "骑宠乙", "ride");
  const w = world({ bar: [fighter, rider, m1], pool: [skip, m2], inv: ["项链", "牛肉", "斧头"] });
  const r = run(w);
  assert.ok(!r.wasRunning, "脚本自己跑完了");
  assert.ok(said(w, "一条龙：做完了") && !said(w, "没有这一处") && !said(w, "异常"), `跑完：${w.st.logs.slice(-4).join(" | ")}`);
  for (const m of [m1, m2]) {
    assert.equal(m.level, 79); assert.ok(isFull(m), "四项全 50"); assert.equal(m.freeName, NAMED79, "改名满石79玛蕾菲雅"); assert.ok(w.pool.includes(m), "存在寄放里"); assert.equal(m.ext.limit, 79);
  }
  assert.equal(w.falls, 0, "一次都没倒下");
  // 练级也叫分身队（用户 2026-11-29：「正常的去组队练级就行了」）：每一场练级战斗都是 5 人队，不逃跑；全程分身只叫一次、只在结束时收回
  assert.ok(w.partyLog.length > 100 && w.partyLog.every((n) => n === 5), `练级的每一场都是 5 人队（${w.partyLog.length} 场）`);
  const cl = (t: string) => w.st.chats.filter((c) => c === t).length;
  console.log("[数] 一条龙全程 /clone full", cl("/clone full"), "次，/clone clear", cl("/clone clear"), "次，/qwarp", w.st.chats.filter((c) => c.startsWith("/qwarp")).length, "次，日志", w.st.logs.length, "行");
  // 两只在同一处风景 / 同一个练级点一只接一只：人已经站在那里，不再每只都传送一次
  const warpsTo = (fl: number) => w.st.chats.filter((c) => c.startsWith(`/qwarp ${fl} `)).length;
  for (const fl of [1000, 1400, 1200, 5542, 4000, 20301, 3300, 20105, 6000, 30703, 31201, 40]) assert.equal(warpsTo(fl), 1, `风景 ${fl}：两只只传送一次（${warpsTo(fl)}）`);
  assert.ok(warpsTo(11001) <= 3 && warpsTo(10001) <= 4, `练级点：同一个节点里下一只接着在原地练，不再传送（柯奥山 ${warpsTo(11001)}、阿布 B1 ${warpsTo(10001)}）`);
  assert.ok(w.st.chats.filter((c) => c.startsWith("/qwarp")).length <= 65, "整条龙传送总数（以前 127 次）");
  assert.equal(cl("/clone clear"), 1, "分身只在脚本结束时收一次");
  assert.equal(cl("/clone full"), 1, "分身全程只叫一次（以前每趟打灵石、每个练级点都收回再叫）");
  // 跳过的一只：没取出、没存、没改名
  assert.ok(w.pool.includes(skip) && skip.level === 2 && skip.freeName === "" && sumOf(skip) === 120 && !w.ev.some((e) => (e.t === "fetch" || e.t === "store" || e.t === "rename") && e.mm === skip.id), "寄放里那只 2 级没改名的没被碰");
  // 战宠一只不动：格位与出战 / 骑乘状态和开跑前一样（练级时她出战是必要的，结束换回来）
  assert.deepEqual(w.st.pets.map((p) => `${p.slot}:${p.name}:${p.state}`), ["0:战宠甲:battle", "1:骑宠乙:ride"], `战宠的格位和状态和开跑前一样：${w.st.pets.map((p) => `${p.slot}:${p.name}:${p.state}`)}`);
  assert.ok(w.ev.filter((e) => e.t === "store" || e.t === "fetch").every((e) => [m1.id, m2.id].includes(e.mm!)), "存取的只有两只要处理的玛蕾菲雅");
  assertBatchOrder(w, [m1.id!, m2.id!], { [m1.id!]: 1, [m2.id!]: 1 });
  // 61 级补石：两只都到 61 级之后才补，补完才去 65 的风景；每次喂下去的时候她们都在 73 级以下
  const feeds = w.ev.map((e, i) => ({ e, i })).filter((x) => x.e.t === "feed");
  assert.ok(feeds.length > 0 && feeds.every((x) => (x.e.a ?? 99) <= 73), "补石只在 73 级以下");
  const reach61 = (id: number) => w.ev.findIndex((e) => e.t === "lvl" && e.mm === id && (e.a ?? 0) >= 61);
  assert.ok(feeds[0].i > Math.max(reach61(m1.id!), reach61(m2.id!)), "两只都到 61 级之后才开始补石（61 级补石节点）");
  assert.ok(feeds[feeds.length - 1].i < w.ev.findIndex((e) => e.t === "talk" && e.a === 65), "补石都做完了才去 65 级的风景");
  // 存取次数（用户 2026-11-29：「存取 MM 很多时候没必要，增加了时间损失」）：宠物栏放得下两只，所以寄放里那只只在节点 1 取一次，
  // 中间十五个节点一次不存不取，最后收尾两只各存一次
  const ops = nodeOps(w);
  assert.deepEqual(ops[1], { fetch: 1, store: 0 }, `节点 1：寄放里那只取出来一次，谁都不存回：${JSON.stringify(ops[1])}`);
  for (let n = 2; n <= 16; n++) assert.deepEqual(ops[n], { fetch: 0, store: 0 }, `节点 ${n}：都在宠物栏里，不存不取：${JSON.stringify(ops[n])}`);
  assert.deepEqual(ops[17], { fetch: 0, store: 2 }, `节点 17（收尾）：改名后两只各存一次：${JSON.stringify(ops[17])}`);
  assert.equal(w.ev.filter((e) => e.t === "store").length, 2, "全程只存两次");
  assert.equal(w.ev.filter((e) => e.t === "fetch").length, 1, "全程只取一次");
  // 背包：杂物存进寄放、跑完取回；项链还在；灵石一颗不留
  assert.deepEqual(w.st.inv.filter((i) => /牛肉|斧头/.test(i.name)).map((i) => i.name).sort(), ["斧头", "牛肉"], "杂物取回来了");
  assert.ok(w.st.inv.some((i) => i.name === "项链") && w.st.inv.every((i) => !/灵石$|灵项链/.test(i.name)), "项链还在、灵石和灵石项链不留");
  // 开关：练级时开了自动清包，结束恢复
  assert.ok(w.flagLog.includes("自动清包:1") && w.flagLog.lastIndexOf("自动清包:0") > w.flagLog.lastIndexOf("自动清包:1"), "打灵石 / 练级开的开关结束时恢复");
  assert.ok(w.flagLog.includes("自动战斗:1") && w.flagLog.includes("快速战斗:1"), "开头打开自动战斗、快速战斗");
  // 外挂「满级自动换宠」：开跑后关掉（它会把满级的战宠换成 1 级的玛蕾菲雅）、结束恢复成原来的（原来是开的）
  assert.ok(w.flagLog.indexOf("自动换宠:0") >= 0 && w.flagLog.indexOf("自动换宠:0") < w.flagLog.indexOf("自动清包:1") && w.flagLog[w.flagLog.length - 1 - [...w.flagLog].reverse().findIndex((x) => x.startsWith("自动换宠"))] === "自动换宠:1" && w.st.flags["自动换宠"] === true, `自动换宠：开头关、结束恢复成开：${w.flagLog.filter((x) => x.startsWith("自动换宠")).join(" ")}`);
  // 总结：每只的等级、四项读数、名字、在寄放里
  assert.ok(w.st.logs.some((l) => /寄放里第 \d+ 只：79 级（等级上限 79），体 50 腕 50 耐 50 敏 50，名字「满石79玛蕾菲雅」/.test(l)), "总结里有每只的读数与名字");
  assert.ok(w.st.logs.some((l) => /寄放里第 \d+ 只：2 级.*名字「没改名」/.test(l)), "总结里也说那只 2 级的没改名、没动");
  assert.ok(w.st.logs.some((l) => /跳过：寄放里第 1 只，2 级（2~60 级、没改名/.test(l)), "开头清点里说明了跳过");
  assert.ok(w.maxBag <= 15);
  // 65 到 70 那一处每只送三朵「玛蕾菲雅喜欢的花」（用户 2026-11-30：拿到就丢掉，不存寄放；只有 7.5 版的支线用得上，以后再去还能拿）
  assert.equal(w.poolItems.filter((n) => n === "玛蕾菲雅喜欢的花").length, 0, "花一朵都没存进寄放");
  assert.equal(w.st.inv.filter((i) => i.name === "玛蕾菲雅喜欢的花").length, 0, "背包里一朵不留（不占格子）");
  assert.equal(w.dropLog.filter((n) => n === "玛蕾菲雅喜欢的花").length, 6, "两只共六朵花都丢掉了");
  assert.ok(!w.st.logs.some((l) => /这次存进随身寄放 \d+ 朵/.test(l)), "总结里不再有「存了几朵」");
  assert.ok(w.storeLog.filter((n) => n === "玛蕾菲雅喜欢的花").length === 0 && !w.fetchLog.includes("玛蕾菲雅喜欢的花"), "没存过、没取过");
  const talk65 = w.ev.map((e, i) => (e.t === "talk" && e.a === 65 ? i : -1)).filter((i) => i >= 0);
  assert.equal(talk65.length, 2, "65 级那一处两只各看一次（花每只看完就丢，上面已经数过丢了六朵）");
}

// ---------------------------------------------------------------------------------------------------------------------
// 2) 她在 73 级以下倒下：马上就地补石再接着练；最后照样满
// ---------------------------------------------------------------------------------------------------------------------
{
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED }), m2 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w: World = world({ bar: [other(0, "战宠甲", "battle"), other(1, "骑宠乙", "ride"), m1], pool: [m2], seed: 11, fall: (mm) => mm.id === m1.id && mm.level >= 40 && w.falls < 1 });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "一条龙：做完了"), `倒下一次后接着跑完：${w.st.logs.slice(-3).join(" | ")}`);
  assert.equal(w.falls, 1, "倒下了一次");
  assert.ok(said(w, "玛蕾菲雅倒下了（40 级") && said(w, "她在 73 级以下倒下：现在就地补石"), "说清楚哪一只、几级、扣成了多少，并就地补石");
  assert.ok(isFull(m1) && isFull(m2) && m1.level === 79 && m2.level === 79 && m1.freeName === NAMED79, "最终两只都是 79 级四项全 50");
  assert.match(lastLog(w, "一条龙：做完了"), /倒下 1 次，补石 3 次/, "倒下补一次、61 级各补一次（共三次补石）");
  assertBatchOrder(w, [m1.id!, m2.id!], { [m1.id!]: 1, [m2.id!]: 1 });
}

// ---------------------------------------------------------------------------------------------------------------------
// 3) 她在 74 级以上倒下：马上停下，说清楚哪一只、扣成了多少，不再往下练
// ---------------------------------------------------------------------------------------------------------------------
{
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED }), m2 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w: World = world({ bar: [other(0, "战宠甲", "battle"), m1], pool: [m2], seed: 3, fall: (mm) => mm.level >= 75 && w.falls < 1 });
  const r = run(w);
  assert.ok(!r.wasRunning && w.falls === 1, "倒下后脚本停了");
  assert.ok(said(w, "她在 74 级以上倒下") && /玛蕾菲雅倒下了（7[5-9] 级/.test(lastLog(w, "玛蕾菲雅倒下了")) && /成长率合计 \d+ 变成 \d+（体/.test(lastLog(w, "玛蕾菲雅倒下了")), `说清楚几级、扣了多少：${lastLog(w, "玛蕾菲雅倒下了")}`);
  assert.ok(!said(w, "一条龙：做完了") && !w.ev.some((e) => e.t === "rename"), "不继续往下练，也没有改名满石79");
  assert.ok(said(w, "一条龙现状"), "停下时印现状");
  assert.deepEqual(w.st.pets.map((p) => `${p.slot}:${p.name}:${p.state}`).filter((x) => !/玛蕾菲雅/.test(x)), ["0:战宠甲:battle"], "停下时战宠换回来了");
}

// ---------------------------------------------------------------------------------------------------------------------
// 4) 复查节点：61 级补满之后又被扣了点（66 级时被扣 2 点），70 级风景之后、往上练之前复查补回来；喂的时候她们都在 73 级以下；
//    每一场战斗经验很大（一场连升好几级）也一样
// ---------------------------------------------------------------------------------------------------------------------
for (const big of [false, true]) {
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED }), m2 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w = world({ bar: [other(0, "战宠甲", "battle"), m1], pool: [m2], seed: 21, deduct: { at: 66, n: 2 }, gain: big ? () => 1000 : undefined });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "一条龙：做完了"), `复查（经验${big ? "很大" : "正常"}）：${w.st.logs.slice(-3).join(" | ")}`);
  assert.ok(isFull(m1) && isFull(m2) && m1.level === 79 && m2.level === 79, `最后都满（${big ? "很大" : "正常"}）：${m1.ext.alloc} ${m2.ext.alloc}`);
  assert.ok(w.ev.filter((e) => e.t === "feed").every((e) => (e.a ?? 99) <= 73), "每一次喂都在 73 级以下");
  assert.ok(w.fedBad === 0, "没有白喂（项链用到 74 级以上的她身上）");
  // 复查的那次补石发生在 70 级风景之后、往 75 级练之前
  const lastFeed = w.ev.map((e, i) => (e.t === "feed" ? i : -1)).filter((i) => i >= 0).pop()!;
  const talk70 = w.ev.map((e, i) => (e.t === "talk" && e.a === 70 ? i : -1)).filter((i) => i >= 0);
  assert.ok(lastFeed > Math.max(...talk70) && lastFeed < w.ev.findIndex((e) => e.t === "talk" && e.a === 75), "复查的补石在 70 级风景之后、75 级风景之前");
  assertBatchOrder(w, [m1.id!, m2.id!], { [m1.id!]: 1, [m2.id!]: 1 });
}

// ---------------------------------------------------------------------------------------------------------------------
// 5) 中途停下（任何一个不在「放出来说话」中间的时刻）重跑：靠重新清点接着做，最后结果一样，每处风景每只只看一次
// ---------------------------------------------------------------------------------------------------------------------
{
  for (const cut of [30, 250, 700, 1300, 2300, 4000, 6000]) {
    const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED }), m2 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
    const w = world({ bar: [other(0, "战宠甲", "battle"), other(1, "骑宠乙", "ride"), m1], pool: [m2], inv: ["项链", "牛肉"], seed: 9 });
    const eng = new AssaScriptEngine(w.env);
    eng.start(SRC);
    let now = 1_000_000;
    for (let i = 0; i < cut && eng.running; i++) { w.step(i); eng.tick(now); now += 600; }
    for (let i = 0; i < 400 && eng.running && w.ground; i++) { w.step(i); eng.tick(now); now += 600; } // 不在她放在地上的时候停
    if (eng.running) eng.stop("手动停");
    assert.ok(!w.ground, "停下时她不在地上");
    // 手动点停止不会跑结尾（.end.）：她还在出战、战宠被换下。重跑时靠上一次开跑记下的（浏览器里的小纸条）才知道最后该换回谁
    const r2 = run(w); // 重跑
    assert.ok(!r2.wasRunning && said(w, "一条龙：做完了"), `在第 ${cut} 拍停下重跑，跑完：${w.st.logs.slice(-9).join(" | ")}`);
    assert.ok([m1, m2].every((m) => m.level === 79 && isFull(m) && m.freeName === NAMED79 && w.pool.includes(m)), `停在第 ${cut} 拍重跑：两只都 79 级满石、改名、在寄放里`);
    for (const c of CAPS) assert.ok(w.talks.filter((t) => t.cap === c && t.ok).length === 2, `停在第 ${cut} 拍重跑：上限 ${c} 这一处每只只看一次（${w.talks.filter((t) => t.cap === c).length} 次说话）`);
    assert.ok(w.st.inv.some((i) => i.name === "牛肉"), "重跑后杂物也取回来了");
    assert.equal(w.st.flags["自动换宠"], true, `停在第 ${cut} 拍重跑：自动换宠恢复成原来的「开」（手动停止那次它被关了，重跑靠浏览器里记的才知道原来是开的）`);
    assert.deepEqual(w.st.pets.map((p) => `${p.slot}:${p.name}:${p.state}`), ["0:战宠甲:battle", "1:骑宠乙:ride"], `停在第 ${cut} 拍重跑：战宠状态和开跑前一样`);
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// 6) 宠物栏里同时有别的玛蕾菲雅（没改名的 2 级，要跳过）：按格位认人，不碰她；开局没喂满的（1 级、61 级）先喂满（阶段一）再按节点走；
//    开局没人骑、没人出战：结束时也一样
// ---------------------------------------------------------------------------------------------------------------------
{
  const skip = mkMM(2, [30, 30, 30, 30]);
  const m1 = mkMM(1, [50, 50, 44, 50]), m2 = mkMM(62, [50, 50, 50, 46], { limit: 65 });
  const w = world({ bar: [other(0, "战宠甲", "rest"), skip, m1], pool: [m2], seed: 4, inv: ["项链"] });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "一条龙：做完了"), `阶段一先喂满再往下：${w.st.logs.slice(-3).join(" | ")}`);
  assert.ok(w.pool.includes(m1) && w.pool.includes(m2) && [m1, m2].every((m) => m.level === 79 && isFull(m) && m.freeName === NAMED79), `1 级没满的、62 级没满的都喂满、练到 79、改名：${m1.level} ${m2.level} ${m1.ext.alloc} ${m2.ext.alloc}`);
  assert.ok(w.st.pets.includes(skip) && skip.slot === 1 && skip.freeName === "" && !w.ev.some((e) => e.mm === skip.id && ["fetch", "store", "rename", "lvl", "talk"].includes(e.t)), "宠物栏里没改名的 2 级那只一动没动");
  assert.deepEqual(w.st.pets.filter((p) => p !== skip).map((p) => `${p.slot}:${p.name}:${p.state}`), ["0:战宠甲:rest"], "开局没人出战：结束时也没有人出战（她们都休息了）");
  assert.ok(w.ev.some((e) => e.t === "feed" && e.mm === m1.id) && w.ev.some((e) => e.t === "feed" && e.mm === m2.id), "两只都真的喂过");
  assert.ok(w.ev.findIndex((e) => e.t === "lvl") > w.ev.map((e, i) => (e.t === "rename" ? i : -1)).filter((i) => i >= 0)[0], "阶段一（喂满改名）在阶段二（练级）之前");
  const firstLvl = w.ev.findIndex((e) => e.t === "lvl");
  assert.equal(w.ev.slice(0, firstLvl).filter((e) => e.t === "store").length, 0, "阶段一喂满改名之后不马上存进寄放（阶段二还要取出来）；宠物栏有空格，从头到尾不为腾位置存");
  assert.equal(w.ev.slice(0, firstLvl).filter((e) => e.t === "fetch").length, 1, "阶段一只从寄放取一次（那只 62 级的）");
}

// 6b) 阶段一宠物栏满着（四只别的宠物 + 一只要喂的玛蕾菲雅，寄放里还有一只要喂的）：喂满的先留在宠物栏，要从寄放取下一只时才存一只腾位置
{
  const m1 = mkMM(1, [50, 50, 44, 50]), m2 = mkMM(1, [50, 50, 50, 46]);
  const w = world({ bar: [other(0, "战宠甲", "battle"), other(1, "骑宠乙", "ride"), other(2, "战宠丙", "rest"), other(3, "战宠丁", "rest"), m1], pool: [m2], seed: 8, inv: ["项链"] });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "一条龙：做完了") && [m1, m2].every((m) => m.level === 79 && isFull(m) && m.freeName === NAMED79), `宠物栏满着阶段一也做得完：${w.st.logs.slice(-3).join(" | ")}`);
  const firstLvl = w.ev.findIndex((e) => e.t === "lvl");
  const p1 = w.ev.slice(0, firstLvl).filter((e) => e.t === "store" || e.t === "fetch").map((e) => `${e.t}:${e.mm === m1.id ? "m1" : "m2"}`);
  assert.deepEqual(p1, ["store:m1", "fetch:m2"], `阶段一：只有取第二只时才把喂满的第一只存进去腾位置：${p1}`);
}

// ---------------------------------------------------------------------------------------------------------------------
// 7) 没有要做的：只有已完成的（满石79）和跳过的：说明、不整理背包；一只 79 级没改名的满的：改名满石、再改满石79；宠物栏满了取不出来：停下说明
// ---------------------------------------------------------------------------------------------------------------------
{
  const done = mkMM(79, [50, 50, 50, 50], { limit: 79, named: NAMED79 }), lo = mkMM(30, [30, 30, 30, 30], { limit: 30 }), hi = mkMM(76, [40, 40, 40, 40], { limit: 79 });
  const w = world({ bar: [other(0, "战宠甲", "battle"), done], pool: [lo, hi], inv: ["项链", "牛肉"] });
  run(w, 3000);
  assert.ok(said(w, "没有要做的玛蕾菲雅（已完成 1 只，跳过 1 只 2~60 级的、1 只 74 级以上的") && w.ops.length === 0 && w.st.inv.some((i) => i.name === "牛肉"), `只有已完成和跳过的：${w.st.logs.slice(-4).join(" | ")}`);
  assert.ok(w.st.pets.includes(done) && done.freeName === NAMED79, "已完成的不动");
  // 79 级、本来全 50、没改名
  const f79 = mkMM(79, [50, 50, 50, 50], { limit: 79 });
  const w2 = world({ bar: [other(0, "战宠甲", "battle")], pool: [f79], inv: ["项链"] });
  run(w2, 20000);
  assert.ok(f79.freeName === NAMED79 && w2.pool.includes(f79) && said(w2, "一条龙：做完了"), `79 级满的没改名：改名后存回：${w2.st.logs.slice(-3).join(" | ")}`);
  // 宠物栏满了、寄放里还有要处理的
  const full = world({ bar: [other(0, "战宠甲", "battle"), other(1, "战宠乙", "rest"), other(2, "战宠丙", "rest"), other(3, "战宠丁", "rest"), other(4, "战宠戊", "rest")], pool: [mkMM(1, [50, 50, 50, 50], { named: NAMED })], inv: ["项链"] });
  run(full, 3000);
  assert.ok(said(full, "宠物栏满了，请腾一格") && full.pool.length === 1 && full.st.pets.length === 5, "宠物栏满了取不出来：停下说明，不动别的宠物");
}

// ---------------------------------------------------------------------------------------------------------------------
// 8) 其他提示：没做成人礼；她的等级上限不到节点等级（正常不会）
// ---------------------------------------------------------------------------------------------------------------------
{
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w = world({ bar: [m1] });
  w.env.quests = () => [];
  run(w, 400);
  assert.ok(said(w, "要先完成「成人礼」") && w.ops.length === 0, "没做成人礼：说原因、不动手");
  const bad = mkMM(12, [50, 50, 50, 50], { named: NAMED, limit: 12 }); // 等级上限 12 不是关口：练不到 15
  const w2 = world({ bar: [bad] });
  run(w2, 8000);
  assert.ok(said(w2, "等级上限只有 12，练不到 15 级") && !w2.ev.some((e) => e.t === "lvl"), "上限不到节点等级：不空练，停下说明");
}

// ---------------------------------------------------------------------------------------------------------------------
// 9) 练级掉的战利品把背包占满（任务道具类，自动清包丢不掉）：补石前、节点开头丢掉（开头原有的杂物早存进寄放了）；灵石、项链、花不碰
// ---------------------------------------------------------------------------------------------------------------------
{
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED }), m2 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w = world({ bar: [other(0, "战宠甲", "battle"), m1], pool: [m2], inv: ["项链", "牛肉"], junkEvery: 3 });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "一条龙：做完了") && m1.level === 79 && isFull(m1) && isFull(m2), `战利品很多也能跑完：${w.st.logs.slice(-3).join(" | ")}`);
  assert.ok(w.dropLog.filter((n) => n === "超级姆依").length >= 5, `练级掉的战利品丢掉了（${w.dropLog.length} 件）`);
  assert.ok(w.dropLog.every((n) => n === "超级姆依" || n === "玛蕾菲雅喜欢的花" || /灵石$|灵项链/.test(n)), `丢的只有战利品、花和用不上的灵石 / 灵石项链：${[...new Set(w.dropLog)]}`);
  assert.ok(w.storeLog.filter((n) => n === "牛肉").length === 1 && w.st.inv.some((i) => i.name === "牛肉") && w.st.inv.some((i) => i.name === "项链"), "开头存进寄放的牛肉跑完取回，项链还在");
  assert.equal(w.poolItems.filter((n) => n === "玛蕾菲雅喜欢的花").length, 0, "花没往寄放里塞");
  assert.equal(w.dropLog.filter((n) => n === "玛蕾菲雅喜欢的花").length, 6, "六朵花都丢了");
  assert.ok(w.storeLog.filter((n) => n === "超级姆依").length === 0, "战利品没往寄放里塞");
  // 停在 65 级那处、花还在背包里没丢的 / 本来就带着花：重跑先丢，不存
  const mA = mkMM(65, [50, 50, 50, 50], { named: NAMED, limit: 70 }), mB = mkMM(65, [50, 50, 50, 50], { named: NAMED, limit: 70 });
  const w3 = world({ bar: [other(0, "战宠甲", "battle"), mA], pool: [mB], inv: ["项链", "玛蕾菲雅喜欢的花", "玛蕾菲雅喜欢的花", "玛蕾菲雅喜欢的花"] });
  run(w3, 20000);
  assert.ok(w3.poolItems.filter((n) => n === "玛蕾菲雅喜欢的花").length === 0 && w3.storeLog.indexOf("玛蕾菲雅喜欢的花") < 0 && w3.st.inv.every((i) => i.name !== "玛蕾菲雅喜欢的花"), "背包里原有的花：丢掉，不存进寄放");
  assert.ok(w3.dropLog.filter((n) => n === "玛蕾菲雅喜欢的花").length >= 3, "三朵都丢了");
}

// ---------------------------------------------------------------------------------------------------------------------
// 10) 打灵石前检查出战状态（用户实跑：人物身边没有出战宠，只有骑宠）：每一趟去之前玛蕾菲雅都休息、没有别的出战宠就把等级最高的战宠设成出战；
//     结束时恢复成开跑前（开跑前没有出战宠就是没有）；已经有出战的战宠不动
// ---------------------------------------------------------------------------------------------------------------------
{
  const fighters = (w: World) => w.ev.filter((e) => e.t === "farm");
  // a) 没有出战宠：骑宠乙在骑、战宠甲 Lv100 / 战宠丙 Lv140 休息、一只血 1 的 Lv150 不能选；玛蕾菲雅 61 级「改过名但四项没满」要被补满
  const weak = other(3, "残血战宠", "rest", 150); weak.hp = 1;
  const m1 = mkMM(61, [50, 50, 50, 46], { named: NAMED, limit: 65 });
  const w = world({ bar: [other(0, "战宠甲", "rest", 100), other(1, "骑宠乙", "ride"), m1, weak, other(4, "战宠丙", "rest", 140)], inv: ["项链"], seed: 6 });
  m1.state = "battle"; // 开跑时她还在出战（上一次手动停掉留下的）
  run(w, 3000);
  const f = fighters(w);
  assert.ok(f.length >= 1 && f.every((e) => e.text === "战宠丙" && e.a === 0), `每一趟打灵石：战斗里是等级最高、血大于 1 的战宠丙，玛蕾菲雅休息：${JSON.stringify(f)}`);
  assert.ok(said(w, "改过名但四项没满，要补"), "清点里说明：改过名但没满，要补");
  assert.ok(isFull(m1) && /满石/.test(m1.freeName ?? ""), `名字是满石玛蕾菲雅、61 级、四项不满：补到全 50：${m1.ext.alloc} ${m1.freeName} ${m1.level}`);
  // 结束（跑到「喂满」那一刻之后脚本继续往上练，这里只看喂满阶段）：用户原来没有出战宠
  const w1 = world({ bar: [other(0, "战宠甲", "rest", 100), other(1, "骑宠乙", "ride"), mkMM(61, [50, 50, 50, 46], { named: NAMED, limit: 65 })], inv: ["项链"], seed: 6 });
  const r = run(w1);
  assert.ok(!r.wasRunning && isFull(all(w1)[0]), "跑完");
  assert.deepEqual(w1.st.pets.map((p) => `${p.slot}:${p.name}:${p.state}`), ["0:战宠甲:rest", "1:骑宠乙:ride"], "开跑前没有出战宠：结束时也没有，骑乘不变");
  // b) 已经有出战的战宠：不动（战宠丁 Lv60 在出战，战宠丙 Lv140 休息：不换）
  const m2 = mkMM(61, [50, 50, 50, 46], { named: NAMED, limit: 65 });
  const w2 = world({ bar: [other(0, "战宠丁", "battle", 60), other(1, "战宠丙", "rest", 140), m2], inv: ["项链"], seed: 6 });
  run(w2, 3000);
  assert.ok(fighters(w2).length >= 1 && fighters(w2).every((e) => e.text === "战宠丁"), `已经有出战的战宠就不动：${JSON.stringify(fighters(w2))}`);
  // c) 没有任何能出战的：照样去打，说一句
  const m3 = mkMM(61, [50, 50, 50, 46], { named: NAMED, limit: 65 });
  const w3 = world({ bar: [other(0, "骑宠乙", "ride"), m3], inv: ["项链"], seed: 6 });
  run(w3, 3000);
  assert.ok(said(w3, "宠物栏里没有能出战的战宠") && fighters(w3).length >= 1, "没有可出战的也照常打，说一句");
  // d) 一条龙 61 级补石节点：打灵石前同样设出战（上面 a 的整条龙跑完后 w1 的 farm 事件都带战宠甲）
  assert.ok(fighters(w1).length > 0 && fighters(w1).every((e) => e.text === "战宠甲" && e.a === 0), `一条龙里 61 级补石也一样：${JSON.stringify(fighters(w1).slice(0, 3))}`);
}

// 11) 外挂「满级自动换宠」原来是关的：跑完还是关的，从来没打开过
{
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED }), m2 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w = world({ bar: [other(0, "战宠甲", "battle"), m1], pool: [m2], rotateOn: false, seed: 2 });
  run(w);
  assert.ok(said(w, "一条龙：做完了") && !w.flagLog.includes("自动换宠:1") && w.st.flags["自动换宠"] === false, "原来关着的：不会被打开");
}

// ---------------------------------------------------------------------------------------------------------------------
// 用户 2026-11-29 实跑后提的两处
// ---------------------------------------------------------------------------------------------------------------------
{
  // 1) 61 级打灵石：练级阶段设的「一场最多几只、多了逃」等开关要清掉，不然遇到三四只灵兽就逃跑、分身队解散、又重新叫，来回折腾
  const farm = SRC.slice(SRC.indexOf("label fm0\n"), SRC.indexOf("label fm0_go"));
  for (const line of ["set 敌人上限,0", "set 宠物残血防御,0", "set 宠物血线停遇敌,0", "set 人物防御,0"]) assert.ok(farm.split("\n").includes(line), `打灵石开头要有「${line}」`);
  assert.ok(farm.indexOf("set 敌人上限,0") < farm.indexOf("call @boss_on"), "叫分身之前就清掉");
  // 练级那边照旧会重新设回去
  const grind = SRC.slice(SRC.indexOf("label grind_go"), SRC.indexOf("label spot_one"));
  assert.ok(/^set 敌人上限,0$/m.test(grind) && /^set 宠物血线停遇敌,60$/m.test(grind) && /^call @boss_on$/m.test(grind) && !grind.includes("@clone_clr_ret"), "回去练级时重新设上；练级和打灵石一样叫分身队");

  // 2) 存取：宠物栏满着（3 只别的宠物 + 1 只玛蕾菲雅，寄放里还有 1 只）时才需要存一只腾位置；每个节点最多换两次手，不再是每做一步就存回
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED }), m2 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w = world({ bar: [other(0, "战宠甲", "battle"), other(1, "骑宠乙", "ride"), other(2, "战宠丙", "rest"), other(3, "战宠丁", "rest"), m1], pool: [m2], inv: ["项链"] });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "一条龙：做完了"), `宠物栏满着也跑得完：${w.st.logs.slice(-3).join(" | ")}`);
  for (const m of [m1, m2]) { assert.equal(m.level, 79); assert.ok(isFull(m)); assert.equal(m.freeName, NAMED79); assert.ok(w.pool.includes(m)); }
  assert.deepEqual(w.st.pets.map((p) => `${p.slot}:${p.name}:${p.state}`), ["0:战宠甲:battle", "1:骑宠乙:ride", "2:战宠丙:rest", "3:战宠丁:rest"], "四只别的宠物一只没动");
  assert.ok(w.ev.filter((e) => e.t === "store" || e.t === "fetch").every((e) => [m1.id, m2.id].includes(e.mm!)), "存取的只有玛蕾菲雅");
  const ops = nodeOps(w);
  // 节点 12 / 15 为批量补石节点：宠物栏仅一格可用时，为了把身上剩余灵石续喂给寄放里那只（省去重跑洞窟），允许按灵石种类换手；其余普通节点仍最多存 2 取 2
  for (let n = 1; n < ops.length; n++) if (ops[n] && n !== 12 && n !== 15) assert.ok(ops[n].store <= (n === 17 ? 3 : 2) && ops[n].fetch <= 2, `节点 ${n}：宠物栏只有一格可用时每个节点最多存两次、取两次（收尾那个节点多一次：两只改完名都要存）（${JSON.stringify(ops[n])}）`);
  assertBatchOrder(w, [m1.id!, m2.id!], { [m1.id!]: 1, [m2.id!]: 1 });

  // 3) 只有一只：从头到尾不存不取，只有最后收尾存一次
  const solo = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const ws = world({ bar: [other(0, "战宠甲", "battle"), other(1, "骑宠乙", "ride")], pool: [solo], inv: ["项链"] });
  run(ws);
  assert.ok(said(ws, "一条龙：做完了") && solo.level === 79 && solo.freeName === NAMED79 && ws.pool.includes(solo), `只有一只也跑得完：${ws.st.logs.slice(-2).join(" | ")}`);
  assert.equal(ws.ev.filter((e) => e.t === "fetch").length, 1, "只取一次（开头从寄放拿出来）");
  assert.equal(ws.ev.filter((e) => e.t === "store").length, 1, "只存一次（最后收尾）");
}

// ---------------------------------------------------------------------------------------------------------------------
// mmfix（用户 2026-11-29：「到祖母问石头每确认一次都还要重新快捷传送一次。但人明明就在这里」）
// 1) 在渔村镶项链、验品质：已经在渔村、离祖母祖父够近就直接说话，不传送；一趟打灵石回来整包灵石做完，渔村里一次传送都不再有
// ---------------------------------------------------------------------------------------------------------------------
const VIL = "/qwarp 2000 49 48";
// 只认打灵石的落点（21201 也是 45 级风景点所在的楼层，坐标不同）
const caveWarps = (w: World) => w.st.chats.filter((c) => /^\/qwarp (21001 5 5|21201 61 47|30001 26 15|11201 29 75)$/.test(c)).length;
const villageWarps = (w: World) => w.st.chats.filter((c) => c === VIL).length;
{
  // 一只 1 级的、四项 30/30/30/30，要喂到全 50，要打好几趟（一条龙整套跑完；后面练级、补石都不在渔村里多传送）
  const m1 = mkMM(1, [30, 30, 30, 30]);
  const w = world({ bar: [other(0, "战宠甲", "battle"), m1], inv: ["项链"], seed: 12, dropPerTrip: 15 });
  const r = run(w, 400000, SRC);
  assert.ok(!r.wasRunning && isFull(m1), `一条龙跑完：${w.st.logs.slice(-3).join(" | ")}`);
  const trips = caveWarps(w);
  assert.ok(trips >= 4, `要打好几趟（${trips}）`);
  assert.equal(villageWarps(w), trips, `渔村里传送只有「打完灵石回村」那 ${trips} 次，镶、验、喂整包灵石中间一次都没有（${villageWarps(w)} 次）`);
  const necks = w.ev.filter((e) => e.t === "feed").length;
  assert.ok(necks >= 8, `这一路镶了不少条项链（${necks}）：以前每条至少多传送一次`);
  // 不在渔村、或在渔村离得远：先传送一次，之后不再传
  for (const start of [{ floor: 1000, x: 10, y: 10 }, { floor: 2000, x: 10, y: 10 }]) {
    const m = mkMM(1, [50, 50, 50, 49]);
    const w2 = world({ bar: [other(0, "战宠甲", "battle"), m], inv: ["项链", "风灵石"], seed: 3, dropPerTrip: 15 });
    Object.assign(w2.st, start);
    run(w2, 400000, SRC);
    assert.ok(isFull(m), `从 ${start.floor}(${start.x},${start.y}) 起步也能做完：${w2.st.logs.slice(-2).join(" | ")}`);
    assert.ok(villageWarps(w2) >= 1 && villageWarps(w2) <= 1 + caveWarps(w2), `不在祖母旁边：先传送一次，之后每趟只有回村那一次（村 ${villageWarps(w2)}、洞 ${caveWarps(w2)}）`);
  }
  // 背包里先放好几颗不同的灵石、人在渔村旁边起步：第一趟出洞之前，整包灵石镶、验、喂一次都不传送
  const mf = mkMM(1, [30, 30, 30, 30]);
  const wf = world({ bar: [mf], inv: ["项链", "地灵石", "水灵石", "火灵石", "风灵石", "地灵石", "水灵石", "火灵石", "风灵石"], seed: 5 });
  run(wf, 20000, SRC);
  const firstCave = wf.st.chats.findIndex((c) => /^\/qwarp (21001 5 5|21201 61 47|30001 26 15|11201 29 75)$/.test(c));
  const before = (firstCave < 0 ? wf.st.chats : wf.st.chats.slice(0, firstCave)).filter((c) => c === VIL).length;
  assert.ok(wf.ev.filter((e) => e.t === "feed").length + wf.dropLog.length >= 4, `背包里的灵石做了好几条：${wf.st.logs.slice(-3).join(" | ")}`);
  assert.equal(before, 0, `在渔村旁边起步：出洞之前整包灵石镶、验、喂一次都不传送（${before} 次）`);
}

// 寄放里没有玛蕾菲雅：不再每个节点、每次找人都向服务端查一遍寄放（每查一次要等回话）
{
  const m = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w = world({ bar: [other(0, "战宠甲", "battle"), m], pool: [], inv: ["项链"], seed: 4 });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "一条龙：做完了") && m.level === 79 && isFull(m));
  const n = w.st.chats.filter((c) => c === "/petpool 玛蕾菲雅").length;
  console.log("[数] 寄放里没有玛蕾菲雅时 /petpool", n, "次");
  assert.ok(n <= 6, `/petpool 只在开头清点和存回之后查（${n} 次，以前每个节点好几次）`);
}


// ---------------------------------------------------------------------------------------------------------------------
// 2026-11-29 审查清单（fixc1）：A3 开头检查没过 / 没有要做的玛蕾菲雅时不动背包里的肉；A4 连续两趟倒下才停；C3 练级后赶路逃跑开回来；
// C5 开跑前检查（等级、寄放道具与宠物的位子、石币）；B4 面板上宠物的行动是防御时不空转；C6 进洞等 20 秒
// ---------------------------------------------------------------------------------------------------------------------
const touched = (w: World, ...flags: string[]) => w.flagLog.filter((f) => flags.some((k) => f.startsWith(`${k}:`)));
/** 脚本把这几个开关「打开」过几次（结束时 @flags_restore 把关着的再「关」一遍不算） */
const turnedOn = (w: World, ...flags: string[]) => w.flagLog.filter((f) => flags.some((k) => f === `${k}:1`));
{
  // A3：没有要做的玛蕾菲雅（只有一只已经完成的）：自动清包、丢非血肉一个都不能开，背包里的肉没动
  const done = mkMM(79, [50, 50, 50, 50], { named: NAMED79, limit: 79 });
  const w = world({ bar: [other(0, "战宠甲", "battle"), done], inv: ["项链", "牛肉", "肉干"] });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "没有要做的玛蕾菲雅"), `没有事可做：${w.st.logs.slice(-3).join(" | ")}`);
  assert.deepEqual(turnedOn(w, "自动清包", "丢非血肉"), [], "没有要做的：自动清包、丢非血肉都没开");
  assert.deepEqual(w.st.inv.map((i) => i.name), ["项链", "牛肉", "肉干"], "背包里的东西一件没动");
  assert.equal(w.storeLog.length, 0, "也没有存进寄放");
  // 成人礼没做：同样什么都不动
  const w2 = world({ bar: [other(0, "战宠甲", "battle"), mkMM(1, [50, 50, 50, 50], { named: NAMED })], inv: ["项链", "牛肉"] });
  w2.env.quests = () => [{ name: "成人礼", state: "未完成" }];
  run(w2);
  assert.ok(said(w2, "要先完成「成人礼」") && turnedOn(w2, "自动清包", "丢非血肉").length === 0 && w2.storeLog.length === 0, "成人礼没做：自动清包、丢非血肉都没开、也没动背包");
  // 有事可做：整理背包之后才开（先存、后开：肉被存进寄放，不是被吃掉 / 销毁）
  const m1 = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w3 = world({ bar: [other(0, "战宠甲", "battle"), m1], inv: ["项链", "牛肉"] });
  run(w3);
  assert.ok(said(w3, "一条龙：做完了"));
  assert.deepEqual(w3.storeLog.slice(0, 1), ["牛肉"], "牛肉先存进了寄放");
  assert.ok(turnedOn(w3, "自动清包", "丢非血肉").length >= 2, "有事可做：两个开关照样开");
  assert.ok(w3.flagLog.indexOf("自动清包:1") > -1 && w3.storeLog.length > 0, "存进寄放在先");
}
{
  // A4：连续两趟倒下就停；中间有一趟没倒就清零
  const mk = (dieTrips: number[]) => {
    const m = mkMM(1, [30, 30, 30, 30]);
    return { m, w: world({ bar: [other(0, "战宠甲", "battle"), m], inv: ["项链"], seed: 12, dropPerTrip: 15, dieTrips }) };
  };
  const a = mk(Array.from({ length: 40 }, (_, i) => i + 1));
  run(a.w);
  assert.ok(said(a.w, "人物已经倒下两次了"), `每一趟都倒下：停下说明（${a.w.st.logs.slice(-2).join(" | ")}）`);
  assert.equal(a.w.farmTrips, 2, `第二趟倒下就停（打了 ${a.w.farmTrips} 趟）`);
  assert.ok(!said(a.w, "一条龙：做完了"));
  const b = mk([1, 3, 5, 7]);
  const rb = run(b.w);
  assert.ok(!rb.wasRunning && said(b.w, "一条龙：做完了") && isFull(b.m), `隔一趟倒一次（中间打完过一趟）：不停，照样跑完（${b.w.st.logs.slice(-2).join(" | ")}）`);
  assert.ok(b.w.farmTrips >= 7, `这一路至少打了七趟，倒下四次都没被停（${b.w.farmTrips}）`);
  const c = mk([1, 2]);
  run(c.w);
  assert.ok(said(c.w, "人物已经倒下两次了") && c.w.farmTrips === 2, "连着两趟：停");
}
{
  // C3：练级结束后赶路逃跑开回来（每个「关」后面都有「开」，最后是开着的）
  const m = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w = world({ bar: [other(0, "战宠甲", "battle"), m], inv: ["项链"] });
  run(w);
  assert.ok(said(w, "一条龙：做完了"));
  const esc = touched(w, "赶路逃跑");
  assert.ok(esc.length >= 4 && esc[esc.length - 1] === "赶路逃跑:1", `最后一次是开：${esc.slice(-4)}`);
  // 换练级点时 grind_go 会连着关两次，合并相邻重复之后：关、开、关、开……每个「关」后面都有「开」
  const runs = esc.filter((f, i) => f !== esc[i - 1]);
  assert.equal(runs[runs.length - 1], "赶路逃跑:1");
  runs.forEach((f, i) => { if (f === "赶路逃跑:0") assert.equal(runs[i + 1], "赶路逃跑:1", `第 ${i} 段关了之后接着有一次开`); });
  assert.ok(runs.filter((f) => f === "赶路逃跑:0").length >= 10, `练级阶段每个节点都关过再开回来（${runs.length} 段）`);
  const grind = SRC.slice(SRC.indexOf("label tr_done"), SRC.indexOf("label tr_dwait"));
  assert.ok(grind.indexOf("set 赶路逃跑,1") > grind.indexOf("label tr_dw") && grind.indexOf("set 赶路逃跑,1") < grind.indexOf("chpet ms,0"), "练级结束：等这一场打完之后、让她休息之前开回来");
}
{
  // C5：开跑前检查，一次说清楚，什么都不动
  const base = (o: Partial<Opt>) => world({ bar: [other(0, "战宠甲", "battle"), mkMM(1, [30, 30, 30, 30])], inv: ["项链", "牛肉", "肉干", "斧头", "盾牌", "鞋"], ...o });
  const stopped = (w: World) => !w.st.eo && w.storeLog.length === 0 && turnedOn(w, "自动清包", "丢非血肉").length === 0 && w.st.inv.length === 6;
  const expectStop = (w: World, kws: string[], why: string) => {
    const r = run(w);
    assert.ok(!r.wasRunning, `${why}：脚本停下了`);
    for (const k of kws) assert.ok(said(w, k), `${why}：要说「${k}」（${w.st.logs.slice(-4).join(" | ")}）`);
    assert.ok(said(w, "什么都没有做") && stopped(w), `${why}：什么都没动（存 ${w.storeLog.length}、背包 ${w.st.inv.length}）`);
  };
  // 通过：道具、宠物放得下、石币够
  const ok = base({});
  const rok = run(ok, 400000);
  assert.ok(!rok.wasRunning && said(ok, "一条龙：做完了") && !said(ok, "什么都没有做"), "都够：照常跑完");
  // 等级不够 70
  expectStop(base({ level: 69 }), ["等级不够：打灵石要进四个洞窟，要 70 级"], "等级 69");
  const w70 = base({ level: 70 });
  run(w70);
  assert.ok(!said(w70, "等级不够") && said(w70, "一条龙：做完了"), "70 级够：照常跑完");
  // 寄放放不下：道具（背包里 5 件杂物，寄放只剩 2 个位子）
  const wi = base({}); wi.poolItems.push(...Array.from({ length: 28 }, (_, i) => `旧${i}`));
  expectStop(wi, ["随身寄放的道具放不下：道具寄放 28/30 件，只剩 2 个空位"], "寄放道具");
  // 寄放放不下：宠物（宠物栏里一只要处理的玛蕾菲雅，寄放宠物栏已满）
  const wp = base({ poolPetsMax: 2, pool: [mkMM(2, [30, 30, 30, 30]), mkMM(3, [30, 30, 30, 30])] });
  expectStop(wp, ["随身寄放的宠物栏放不下：宠物寄放 2/2 只，只剩 0 个空位"], "寄放宠物");
  // 石币不够付寄放费：5 件杂物 250 加一只玛蕾菲雅 330
  expectStop(base({ gold: 500 }), ["石币不够付寄放费", "至少要 580 石币"], "石币 500");
  // 几项一起不够：一次说清楚
  const wa = base({ level: 60, gold: 10, poolItemsMax: 3 });
  expectStop(wa, ["等级不够", "随身寄放的道具放不下", "石币不够付寄放费", "上面有 3 项不够"], "几项一起");
  // 服务端没回话：说一声，不往下做
  expectStop(base({ poolSilent: true }), ["没能问到随身寄放现在存了多少"], "poolinfo 没回话");
  // 门槛和脚本、服务端对得上：四个洞窟里最高的是玄黄 70
  assert.ok(/^check 人物等级,>=,70,ck_lv$/m.test(SRC), "检查的是 70 级");
}
{
  // B4：面板上宠物的行动是防御：到练级点开打之前就停下说明，一场都没打
  const m = mkMM(1, [50, 50, 50, 50], { named: NAMED });
  const w = world({ bar: [other(0, "战宠甲", "battle"), m], inv: ["项链"], petGuard: true });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "面板上宠物的行动不是「普通攻击」或「智能判断」"), `宠物行动是防御：停下说明（${w.st.logs.slice(-3).join(" | ")}）`);
  assert.equal(w.fights, 0, "一场都没打");
  assert.ok(!said(w, "一条龙：做完了"), "没有空转到超时");
  // 宠物行动是普通攻击 / 智能判断：照常（上面所有的全流程测试用的就是这个设定）
}
{
  // C6：进洞等 20 秒（和别处一样）
  assert.ok(!/waitmap (21001|21201|30001|11201),8,/.test(SRC), "打灵石进洞不再只等 8 秒");
  for (const f of [21001, 21201, 30001, 11201]) assert.ok(new RegExp(`^waitmap ${f},20,fm\\d_gate$`, "m").test(SRC), `进 ${f} 等 20 秒`);
  // D2：走不到的四五行已经删了（grep 不到「改名后的 petstore ms」紧跟在 goto pool_next 后面）
  assert.ok(!/goto pool_next\npetstore ms/.test(SRC), "改名之后走不到的那几行已删");
}

// ---------------------------------------------------------------------------------------------------------------------
// 2026-12-06 新增：多只 MM 跨只续喂剩余灵石 & 顺手喂拒绝/保护50的二等项链 & 喂完切回先完成第 1 只（阶段一与 61 级补石都生效）
// ---------------------------------------------------------------------------------------------------------------------
{
  // A) 阶段一多只 MM：m1 敏 49 体 40（带着 13 颗风灵石），m2/m3 也缺敏 → 敏满后剩余风灵石不丢，直接切去喂 m2/m3，身上灵石喂完再切回先完成 m1
  const m1 = mkMM(1, [40, 50, 50, 49]), m2 = mkMM(1, [50, 50, 50, 42]), m3 = mkMM(1, [50, 50, 50, 42]);
  const w = world({
    bar: [other(0, "战宠甲", "battle"), m1, m2, m3],
    inv: ["项链", ...Array(13).fill("风灵石")],
    seed: 7,
  });
  const r = run(w);
  assert.ok(!r.wasRunning && said(w, "一条龙：做完了"), `多只阶段一跨只续喂应完整跑完：${w.st.logs.slice(-3).join(" | ")}`);
  assert.ok([m1, m2, m3].every((m) => isFull(m) && m.level === 79 && m.freeName === NAMED79), "三只全部满石 79");
  assert.ok(said(w, "背包里还有风灵石，先切到宠物栏第"), "m1 敏满后剩余风灵石切去喂下一只，没有直接丢掉");
  assert.ok(said(w, "身上灵石喂完了，切回宠物栏第"), "身上灵石喂完后切回前面格位先完成第 1 只");
  // 验证在第一次进洞打灵石之前，m2（甚至 m3）就已经吃到了背包里原本剩下的风灵石
  const firstFarm = w.ev.findIndex((e) => e.t === "farm");
  const earlyM2Feed = w.ev.findIndex((e) => e.t === "feed" && e.mm === m2.id);
  assert.ok(earlyM2Feed >= 0 && (firstFarm < 0 || earlyM2Feed < firstFarm), `还没进洞打新石头，m2 就已经吃到了 m1 剩下的风灵石（feed@${earlyM2Feed} vs farm@${firstFarm}）`);

  // B) 61 级批量补石：三只满石玛蕾菲雅都缺敏（m1 差 2，m2/m3 各差 6），一趟玄黄洞窟的灵石直接喂完三只，不会打完第一只就丢光重打
  const r1 = mkMM(61, [50, 50, 50, 48], { named: NAMED, limit: 65 });
  const r2 = mkMM(61, [50, 50, 50, 44], { named: NAMED, limit: 65 });
  const r3 = mkMM(61, [50, 50, 50, 44], { named: NAMED, limit: 65 });
  const wr = world({ bar: [other(0, "战宠甲", "battle"), r1, r2, r3], inv: ["项链"], seed: 13 });
  const rr = run(wr);
  assert.ok(!rr.wasRunning && said(wr, "一条龙：做完了"), `61 级三只批量补石跑完：${wr.st.logs.slice(-3).join(" | ")}`);
  assert.ok([r1, r2, r3].every((m) => isFull(m) && m.level === 79 && m.freeName === NAMED79), "61 级三只全部补满练到 79");
  const windTrips = wr.st.chats.filter((c) => c.startsWith("/qwarp 11201 ")).length;
  assert.ok(windTrips <= 2, `61 级三只共缺 14 点敏：剩余风灵石跨只共用，只需去玄黄洞窟 ${windTrips} 趟（以前至少 3 趟）`);
  assert.ok(said(wr, "背包里还有风灵石，先切到宠物栏第"), "61 级补石也跨只续喂了剩余风灵石");

  // C) 拒绝的二等灵石项链顺手喂给宠物栏另一只：m1=(50,50,50,49) 对项已满不吃二等风灵项链，但 m2=(40,40,40,40) 直接吃掉不浪费
  const n1 = mkMM(1, [50, 50, 50, 49]), n2 = mkMM(1, [40, 40, 40, 40]);
  const wn = world({ bar: [other(0, "战宠甲", "battle"), n1, n2], inv: ["项链"], seed: 2 });
  // 塞一条已经验出二等「还好」的风灵项链进背包
  wn.st.inv.push({ slot: 10, id: 9999, name: "风灵项链", pile: 1, memo: "还好|风" } as InvItem);
  run(wn, 200);
  assert.ok(said(wn, "顺手喂给宠物栏第 3 格的玛蕾菲雅"), "当前这只不要的二等项链顺手喂给了宠物栏另一只，没有丢掉");
  const firstFeed = wn.ev.find((e) => e.t === "feed");
  assert.ok(firstFeed && firstFeed.mm === n2.id && firstFeed.b === 161, `第一口喂给 m2（+2/-1，合计 160→161）：${JSON.stringify(firstFeed)}`);
  assert.ok(wn.ev.findIndex((e) => e.t === "feed" && e.mm === n2.id) < (wn.ev.findIndex((e) => e.t === "farm") === -1 ? 999999 : wn.ev.findIndex((e) => e.t === "farm")), "进洞打新石头前就已经顺手把这条二等风灵项链喂给了 m2");

  // D) 情景 B 下半段：m1 体 47、敏 50（对项已满），遇到二等水灵项链时，宠物栏里有 m2=(40,40,40,40) 没满 → 优先喂给 m2，不破 m1 的 50 敏
  const b1 = mkMM(1, [47, 50, 50, 50]), b2 = mkMM(1, [40, 40, 40, 40]);
  const wb = world({ bar: [other(0, "战宠甲", "battle"), b1, b2], inv: ["项链"], seed: 2 });
  wb.st.inv.push({ slot: 10, id: 9998, name: "水灵项链", pile: 1, memo: "还好|水" } as InvItem);
  run(wb, 200);
  const bFirst = wb.ev.find((e) => e.t === "feed");
  assert.ok(bFirst && bFirst.mm === b2.id && bFirst.b === 161, `情景 B：体 47 敏 50 遇二等水灵石优先让给 m2（+2/-1，合计 160→161）：${JSON.stringify(bFirst)}`);
  assert.equal((b1.ext.alloc as number[])[3], 50, "m1 的 50 敏没有被二等水灵石扣破");
}

console.log("PASS mm9dragon.test.ts (一条龙：假世界全流程、按节点一批一批、倒下、复查、重跑、跳过、战宠不动)");
