// 4.0 四个任务行动脚本的模拟测试：风城王子任务、贪婪的林务局长、水城顽皮公主、讦谯龙任务（q40b）。运行：node client/test/q40b.test.ts
// 做法：用一个很小的「游戏世界」（楼层 / 传送格 / NPC 对话规则 / 原地遇敌掉东西）接在脚本引擎的 ScriptEnv 上，
// NPC 的规则照 gamedata/npc/eden3/* 的原版事件档写（条件、给的东西、传到哪里），把每个任务从没接一路跑到完成；
// 再从各个中途状态重新启动（断点续跑）、头目打输重来、任务做完后再跑一次、前置没到的提示。
// 路径点只管「走到」：模拟里 walkTo 直接到位，踩到传送格才换层。真正的路径（BFS 路径点、传送格避让）靠沙盒实机验证。
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS, expandSnippets, type ScriptEnv } from "../src/assascript.ts";
import type { InvItem, PetInfo, S2CNpcWindow, S2CStatus } from "../src/proto.gen.ts";

const SCRIPT = (key: string) => {
  const t = Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith(key));
  assert.ok(t, `找不到脚本 ${key}`);
  return t!;
};

interface Pet { name: string; level: number; state: string; rideable?: boolean }
interface Npc { f: number; name: string; x: number; y: number; talk: (w: World) => void }
type Warp = { f: number; x: number; y: number; to: number; tx: number; ty: number; ok?: (w: World) => boolean };

/** 迷你游戏世界：状态 + 把它接到 ScriptEnv 上 */
class World {
  floor = 1000; x = 10; y = 10; level = 140; gold = 100000; party = 1; eo = false; battle = false;
  inv: string[] = [];
  equip: string[] = []; // 身上穿着的（格位 < 9），带猛毒精灵
  pets: Pet[] = [];
  quests: Record<string, string> = {};
  chats: string[] = []; logs: string[] = [];
  npcs: Npc[] = []; warps: Warp[] = [];
  flags: Record<string, boolean> = {};
  win: S2CNpcWindow | null = null;
  lost = 0;
  bossLose = 0; // 头目战还要输几次
  farm: (w: World) => void = () => {};
  levelRate = 0; // 原地遇敌时出战宠每个时钟涨几级
  dropped: string[] = [];
  memo: Record<string, string> = {};
  petCalls: string[] = []; // petState 调用记录（「slot:状态」）
  rides = 0;
  kick = 0; // 头目战还要输几次且输了被送回记录点（楼层 1000）
  history: string[] = [];
  ticks = 0;
  has(n: string) { return this.inv.some((i) => i.includes(n)); }
  count(n: string) { return this.inv.filter((i) => i.includes(n)).length; }
  add(n: string) { this.inv.push(n); }
  del(n: string, k = 1) { for (let i = 0; i < k; i++) { const j = this.inv.findIndex((x) => x.includes(n)); if (j >= 0) this.inv.splice(j, 1); } }
  pet(n: string) { return this.pets.find((p) => p.name.includes(n)); }
  q(n: string) { return this.quests[n]; }
  go(f: number, x: number, y: number) { this.floor = f; this.x = x; this.y = y; this.history.push(`${f}`); }
  say(t: string) { this.logs.push(t); }
  env(): ScriptEnv {
    const w = this;
    return {
      status: () => ({ level: w.level, hp: 900, maxHp: 900, mp: 100, maxMp: 100, name: "测试侠" } as S2CStatus),
      inv: () => [...w.equip.map((name, i) => ({ slot: 1 + i, name, magic: "猛毒的精灵 Lv4" } as unknown as InvItem)), ...w.inv.map((name, i) => ({ slot: 9 + i, name } as InvItem))],
      gold: () => w.gold, floor: () => w.floor, pos: () => [w.x, w.y], isBattle: () => w.battle, isMoving: () => false,
      pets: () => w.pets.map((p, i) => ({ slot: i, name: p.name, level: p.level, state: p.state, hp: 100, maxHp: 100, rideable: !!p.rideable } as unknown as PetInfo)),
      partyCount: () => w.party,
      nearbyNpcs: () => w.npcs.filter((n) => n.f === w.floor).map((n, i) => ({ id: w.npcs.indexOf(n) + 1, name: n.name, x: n.x, y: n.y, kind: "npc" })),
      currentNpcWin: () => w.win, currentShopWin: () => null,
      walkTo: (x, y) => {
        w.x = x; w.y = y;
        const wp = w.warps.find((p) => p.f === w.floor && p.x === x && p.y === y);
        if (wp) { if (!wp.ok || wp.ok(w)) w.go(wp.to, wp.tx, wp.ty); else w.say(`[游戏] 进不去 ${wp.to}`); }
      },
      turn: () => {}, talk: (id) => { const n = w.npcs[id - 1]; w.win = { t: "NpcWindow", id, kind: "msg", buttons: 1, seq: id, text: n.name } as S2CNpcWindow; n.talk(w); },
      replyNpc: () => { w.win = null; }, replyShop: () => {},
      useItem: () => {}, moveItem: () => {}, dropItem: (slot) => { w.inv.splice(slot - 9, 1); }, useMagic: () => {}, pickUp: () => {},
      petState: (slot, st) => {
        w.petCalls.push(`${slot}:${st}`);
        if (st === "battle") for (const p of w.pets) if (p.state === "battle") p.state = "rest";
        if (w.pets[slot]) w.pets[slot].state = st;
      },
      petRide: () => { w.rides++; }, petRename: () => {}, dropPet: () => {}, returnHome: () => {},
      autoEncount: () => w.eo, setAutoEncount: (on) => { w.eo = on; },
      setFlag: (k, on) => { w.flags[k] = on; }, setLockPet: () => {},
      getFlag: (k) => w.flags[k] ?? false,
      saveMemo: (k, v) => { w.memo[k] = v; }, loadMemo: (k) => w.memo[k] ?? null,
      sendChat: (t) => {
        w.chats.push(t);
        const m = /^\/qwarp\s+(\d+)\s+(\d+)\s+(\d+)/.exec(t);
        if (m) w.go(Number(m[1]), Number(m[2]), Number(m[3]));
        if (t === "/clone full") w.party = 5;
        if (t === "/clone clear") w.party = 1;
      },
      lostCount: () => w.lost,
      quests: () => Object.entries(w.quests).map(([name, state]) => ({ name, state })),
      log: (t) => { w.logs.push(t); },
    };
  }
  /** 每个时钟：原地遇敌时刷东西 / 练级 */
  tick() {
    this.ticks++;
    if (!this.eo) return;
    this.farm(this);
    if (this.levelRate && this.ticks % 5 === 0) { const p = this.pets.find((x) => x.state === "battle"); if (p && p.level < 140) p.level = Math.min(140, p.level + this.levelRate); }
  }
}

function run(w: World, key: string, maxTicks = 4000): AssaScriptEngine {
  const eng = new AssaScriptEngine(w.env());
  eng.start(BUILTIN_SCRIPTS[SCRIPT(key)]);
  let now = 1_000_000;
  for (let i = 0; i < maxTicks && eng.running; i++) {
    w.tick();
    eng.tick(now);
    if (eng.status.includes("⏸")) break;
    now += 600;
  }
  const status = eng.status;
  eng.stop();
  eng.status = status; // 停掉引擎（它开着会挂住 node 不退出），状态文字留给断言看
  return eng;
}
const done = (w: World, s: string) => w.logs.some((l) => l.includes(s));
const w0 = (f: number): World => { const w = new World(); w.floor = f; return w; };

// ---------------------------------------------------------------- 1. 风城王子任务
const WANGZI = "【4.0任务】风城王子任务";
function wangzi(): World {
  const w = w0(1000);
  w.quests = { 风城小猪任务: "已完成" };
  const inProg = (x: World) => x.q("风城王子任务") === "进行中";
  w.warps = [
    { f: 7100, x: 0, y: 14, to: 7111, tx: 38, ty: 20 }, { f: 7111, x: 28, y: 12, to: 7119, tx: 17, ty: 24 }, { f: 7300, x: 47, y: 38, to: 7304, tx: 8, ty: 19 },
  ];
  const mk = (f: number, name: string, x: number, y: number, talk: (x: World) => void) => w.npcs.push({ f, name, x, y, talk });
  mk(7400, "守卫队长", 86, 134, (x) => { if (x.party > 1) return; x.go(7401, 25, 49); });
  mk(7401, "布得耳斯", 27, 10, (x) => { if (!x.q("风城王子任务")) { x.quests.风城王子任务 = "进行中"; x.add("找王子的委托书"); } });
  mk(7200, "布列克", 76, 68, (x) => { if (inProg(x) && !x.has("布列克的信")) { x.del("找王子的委托书"); x.add("布列克的信"); } });
  mk(7119, "比吉斯", 24, 14, (x) => { if (x.has("布列克的信")) { x.del("布列克的信"); x.add("比吉斯的信"); } });
  mk(7304, "裘恩斯", 16, 14, (x) => { if (x.has("比吉斯的信")) { x.del("比吉斯的信"); x.add("裘恩斯的信"); } });
  mk(7000, "比凯", 122, 135, (x) => { if (x.party > 1) return; if (x.has("裘恩斯的信")) { x.del("裘恩斯的信"); x.go(7020, 9, 13); } });
  mk(7020, "福列克斯", 7, 2, (x) => { if (x.kick > 0) { x.kick--; x.lost++; x.go(7400, 60, 60); return; } if (x.bossLose > 0) { x.bossLose--; x.lost++; return; } x.go(7411, 24, 10); });
  mk(7411, "福列克斯", 24, 8, (x) => { if (inProg(x)) { x.quests.风城王子任务 = "已完成"; x.add("亚伊欧之铠"); } });
  return w;
}
{ // 从没接一路跑到完成
  const w = wangzi();
  run(w, WANGZI);
  assert.equal(w.q("风城王子任务"), "已完成", `王子任务没做完：${w.logs.slice(-3).join("|")}`);
  assert.ok(w.has("亚伊欧之铠") && !w.has("信"));
  assert.ok(w.chats.includes("/clone full"), "头目战前要叫分身");
  assert.ok(done(w, "风城王子任务做完了"));
}
{ // 福列克斯打输两次再赢：@boss_retry 解散分身、重来，最后做完
  const w = wangzi(); w.bossLose = 2;
  run(w, WANGZI);
  assert.equal(w.q("风城王子任务"), "已完成");
  assert.equal(w.chats.filter((c) => c === "/clone clear").length >= 2, true, "输了要解散分身队重来");
}
{ // 福列克斯打输被打回记录点：不结束，从布列克起把信重换一遍再打
  const w = wangzi(); w.kick = 1;
  run(w, WANGZI);
  assert.equal(w.q("风城王子任务"), "已完成", `被打回记录点后要接着重来：${w.logs.slice(-3).join("|")}`);
  assert.equal(w.kick, 0);
}
{ // 断点续跑：每个中途状态重跑都要接着做
  const stages: [string, (w: World) => void][] = [
    ["在王宫", (w) => { w.go(7401, 30, 30); w.quests.风城王子任务 = "进行中"; w.add("找王子的委托书"); }],
    ["拿了布列克的信", (w) => { w.go(7100, 15, 14); w.quests.风城王子任务 = "进行中"; w.add("布列克的信"); }],
    ["拿了比吉斯的信", (w) => { w.go(7300, 39, 48); w.quests.风城王子任务 = "进行中"; w.add("比吉斯的信"); }],
    ["拿了裘恩斯的信", (w) => { w.go(7000, 100, 100); w.quests.风城王子任务 = "进行中"; w.add("裘恩斯的信"); }],
    ["在王子的房间", (w) => { w.go(7020, 9, 13); w.quests.风城王子任务 = "进行中"; }],
    ["打赢了在有王子的王宫", (w) => { w.go(7411, 24, 10); w.quests.风城王子任务 = "进行中"; }],
    ["打赢后先离开了王宫（没有信，从布列克重来）", (w) => { w.go(7400, 60, 60); w.quests.风城王子任务 = "进行中"; }],
  ];
  for (const [nm, setup] of stages) {
    const w = wangzi(); setup(w);
    run(w, WANGZI);
    assert.equal(w.q("风城王子任务"), "已完成", `续跑「${nm}」没做完：${w.logs.slice(-3).join("|")}`);
  }
}
{ // 做完后再跑 / 等级不够 / 前置没做 / 带着分身进门被拒（先收分身）
  const w = wangzi(); w.quests.风城王子任务 = "已完成"; w.add("亚伊欧之铠");
  run(w, WANGZI);
  assert.ok(done(w, "风城王子任务做完了") && w.count("亚伊欧之铠") === 1, "做完后再跑只说明，不重复领");
  const low = wangzi(); low.level = 80; run(low, WANGZI);
  assert.ok(done(low, "要 90 级以上") && !low.q("风城王子任务"));
  const pre = wangzi(); pre.quests = {}; run(pre, WANGZI);
  assert.ok(done(pre, "要先做完金飞、火城黑虎和风城小猪") && !pre.q("风城王子任务"));
  const party = wangzi(); party.party = 5; run(party, WANGZI);
  assert.equal(party.q("风城王子任务"), "已完成", "带着分身开跑：进守卫队长、比凯之前要先收掉");
}

// ---------------------------------------------------------------- 2. 贪婪的林务局长
const LINWU = "【4.0任务】贪婪的林务局长";
function linwu(): World {
  const w = w0(1000);
  w.quests = { 风城小猪任务: "已完成", 风城王子任务: "已完成" };
  const inProg = (x: World) => x.q("贪婪的林务局长") === "进行中";
  // 传送格：进房间只放单人
  w.warps = [
    { f: 7200, x: 41, y: 10, to: 702, tx: 219, ty: 226 }, { f: 702, x: 389, y: 52, to: 703, tx: 9, ty: 51 },
    { f: 703, x: 334, y: 182, to: 7454, tx: 0, ty: 7, ok: (x) => x.party === 1 },
    { f: 7000, x: 27, y: 161, to: 7024, tx: 18, ty: 19, ok: (x) => x.party === 1 && x.has("伐木命令书") },
  ];
  const mk = (f: number, name: string, x: number, y: number, talk: (x: World) => void) => w.npcs.push({ f, name, x, y, talk });
  mk(2000, "弗斯温蒂", 46, 71, (x) => {
    if (!x.q("贪婪的林务局长")) { x.quests.贪婪的林务局长 = "进行中"; return; }
    if (inProg(x) && x.has("林务局长悔过书") && !x.has("风魔法戒指3")) { x.del("林务局长悔过书"); x.add("风魔法戒指3"); x.quests.贪婪的林务局长 = "已完成"; }
  });
  mk(7454, "布鲁斯壮", 10, 8, (x) => { if (x.kick > 0) { x.kick--; x.lost++; x.go(2000, 60, 60); return; } if (x.bossLose > 0) { x.bossLose--; x.lost++; return; } x.go(7453, 9, 8); });
  mk(7453, "布鲁斯壮", 10, 8, (x) => { if (inProg(x) && !x.has("伐木命令书")) x.add("伐木命令书"); });
  mk(7024, "柯比罗尔", 16, 3, (x) => { if (x.kick > 0) { x.kick--; x.lost++; x.go(2000, 60, 60); return; } if (x.bossLose > 0) { x.bossLose--; x.lost++; return; } x.go(7015, 16, 4); });
  mk(7015, "柯比罗尔", 16, 3, (x) => { if (x.has("伐木命令书")) { x.del("伐木命令书"); x.add("林务局长悔过书"); } });
  return w;
}
{
  const w = linwu();
  run(w, LINWU);
  assert.equal(w.q("贪婪的林务局长"), "已完成", `林务局长没做完：${w.logs.slice(-3).join("|")}`);
  assert.ok(w.has("风魔法戒指3") && !w.has("伐木命令书") && !w.has("悔过书"));
  assert.ok(w.history.includes("702") && w.history.includes("703"), "要从尼克斯水城走过尼克斯城区到伊甸大陆南方");
}
{ // 两场头目各输一次：重来
  const w = linwu(); w.bossLose = 1;
  run(w, LINWU);
  assert.equal(w.q("贪婪的林务局长"), "已完成", `头目输了重来：${w.logs.slice(-3).join("|")}`);
  const w2 = linwu(); w2.bossLose = 3;
  run(w2, LINWU);
  assert.equal(w2.q("贪婪的林务局长"), "已完成");
}
{ // 两场头目战各输一次且被打回记录点：不结束，回去重新进门再打（命令书还在身上）
  const w = linwu(); w.kick = 2;
  run(w, LINWU);
  assert.equal(w.q("贪婪的林务局长"), "已完成", `被打回记录点后要接着重来：${w.logs.slice(-3).join("|")}`);
  assert.equal(w.kick, 0, "两场都被打回过");
}
{
  const stages: [string, (w: World) => void][] = [
    ["刚接任务在渔村", (w) => { w.go(2000, 47, 72); w.quests.贪婪的林务局长 = "进行中"; }],
    ["在尼克斯城区路上", (w) => { w.go(702, 250, 100); w.quests.贪婪的林务局长 = "进行中"; }],
    ["在工头的房间", (w) => { w.go(7454, 0, 7); w.quests.贪婪的林务局长 = "进行中"; }],
    ["打赢工头还没拿命令书", (w) => { w.go(7453, 9, 8); w.quests.贪婪的林务局长 = "进行中"; }],
    ["拿了命令书", (w) => { w.go(703, 330, 180); w.quests.贪婪的林务局长 = "进行中"; w.add("伐木命令书"); }],
    ["在林务局里", (w) => { w.go(7024, 18, 19); w.quests.贪婪的林务局长 = "进行中"; w.add("伐木命令书"); w.party = 5; }],
    ["打赢局长还没拿悔过书", (w) => { w.go(7015, 16, 4); w.quests.贪婪的林务局长 = "进行中"; w.add("伐木命令书"); w.party = 5; }],
    ["拿了悔过书（带着分身）", (w) => { w.go(7015, 16, 4); w.quests.贪婪的林务局长 = "进行中"; w.add("林务局长悔过书"); w.party = 5; }],
    ["命令书弄丢了", (w) => { w.go(1000, 10, 10); w.quests.贪婪的林务局长 = "进行中"; }],
  ];
  for (const [nm, setup] of stages) {
    const w = linwu(); setup(w);
    run(w, LINWU);
    assert.equal(w.q("贪婪的林务局长"), "已完成", `续跑「${nm}」没做完：${w.logs.slice(-3).join("|")}`);
  }
}
{ // 身上已有一枚风魔法戒指3：弗斯温蒂不再给，要提示；做完后再跑只说明；前置 / 等级
  const w = linwu(); w.quests.贪婪的林务局长 = "进行中"; w.add("林务局长悔过书"); w.add("风魔法戒指3");
  run(w, LINWU);
  assert.ok(done(w, "身上已经有一枚风魔法戒指3"), "有旧戒指时要说明原因");
  const d = linwu(); d.quests.贪婪的林务局长 = "已完成"; d.add("风魔法戒指3");
  run(d, LINWU); assert.ok(done(d, "贪婪的林务局长做完了"));
  const p = linwu(); p.quests = {}; run(p, LINWU); assert.ok(done(p, "要先做完金飞、火城黑虎、风城小猪和风城王子"));
  const l = linwu(); l.level = 60; run(l, LINWU); assert.ok(done(l, "要 90 级以上"));
}

// ---------------------------------------------------------------- 3. 水城顽皮公主
const GONGZHU = "【4.0任务】水城顽皮公主";
function gongzhu(): World {
  const w = w0(1000);
  w.quests = { 火城黑虎任务: "已完成" };
  w.pets = [{ name: "格鲁西斯", level: 140, state: "ride", rideable: true }, { name: "邦奇诺", level: 140, state: "battle" }];
  const st = { nurse: 0 };
  const inProg = (x: World) => x.q("水城顽皮公主") === "进行中";
  w.warps = [
    { f: 7200, x: 100, y: 22, to: 7215, tx: 24, ty: 49 }, { f: 7200, x: 78, y: 19, to: 7217, tx: 15, ty: 29 }, { f: 7217, x: 15, y: 13, to: 60215, tx: 29, ty: 29 },
    { f: 7350, x: 33, y: 25, to: 705, tx: 280, ty: 338 }, { f: 705, x: 82, y: 364, to: 60300, tx: 7, ty: 29 }, { f: 60300, x: 55, y: 13, to: 60301, tx: 0, ty: 4 },
    { f: 60301, x: 89, y: 19, to: 7352, tx: 71, ty: 61 }, { f: 7352, x: 86, y: 36, to: 60343, tx: 0, ty: 18, ok: (x) => x.party === 1 },
  ];
  const mk = (f: number, name: string, x: number, y: number, talk: (x: World) => void) => w.npcs.push({ f, name, x, y, talk });
  mk(7215, "娜丽斯", 45, 18, (x) => { if (!x.q("水城顽皮公主")) x.quests.水城顽皮公主 = "进行中"; });
  mk(7215, "多莉", 24, 5, (x) => {
    if (!inProg(x) || x.pet("伊蕾丝")) return;
    // 第一次说话（事件 116 进行中），再说一次才给公主
    if (st.nurse++ >= 1 && x.pets.length < 5) x.pets.push({ name: "伊蕾丝", level: 1, state: "rest" });
  });
  mk(60343, "吉德", 23, 23, (x) => { const p = x.pet("伊蕾丝"); if (inProg(x) && p && p.level >= 50 && p.state === "rest") { x.pets.splice(x.pets.indexOf(p), 1); x.quests.水城顽皮公主 = "已完成"; } });
  mk(60215, "阿葵丽雅", 13, 11, (x) => { if (x.q("水城顽皮公主") === "已完成" && !x.has("水魔法戒指3")) x.add("水魔法戒指3"); });
  w.levelRate = 1;
  return w;
}
{
  const w = gongzhu();
  const eng = run(w, GONGZHU);
  assert.equal(w.q("水城顽皮公主"), "已完成", `公主没做完：${w.logs.slice(-3).join("|")}（${eng.status}）`);
  assert.ok(w.has("水魔法戒指3") && !w.pet("伊蕾丝"));
  const zones = w.chats.filter((c) => c.startsWith("/qwarp")).map((c) => c.split(" ")[1]);
  for (const z of ["100", "11001", "10001", "10006", "31401", "300"]) assert.ok(zones.includes(z), `练级要换到 ${z} 区（照伊蕾丝的等级）`);
  assert.ok(!w.flags["丢非血肉"] && !w.flags["自动清包"], "练级时开的「丢非血肉」「自动清包」结束时要恢复");
  assert.equal(w.pet("邦奇诺")?.state, "battle", "交走伊蕾丝后，原来出战的宠物要换回来");
  assert.equal(w.pet("格鲁西斯")?.state, "ride", "骑宠不动");
  assert.equal(w.memo["m:测试侠:oldbt_gz"], "0", "换回后清掉小纸条");
  assert.equal(w.petCalls.filter((c) => c === "2:battle").length, 1, "伊蕾丝只送上战场一次，不每轮重复送");
}
{ // 练级前先收分身队；练级期间自动清包才开、练完交宠前就关；被打回记录点要回练级点接着练
  const w = gongzhu(); w.go(7215, 24, 7); w.quests.水城顽皮公主 = "进行中"; w.pets.push({ name: "伊蕾丝", level: 1, state: "rest" }); w.party = 5;
  const clean: string[] = []; const sf = w.env().setFlag; // 记下自动清包的每次开关
  const env = w.env(); env.setFlag = (k, on) => { if (k === "自动清包") clean.push(`${on ? "开" : "关"}@${w.floor}`); sf(k, on); };
  let kicked = 0;
  w.levelRate = 2; w.farm = (x) => { if (!kicked && x.pet("伊蕾丝")!.level >= 30) { kicked = 1; x.lost++; x.go(1000, 5, 5); } };
  const eng = new AssaScriptEngine(env); eng.start(BUILTIN_SCRIPTS[SCRIPT(GONGZHU)]);
  let now = 1_000_000;
  for (let i = 0; i < 4000 && eng.running; i++) { w.tick(); eng.tick(now); now += 600; }
  eng.stop();
  assert.equal(w.q("水城顽皮公主"), "已完成", `被打回记录点后要接着练：${w.logs.slice(-3).join("|")}`);
  assert.ok(kicked, "模拟了一次被打回记录点");
  const firstWarp = w.chats.findIndex((c) => c.startsWith("/qwarp 100 ")), clr = w.chats.indexOf("/clone clear");
  assert.ok(clr >= 0 && clr < firstWarp, "去练级点之前要先收分身队");
  assert.ok(done(w, "人物被送出了练级点"), "被打回记录点要说一声并回去");
  assert.equal(clean[0], "开@" + clean[0].split("@")[1], "练级开头开自动清包");
  assert.ok(clean.some((c) => c.startsWith("关@")), "练完要关掉自动清包");
  assert.ok(w.logs.some((l) => l.includes("伊蕾丝练到 50 级了")), "练到 50 级");
  assert.equal(w.pet("邦奇诺")?.state, "battle", "原出战宠换回来");
}
{ // 断点续跑
  const stages: [string, (w: World) => void][] = [
    ["刚接任务在王宫", (w) => { w.go(7215, 24, 47); w.quests.水城顽皮公主 = "进行中"; }],
    ["多莉说过一次", (w) => { w.go(7215, 24, 7); w.quests.水城顽皮公主 = "进行中"; }],
    ["公主 1 级", (w) => { w.go(7215, 24, 7); w.quests.水城顽皮公主 = "进行中"; w.pets.push({ name: "伊蕾丝", level: 1, state: "rest" }); }],
    ["公主 33 级在练级区", (w) => { w.go(10006, 25, 50); w.quests.水城顽皮公主 = "进行中"; w.pets.push({ name: "伊蕾丝", level: 33, state: "battle" }); w.pets[1].state = "rest"; }],
    ["蒙达山路上（带着分身，公主 50 级出战中）", (w) => { w.go(705, 100, 100); w.party = 5; w.quests.水城顽皮公主 = "进行中"; w.pets.push({ name: "伊蕾丝", level: 50, state: "battle" }); w.pets[1].state = "rest"; }],
    ["已交公主还没领戒指", (w) => { w.go(60343, 22, 23); w.quests.水城顽皮公主 = "已完成"; }],
  ];
  for (const [nm, setup] of stages) {
    const w = gongzhu(); setup(w);
    // 50 级的公主是上次练的还是原来就有的？不确定时脚本会停下来问：模拟「点续跑」
    const eng = new AssaScriptEngine(w.env());
    eng.start(BUILTIN_SCRIPTS[SCRIPT(GONGZHU)]);
    let now = 1_000_000;
    for (let i = 0; i < 4000 && eng.running; i++) { w.tick(); eng.tick(now); if (eng.status.includes("⏸")) eng.resume(); now += 600; }
    eng.stop();
    assert.equal(w.q("水城顽皮公主"), "已完成", `续跑「${nm}」没做完：${w.logs.slice(-3).join("|")}`);
    assert.ok(w.has("水魔法戒指3"), `续跑「${nm}」没领到戒指`);
  }
}
{ // 50 级公主不是这次练的：交之前要先停下来问；人物倒下两次要停；宠物栏满领不了；前置 / 等级
  const w = gongzhu(); w.go(705, 100, 100); w.quests.水城顽皮公主 = "进行中"; w.pets.push({ name: "伊蕾丝", level: 50, state: "rest" });
  const eng = run(w, GONGZHU);
  assert.ok(eng.status.includes("⏸") && eng.status.includes("伊蕾丝"), "原有的 50 级公主交出前要先问");
  const dead = gongzhu(); dead.go(100, 10, 10); dead.quests.水城顽皮公主 = "进行中"; dead.pets.push({ name: "伊蕾丝", level: 3, state: "rest" });
  dead.levelRate = 0; dead.farm = (x) => { x.lost = 2; };
  run(dead, GONGZHU, 400); assert.ok(done(dead, "人物已经倒下两次了"), "人物倒下两次要停");
  const full = gongzhu(); full.pets.push({ name: "a", level: 1, state: "rest" }, { name: "b", level: 1, state: "rest" }, { name: "c", level: 1, state: "rest" });
  run(full, GONGZHU); assert.ok(done(full, "宠物栏没有空位") && !full.q("水城顽皮公主"));
  const pre = gongzhu(); pre.quests = {}; run(pre, GONGZHU); assert.ok(done(pre, "要先做完金飞和火城黑虎"));
  const low = gongzhu(); low.level = 50; run(low, GONGZHU); assert.ok(done(low, "要 90 级以上"));
  const dn = gongzhu(); dn.quests.水城顽皮公主 = "已完成"; dn.add("水魔法戒指3"); run(dn, GONGZHU); assert.ok(done(dn, "水城顽皮公主做完了"));
}

// ---------------------------------------------------------------- 4. 讦谯龙任务
const GAN = "【4.0任务】讦谯龙任务";
function gan(): World {
  const w = w0(1000);
  w.level = 90; w.gold = 60000;
  w.equip = ["贝诺美斯Lv4棍棒"]; // 抓宠棍棒（2026-11-30）：开跑检查身上有没有，装备着也算
  w.pets = [{ name: "格鲁西斯", level: 85, state: "ride", rideable: true }, { name: "邦奇诺", level: 85, state: "battle" }];
  w.warps = [
    { f: 3000, x: 99, y: 62, to: 3015, tx: 0, ty: 5, ok: (x) => x.has("手电筒") || x.has("讦谯龙写的信") || !!x.pet("艾蜜") || !!x.pet("雷诛") || !!x.pet("讦谯龙") },
    { f: 3015, x: 28, y: 5, to: 3016, tx: 0, ty: 50 }, { f: 3000, x: 107, y: 110, to: 3009, tx: 10, ty: 25 }, { f: 3300, x: 48, y: 64, to: 3304, tx: 11, ty: 15 },
    { f: 10201, x: 18, y: 48, to: 10202, tx: 9, ty: 7 }, { f: 100, x: 72, y: 587, to: 2030, tx: 64, ty: 63 },
    { f: 31701, x: 11, y: 4, to: 31702, tx: 20, ty: 2 }, { f: 31702, x: 37, y: 41, to: 31703, tx: 45, ty: 41 }, { f: 31703, x: 10, y: 4, to: 31704, tx: 5, ty: 5 },
  ];
  const mk = (f: number, name: string, x: number, y: number, talk: (x: World) => void) => w.npcs.push({ f, name, x, y, talk });
  mk(3000, "霍奇斯", 94, 60, (x) => { if (!x.has("手电筒")) x.add("手电筒"); });
  // 庄董：照 npc/eden3/gan/wuwan 的顺序取第一个成立的段
  mk(3016, "庄董", 31, 49, (x) => {
    const give = (it: string) => { if (x.inv.length < 15) x.add(it); };
    const take = (p: string) => { const k = x.pets.findIndex((q) => q.name === p && q.state !== "battle" && q.state !== "ride"); if (k >= 0) { x.pets.splice(k, 1); return true; } return false; };
    if (x.has("手电筒") && !x.has("加加村旅游指南")) { x.del("手电筒"); give("加加村旅游指南"); return; }
    if (x.has("讦谯龙写的信") && x.has("借据")) { if (x.gold >= 20000) { x.gold -= 20000; x.del("讦谯龙写的信"); x.del("借据"); give("收据"); } return; }
    if (x.has("讦谯龙写的信")) return; // 借据不见了吗
    if (x.pet("雷诛") && take("雷诛")) { x.del("布伊比的牙"); give("借据"); return; }
    if (x.pet("艾蜜") && take("艾蜜")) { for (const g of ["加加村旅游指南", "乌鲁力村旅游指南", "柯奥海底隧道通行指南", "玛丽娜丝庄园旅游指南"]) x.del(g); give("布伊比的牙"); return; }
    if (x.has("借据") || x.has("加加村旅游指南")) return; // 拜托你了
    if (x.pet("讦谯龙") && take("讦谯龙")) { x.del("收据"); give("改点酒"); }
  });
  // 原地遇敌掉东西 / 抓宠：每个时钟遇一场，带对应指南 / 牙 / 借据 / 收据才出目标
  w.farm = (x) => {
    const roll = x.ticks % 3 === 0; // 偶尔逃跑
    if (!roll) return;
    const f = x.floor;
    if (f === 3009 && x.has("加加村旅游指南")) x.add("乌鲁力村旅游指南");
    else if (f === 3304 && x.has("乌鲁力村旅游指南")) x.add("柯奥海底隧道通行指南");
    else if (f === 10202 && x.has("柯奥海底隧道通行指南")) x.add("玛丽娜丝庄园旅游指南");
    else if (f === 2030 && x.has("玛丽娜丝庄园旅游指南") && x.pets.length < 5) { x.del("玛丽娜丝庄园旅游指南"); x.pets.push({ name: "艾蜜", level: 79, state: "rest" }); }
    else if (f === 31704 && x.has("布伊比的牙") && x.pets.length < 5) { x.del("布伊比的牙"); x.pets.push({ name: "雷诛", level: 79, state: "rest" }); }
    else if (f === 300 && x.has("借据")) x.add("讦谯龙写的信");
    else if (f === 300 && x.has("收据") && x.pets.length < 5) { x.del("收据"); x.pets.push({ name: "讦谯龙", level: 79, state: "rest" }); }
    if (x.count("乌鲁力村旅游指南") + x.count("柯奥海底隧道通行指南") + x.count("讦谯龙写的信") > 0 && x.ticks % 2 === 0) { // 战斗很快：同一轮多掉一份
      if (f === 3009 && x.has("加加村旅游指南")) x.add("乌鲁力村旅游指南");
      if (f === 300 && x.has("借据")) x.add("讦谯龙写的信");
    }
  };
  return w;
}
{
  const w = gan();
  const eng = run(w, GAN, 6000);
  assert.ok(w.has("改点酒") && !w.pet("艾蜜") && !w.pet("雷诛") && !w.pet("讦谯龙"), `讦谯龙任务没做完：${w.logs.slice(-3).join("|")}（${eng.status}）`);
  assert.ok(done(w, "讦谯龙任务做完了"));
  assert.equal(w.gold, 40000, "付了 2 万");
  for (const it of ["加加村旅游指南", "乌鲁力村旅游指南", "柯奥海底隧道通行指南", "玛丽娜丝庄园旅游指南", "讦谯龙写的信", "借据", "收据", "手电筒", "布伊比的牙"]) assert.ok(!w.has(it), `做完后不该留着 ${it}`);
  assert.ok(w.chats.every((c) => !c.includes("/clone full")), "刷东西 / 抓宠不叫分身");
  assert.ok(!w.flags["猛毒抓宠"] && !w.flags["自动抓宠"] && !w.flags["抓一只"] && !w.flags["抓非1级宠"], "抓宠开关结束时要恢复");
  assert.equal(w.flags["骑宠出战"], true, "抓宠之前：骑宠下骑出战（@cap_prep）");
  assert.equal(w.flags["抓宠设定"], false, "抓完：武器、出战宠、骑乘和抓宠设定换回（@cap_done）");
}
{ // 断点续跑：按身上的道具 / 宠物接着做
  const stages: [string, (w: World) => void][] = [
    ["有手电筒", (w) => { w.go(3000, 96, 99); w.add("手电筒"); }],
    ["有加加指南", (w) => { w.go(3016, 30, 49); w.add("加加村旅游指南"); }],
    ["有乌鲁力指南", (w) => { w.go(3000, 96, 99); w.add("加加村旅游指南"); w.add("乌鲁力村旅游指南"); }],
    ["有海底指南", (w) => { w.go(3304, 11, 15); w.add("加加村旅游指南"); w.add("乌鲁力村旅游指南"); w.add("柯奥海底隧道通行指南"); }],
    ["有庄园指南", (w) => { w.go(10202, 9, 7); for (const g of ["加加村旅游指南", "乌鲁力村旅游指南", "柯奥海底隧道通行指南", "玛丽娜丝庄园旅游指南"]) w.add(g); }],
    ["抓到艾蜜（宠物栏里出战中）", (w) => { w.go(2030, 64, 63); w.add("加加村旅游指南"); w.pets.push({ name: "艾蜜", level: 79, state: "battle" }); }],
    ["有牙", (w) => { w.go(31702, 20, 2); w.add("布伊比的牙"); }],
    ["抓到雷诛", (w) => { w.go(31704, 5, 5); w.pets.push({ name: "雷诛", level: 79, state: "rest" }); w.add("布伊比的牙"); }],
    ["有借据", (w) => { w.go(3016, 30, 49); w.add("借据"); }],
    ["有信和借据", (w) => { w.go(300, 154, 78); w.add("借据"); w.add("讦谯龙写的信"); w.add("讦谯龙写的信"); }],
    ["有收据（还多一封信）", (w) => { w.go(300, 154, 78); w.add("收据"); w.add("讦谯龙写的信"); }],
    ["抓到讦谯龙", (w) => { w.go(300, 154, 78); w.pets.push({ name: "讦谯龙", level: 79, state: "rest" }); w.add("收据"); }],
  ];
  for (const [nm, setup] of stages) {
    const w = gan(); setup(w);
    run(w, GAN, 6000);
    assert.ok(w.has("改点酒"), `续跑「${nm}」没做完：${w.logs.slice(-3).join("|")}`);
  }
}
{ // 异常：只有信没有借据先问；石币不够；背包 / 宠物栏满；没有猛毒精灵；等级；人物倒下两次
  const l = gan(); l.add("手电筒"); l.add("讦谯龙写的信"); l.go(3000, 96, 99);
  const eng = run(l, GAN, 300);
  assert.ok(eng.status.includes("⏸") && eng.status.includes("借据"), "只有信没借据要先问再丢");
  const g = gan(); g.gold = 1000; g.add("借据"); g.add("讦谯龙写的信"); run(g, GAN); assert.ok(done(g, "石币不够 2 万"));
  const b = gan(); b.inv = Array.from({ length: 12 }, () => "杂物"); run(b, GAN); assert.ok(done(b, "背包空位不够"));
  const p = gan(); p.add("布伊比的牙"); p.pets.push({ name: "x", level: 1, state: "rest" }, { name: "y", level: 1, state: "rest" }, { name: "z", level: 1, state: "rest" }); run(p, GAN); assert.ok(done(p, "宠物栏没有空位"));
  const m = gan(); m.equip = []; m.add("布伊比的牙"); run(m, GAN); assert.ok(done(m, "没买到「贝诺美斯Lv4棍棒」") && m.chats.includes("/qwarp 2009 12 35"), "没有抓宠棍棒：去初级军需官买（这里的假世界没有清单，所以没买到），说明后结束");
  const m2 = gan(); m2.equip = []; m2.gold = 100; m2.add("布伊比的牙"); run(m2, GAN); assert.ok(done(m2, "15520 石币") && !m2.chats.some((c) => c.startsWith("/qwarp")), "没有棍棒又买不起：说明后结束，不出发");
  const m3 = gan(); m3.equip = []; m3.gold = 0; m3.pets.push({ name: "讦谯龙", level: 79, state: "rest" }); m3.add("收据"); run(m3, GAN); assert.ok(m3.has("改点酒"), "身上已经有讦谯龙（只剩交给庄董）：不查棍棒，照样做完");
  const lv = gan(); lv.level = 60; run(lv, GAN); assert.ok(done(lv, "76 级以上"));
  const d = gan(); d.add("加加村旅游指南"); d.go(3009, 10, 25); d.farm = (x) => { x.lost = 2; };
  run(d, GAN, 400); assert.ok(done(d, "人物已经倒下两次了"));
}

console.log("PASS q40b.test.ts (风城王子 / 林务局长 / 顽皮公主 / 讦谯龙：完整流程、续跑、头目重来、异常提示)");
