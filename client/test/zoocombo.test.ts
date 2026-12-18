// 3.0「动物园任务连做」（scripts/v30/zoo.ts）的测试。运行：node client/test/zoocombo.test.ts
// 连做用假世界跑：三段脚本换成「做完就记一笔」的小桩（每一段自己的打法、对话沙盒里实机跑过），
// 这里测的是衔接：开跑前检查、判断做到哪、依次做、跳过做过的、半路停下、全做完只印一句。
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS, type ScriptEnv } from "../src/assascript.ts";
import { groupScriptTree, missingPrereqs, scriptListed, scriptShortName, taskDone, taskMetaOf } from "../src/scriptmeta.ts";
import type { InvItem, PetInfo, S2CNpcWindow, S2CShopWindow, S2CStatus } from "../src/proto.gen.ts";

const TITLES = Object.keys(BUILTIN_SCRIPTS);
const COMBO = TITLES.find((k) => k.startsWith("【3.0任务】动物园任务连做"))!;
assert.ok(COMBO, "内置脚本里要有「动物园任务连做」");
const SEG_KEYS = ["沙利斯园长接任务→1级雷尔胖", "救拉斯基：铲子白萝卜", "三只回园长交差→里拉拉铠"];
const ZOO_PET = "动物园养的拉斯基";

// ---------------------------------------------------------------- 假世界

interface World {
  quests: Map<string, string>;
  bag: InvItem[];
  pets: { name: string; level: number; state: string }[];
  gold: number;
  chats: string[];
  logs: string[];
  stubRuns: number[]; // 第几段的桩跑过
  s1Ok: boolean; // 第一段的桩跑的时候会不会真的把事情做成
  s3Ok: boolean;
  clock: number;
}

const bagItem = (slot: number, name: string): InvItem => ({ slot, name, pile: 1 } as InvItem);

function mkWorld(o: {
  quest?: "未接" | "进行中" | "已完成"; jinfei?: boolean; bagFree?: number; bagNames?: string[];
  pets?: { name: string; level?: number; state?: string }[]; fillPets?: number; gold?: number; s1Ok?: boolean; s3Ok?: boolean;
} = {}): World {
  const w: World = { quests: new Map(), bag: [], pets: [], gold: o.gold ?? 10000, chats: [], logs: [], stubRuns: [], s1Ok: o.s1Ok ?? true, s3Ok: o.s3Ok ?? true, clock: 1_000_000 };
  if (o.jinfei !== false) w.quests.set("金飞任务", "已完成");
  if ((o.quest ?? "未接") !== "未接") w.quests.set("动物园任务", o.quest!);
  (o.bagNames ?? []).forEach((n) => w.bag.push(bagItem(9 + w.bag.length, n)));
  const want = o.bagFree ?? 15;
  while (15 - w.bag.length > want) w.bag.push(bagItem(9 + w.bag.length, `杂物${w.bag.length}`));
  for (const p of o.pets ?? []) w.pets.push({ name: p.name, level: p.level ?? 1, state: p.state ?? "rest" });
  for (let i = 0; i < (o.fillPets ?? 0); i++) w.pets.push({ name: `杂宠${i}`, level: 30, state: "rest" });
  return w;
}

function envOf(w: World): ScriptEnv {
  const firstFree = () => { const used = new Set(w.bag.map((i) => i.slot)); for (let s = 9; s < 24; s++) if (!used.has(s)) return s; return -1; };
  const addBag = (name: string) => { const s = firstFree(); if (s >= 0) w.bag.push(bagItem(s, name)); };
  const addPet = (name: string) => { if (w.pets.length < 5) w.pets.push({ name, level: 1, state: "rest" }); };
  return {
    status: () => ({ level: 90, hp: 900, maxHp: 900, mp: 100, maxMp: 100, name: "动物园侠" } as S2CStatus),
    inv: () => [...w.bag],
    gold: () => w.gold,
    floor: () => 7000,
    pos: () => [10, 10],
    isBattle: () => false,
    isMoving: () => false,
    pets: () => w.pets.map((p, i) => ({ slot: i, name: p.name, freeName: "", level: p.level, state: p.state, hp: 100, maxHp: 100, skills: [] } as unknown as PetInfo)),
    partyCount: () => 1,
    nearbyNpcs: () => [],
    currentNpcWin: () => null as S2CNpcWindow | null,
    currentShopWin: () => null as S2CShopWindow | null,
    walkTo: () => {}, turn: () => {}, talk: () => {}, replyNpc: () => {}, replyShop: () => {}, useItem: () => {}, moveItem: () => {}, dropItem: () => {},
    useMagic: () => {}, pickUp: () => {}, petState: () => {}, petRide: () => {}, petRename: () => {}, dropPet: () => {}, returnHome: () => {},
    autoEncount: () => false, setAutoEncount: () => {}, setFlag: () => {}, setLockPet: () => {},
    quests: () => [...w.quests].map(([name, state]) => ({ name, state })),
    lastChat: () => "",
    log: (t) => { w.logs.push(t); },
    sendChat: (text) => {
      w.chats.push(text);
      const m = /^\/qwarp 9901(\d) /.exec(text);
      if (!m) return;
      const n = Number(m[1]);
      w.stubRuns.push(n);
      if (n === 1 && w.s1Ok) { // 第一段：接任务、抓到两只 1 级的
        w.quests.set("动物园任务", "进行中");
        if (!w.pets.some((p) => p.name === "雷尔胖" && p.level === 1)) addPet("雷尔胖");
        if (!w.pets.some((p) => p.name === "波波顿" && p.level === 1)) addPet("波波顿");
      }
      if (n === 2) { // 第二段：拿到动物园养的拉斯基和最后一颗白萝卜
        if (!w.pets.some((p) => p.name.includes("拉斯基"))) addPet(ZOO_PET);
        if (!w.bag.some((i) => i.name === "白萝卜")) addBag("白萝卜");
        if (!w.bag.some((i) => i.name === "不可思议的贝壳")) addBag("不可思议的贝壳");
      }
      if (n === 3 && w.s3Ok) { // 第三段：交三只、领布伊胖、任务完成、领里拉拉铠
        w.quests.set("动物园任务", "已完成");
        w.pets = w.pets.filter((p) => !/雷尔胖|波波顿|拉斯基/.test(p.name));
        addPet("布伊胖");
        const r = w.bag.findIndex((i) => i.name === "白萝卜");
        if (r >= 0) w.bag.splice(r, 1);
        addBag("里拉拉铠");
      }
    },
  };
}

function runEngine(w: World, src: string, steps = 1200) {
  const eng = new AssaScriptEngine(envOf(w));
  eng.start(src);
  for (let i = 0; i < steps && eng.running; i++) { eng.tick(w.clock); w.clock += 600; }
  assert.equal(eng.running, false, `脚本没有在 ${steps} 拍内结束：${eng.status}`);
  return eng;
}

/** 三段换成桩跑一遍连做，再换回来。s2：ok = 做成且里拉拉看过拉斯基；seen = 拿到拉斯基但没走到里拉拉看过那一步；fail = 什么都没做成 */
function runCombo(w: World, s2: "ok" | "seen" | "fail" = "ok") {
  const keys = SEG_KEYS.map((k) => { const t = TITLES.find((x) => x.includes(k) && !x.includes("连做"))!; assert.ok(t, `找不到 ${k}`); return t; });
  const saved = keys.map((t) => BUILTIN_SCRIPTS[t]);
  BUILTIN_SCRIPTS[keys[0]] = "print 桩：第一段开始\nqwarp 99011,0,0\ndelay 300\nend";
  BUILTIN_SCRIPTS[keys[1]] = s2 === "fail" ? "print 桩：第二段开始\ndelay 300\nend" : `print 桩：第二段开始\nqwarp 99012,0,0\ndelay 300\n${s2 === "ok" ? "let z2ok=1\n" : ""}end`;
  BUILTIN_SCRIPTS[keys[2]] = "print 桩：第三段开始\nqwarp 99013,0,0\ndelay 300\nend";
  try { return runEngine(w, BUILTIN_SCRIPTS[COMBO]); } finally { keys.forEach((t, i) => { BUILTIN_SCRIPTS[t] = saved[i]; }); }
}

const said = (w: World, key: string) => w.logs.some((l) => l.includes(key));
const lines = (w: World) => w.logs.join("\n");
const runs = (w: World) => w.stubRuns.join(",");
const mine = [{ name: "雷尔胖" }, { name: "波波顿" }];

// ---------------------------------------------------------------- 0. 结构：引用的三段、顺序、面板

{
  const src = BUILTIN_SCRIPTS[COMBO];
  for (const k of SEG_KEYS) {
    assert.equal(TITLES.filter((t) => t.includes(k)).length, 1, `runscript 的关键字「${k}」要刚好对上一套内置脚本（连做自己的标题不能含它）`);
    assert.ok(src.includes(`runscript ${k}`), `连做要跑 ${k}`);
  }
  const order = SEG_KEYS.map((k) => src.indexOf(`runscript ${k}`));
  assert.deepEqual([...order].sort((a, b) => a - b), order, "顺序：第一段 → 第二段 → 第三段");
  // 第二段走到「里拉拉看过拉斯基」那一步会记一笔，连做靠它才敢往下交差
  const seg2 = BUILTIN_SCRIPTS[TITLES.find((t) => t.includes(SEG_KEYS[1]))!];
  assert.match(seg2, /label L_done\ncall dlg_run\nlet z2ok=1\n/, "第二段在 L_done 记 z2ok");
  assert.equal(TITLES.filter((t) => /^【3\.0任务】动物园任务 \(/.test(t)).length, 3, "原来三段还在库里");
  // 面板：3.0「任务」类别里只有一条动物园，叫「动物园任务…」；三段与指引不列
  const listed = TITLES.filter((t) => taskMetaOf(t)?.id === "动物园任务" && scriptListed(t, TITLES));
  assert.deepEqual(listed, [COMBO]);
  const tree = groupScriptTree(TITLES).find((g) => g.ver === "3.0")!;
  const cat = tree.cats.find((c) => c.titles.includes(COMBO))!;
  assert.equal(cat.label, "任务");
  assert.equal(cat.titles.filter((t) => taskMetaOf(t)?.id === "动物园任务").length, 1);
  const nm = scriptShortName(COMBO);
  assert.ok(nm.startsWith("动物园任务") && nm.length <= 14 && !/[()（）\s]/.test(nm), nm);
  // 打勾 = 任务日志「动物园任务」已完成；前置和原来第一段一样
  assert.equal(taskDone("动物园任务", { quests: [{ name: "动物园任务", state: "已完成" }] }), true);
  assert.equal(taskDone("动物园任务", { quests: [{ name: "动物园任务", state: "进行中" }] }), false);
  assert.deepEqual(missingPrereqs(COMBO, { quests: [] }), ["金飞任务"]);
  assert.deepEqual(missingPrereqs(COMBO, { quests: [{ name: "金飞任务", state: "已完成" }] }), []);
}

// ---------------------------------------------------------------- 1. 全没做：三段依次做完

{
  const w = mkWorld({ bagFree: 5 });
  runCombo(w);
  assert.equal(runs(w), "1,2,3", `顺序：${lines(w)}`);
  assert.equal(w.quests.get("动物园任务"), "已完成");
  assert.ok(w.bag.some((i) => i.name === "里拉拉铠") && w.pets.some((p) => p.name === "布伊胖"));
  const t = lines(w);
  assert.ok(t.includes("第一段（接任务、1 级雷尔胖、1 级波波顿）：这次做完的") && t.includes("第二段（救拉斯基）：这次做完的") && t.includes("第三段（交差）：这次做完的"), t);
  assert.ok(t.includes("里拉拉铠：在背包里") && t.includes("动物园任务做完了"));
  assert.ok(!t.includes("停在「") && !t.includes("没过"));
}

// ---------------------------------------------------------------- 2. 第一段做完（接了任务、两只 1 级动物在身上）再跑：从第二段接着

{
  const w = mkWorld({ quest: "进行中", pets: mine, bagFree: 5 });
  runCombo(w);
  assert.equal(runs(w), "2,3", `第一段跳过：${lines(w)}`);
  assert.ok(said(w, "第一段（接任务、1 级雷尔胖、1 级波波顿）已经做过，跳过") && said(w, "第一段（接任务、1 级雷尔胖、1 级波波顿）：已经做过，跳过"));
  assert.equal(w.quests.get("动物园任务"), "已完成");
  // 接了任务但只抓到一只：第一段还要做（让它自己接着抓）
  const w2 = mkWorld({ quest: "进行中", pets: [{ name: "雷尔胖" }], bagFree: 5 });
  runCombo(w2);
  assert.equal(runs(w2), "1,2,3", "只有一只：第一段接着做");
  // 雷尔胖不是 1 级（升过级）不算数
  const w3 = mkWorld({ quest: "进行中", pets: [{ name: "雷尔胖", level: 5 }, { name: "波波顿" }], bagFree: 5 });
  runCombo(w3);
  assert.equal(runs(w3).startsWith("1"), true, "雷尔胖不是 1 级：第一段要再抓");
}

// ---------------------------------------------------------------- 3. 第二段半路停下，再跑：从第二段接着，第一段不重做

{
  const w = mkWorld({ bagFree: 5 });
  runCombo(w, "fail");
  assert.equal(runs(w), "1", `第二段没做成：不往下做第三段：${lines(w)}`);
  assert.ok(said(w, "停在「第二段（救拉斯基、让里拉拉看到它）」") && !said(w, "第三段开始"));
  assert.equal(w.quests.get("动物园任务"), "进行中");
  // 排除问题后重新运行：第一段已做，接着第二段、第三段
  w.stubRuns = []; w.logs = [];
  runCombo(w, "ok");
  assert.equal(runs(w), "2,3", lines(w));
  assert.equal(w.quests.get("动物园任务"), "已完成");
  // 第一段没做成（任务没接上）：停在第一段，后面不跑
  const w2 = mkWorld({ bagFree: 5, s1Ok: false });
  runCombo(w2);
  assert.equal(runs(w2), "1");
  assert.ok(said(w2, "停在「第一段"), lines(w2));
  // 拿到了拉斯基但没走到「里拉拉看过它」那一步：不能去交差（交了就领不到里拉拉铠）
  const w3 = mkWorld({ quest: "进行中", pets: mine, bagFree: 5 });
  runCombo(w3, "seen");
  assert.equal(runs(w3), "2", `没确认里拉拉看过拉斯基：不交差：${lines(w3)}`);
  assert.ok(said(w3, "停在「第二段") && w3.pets.some((p) => p.name === ZOO_PET) && w3.quests.get("动物园任务") === "进行中");
  // 第三段没做成（园长没收）：停在第三段
  const w4 = mkWorld({ quest: "进行中", pets: [...mine, { name: ZOO_PET }], bagNames: ["白萝卜", "不可思议的贝壳"], bagFree: 5, s3Ok: false });
  runCombo(w4);
  assert.equal(runs(w4), "2,3");
  assert.ok(said(w4, "停在「第三段（交差）」"), lines(w4));
}

// ---------------------------------------------------------------- 4. 已经救出拉斯基、三只都在身上：第二段再去里拉拉那里确认一次，然后交差

{
  const w = mkWorld({ quest: "进行中", pets: [...mine, { name: ZOO_PET }], bagNames: ["白萝卜", "不可思议的贝壳"], bagFree: 5 });
  runCombo(w);
  assert.equal(runs(w), "2,3");
  assert.equal(w.quests.get("动物园任务"), "已完成");
}

// ---------------------------------------------------------------- 5. 全做完再跑：只印一句做完了

{
  const w = mkWorld({ quest: "已完成", bagNames: ["里拉拉铠"] });
  runCombo(w);
  assert.equal(runs(w), "", "一段都不跑");
  assert.deepEqual(w.logs.filter((l) => l.startsWith("[脚本]")).map((l) => l.replace("[脚本] ", "")), ["动物园任务连做：先检查，缺什么一次说清楚，不够就停下，什么都不做。", "动物园任务已经做完了，不用再跑。"]);
  assert.deepEqual(w.chats, []);
  // 铠穿在身上（白萝卜已被换走）、或最后的白萝卜没了：也只印做完了
  const w2 = mkWorld({ quest: "已完成" });
  runCombo(w2);
  assert.equal(runs(w2), "");
  assert.ok(said(w2, "动物园任务已经做完了，不用再跑"));
  // 任务做完了，最后那颗白萝卜还在、铠还没领：只做第三段（领铠）
  const w3 = mkWorld({ quest: "已完成", bagNames: ["白萝卜", "不可思议的贝壳"], bagFree: 3 });
  runCombo(w3);
  assert.equal(runs(w3), "3", lines(w3));
  assert.ok(w3.bag.some((i) => i.name === "里拉拉铠") && said(w3, "里拉拉铠：在背包里") && said(w3, "第一段（接任务、1 级雷尔胖、1 级波波顿）：已经做过，跳过"));
  // 要领铠但道具栏没空位：说清楚、不动
  const w4 = mkWorld({ quest: "已完成", bagNames: ["白萝卜", "不可思议的贝壳"], bagFree: 0 });
  runCombo(w4);
  assert.equal(runs(w4), "");
  assert.ok(said(w4, "道具栏空位不够：领里拉拉铠要 1 格"), lines(w4));
  const w5 = mkWorld({ quest: "已完成", bagNames: ["白萝卜"], bagFree: 1 });
  runCombo(w5);
  assert.ok(said(w5, "领里拉拉铠要 2 格") && runs(w5) === "", "没有贝壳要多 1 格");
}

// ---------------------------------------------------------------- 6. 开跑前检查：缺什么一次说清楚，什么都不做

{
  // 没接任务、金飞没做
  const w = mkWorld({ jinfei: false });
  runCombo(w);
  assert.equal(runs(w), "");
  assert.ok(said(w, "还没完成「金飞任务」") && said(w, "上面有 1 项没过") && !said(w, "第一段开始"), lines(w));
  // 道具栏：没接任务要 5 格（饲料 2 / 救拉斯基 4 + 贝壳 1 / 领铠 3 格里最大的）
  const w2 = mkWorld({ bagFree: 4 });
  runCombo(w2);
  assert.equal(runs(w2), "");
  assert.ok(said(w2, "这次一路上最多同时占 5 格，现在只有 4 格空着"), lines(w2));
  // 身上已经有贝壳：只要 4 格
  const w2b = mkWorld({ bagFree: 4, bagNames: ["不可思议的贝壳"] });
  runCombo(w2b);
  assert.equal(runs(w2b), "1,2,3", `有贝壳 4 格够：${lines(w2b)}`);
  // 宠物栏：没接任务要空 3 格
  const w3 = mkWorld({ fillPets: 3, bagFree: 8 });
  runCombo(w3);
  assert.equal(runs(w3), "");
  assert.ok(said(w3, "宠物栏空位不够：还要放 3 只"), lines(w3));
  const w3b = mkWorld({ fillPets: 2, bagFree: 8 });
  runCombo(w3b);
  assert.equal(runs(w3b), "1,2,3", "空 3 格够");
  // 石币
  const w4 = mkWorld({ gold: 2999, bagFree: 8 });
  runCombo(w4);
  assert.ok(runs(w4) === "" && said(w4, "石币不够：买柯奥产的红萝卜要 3000"), lines(w4));
  // 第二段已经走过买红萝卜（身上有上等白萝卜 / 拉斯基）就不查石币
  const w4b = mkWorld({ quest: "进行中", pets: [...mine, { name: ZOO_PET }], bagNames: ["白萝卜", "不可思议的贝壳"], gold: 0, bagFree: 5 });
  runCombo(w4b);
  assert.equal(runs(w4b), "2,3", "已经过了买红萝卜那一步：不查石币");
  // 出战 / 骑乘中的、不是动物园养的拉斯基
  const w5 = mkWorld({ quest: "进行中", pets: [{ name: "雷尔胖", state: "battle" }, { name: "波波顿", state: "ride" }, { name: "拉斯基" }], bagFree: 8 });
  runCombo(w5);
  assert.equal(runs(w5), "");
  const t5 = lines(w5);
  assert.ok(t5.includes("「雷尔胖」是出战或骑乘中") && t5.includes("「波波顿」是出战或骑乘中") && t5.includes("不是动物园养的那只") && t5.includes("上面有 3 项没过"), t5);
  // 多项一起不过：一次说完
  const w6 = mkWorld({ jinfei: false, bagFree: 3, fillPets: 4, gold: 100 });
  runCombo(w6);
  const t6 = lines(w6);
  assert.equal(runs(w6), "");
  assert.ok(t6.includes("金飞任务") && t6.includes("宠物栏空位不够") && t6.includes("道具栏空位不够") && t6.includes("石币不够") && t6.includes("上面有 4 项没过"), t6);
  assert.ok(t6.indexOf("还没完成") < t6.indexOf("宠物栏空位") && t6.indexOf("宠物栏空位") < t6.indexOf("道具栏空位") && t6.indexOf("道具栏空位") < t6.indexOf("石币不够"));
  // 接了任务、两只在身上、拉斯基还没救：只要空 1 格宠物栏；道具栏照检查
  const w7 = mkWorld({ quest: "进行中", pets: mine, fillPets: 2, bagFree: 5 });
  runCombo(w7);
  assert.equal(runs(w7), "2,3");
}

console.log("PASS zoocombo.test.ts (动物园任务连做：面板、检查、顺序、跳过、半路停下、做完只印一句)");
