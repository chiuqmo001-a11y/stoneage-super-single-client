// 四大洞窟连做（scripts/v182caves.ts）与它用到的三个引擎指令（runscript / itemstore / poolinfo）的测试。运行：node client/test/caves4.test.ts
// 连做脚本用假世界跑：四个洞窟的脚本换成「做完就记一笔」的小桩（每个洞窟自己的打法在 assascript.test.ts 里测过、沙盒里实机跑过），
// 这里测的是衔接：开跑前检查、顺序、跳过做过的、半路停下、收尾存奖励、总结。
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS, type ScriptEnv } from "../src/assascript.ts";
import { groupScriptTree, missingPrereqs, taskDone, taskMetaOf } from "../src/scriptmeta.ts";
import type { InvItem, PetInfo, S2CNpcWindow, S2CShopWindow, S2CStatus } from "../src/proto.gen.ts";

const COMBO = Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith("【1.82四大】四大洞窟连做"))!;
assert.ok(COMBO, "内置脚本里要有「四大洞窟连做」");
const CAVE_KEYS = ["琉璃洞窟·大地的羁绊", "深红洞窟·火的羽毛饰品", "玄黄洞窟·风之竖琴", "碧青的洞窟·水的戒指"];
const QUEST = ["琉璃洞窟", "深红洞窟", "玄黄洞窟", "碧青的洞窟"]; // 任务日志里的名字（ifquest 关键字）
const REWARD = ["大地的羁绊[地]", "火的羽毛饰品[火]", "风的锁 [风]", "水的戒指[水]"];

// ---------------------------------------------------------------- 假世界

interface World {
  quests: Map<string, string>; // 任务日志名 → 状态
  bag: InvItem[]; // 道具栏（slot ≥ 9）
  worn: InvItem[]; // 装备栏（slot < 9）
  pool: string[]; // 随身寄放里的道具名
  poolMax: number;
  gold: number;
  level: number;
  free: number; // 道具栏一共几格（15）减已占：创建时用杂物补
  chats: string[];
  logs: string[];
  last: string;
  poolReply: boolean;
  stubRuns: string[]; // 哪几个洞窟的桩跑过
  stubDone: boolean[]; // 桩跑的时候会不会真的把任务做完
  clock: number;
}

const bagItem = (slot: number, name: string): InvItem => ({ slot, name, pile: 1 } as InvItem);

function mkWorld(o: { done?: number[]; bagFree?: number; bagRewards?: number[]; worn?: number[]; pool?: string[]; poolMax?: number; gold?: number; level?: number; adult?: boolean; poolReply?: boolean; stubDone?: boolean[] } = {}): World {
  const w: World = {
    quests: new Map(), bag: [], worn: [], pool: o.pool ?? [], poolMax: o.poolMax ?? 30, gold: o.gold ?? 10000, level: o.level ?? 80,
    free: 0, chats: [], logs: [], last: "", poolReply: o.poolReply ?? true, stubRuns: [], stubDone: o.stubDone ?? [true, true, true, true], clock: 1_000_000,
  };
  if (o.adult !== false) w.quests.set("成人礼", "已完成");
  for (const i of o.done ?? []) w.quests.set(QUEST[i] === "琉璃洞窟" ? "琉璃洞窟(一)" : QUEST[i] === "玄黄洞窟" ? "玄黄洞窟(一)" : QUEST[i], "已完成");
  (o.bagRewards ?? []).forEach((i) => w.bag.push(bagItem(9 + w.bag.length, REWARD[i])));
  (o.worn ?? []).forEach((i, k) => w.worn.push(bagItem(k, REWARD[i])));
  const want = o.bagFree ?? 15;
  while (15 - w.bag.length > want) w.bag.push(bagItem(9 + w.bag.length, `杂物${w.bag.length}`));
  return w;
}

function envOf(w: World): ScriptEnv {
  const firstFree = () => { const used = new Set(w.bag.map((i) => i.slot)); for (let s = 9; s < 24; s++) if (!used.has(s)) return s; return -1; };
  return {
    status: () => ({ level: w.level, hp: 900, maxHp: 900, mp: 100, maxMp: 100, name: "连做侠" } as S2CStatus),
    inv: () => [...w.worn, ...w.bag],
    gold: () => w.gold,
    floor: () => 2000,
    pos: () => [10, 10],
    isBattle: () => false,
    isMoving: () => false,
    pets: () => [] as PetInfo[],
    partyCount: () => 1,
    nearbyNpcs: () => [],
    currentNpcWin: () => null as S2CNpcWindow | null,
    currentShopWin: () => null as S2CShopWindow | null,
    walkTo: () => {}, turn: () => {}, talk: () => {}, replyNpc: () => {}, replyShop: () => {}, useItem: () => {}, moveItem: () => {}, dropItem: () => {},
    useMagic: () => {}, pickUp: () => {}, petState: () => {}, petRide: () => {}, petRename: () => {}, dropPet: () => {}, returnHome: () => {},
    autoEncount: () => false, setAutoEncount: () => {}, setFlag: () => {}, setLockPet: () => {},
    quests: () => [...w.quests].map(([name, state]) => ({ name, state })),
    lastChat: () => w.last,
    log: (t) => { w.logs.push(t); },
    sendChat: (text) => {
      w.chats.push(text);
      let m = /^\/poolinfo (\d+)$/.exec(text);
      if (m) { if (w.poolReply) w.last = `【随身寄放】道具寄放 ${w.pool.length}/${w.poolMax} 件，宠物寄放 0/60 只。（#${m[1]}）`; return; }
      m = /^\/itemstore (.+)$/.exec(text);
      if (m) {
        const name = m[1].replace(/ /g, "");
        for (const it of [...w.bag]) {
          if (it.name.replace(/ /g, "") !== name) continue;
          if (w.pool.length >= w.poolMax) { w.last = `【随身寄放】寄放栏已经满了（${w.pool.length} / ${w.poolMax} 件）。`; return; }
          if (w.gold < 50) { w.last = "【随身寄放】寄放一件要 50 石币，你身上的石币不够。"; return; }
          w.bag.splice(w.bag.indexOf(it), 1);
          w.pool.push(it.name);
          w.gold -= 50;
        }
        return;
      }
      m = /^\/qwarp (99000(\d)) /.exec(text); // 洞窟的桩：第 i 个洞窟被「跑过」，做得完就把任务打 ✓、奖励放进道具栏
      if (m) {
        const i = Number(m[2]) - 1;
        w.stubRuns.push(QUEST[i]);
        if (w.stubDone[i]) {
          w.quests.set(QUEST[i] === "琉璃洞窟" ? "琉璃洞窟(一)" : QUEST[i] === "玄黄洞窟" ? "玄黄洞窟(一)" : QUEST[i], "已完成");
          const s = firstFree();
          if (s >= 0) w.bag.push(bagItem(s, REWARD[i]));
        }
      }
    },
  };
}

function runEngine(w: World, src: string, steps = 600) {
  const eng = new AssaScriptEngine(envOf(w));
  eng.start(src);
  for (let i = 0; i < steps && eng.running; i++) { eng.tick(w.clock); w.clock += 600; }
  assert.equal(eng.running, false, `脚本没有在 ${steps} 拍内结束：${eng.status}`);
  return eng;
}

const said = (w: World, key: string) => w.logs.some((l) => l.includes(key));
const lines = (w: World) => w.logs.join("\n");

// ---------------------------------------------------------------- 一、引擎：runscript

const SUB_A = "【9.9测试】子脚本甲";
const SUB_B = "【9.9测试】子脚本乙";
const SUB_DUP1 = "【9.9测试】重名一号";
const SUB_DUP2 = "【9.9测试】重名二号";
{
  const saved = { ...BUILTIN_SCRIPTS };
  // 子脚本和上一层用同名的标签、同名的 .err.，互不干扰；子脚本的 end 回到上一层；.end. 也会跑
  BUILTIN_SCRIPTS[SUB_A] = "print A开始\ngoto same\nlabel same\nprint A里的same\nlet shared=7\ncall sub\nend\nlabel sub\nprint A的子程序\nreturn\nlabel .end.\nprint A的收尾\nend\nlabel .err.\nprint A的错误\nend";
  BUILTIN_SCRIPTS[SUB_B] = "print B开始\nwaitmap 99999,1\nprint B不该走到\nend\nlabel .err.\nprint B自己的错误\nend";
  BUILTIN_SCRIPTS[SUB_DUP1] = "print 重名甲\nend";
  BUILTIN_SCRIPTS[SUB_DUP2] = "print 重名乙\nend";
  const parent = (body: string) => `print 上层开始\n${body}\nprint 上层继续 shared={shared}\nend\nlabel same\nprint 上层的same\nend\nlabel .err.\nprint 上层的错误\nend\nlabel .end.\nprint 上层的收尾\nend`;
  try {
    // 跑完回到 runscript 的下一行；标签不撞名；变量共用；子脚本的 .end. 在回去之前跑；上层的 .end. 最后才跑
    {
      const w = mkWorld();
      runEngine(w, parent(`runscript ${SUB_A}`));
      const t = lines(w);
      assert.deepEqual(w.logs.filter((l) => /上层|A开始|A里的|A的/.test(l)).map((l) => l.replace("[脚本] ", "")),
        ["上层开始", "A开始", "A里的same", "A的子程序", "A的收尾", "上层继续 shared=7", "上层的收尾"], `顺序不对：${t}`);
      assert.ok(!t.includes("上层的same") && !t.includes("A的错误"), "标签各管各的：A 里的 goto same 不会跳到上层的 same");
    }
    // 子脚本里的等待超时只跳它自己的 .err.，然后它 end 回到上层，上层接着往下
    {
      const w = mkWorld();
      runEngine(w, parent(`runscript ${SUB_B}\nprint 回来了`));
      assert.ok(said(w, "B自己的错误") && said(w, "回来了") && !said(w, "上层的错误") && !said(w, "B不该走到"), `子脚本超时：${lines(w)}`);
    }
    // 标题可以只写独一无二的一段；写不对（找不到、对上两套）直接停下说原因，不往下跑
    {
      const w = mkWorld();
      runEngine(w, parent("runscript 子脚本乙"));
      assert.ok(said(w, "B开始"), "只写一段标题也找得到");
    }
    for (const [bad, why] of [["没有这一套", "对上 0 套"], ["重名", "对上 2 套"], ["", "对上 0 套"]] as const) {
      const w = mkWorld();
      const eng = runEngine(w, parent(`runscript ${bad}\nprint 不该走到`));
      assert.ok(eng.status.includes(why) && !said(w, "不该走到") && !said(w, "上层继续"), `「${bad}」应停下：${eng.status}`);
    }
    // 嵌套：子脚本里再 runscript，层层回来；嵌套太深（自己调自己）直接停
    {
      BUILTIN_SCRIPTS["【9.9测试】套娃外"] = `print 外开始\nrunscript ${SUB_A}\nprint 外回来\nend`;
      const w = mkWorld();
      runEngine(w, parent("runscript 套娃外"));
      assert.deepEqual(w.logs.filter((l) => /外开始|A开始|外回来|上层继续/.test(l)).map((l) => l.replace("[脚本] ", "").replace(/ shared=.*/, "")), ["外开始", "A开始", "外回来", "上层继续"], lines(w));
      BUILTIN_SCRIPTS["【9.9测试】自己调自己"] = "print 转一圈\nrunscript 自己调自己\nend";
      const w2 = mkWorld();
      const eng = runEngine(w2, "runscript 自己调自己");
      assert.ok(eng.status.includes("嵌套太深"), eng.status);
    }
    // 手动停止：整个停下，不是只停子脚本；再开新脚本时从头来
    {
      const w = mkWorld();
      BUILTIN_SCRIPTS["【9.9测试】慢子脚本"] = "delay 600000\nend";
      const eng = new AssaScriptEngine(envOf(w));
      eng.start(parent("runscript 慢子脚本"));
      for (let i = 0; i < 5; i++) { eng.tick(w.clock); w.clock += 600; }
      assert.ok(eng.running && eng.status.includes("慢子脚本"), `状态行要写在跑哪一套：${eng.status}`);
      eng.stop();
      assert.equal(eng.running, false);
      eng.start("print 重新开始\nend");
      for (let i = 0; i < 5 && eng.running; i++) { eng.tick(w.clock); w.clock += 600; }
      assert.ok(said(w, "重新开始") && !said(w, "上层继续"), "停下后重新开始是干净的");
    }
  } finally {
    for (const k of Object.keys(BUILTIN_SCRIPTS)) if (!(k in saved)) delete BUILTIN_SCRIPTS[k];
  }
}

// ---------------------------------------------------------------- 二、引擎：itemstore / poolinfo

{
  // itemstore：只存点名的；名字对得上才存（= 要一模一样）；名字里有空格的也行；不记进 unstashbag 的清单
  const memo = new Map<string, string>();
  const w = mkWorld({ bagRewards: [0, 2, 3], bagFree: 8 });
  w.bag.push(bagItem(w.bag.length + 9, "地灵石"));
  const env = envOf(w);
  env.loadMemo = (k) => memo.get(k) ?? null;
  env.saveMemo = (k, v) => { memo.set(k, v); };
  const eng = new AssaScriptEngine(env);
  eng.start("itemstore =大地的羁绊[地]|=风的锁 [风]|=不存在的东西\ndelay 800\nunstashbag\ndelay 800\nitemstore 水的戒指\nprint 完成 {stash_left}\nend");
  for (let i = 0; i < 200 && eng.running; i++) { eng.tick(w.clock); w.clock += 600; }
  assert.deepEqual(w.chats.filter((c) => c.startsWith("/itemstore")), ["/itemstore 大地的羁绊[地]", "/itemstore 风的锁 [风]", "/itemstore 水的戒指[水]"], "只送点名的，写全名；没有的不送");
  assert.deepEqual(w.pool, ["大地的羁绊[地]", "风的锁 [风]", "水的戒指[水]"]);
  assert.ok(w.bag.some((i) => i.name === "地灵石") && w.bag.filter((i) => i.name.startsWith("杂物")).length === 4, "别的东西没动");
  assert.deepEqual(w.chats.filter((c) => c.startsWith("/itemfetch")), [], "unstashbag 不会把它们取回来（没有记进清单）");
  assert.ok(!memo.size || [...memo.values()].every((v) => v === "{}"), `没有记进脚本的寄放记录：${[...memo.values()]}`);
  // 对照：stashbag 存的会记，unstashbag 取得回来
  const w2 = mkWorld({ bagRewards: [0], bagFree: 10 });
  const env2 = envOf(w2);
  env2.loadMemo = () => null; env2.saveMemo = () => {};
  const e2 = new AssaScriptEngine(env2);
  e2.start("itemstore =大地的羁绊[地]\ndelay 800\nitemvar n,=大地的羁绊[地]\nprint 道具栏里 {n} 件\nend");
  for (let i = 0; i < 100 && e2.running; i++) { e2.tick(w2.clock); w2.clock += 600; }
  assert.ok(said(w2, "道具栏里 0 件"));
}
{
  // poolinfo：暗号对得上才算；没回话 4 秒后四个变量都是 -1；旧话（别的暗号）不算
  const w = mkWorld({ pool: ["甲", "乙", "丙"] });
  runEngine(w, "poolinfo\nprint 读到 {pool_items}/{pool_items_max} 宠 {pool_pets}/{pool_pets_max}\nend");
  assert.ok(said(w, "读到 3/30 宠 0/60"), lines(w));
  assert.deepEqual(w.chats, ["/poolinfo 1"]);
  const w2 = mkWorld({ poolReply: false });
  w2.last = "【随身寄放】道具寄放 9/30 件，宠物寄放 0/60 只。（#99）"; // 别的暗号的旧话：不算这一次的回答
  runEngine(w2, "poolinfo\nprint 旧话 {pool_items}\nend");
  assert.ok(said(w2, "旧话 -1"), `暗号对不上的旧话不能当回答：${lines(w2)}`);
  const w3 = mkWorld({ poolReply: false });
  runEngine(w3, "poolinfo\nprint 没回话 {pool_items} {pool_items_max} {pool_pets} {pool_pets_max}\nend");
  assert.ok(said(w3, "没回话 -1 -1 -1 -1"), lines(w3));
  // 同一次脚本里问两次：暗号递增，第二次不会读到第一次的回答
  const w4 = mkWorld({ pool: ["甲"] });
  const env4 = envOf(w4);
  const send4 = env4.sendChat;
  let n = 0;
  env4.sendChat = (t) => { if (t.startsWith("/poolinfo") && ++n === 2) w4.poolReply = false; send4(t); };
  const e4 = new AssaScriptEngine(env4);
  e4.start("poolinfo\nprint 第一次 {pool_items}\npoolinfo\nprint 第二次 {pool_items}\nend");
  for (let i = 0; i < 60 && e4.running; i++) { e4.tick(w4.clock); w4.clock += 600; }
  assert.ok(said(w4, "第一次 1") && said(w4, "第二次 -1"), `第二次没回话就是 -1，不能拿第一次的回答充数：${lines(w4)}`);
}

// ---------------------------------------------------------------- 三、连做脚本

/** 把四个洞窟的脚本换成桩跑一遍连做，再换回来 */
function runCombo(w: World, steps = 800) {
  const saved = CAVE_KEYS.map((k) => { const t = Object.keys(BUILTIN_SCRIPTS).find((x) => x.includes(k))!; assert.ok(t, `找不到洞窟脚本 ${k}`); return [t, BUILTIN_SCRIPTS[t]] as const; });
  saved.forEach(([t], i) => { BUILTIN_SCRIPTS[t] = `print 桩：${QUEST[i]}开始\nqwarp 99000${i + 1},0,0\ndelay 300\nend`; });
  try { return runEngine(w, BUILTIN_SCRIPTS[COMBO], steps); } finally { saved.forEach(([t, s]) => { BUILTIN_SCRIPTS[t] = s; }); }
}
const stubRuns = (w: World) => w.stubRuns.join("、");

// 0. 脚本里引用的四个洞窟脚本、任务名、奖励名都对得上真东西
{
  for (const k of CAVE_KEYS) assert.equal(Object.keys(BUILTIN_SCRIPTS).filter((t) => t.includes(k)).length, 1, `runscript 的关键字「${k}」要刚好对上一套内置脚本`);
  for (const k of CAVE_KEYS) assert.ok(BUILTIN_SCRIPTS[COMBO].includes(`runscript ${k}`), `连做要跑 ${k}`);
  const order = CAVE_KEYS.map((k) => BUILTIN_SCRIPTS[COMBO].indexOf(`runscript ${k}`));
  assert.deepEqual([...order].sort((a, b) => a - b), order, "顺序：琉璃 → 深红 → 玄黄 → 碧青");
  // 四个奖励的名字：连做脚本里写的、四套原脚本在完成时印的，是同一批
  const orig = (k: string) => BUILTIN_SCRIPTS[Object.keys(BUILTIN_SCRIPTS).find((t) => t.includes(k))!];
  assert.ok(orig(CAVE_KEYS[0]).includes("大地的羁绊") && orig(CAVE_KEYS[1]).includes("火的羽毛饰品") && orig(CAVE_KEYS[2]).includes("风的锁") && orig(CAVE_KEYS[3]).includes("水的戒指"));
  for (const r of REWARD) assert.ok(BUILTIN_SCRIPTS[COMBO].includes(`=${r}`), `连做脚本里要有奖励 ${r}（写全名，名字前 = 要一模一样）`);
  // 原来的四套还在、没被动过（标题没变、各自的完成判断还在）
  for (const [i, k] of CAVE_KEYS.entries()) assert.ok(orig(k).includes(`ifquest ${QUEST[i]},已完成,done`), `${k} 自己的脚本没动`);
  // 面板（2026-11-29 清单整理）：归在「核心任务」的「四大洞窟」里，只列连做这一套（四套单独的还在库里给连做调用，不列出来），排在漆黑洞窟之前；前置是成人礼；四个都做完才打 ✓
  const meta = taskMetaOf(COMBO)!;
  assert.equal(meta.id, "四大洞窟连做");
  const tree = groupScriptTree(Object.keys(BUILTIN_SCRIPTS)).find((g) => g.ver === "核心")!;
  const cat = tree.cats.find((c) => c.titles.includes(COMBO))!;
  assert.equal(cat.label, "四大洞窟");
  assert.deepEqual(cat.titles, [COMBO], "四大洞窟这一类只列连做");
  const ids = tree.cats.flatMap((c) => c.titles).map((t) => taskMetaOf(t)!.id);
  assert.ok(ids.indexOf("四大洞窟连做") < ids.indexOf("漆黑洞窟"), "排在漆黑洞窟之前");
  assert.deepEqual(missingPrereqs(COMBO, { quests: [] }), ["成人礼"]);
  assert.deepEqual(missingPrereqs(COMBO, { quests: [{ name: "成人礼", state: "已完成" }] }), []);
  const q = (...n: string[]) => n.map((name) => ({ name, state: "已完成" }));
  assert.equal(taskDone("四大洞窟连做", { quests: q("琉璃洞窟(一)", "深红洞窟", "玄黄洞窟(一)") }), false);
  assert.equal(taskDone("四大洞窟连做", { quests: q("琉璃洞窟(一)", "深红洞窟", "玄黄洞窟(一)", "碧青的洞窟") }), true);
}

// 1. 四个都没做：依次做完、奖励存进寄放、总结对
{
  const w = mkWorld({ bagFree: 5 });
  runCombo(w);
  assert.equal(stubRuns(w), QUEST.join("、"), `顺序：${lines(w)}`);
  assert.deepEqual(w.pool, REWARD, "四样奖励都存进寄放，顺序同洞窟");
  assert.ok(w.bag.every((i) => i.name.startsWith("杂物")), "道具栏里没有奖励了");
  assert.equal(w.gold, 10000 - 4 * 50, "每件 50 石币");
  const t = lines(w);
  for (const q of QUEST) assert.ok(t.includes(`${q}：这次做完的`), `总结：${q} 这次做的`);
  assert.ok(!t.includes("已经做过，跳过"));
  for (const r of REWARD) assert.ok(t.includes(`${r}：已存进随身寄放（存之前道具栏里 1 件）`), `总结：${r}`);
  assert.ok(t.includes("去漆黑洞窟 16 楼找考古家") && t.includes("守门人和人物转生看任务记录"), "提醒去漆黑洞窟前要取出来");
  assert.ok(!t.includes("没存进去") && !t.includes("停在「"));
  assert.deepEqual(w.chats.filter((c) => c.startsWith("/itemstore")), REWARD.map((r) => `/itemstore ${r}`));
  // 只存了奖励：寄放里没有别的
  assert.equal(w.pool.length, 4);
}

// 2. 中间某个已经做过：说一句跳过、不跑它；它留在道具栏里的奖励一并存进去
{
  const w = mkWorld({ done: [1], bagRewards: [1], bagFree: 6 });
  runCombo(w);
  assert.equal(stubRuns(w), "琉璃洞窟、玄黄洞窟、碧青的洞窟", "深红做过：跳过");
  assert.ok(said(w, "深红洞窟已经做过，跳过") && said(w, "深红洞窟：已经做过，跳过") && !said(w, "琉璃洞窟已经做过"));
  assert.deepEqual([...w.pool].sort(), [...REWARD].sort(), "四样都在寄放里（做过的那个洞窟留在道具栏里的奖励也存）");
  // 开头和结尾都做过的：只做中间两个
  const w2 = mkWorld({ done: [0, 3], bagRewards: [0, 3], bagFree: 8 });
  runCombo(w2);
  assert.equal(stubRuns(w2), "深红洞窟、玄黄洞窟");
  assert.equal(w2.pool.length, 4);
}

// 3. 四个都做过：不跑任何洞窟，只存放；奖励不在道具栏里（寄放里或穿着）就说不在、不动
{
  const w = mkWorld({ done: [0, 1, 2, 3], bagRewards: [0, 1, 2, 3], bagFree: 10 });
  runCombo(w);
  assert.equal(stubRuns(w), "", "一个都不跑");
  assert.equal(w.pool.length, 4);
  assert.equal((lines(w).match(/已经做过，跳过。/g) ?? []).length, 4, "四个都说一句跳过");
  // 做过、奖励穿在身上一件、寄放里已有一件、道具栏里两件：穿着的和已在寄放里的不碰
  const w2 = mkWorld({ done: [0, 1, 2, 3], bagRewards: [1, 3], worn: [0], pool: ["风的锁 [风]"], bagFree: 10 });
  runCombo(w2);
  const t = lines(w2);
  assert.deepEqual(w2.chats.filter((c) => c.startsWith("/itemstore")), ["/itemstore 火的羽毛饰品[火]", "/itemstore 水的戒指[水]"], "穿着的、已在寄放里的不发存放指令");
  assert.equal(w2.worn.length, 1, "穿着的没动");
  assert.ok(t.includes("大地的羁绊[地]：不在道具栏里（本来就在寄放里，或穿在身上，没有动）") && t.includes("风的锁 [风]：不在道具栏里"), t);
  assert.ok(t.includes("火的羽毛饰品[火]：已存进随身寄放") && t.includes("水的戒指[水]：已存进随身寄放"));
  // 四个都做过、奖励一件都不在道具栏里：什么都不存、不问寄放（没有东西要存就不查）
  const w3 = mkWorld({ done: [0, 1, 2, 3], worn: [0, 1, 2, 3] });
  runCombo(w3);
  assert.deepEqual(w3.chats, [], "没有发过任何指令（不问寄放、不存）");
  assert.equal(w3.worn.length, 4);
  assert.ok(lines(w3).includes("四个洞窟都完成了"));
}

// 4. 成人礼没做 / 等级不够 / 背包不够 / 寄放不够 / 石币不够：停下说清楚、什么都不做
{
  const nothing = (w: World, why: string) => {
    assert.equal(stubRuns(w), "", `${why}：一个洞窟都不该跑`);
    assert.deepEqual(w.chats.filter((c) => c.startsWith("/itemstore") || c.startsWith("/qwarp")), [], `${why}：什么都不存、不传送`);
    assert.ok(lines(w).includes("这次什么都没有做"), `${why}：说明什么都没做`);
  };
  const noAdult = mkWorld({ adult: false });
  runCombo(noAdult);
  assert.ok(said(noAdult, "还没完成「成人礼」")); nothing(noAdult, "成人礼没做");

  // 等级：玄黄要 70，其他 65
  const low = mkWorld({ level: 66 });
  runCombo(low);
  assert.ok(said(low, "没做过的洞窟里最高要 70 级")); nothing(low, "玄黄 70 级");
  const low65 = mkWorld({ level: 64, done: [2] });
  runCombo(low65);
  assert.ok(said(low65, "没做过的洞窟里最高要 65 级")); nothing(low65, "64 级");
  const ok70 = mkWorld({ level: 66, done: [2], bagFree: 5 });
  runCombo(ok70);
  assert.equal(stubRuns(ok70), "琉璃洞窟、深红洞窟、碧青的洞窟", "玄黄做过：66 级够做另外三个");
  const ok70b = mkWorld({ level: 70, bagFree: 5 });
  runCombo(ok70b);
  assert.equal(stubRuns(ok70b), QUEST.join("、"), "刚好 70 级可以");

  // 道具栏空位：四个都要做最多同时占 5 格
  const bag4 = mkWorld({ bagFree: 4 });
  runCombo(bag4);
  assert.ok(said(bag4, "最多同时占 5 格，现在只有 4 格空着")); nothing(bag4, "空位 4");
  const bag5 = mkWorld({ bagFree: 5 });
  runCombo(bag5);
  assert.equal(stubRuns(bag5), QUEST.join("、"), "空位 5 刚好够");
  // 只剩下碧青：2 格；只剩下深红：1 格；琉璃 + 深红：琉璃 2、深红 1+1 → 2；深红 + 玄黄：1、1+1 → 2；深红 + 玄黄 + 碧青：1、2、2+2 → 4；琉璃 + 玄黄 + 碧青：2、1+1、2+2 → 4
  for (const [done, need] of [[[0, 1, 2], 2], [[0, 2, 3], 1], [[2, 3], 2], [[0, 3], 2], [[0], 4], [[1], 4]] as const) {
    const lack = mkWorld({ done: [...done], bagFree: need - 1 });
    runCombo(lack);
    assert.ok(said(lack, `最多同时占 ${need} 格`), `做过 ${done.map((i) => QUEST[i])}：要 ${need} 格：${lines(lack)}`);
    nothing(lack, `空位 ${need - 1}`);
    const fit = mkWorld({ done: [...done], bagFree: need });
    runCombo(fit);
    assert.ok(!said(fit, "空位不够"), `做过 ${done.map((i) => QUEST[i])}：空位 ${need} 够用`);
  }

  // 随身寄放：要存的件数 = 要做的洞窟各 1 件 + 道具栏里已有的奖励
  const pool27 = mkWorld({ pool: Array(27).fill("占位"), bagFree: 5 });
  runCombo(pool27);
  assert.ok(said(pool27, "道具寄放 27/30 件，只剩 3 个空位，奖励要存 4 件")); nothing(pool27, "寄放 27/30");
  const pool26 = mkWorld({ pool: Array(26).fill("占位"), bagFree: 5 });
  runCombo(pool26);
  assert.equal(pool26.pool.length, 30, "寄放 26/30 刚好放得下 4 件");
  const poolDone = mkWorld({ done: [0, 1], bagRewards: [0, 1], pool: Array(28).fill("占位"), bagFree: 8 });
  runCombo(poolDone);
  assert.ok(said(poolDone, "奖励要存 4 件"), "做过的两个留在道具栏里的奖励也算：2 + 2 = 4");
  nothing(poolDone, "已有奖励也要算");
  const silent = mkWorld({ poolReply: false, bagFree: 5 });
  runCombo(silent);
  assert.ok(said(silent, "没能问到随身寄放")); nothing(silent, "寄放没回话");

  // 石币：每件 50
  const poor = mkWorld({ gold: 199, bagFree: 5 });
  runCombo(poor);
  assert.ok(said(poor, "石币不够：存 4 件奖励，每件寄放费 50 石币，共 200")); nothing(poor, "石币 199");
  const exact = mkWorld({ gold: 200, bagFree: 5 });
  runCombo(exact);
  assert.equal(exact.pool.length, 4);
  assert.equal(exact.gold, 0);

  // 几项一起不过：一次说完
  const many = mkWorld({ adult: false, level: 40, bagFree: 1, gold: 0, pool: Array(30).fill("占位") });
  runCombo(many);
  for (const k of ["「成人礼」", "最高要 70 级", "空位不够", "放不下", "石币不够"]) assert.ok(said(many, k), `一次说清：${k}`);
  assert.ok(said(many, "上面有 5 项没过")); nothing(many, "全不过");
}

// 5. 半路停在某个洞窟：不往下做、不存；说明停在哪；重跑从没做完的接着做，做完的不重做，奖励到最后一起存
{
  const w = mkWorld({ bagFree: 5, stubDone: [true, false, true, true] });
  runCombo(w);
  assert.equal(stubRuns(w), "琉璃洞窟、深红洞窟", "深红没做完：玄黄、碧青不做");
  assert.ok(said(w, "停在「深红洞窟」") && said(w, "重新运行，会从没做完的那个接着做"));
  assert.deepEqual(w.chats.filter((c) => c.startsWith("/itemstore")), [], "没做完就不存");
  assert.deepEqual(w.bag.filter((i) => REWARD.includes(i.name)).map((i) => i.name), [REWARD[0]], "琉璃的奖励还在道具栏里");
  // 重跑：深红这次做得完
  w.stubDone = [true, true, true, true]; w.stubRuns = []; w.logs = []; w.chats = [];
  runCombo(w);
  assert.equal(stubRuns(w), "深红洞窟、玄黄洞窟、碧青的洞窟", "琉璃做过：跳过");
  assert.ok(said(w, "琉璃洞窟已经做过，跳过"));
  assert.deepEqual([...w.pool].sort(), [...REWARD].sort(), "第一次留下的琉璃奖励也一起存了");
  // 停在最后一个
  const w4 = mkWorld({ bagFree: 5, stubDone: [true, true, true, false] });
  runCombo(w4);
  assert.ok(said(w4, "停在「碧青的洞窟」") && w4.pool.length === 0);
  // 停在第一个
  const w1 = mkWorld({ bagFree: 5, stubDone: [false, true, true, true] });
  runCombo(w1);
  assert.equal(stubRuns(w1), "琉璃洞窟");
  assert.ok(said(w1, "停在「琉璃洞窟」"));
}

// 6. 存放半路失败（寄放满了）：说哪几个没存进去，留在道具栏里，不丢东西；再跑只做存放
{
  const w = mkWorld({ bagFree: 5, pool: Array(26).fill("占位") });
  // 开跑后（检查通过之后）寄放被别的东西占掉 2 格：只放得下 2 件
  const env = envOf(w);
  const send = env.sendChat;
  let first = true;
  env.sendChat = (t) => { if (t.startsWith("/itemstore") && first) { first = false; w.poolMax = 28; } send(t); };
  const saved = CAVE_KEYS.map((k) => { const t = Object.keys(BUILTIN_SCRIPTS).find((x) => x.includes(k))!; return [t, BUILTIN_SCRIPTS[t]] as const; });
  saved.forEach(([t], i) => { BUILTIN_SCRIPTS[t] = `qwarp 99000${i + 1},0,0\ndelay 300\nend`; });
  try {
    const eng = new AssaScriptEngine(env);
    eng.start(BUILTIN_SCRIPTS[COMBO]);
    for (let i = 0; i < 800 && eng.running; i++) { eng.tick(w.clock); w.clock += 600; }
    assert.equal(eng.running, false);
  } finally { saved.forEach(([t, s]) => { BUILTIN_SCRIPTS[t] = s; }); }
  const t = lines(w);
  assert.equal(w.pool.length, 28, "寄放只收了 2 件");
  assert.ok(t.includes("大地的羁绊[地]：已存进随身寄放") && t.includes("火的羽毛饰品[火]：已存进随身寄放"));
  assert.ok(t.includes("风的锁 [风]：没存进去，还在道具栏里") && t.includes("水的戒指[水]：没存进去，还在道具栏里") && t.includes("有 2 件没存进去"), t);
  assert.deepEqual(w.bag.filter((i) => REWARD.includes(i.name)).map((i) => i.name), [REWARD[2], REWARD[3]], "没存进去的留在道具栏里");
  // 腾出位置后重跑：四个都做过，只存放
  w.poolMax = 30; w.stubRuns = []; w.logs = []; w.chats = [];
  runCombo(w);
  assert.equal(stubRuns(w), "");
  assert.equal(w.pool.length, 30);
  assert.ok(w.bag.every((i) => !REWARD.includes(i.name)));
}

// 7. 连做脚本自己不碰 ASSA 开关（检查不过时什么设定都不能改）、不含 GM 指令
{
  const w = mkWorld({ adult: false });
  const env = envOf(w);
  const flags: string[] = [];
  env.setFlag = (k) => { flags.push(k); };
  const eng = new AssaScriptEngine(env);
  eng.start(BUILTIN_SCRIPTS[COMBO]);
  for (let i = 0; i < 100 && eng.running; i++) { eng.tick(w.clock); w.clock += 600; }
  assert.deepEqual(flags, [], "检查不过时不改任何设定");
  assert.ok(!/^say /m.test(BUILTIN_SCRIPTS[COMBO]), "连做脚本本身不 say 任何指令");
}

// 连做实机暴露的两处（2026-11-29）：
{
  // 1) 碧青打深蓝色石头：人物战败后服务端悄悄关掉原地遇敌、不通知客户端，脚本的 eo 以为还开着就永远等下去。
  //    现在每隔十轮先关再开一次；人物倒下两次就停下说明。
  const blue = BUILTIN_SCRIPTS[Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith("【1.82四大】碧青的洞窟"))!];
  const i = blue.indexOf("label stone_eo"), j = blue.indexOf("label stone_ok");
  const seg = blue.slice(i, j).split("\n").filter((l) => l && !l.startsWith(";"));
  // （2026-11-29 审查 A5：背包满了停下说明，不再死等）
  assert.deepEqual(seg, ["label stone_eo", "check 战败次数,>=,2,stone_dead", "ifitem 空位,<,1,stone_full", "set 赶路逃跑,0", "heal 80", "inc stone_n", "if stone_n,<,10,stone_go", "let stone_n=0", "stopeo",
    "label stone_go", "eo", "delay 3000", "goto stone_loop",
    "label stone_full", "stopeo", "set 赶路逃跑,1",
    "print 背包满了：深蓝色石头掉了也装不进去，再打下去是白打。整理背包（存进随身寄放、丢掉不要的）后重跑，会接着做。", "beep", "end",
    "label stone_dead", "stopeo", "set 赶路逃跑,1",
    "print 人物已经倒下两次了，深蓝色石头这里打不过：带上战宠、叫上分身或练强一点再来。重跑会接着做。", "beep", "end"]);
  // 2) 玄黄：宠物栏里有布鲁顿时威尔不派任务，连做开跑前就要说，不要跑到玄黄才停
  const combo = BUILTIN_SCRIPTS[COMBO];
  assert.ok(/^ifpet 布鲁顿,<,1,bld_ok$/m.test(combo) && combo.indexOf("ifpet 布鲁顿") < combo.indexOf("runscript 琉璃洞窟"), "布鲁顿的检查在开跑前");
  assert.ok(/^if d3,=,1,bld_ok$/m.test(combo), "玄黄做过了就不查布鲁顿");
}

console.log("PASS caves4.test.ts (runscript / itemstore / poolinfo 引擎指令；四大洞窟连做：检查、顺序、跳过、半路停下、收尾存放)");
