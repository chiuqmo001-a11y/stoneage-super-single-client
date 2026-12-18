// 抓宠棍棒（2026-11-30）的共用片段与各脚本接线的检查：node client/test/capstick.test.ts
//   1. @stick_check：有（道具栏里 / 装备着）不去买；没有就去 24H 大厅初级军需官按名字买（清单第六页那一行）；等级不够 / 钱不够 / 道具栏满：说明后结束；买不到：说明后结束
//   2. 哪些脚本用、哪些不用：抓非 1 级宠的脚本（人物转生的守护兽、金飞的飞龙、讦谯龙任务的艾蜜 / 雷诛 / 讦谯龙）开跑检查 + 抓前 @cap_prep + 抓后 @cap_done；
//      只抓 1 级宠的（动物园的雷尔胖 / 波波顿）和 1.82 的恐龙（等级低装不了 35 级的棍棒，沿用原来的猛毒枪 / Lv1、Lv2 武器）不动
//   3. 金飞任务：宠物栏里没有可交的飞龙才查，查在出发之前
//   （换装、还原的引擎部分在 scripttouch.test.ts；整条人物转生路线在 qhnoorb.test.ts；讦谯龙任务整条路线在 q40b.test.ts）
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS, expandSnippets, SHARED_SNIPPETS, type ScriptEnv, type NearbyNpc } from "../src/assascript.ts";
import type { InvItem, PetInfo, S2CShopWindow, S2CStatus } from "../src/proto.gen.ts";

const STICK = "贝诺美斯Lv4棍棒";
const script = (head: string) => { const k = Object.keys(BUILTIN_SCRIPTS).find((t) => t.startsWith(head)); assert.ok(k, `找不到脚本 ${head}`); return BUILTIN_SCRIPTS[k!]; };

// ---------------------------------------------------------------- 文字：片段在、哪些脚本用到
{
  const sn = SHARED_SNIPPETS.find((s) => s.text.includes("label @stick_check\n"));
  assert.ok(sn && sn.text.includes("label @cap_prep\n") && sn.text.includes("label @cap_done\n"), "三段在同一个片段里：开跑检查、抓前、抓后");
  assert.match(sn!.text, /buy 贝诺美斯Lv4棍棒,1/, "按名字买");
  assert.match(sn!.text, /call @hall_arrive\ntalk 初级军需官/, "去 24H 大厅找初级军需官（落点只在 @hall_arrive 一处）");
  assert.match(sn!.text, /set 宠物防御,1\nset 捉宠方案,1\nset 骑宠出战,1\n/, "抓前：宠物防御、捉宠方案 1、骑宠出战");
  assert.match(sn!.text, /label @cap_done\nset 抓宠设定,0\n/, "抓后：抓宠设定,0");
  for (const [name, head] of [["人物转生（守护兽 Lv50）", "【1.82转生】漆黑洞窟全程"], ["金飞任务（飞龙 Lv80+）", "【3.0任务】金飞任务"], ["讦谯龙任务（艾蜜 / 雷诛 / 讦谯龙 Lv79）", "【4.0任务】讦谯龙任务"]] as const) {
    const t = script(head), ex = expandSnippets(t);
    assert.deepEqual(ex.missing, [], `${name}：用到的片段都在`);
    assert.match(t, /call @stick_check/, `${name}：开跑检查`);
    assert.match(t, /call @cap_prep/, `${name}：抓之前换装`);
    assert.match(t, /call @cap_done/, `${name}：抓完换回`);
    assert.ok(!/label poison\b|call poison\b/.test(t), `${name}：旧的「装猛毒精灵武器 / 去柯奥买 Lv1 斧头」那一套不再有`);
    assert.ok(!/柯奥的武器店/.test(t), `${name}：不再去柯奥村武器店`);
  }
  // 不用的：只抓 1 级的动物园、1.82 的恐龙（低等级装不了 35 级的棍棒）
  const zoo = script("【3.0任务】动物园任务连做");
  assert.ok(!/@stick_check|@cap_prep|@cap_done/.test(zoo) && !/@stick_check|@cap_prep/.test(expandSnippets(zoo).text.split("\nrunscript")[0]), "动物园连做不查棍棒");
  const zoo1 = script("【3.0任务】动物园任务 (沙利斯园长");
  assert.ok(!/@stick_check|@cap_prep|@cap_done/.test(zoo1), "动物园第一段（1 级雷尔胖、波波顿）不用棍棒");
  assert.match(zoo1, /label c_on\nset 抓非1级宠,0\n/, "动物园只抓 1 级：不开抓非 1 级宠");
  for (const head of ["【1.82红利】恐龙博士(一)(二)", "【1.82红利】卡坦双任务"]) {
    const t = script(head);
    assert.ok(!/@stick_check|@cap_prep/.test(t), `${head}：目标不是 1 级但等级低（10 级起）装不了 35 级的棍棒，沿用原来的猛毒枪 / Lv1、Lv2 武器，不查棍棒`);
    assert.match(t, /label (poison|need_poison)\n/, `${head}：原来的低等级猛毒武器那一套还在`);
  }
}

// ---------------------------------------------------------------- 引擎：@stick_check 各分支
interface W {
  floor: number; gold: number; level: number; inv: InvItem[]; chats: string[]; logs: string[]; shop: S2CShopWindow | null; shopLog: string[]; sellOk: boolean; talks: string[];
}
const item = (slot: number, name: string, equip = -1) => ({ slot, id: 100 + slot, name, pile: 1, memo: "", equip } as InvItem);
const shopWin = (): S2CShopWindow => ({
  t: "ShopWindow", id: 9, seq: 9200, mode: "buy", title: "初级军需官", msg: "", main: "", what: "", level: "", realy: "", full: "", stone: "", sellOnly: true,
  maxGold: 0, fame: 0, rest: 0, plain: true, purse: [], sections: [],
  items: ["智慧果礼包甲", "智慧果礼包乙", "忠诚之心", "叛逆之心", "精选羽毛", "钻石的原石", "经验之壶", STICK].map((name) => ({ name, level: 0, price: 0, image: 0, info: "", sealed: false, slot: 0, pile: 0, fame: -1, cur: "", costs: [], state: "", act: "", unitText: "", priceText: "", noPrice: false })),
} as unknown as S2CShopWindow);
function mk(o: Partial<W> = {}) {
  const w: W = { floor: 2000, gold: 20000, level: 80, inv: [], chats: [], logs: [], shop: null, shopLog: [], sellOk: true, talks: [], ...o };
  const env: ScriptEnv = {
    status: () => ({ level: w.level, hp: 900, maxHp: 900, mp: 100, maxMp: 100, name: "测试侠" } as S2CStatus),
    inv: () => w.inv, gold: () => w.gold, floor: () => w.floor, pos: () => [10, 10], isBattle: () => false, isMoving: () => false, pets: () => [] as PetInfo[], partyCount: () => 1,
    nearbyNpcs: () => (w.floor === 2009 ? [{ id: 7, name: "初级军需官", x: 11, y: 10, kind: "npc" } as NearbyNpc] : []),
    currentNpcWin: () => null, currentShopWin: () => w.shop,
    walkTo: () => {}, turn: () => {}, talk: (id) => { w.talks.push(String(id)); w.shop = shopWin(); },
    replyNpc: () => {},
    replyShop: (_win, data) => {
      w.shop = null; w.shopLog.push(data);
      if (data === "0") return;
      if (data === "8|1" && w.sellOk && w.gold >= 15520 && w.inv.filter((i) => i.slot >= 9).length < 15) { w.gold -= 15520; w.inv.push(item(w.inv.filter((i) => i.slot >= 9).length + 9, STICK, 2)); }
      w.shop = shopWin();
    },
    useItem: () => {}, moveItem: () => {}, dropItem: () => {}, useMagic: () => {}, pickUp: () => {}, petState: () => {}, petRide: () => {}, petRename: () => {}, dropPet: () => {}, returnHome: () => {},
    autoEncount: () => false, setAutoEncount: () => {}, setFlag: () => {}, setLockPet: () => {},
    sendChat: (t) => { w.chats.push(t); const m = /^\/qwarp\s+(\d+)/.exec(t); if (m) w.floor = Number(m[1]); },
    log: (t) => { w.logs.push(t); },
  };
  return { w, env };
}
function run(w: W, env: ScriptEnv, body: string) {
  const eng = new AssaScriptEngine(env);
  eng.start(expandSnippets(`${body}\nprint AFTER\nend\nlabel .err.\nprint ERR\nend\n`).text);
  let now = 1_000_000;
  for (let i = 0; i < 400 && eng.running; i++) { eng.tick(now); now += 600; }
  if (eng.running) eng.stop("超时");
}
const said = (w: W, kw: string) => w.logs.some((l) => l.includes(kw));
const NO_TRIP = (w: W) => !w.chats.some((c) => c.startsWith("/qwarp"));

{ // 没有：去大厅买，买好接着跑（AFTER），石币、道具栏对得上；第一件事是去大厅，不是别的
  const { w, env } = mk(); run(w, env, "call @stick_check");
  assert.equal(w.chats[0], "/qwarp 2009 12 35", "先去 24H 大厅");
  assert.deepEqual(w.shopLog.slice(0, 2), ["8|1", "0"], "按名字买到第 8 行，再 button 0 关窗");
  assert.equal(w.gold, 20000 - 15520);
  assert.ok(w.inv.some((i) => i.name === STICK) && said(w, "AFTER") && !said(w, "ERR"), "买好后回到脚本接着跑：" + w.logs.join(" | "));
  assert.ok(w.talks.length === 1, "只对话一次");
}
{ // 道具栏里有：不去；装备着：不去
  for (const eq of [false, true]) {
    const { w, env } = mk({ inv: [item(eq ? 2 : 9, STICK, 2)] }); run(w, env, "call @stick_check");
    assert.ok(NO_TRIP(w) && said(w, "AFTER") && w.gold === 20000, `${eq ? "装备着" : "道具栏里"}：不去买`);
  }
}
{ // 等级不够 / 钱不够 / 道具栏满 / 去了没买成：一句明白话说清楚，然后结束（不出发）
  const lv = mk({ level: 34 }); run(lv.w, lv.env, "call @stick_check");
  assert.ok(said(lv.w, "35 级") && !said(lv.w, "AFTER") && NO_TRIP(lv.w), "不到 35 级：说明后结束");
  const poor = mk({ gold: 15519 }); run(poor.w, poor.env, "call @stick_check");
  assert.ok(said(poor.w, "15520 石币") && !said(poor.w, "AFTER") && NO_TRIP(poor.w), "石币不够：说明后结束");
  const full = mk({ inv: Array.from({ length: 15 }, (_, i) => item(9 + i, `杂物${i}`)) }); run(full.w, full.env, "call @stick_check");
  assert.ok(said(full.w, "道具栏满了") && !said(full.w, "AFTER") && NO_TRIP(full.w), "道具栏满：说明后结束");
  const fail = mk({ sellOk: false }); run(fail.w, fail.env, "call @stick_check");
  assert.ok(said(fail.w, "没买到") && !said(fail.w, "AFTER"), "去了没买成：说明后结束");
}

// ---------------------------------------------------------------- 金飞任务：宠物栏里没有可交的飞龙才查，查在出发之前（第一件事就是去大厅）
{
  const jin = script("【3.0任务】金飞任务");
  const run1 = (o: Partial<W>, pets: Partial<PetInfo>[] = []) => {
    const { w, env } = mk(o);
    env.pets = () => pets as PetInfo[];
    env.quests = () => [];
    const eng = new AssaScriptEngine(env);
    eng.start(jin);
    let now = 1_000_000;
    for (let i = 0; i < 60 && eng.running; i++) { eng.tick(now); now += 600; }
    if (eng.running) eng.stop("测试结束");
    return w;
  };
  const a = run1({});
  const first = a.chats.find((c) => c.startsWith("/qwarp"));
  assert.equal(first, "/qwarp 2009 12 35", "没有棍棒：出发前先去大厅买（买了才去买推荐函、去波拉岛）");
  assert.ok(a.inv.some((i) => i.name === STICK), "买到了");
  const b = run1({}, [{ name: "帖拉格恩", slot: 0, state: "rest", level: 80 }]);
  assert.ok(!b.inv.some((i) => i.name === STICK) && b.gold === 20000, "宠物栏里已经有可交的飞龙：不查、不买");
  const c = run1({ gold: 100 });
  assert.ok(said(c, "15520 石币") && !c.chats.some((t) => t.startsWith("/qwarp")), "没有棍棒又买不起：说明后结束，没出发");
}

console.log("PASS capstick.test.ts (抓宠棍棒：@stick_check 各分支、哪些脚本用 / 不用、金飞任务出发前检查)");
