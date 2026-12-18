// 4.0 行动脚本（火神祭、火灵勇士、火城黑虎、风城小猪）的阶段判断模拟：给定任务日志 / 背包 / 宠物 / 所在楼层，开跑后第一批动作要对。
// 运行：node client/test/q40a.test.ts。引擎和结构的通用检查在 assascript.test.ts、scripts3040.test.ts，这里只看各任务「从哪一步接着做」。
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS, type ScriptEnv } from "../src/assascript.ts";
import type { InvItem, PetInfo, S2CStatus } from "../src/proto.gen.ts";

interface St {
  floor: number; x: number; y: number; level: number; inv: string[]; pets: { name: string; level: number; state?: string; rideable?: boolean }[];
  quests: { name: string; state: string }[]; chats: string[]; logs: string[]; talks: number; eo: boolean; texts: Record<string, string>; walks: string[]; party: number; flagLog: string[]; rides: number;
}
const base = (o: Partial<St> = {}): St => ({
  floor: 1006, x: 15, y: 22, level: 140, inv: [], pets: [{ name: "邦奇诺", level: 140, state: "battle" }], quests: [], chats: [], logs: [], talks: 0, eo: false, texts: {}, walks: [], party: 1, flagLog: [], rides: 0, ...o,
});
const item = (name: string, slot: number): InvItem => ({ slot, id: slot, name, image: 0, memo: "", level: 0, pile: 1, type: 0, field: 0, target: 0, usable: false, equip: 0, params: "", damage: "", magic: "", magicMemo: "", magicMp: 0, magicField: 0, magicTarget: 0, magicDead: false, magicFunc: "", magicOption: "", flags: 64, alch: "", merged: false, jigsaw: "" });

const NPCS = ["赫肯豪", "第二十队勇士", "葳娜", "萨登", "卡罗", "德夫", "拉法特", "辛克莱尔", "查拉", "沙拉曼达", "柯亚", "欧弟", "伊塔", "莱多", "比丝", "肯尔"];

function sim(title: string, st: St, ticks = 60): { st: St; text: string } {
  const full = Object.keys(BUILTIN_SCRIPTS).find((t) => t.includes(title));
  assert.ok(full, `找不到脚本 ${title}`);
  const env: ScriptEnv = {
    status: () => ({ level: st.level, hp: 900, maxHp: 900, mp: 100, maxMp: 100, name: "测试侠" } as S2CStatus),
    inv: () => st.inv.map((n, i) => item(n, 9 + i)), gold: () => 0, floor: () => st.floor, pos: () => [st.x, st.y],
    isBattle: () => false, isMoving: () => false,
    pets: () => st.pets.map((p, i) => ({ slot: i, name: p.name, freeName: "", level: p.level, state: p.state ?? "rest", hp: 500, maxHp: 500, rideable: !!p.rideable, skills: [], ext: { alloc: [], grow: [] } } as unknown as PetInfo)),
    partyCount: () => st.party,
    nearbyNpcs: () => NPCS.map((name, i) => ({ id: 100 + i, name, x: st.x + 1, y: st.y, kind: "npc" })), currentNpcWin: () => null, currentShopWin: () => null,
    walkTo: (x, y) => { st.walks.push(`${x},${y}`); st.x = x; st.y = y; }, turn() {}, talk() { st.talks++; }, replyNpc() {}, replyShop() {}, useItem() {}, moveItem() {}, dropItem() {}, useMagic() {}, pickUp() {},
    petState() {}, petRide: () => { st.rides++; }, petRename() {}, dropPet() {}, returnHome() {},
    autoEncount: () => st.eo, setAutoEncount: (on) => { st.eo = on; }, setFlag: (k, on) => { st.flagLog.push(`${k}=${on ? 1 : 0}`); }, setText: (k, v) => { st.texts[k] = v; }, setLockPet() {},
    sendChat: (t) => { st.chats.push(t); const m = /^\/qwarp (\d+) (\d+) (\d+)/.exec(t); if (m) { st.floor = Number(m[1]); st.x = Number(m[2]); st.y = Number(m[3]); } },
    quests: () => st.quests, log: (t) => st.logs.push(t),
  };
  const eng = new AssaScriptEngine(env);
  eng.start(BUILTIN_SCRIPTS[full!]);
  for (let t = 1_000_000, i = 0; i < ticks && eng.running; i++, t += 700) eng.tick(t);
  const text = st.logs.join("\n");
  eng.stop();
  return { st, text };
}
const done = (n: string) => ({ name: n, state: "已完成" });
const doing = (n: string) => ({ name: n, state: "进行中" });

// ---------------- 火神祭 ----------------
{
  const T = "火神祭任务";
  assert.match(sim(T, base({ quests: [done("火神祭任务")] })).text, /火神祭任务做完了/, "已完成就直接说做完了");
  assert.match(sim(T, base({ level: 80, quests: [done("成人礼"), done("金飞任务")] })).text, /91 级/, "等级不够要说清楚");
  assert.match(sim(T, base({ quests: [done("成人礼")] })).text, /先做完金飞任务/, "前置没做要提示");
  assert.match(sim(T, base({ quests: [done("成人礼"), done("金飞任务")], inv: new Array(12).fill("杂物") })).text, /背包空位不够/, "背包空位不够 6 格要在开头停下");
  // 没接：第一步是去火城（qwarp 7300），不是别处
  const a = sim(T, base({ quests: [done("成人礼"), done("金飞任务")] }), 3);
  assert.ok(a.st.chats.includes("/qwarp 7300 39 48"), "没接任务：先传到弗烈顿火城");
  // 进行中、没火把：去祭坛找拉法特
  const b = sim(T, base({ quests: [doing("火神祭任务")] }), 3);
  assert.ok(b.st.chats.includes("/qwarp 7302 22 22"), "没火把：先去火山祭坛领火把");
  // 进行中、有火把、缺第一种肉：去火山洞窟 1 层，打火山拉斯基并开「只打」
  const c = sim(T, base({ quests: [doing("火神祭任务")], inv: ["圣火火把"] }), 40);
  assert.ok(c.st.chats.includes("/qwarp 60338 25 25"), "有火把缺肉：传到火山洞窟 1 层");
  assert.equal(c.st.texts["只打"], "火山拉斯基", "一层只打火山拉斯基");
  assert.ok(c.st.chats.some((x) => x.startsWith("/eo stopitem 火山拉斯基的肉")), "够数停遇敌：肉到 1 个就停");
  const rd = { name: "格鲁西斯", level: 140, state: "rest", rideable: true };
  assert.ok(sim(T, base({ quests: [doing("火神祭任务")], inv: ["圣火火把"], pets: [rd] }), 40).st.rides >= 1, "准头目开刷前要骑上骑宠（@boss_solo）");
  // 前两种肉齐、在三层：不回头，在三层直接打火山耶普鲁
  const d = sim(T, base({ quests: [doing("火神祭任务")], inv: ["圣火火把", "火山拉斯基的肉", "火山瑞德宝的肉"], floor: 60340, x: 45, y: 28 }), 40);
  assert.equal(d.st.texts["只打"], "火山耶普鲁", "三层打火山耶普鲁");
  assert.ok(!d.st.chats.some((x) => x.startsWith("/qwarp")), "已经在三层，不再传送");
  // 四种肉齐：回火城交德夫
  const e = sim(T, base({ quests: [doing("火神祭任务")], inv: ["火山拉斯基的肉", "火山瑞德宝的肉", "火山耶普鲁的肉", "火山贝洛波波的肉"] }), 3);
  assert.ok(e.st.chats.includes("/qwarp 7300 39 48"), "肉齐了：去火城找德夫");
}

// ---------------- 火灵勇士 ----------------
{
  const T = "火灵勇士任务";
  const pre = [done("成人礼"), done("金飞任务"), done("火神祭任务")];
  assert.match(sim(T, base({ level: 100, quests: pre })).text, /101 级/, "要 101 级");
  assert.match(sim(T, base({ quests: [done("成人礼"), done("金飞任务")] })).text, /先做完火神祭任务/, "前置：火神祭");
  assert.ok(sim(T, base({ quests: pre }), 3).st.chats.includes("/qwarp 7302 22 22"), "没接：从火山祭坛出发去道场");
  // 进行中在第二十一层：直接找国王，不重打
  const a = sim(T, base({ quests: [...pre, doing("火灵勇士任务")], floor: 60342, x: 8, y: 11 }), 6);
  assert.ok(a.st.talks >= 1 && !a.st.chats.some((x) => x.startsWith("/clone")), "在 21 层：直接和国王说话，不叫分身");
  // 进行中在第二十层：做头目战准备（叫分身）
  const b = sim(T, base({ quests: [...pre, doing("火灵勇士任务")], floor: 60336, x: 10, y: 13 }), 20);
  assert.ok(b.st.chats.includes("/clone full"), "在 20 层：先叫分身再开打");
  // 已完成没有戒指：去补领；已完成有戒指：说做完了
  assert.ok(sim(T, base({ quests: [...pre, done("火灵勇士任务")] }), 3).st.chats.includes("/qwarp 7302 22 22"), "已完成没戒指：去柜台找柯亚补领");
  assert.match(sim(T, base({ quests: [...pre, done("火灵勇士任务")], inv: ["火魔法戒指3"] })).text, /火灵勇士任务做完了/, "已完成有戒指：说做完了");
}

// ---------------- 火城黑虎 ----------------
{
  const T = "火城黑虎任务";
  const pre = [done("成人礼"), done("金飞任务")];
  assert.match(sim(T, base({ level: 80, quests: pre })).text, /90 级/, "要 90 级");
  assert.match(sim(T, base({ quests: [done("成人礼")] })).text, /先做完金飞任务/, "前置：金飞");
  assert.match(sim(T, base({ quests: pre, inv: new Array(11).fill("杂物") })).text, /背包空位不够/, "背包要空 6 格");
  assert.match(sim(T, base({ quests: pre, pets: new Array(5).fill({ name: "宠", level: 1 }) })).text, /宠物栏没有空位/, "宠物栏要空 1 格");
  assert.match(sim(T, base({ quests: [done("火城黑虎任务")] })).text, /火城黑虎任务做完了/, "已完成");
  assert.ok(sim(T, base({ quests: pre }), 3).st.chats.includes("/qwarp 7350 65 71"), "没接：从蒙达村出发上蒙达山");
  // 进行中、没任何东西：去伊塔工作室（先上蒙达山）
  assert.ok(sim(T, base({ quests: [doing("火城黑虎任务")] }), 3).st.chats.includes("/qwarp 7350 65 71"), "进行中没结晶：重走工作室那一段");
  // 在试炼洞窟第二层、已有片段 1：打神圣戈登尔顿
  const a = sim(T, base({ quests: [doing("火城黑虎任务")], inv: ["咒语片段1", "精神结晶"], floor: 60309, x: 40, y: 16 }), 30);
  assert.equal(a.st.texts["只打"], "神圣戈登尔顿", "二层打神圣戈登尔顿");
  assert.ok(a.st.chats.some((x) => x.startsWith("/eo stopitem 咒语片段2")), "片段 2 够数就停");
  // 在一层、一片都没有：打神圣毛宝
  const b = sim(T, base({ quests: [doing("火城黑虎任务")], inv: ["精神结晶"], floor: 60308, x: 39, y: 44 }), 30);
  assert.equal(b.st.texts["只打"], "神圣毛宝", "一层打神圣毛宝");
  // 有驱魔咒语在蒙达山上：直接进工作室
  const c = sim(T, base({ quests: [doing("火城黑虎任务")], inv: ["神圣驱魔咒语"], floor: 7352, x: 85, y: 36 }), 20);
  assert.ok(c.st.walks.includes("86,36"), "有咒语在工作室门外：直接走进工作室再战萨登");
  // 试炼洞窟刷准头目前骑上骑宠；进精神结界开头要 lostreset（第一场萨登的败场不算进洞窟的「倒下两次」）
  assert.ok(sim(T, base({ quests: [doing("火城黑虎任务")], inv: ["精神结晶"], floor: 60308, x: 39, y: 44, pets: [{ name: "格鲁西斯", level: 140, state: "rest", rideable: true }] }), 30).st.rides >= 1, "试炼洞窟开刷前骑上骑宠");
  const full = BUILTIN_SCRIPTS[Object.keys(BUILTIN_SCRIPTS).find((t) => t.startsWith("【4.0任务】火城黑虎任务"))!];
  assert.match(full, /label in_spirit\n[^\n]*\nlostreset\n/, "进精神结界开头要 lostreset");
  assert.equal((full.match(/call @boss_solo/g) ?? []).length, 4, "四层各一处 @boss_solo");
}

// ---------------- 风城小猪 ----------------
{
  const T = "风城小猪任务";
  const pre = [done("成人礼"), done("金飞任务"), done("火城黑虎任务")];
  assert.match(sim(T, base({ level: 80, quests: pre })).text, /90 级/, "要 90 级");
  assert.match(sim(T, base({ quests: [done("成人礼"), done("金飞任务")] })).text, /先做完火城黑虎任务/, "前置：黑虎");
  assert.match(sim(T, base({ quests: pre, inv: new Array(14).fill("杂物") })).text, /背包空位不够/, "背包要空 2 格");
  assert.match(sim(T, base({ quests: pre, pets: new Array(5).fill({ name: "宠", level: 1 }) })).text, /宠物栏没有空位/, "宠物栏要空 1 格");
  assert.match(sim(T, base({ quests: [done("风城小猪任务")] })).text, /风城小猪任务做完了/, "已完成");
  // 没有贝壳：先去 24H 大厅领
  assert.ok(sim(T, base({ quests: pre }), 4).st.chats.includes("/qwarp 2009 12 35"), "没贝壳：先去大厅领不可思议的贝壳");
  // 有贝壳没接：去风城找欧弟
  assert.ok(sim(T, base({ quests: pre, inv: ["不可思议的贝壳"] }), 4).st.chats.includes("/qwarp 7400 68 70"), "没接：去风城找欧弟");
  // 进行中、没莱比、没记变身：去蒙达村走蒙达山找伊塔
  assert.ok(sim(T, base({ quests: [...pre, doing("风城小猪任务")], inv: ["不可思议的贝壳"] }), 4).st.chats.includes("/qwarp 7350 65 71"), "要先变身：去蒙达山");
  // 莱比 55 级：去练级点（吉鲁北玛摩那斯区）并让莱比出战
  const a = sim(T, base({ quests: [...pre, doing("风城小猪任务")], pets: [{ name: "邦奇诺", level: 140, state: "battle" }, { name: "莱比", level: 55 }] }), 40);
  assert.ok(a.st.chats.includes("/qwarp 300 134 50"), "莱比不到 60 级：去练级点");
  // 莱比 60 级：回风城交给欧弟（不再练级）
  const b = sim(T, base({ quests: [...pre, doing("风城小猪任务")], pets: [{ name: "邦奇诺", level: 140, state: "battle" }, { name: "莱比", level: 60 }] }), 4);
  assert.ok(b.st.chats.includes("/qwarp 7400 68 70") && !b.st.chats.includes("/qwarp 300 134 50"), "莱比 60 级：回风城交欧弟");
  // 自动清包整趟都不能开（拿弓的人脱下的武器在背包里，清包会销毁）：开头关掉，从头到练级开跑都不打开
  const lv = sim(T, base({ quests: [...pre, doing("风城小猪任务")], pets: [{ name: "邦奇诺", level: 140, state: "battle" }, { name: "莱比", level: 55 }] }), 60);
  assert.ok(lv.st.flagLog.includes("自动清包=0") && !lv.st.flagLog.includes("自动清包=1"), `练莱比时不能开自动清包：${lv.st.flagLog.join(",")}`);
  assert.ok(!/set 自动清包,1/.test(BUILTIN_SCRIPTS[Object.keys(BUILTIN_SCRIPTS).find((t) => t.startsWith("【4.0任务】风城小猪任务"))!]), "脚本里不再有 set 自动清包,1");
}

console.log("PASS q40a.test.ts (火神祭、火灵勇士、火城黑虎、风城小猪的阶段判断)");
