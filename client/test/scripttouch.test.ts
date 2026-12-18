// 脚本改过的外挂设定一律在脚本结束后还原（用户 2026-11-29：外挂不能有暗开关）的测试。运行：node client/test/scripttouch.test.ts
// 用真的 AssaPanel（假 DOM、假的游戏端），真的脚本引擎：脚本 set 的每一项都要记下「开跑前的真实原值」，
// 跑完、手动停止、出错停下三种结束方式都改回去；玩家中途自己改过的那一项不动；抓宠三处叠在一起、捉宠方案改两次、equip 换武器都要回到原样；
// runscript 进子脚本时「战败次数」重新数。
import assert from "node:assert/strict";
import { AssaPanel } from "../src/assa.ts";
import { AssaScriptEngine, expandSnippets } from "../src/assascript.ts";
import { loadAi, saveAi, defaultAi } from "../src/ai.ts";
import { smartChoose, AiMemory, type SmartFighter } from "../src/aismart.ts";
import { readFileSync } from "node:fs";
import { BUILTIN_SCRIPTS } from "../src/assascript.ts";
import type { InvItem } from "../src/proto.gen.ts";

// ---------------------------------------------------------------- 假环境
const store = new Map<string, string>();
Object.defineProperty(globalThis, "localStorage", {
  configurable: true,
  value: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => { store.set(k, String(v)); }, removeItem: (k: string) => { store.delete(k); } },
});
/** 什么都接得住的假 DOM 元素 */
function fake(): any {
  return new Proxy(function () {}, {
    get(_t, p) { if (p === Symbol.toPrimitive) return () => ""; if (p === "length") return 0; return fake(); },
    set() { return true; },
    apply() { return fake(); },
    construct() { return fake(); },
  });
}
(globalThis as any).document = fake();
(globalThis as any).window = Object.assign(fake(), { innerWidth: 1600, innerHeight: 900, addEventListener() {} });
const timers = new Map<number, () => void>(); // 外挂每 500 毫秒的那个定时器（引擎的 120 毫秒定时器不用，测试里手动 tick）
(globalThis as any).setInterval = (fn: () => void, ms: number) => { if (ms === 500) timers.set(500, fn); return 0; };
(globalThis as any).clearInterval = () => {};

const NAME = "测试侠";
interface World { auto: boolean; quick: boolean; battle: boolean; chats: string[]; inv: InvItem[]; moves: [number, number][]; lost: number }
function mkPanel(o: Partial<World> = {}) {
  const w: World = { auto: false, quick: true, battle: false, chats: [], inv: [], moves: [], lost: 0, ...o };
  const host: any = new Proxy({
    charName: () => NAME, pos: () => [0, 0], floor: () => 2000, gold: () => 0, partyCount: () => 1, nearbyNpcs: () => [], currentNpcWin: () => null, currentShopWin: () => null,
    isMoving: () => false, isBattle: () => w.battle, inv: () => w.inv, pets: () => [], status: () => null, autoEncount: () => false,
    autoBattle: () => w.auto, setAutoBattle: (on: boolean) => { w.auto = on; }, quickBattle: () => w.quick, setQuickBattle: (on: boolean) => { w.quick = on; },
    sendChat: (t: string) => { w.chats.push(t); },
    // 道具栏：往装备位拖是装备（两格互换），拖到 -1 是脱到第一个空格（照服务端 ItemMove）
    moveItem: (from: number, to: number) => {
      w.moves.push([from, to]);
      const a = w.inv.find((i) => i.slot === from);
      if (!a) return;
      if (to === -1) { let f = 9; while (w.inv.some((i) => i.slot === f)) f++; a.slot = f; return; }
      const b = w.inv.find((i) => i.slot === to);
      if (b) b.slot = from;
      a.slot = to;
    },
  }, { get(t, p) { return (t as any)[p] ?? (() => undefined); } });
  const panel: any = new AssaPanel(host);
  return { w, panel, eng: panel.scriptEngine as AssaScriptEngine & Record<string, any> };
}
let clock = 1_000_000;
/** 跑脚本：最多 ticks 拍；碰到 pause 或结束就停 */
function runUntilIdle(eng: AssaScriptEngine, ticks = 400) {
  for (let i = 0; i < ticks && eng.running && !eng.paused; i++) { eng.tick(clock); clock += 600; }
}
const ai = () => loadAi(NAME);
const putAi = (patch: Record<string, unknown>) => saveAi(NAME, { ...ai(), ...patch } as any);
const item = (slot: number, name: string, equip = -1): InvItem => ({ slot, id: slot, name, pile: 1, memo: "", equip } as InvItem);

// ---------------------------------------------------------------- 1. 每一项都进还原名单：跑完 / 手动停止 / 出错停，都改回开跑前的值
// 开跑前的值故意和脚本要设的相反（有的同一项脚本里改两次）
const SETS = `set 自动战斗,1
set 快速战斗,0
set 自动抓宠,1
set 抓非1级宠,1
set 控血抓宠,1
set 猛毒抓宠,0
set 丢非血肉,1
set 自动吃肉,0
set 自动回村,1
set 自动加点,1
set 自动换宠,0
set 自动算档,1
set 自动清包,1
set 自动拾取,0
lockpet 大地守护兽
set 赶路逃跑,1
set 只打,灵兽
set 敌人上限,2
set 宠物残血防御,50
set 宠物血线停遇敌,60
set 宠物防御,1
set 人物防御,1
set 抓一只,1
pause 等
`;
const ENDINGS: [string, (eng: AssaScriptEngine) => void][] = [
  ["跑完", (eng) => { eng.resume(); runUntilIdle(eng); }],
  ["手动停止", (eng) => { eng.stop("已停止"); }],
  ["出错停下", (eng) => { eng.resume(); runUntilIdle(eng); }],
];
for (const [how, finish] of ENDINGS) {
  store.clear();
  const { w, panel, eng } = mkPanel({ auto: false, quick: true });
  putAi({ capture: false, captureAnyLv: false, capturePlan: 2, meat: false, captureName: "原宠", escapeAll: false, onlyFightNames: "甲", escapeEnemyCount: 0, petGuardAt: 0, captureOne: false });
  panel.postHeal = true; panel.autoReturnHeal = false; panel.autoStat = false; panel.autoRotatePet = true; panel.autoFilterPet = false; panel.autoLootFilter = false; panel.autoPickup = true;
  panel.petStopEoPct = 0;
  const before = JSON.stringify(ai());
  const beforeBot = JSON.stringify(panel.botOptsNow());
  eng.start(SETS + (how === "出错停下" ? "runscript 没有这一套脚本\n" : "end\n"));
  runUntilIdle(eng);
  assert.ok(eng.paused && eng.running, `${how}：脚本停在 pause`);
  // 脚本改过之后：面板上看得到每一项都是脚本设的值
  const mid = ai();
  assert.equal(w.auto, true); assert.equal(w.quick, false);
  assert.equal(mid.capture, true); assert.equal(mid.captureAnyLv, true); assert.equal(mid.meat, true); assert.equal(mid.captureName, "大地守护兽");
  assert.equal(mid.capturePlan, 3, "控血抓宠 1 → 猛毒抓宠 0：方案 3");
  assert.equal(panel.postHeal, false); assert.equal(panel.autoLootFilter, true); assert.equal(panel.autoRotatePet, false);
  assert.equal(mid.escapeAll, true); assert.equal(mid.onlyFightNames, "灵兽"); assert.equal(mid.escapeEnemyCount, 3); assert.equal(mid.petGuardAt, 50); assert.equal(mid.captureOne, true);
  assert.equal(panel.petStopEoPct, 60);
  finish(eng);
  assert.ok(!eng.running, `${how}：脚本已经停了`);
  // 停下之后（不用等定时器）：每一项都回到开跑前
  assert.equal(JSON.stringify(ai()), before, `${how}：战设页的设定（含捉宠方案 2、锁定宠名、自动抓宠）原样回来`);
  assert.equal(JSON.stringify(panel.botOptsNow()), beforeBot, `${how}：平时页的开关原样回来`);
  assert.equal(w.auto, false, `${how}：自动战斗回到关`);
  assert.equal(w.quick, true, `${how}：快速战斗回到开`);
}

// 玩家中途自己改过的那一项不动（现在的值已经不是脚本设的那个了）；没改过的照样还原
{
  store.clear();
  const { w, panel, eng } = mkPanel({ auto: false });
  putAi({ onlyFightNames: "甲", captureName: "" });
  panel.autoLootFilter = false;
  eng.start("set 自动战斗,1\nset 自动清包,1\nset 只打,乙\nlockpet 丙\npause 等\nend\n");
  runUntilIdle(eng);
  putAi({ onlyFightNames: "丁" }); // 玩家自己改了「只打」
  panel.autoLootFilter = false;    // 玩家自己又把自动清包关了（和原值一样，也不该被「还原」覆盖成别的）
  eng.stop("已停止");
  assert.equal(ai().onlyFightNames, "丁", "玩家改过的「只打」不被改回");
  assert.equal(ai().captureName, "", "没人动过的锁定宠名回到原样（空）");
  assert.equal(w.auto, false);
  assert.equal(panel.autoLootFilter, false);
}

// 脚本停下的瞬间就还原，不等定时器；定时器里那一步是兜底（比如脚本没走 stop 路径）
{
  store.clear();
  const { w, panel, eng } = mkPanel({ auto: false });
  eng.start("set 自动战斗,1\nset 自动清包,1\npause\nend\n");
  runUntilIdle(eng);
  assert.equal(w.auto, true);
  eng.stop("已停止");
  assert.equal(w.auto, false, "停止当下就改回");
  assert.equal(panel.autoLootFilter, false);
  assert.ok(typeof timers.get(500) === "function", "外挂的定时器还在（兜底那一步）");
}

// 重跑：第二次开跑记下的是这一次开跑前的真实原值（上一次手动停止后已经改回，不会把脚本值当成原值）
{
  store.clear();
  const { w, panel, eng } = mkPanel({ auto: false });
  panel.autoLootFilter = false;
  putAi({ capturePlan: 2, meat: false });
  for (let k = 0; k < 3; k++) {
    eng.start("call @flags_save\nset 自动战斗,1\nset 自动清包,1\nset 丢非血肉,1\nset 控血抓宠,0\nset 猛毒抓宠,1\npause\nlabel .end.\ncall @flags_restore\nend\n");
    runUntilIdle(eng);
    assert.equal(w.auto, true);
    eng.stop("已停止"); // 手动停止不跑 .end.
    assert.equal(w.auto, false, `第 ${k + 1} 次手动停止：自动战斗回到关`);
    assert.equal(panel.autoLootFilter, false, `第 ${k + 1} 次：自动清包回到关`);
    assert.equal(ai().meat, false, `第 ${k + 1} 次：肉全吃掉回到关`);
    assert.equal(ai().capturePlan, 2, `第 ${k + 1} 次：捉宠方案回到 2`);
  }
}

// ---------------------------------------------------------------- 2. A1：自动抓宠、引擎抓到第一只后关掉、抓一只关掉，三处叠在一起
const capEvent = (panel: any) => panel.onBattleTurn({ t: "BattleTurn", turn: 1, mySlot: 0, events: [{ kind: "capture", ok: true, actor: panel.mySlot }] });
for (const orig of [false, true]) {
  store.clear();
  const { panel, eng } = mkPanel();
  putAi({ capture: orig });
  eng.start("lockpet 大地守护兽\nset 自动抓宠,1\nset 抓一只,1\npause 打一场\nset 自动抓宠,0\nset 抓一只,0\nlockpet\nend\n");
  runUntilIdle(eng);
  assert.equal(ai().capture, true, "脚本要抓：自动抓宠开");
  capEvent(panel);
  assert.equal(ai().capture, false, "抓到第一只：引擎把自动抓宠关掉");
  assert.equal(ai().captureOne, true);
  eng.resume();
  runUntilIdle(eng);
  assert.ok(!eng.running, "脚本跑完");
  assert.equal(ai().capture, orig, `开跑前自动抓宠是 ${orig}：结束后还是 ${orig}，不会被改回开`);
  assert.equal(ai().captureOne, false);
  assert.equal(ai().captureName, "");
}
// 脚本里「抓一只关掉」在「自动抓宠关掉」之前：中间那一刻自动抓宠回到脚本自己要的值（开），再被脚本关掉；结束回原值
{
  store.clear();
  const { panel, eng } = mkPanel();
  putAi({ capture: false });
  eng.start("set 自动抓宠,1\nset 抓一只,1\npause\nset 抓一只,0\npause\nset 自动抓宠,0\nend\n");
  runUntilIdle(eng); capEvent(panel);
  assert.equal(ai().capture, false);
  eng.resume(); runUntilIdle(eng);
  assert.equal(ai().capture, true, "抓一只关掉：引擎这一层覆盖结束，回到脚本自己要的值");
  eng.resume(); runUntilIdle(eng);
  assert.ok(!eng.running);
  assert.equal(ai().capture, false, "结束：开跑前的值");
}
// 脚本没设过自动抓宠、只用抓一只（玩家自己开着自动抓宠）：抓到一只后关掉，抓一只关掉时回到玩家的设定
{
  store.clear();
  const { panel, eng } = mkPanel();
  putAi({ capture: true });
  eng.start("set 抓一只,1\npause\nset 抓一只,0\nend\n");
  runUntilIdle(eng); capEvent(panel);
  assert.equal(ai().capture, false);
  eng.resume(); runUntilIdle(eng);
  assert.equal(ai().capture, true);
}
// 抓到第一只之前手动停止、抓到之后手动停止：都回到原值
for (const afterCatch of [false, true]) {
  store.clear();
  const { panel, eng } = mkPanel();
  putAi({ capture: false });
  eng.start("set 自动抓宠,1\nset 抓一只,1\npause\nend\n");
  runUntilIdle(eng);
  if (afterCatch) capEvent(panel);
  eng.stop("已停止");
  assert.equal(ai().capture, false, `抓到之后=${afterCatch} 手动停止：自动抓宠回到原值`);
  assert.equal(ai().captureOne, false);
}

// ---------------------------------------------------------------- 3. B1.2：捉宠方案被脚本先后改两次，结束后回到开跑前的值
for (const plan of [1, 2, 3]) {
  for (const how of ["跑完", "手动停止"]) {
    store.clear();
    const { panel, eng } = mkPanel();
    putAi({ capturePlan: plan });
    // 讦谯龙的写法：kill_mode 设 3（控血抓宠关）、catch_on 设 1（猛毒抓宠开）、结束时 @flags_restore 照开跑时的开关再设一遍
    eng.start("call @flags_save\nset 控血抓宠,0\nset 猛毒抓宠,0\npause 打\nset 控血抓宠,1\nset 猛毒抓宠,1\npause 抓\nlabel .end.\ncall @flags_restore\nend\n");
    runUntilIdle(eng);
    assert.equal(ai().capturePlan, 3);
    eng.resume(); runUntilIdle(eng);
    assert.equal(ai().capturePlan, 1, "再改一次：方案 3 变 1（原来是 2 的，这时候已经看不出来了）");
    if (how === "跑完") { eng.resume(); runUntilIdle(eng); } else eng.stop("已停止");
    assert.ok(!eng.running);
    assert.equal(ai().capturePlan, plan, `${how}：原来是方案 ${plan}，结束后还是方案 ${plan}`);
  }
}

// ---------------------------------------------------------------- 4. equip 换武器：脚本结束后换回原来的
{
  for (const how of ["手动停止", "跑完"]) {
    store.clear();
    const { w, panel, eng } = mkPanel({ inv: [item(2, "木棒", 2), item(10, "新手猛毒枪", 2), item(11, "肉")] });
    const names = () => `${w.inv.find((i) => i.slot === 2)?.name}|${w.inv.find((i) => i.slot === 10)?.name ?? ""}`;
    eng.start("equip 新手猛毒枪\ndelay 100\npause 抓\nend\n");
    runUntilIdle(eng);
    assert.equal(w.inv.find((i) => i.slot === 2)?.name, "新手猛毒枪", "脚本换上了猛毒枪");
    if (how === "跑完") { eng.resume(); runUntilIdle(eng); } else eng.stop("已停止");
    assert.equal(w.inv.find((i) => i.slot === 2)?.name, "木棒", `${how}：木棒换回来了（${names()}）`);
    assert.ok(w.inv.some((i) => i.name === "新手猛毒枪" && i.slot >= 9), "猛毒枪回到道具栏");
  }
  // 战斗中停下：等打完再换回；玩家自己换过装备的不动
  store.clear();
  let { w, panel, eng } = mkPanel({ inv: [item(2, "木棒", 2), item(10, "新手猛毒枪", 2)] });
  eng.start("equip 新手猛毒枪\npause 抓\nend\n");
  runUntilIdle(eng);
  w.battle = true;
  eng.stop("已停止");
  assert.equal(w.inv.find((i) => i.slot === 2)?.name, "新手猛毒枪", "战斗中不换");
  w.battle = false;
  timers.get(500)!();
  assert.equal(w.inv.find((i) => i.slot === 2)?.name, "木棒", "打完下一拍换回");
  store.clear();
  ({ w, panel, eng } = mkPanel({ inv: [item(2, "木棒", 2), item(10, "新手猛毒枪", 2), item(11, "圆盾牌", 2)] }));
  eng.start("equip 新手猛毒枪\npause 抓\nend\n");
  runUntilIdle(eng);
  const mine = w.inv.find((i) => i.slot === 2)!;
  mine.name = "玩家自己换的"; // 玩家自己又换了一件
  eng.stop("已停止");
  assert.equal(w.inv.find((i) => i.slot === 2)?.name, "玩家自己换的", "装备位上已经不是脚本换上的：不动");
  // 原来这个装备位是空的：结束后脱下来放进道具栏
  store.clear();
  ({ w, panel, eng } = mkPanel({ inv: [item(10, "新手猛毒枪", 2)] }));
  eng.start("equip 新手猛毒枪\npause 抓\nend\n");
  runUntilIdle(eng);
  assert.equal(w.inv.find((i) => i.name === "新手猛毒枪")?.slot, 2);
  eng.stop("已停止");
  assert.ok((w.inv.find((i) => i.name === "新手猛毒枪")?.slot ?? 0) >= 9, "原来没装：脱回道具栏");
}

// ---------------------------------------------------------------- 5. C4：runscript 进子脚本时「战败次数」重新数
{
  let lost = 0;
  const env: any = { status: () => null, inv: () => [], gold: () => 0, floor: () => 2000, pos: () => [0, 0], isBattle: () => false, isMoving: () => false, pets: () => [], partyCount: () => 1,
    nearbyNpcs: () => [], currentNpcWin: () => null, currentShopWin: () => null, walkTo() {}, turn() {}, talk() {}, replyNpc() {}, replyShop() {}, useItem() {}, moveItem() {}, dropItem() {}, useMagic() {},
    pickUp() {}, petState() {}, petRide() {}, petRename() {}, dropPet() {}, returnHome() {}, autoEncount: () => false, setAutoEncount() {}, setFlag() {}, setLockPet() {}, sendChat() {},
    lostCount: () => lost, log() {} };
  const e = new AssaScriptEngine(env) as any;
  e.start("runscript 琉璃洞窟·大地的羁绊\nend");
  assert.equal(e.lostBase, 0, "开跑时从 0 数起");
  lost = 5; // 前面的洞窟里倒下了 5 次
  e.tick(clock); clock += 600; // 执行 runscript
  assert.equal(e.frames.length, 1, "进了子脚本");
  assert.equal(e.lostBase, 5, "进子脚本时基准重置：前面倒下的次数不算进去");
  e.stop("已停止");
}


// ---------------------------------------------------------------- 6. 人物转生抓完守护兽：自动抓宠、抓非 1 级宠、控血抓宠、猛毒抓宠立刻回到开跑前的值，下一场战斗是逃跑、不是抓
{
  const F = (slot: number, hp: number, level = 10): SmartFighter => ({ slot, name: `u${slot}`, hp, maxHp: 100, mp: 50, level, status: 0, gone: false });
  const pet = { name: "宠", atk: 50, skills: [{ slot: 0, id: 1, name: "攻击", memo: "", field: 0, target: 1, func: "PETSKILL_NormalAttack", option: "" }] };
  const decide = () => smartChoose(ai(), { me: 0, first: false, turn: 2, fighters: new Map([F(0, 100, 85), F(5, 80), { ...F(15, 100, 90), name: "大地守护兽", maxHp: 900 }].map((f) => [f.slot, f])), inv: [], myAtk: 400, pet, capturePlace: true, noEscape: false, mem: new AiMemory("test") } as any);
  // 脚本文字：抓完守护兽那一段真的写了「set 抓宠设定,0」
  const person = Object.entries(BUILTIN_SCRIPTS).find(([k]) => k.startsWith("【1.82转生】漆黑洞窟全程"))![1];
  assert.match(person, /label caught\nset 自动抓宠,0\nset 抓一只,0\nlockpet\n(?:;.*\n)*call @cap_done\n/, "caught 一段：抓完立刻把抓宠相关的设定全改回去（@cap_done 里是 set 抓宠设定,0，并等武器、出战宠、骑乘换完）");
  assert.match(expandSnippets(person).text, /label @cap_done\nset 抓宠设定,0\n/, "@cap_done 就是 set 抓宠设定,0");
  for (const orig of [{ capture: false, captureAnyLv: false, capturePlan: 1, captureName: "" }, { capture: true, captureAnyLv: false, capturePlan: 2, captureName: "原宠" }]) {
    store.clear();
    const { panel, eng } = mkPanel();
    putAi({ ...orig, escape: false, escapeAll: false, captureOne: false }); // 「打不过就逃跑」关掉：只看抓宠和赶路逃跑这两处
    // 照人物转生脚本抓守护兽那一段：开 → 抓到一只 → 关
    eng.start("set 自动战斗,1\nset 抓非1级宠,1\nset 控血抓宠,1\nset 猛毒抓宠,1\nset 快速战斗,1\nlockpet 大地守护兽\nset 自动抓宠,1\nset 抓一只,1\nset 赶路逃跑,0\npause 抓\nset 赶路逃跑,1\nset 自动抓宠,0\nset 抓一只,0\nlockpet\nset 抓宠设定,0\npause 抓完\nend\n");
    runUntilIdle(eng);
    assert.equal(ai().captureAnyLv, true); assert.equal(ai().capture, true);
    // 抓守护兽期间：Lv90 的怪是抓宠目标（不会逃跑）
    assert.notEqual(decide().kind, "escape", `抓的时候不逃：${decide().label}`);
    capEvent(panel);
    eng.resume(); runUntilIdle(eng);
    assert.ok(eng.paused, "脚本停在抓完之后");
    const a = ai();
    assert.equal(a.capture, orig.capture, "自动抓宠回到开跑前"); assert.equal(a.captureAnyLv, false, "抓非 1 级宠回到开跑前");
    assert.equal(a.capturePlan, orig.capturePlan, "捉宠方案（控血抓宠 / 猛毒抓宠）回到开跑前"); assert.equal(a.captureName, orig.captureName, "锁定宠名回到开跑前");
    assert.equal(a.captureOne, false); assert.equal(a.escapeAll, true, "赶路逃跑照常生效");
    // 下一场战斗 AI 的决定：逃跑，不是抓（开跑前自动抓宠本来是开的，也没有可抓的目标：1 级的才抓）
    const c = decide();
    assert.equal(c.kind, "escape", `抓完之后遇到 Lv90 的怪：逃跑（得到 ${c.kind} ${c.label}）`);
    eng.stop("已停止");
  }
}

// ---------------------------------------------------------------- 7. 抓宠换装（2026-11-30）：骑宠出战（下骑、骑宠改出战）、抓宠设定,0 把这一段换的武器 / 出战宠 / 骑乘 / 宠物防御 / 捉宠方案立刻换回，
//     脚本结束（跑完、手动停止）也换回；战斗中等打完；玩家自己换过的不动；没有骑宠什么都不做；引擎的 ride 在这期间不骑；落马重骑被关掉再还原
{
  const realNow = Date.now;
  Date.now = () => clock; // 外挂的「发出去后等一阵再看」用 Date.now，测试里和脚本的时钟走同一个
  type SP = { slot: number; name: string; hp: number; maxHp: number; state: string; rideable: boolean };
  const spets = (...a: [string, string, number?][]): SP[] => a.map(([name, state, hp], i) => ({ slot: i, name, hp: hp ?? 100, maxHp: 100, state, rideable: true }));
  /** 假服务端的宠物栏：照 server/internal/world/ride.go PetRide、pet.go PetState */
  function mkPetPanel(pets: SP[], inv: InvItem[] = []) {
    const w = { battle: false, pets, inv, calls: [] as string[], auto: false, quick: true };
    const dismount = () => { const r = w.pets.find((p) => p.state === "ride"); if (r) r.state = "rest"; };
    const host: any = new Proxy({
      charName: () => NAME, pos: () => [0, 0], floor: () => 2000, gold: () => 0, partyCount: () => 1, nearbyNpcs: () => [], currentNpcWin: () => null, currentShopWin: () => null,
      isMoving: () => false, isBattle: () => w.battle, inv: () => w.inv, pets: () => w.pets.map((p) => ({ ...p })), status: () => null, autoEncount: () => false,
      autoBattle: () => w.auto, setAutoBattle: (on: boolean) => { w.auto = on; }, quickBattle: () => w.quick, setQuickBattle: (on: boolean) => { w.quick = on; },
      sendChat: () => {},
      petRide: (slot: number) => {
        w.calls.push(`ride:${slot}`);
        if (slot < 0 || w.pets.some((p) => p.state === "ride")) { dismount(); return; }
        const p = w.pets[slot]; if (!p) return;
        p.state = "ride"; // 骑上去时它不再是出战的（PetRide：e.pets.Battle = -1）
      },
      petState: (slot: number, st: string) => {
        w.calls.push(`${st}:${slot}`);
        const p = w.pets[slot]; if (!p) return;
        if (p.state === "ride") { dismount(); return; } // 骑着的宠物的状态钮：先下来再说
        if (st === "battle") { if (p.hp <= 0) return; for (const o of w.pets) if (o.state === "battle") o.state = "rest"; p.state = "battle"; }
        else p.state = st;
      },
      moveItem: (from: number, to: number) => {
        const a = w.inv.find((i) => i.slot === from); if (!a) return;
        if (to === -1) { let f = 9; while (w.inv.some((i) => i.slot === f)) f++; a.slot = f; return; }
        const b = w.inv.find((i) => i.slot === to); if (b) b.slot = from; a.slot = to;
      },
    }, { get(t, p) { return (t as any)[p] ?? (() => undefined); } });
    const panel: any = new AssaPanel(host);
    return { w, panel, eng: panel.scriptEngine as AssaScriptEngine & Record<string, any> };
  }
  /** 脚本每拍之后外挂的 500 毫秒定时器也走一下（骑宠出战的下骑、叫出战、换回都在那里一步一步做） */
  const runBoth = (eng: AssaScriptEngine, ticks = 400) => { for (let i = 0; i < ticks && eng.running && !eng.paused; i++) { eng.tick(clock); clock += 600; timers.get(500)!(); } };
  const tickAll = (eng: AssaScriptEngine, n = 6) => { for (let i = 0; i < n; i++) { clock += 600; if (eng.running && !eng.paused) eng.tick(clock); timers.get(500)!(); } };
  const st = (p: SP[]) => p.map((x) => `${x.name}:${x.state}`).join(" ");
  const R = "老虎", B = "战宠", C = "备用";

  // 1) 骑宠出战：下骑 → 骑宠改出战（原来的出战宠被换下）；抓宠设定,0 → 骑宠骑回去、原来的出战宠叫回来；宠物防御也回到原样
  {
    store.clear();
    const { w, panel, eng } = mkPetPanel(spets([R, "ride"], [B, "battle"], [C, "rest"]));
    panel.autoRemount = true;
    const guardBefore = JSON.stringify(ai().petFirst);
    eng.start("set 宠物防御,1\nset 骑宠出战,1\ndelay 3000\ncheck 骑宠出战,=,1,ok\nprint 没换好\nend\nlabel ok\nprint 换好了\npause 抓\nset 抓宠设定,0\npause 抓完\nend\n");
    runBoth(eng);
    tickAll(eng, 8);
    assert.ok(eng.paused, "停在 pause");
    assert.equal(st(w.pets), `${R}:battle ${B}:rest ${C}:rest`, `骑宠下骑改出战：${st(w.pets)}（${w.calls.join(",")}）`);
    assert.equal(ai().petFirst.kind, "guard", "宠物防御开着");
    assert.equal(panel.autoRemount, false, "落马重骑被关掉（不然打完一场它又骑上去）");
    eng.resume(); runBoth(eng);
    tickAll(eng, 8);
    assert.equal(st(w.pets), `${R}:ride ${B}:battle ${C}:rest`, `抓宠设定,0：骑回去、出战宠叫回来：${st(w.pets)}（${w.calls.join(",")}）`);
    assert.equal(JSON.stringify(ai().petFirst), guardBefore, "宠物防御回到原样");
    assert.equal(panel.autoRemount, true, "落马重骑回到原样");
    assert.ok(eng.paused, "脚本还在往下跑（后面的路还要走）");
    eng.stop("已停止");
    assert.equal(st(w.pets), `${R}:ride ${B}:battle ${C}:rest`, "之后手动停止也不再动");
  }
  // 2) 手动停止（还在抓宠这一段）也换回；骑宠、出战宠都原样
  for (const how of ["手动停止", "跑完"]) {
    store.clear();
    const { w, panel, eng } = mkPetPanel(spets([R, "ride"], [B, "battle"]));
    eng.start("set 骑宠出战,1\npause 抓\nend\n");
    runBoth(eng); tickAll(eng, 8);
    assert.equal(st(w.pets), `${R}:battle ${B}:rest`);
    if (how === "跑完") { eng.resume(); runBoth(eng); } else eng.stop("已停止");
    tickAll(eng, 8);
    assert.equal(st(w.pets), `${R}:ride ${B}:battle`, `${how}：换回：${st(w.pets)}`);
  }
  // 3) 战斗中停下：等打完再换；回合之间试几次，不会重复发「骑」把人又弄下来
  {
    store.clear();
    const { w, panel, eng } = mkPetPanel(spets([R, "ride"], [B, "battle"]));
    eng.start("set 骑宠出战,1\npause 抓\nend\n");
    runBoth(eng); tickAll(eng, 8);
    w.battle = true;
    eng.stop("已停止");
    tickAll(eng, 5);
    assert.equal(st(w.pets), `${R}:battle ${B}:rest`, "战斗中不换");
    w.battle = false;
    w.calls.length = 0;
    tickAll(eng, 10);
    assert.equal(st(w.pets), `${R}:ride ${B}:battle`, `打完换回：${st(w.pets)}`);
    assert.equal(w.calls.filter((c) => c.startsWith("ride:")).length, 1, `骑只发一次（骑上去的瞬间再发就是下骑）：${w.calls.join(",")}`);
  }
  // 4) 玩家自己换过的不动：脚本换了之后玩家把备用宠骑上了 → 结束时不抢
  {
    store.clear();
    const { w, panel, eng } = mkPetPanel(spets([R, "ride"], [B, "battle"], [C, "rest"]));
    eng.start("set 骑宠出战,1\npause 抓\nend\n");
    runBoth(eng); tickAll(eng, 8);
    w.pets[2].state = "ride"; // 玩家自己骑了备用宠
    eng.stop("已停止"); tickAll(eng, 8);
    assert.equal(st(w.pets), `${R}:battle ${B}:rest ${C}:ride`, `不动：${st(w.pets)}`);
  }
  // 5) 没有骑宠的人：什么都不做（出战宠照旧）；抓宠设定,0 也不动
  {
    store.clear();
    const { w, panel, eng } = mkPetPanel(spets([R, "rest"], [B, "battle"]));
    eng.start("set 骑宠出战,1\ndelay 2000\ncheck 骑宠出战,=,1,ok\nprint BAD\nend\nlabel ok\nset 抓宠设定,0\npause\nend\n");
    runBoth(eng); tickAll(eng, 6);
    assert.equal(st(w.pets), `${R}:rest ${B}:battle`);
    assert.equal(w.calls.length, 0, `一个宠物指令都不发：${w.calls.join(",")}`);
  }
  // 6) 引擎的 ride（头目战前骑上骑宠）在换装期间不骑；换回后 ride 照常
  {
    store.clear();
    const { w, panel, eng } = mkPetPanel(spets([R, "ride"], [B, "battle"]));
    eng.start("set 骑宠出战,1\ndelay 3000\nride\npause 抓\nset 抓宠设定,0\ndelay 6000\nride\npause 后\nend\n");
    runBoth(eng); tickAll(eng, 4);
    assert.equal(st(w.pets), `${R}:battle ${B}:rest`, `ride 不抢：${st(w.pets)}`);
    eng.resume(); runBoth(eng, 40); tickAll(eng, 4);
    assert.equal(st(w.pets), `${R}:ride ${B}:battle`, `换回后：${st(w.pets)}`);
    eng.stop("已停止");
  }
  // 7) 武器：抓宠设定,0 把这一段 equip 换上的棍棒立刻换回（后面还要打头目），不用等脚本结束；宠物防御、捉宠方案也一起
  {
    store.clear();
    const stick = { slot: 10, id: 161, name: "贝诺美斯Lv4棍棒", pile: 1, memo: "", equip: 2 } as InvItem;
    const { w, panel, eng } = mkPetPanel(spets([R, "ride"], [B, "battle"]), [item(2, "屠龙刀", 2), stick]);
    putAi({ capturePlan: 3 });
    eng.start("set 宠物防御,1\nset 捉宠方案,1\nequip 贝诺美斯Lv4棍棒\ndelay 400\nset 骑宠出战,1\npause 抓\nset 抓宠设定,0\npause 抓完\nend\n");
    runBoth(eng); tickAll(eng, 8);
    assert.equal(w.inv.find((i) => i.slot === 2)?.name, "贝诺美斯Lv4棍棒", "抓宠时拿着棍棒");
    assert.equal(ai().capturePlan, 1, "捉宠方案 1");
    eng.resume(); runBoth(eng); tickAll(eng, 8);
    assert.equal(w.inv.find((i) => i.slot === 2)?.name, "屠龙刀", "抓完立刻换回原来的武器（脚本还没结束）");
    assert.ok(w.inv.some((i) => i.name === "贝诺美斯Lv4棍棒" && i.slot >= 9), "棍棒回到道具栏");
    assert.equal(ai().capturePlan, 3, "捉宠方案回到原来的");
    assert.equal(st(w.pets), `${R}:ride ${B}:battle`);
    assert.equal(panel.scriptTouched?.items.has("pets.stance") ?? false, false);
    // @cap_done 的等待：换装还没换完时 check 抓宠换装中 = 1
    assert.equal(panel.readScriptFlag("抓宠换装中"), false, "都换完了");
    eng.stop("已停止");
  }
  // 8) 共用片段整条流程：@cap_prep 等换完才往下、@cap_done 等换回才往下；身上没有棍棒时 @cap_prep 说明后结束并换回
  {
    store.clear();
    const stick = { slot: 10, id: 161, name: "贝诺美斯Lv4棍棒", pile: 1, memo: "", equip: 2 } as InvItem;
    const { w, panel, eng } = mkPetPanel(spets([R, "ride"], [B, "battle"]), [item(2, "屠龙刀", 2), stick]);
    const seen: string[] = [];
    const src = "call @cap_prep\nprint PREPPED\npause 抓\ncall @cap_done\nprint DONE\npause 后\nend\n";
    eng.start(expandSnippets(src).text);
    runBoth(eng, 80);
    assert.ok(eng.paused, "走完 @cap_prep 停在 pause：" + st(w.pets));
    assert.equal(st(w.pets), `${R}:battle ${B}:rest`, "@cap_prep 返回时已经下骑、骑宠出战");
    assert.equal(w.inv.find((i) => i.slot === 2)?.name, "贝诺美斯Lv4棍棒", "@cap_prep 返回时已经换上棍棒");
    assert.equal(ai().petFirst.kind, "guard");
    eng.resume();
    runBoth(eng, 80);
    assert.ok(eng.paused, "@cap_done 返回");
    assert.equal(st(w.pets), `${R}:ride ${B}:battle`, "@cap_done 返回时已经骑回去、出战宠回来：" + st(w.pets));
    assert.equal(w.inv.find((i) => i.slot === 2)?.name, "屠龙刀", "@cap_done 返回时武器换回");
    assert.equal(ai().capturePlan, 1, "捉宠方案回到开跑前（默认 1）");
    assert.ok(seen.length === 0);
    eng.stop("已停止");
    // 没有棍棒：@cap_prep 说明后结束，宠物也换回
    store.clear();
    const b = mkPetPanel(spets([R, "ride"], [B, "battle"]), [item(2, "屠龙刀", 2)]);
    b.eng.start(expandSnippets("call @cap_prep\nprint NEVER\nend\n").text);
    for (let i = 0; i < 80 && b.eng.running; i++) { b.eng.tick(clock); clock += 600; timers.get(500)!(); }
    tickAll(b.eng, 8);
    assert.ok(!b.eng.running, "没棍棒：结束");
    assert.equal(st(b.w.pets), `${R}:ride ${B}:battle`, "没棍棒：出战宠、骑宠都换回：" + st(b.w.pets));
  }
  Date.now = realNow;
  console.log("换装 8 组都过：骑宠出战 / 抓宠设定,0 / 手动停止 / 战斗中 / 玩家自己改过 / 没有骑宠 / ride 不抢 / 武器与捉宠方案 / 共用片段");
}

console.log("PASS scripttouch.test.ts (每一项设定都进还原名单、三种结束方式、抓宠三处叠加、捉宠方案改两次、equip 换回、runscript 重置战败次数、抓宠换装)");
