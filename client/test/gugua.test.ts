// 3.0 行动脚本「小小战士大大志向」（地城古瓜）的阶段判断模拟：给定任务日志 / 背包 / 宠物 / 所在楼层，开跑后第一批动作要对。
// 运行：node client/test/gugua.test.ts。引擎和结构的通用检查在 assascript.test.ts、scripts3040.test.ts，这里只看「从哪一步接着做」、题库有没有取到、不碰汉斯的规矩。
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS, type ScriptEnv } from "../src/assascript.ts";
import type { InvItem, PetInfo, S2CStatus } from "../src/proto.gen.ts";

const TITLE = Object.keys(BUILTIN_SCRIPTS).find((t) => t.startsWith("【3.0任务】小小战士大大志向"))!;
assert.ok(TITLE, "找不到小小战士大大志向的行动脚本");
const SRC = BUILTIN_SCRIPTS[TITLE];

interface St {
  floor: number; x: number; y: number; level: number; hp: number; gold: number; inv: string[];
  pets: { name: string; level: number; state?: string; rideable?: boolean }[]; pool: number;
  quests: { name: string; state: string }[]; chats: string[]; logs: string[]; talked: string[]; eo: boolean; party: number; walks: string[]; paused: boolean;
}
const base = (o: Partial<St> = {}): St => ({
  floor: 7000, x: 150, y: 150, level: 140, hp: 900, gold: 500000, inv: [], pets: [{ name: "邦奇诺", level: 140, state: "battle" }], pool: 0,
  quests: [], chats: [], logs: [], talked: [], eo: false, party: 1, walks: [], paused: false, ...o,
});
const item = (name: string, slot: number): InvItem => ({ slot, id: slot, name, image: 0, memo: "", level: 0, pile: 1, type: 0, field: 0, target: 0, usable: false, equip: 0, params: "", damage: "", magic: "", magicMemo: "", magicMp: 0, magicField: 0, magicTarget: 0, magicDead: false, magicFunc: "", magicOption: "", flags: 64, alch: "", merged: false, jigsaw: "" });

const NPCS = ["古瓜", "汉斯", "卡尔夫", "伊吉欧", "欧司马", "姆罗伊", "雅修", "席巴恩", "席思", "英嘉", "道场的柜台", "第 1 个弟子", "超商的鱼店", "玛丽娜丝的米店", "入场卷贩售人", "受理A"];

function sim(src: string, st: St, ticks = 60, opts: { floorOnQwarp?: boolean } = {}): { st: St; text: string; eng: AssaScriptEngine } {
  const env: ScriptEnv = {
    status: () => ({ level: st.level, hp: st.hp, maxHp: 900, mp: 100, maxMp: 100, name: "测试侠" } as S2CStatus),
    inv: () => st.inv.map((n, i) => item(n, 9 + i)), gold: () => st.gold, floor: () => st.floor, pos: () => [st.x, st.y],
    isBattle: () => false, isMoving: () => false,
    pets: () => st.pets.map((p, i) => ({ slot: i, name: p.name, freeName: "", level: p.level, state: p.state ?? "rest", hp: 500, maxHp: 500, rideable: !!p.rideable, skills: [], ext: { alloc: [], grow: [] } } as unknown as PetInfo)),
    partyCount: () => st.party,
    nearbyNpcs: () => NPCS.map((name, i) => ({ id: 100 + i, name, x: st.x + 1, y: st.y, kind: "npc" })), currentNpcWin: () => null, currentShopWin: () => null,
    walkTo: (x, y) => { st.walks.push(`${x},${y}`); st.x = x; st.y = y; }, turn() {},
    talk: (id) => { st.talked.push(NPCS[id - 100]); }, replyNpc() {}, replyShop() {}, useItem() {}, moveItem() {}, dropItem() {}, useMagic() {}, pickUp() {},
    petState() {}, petRide() {}, petRename() {}, dropPet() {}, returnHome() {},
    autoEncount: () => st.eo, setAutoEncount: (on) => { st.eo = on; }, setFlag() {}, setText() {}, setLockPet() {},
    sendChat: (t) => {
      st.chats.push(t);
      const m = /^\/qwarp (\d+) (\d+) (\d+)/.exec(t);
      if (m) { st.floor = Number(m[1]); st.x = Number(m[2]); st.y = Number(m[3]); }
      if (t.startsWith("/clone clear")) st.party = 1;
    },
    quests: () => st.quests, log: (t) => st.logs.push(t),
    poolPets: () => Array.from({ length: st.pool }, (_, i) => ({ pool: i + 1, name: "古瓜", level: 1, alloc: [0, 0, 0, 0], custom: "" })),
  };
  const eng = new AssaScriptEngine(env);
  eng.start(src);
  for (let t = 1_000_000, i = 0; i < ticks && eng.running; i++, t += 700) eng.tick(t);
  const text = st.logs.join("\n");
  st.paused = eng.status.includes("等你自己选");
  eng.stop();
  return { st, text, eng };
}
const done = (n: string) => ({ name: n, state: "已完成" });
const doing = (n: string) => ({ name: n, state: "进行中" });
const Q = "小小战士大大志向";
const pre = [done("金飞任务"), done("精灵王任务"), done("神秘老人任务")];
const baby = { name: "古瓜", level: 1 };
const grown = { name: "古瓜", level: 100 };
const first = (s: St) => s.chats[0];

// ---------------- 一、题库、标签、写法 ----------------
{
  // 猜谜塔题库取自猜谜三兄弟脚本：整段都在，而且答题子程序能 call 回来
  assert.match(SRC, /\nlabel quiz\n/, "题库没取到：猜谜三兄弟脚本的 label quiz 不见了");
  assert.match(SRC, /\nlabel qz_ret\nreturn\n/);
  assert.ok((SRC.match(/^ifdlg /gm) ?? []).length > 100, "题库应有一百多题的认题行");
  assert.ok(!SRC.includes("找不到猜谜题库"), "题库不能是取不到时的空壳");
  // 标签不重名
  const labels = SRC.split("\n").map((l) => l.trim()).filter((l) => l.startsWith("label ")).map((l) => l.slice(6).trim());
  const dup = labels.filter((l, i) => labels.indexOf(l) !== i);
  assert.deepEqual(dup, [], `标签重名：${dup.join("、")}`);
  // 汉斯、卡尔夫一句话二选一的奖励：脚本里只有三处会找他们说话——交千年枪铠（要有枪铠才来）、小宗的 hs_go（只在确认没到 104 时来）、领奖励（rw_*）
  const lines = SRC.split("\n").map((l) => l.trim());
  const talkHans = lines.map((l, i) => (/^talk (汉斯|卡尔夫)$/.test(l) ? i : -1)).filter((i) => i >= 0);
  const labelOf = (i: number) => { for (let k = i; k >= 0; k--) if (lines[k].startsWith("label ")) return lines[k].slice(6).trim(); return ""; };
  assert.deepEqual(talkHans.map(labelOf), ["hs_go", "arm_go", "rw_hans", "rw_carf"], "和汉斯、卡尔夫说话的地方只能是这四处");
  // 道场里不叫分身；席思是头目战（成套）
  assert.match(SRC, /label dj_run[\s\S]*?label dj_giveup/);
  assert.equal((SRC.match(/call @boss_on/g) ?? []).length, 1, "只有席思一处头目战");
  assert.ok(/call @boss_retry/.test(SRC) && /call @boss_off/.test(SRC));
  // 不用 GM 指令、不写死大厅坐标
  assert.ok(!/qwarp 2009/.test(SRC) && /call @hall_arrive/.test(SRC));
  // 只改 ASSA 看得到的开关，并且恢复
  assert.match(SRC, /^call @flags_save$/m);
  assert.match(SRC, /\nlabel \.end\.\ncall @flags_restore\nend\n/);
}

// ---------------- 二、还没接：前置、等级、第一步 ----------------
{
  assert.match(sim(SRC, base({ quests: [done(Q)] })).text, /已经完成/, "已完成就直接说做完了");
  assert.match(sim(SRC, base({ level: 100, quests: pre })).text, /101 级/, "要 101 级");
  assert.match(sim(SRC, base({ quests: [done("精灵王任务"), done("神秘老人任务")] })).text, /先做完金飞任务/);
  assert.match(sim(SRC, base({ quests: [done("金飞任务"), done("神秘老人任务")] })).text, /先做完精灵王任务/);
  assert.match(sim(SRC, base({ quests: [done("金飞任务"), done("精灵王任务")] })).text, /先做完神秘老人任务/);
  assert.match(sim(SRC, base({ quests: pre, pets: new Array(5).fill({ name: "宠", level: 1 }) })).text, /宠物栏没有空位/);
  // 没接：先去战士团（地城 7100）
  assert.equal(first(sim(SRC, base({ quests: pre }), 3).st), "/qwarp 7100 15 14", "没接任务：先去地城战士团");
}

// ---------------- 三、进行中：按楼层、背包、古瓜分派 ----------------
{
  const doingQ = [...pre, doing(Q)];
  // 有千年枪铠 + 100 级古瓜：去战士团交给汉斯（不是别处）
  const a = sim(SRC, base({ quests: doingQ, inv: ["千年枪铠", "尼斯特产"], pets: [{ name: "邦奇诺", level: 140, state: "battle" }, grown] }), 4);
  assert.equal(first(a.st), "/qwarp 7100 15 14", "有枪铠：去战士团交汉斯");
  // 有千年枪铠但古瓜是出战中：停下说明，不去交
  const a2 = sim(SRC, base({ quests: doingQ, inv: ["千年枪铠"], pets: [{ ...grown, state: "battle" }] }), 8);
  assert.match(a2.text, /出战或骑乘/);
  assert.ok(!a2.st.chats.some((x) => x.startsWith("/qwarp")), "古瓜出战中不能交，不传送");
  // 有地魔法戒指3：去战士团领奖励；奖励默认问我：在汉斯、卡尔夫旁边停下来等玩家自己选，不替他选
  const r = sim(SRC, base({ quests: doingQ, inv: ["地魔法戒指3"], floor: 7129, x: 30, y: 17, pets: [] }), 30);
  assert.ok(r.st.paused, "奖励二选一：停下来等玩家自己选");
  assert.deepEqual(r.st.talked, [], "问我模式下不替玩家和汉斯、卡尔夫说话");
  // 奖励写成战士枪：直接找卡尔夫；写成战士铠：找汉斯
  assert.deepEqual(sim(SRC.replace("let 奖励=问我", "let 奖励=战士枪"), base({ quests: doingQ, inv: ["地魔法戒指3"], floor: 7129, x: 30, y: 17, pets: [] }), 12).st.talked, ["卡尔夫"]);
  assert.deepEqual(sim(SRC.replace("let 奖励=问我", "let 奖励=战士铠"), base({ quests: doingQ, inv: ["地魔法戒指3"], floor: 7129, x: 30, y: 17, pets: [] }), 12).st.talked, ["汉斯"]);
  // 100 级古瓜 + 有特产：去伊甸园找伊吉欧；1 级古瓜：也是先找伊吉欧
  assert.equal(first(sim(SRC, base({ quests: doingQ, inv: ["尼斯特产"], pets: [grown] }), 4).st), "/qwarp 7000 147 154");
  assert.equal(first(sim(SRC, base({ quests: doingQ, pets: [baby], floor: 3000, x: 96, y: 99 }), 4).st), "/qwarp 7000 147 154", "1 级古瓜：先找伊吉欧第一次比武");
  assert.match(sim(SRC, base({ quests: doingQ, pets: [{ ...baby, state: "ride" }] }), 8).text, /出战或骑乘/, "古瓜在骑乘中：停下说明");
  // 在道场里：接着打弟子；在师傅的房间：有 1 级古瓜找欧司马，没有就去猜谜塔
  const d = sim(SRC, base({ quests: doingQ, floor: 3021, x: 400, y: 114, pets: [baby] }), 6);
  assert.ok(d.st.talked.length >= 1 && !d.st.chats.some((x) => x.startsWith("/qwarp")), "在道场里直接找弟子，不传送");
  // 人物血太少又补不上：道场里停下，不继续送命
  assert.match(sim(SRC, base({ quests: doingQ, floor: 3021, x: 400, y: 114, pets: [baby], hp: 100 }), 40).text, /血太少/, "血太少又补不上：停下说明");
  assert.doesNotMatch(sim(SRC, base({ quests: doingQ, floor: 3021, x: 400, y: 114, pets: [baby] }), 4).text, /血太少/, "血够就接着打");
  assert.deepEqual(sim(SRC, base({ quests: doingQ, floor: 3008, x: 20, y: 20, pets: [baby] }), 6).st.talked, ["欧司马"]);
  assert.equal(first(sim(SRC, base({ quests: doingQ, floor: 3008, x: 20, y: 20, pets: [] }), 6).st), "/qwarp 4000 81 107", "古瓜已交出：去猜谜塔");
  // 有 100 级古瓜时在塔里 / 3008 不再爬塔
  assert.equal(first(sim(SRC, base({ quests: doingQ, floor: 3008, x: 20, y: 20, pets: [grown] }), 6).st), "/qwarp 7000 147 154");
  // 在英嘉的房间：找英嘉；在 12 楼没有古瓜：找姆罗伊
  assert.deepEqual(sim(SRC, base({ quests: doingQ, floor: 7133, x: 0, y: 3, pets: [grown] }), 4).st.talked, ["英嘉"]);
  assert.deepEqual(sim(SRC, base({ quests: doingQ, floor: 850, x: 28, y: 25, pets: [] }), 8).st.talked, ["姆罗伊"]);
  // 在席思那一层：做头目战准备（叫分身）
  assert.ok(sim(SRC, base({ quests: doingQ, floor: 7135, x: 9, y: 3, pets: [grown] }), 8).st.chats.includes("/clone full"), "席思：先叫分身再开打");
  // 身上有素材：去 24H 大厅买缺的 / 交古瓜
  assert.ok(sim(SRC, base({ quests: doingQ, inv: ["毛蟹"], floor: 2000, x: 50, y: 50, pets: [] }), 8).st.chats.includes("/qwarp 2009 12 35"), "有一部分素材：去大厅买缺的");
  assert.equal(first(sim(SRC, base({ quests: doingQ, inv: ["毛蟹", "深海鱼", "新鲜的贝", "新米", "香味浓厚的香草"], pets: [] }), 4).st), "/qwarp 7100 15 14", "素材齐：去战士团交古瓜");
  // 什么都没有：先看寄放栏，再到战士团餐厅门口试走；寄放栏里有古瓜就停下说明
  const h = sim(SRC, base({ quests: doingQ, pets: [] }), 8);
  assert.equal(first(h.st), "/petpool 古瓜");
  assert.ok(h.st.chats.includes("/qwarp 7100 15 14"), "没有古瓜：走到餐厅门口试");
  assert.match(sim(SRC, base({ quests: doingQ, pets: [], pool: 1 }), 8).text, /寄放着古瓜/);
  assert.ok(!sim(SRC, base({ quests: doingQ, pets: [], pool: 1 }), 8).st.chats.some((x) => x.startsWith("/qwarp")), "古瓜在寄放栏：不乱跑");
  // 级数不够：任何阶段都先说清楚
  assert.match(sim(SRC, base({ level: 100, quests: doingQ, pets: [baby] })).text, /101 级/);
}

console.log("PASS gugua.test.ts (小小战士大大志向：题库、标签、汉斯规矩、前置、各阶段分派)");
