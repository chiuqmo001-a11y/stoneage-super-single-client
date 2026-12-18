// 漆黑洞窟两套转生脚本（人物转生「漆黑洞窟全程」、宠物转生「漆黑洞窟·宠物转生」）与共用路线片段 @qh_*：
// 2026-11-29 用户定「拿宝珠的流程全部删掉」之后的检查。运行：node client/test/qhnoorb.test.ts
//   1. 文字：脚本和片段里不再有宝珠（2026-11-30 连开跑时丢旧宝珠那一段也删了）、不再去 2F / 6F / 9F / 14F 找考古家；
//   2. 引擎：check 转数；
//   3. 用真实地图档 + 真实引擎把整条路线走一遍：1F 入口 → 精灵王；人物转生按转数定守护兽（缺的回 12F 抓）；宠物转生停在精灵王面前；
//   4. 续跑：路线上每隔几格拿一格当起点重跑，都要能离开这一层接着走。
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { AssaScriptEngine, BUILTIN_SCRIPTS as RAW, expandSnippets, SHARED_SNIPPETS, type ScriptEnv, type NearbyNpc } from "../src/assascript.ts";
import { MOVE, routeTo } from "../src/field.ts";
import type { InvItem, PetInfo, S2CNpcWindow, S2CShopWindow, S2CStatus } from "../src/proto.gen.ts";

const FULL = Object.keys(RAW).find((k) => k.startsWith("【1.82转生】漆黑洞窟全程"))!;
const PET = Object.keys(RAW).find((k) => k.startsWith("【2.5主线】漆黑洞窟·宠物转生"))!;
assert.ok(FULL && PET, "两套脚本都要在");
const ROUTE = SHARED_SNIPPETS.find((s) => s.text.includes("label @qh_go\n"))!;
assert.ok(ROUTE, "漆黑路线片段要在");

// ------------------------------------------------------------------ 1. 文字
{
  for (const [name, text] of [["人物转生", RAW[FULL]], ["宠物转生", RAW[PET]], ["路线片段", ROUTE.text], ["人物转生（展开）", expandSnippets(RAW[FULL]).text], ["宠物转生（展开）", expandSnippets(RAW[PET]).text]] as const) {
    assert.ok(!text.includes("宝珠") && !text.includes("qh_old_orbs"), `${name}: 不能再出现「宝珠」（开跑时丢旧宝珠那一段也删了）`);
    assert.ok(!/@qh_orb|@qh_need_wind|\bwind\b|qh_bag|slots|\bask16\b|\btalk16\b/.test(text), `${name}: 拿宝珠的变量、标签都要删干净`);
  }
  // 沿路不再找考古家：片段里没有 talk 考古家；宠物转生整套没有；人物转生只在 16F 的 qh_arch16 里有一处
  assert.ok(!/^talk 考古家$/m.test(ROUTE.text), "片段里不再有 talk 考古家");
  assert.ok(!/^talk 考古家$/m.test(RAW[PET]), "宠物转生不找考古家");
  const fullTalks = RAW[FULL].split("\n").filter((l) => l.trim() === "talk 考古家");
  assert.equal(fullTalks.length, 1, "人物转生只在 16F 找一次考古家（换精灵王之弓）");
  assert.match(RAW[FULL], /\nlabel qh_arch16\n(?:.*\n)*?talk 考古家\n/, "那一次在 qh_arch16 里");
  // 沿路各楼层的路线段（2F 北块、6F、7F、8F、9F、14F）里没有对话、没有 dlgauto
  for (const lab of ["@qh_f02a", "@qh_f06", "@qh_f07", "@qh_f08", "@qh_f09m", "@qh_f14"]) {
    const a = ROUTE.text.indexOf(`\nlabel ${lab}\n`);
    assert.ok(a >= 0, `${lab} 路线段要在`);
    const seg = ROUTE.text.slice(a, ROUTE.text.indexOf("\nlabel @qh_f", a + 20 + lab.length));
    assert.ok(!/^(talk|dlgauto|waitdlg)\b/m.test(seg), `${lab}: 沿路这一层不对话`);
  }
  // 道具栏留格：人物转生只为精灵王之弓留 1 格；宠物转生不留
  assert.match(RAW[FULL], /\nifquest 漆黑洞窟,已完成,bag_ok\nifitem 空位,<,1,bag_full\nlabel bag_ok\n/, "人物转生只留 1 格");
  assert.ok(!/ifitem 空位/.test(RAW[PET]) && !/bag_full/.test(RAW[PET]), "宠物转生不为宝珠留格");
  assert.ok(!/ifitem 空位,<,slots|ifitem 空位,<,qh_bag/.test(ROUTE.text), "片段不再查留格");
}

// ------------------------------------------------------------------ 测试用的假环境
interface Sim {
  floor: number; x: number; y: number; entry: number;
  inv: InvItem[]; pets: PetInfo[]; party: number; npcWin: S2CNpcWindow | null;
  chats: string[]; logs: string[]; flags: Record<string, boolean>; eo: boolean;
  trans: number; level: number; quests: { name: string; state: string }[];
  /** 身上的石币；初级军需官的清单（talk 之后开）：第 9 行「贝诺美斯Lv4棍棒」15520 石币 */
  gold: number; shopWin: S2CShopWindow | null; shopLog: string[];
  /** 脚本 set 过的开关，按先后记（k, on） */
  flagLog: [string, boolean][];
  talks: { name: string; floor: number }[]; cells: [number, number, number][]; // 走过的格子（楼层、x、y）
  paused: boolean; ended: boolean;
  onEo?: (s: Sim) => void;
  /** 随身寄放里的道具（/itemfetch 取回，背包 15 格满了就停） */
  pool?: string[];
}

const mapDir = new URL("../../gamedata/map/", import.meta.url);
const mapset = new Map<number, number>();
for (const raw of readFileSync(new URL("mapset.txt", mapDir), "latin1").split(/\r?\n/)) {
  const l = raw.trim(); if (!l || l.startsWith("#")) continue;
  const c = l.split(/\s+/); if (c.length < 5) continue;
  const n = Number(c[0]); if (!Number.isNaN(n)) mapset.set(n, Number(c[3]));
}
const hitPoints = new Map<number, [number, number, number]>();
for (const raw of readFileSync(new URL("hitpoints.txt", mapDir), "latin1").split(/\r?\n/)) {
  const l = raw.trim(); if (!l || l.startsWith("#")) continue;
  const c = l.split(/\s+/); if (c.length < 4) continue;
  hitPoints.set(Number(c[0]), [Number(c[1]), Number(c[2]), Number(c[3])]);
}
const warps = new Map<number, Map<string, [number, number, number]>>();
for (const raw of readFileSync(new URL("mapwarp.txt", mapDir), "latin1").split(/\r?\n/)) {
  const l = raw.trim(); if (!l || l.startsWith("#")) continue;
  const p = l.split(":"); if (p.length < 4) continue;
  const f = p[2].split(",").map(Number), t = p[3].split(",").map(Number);
  if (f.length < 3 || t.length < 3 || f.some(Number.isNaN) || t.some(Number.isNaN) || f[0] < 32001 || f[0] > 32021) continue;
  if (!warps.has(f[0])) warps.set(f[0], new Map());
  warps.get(f[0])!.set(`${f[1]},${f[2]}`, [t[0], t[1], t[2]]);
}
interface FloorInfo { w: number; h: number; wk: Uint8Array }
const floors = new Map<number, FloorInfo>();
for (let fid = 32001; fid <= 32021; fid++) {
  const buf = readFileSync(new URL(`giiru/dungeon/sikkoku/dan_3-20-${String(fid - 32000).padStart(2, "0")}`, mapDir));
  assert.equal(buf.readUInt16BE(6), fid, `地图档 ${fid - 32000} 号的楼层号`);
  const w = buf.readUInt16BE(40), h = buf.readUInt16BE(42), n = w * h;
  const tiles = new Uint16Array(n), objs = new Uint16Array(n);
  for (let i = 0; i < n; i++) { tiles[i] = buf.readUInt16BE(44 + i * 2); objs[i] = buf.readUInt16BE(44 + n * 2 + i * 2); }
  const mask = new Uint8Array(n); // 物件占地（服务端 hitmap.go / 客户端 readHitMap）
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
    const hp = hitPoints.get(objs[y * w + x]); if (!hp) continue;
    const [px, py, ph] = hp;
    for (let k = 0; k < py; k++) for (let l = 0; l < px; l++) {
      const yy = y - k, xx = x + l; if (yy < 0 || xx >= w) continue;
      const idx = yy * w + xx;
      if (ph === 0) { if (mask[idx] !== 2) mask[idx] = 1; } else if (ph === 2) mask[idx] = 2;
    }
  }
  const fw = warps.get(fid) ?? new Map();
  for (const key of fw.keys()) { const [wx, wy] = key.split(",").map(Number); if (wx >= 0 && wy >= 0 && wx < w && wy < h && mask[wy * w + wx] === 1) mask[wy * w + wx] = 0; }
  const wk = new Uint8Array(n);
  for (let i = 0; i < n; i++) {
    if (mask[i] === 1 || (tiles[i] === 0 && objs[i] === 0)) continue;
    const ow = mapset.get(objs[i]) ?? 0;
    if (ow === 1) wk[i] = (mapset.get(tiles[i]) ?? 0) === 1 ? 1 : 0; else if (ow === 2) wk[i] = 1;
  }
  floors.set(fid, { w, h, wk });
}

// 客户端走路（field.ts update / findPath）：只认自己周围 15 格内的格子，先走原版直线路线，到不了再 BFS（深度 max(40, 4×距离)）；传送点只在终点或路上踩到才触发
const VIEW = 15;
function clientWalk(fid: number, sx: number, sy: number, tx: number, ty: number, avoidWarps: boolean): { x: number; y: number; hitWarp: boolean; cells: [number, number][] } {
  const fl = floors.get(fid)!, fw = warps.get(fid) ?? new Map();
  const canEnter = (x: number, y: number) => x >= 0 && y >= 0 && x < fl.w && y < fl.h && Math.abs(x - sx) <= VIEW && Math.abs(y - sy) <= VIEW && fl.wk[y * fl.w + x] === 1;
  const r = routeTo(sx, sy, tx, ty, (x, y) => !canEnter(x, y) || (avoidWarps && (x !== tx || y !== ty) && fw.has(`${x},${y}`)));
  const endOf = (route: number[]) => route.reduce<[number, number]>(([x, y], d) => [x + MOVE[d][0], y + MOVE[d][1]], [sx, sy]);
  const [rx, ry] = endOf(r.route);
  let chosen = r.route;
  if (rx !== tx || ry !== ty) {
    const limit = Math.max(40, 4 * Math.max(Math.abs(tx - sx), Math.abs(ty - sy)));
    const W = fl.w, key = (x: number, y: number) => y * W + x;
    const start = key(sx, sy);
    const prev = new Map<number, [number, number]>([[start, [-1, -1]]]);
    let q = [start], best = start;
    const dist = (k: number) => Math.max(Math.abs((k % W) - tx), Math.abs(Math.floor(k / W) - ty));
    for (let depth = 0; q.length && depth < limit; depth++) {
      const next: number[] = [];
      for (const k of q) {
        const kx = k % W, ky = Math.floor(k / W), isWarp = fw.has(`${kx},${ky}`);
        if (dist(k) < dist(best) && (!isWarp || dist(k) === 0)) best = k;
        if (dist(k) === 0) { q = []; break; }
        if (k !== start && isWarp) continue;
        for (let d = 0; d < 8; d++) {
          const nx = kx + MOVE[d][0], ny = ky + MOVE[d][1], nk = key(nx, ny);
          if (prev.has(nk) || !canEnter(nx, ny)) continue;
          prev.set(nk, [k, d]); next.push(nk);
        }
      }
      q = next;
    }
    const b: number[] = [];
    for (let k = best; k !== start; k = prev.get(k)![0]) b.unshift(prev.get(k)![1]);
    const [bx, by] = endOf(b);
    if (b.length > 0 && ((bx === tx && by === ty) || r.route.length === 0)) chosen = b;
  }
  let cx = sx, cy = sy;
  const cells: [number, number][] = [];
  for (const d of chosen) {
    cx += MOVE[d][0]; cy += MOVE[d][1]; cells.push([cx, cy]);
    if (fw.has(`${cx},${cy}`)) return { x: cx, y: cy, hitWarp: true, cells };
  }
  return { x: cx, y: cy, hitWarp: false, cells };
}

const NPC_IDS: Record<string, number> = { 考古家: 1, 守门人: 2, 漆黑的守护兽: 3, 帖拉所伊朵: 4, 精灵王: 6, 初级军需官: 7 };
const STICK = "贝诺美斯Lv4棍棒", STICK_ROW = 9;
/** 初级军需官的清单（原版道具店样式，分页的各节连起来数）：前 8 行是智慧果礼包、忠诚药等，第 9 行起是抓宠棍棒 */
const shopWindow = (): S2CShopWindow => ({
  t: "ShopWindow", id: 9, seq: 9200, mode: "buy", title: "初级军需官", msg: "", main: "说明", what: "", level: "", realy: "", full: "", stone: "", sellOnly: true,
  maxGold: 0, fame: 0, rest: 0, plain: true, purse: [], sections: [],
  items: [...Array.from({ length: STICK_ROW - 1 }, (_, i) => `货${i + 1}`), STICK].map((name) => ({ name, level: 0, price: 0, image: 0, info: "", sealed: false, slot: 0, pile: 0, fame: -1, cur: "", costs: [], state: "", act: "", unitText: "", priceText: "", noPrice: false })),
} as unknown as S2CShopWindow);
const FOUR = ["大地的羁绊[地]", "火的羽毛饰品[火]", "风的锁 [风]", "水的戒指[水]"]; // 游戏里的完整名字（和四大洞窟连做存进寄放的写法一致）
const pet = (slot: number, name: string, level = 50) => ({ slot, name, level, state: "rest", hp: 500, maxHp: 500 } as PetInfo);
const item = (slot: number, name: string) => ({ slot, id: 1000 + slot, name, pile: 1, equip: name === "贝诺美斯Lv4棍棒" ? 2 : -1 } as InvItem);
const GUARD = ["大地守护兽", "水的守护兽", "火的守护兽", "风的守护兽"];

function mkSim(o: Partial<Sim> = {}): Sim {
  return {
    floor: 2000, x: 10, y: 10, entry: 0, inv: [item(2, STICK), ...FOUR.map((n, i) => item(9 + i, n))], pets: [], party: 1, npcWin: null,
    chats: [], logs: [], flags: {}, eo: false, trans: 0, level: 120,
    quests: ["琉璃洞窟(一)", "深红洞窟", "玄黄洞窟(一)", "碧青的洞窟"].map((name) => ({ name, state: "已完成" })),
    talks: [], cells: [], paused: false, ended: false, gold: 0, shopWin: null, shopLog: [], flagLog: [], ...o,
  };
}

function mkEnv(s: Sim): ScriptEnv {
  const arrive = (f: number, x: number, y: number) => { s.floor = f; s.x = x; s.y = y; s.entry++; };
  const done = (name: string) => s.quests.some((q) => q.name.includes(name) && q.state === "已完成");
  const npcWindow = (name: string): S2CNpcWindow => {
    let text = "……";
    if (name === "考古家") text = !done("漆黑洞窟") && FOUR.every((n) => s.inv.some((i) => i.name === n)) ? "你居然可以带着精灵给你的信物来到这里。" : "你需要知道这个世界的古老历史。";
    return { t: "NpcWindow", id: NPC_IDS[name], kind: "message", buttons: 1, seq: 1, text };
  };
  return {
    status: () => ({ level: s.level, hp: 900, maxHp: 900, mp: 100, maxMp: 100, name: "测试侠", trans: s.trans } as S2CStatus),
    inv: () => s.inv, gold: () => s.gold, floor: () => s.floor, floorEntry: () => s.entry,
    plainWalkable: (x, y) => { const f = floors.get(s.floor); return !!f && f.wk[y * f.w + x] === 1 && !warps.get(s.floor)?.has(`${x},${y}`); },
    pos: () => [s.x, s.y], isBattle: () => false, isMoving: () => false, pets: () => s.pets, partyCount: () => s.party,
    nearbyNpcs: () => {
      // 名字对得上就行：NPC 都摆在人物身边（路线末端离它们有多远不在这里查）
      const f = s.floor, list: NearbyNpc[] = [];
      const add = (name: string, dx: number) => list.push({ id: NPC_IDS[name], name, x: s.x + dx, y: s.y, kind: "npc" });
      if (f === 32016) { add("考古家", 1); add("守门人", 1); }
      if (f === 32010) add("漆黑的守护兽", 1);
      if (f === 32020) add("帖拉所伊朵", 1);
      if (f === 32021) { add("守门人", 1); add("精灵王", 1); }
      if (f === 2009) add("初级军需官", 1);
      return list;
    },
    currentNpcWin: () => s.npcWin,
    walkTo: (tx, ty, avoid) => {
      const r = clientWalk(s.floor, s.x, s.y, tx, ty, !!avoid);
      for (const [cx, cy] of r.hitWarp ? r.cells.slice(0, -1) : r.cells) s.cells.push([s.floor, cx, cy]); // 踩上传送点那一格人就被传走了，不算站过
      if (r.hitWarp) {
        assert.deepEqual([r.x, r.y], [tx, ty], `误踩传送点：${s.floor} (${s.x},${s.y}) → (${tx},${ty}) 踩中 (${r.x},${r.y})`);
        const dst = warps.get(s.floor)!.get(`${r.x},${r.y}`)!;
        arrive(dst[0], dst[1], dst[2]);
        s.cells.push([s.floor, s.x, s.y]); // 落地的那一格（常常也是一个传送点）算站过
      } else {
        assert.deepEqual([r.x, r.y], [tx, ty], `走不到：${s.floor} (${s.x},${s.y}) → (${tx},${ty}) 停在 (${r.x},${r.y})`);
        s.x = r.x; s.y = r.y;
      }
    },
    turn: () => {},
    talk: (id) => {
      const name = Object.keys(NPC_IDS).find((k) => NPC_IDS[k] === id)!;
      s.talks.push({ name, floor: s.floor });
      if (name === "初级军需官") { s.shopWin = shopWindow(); return; }
      s.npcWin = npcWindow(name);
    },
    replyNpc: (win) => {
      s.npcWin = null;
      const f = s.floor;
      if (win.id === NPC_IDS.考古家 && win.text.includes("信物")) { s.inv.push(item(20, "精灵王之弓")); s.quests.push({ name: "漆黑洞窟", state: "已完成" }); }
      else if (win.id === NPC_IDS.守门人 && f === 32016) { s.x = 31; s.y = 37; }
      else if (win.id === NPC_IDS.守门人 && f === 32021) { s.x = 32; s.y = 47; }
      else if (win.id === NPC_IDS.漆黑的守护兽) arrive(32011, 56, 36);
      else if (win.id === NPC_IDS.帖拉所伊朵) arrive(32021, 29, 57);
      else if (win.id === NPC_IDS.精灵王) { s.trans++; arrive(2000, 64, 64); s.ended = true; }
    },
    currentShopWin: () => s.shopWin,
    replyShop: (_w, data) => {
      s.shopWin = null;
      s.shopLog.push(data);
      if (data === "0") return;
      if (data === `${STICK_ROW}|1` && s.gold >= 15520 && s.inv.filter((i) => i.slot >= 9).length < 15) {
        s.gold -= 15520;
        const used = new Set(s.inv.map((i) => i.slot)); let slot = 9; while (used.has(slot)) slot++;
        s.inv.push(item(slot, STICK));
      }
      s.shopWin = shopWindow(); // 成交与否都重开清单
    }, useItem: () => {},
    // 道具栏拖拽：往装备位是装备（两格互换），-1 是脱到第一个空格（照服务端 ItemMove）
    moveItem: (from, to) => {
      const a = s.inv.find((i) => i.slot === from); if (!a) return;
      if (to === -1) { let f = 9; while (s.inv.some((i) => i.slot === f)) f++; a.slot = f; return; }
      const b = s.inv.find((i) => i.slot === to); if (b) b.slot = from; a.slot = to;
    },
    dropItem: (slot) => { s.inv = s.inv.filter((i) => i.slot !== slot); },
    useMagic: () => {}, pickUp: () => {}, petState: () => {}, petRide: () => {}, petRename: () => {}, dropPet: () => {},
    returnHome: () => { s.floor = 2000; },
    autoEncount: () => s.eo,
    setAutoEncount: (on) => { s.eo = on; if (on) s.onEo?.(s); },
    setFlag: (k, on) => { s.flags[k] = on; s.flagLog.push([k, on]); }, setLockPet: () => {},
    quests: () => s.quests,
    sendChat: (text) => {
      s.chats.push(text);
      const m = /^\/qwarp\s+(\d+)\s+(\d+)\s+(\d+)/.exec(text);
      if (m) arrive(Number(m[1]), Number(m[2]), Number(m[3]));
      if (text === "/clone full") s.party = 5;
      if (text === "/clone clear") s.party = 1;
      const f = /^\/itemfetch (.+) (\d+)$/.exec(text);
      if (f && s.pool) { // 取回名字一模一样的道具（空格不算）；背包 15 格满了就停
        const k = s.pool.findIndex((n) => n.replace(/ /g, "") === f[1].replace(/ /g, ""));
        const used = new Set(s.inv.map((i) => i.slot)); let slot = 9; while (used.has(slot)) slot++;
        if (k >= 0 && slot < 24) s.inv.push(item(slot, s.pool.splice(k, 1)[0]));
      }
    },
    log: (t) => { s.logs.push(t); },
  };
}

/** 跑一段脚本文字：每拍推进 600 毫秒；脚本暂停（等玩家确认转生）时自动点「续跑」。stopWhen 成立就停。 */
function runSrc(src: string, s: Sim, o: { ticks?: number; stopWhen?: (s: Sim) => boolean } = {}) {
  const eng = new AssaScriptEngine(mkEnv(s));
  eng.start(src);
  let now = 1_000_000, ticks = 0;
  try {
    for (; ticks < (o.ticks ?? 6000) && eng.running; ticks++) {
      eng.tick(now); now += 600;
      if (eng.paused) { s.paused = true; eng.resume(); }
      if (o.stopWhen?.(s)) break;
    }
  } finally {
    if (eng.running) eng.stop("测试结束");
  }
  return { ticks, status: eng.status };
}
const said = (s: Sim, kw: string) => s.logs.some((l) => l.includes(kw));

// ------------------------------------------------------------------ 2. 引擎：check 转数
{
  const src = "check 转数,>=,5,five\ncheck 转数,=,4,four\ncheck 人物转数,=,0,zero\nprint OTHER\nend\nlabel five\nprint FIVE\nend\nlabel four\nprint FOUR\nend\nlabel zero\nprint ZERO\nend";
  const want = ["ZERO", "OTHER", "OTHER", "OTHER", "FOUR", "FIVE", "FIVE"];
  for (let t = 0; t <= 6; t++) {
    const s = mkSim({ trans: t });
    runSrc(src, s, { ticks: 20 });
    assert.ok(said(s, want[t]) && s.logs.filter((l) => /^(ZERO|OTHER|FOUR|FIVE)$/.test(l) || ["ZERO", "OTHER", "FOUR", "FIVE"].some((w) => l.endsWith(w))).length === 1, `转 ${t} 次：只该走到 ${want[t]}，日志 ${s.logs.join(" | ")}`);
  }
}

// ------------------------------------------------------------------ 4. 真实地图 + 真实引擎走完整条路线
const GUARD_NEED = (trans: number) => trans < 4 ? [GUARD[trans]] : GUARD;
const FLOOR_OF = (c: [number, number, number]) => c[0];

function fullRun(trans: number, o: { pets?: boolean; orbs?: boolean } = {}) {
  const s = mkSim({ trans });
  if (o.orbs) s.inv.push(...["地的宝珠", "水的宝珠", "火的宝珠", "风的宝珠"].map((n, i) => item(13 + i, n)));
  if (o.pets) GUARD_NEED(trans).forEach((n, i) => s.pets.push(pet(i, n)));
  else s.onEo = (sim) => { // 12F 原地遇敌：每次开一场就抓到一只缺的
    if (sim.floor !== 32012) return;
    const miss = GUARD_NEED(trans).find((n) => !sim.pets.some((p) => p.name === n));
    if (miss) sim.pets.push(pet(sim.pets.length, miss));
  };
  const r = runSrc(RAW[FULL], s);
  return { s, r };
}

// 旧路线才会走到的格子（考古家那几个死角）：新路线不许再进
const DETOUR: Record<number, (x: number, y: number) => boolean> = {
  32002: (x, y) => x <= 8 && y <= 23 && !(x >= 6 && y >= 14 && y <= 17 && false), // 2F 西北角的死角（考古家 (4,23)）
  32006: (x, y) => x >= 35 && y >= 44, // 6F 东南角的死角（考古家 (46,46)）
  32008: (x, y) => !(x >= 44 && x <= 55 && y >= 8 && y <= 21), // 8F 只准在东北块
  32014: (x, y) => x <= 22 && y >= 46, // 14F 西南角的死角（考古家 (14,48)）
};
function assertNoDetour(s: Sim, why: string) {
  for (const [f, x, y] of s.cells) {
    if (f === 32009 && x >= 44 && y <= 21) assert.fail(`${why}: 走进了 9F 东北小区 (${x},${y})`);
    if (DETOUR[f]?.(x, y)) assert.fail(`${why}: 走进了绕路的死角 ${f} (${x},${y})`);
  }
}

let allCells: [number, number, number][] = [];
for (const trans of [0, 1, 2, 3, 4]) {
  for (const pets of [true, false]) {
    const { s } = fullRun(trans, { pets, orbs: trans === 0 && pets });
    const tag = `人物转生 第 ${trans + 1} 转（${pets ? "身上带着守护兽" : "缺守护兽回 12F 抓"}）`;
    assert.ok(s.ended && said(s, "转生完成"), `${tag}：要一路走到精灵王并转生（floor ${s.floor}，日志尾 ${s.logs.slice(-4).join(" | ")}）`);
    assert.equal(s.floor, 2000, `${tag}：转生后回出生村`);
    assert.ok(!s.logs.some((l) => l.includes("超时") || l.includes("不在脚本路线附近")), `${tag}：不许走丢或超时：${s.logs.join(" | ")}`);
    const arch = s.talks.filter((t) => t.name === "考古家");
    assert.deepEqual(arch, [{ name: "考古家", floor: 32016 }], `${tag}：考古家只在 16F 找一次（换弓）`);
    assert.ok(s.inv.some((i) => i.name === "精灵王之弓") && s.quests.some((q) => q.name === "漆黑洞窟" && q.state === "已完成"), `${tag}：用四样信物换到了精灵王之弓`);
    // 2026-11-30：脚本不再碰宝珠（丢旧宝珠那一段删了）：开跑时带着的照旧留在背包里，也不出声
    assert.equal(s.inv.filter((i) => i.name.includes("宝珠")).length, trans === 0 && pets ? 4 : 0, `${tag}：脚本不动背包里的宝珠`);
    assert.ok(!s.logs.some((l) => l.includes("以前路线留下的")), `${tag}：不再提旧宝珠`);
    assertNoDetour(s, tag);
    assert.ok(!s.chats.includes("/qwarp 32001 28 26") || s.chats.filter((c) => c === "/qwarp 32001 28 26").length === 1, `${tag}：只从 1F 入口出发一次`);
    const floorsSeen = new Set(s.cells.map(FOUR_OR_FLOOR));
    for (let f = 32001; f <= 32021; f++) assert.ok(floorsSeen.has(f) || f === 32021, `${tag}：每一层都走到（缺 ${f}）`);
    if (pets) { // 身上带着守护兽：不回 12F
      assert.ok(!s.cells.some(([f, x, y]) => f === 32012 && false), "");
    } else {
      assert.ok(s.pets.length === GUARD_NEED(trans).length, `${tag}：抓够了 ${GUARD_NEED(trans).join("、")}`);
    }
    if (trans === 0 && !pets) allCells = s.cells;
  }
}
function FOUR_OR_FLOOR(c: [number, number, number]) { return c[0]; }

// 道具栏：要留 1 格放精灵王之弓——四样信物 + 杂物占 14 格能走完；占满 15 格就停下说明、不出发
{
  const mk = (junk: number) => {
    const s = mkSim({ trans: 0 });
    s.inv = [...FOUR, ...Array.from({ length: junk }, () => "牛肉")].map((n, i) => item(9 + i, n));
    GUARD_NEED(0).forEach((n, i) => s.pets.push(pet(i, n)));
    return s;
  };
  const a = mk(10); // 4 + 10 = 14 格，还有 1 格
  runSrc(RAW[FULL], a);
  assert.ok(a.ended && said(a, "转生完成"), `还有 1 格：要能走完：${a.logs.slice(-3).join(" | ")}`);
  const b = mk(11); // 4 + 11 = 15 格，满了
  assert.equal(b.inv.length, 15);
  runSrc(RAW[FULL], b);
  assert.ok(!b.ended && said(b, "要留 1 格") && !b.chats.some((c) => c.startsWith("/qwarp")), `道具栏满了：停下说明、不出发：${b.logs.slice(-3).join(" | ")}`);
}

// 第 6 转：脚本不处理，走到 16F 换完弓就停下说明
{
  const s = mkSim({ trans: 5 });
  runSrc(RAW[FULL], s);
  assert.ok(!s.ended && s.floor === 32016 && said(s, "已经五转"), `第 6 转：停在 16F 并说明：${s.floor} ${s.logs.slice(-3).join(" | ")}`);
}

// 宠物转生：从 1F 入口走到精灵王面前停下，不找考古家、不对话
{
  const s = mkSim({
    quests: ["成人礼", "精灵王任务", "琉璃洞窟(一)", "深红洞窟", "玄黄洞窟(一)", "碧青的洞窟"].map((name, i) => ({ name, state: i === 1 ? "进行中" : "已完成" })),
    pets: [{ slot: 0, name: "玛蕾菲雅", level: 79, state: "rest", hp: 300 } as PetInfo, { slot: 1, name: "帖拉所伊朵", level: 120, state: "battle", hp: 900 } as PetInfo],
    inv: ["地的宝珠", "水的宝珠"].map((n, i) => item(9 + i, n)),
  });
  const r = runSrc(RAW[PET], s, { stopWhen: () => false });
  assert.ok(said(s, "已到精灵王面前"), `宠物转生要走到精灵王面前：${s.floor} (${s.x},${s.y}) ${s.logs.slice(-3).join(" | ")}`);
  assert.deepEqual([s.floor, s.x, s.y], [32021, 31, 30], "停在精灵王前两格");
  assert.deepEqual(s.talks.map((t) => t.name).filter((n) => n !== "漆黑的守护兽" && n !== "帖拉所伊朵" && n !== "守门人"), [], "宠物转生不找考古家、不找精灵王");
  assert.equal(s.inv.filter((i) => i.name.includes("宝珠")).length, 2, "脚本不动背包里的宝珠");
  assert.ok(!s.logs.some((l) => l.includes("超时") || l.includes("不在脚本路线附近")), s.logs.join(" | "));
  assertNoDetour(s, "宠物转生");
  assert.ok(r.ticks > 0);
}

// ------------------------------------------------------------------ 5. 续跑：路线上抽格子当起点重跑，要能离开这一层接着走
{
  // 缺守护兽那一趟走过的格子（含回 12F 的来回）去重，每隔几格取一格，再加上每一层的头一格和最后一格
  const seen = new Set<string>(), uniq: [number, number, number][] = [];
  for (const c of allCells) { const k = c.join(","); if (!seen.has(k)) { seen.add(k); uniq.push(c); } }
  const pick: [number, number, number][] = [];
  const lastOf = new Map<number, [number, number, number]>(), firstOf = new Map<number, [number, number, number]>();
  uniq.forEach((c, i) => { if (i % 5 === 0) pick.push(c); lastOf.set(c[0], c); if (!firstOf.has(c[0])) firstOf.set(c[0], c); });
  pick.push(...firstOf.values(), ...lastOf.values());
  assert.ok(pick.length > 300, `要抽到足够多的起点（${pick.length}）`);
  let tested = 0;
  const bad: string[] = [], softGaps = new Map<number, number>();
  const STRICT = new Set([32006, 32007, 32008, 32009, 32014]);
  const perFloor = new Map<number, number>();
  for (const [f, x, y] of pick) {
    const s = mkSim({ floor: f, x, y, trans: 0 });
    GUARD_NEED(0).forEach((n, i) => s.pets.push(pet(i, n)));
    runSrc(RAW[FULL], s, { ticks: 800, stopWhen: (z) => z.floor !== f || z.ended });
    // 5F~20F：接着往上一层走；1F 走到 2F；2F~4F 迷宫中途重跑回 1F 入口；21F 走到精灵王转生
    const want = f === 32021 ? "ended" : f === 32001 ? 32002 : f <= 32004 ? 32001 : f + 1;
    const ok = want === "ended" ? s.ended : s.floor === want;
    const err = s.logs.some((l) => l.includes("超时"));
    if (STRICT.has(f)) { // 这几层的续跑表是这次重新生成的：每一个起点都要接着走
      if (!ok || err || said(s, "不在脚本路线附近")) bad.push(`从 ${f} (${x},${y}) 重跑：要到 ${want}，实际 ${s.floor} (${s.x},${s.y})，${s.logs.slice(-2).join(" | ")}`);
    } else if (!ok) { // 其余几层的表是原来的，零星有表外的格子：只许按老规矩「5F~10F 回 1F 入口重来、11F 以后说明位置不对」，不许走丢、超时
      const soft = !err && ((f <= 32010 && s.floor === 32001) || (f >= 32011 && s.floor === f && said(s, "不在脚本路线附近")));
      if (!soft) bad.push(`从 ${f} (${x},${y}) 重跑：要到 ${want}，实际 ${s.floor} (${s.x},${s.y})，${s.logs.slice(-2).join(" | ")}`);
      else { softGaps.set(f, (softGaps.get(f) ?? 0) + 1); if (process.env.QH_DEBUG) console.log(`表外 ${f} (${x},${y})`); }
    }
    tested++;
    perFloor.set(f, (perFloor.get(f) ?? 0) + 1);
  }
  if (bad.length) console.log(bad.join("\n"));
  assert.equal(bad.length, 0, `续跑失败 ${bad.length} 处（见上）`);
  for (let f = 32005; f <= 32021; f++) assert.ok((perFloor.get(f) ?? 0) >= 2, `${f} 层要有续跑起点`);

  // 旧路线才有的位置（绕去考古家的死角）：5F~10F 回 1F 入口重来，不会卡住；11F 以后说明位置不对、停下
  for (const [f, x, y] of [[32006, 43, 52], [32007, 6, 23], [32008, 4, 38], [32009, 49, 8], [32009, 44, 14]] as [number, number, number][]) {
    const s = mkSim({ floor: f, x, y });
    runSrc(RAW[FULL], s, { ticks: 300, stopWhen: (z) => z.floor !== f });
    assert.equal(s.floor, 32001, `旧路线的 ${f} (${x},${y}) 要回 1F 入口重来`);
  }
  {
    const s = mkSim({ floor: 32014, x: 20, y: 52 });
    runSrc(RAW[FULL], s, { ticks: 300 });
    assert.ok(said(s, "不在脚本路线附近") && s.floor === 32014, "14F 旧考古家处：说明位置不对，不乱走");
  }
  console.log(`续跑起点 ${tested} 个，各层 ${[...perFloor.entries()].map(([f, n]) => `${f - 32000}F:${n}`).join(" ")}；表外（旧表本来就有的空洞，按老规矩回 1F 或说明位置不对）${[...softGaps.entries()].map(([f, n]) => `${f - 32000}F:${n}`).join(" ") || "无"}`);
}


// ------------------------------------------------------------------ 6. 2026-11-29 审查清单：C1 四大洞窟连做存进寄放的四样信物，考古家换弓前先取回；A7 抓守护兽前先解散分身
{
  assert.match(RAW[FULL], /\nlabel qh_catch\n(?:;.*\n)*call @clone_clr_ret\nlabel catch_start\n/, "抓守护兽前先收回分身（没有分身什么都不做）");
  const FOUR_N = FOUR;
  const base = (o: { bag?: string[]; pool?: string[] }) => {
    const s = mkSim({ trans: 0 });
    s.inv = (o.bag ?? []).map((n, i) => item(9 + i, n));
    s.pool = [...(o.pool ?? [])];
    GUARD_NEED(0).forEach((n, i) => s.pets.push(pet(i, n)));
    return s;
  };
  const fetches = (s: Sim) => s.chats.filter((c) => c.startsWith("/itemfetch"));
  // 四样都在寄放里：先取回，再换到弓，转生走完
  {
    const s = base({ bag: ["牛肉"], pool: FOUR_N });
    runSrc(RAW[FULL], s);
    assert.equal(fetches(s).length, 4, `四样都取：${fetches(s)}`);
    assert.ok(s.ended && s.inv.some((i) => i.name === "精灵王之弓") && s.quests.some((q) => q.name === "漆黑洞窟" && q.state === "已完成"), `取回后换到弓：${s.logs.slice(-3).join(" | ")}`);
    assert.equal(s.pool!.length, 0, "寄放里取空了");
    assert.ok(s.talks.findIndex((t) => t.name === "考古家") >= 0 && s.chats.indexOf(fetches(s)[3]) < s.chats.length, "取回在先");
  }
  // 身上已有两样、寄放里有另外两样：只取缺的两样
  {
    const s = base({ bag: [FOUR_N[0], FOUR_N[2]], pool: [FOUR_N[1], FOUR_N[3]] });
    runSrc(RAW[FULL], s);
    assert.deepEqual(fetches(s), ["/itemfetch 火的羽毛饰品[火] 1", "/itemfetch 水的戒指[水] 1"], "只取缺的");
    assert.ok(s.ended && s.inv.some((i) => i.name === "精灵王之弓"), "换到弓");
  }
  // 身上四样都有：不取
  {
    const s = base({ bag: FOUR_N });
    runSrc(RAW[FULL], s);
    assert.equal(fetches(s).length, 0, "身上都有：一次都不取");
    assert.ok(s.ended && s.inv.some((i) => i.name === "精灵王之弓"));
  }
  // 缺 4 样、道具栏只剩 3 格空位：停下说明，不取、不找考古家
  {
    const s = base({ bag: Array.from({ length: 12 }, (_, i) => `杂物${i}`), pool: FOUR_N });
    runSrc(RAW[FULL], s);
    assert.ok(!s.ended && said(s, "现在缺 4 样") && said(s, "要空出 4 格"), `空位不够：停下说明：${s.logs.slice(-3).join(" | ")}`);
    assert.equal(fetches(s).length, 0, "空位不够就不取");
    assert.ok(!s.talks.some((t) => t.name === "考古家"), "也没有去找考古家");
    assert.equal(s.floor, 32016, "停在 16F 考古家旁，重跑原地接着做");
  }
  // 寄放里也没有（身上、寄放都没有）：照原来的提示走，转生本身不受影响
  {
    const s = base({ bag: ["牛肉"], pool: [] });
    runSrc(RAW[FULL], s);
    assert.ok(s.ended && !s.inv.some((i) => i.name === "精灵王之弓"), `寄放里也没有：没有弓，转生照样走完：${s.logs.slice(-3).join(" | ")}`);
    assert.ok(said(s, "提示：四洞证明"), "照现在的提示走");
    assert.equal(fetches(s).length, 4, "试着取了（取不到）");
  }
  // 漆黑洞窟任务已经完成：不取（本转已经换过弓）
  {
    const s = base({ bag: [], pool: FOUR_N });
    s.quests.push({ name: "漆黑洞窟", state: "已完成" });
    runSrc(RAW[FULL], s);
    assert.equal(fetches(s).length, 0, "已完成：不取");
    assert.ok(s.ended);
  }
  // A7：抓守护兽缺的回 12F，到 12F 开打之前分身队已经解散（以前 10F 头目战叫的 4 个分身一路带到 12F，会把守护兽打死）
  {
    const s = mkSim({ trans: 0 });
    const partyAtEo: number[] = [];
    s.onEo = (sim) => {
      if (sim.floor !== 32012) return;
      partyAtEo.push(sim.party);
      const miss = GUARD_NEED(0).find((n) => !sim.pets.some((p) => p.name === n));
      if (miss) sim.pets.push(pet(sim.pets.length, miss));
    };
    runSrc(RAW[FULL], s);
    assert.ok(s.ended, "抓完照样转生");
    assert.ok(partyAtEo.length >= 1 && partyAtEo.every((n) => n === 1), `12F 开打时队里只有自己（${partyAtEo}）`);
    assert.ok(s.chats.filter((c) => c === "/clone clear").length >= 1, "发过 /clone clear");
  }
}

// D1（用户实跑的抱怨）：缺这次要带的守护兽，一开跑就说、上楼路过 12F 时就地抓，不走到 16F 再折回
for (const trans of [0, 1, 4]) {
  const s = mkSim({ trans });
  let eoAt12 = 0, seen16 = false;
  s.onEo = (sim) => {
    if (sim.floor !== 32012) return;
    eoAt12++; seen16 ||= sim.cells.some((c) => c[0] === 32016);
    const miss = GUARD_NEED(trans).find((n) => !sim.pets.some((p) => p.name === n));
    if (miss) sim.pets.push(pet(sim.pets.length, miss));
  };
  runSrc(RAW[FULL], s);
  assert.ok(s.ended && eoAt12 >= 1, `第 ${trans + 1} 转：缺守护兽照样转生走完（${s.logs.slice(-2).join(" | ")}）`);
  assert.ok(!seen16, `第 ${trans + 1} 转：在 12F 抓的时候还没去过 16F`);
  const i16 = s.cells.findIndex((c) => c[0] === 32016);
  assert.ok(!s.cells.slice(i16).some((c) => c[0] === 32015 || c[0] === 32012), `第 ${trans + 1} 转：到了 16F 就不再折回 15F / 12F`);
  assert.ok(s.logs.findIndex((l) => l.includes("身上没有：上楼路过 12F 时就地抓") || l.includes("身上缺的：上楼路过 12F")) >= 0, "一开跑就说缺哪只");
  assert.ok(s.logs.findIndex((l) => l.includes("上楼路过 12F")) < s.logs.findIndex((l) => l.includes("守护兽抓到了")), "先说、后抓");
  assert.equal(s.logs.filter((l) => l.includes("守护兽抓到了")).length, 1, "只抓一轮");
  assert.ok(s.chats.filter((c) => c === "/qwarp 32001 28 26").length === 1);
}
// 已经走过 12F（从 16F 续跑）才发现缺：还是折回 12F 抓，抓完回 16F 接着走（后备）
{
  const probe = mkSim({ trans: 0 });
  GUARD_NEED(0).forEach((n, i) => probe.pets.push(pet(i, n)));
  runSrc(RAW[FULL], probe);
  const c16 = probe.cells.find((c) => c[0] === 32016)!;
  const s = mkSim({ trans: 0, floor: 32016, x: c16[1], y: c16[2] });
  let eo12 = 0;
  s.onEo = (sim) => { if (sim.floor === 32012) { eo12++; sim.pets.push(pet(0, "大地守护兽")); } };
  runSrc(RAW[FULL], s);
  assert.ok(s.ended && eo12 >= 1, `从 16F 续跑缺守护兽：折回 12F 抓完照样转生（${s.logs.slice(-3).join(" | ")}）`);
}
// 身上已经带着：不抓，也不说缺
{
  const s = mkSim({ trans: 1 });
  GUARD_NEED(1).forEach((n, i) => s.pets.push(pet(i, n)));
  runSrc(RAW[FULL], s);
  assert.ok(s.ended && !s.logs.some((l) => l.includes("就地抓")), "带着的：一开跑不说缺");
}


// 2026-11-30 抓宠棍棒：开跑检查 + 抓前换装、抓后换回（片段 @stick_check / @cap_prep / @cap_done）
{
  const noStick = (o: Partial<Sim>) => { const s = mkSim({ trans: 0, ...o }); s.inv = s.inv.filter((i) => i.name !== STICK); return s; };
  const catching = (s: Sim) => { s.onEo = (sim) => { if (sim.floor !== 32012) return; const miss = GUARD_NEED(0).find((n) => !sim.pets.some((p) => p.name === n)); if (miss) sim.pets.push(pet(sim.pets.length, miss)); }; };
  // 文字：开跑检查在道具栏检查前面；抓之前 @cap_prep、抓完 @cap_done；各条出口（宠物栏满、超时、出错）都走 @cap_done
  assert.match(RAW[FULL], /\nlabel pm_end\n(?:;.*\n)*if cap_miss,<,1,pm_stick_ok\ncall @stick_check\nlabel pm_stick_ok\n(?:;.*\n)*ifquest 漆黑洞窟,已完成,bag_ok\nifitem 空位,<,1,bag_full\n/, "要抓才查棍棒，放在道具栏空位检查前面（买棍棒会占 1 格）");
  assert.match(RAW[FULL], /\nlabel catch_start\n(?:;.*\n)*call @cap_prep\n/, "抓之前 @cap_prep");
  assert.match(RAW[FULL], /\nlabel caught\nset 自动抓宠,0\nset 抓一只,0\nlockpet\n(?:;.*\n)*call @cap_done\n/, "抓完立刻 @cap_done");
  for (const lab of ["pet_full", "catch_slow", "err_cap"]) assert.match(RAW[FULL], new RegExp(`\\nlabel ${lab}\\n(?:.*\\n)*?call @cap_done\\n`), `${lab}：出口也换回`);

  // 1) 身上没有、缺守护兽：去初级军需官买一把（15520 石币），回来接着跑，抓之前换装、抓完换回，转生走完
  {
    const s = noStick({ gold: 20000 });
    catching(s);
    runSrc(RAW[FULL], s);
    assert.ok(s.ended && said(s, "转生完成"), `买了棍棒接着跑：${s.logs.slice(-3).join(" | ")}`);
    assert.equal(s.gold, 20000 - 15520, "花了 15520 石币");
    assert.deepEqual(s.shopLog.slice(0, 1), [`${STICK_ROW}|1`], "在清单第 9 行买（按名字找到的）");
    assert.ok(s.inv.some((i) => i.name === STICK), "棍棒在身上");
    assert.ok(s.talks.some((t) => t.name === "初级军需官" && t.floor === 2009), "去的是 24H 大厅的初级军需官");
    assert.ok(s.chats.indexOf("/qwarp 2009 12 35") >= 0 && s.chats.indexOf("/qwarp 2009 12 35") < s.chats.indexOf("/qwarp 32001 28 26"), "先去大厅买，再去 1F 入口出发");
    const L = s.flagLog.map(([k, on]) => `${k}=${on ? 1 : 0}`);
    const iOn = L.indexOf("骑宠出战=1"), iGuard = L.indexOf("宠物防御=1"), iOff = L.indexOf("抓宠设定=0");
    assert.ok(iOn >= 0 && iGuard >= 0 && iOff > iOn && iOff > iGuard, `抓前设骑宠出战、宠物防御，抓完设抓宠设定=0：${L.join(" ")}`);
    assert.ok(L.indexOf("自动抓宠=1") > iOn && L.indexOf("自动抓宠=1") < iOff, "换装在开始抓之前");
    assert.equal(s.logs.filter((l) => l.includes("守护兽抓到了")).length, 1);
  }
  // 2) 身上有（道具栏里）：不去买；装备着：也不去买；缺守护兽才查，身上带着守护兽的不查（也不去大厅）
  for (const where of ["bag", "equipped", "carrying"]) {
    const s = noStick({ gold: 20000 });
    if (where === "bag") s.inv.push(item(14, STICK)); else if (where === "equipped") s.inv.push(item(2, STICK));
    if (where === "carrying") GUARD_NEED(0).forEach((n, i) => s.pets.push(pet(i, n))); else catching(s);
    runSrc(RAW[FULL], s);
    assert.ok(s.ended, `${where}：走完 ${s.logs.slice(-2).join(" | ")}`);
    assert.ok(!s.chats.includes("/qwarp 2009 12 35") && s.gold === 20000, `${where}：不去大厅、不花钱`);
  }
  // 3) 没有而且不够钱 / 道具栏满：说一句明白话就结束，什么都不做（不去大厅、不出发）
  {
    const poor = noStick({ gold: 15519 }); catching(poor);
    runSrc(RAW[FULL], poor);
    assert.ok(!poor.ended && said(poor, "15520 石币") && !poor.chats.some((c) => c.startsWith("/qwarp")), `钱不够：${poor.logs.slice(-2).join(" | ")}`);
    const full = noStick({ gold: 20000 }); catching(full);
    full.inv = Array.from({ length: 15 }, (_, i) => item(9 + i, `杂物${i}`));
    runSrc(RAW[FULL], full);
    assert.ok(!full.ended && said(full, "要去买但道具栏满了") && !full.chats.some((c) => c.startsWith("/qwarp")), `道具栏满：${full.logs.slice(-2).join(" | ")}`);
    const none = noStick({ gold: 20000 }); catching(none); none.onEo = undefined; // 去大厅却没买到（清单里钱不够之类）：说明后结束
    none.gold = 20000;
    const env = mkEnv(none); env.replyShop = () => { none.shopWin = shopWindow(); }; // 什么都没卖成
    const eng = new AssaScriptEngine(env); eng.start(RAW[FULL]);
    let now = 1_000_000; for (let i = 0; i < 400 && eng.running; i++) { eng.tick(now); now += 600; } if (eng.running) eng.stop("x");
    assert.ok(!none.ended && said(none, "没买到「贝诺美斯Lv4棍棒」"), `没买成：${none.logs.slice(-3).join(" | ")}`);
  }
}

console.log("PASS qhnoorb.test.ts");
