// ASSA (.asc) 外挂脚本引擎端到端测试（重点覆盖 2.5 任务跑图脚本、24H 大厅补给、变量/子程序/条件跳转）
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS as RAW_SCRIPTS, expandSnippets, SHARED_SNIPPETS, toServerDir, type ScriptEnv, type NearbyNpc } from "../src/assascript.ts";
import { readFileSync } from "node:fs";
import { MOVE, routeTo } from "../src/field.ts";
import type { InvItem, PetInfo, S2CNpcWindow, S2CShopWindow, S2CStatus } from "../src/proto.gen.ts";

// 内置脚本用共用片段（call @boss_on 这类，client/src/scripts/snippets.ts）：下面的检查一律对「展开后」的脚本做（同引擎开跑、面板导出的内容）
const BUILTIN_SCRIPTS: Record<string, string> = Object.fromEntries(Object.entries(RAW_SCRIPTS).map(([k, v]) => [k, expandSnippets(v).text]));

interface MockState {
  floor: number;
  x: number;
  y: number;
  gold: number;
  eo: boolean;
  battle: boolean;
  moving: boolean;
  inv: InvItem[];
  pets: PetInfo[];
  npcs: NearbyNpc[];
  npcWin: S2CNpcWindow | null;
  shopWin: S2CShopWindow | null;
  chats: string[];
  logs: string[];
  replies: { seq: number; button: number; data: string }[];
  shopReplies: string[]; // 商店窗口回传的 data（买「序号|个数」、卖「背包格位|个数」、离开 "0" / "3"）
  usedItems: number[];
  flags: Record<string, boolean>;
  lockPet: string;
}

/** 测试用的游戏状态：没写的栏位用预设（渔村 2000 (10,10)、空背包、没宠物、没窗口） */
function mkState(o: Partial<MockState> = {}): MockState {
  return {
    floor: 2000, x: 10, y: 10, gold: 0, eo: false, battle: false, moving: false,
    inv: [], pets: [], npcs: [], npcWin: null, shopWin: null,
    chats: [], logs: [], replies: [], shopReplies: [], usedItems: [], flags: {}, lockPet: "",
    ...o,
  };
}

function makeEnv(st: MockState): ScriptEnv {
  return {
    status: () => ({ level: 35, hp: 400, maxHp: 500, mp: 80, maxMp: 100, name: "测试侠" } as S2CStatus),
    inv: () => st.inv,
    gold: () => st.gold,
    floor: () => st.floor,
    pos: () => [st.x, st.y],
    isBattle: () => st.battle,
    isMoving: () => st.moving,
    pets: () => st.pets,
    partyCount: () => 1,
    nearbyNpcs: () => st.npcs,
    currentNpcWin: () => st.npcWin,
    currentShopWin: () => st.shopWin,
    walkTo: (x, y) => { st.x = x; st.y = y; st.moving = false; },
    turn: () => {},
    talk: () => {},
    replyNpc: (win, button, data) => { st.replies.push({ seq: win.seq, button, data }); st.npcWin = null; },
    replyShop: (_w, data) => { st.shopReplies.push(data); st.shopWin = null; },
    useItem: (slot) => { st.usedItems.push(slot); },
    moveItem: () => {},
    dropItem: () => {},
    useMagic: () => {},
    pickUp: () => {},
    petState: () => {},
    petRide: () => {},
    petRename: () => {},
    dropPet: () => {},
    returnHome: () => { st.floor = 2000; st.x = 64; st.y = 64; },
    autoEncount: () => st.eo,
    setAutoEncount: (on) => { st.eo = on; },
    setFlag: (k, on) => { st.flags[k] = on; },
    setLockPet: (name) => { st.lockPet = name; },
    sendChat: (text) => {
      st.chats.push(text);
      const m = /^\/qwarp\s+(\d+)\s+(\d+)\s+(\d+)/.exec(text);
      if (m) {
        st.floor = Number(m[1]);
        st.x = Number(m[2]);
        st.y = Number(m[3]);
      }
    },
    log: (t) => { st.logs.push(t); },
  };
}

function runTicks(eng: AssaScriptEngine, steps = 40) {
  let now = 1_000_000;
  for (let i = 0; i < steps && eng.running; i++) {
    eng.tick(now);
    now += 600;
  }
}

// 1b. 测试 P1-06 回归：iffight 战斗跳转、战斗耗时暂停等待计时器、无错误标签超时即停不穿透
{
  const st = mkState({ battle: true });
  const eng = new AssaScriptEngine(makeEnv(st));
  eng.start(`iffight in_fight\nprint FAILED\nend\nlabel in_fight\nprint JUMPED_IN_FIGHT\nend`);
  eng.tick(1000);
  st.battle = false;
  eng.tick(1200);
  eng.stop("done");
  assert.ok(st.logs.some((l) => l.includes("JUMPED_IN_FIGHT")), "iffight 应在战斗中正常跳转到指定标签");
  assert.ok(!st.logs.some((l) => l.includes("FAILED")), "iffight 跳转后不应落入普通分支");

  // 战斗期间暂停 waitdlg 超时时钟，战斗 10 秒出来后窗口 2 秒内到达仍算成功
  const st2 = mkState();
  const eng2 = new AssaScriptEngine(makeEnv(st2));
  eng2.start(`waitdlg *OK*,0,3\nprint GOT_DLG\nend`);
  eng2.tick(1000); // deadline = 4000
  st2.battle = true;
  eng2.tick(2000); // battle starts at 2000
  eng2.tick(12000); // 10 seconds in battle
  st2.battle = false;
  eng2.tick(12500); // battle ended, dt=10500 -> deadline shifted to 14500!
  st2.npcWin = { t: "NpcWindow", id: 1, kind: "msg", buttons: 1, seq: 1, text: "OK" };
  eng2.tick(13000);
  eng2.stop("done");
  assert.ok(st2.logs.some((l) => l.includes("GOT_DLG")), "战斗耗时不应吃掉 waitdlg 超时时间");

  // 无错误标签时超时必须停止脚本，绝不静默穿透打印假成功
  const st3 = mkState();
  const eng3 = new AssaScriptEngine(makeEnv(st3));
  eng3.start(`waitdlg *NEVER*,0,1\nprint FAKE_SUCCESS\nend`);
  eng3.tick(1000);
  eng3.tick(3000);
  assert.equal(eng3.running, false, "未定义错误标签的等待超时应立即停止脚本");
  assert.ok(!st3.logs.some((l) => l.includes("FAKE_SUCCESS")), "超时后不应静默穿透执行后续行");
}

// 4. 测试自定义复杂任务脚本：变量运算 + call/return 子程序 + useitem + 条件分支
{
  const st = mkState({ x: 60, y: 60, gold: 100000, inv: [{ slot: 9, id: 1237, name: "大片的肉" } as InvItem], pets: [{ slot: 0, name: "利则诺顿", level: 20, state: "battle" } as PetInfo] });
  const script = `
let sum=0
label loop
if sum,>=,3,finish
call step_sub
goto loop
label step_sub
inc sum,1
return
label finish
useitem 大片的肉,0
set 自动战斗,1
lockpet 扬奇洛斯
print 任务子程序完成
end
`;
  const eng = new AssaScriptEngine(makeEnv(st));
  eng.start(script);
  runTicks(eng, 40);
  eng.stop("done");
  assert.deepEqual(st.usedItems, [9], "useitem 应精准使用背包第 9 格大片的肉");
  assert.equal(st.flags["自动战斗"], true, "set 自动战斗,1 应生效");
  assert.equal(st.lockPet, "扬奇洛斯", "lockpet 应正确锁定宠物名");
  assert.ok(st.logs.some((l) => l.includes("任务子程序完成")));
}

// 6. 测试范围坐标(矩形/半径)、通配符、ifstone/chmap、保留标签 .err. & .end.
{
  const st = mkState({ floor: 3000, x: 18, y: 22, gold: 8888 });
  const script = `
dim x,5
let x = x * 2
if x,=,10,ok_math
print math_fail
end
label ok_math
ifstone >=,5000,ok_stone
print stone_fail
end
label ok_stone
ifpos 15..20,20..25,ok_rect
print rect_fail
end
label ok_rect
ifpos 20,20,3,ok_rad
print rad_fail
end
label ok_rad
waitmap 9999,1
print should_not_reach
end
label .err.
print caught_err
end
label .end.
print caught_end
`;
  const eng = new AssaScriptEngine(makeEnv(st));
  eng.start(script);
  runTicks(eng, 20);
  assert.ok(st.logs.some((l) => l.includes("caught_err")), "waitmap 超时无显式错跳时应触发 .err. 保留标签");
  assert.ok(st.logs.some((l) => l.includes("caught_end")), "脚本正常结束前应触发 .end. 保留标签");
  assert.ok(!st.logs.some((l) => l.includes("fail") || l.includes("should_not_reach")), "所有范围与条件判断应精准命中");
}

// 7. 弥生与日美子的友谊端到端仿真（真实多页 ExChangeMan 按钮状态机 + 跨区续跑 + 持有任务道具续跑）+ 防误放弃陷阱
{
  const BtnOK = 1, BtnNo = 8, BtnYesNo = 12;
  const YH = "弥生与日美子的友谊";
  const N = "【1.82红利】弥生与日美子的友谊 (渔村↔萨村全自动)";

  interface SimOpts {
    hometown?: number; // 记录点（SP）：0萨村 1渔村 2加加 3卡村
    items?: string[];
    quests?: Record<string, "进行中" | "已完成">; // 任务日志（jobdaily 的 NOWEV / ENDEV）
  }

  // 照 gamedata/npc/sainasu/event/event02_1（弥生）、event02_2（日美子）：ACCEPT 要 NOWEV=2 且带着信物；REQUEST 要还没做过、看记录点 SP；做完（ENDEV=2）只寒暄
  function runYayoiSim(opts: SimOpts = {}) {
    const src = BUILTIN_SCRIPTS[N];
    assert.ok(src, `内置脚本不存在: ${N}`);
    const st = mkState({ floor: 3000, x: 50, y: 50, inv: (opts.items ?? []).map((nm, i) => ({ slot: 9 + i, id: 9000 + i, name: nm } as InvItem)) });
    const hometown = opts.hometown ?? 1;
    const questState: Record<string, "进行中" | "已完成"> = { ...(opts.quests ?? {}) };
    const talked: string[] = [];
    const NPCS: Record<number, NearbyNpc[]> = {
      2000: [{ id: 1, name: "弥生", x: 55, y: 92, kind: "npc" }],
      1000: [{ id: 4, name: "日美子", x: 57, y: 124, kind: "npc" }],
    };
    const hasItem = (name: string) => st.inv.some((it) => it.name.includes(name));
    const addItem = (name: string) => st.inv.push({ slot: 9 + st.inv.length, id: 8000 + st.inv.length, name } as InvItem);
    const delItem = (name: string) => { st.inv = st.inv.filter((it) => it.name !== name); };
    let dlgQueue: { buttons: number; text: string; onYes?: () => void }[] = [];
    let onYes: (() => void) | undefined;
    const pushWin = () => {
      const next = dlgQueue.shift();
      st.npcWin = next ? { t: "NpcWindow", id: 1, kind: "message", buttons: next.buttons, seq: 1, text: next.text } : null;
      onYes = next?.onYes;
    };
    const env = makeEnv(st);
    env.nearbyNpcs = () => NPCS[st.floor] ?? [];
    env.quests = () => Object.entries(questState).map(([name, state]) => ({ name, state }));
    env.talk = (id) => {
      const npc = (NPCS[st.floor] ?? []).find((n) => n.id === id);
      if (!npc) return;
      talked.push(`${st.floor}:${npc.name}`);
      dlgQueue = [];
      if (npc.name === "弥生") {
        if (questState[YH] === "进行中" && hasItem("仙尼亚的花")) {
          dlgQueue.push({ buttons: BtnYesNo, text: "咦？这是住在萨姆吉尔的日美子要你交给我的吗？", onYes: () => { delItem("仙尼亚的花"); addItem("不可思议的贝壳"); questState[YH] = "已完成"; } });
          dlgQueue.push({ buttons: BtnOK, text: "谢谢你、这个贝壳送你作为谢礼。" });
        } else if (!questState[YH] && (hometown === 1 || hometown === 2)) {
          dlgQueue.push({ buttons: BtnYesNo, text: "有点事情想拜托你，不知你愿不愿意听我说呢？", onYes: () => { addItem("不可思议的贝壳"); questState[YH] = "进行中"; } });
          dlgQueue.push({ buttons: BtnOK, text: "希望你能帮我把这个贝壳交给住在萨姆吉尔的日美子。" });
        } // 其余只冒泡"你好啊！"，不弹窗
      } else if (npc.name === "日美子") {
        if (questState[YH] === "进行中" && hasItem("不可思议的贝壳")) {
          dlgQueue.push({ buttons: BtnYesNo, text: "咦？这是玛丽娜斯的弥生要给我的吗？", onYes: () => { delItem("不可思议的贝壳"); addItem("仙尼亚的花"); questState[YH] = "已完成"; } });
          dlgQueue.push({ buttons: BtnOK, text: "谢谢你、这朵花作为谢礼。" });
        } else if (!questState[YH] && (hometown === 0 || hometown === 3)) {
          dlgQueue.push({ buttons: BtnYesNo, text: "有些事情想拜托你，不知你愿不愿意听我说呢？", onYes: () => { addItem("仙尼亚的花"); questState[YH] = "进行中"; } });
          dlgQueue.push({ buttons: BtnOK, text: "我希望你能帮我把这朵花交给住在玛丽娜斯的弥生。" });
        }
      }
      pushWin();
    };
    env.replyNpc = (_win, button) => {
      if (button === 4) onYes?.();
      pushWin();
    };

    const eng = new AssaScriptEngine(env);
    eng.start(src);
    let now = 50000;
    for (let i = 0; i < 600 && eng.running; i++) { now += 250; eng.tick(now); }
    eng.stop("done");
    return { logs: st.logs, talked, hasItem };
  }

  // 全部 4 种情况（渔村SP=1 / 萨村SP=0 / 持贝壳在加加村中断续跑 / 持花在加加村中断续跑）+ 已完成 + 身上有别的任务的贝壳
  const r1 = runYayoiSim({ hometown: 1 });
  assert.ok(r1.hasItem("仙尼亚的花") && r1.logs.some((l) => l.includes("已完成")), "记录点在渔村：弥生给贝壳 → 交日美子 → 拿到花，任务完成");
  const r2 = runYayoiSim({ hometown: 0 });
  assert.ok(r2.hasItem("不可思议的贝壳") && r2.logs.some((l) => l.includes("已完成")), "记录点在萨村：弥生不派 → 日美子给花 → 交弥生 → 拿到贝壳");
  const r3 = runYayoiSim({ hometown: 1, items: ["不可思议的贝壳"], quests: { [YH]: "进行中" } });
  assert.ok(r3.hasItem("仙尼亚的花") && !r3.talked.includes("2000:弥生"), "进行中、带着贝壳续跑：不回去找弥生，直接交日美子");
  const r4 = runYayoiSim({ hometown: 0, items: ["仙尼亚的花"], quests: { [YH]: "进行中" } });
  assert.ok(r4.hasItem("不可思议的贝壳") && !r4.talked.includes("1000:日美子"), "进行中、带着花续跑：不回去找日美子，直接交弥生");
  const r5 = runYayoiSim({ hometown: 1, quests: { [YH]: "已完成" } });
  assert.ok(r5.talked.length === 0 && r5.logs.some((l) => l.includes("已完成")), "已经做完：不再找任何人，直接报完成");
  // 别的任务给的贝壳不算这个任务的进度：还没接时照记录点正常领任务，不会把贝壳当成要交给日美子的信物
  const r6 = runYayoiSim({ hometown: 0, items: ["不可思议的贝壳"] });
  assert.ok(r6.talked.includes("1000:日美子") && r6.logs.some((l) => l.includes("已完成")), "身上有别的任务的贝壳：照记录点从日美子领花，送去给弥生");

  // dlgauto 放弃任务陷阱保护：遇到「是不是不太可能把那个贝壳送到…」时必须点 NO(8) 而非 YES(4)
  {
    const st = mkState({ x: 55, y: 93, npcWin: { t: "NpcWindow", id: 1, kind: "message", buttons: BtnYesNo, seq: 99, text: "是不是不太可能把那个贝壳送到萨姆吉尔的日美子所住的地方啊？" } });
    const eng = new AssaScriptEngine(makeEnv(st));
    eng.start("dlgauto YES,3,.err.\nend");
    let t = 1000;
    for (let i = 0; i < 15 && eng.running; i++) { t += 250; eng.tick(t); }
    assert.equal(st.replies[0]?.button, BtnNo, "dlgauto 遇到放弃任务确认弹窗时必须点 NO(8)，绝不能误点 YES(4) 放弃任务！");
  }

  // 1.82–2.5 的任务脚本和 3.0 以后的「【x.0指引】」阶段指引维持精确数量；3.0–4.0 的行动脚本（「【3.0任务】」「【4.0任务】」，
  // 一个任务一个档 scripts/v30/、scripts/v40/，有多少套看各任务写了没有）不写死数量，改由 scripts3040.test.ts 做结构性检查
  assert.equal(Object.keys(BUILTIN_SCRIPTS).filter((k) => !/^【\d+(?:\.\d+)?(?:指引|任务)】/.test(k)).length, 32, "内置 1.82-2.5 任务脚本应有 32 套（2.5 加了漆黑洞窟·宠物转生；萨姆吉尔首饰与龙王任务合成一套；玛蕾菲雅养成只剩一套「一条龙」；1.82 加了「四大洞窟连做」）");
  assert.equal(Object.keys(BUILTIN_SCRIPTS).filter((k) => k.startsWith("【3.0指引】")).length, 10, "3.0 八个任务（水城爱情故事分 A / B，含地城古瓜）加捉迷藏的里奥，各一套阶段指引");
  assert.equal(Object.keys(BUILTIN_SCRIPTS).filter((k) => k.startsWith("【4.0指引】")).length, 8, "4.0 八个任务（含讦谯龙任务）各一套阶段指引");
}

// 7a. 商店窗口回传值（照 shop.ts / shop.go）：离开只有选单回 "3"，买 / 卖 / 寄放 / 取回清单都回 "0"；
//     buy 回「清单第几项|个数」，sell 回「背包格位|个数」（shopSell 认格位，不是清单序号）
{
  const shopWin = (mode: string, items: { name: string; slot: number }[] = []) =>
    ({ t: "ShopWindow", id: 1, seq: 1, mode, title: "", msg: "", main: "", items } as unknown as S2CShopWindow);
  const run = (src: string, win: S2CShopWindow) => {
    const st = mkState({ shopWin: win });
    const eng = new AssaScriptEngine(makeEnv(st));
    eng.start(src);
    runTicks(eng, 5);
    if (eng.running) eng.stop("done");
    return st.shopReplies;
  };
  assert.deepEqual(run("button 离开\nend", shopWin("menu")), ["3"], "选单的离开回 3（关窗）");
  for (const mode of ["buy", "sell", "pool", "draw"]) {
    assert.deepEqual(run("button 离开\nend", shopWin(mode)), ["0"], `${mode} 清单的离开回 0（回选单），不能回 3`);
    assert.deepEqual(run("button exit\nend", shopWin(mode)), ["0"], `${mode} 清单 button exit 也回 0`);
  }
  assert.deepEqual(run("button 买\nend", shopWin("menu")), ["1"]);
  assert.deepEqual(run("button 卖\nend", shopWin("menu")), ["2"]);
  const goods = [{ name: "大片的肉", slot: 0 }, { name: "生命力回复药（100）", slot: 1 }];
  assert.deepEqual(run("buy 回复药,3\nend", shopWin("buy", goods)), ["2|3"], "buy 名字：清单第几项|个数");
  const bag = [{ name: "晒干的鱼", slot: 12 }, { name: "石头", slot: 15 }];
  assert.deepEqual(run("sell 石头,2\nend", shopWin("sell", bag)), ["15|2"], "sell 名字：回背包格位 15，不是清单序号 2");
  assert.deepEqual(run("sell 1\nend", shopWin("sell", bag)), ["12|1"], "sell 数字 = 清单第几项，回那一项的背包格位");
  assert.deepEqual(run("sell 不存在\nend", shopWin("sell", bag)), [], "清单里没有就不卖");
}

// 7a2. 手动暂停超过等待秒数，续跑不能判超时（暂停和战斗共用一个顺延）；停在 pause 时可以直接停止
{
  const st = mkState();
  const eng = new AssaScriptEngine(makeEnv(st));
  eng.start("waitmap 1000,5,fail\nprint ARRIVED\nend\nlabel fail\nprint TIMEOUT\nend");
  eng.tick(1000); // 期限 6000
  eng.pause();
  for (let t = 1500; t <= 30000; t += 500) eng.tick(t); // 暂停 29 秒
  eng.resume();
  eng.tick(30500);
  eng.tick(31000);
  assert.ok(eng.running && !st.logs.some((l) => l.includes("TIMEOUT")), "暂停的时间不算：续跑后还在等切图");
  st.floor = 1000;
  eng.tick(31500);
  assert.ok(st.logs.some((l) => l.includes("ARRIVED")), "续跑后照常等到切图");
  // 没暂停照样会超时（顺延只算暂停那段）
  const st2 = mkState();
  const eng2 = new AssaScriptEngine(makeEnv(st2));
  eng2.start("waitmap 1000,5,fail\nprint ARRIVED\nend\nlabel fail\nprint TIMEOUT\nend");
  eng2.tick(1000);
  eng2.pause();
  eng2.tick(2000);
  eng2.resume();
  for (let t = 2500; t <= 8000 && eng2.running; t += 500) eng2.tick(t);
  assert.ok(st2.logs.some((l) => l.includes("TIMEOUT")), "暂停 1 秒只顺延 1 秒，之后照样超时");

  // pause 交宠确认：不想做就直接停，后面那行不会跑
  const st3 = mkState();
  const eng3 = new AssaScriptEngine(makeEnv(st3));
  eng3.start("pause 要把宠物交给博士\nprint GIVE\nend");
  eng3.tick(1000);
  assert.ok(eng3.running && eng3.paused, "pause 停住");
  eng3.stop();
  for (let t = 1500; t < 3000; t += 300) eng3.tick(t);
  assert.ok(!eng3.running && !eng3.paused && !st3.logs.some((l) => l.includes("GIVE")), "停在 pause 时停止：不再往下跑");
}

// 7a3. 断线重连跳 .log.：走到一半的旧状态要清掉，.log. 后第一个 walkpos 不能马上判超时
{
  const st = mkState({ x: 5, y: 5 });
  const env = makeEnv(st);
  env.walkTo = () => {}; // 走不动（断线中）
  const eng = new AssaScriptEngine(env);
  eng.start("label .log.\nwalkpos 30,30\nprint ARRIVED\nend\nlabel .err.\nprint ERR\nend");
  eng.tick(1000);
  eng.tick(1200); // 记下位置 (5,5)、期限 16200
  eng.onReconnect(); // 20 秒后才重连，人还在 (5,5)
  eng.tick(21000);
  eng.tick(21200);
  assert.ok(eng.running && !st.logs.some((l) => l.includes("ERR")), "重连后第一个 walkpos 要重新计时，不能用断线前的期限判超时");
  st.x = 30; st.y = 30;
  eng.tick(21400);
  assert.ok(st.logs.some((l) => l.includes("ARRIVED")));
}

// 7a4. heal 遇到 ASSA 面板的战后连补还在吃：先等它补完，不同时吃
{
  let hp = 100, busy = true;
  const used: number[] = [];
  const st = mkState({ inv: [{ slot: 9, id: 1237, name: "大片的肉", memo: "耐久力回复 90", usable: true, flags: 0 } as InvItem] });
  const env = makeEnv(st);
  env.status = () => ({ level: 50, hp, maxHp: 500, mp: 0, maxMp: 100, name: "测试侠" } as S2CStatus);
  env.useItem = (slot) => { used.push(slot); hp = 500; };
  env.healBusy = () => busy;
  const eng = new AssaScriptEngine(env);
  eng.start("heal 80\nprint DONE\nend");
  for (let t = 1000; t < 3000; t += 200) eng.tick(t);
  assert.ok(eng.healing && used.length === 0, "面板连补中：脚本的 heal 先不吃");
  busy = false;
  for (let t = 3000; t < 5000 && eng.running; t += 200) eng.tick(t);
  assert.deepEqual(used, [9], "连补完了才吃一块");
  assert.ok(st.logs.some((l) => l.includes("DONE")) && !eng.healing);
}

// 7a5. say 的 GM 斜杠指令不送（只记一笔）；玩家自己能用的照送。本专案删掉的指令（bank、gm、petskill……）不再有作用
{
  const st = mkState();
  const eng = new AssaScriptEngine(makeEnv(st));
  eng.start("say /warp 1 2 3\nsay /clone full\nsay 你好\ngm /warp 1 2 3\nbank 存,1000\nrecyclepet 1\nend");
  runTicks(eng, 10);
  assert.deepEqual(st.chats, ["/clone full", "你好"], "GM 指令不送、删掉的指令不送任何东西");
  assert.ok(st.logs.some((l) => l.includes("不送 GM 指令")), "跳过 GM 指令要记一笔");
}

// 7a6. 玛蕾菲雅脚本（一条龙）用到的引擎指令（2026-11-28，v25mm.ts）：道具名精确比对（=项链）、useitem / chpet 目标写宠物名、
//      ifpet 成长点 / 经验满 / 出战、petvar、check 战宠血% / 人物血%、talk 宠:名字、set 只打 / 宠物残血防御（文字开关）、petinfo
{
  const mm = (o: Partial<PetInfo> = {}) => ({ slot: 2, name: "玛蕾菲雅", level: 30, state: "rest", hp: 100, maxHp: 200, exp: 50, nextExp: 100,
    ext: { alloc: [30, 26, 40, 22] } as PetInfo["ext"], ...o } as PetInfo);
  const item = (slot: number, name: string) => ({ slot, id: 1, name, pile: 1 } as InvItem);
  const run = (src: string, st: MockState, tweak?: (env: ScriptEnv) => void, ticks = 30) => {
    const env = makeEnv(st);
    tweak?.(env);
    const eng = new AssaScriptEngine(env);
    eng.start(src);
    runTicks(eng, ticks);
    if (eng.running) eng.stop("done");
    return st;
  };
  const said = (st: MockState, kw: string) => st.logs.some((l) => l.includes(kw));

  // 精确比对：「=项链」只认「项链」，不认「地灵项链」；不带 = 的还是包含比对
  {
    const st = mkState({ inv: [item(9, "地灵项链")] });
    run("ifitem =项链,>=,1,yes\nifitem 项链,>=,1,part\nprint NONE\nend\nlabel yes\nprint EXACT\nend\nlabel part\nprint PART\nend", st);
    assert.ok(said(st, "PART") && !said(st, "EXACT"), "「=项链」不该把「地灵项链」算进去，包含比对照旧");
    const st2 = mkState({ inv: [item(9, "地灵项链"), item(10, "项链")] });
    run("ifitem =项链,>=,1,yes\nprint NONE\nend\nlabel yes\nprint EXACT\nend", st2);
    assert.ok(said(st2, "EXACT"), "背包里有一模一样名字的「项链」就算有");
  }

  // useitem 道具,宠名：目标是宠物栏里这只宠物的「栏位 + 1」；没有这只宠物就不用掉道具
  {
    const st = mkState({ inv: [item(9, "项链")], pets: [{ slot: 0, name: "乌力", level: 5, state: "battle" } as PetInfo, mm()] });
    const used: [number, number][] = [];
    run("useitem =项链,玛蕾菲雅\nend", st, (env) => { env.useItem = (s, t) => { used.push([s, t]); }; });
    assert.deepEqual(used, [[9, 3]], "玛蕾菲雅在第 3 格（slot 2）：目标是 3");
    const st2 = mkState({ inv: [item(9, "项链")], pets: [{ slot: 0, name: "乌力", level: 5, state: "battle" } as PetInfo] });
    const used2: number[] = [];
    run("useitem =项链,玛蕾菲雅\nend", st2, (env) => { env.useItem = (s) => { used2.push(s); }; });
    assert.deepEqual(used2, [], "宠物栏里没有玛蕾菲雅：不使用道具");
    assert.ok(said(st2, "没有「玛蕾菲雅」"), "要说一声");
    const used3: [number, number][] = [];
    run("useitem =项链,2\nend", st, (env) => { env.useItem = (s, t) => { used3.push([s, t]); }; });
    assert.deepEqual(used3, [[9, 2]], "写数字照旧当目标编号");
  }

  // chpet 宠名,模式
  {
    const st = mkState({ pets: [{ slot: 0, name: "乌力", level: 5, state: "battle" } as PetInfo, mm()] });
    const calls: string[] = [];
    run("chpet 玛蕾菲雅,1\nchpet 玛蕾菲雅,0\nchpet 玛蕾菲雅,3\nchpet 没有的宠,1\nend", st, (env) => { env.petState = (s, m) => { calls.push(`${s}:${m}`); }; });
    assert.deepEqual(calls, ["2:battle", "2:rest", "2:standby"], "chpet 宠名：按名字找栏位；找不到的什么都不做");
  }

  // ifpet 成长点 / 经验满 / 出战
  {
    const pets = [mm({ state: "battle", exp: 150 })];
    const yes = (cond: string, ps: PetInfo[] = pets) => {
      const st = mkState({ pets: ps });
      run(`ifpet ${cond},Y
print N
end
label Y
print Y
end`, st);
      return said(st, "Y") && !said(st, "N");
    };
    assert.ok(yes("成长点:玛蕾菲雅.耐,>=,40"), "成长点 耐 = 40");
    assert.ok(!yes("成长点:玛蕾菲雅.腕,>,26"), "腕 26 不大于 26");
    assert.ok(yes("成长点:玛蕾菲雅.合,=,118"), "合计 30+26+40+22 = 118");
    assert.ok(yes("成长点:玛蕾菲雅,=,118"), "不写项也是合计");
    assert.ok(yes("成长点:不存在.体,<,50"), "没有这只宠物回 -1");
    assert.ok(yes("经验满:玛蕾菲雅,>=,1"), "经验 150 ≥ 升级所需 100：满了");
    assert.ok(!yes("经验满:玛蕾菲雅,>=,1", [mm({ exp: 99 })]), "经验 99 < 100：没满");
    assert.ok(yes("出战:玛蕾菲雅,>=,1"), "出战中");
    assert.ok(!yes("出战:玛蕾菲雅,>=,1", [mm()]), "休息中不算出战");
  }

  // petvar + let 算术：前后两次读数的差
  {
    const pets = [mm({ state: "battle" })];
    const st = mkState({ pets });
    run("petvar a0,玛蕾菲雅,合\npetvar lv,玛蕾菲雅,等级\npetvar hp,玛蕾菲雅,血%\npetvar none,不存在,合\nlet d=a0-lv\nif d,=,88,Y\nprint BAD\nend\nlabel Y\nif hp,=,50,Y2\nprint BAD2\nend\nlabel Y2\nif none,=,-1,Y3\nprint BAD3\nend\nlabel Y3\nprint GOOD\nend", st);
    assert.ok(said(st, "GOOD") && !said(st, "BAD"), `petvar：合计 118、等级 30、血 50%、没有的宠物 -1（${st.logs.join("/")}）`);
  }

  // check 战宠血% / 人物血%
  {
    const st = mkState({ pets: [mm({ state: "battle", hp: 60, maxHp: 200 })] });
    run("check 战宠血%,<,50,Y\nprint BAD\nend\nlabel Y\ncheck 人物血%,>=,80,Y2\nprint BAD2\nend\nlabel Y2\nprint GOOD\nend", st);
    assert.ok(said(st, "GOOD"), `战宠血 30% < 50；人物血 400/500 = 80%（${st.logs.join("/")}）`);
    const st2 = mkState({ pets: [mm({ state: "rest", hp: 1, maxHp: 200 })] });
    run("check 战宠血%,<,50,Y\nprint NOPE\nend\nlabel Y\nprint LOW\nend", st2);
    assert.ok(said(st2, "LOW"), "没有出战宠物算 0%");
  }

  // talk 宠:名字：只找地上的宠物（kind pet），不会把同名 NPC 当成她；没有「宠:」时不找宠物
  {
    const talked: number[] = [];
    const st = mkState({ x: 10, y: 10, npcs: [{ id: 5, name: "玛蕾菲雅", x: 10, y: 11, kind: "npc" }, { id: 6, name: "玛蕾菲雅", x: 11, y: 10, kind: "pet" }] });
    run("talk 宠:玛蕾菲雅\nend", st, (env) => { env.talk = (id) => { talked.push(id); }; });
    assert.deepEqual(talked, [6], "talk 宠: 找地上的宠物");
    const talked2: number[] = [];
    const st2 = mkState({ x: 10, y: 10, npcs: [{ id: 6, name: "玛蕾菲雅", x: 11, y: 10, kind: "pet" }] });
    run("talk 玛蕾菲雅\nend", st2, (env) => { env.talk = (id) => { talked2.push(id); }; });
    assert.deepEqual(talked2, [], "不写「宠:」就只找 NPC，不会去跟地上的宠物说话");
  }

  // set 只打 / 宠物残血防御：文字开关交给 env.setText，写 0 就是关；petinfo 把成长率写进脚本日志
  {
    const texts: [string, string][] = [];
    const st = mkState({ pets: [mm()] });
    run("set 只打,地灵兽\nset 只打,0\nset 宠物残血防御,50\nset 宠物残血防御,0\nlet cap=2\nset 敌人上限,cap\nset 宠物血线停遇敌,60\nset 自动战斗,1\npetinfo 玛蕾菲雅\npetinfo 不存在\nend", st, (env) => { env.setText = (k, v) => { texts.push([k, v]); }; });
    assert.deepEqual(texts, [["只打", "地灵兽"], ["只打", ""], ["宠物残血防御", "50"], ["宠物残血防御", "0"], ["敌人上限", "2"], ["宠物血线停遇敌", "60"]], "文字开关的值（数字可以是变量）");
    assert.equal(st.flags["自动战斗"], true, "数字开关照旧走 setFlag");
    assert.ok(said(st, "成长率 体 30　腕 26　耐 40　敏 22（合计 118"), "petinfo 写出成长率与合计");
    assert.ok(said(st, "没有「不存在」"), "petinfo 没有这只宠物要说");
  }
}

// 7b. check 原地遇敌：ASSA 安全设置关掉原地遇敌后，抓宠等候圈要能发现（漆黑抓守护兽会暂停等玩家补给）
{
  const st = mkState({ floor: 32012, x: 30, y: 12 });
  const eng = new AssaScriptEngine(makeEnv(st));
  eng.start("eo\nlabel w\ncheck 原地遇敌,=,0,off\ndelay 500\ngoto w\nlabel off\nprint EO_OFF\nend");
  let now = 1000;
  for (let i = 0; i < 6; i++) { eng.tick(now); now += 600; }
  assert.ok(eng.running && !st.logs.some((l) => l.includes("EO_OFF")), "原地遇敌开着时应继续等");
  st.eo = false; // 安全设置把它关了
  for (let i = 0; i < 4 && eng.running; i++) { eng.tick(now); now += 600; }
  assert.ok(st.logs.some((l) => l.includes("EO_OFF")), "原地遇敌被关掉后 check 原地遇敌,=,0 应跳走");
}

// 7b2. 人物战败后服务端悄悄关掉原地遇敌、不通知客户端（fight.go endMember）：客户端还以为开着。
//      脚本里 check 原地遇敌 要读出「其实关了」，eo 要先关再开（不然不会再送 /eo on，人站着不遇敌，脚本要空等一个多小时）
{
  let lost = 0;
  const st = mkState({ floor: 32012, x: 30, y: 12 });
  const env = makeEnv(st);
  env.lostCount = () => lost;
  const sent: boolean[] = [];
  const set0 = env.setAutoEncount;
  env.setAutoEncount = (on) => { sent.push(on); set0(on); };
  const eng = new AssaScriptEngine(env);
  eng.start("eo\nlabel w\ncheck 原地遇敌,=,0,off\ndelay 500\ngoto w\nlabel off\nprint EO_OFF\neo\nprint EO_BACK\nend");
  let now = 1000;
  for (let i = 0; i < 6; i++) { eng.tick(now); now += 600; }
  assert.deepEqual(sent, [true], "开跑：只开一次");
  assert.ok(eng.running && !st.logs.some((l) => l.includes("EO_OFF")), "没战败过：原地遇敌开着，照常等");
  lost = 1; // 战败了；服务端关了原地遇敌，客户端 st.eo 还是 true
  for (let i = 0; i < 6 && eng.running; i++) { eng.tick(now); now += 600; }
  assert.ok(st.logs.some((l) => l.includes("EO_OFF")), "战败之后 check 原地遇敌 读出已经关了");
  assert.deepEqual(sent, [true, false, true], `eo 先关再开，把两边对齐：${sent}`);
  assert.ok(st.logs.some((l) => l.includes("EO_BACK")) && !eng.running, "之后照常往下跑");
}

// 7c. talk 名字：名字完全一样的优先，「强恩」不要找成旁边的「强恩的妻子」
{
  const st = mkState({ floor: 20607, x: 69, y: 5, npcs: [
      { id: 1, name: "强恩的妻子", x: 68, y: 5, kind: "npc" },
      { id: 2, name: "强恩", x: 70, y: 5, kind: "npc" },
      { id: 3, name: "吉德的儿子", x: 69, y: 6, kind: "npc" },
    ] });
  const env = makeEnv(st);
  const talked: number[] = [];
  env.talk = (id) => { talked.push(id); };
  const eng = new AssaScriptEngine(env);
  eng.start("talk 强恩\ndelay 300\ntalk 吉德\nend");
  let now = 1000;
  for (let i = 0; i < 6 && eng.running; i++) { eng.tick(now); now += 400; }
  assert.equal(talked[0], 2, "talk 强恩 应该找名字完全一样的强恩，不是强恩的妻子");
  assert.equal(talked[1], 3, "没有完全同名的就找名字里有这几个字的（吉德 → 吉德的儿子）");
}

// 7d. 文字设定变量：let 奖励=问我 / 浦鲁德，if 用 = / != 比对，右边可用 | 列几个说法；数字设定照旧
{
  const st = mkState();
  const run = (src: string) => {
    st.logs = [];
    const eng = new AssaScriptEngine(makeEnv(st));
    eng.start(src);
    runTicks(eng, 20);
    eng.stop("done");
    return st.logs.join("\n");
  };
  const PICK = "if 奖励,=,1|利诺恩,p1\nif 奖励,=,5|浦鲁德|布鲁顿|黄人龙,p5\nif 奖励,!=,问我,unk\nprint ASK\nend\nlabel p1\nprint P1\nend\nlabel p5\nprint P5\nend\nlabel unk\nprint UNKNOWN\nend";
  assert.ok(run(`let 奖励=问我\n${PICK}`).includes("ASK"), "奖励=问我 应走到问玩家那一步");
  assert.ok(run(`let 奖励=黄人龙\n${PICK}`).includes("P5"), "奖励=黄人龙 应对上 | 列出的说法之一");
  assert.ok(run(`let 奖励=5\n${PICK}`).includes("P5"), "数字设定 5 也要对得上 5|浦鲁德|…");
  assert.ok(run(`let 奖励=1\n${PICK}`).includes("P1"), "数字设定 1 → 利诺恩");
  assert.ok(run(`let 奖励=乱填\n${PICK}`).includes("UNKNOWN"), "看不懂的设定不能当成某个选项，要退回问玩家");
  // 原有的数字变量与算式不受影响
  assert.ok(run("dim x,5\nlet x = x * 2\nlet y=x\nif y,=,10,ok\nprint BAD\nend\nlabel ok\nprint OK10\nend").includes("OK10"), "数字变量、算式、变量互相赋值照旧");
  assert.ok(run("let a=问我\nlet b=a\nif b,=,问我,ok\nprint BAD\nend\nlabel ok\nprint COPY\nend").includes("COPY"), "文字变量赋给另一个变量要带着文字");
}

// 7e. waituser：停下来等玩家自己在对话框里选；对话框出现过又关掉才接着跑，点「续跑」也行。pause 提示：只认「续跑」
{
  const st = mkState();
  const eng = new AssaScriptEngine(makeEnv(st));
  eng.start("print BEFORE\nwaituser 请自己跟想选的那位兄弟说话，交出结晶\nprint AFTER\nend");
  let now = 1000;
  for (let i = 0; i < 10; i++) { eng.tick(now); now += 300; }
  assert.ok(eng.running && eng.paused, "waituser 应让脚本停下来（暂停状态，点续跑也能继续）");
  assert.ok(eng.status.includes("请自己跟想选的那位兄弟说话，交出结晶"), "状态行要显示完整提示（提示里的逗号不能被截掉）");
  assert.ok(!st.logs.some((l) => l.includes("AFTER")), "玩家还没操作，不能往下跑");
  assert.equal(st.replies.length, 0, "waituser 期间脚本不能替玩家按任何对话框按钮");
  // 玩家跟 NPC 说话：窗口出现
  st.npcWin = { t: "NpcWindow", id: 7, kind: "msg", buttons: 12, seq: 1, text: "愿意接受我的洗礼吗？" };
  for (let i = 0; i < 5; i++) { eng.tick(now); now += 300; }
  assert.ok(eng.paused && !st.logs.some((l) => l.includes("AFTER")), "对话框开着时继续等");
  assert.equal(st.replies.length, 0, "对话框开着时脚本也不能替玩家按");
  // 换页之间短暂没有窗口（< 1 秒）不算关掉
  st.npcWin = null;
  eng.tick(now); now += 300;
  st.npcWin = { t: "NpcWindow", id: 7, kind: "msg", buttons: 1, seq: 2, text: "我把首饰给你。" };
  eng.tick(now); now += 300;
  assert.ok(eng.paused, "多页对话换页的空档不应被当成关掉");
  st.npcWin = null;
  for (let i = 0; i < 8 && eng.running; i++) { eng.tick(now); now += 300; }
  assert.ok(st.logs.some((l) => l.includes("AFTER")), "对话框关掉 1 秒后应自动接着跑");

  // 点「续跑」也能接着跑（不用开对话框）
  const st2: MockState = { ...st, npcWin: null, logs: [], replies: [] };
  const eng2 = new AssaScriptEngine(makeEnv(st2));
  eng2.start("waituser 自己选\nprint AFTER2\nend");
  eng2.tick(1000); eng2.tick(1300);
  assert.ok(eng2.paused, "waituser 停住");
  eng2.resume();
  eng2.tick(1600); eng2.tick(1900);
  assert.ok(st2.logs.some((l) => l.includes("AFTER2")), "点续跑后应接着跑");

  // pause 提示：要玩家点头才做的事（交宠、花钱），开关对话框都不算，只认「续跑」
  const st3: MockState = { ...st, npcWin: null, logs: [], replies: [] };
  const eng3 = new AssaScriptEngine(makeEnv(st3));
  eng3.start("pause 要把一只鲁尼帖斯交给博士\nprint GIVE\nend");
  let t3 = 1000;
  eng3.tick(t3); t3 += 300;
  assert.ok(eng3.paused && eng3.status.includes("要把一只鲁尼帖斯交给博士"), "pause 提示文字要显示在状态行");
  st3.npcWin = { t: "NpcWindow", id: 1, kind: "msg", buttons: 1, seq: 1, text: "随便聊聊" };
  eng3.tick(t3); t3 += 300;
  st3.npcWin = null;
  for (let i = 0; i < 8; i++) { eng3.tick(t3); t3 += 300; }
  assert.ok(!st3.logs.some((l) => l.includes("GIVE")), "pause 不因为对话框开关就继续");
  eng3.resume();
  eng3.tick(t3); t3 += 300;
  assert.ok(st3.logs.some((l) => l.includes("GIVE")), "pause 点续跑后才继续");
  for (const e of [eng, eng2, eng3]) if (e.running) e.stop("done");
}

// 7f. doffitem 名字,件数：只丢前几件（哥亚山选呼拔拔时把 2 个贝壳丢到剩 1 个）
{
  const st = mkState({ inv: [{ slot: 9, id: 2414, name: "不可思议的贝壳" } as InvItem, { slot: 10, id: 2414, name: "不可思议的贝壳" } as InvItem] });
  const env = makeEnv(st);
  const dropped: number[] = [];
  env.dropItem = (slot) => { dropped.push(slot); st.inv = st.inv.filter((it) => it.slot !== slot); };
  const eng = new AssaScriptEngine(env);
  eng.start("doffitem 不可思议的贝壳,1\nend");
  runTicks(eng, 5);
  if (eng.running) eng.stop("done");
  assert.deepEqual(dropped, [9], "doffitem 名字,1 只丢一件");
  const eng2 = new AssaScriptEngine(env);
  st.inv.push({ slot: 11, id: 2414, name: "不可思议的贝壳" } as InvItem);
  dropped.length = 0;
  eng2.start("doffitem 不可思议的贝壳\nend");
  runTicks(eng2, 5);
  if (eng2.running) eng2.stop("done");
  assert.equal(dropped.length, 2, "不写件数照旧全部丢掉");
}

// 7g. 五兄弟之谜：默认「问我」走到大厅停下来、不替玩家挑兄弟；填了设定就照填的找
{
  const N = "【1.82支线】五兄弟之谜全自动 (吉诺接任务→五层答题→奇洛斯→打布鲁德→领兄弟信物与分身)";
  const base = BUILTIN_SCRIPTS[N];
  assert.ok(base && /^let 奖励=问我$/m.test(base), "五兄弟脚本开头要有 let 奖励=问我 的设定");
  const BROS = [["奇洛斯", 20], ["利诺恩", 23], ["浦洛斯", 26], ["吉诺", 29], ["浦鲁德", 32]] as const;
  const sim = (src: string) => {
    const st = mkState({ floor: 31706, x: 14, y: 5, inv: [{ slot: 9, id: 2517, name: "智慧的结晶" } as InvItem], npcs: BROS.map(([name, x], i) => ({ id: 100 + i, name, x, y: 4, kind: "npc" })) });
    let quest = "进行中";
    const talked: string[] = [];
    const env = makeEnv(st);
    env.quests = () => [{ name: "五兄弟之谜", state: quest }];
    env.talk = (id) => {
      const n = st.npcs.find((o) => o.id === id);
      if (!n) return;
      talked.push(n.name);
      st.npcWin = { t: "NpcWindow", id, kind: "msg", buttons: 12, seq: 1, text: `我是${n.name}。愿意接受我的洗礼吗？` };
    };
    env.replyNpc = (_w, b) => { if (b === 4) { quest = "已完成"; st.inv = []; } st.npcWin = null; };
    const eng = new AssaScriptEngine(env);
    eng.start(src);
    let now = 1000;
    for (let i = 0; i < 80 && eng.running && !eng.paused; i++) { eng.tick(now); now += 300; }
    return { st, eng, talked, setQuest: (q: string) => { quest = q; }, now };
  };
  const ask = sim(base);
  assert.ok(ask.eng.running && ask.eng.paused, "默认问我：到了大厅要停下来");
  assert.equal(ask.talked.length, 0, "默认问我：脚本不能自己找任何一位兄弟说话");
  assert.ok(ask.eng.status.includes("等你自己选"), "状态行提示玩家自己选");
  assert.ok(ask.st.logs.some((l) => l.includes("只能选一位")), "要说明只能选一位");
  // 玩家自己去找浦洛斯：对话框出现 → 玩家按“是” → 关掉；脚本接着把人送回地面
  let now = ask.now;
  ask.st.npcWin = { t: "NpcWindow", id: 102, kind: "msg", buttons: 12, seq: 1, text: "我是浦洛斯。" };
  ask.eng.tick(now); now += 300;
  ask.st.npcWin = null; ask.setQuest("已完成");
  for (let i = 0; i < 100 && ask.eng.running; i++) { ask.eng.tick(now); now += 300; }
  assert.equal(ask.talked.length, 0, "玩家选完后脚本也不会再去找兄弟");
  assert.ok(ask.st.logs.some((l) => l.includes("已完成")), "玩家选完、对话框关掉后脚本接着收尾");

  const pre = sim(base.replace(/^let 奖励=问我$/m, "let 奖励=布鲁顿"));
  assert.deepEqual(pre.talked, ["浦鲁德"], "填了 奖励=布鲁顿 就直接找浦鲁德");
  const pre2 = sim(base.replace(/^let 奖励=问我$/m, "let 奖励=1"));
  assert.deepEqual(pre2.talked, ["利诺恩"], "填了 奖励=1 就直接找利诺恩");
  for (const r of [ask, pre, pre2]) if (r.eng.running) r.eng.stop("done");
}

// 7h4. turn：脚本的方向要换成服务端的方向再送（上 = 服务端 3 (0,-1)、右 = 5、下 = 7、左 = 1）
{
  const st = mkState({ floor: 1000 });
  const env = makeEnv(st);
  const sent: number[] = [];
  env.turn = (d) => { sent.push(d); };
  const eng = new AssaScriptEngine(env);
  eng.start("turn 上\nturn 右\nturn 下\nturn 左\nturn 右上\nend");
  runTicks(eng, 10);
  assert.deepEqual(sent.map((d) => MOVE[d]), [[0, -1], [1, 0], [0, 1], [-1, 0], [1, -1]], "turn 上/右/下/左/右上 要朝对的方向");
  assert.equal(toServerDir(4), 3);
}

// 7h2. check 读 ASSA 开关（getFlag）；四宝玉打宝珠时打开「自动清包」，打完恢复成脚本开始时的设定
{
  const mk = (clean0: boolean) => {
    const st = mkState({ floor: 6000, x: 58, y: 45, inv: ["结晶石", "地的宝珠", "水的宝珠", "火的宝珠"].map((name, i) => ({ slot: 9 + i, id: 3000 + i, name } as InvItem)), flags: { 自动清包: clean0 } });
    const env = makeEnv(st);
    env.getFlag = (k) => st.flags[k];
    env.quests = () => [{ name: "四宝玉之谜", state: "进行中" }];
    env.status = () => ({ level: 130, hp: 700, maxHp: 800, mp: 80, maxMp: 100, name: "测试侠" } as S2CStatus); // 学者要 60 级以上
    return { st, env };
  };
  // check 自动清包,=,1 认得开关；不认得的开关当 0
  {
    const { st, env } = mk(true);
    const eng = new AssaScriptEngine(env);
    eng.start("check 自动清包,=,1,on\nprint OFF\nend\nlabel on\ncheck 不存在的开关,=,0,ok\nprint BAD\nend\nlabel ok\nprint ON\nend");
    runTicks(eng, 10);
    assert.ok(st.logs.some((l) => l.includes("ON")) && !st.logs.some((l) => l.includes("BAD") || l.includes("OFF")), "check 要读到自动清包开着；不认得的开关当 0");
  }
  const N = Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith("【1.82支线】四宝玉之谜"))!;
  for (const clean0 of [false, true]) {
    const { st, env } = mk(clean0);
    const eng = new AssaScriptEngine(env);
    eng.start(BUILTIN_SCRIPTS[N]);
    let now = 1000, sawOn = false;
    for (let i = 0; i < 60 && eng.running; i++) {
      eng.tick(now); now += 600;
      if (st.floor === 400 && st.flags["自动清包"]) sawOn = true;
      if (i === 40) st.inv.push({ slot: 13, id: 3010, name: "风的宝玉" } as InvItem); // 打到风的宝玉
      if (st.logs.some((l) => l.includes("四颗宝玉都到手了"))) break;
    }
    assert.ok(sawOn, "打风的宝玉时要打开自动清包");
    assert.ok(st.logs.some((l) => l.includes("四颗宝玉都到手了")), "四颗齐了要回去交");
    for (let i = 0; i < 3 && eng.running; i++) { eng.tick(now); now += 600; }
    assert.equal(st.flags["自动清包"], clean0, `打完宝珠要把自动清包恢复成原本的${clean0 ? "开" : "关"}`);
    if (eng.running) eng.stop("done");
  }
}

// 7h. 其他「替玩家做有得失的选择」的内置脚本：开头都要有设定，默认问我（停下来）
{
  const NEED: [string, RegExp][] = [
    ["【1.82红利】龙穴之谜全自动", /^let 奖励=问我$/m],
    ["【1.82红利】哥亚山小猪传情任务", /^let 宠物=问我$/m],
    ["【1.82支线】小猪爱情故事", /^let 矿石=问我$/m],
    ["【1.82红利】恐龙博士", /^let 交宠=问我$/m],
    ["【1.82红利】卡坦双任务", /^let 交宠=问我$/m],
  ];
  for (const [prefix, re] of NEED) {
    const name = Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith(prefix));
    assert.ok(name, `找不到脚本 ${prefix}`);
    const src = BUILTIN_SCRIPTS[name!];
    assert.ok(re.test(src), `${prefix}: 开头要有默认「问我」的设定`);
    assert.ok(/^(waituser|pause) /m.test(src), `${prefix}: 设定是「问我」时要停下来（waituser / pause 提示）`);
  }
  // 龙穴之谜默认不能直接 talk 某一条龙
  const dragon = BUILTIN_SCRIPTS[Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith("【1.82红利】龙穴之谜全自动"))!];
  const st = mkState({ floor: 20807, x: 13, y: 35, inv: ["疾速的龙的玉", "刚气的龙的玉", "钢格的龙的玉", "龙的魅力之笛"].map((name, i) => ({ slot: 9 + i, id: 9000 + i, name } as InvItem)), npcs: [["疾速龙", 7, 8], ["刚气龙", 23, 6], ["钢格龙", 41, 14]].map(([name, x, y], i) => ({ id: 200 + i, name: String(name), x: Number(x), y: Number(y), kind: "npc" })) });
  const env = makeEnv(st);
  const talked: string[] = [];
  env.talk = (id) => { talked.push(st.npcs.find((n) => n.id === id)?.name ?? "?"); };
  env.quests = () => [{ name: "龙穴之谜", state: "进行中" }];
  const eng = new AssaScriptEngine(env);
  eng.start(dragon);
  let now = 1000;
  for (let i = 0; i < 80 && eng.running && !eng.paused; i++) { eng.tick(now); now += 300; }
  assert.ok(eng.paused && talked.length === 0, "龙穴之谜默认问我：到 7 楼停下来，不替玩家挑龙");
  eng.stop("done");
}

// 7i. heal：补到血线（先放补血精灵，没有或气不够就吃肉；出战宠也补）；ifnpc：看得到 NPC 才跳
{
  let hp = 100, petHp = 50;
  const used: string[] = [];
  const st = mkState({ inv: [{ slot: 9, id: 1237, name: "大片的肉", memo: "耐久力回复 90", usable: true, flags: 0 } as InvItem], pets: [{ slot: 0, name: "乌力", level: 20, state: "battle", hp: petHp, maxHp: 200 } as PetInfo], npcs: [{ id: 5, name: "里昂蛙王", x: 7, y: 9, kind: "npc" }] });
  const env = makeEnv(st);
  env.status = () => ({ level: 50, hp, maxHp: 500, mp: 0, maxMp: 100, name: "测试侠" } as S2CStatus);
  env.useItem = (_slot, target) => { used.push(`meat:${target}`); if (target === 0) hp = Math.min(500, hp + 150); else st.pets[0].hp = Math.min(200, st.pets[0].hp + 150); };
  const eng = new AssaScriptEngine(env);
  eng.start("heal 80\nifnpc 里昂蛙王,seen\nprint NOPE\nend\nlabel seen\nprint SEEN\nend");
  runTicks(eng, 30);
  if (eng.running) eng.stop("done");
  assert.ok(hp >= 400, `heal 应把人物补到 80% 以上（现在 ${hp}）`);
  assert.ok(st.pets[0].hp >= 160, "heal 也要补出战宠");
  assert.ok(used.includes("meat:1"), "宠物用肉的目标是宠物栏 +1");
  assert.ok(st.logs.some((l) => l.includes("SEEN")), "ifnpc 看得到就跳");
}

// 7i2. heal：出战宠、骑宠上一场倒下（服务端放回休息、血剩 1，骑宠落马）→ 出战宠叫回来出战再补满，骑宠照样补（之后的 ride 才不会骑上 1 滴血的）；
//      平常自己放休息的宠物（血没剩 1）不动
{
  const st = mkState({ pets: [
    { slot: 0, name: "格鲁西斯", level: 30, state: "ride", hp: 299, maxHp: 299, rideable: true } as PetInfo,
    { slot: 1, name: "邦奇诺", level: 30, state: "battle", hp: 334, maxHp: 334 } as PetInfo,
    { slot: 2, name: "乌力", level: 30, state: "rest", hp: 50, maxHp: 300 } as PetInfo,
  ], inv: [{ slot: 1, id: 29902, name: "新手滋润铠", magicFunc: "MAGIC_OtherRecovery", magicMp: 0, magicField: 2, magicOption: "260", magic: "滋润的精灵 Lv3" } as InvItem] });
  const env = makeEnv(st);
  env.status = () => ({ level: 30, hp: 162, maxHp: 162, mp: 0, maxMp: 100, name: "测试侠" } as S2CStatus);
  const healed: number[] = [];
  env.useMagic = (_slot, target) => { healed.push(target); const p = st.pets[target - 1]; p.hp = Math.min(p.maxHp, p.hp + 260); };
  env.petState = (slot, s) => { st.pets[slot].state = s; };
  const eng = new AssaScriptEngine(env);
  eng.start("delay 300\nheal 100\nprint DONE\nend");
  let now = 1_000_000;
  eng.tick(now); now += 600;
  // 打输了：两只都倒下
  st.pets[0].state = "rest"; st.pets[0].hp = 1;
  st.pets[1].state = "rest"; st.pets[1].hp = 1;
  for (let i = 0; i < 40 && eng.running; i++) { eng.tick(now); now += 600; }
  assert.ok(st.logs.some((l) => l.includes("DONE")), "heal 要跑完");
  assert.equal(st.pets[1].state, "battle", "倒下的出战宠要叫回来出战");
  assert.equal(st.pets[1].hp, 334, "倒下的出战宠要补满");
  assert.equal(st.pets[0].hp, 299, "落马的骑宠也要补满");
  assert.equal(st.pets[2].hp, 50, "自己放休息的宠物不补");
  assert.ok(!healed.includes(3));
}

// 7j. 黑蛙王：打之前叫 5 人分身队；打输就补血、解散、重建 5 人队再打，打赢收回分身接着做
{
  const N = Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith("【2.5主线】精灵王·黑蛙王与玛蕾菲雅全自动"))!;
  let party = 1, fights = 0, battle = false, battleLeft = 0, hp = 500;
  const st = mkState({ floor: 30605, x: 7, inv: [{ slot: 9, id: 9001, name: "黑蛙王的金珠" } as InvItem, { slot: 10, id: 1237, name: "大片的肉", memo: "耐久力回复 300", usable: true, flags: 0 } as InvItem], npcs: [{ id: 5, name: "里昂蛙王", x: 7, y: 9, kind: "npc" }] });
  const env = makeEnv(st);
  const order: string[] = [];
  env.partyCount = () => party;
  env.isBattle = () => battle;
  env.status = () => ({ level: 90, hp, maxHp: 500, mp: 0, maxMp: 100, name: "测试侠" } as S2CStatus);
  env.useItem = () => { hp = 500; order.push("heal"); };
  env.quests = () => [{ name: "精灵王任务", state: "进行中" }, { name: "成人礼", state: "已完成" }];
  env.sendChat = (t) => {
    st.chats.push(t);
    if (t === "/clone full") { party = 5; order.push("full"); }
    if (t === "/clone clear") { party = 1; order.push("clear"); }
  };
  env.talk = (id) => {
    if (id !== 5 || st.floor !== 30605) { st.npcWin = null; return; }
    st.npcWin = { t: "NpcWindow", id, kind: "msg", buttons: 12, seq: 1, text: "该死的人类，偷了我的东西还敢回来？" };
  };
  env.replyNpc = (_w, b) => {
    st.npcWin = null;
    if (b !== 4) return;
    fights++;
    order.push(`fight(party=${party})`);
    battle = true; battleLeft = 3;
  };
  const eng = new AssaScriptEngine(env);
  eng.start(BUILTIN_SCRIPTS[N]);
  let now = 1000;
  for (let i = 0; i < 400 && eng.running && fights < 2; i++) {
    if (battle && --battleLeft <= 0) {
      battle = false;
      if (fights === 1) hp = 1; // 第一场打输：留在原地 HP 1
      else { st.floor = 30607; st.x = 7; st.y = 11; st.npcs = []; } // 第二场打赢：送到 30607
    }
    eng.tick(now); now += 300;
  }
  for (let i = 0; i < 40 && eng.running; i++) {
    if (battle && --battleLeft <= 0) { battle = false; st.floor = 30607; st.x = 7; st.y = 11; st.npcs = []; }
    eng.tick(now); now += 300;
    if (st.floor === 30607 && order[order.length - 1] === "clear") break;
  }
  if (eng.running) eng.stop("done");
  assert.equal(fights, 2, `应该打两场（输一场再打一场），实际 ${fights}：${order.join(" ")}`);
  assert.ok(order[0] === "full" && order[1] === "fight(party=5)", `第一场前要先叫满 5 人分身队：${order.join(" ")}`);
  const i2 = order.indexOf("fight(party=5)", 2);
  const between = order.slice(2, i2);
  assert.ok(between.includes("clear") && between.includes("heal") && between.includes("full"), `打输后要先解散、补血、再重建 5 人队：${order.join(" ")}`);
  // 打赢后不马上解散（开赶路逃跑，遇敌逃跑时服务端自动解散）；脚本正常跑完时若分身还在，结尾才收掉（end 时 /clone clear）
  const afterWin = order.slice(i2 + 1);
  assert.ok(afterWin.filter((x) => x === "clear").length <= 1 && (afterWin.indexOf("clear") === -1 || afterWin.indexOf("clear") === afterWin.length - 1), `打赢后不在中途解散分身，只有脚本结尾才收：${order.join(" ")}`);
  assert.ok(st.flags["赶路逃跑"] === true, "打赢后要开赶路逃跑");
}

// 7j2. check 战败次数：从这次脚本开跑算起人物战败了几场（人物倒下后服务端就地复活，脚本补完血会接着打，要靠它才知道该停）
{
  let lost = 5; // 开跑之前已经输过 5 场：不算
  const st = mkState();
  const env = makeEnv(st);
  env.lostCount = () => lost;
  const eng = new AssaScriptEngine(env);
  eng.start("label tick\ncheck 战败次数,>=,2,dead\ndelay 100\ngoto tick\nlabel dead\nprint DEAD\nend");
  let now = 1000;
  const spin = (n: number) => { for (let i = 0; i < n && eng.running; i++) { eng.tick(now); now += 200; } };
  spin(10);
  assert.ok(eng.running && !st.logs.some((l) => l.includes("DEAD")), "开跑前输过的不算，脚本照常跑");
  lost = 6; spin(10);
  assert.ok(eng.running && !st.logs.some((l) => l.includes("DEAD")), "开跑后输一场：还没到两次，继续");
  lost = 7; spin(10);
  assert.ok(st.logs.some((l) => l.includes("DEAD")), "开跑后输到第二场：跳到停下的那一段");
  if (eng.running) eng.stop("done");
  // lostreset：战败次数从现在起重新数（一条龙一跑几个小时，每一段开头清一次）
  {
    let lost2 = 0;
    const st2 = mkState();
    const env2 = makeEnv(st2);
    env2.lostCount = () => lost2;
    const eng2 = new AssaScriptEngine(env2);
    eng2.start("label tick\ncheck 战败次数,>=,2,dead\nif k,=,1,go\ndelay 100\ngoto tick\nlabel go\nlostreset\nlet k=0\ndelay 100\ngoto tick\nlabel dead\nprint DEAD\nend");
    let n2 = 1000;
    const spin2 = (c: number) => { for (let i = 0; i < c && eng2.running; i++) { eng2.tick(n2); n2 += 200; } };
    lost2 = 1; spin2(5);
    lost2 = 1;
    (eng2 as unknown as { vars: Map<string, number> }).vars.set("k", 1);
    spin2(5); // 这时 lostreset 把已经输过的 1 场清掉
    lost2 = 2; spin2(10);
    assert.ok(eng2.running && !st2.logs.some((l) => l.includes("DEAD")), "lostreset 之后又输了 1 场（总共 2 场）：只算 1 场，不停");
    lost2 = 3; spin2(10);
    assert.ok(st2.logs.some((l) => l.includes("DEAD")), "lostreset 之后输到第二场：停");
    if (eng2.running) eng2.stop("done");
  }
  // 玛蕾菲雅·一条龙的打灵石与练级两段都用了它：人物倒下两次就停，并说清楚怎么办
  const dragon = BUILTIN_SCRIPTS[Object.keys(BUILTIN_SCRIPTS).find((k) => k.includes("玛蕾菲雅·一条龙"))!];
  assert.ok(dragon.includes("check 战败次数,>=,2,farm_dead") && dragon.includes("label farm_dead") && dragon.includes("人物已经倒下两次了"), "打灵石：人物倒下两次就停");
  assert.ok(dragon.includes("check 战败次数,>=,2,g_fall") && dragon.includes("label g_fall"), "练级：人物倒下两次就停");
}

// 7k. iflost：只认 talk 之后结束的那一场；打赢不跳，打输跳；talk 后迟迟没开打先等一下
{
  let battle = false, result: { result: string; at: number } | null = null;
  const st = mkState({ npcs: [{ id: 5, name: "宝卡", x: 10, y: 9, kind: "npc" }] });
  const env = makeEnv(st);
  env.isBattle = () => battle;
  env.lastBattle = () => result;
  const run = (win: boolean) => {
    st.logs.length = 0; result = { result: "lose", at: 1 }; // 旧的一场（talk 之前）不算
    const eng = new AssaScriptEngine(env);
    eng.start("talk 宝卡\niflost lost\nprint WON\nend\nlabel lost\nprint LOST\nend");
    let now = 5000;
    for (let i = 0; i < 60 && eng.running; i++) {
      if (i === 3) battle = true; // talk 后过一会才开打
      if (i === 8) { battle = false; result = { result: win ? "win" : "lose", at: now }; }
      eng.tick(now); now += 300;
    }
    if (eng.running) eng.stop("done");
    return st.logs.some((l) => l.includes("WON")) ? "WON" : st.logs.some((l) => l.includes("LOST")) ? "LOST" : "?";
  };
  assert.equal(run(true), "WON", "打赢的头目还站在原地也要认得是打赢");
  assert.equal(run(false), "LOST", "打输要跳");
  // iflost 输了跳,没打起来跳：8 秒都没开打（头目不在、不肯打）跳第二个标签，不当成打输
  const run2 = (mode: "win" | "lose" | "none") => {
    st.logs.length = 0; result = { result: "lose", at: 1 }; battle = false;
    const eng = new AssaScriptEngine(env);
    eng.start("talk 宝卡\niflost lost,nofight\nprint WON\nend\nlabel lost\nprint LOST\nend\nlabel nofight\nprint NOFIGHT\nend");
    let now = 5000;
    for (let i = 0; i < 60 && eng.running; i++) {
      if (mode !== "none" && i === 3) battle = true;
      if (mode !== "none" && i === 8) { battle = false; result = { result: mode, at: now }; }
      eng.tick(now); now += 300;
    }
    if (eng.running) eng.stop("done");
    return ["WON", "LOST", "NOFIGHT"].find((k) => st.logs.some((l) => l.includes(k))) ?? "?";
  };
  assert.equal(run2("win"), "WON");
  assert.equal(run2("lose"), "LOST");
  assert.equal(run2("none"), "NOFIGHT", "talk 后 8 秒都没打起来要跳第二个标签");
}

// 7m. ride：骑上能骑、还有血的那只（出战宠排最后）；已经骑着就不动；没有能骑的只警告、接着走
{
  const pet = (slot: number, name: string, state: string, rideable: boolean, hp = 100) =>
    ({ slot, name, freeName: "", state, rideable, hp, maxHp: 100, skills: [], level: 130 } as unknown as PetInfo);
  const st = mkState({ floor: 5510, x: 40, y: 20, pets: [pet(0, "巴朵兰恩", "battle", true), pet(1, "倒下的虎", "rest", true, 0), pet(2, "格鲁西斯", "rest", true)] });
  const env = makeEnv(st);
  const rides: number[] = [];
  env.petRide = (slot) => { rides.push(slot); st.pets[slot].state = "ride"; };
  let eng = new AssaScriptEngine(env);
  eng.start("ride\nprint AFTER\nend");
  runTicks(eng, 10);
  assert.deepEqual(rides, [2], "骑第 3 格的格鲁西斯：0 血的不骑，出战宠排最后");
  assert.ok(st.logs.some((l) => l.includes("AFTER")));
  eng = new AssaScriptEngine(env);
  eng.start("ride\nend");
  runTicks(eng, 10);
  assert.deepEqual(rides, [2], "已经骑着就不再按骑乘（再按会下来）");
  st.pets = [pet(0, "巴朵兰恩", "battle", false)];
  st.logs.length = 0;
  eng = new AssaScriptEngine(env);
  eng.start("ride\nprint GO\nend");
  runTicks(eng, 10);
  assert.ok(st.logs.some((l) => l.includes("GO")), "没有能骑的也接着走");
}

// 7n. 萨姆吉尔首饰（用户 2026-11-27 取消料理需求）：两套萨姆吉尔脚本不再学料理、买材料、找胡椒商人；
//     贝壳去 24H 大厅任务行商领；头目战前依序 补满血 → 骑上骑宠 → 叫分身 → 刷怪配置
for (const prefix of ["【2.0主线】萨姆吉尔任务"]) {
  const name = Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith(prefix));
  assert.ok(name, `找不到脚本 ${prefix}`);
  const src = BUILTIN_SCRIPTS[name!];
  for (const bad of [/^cook /m, /^petskill /m, /胡椒/, /饲育员/, /烤猪排,>=/, /玛丽娜丝的商人/, /qwarp 4000,/]) {
    assert.ok(!bad.test(src), `${prefix}: 不应再有 ${bad}`);
  }
  assert.ok(/talk 1\.82-2\.0任务行商/.test(src), `${prefix}: 缺贝壳要去 24H 大厅任务行商领`);
  const boss = src.slice(src.indexOf("label @boss_on\n"));
  const order = ["heal 100", "ride", "say /clone full", "say /clone preset grind", "say /clone focus on"].map((s) => boss.indexOf(`\n${s}\n`));
  assert.ok(order.every((v, i) => v > 0 && (i === 0 || v > order[i - 1])), `${prefix}: boss_on 要依序 补满血 → 骑上骑宠 → 叫分身 → preset grind → focus on`);
}

// 7n2. 萨姆吉尔任务（首饰与龙王合成一套，用户 2026-11-27）：断点续跑——任务日志 + 背包 + 所在楼层决定从哪一段接着做
//      每个状态跑到脚本第一个有区别的动作为止，看它传去哪里 / 说什么；脚本改过的开关结束时都要恢复
{
  const title = Object.keys(RAW_SCRIPTS).find((k) => k.startsWith("【2.0主线】萨姆吉尔任务"))!;
  const src = RAW_SCRIPTS[title];
  const it = (name: string, pile = 1, slot = 9) => ({ slot, name, pile }) as InvItem;
  const run = (o: { quest?: "已完成" | "进行中" | null; inv?: InvItem[]; floor?: number; gold?: number; level?: number; party?: number; petCount?: number; ticks?: number; nogem?: number }) => {
    const st = mkState({
      floor: o.floor ?? 1000, x: 50, y: 50, gold: o.gold ?? 0,
      inv: o.inv ?? [], pets: Array.from({ length: o.petCount ?? 1 }, (_, i) => ({ slot: i, name: "红暴", level: 130, state: i ? "rest" : "battle" }) as PetInfo),
    });
    const env = makeEnv(st);
    const base = env.status();
    env.status = () => ({ ...base!, level: o.level ?? 130 } as S2CStatus);
    env.quests = () => o.quest ? [{ name: "萨姆吉尔任务", state: o.quest }] : [];
    let party = o.party ?? 1;
    env.partyCount = () => party;
    const send = env.sendChat;
    env.sendChat = (t) => { if (t === "/clone clear") party = 1; send(t); };
    const eng = new AssaScriptEngine(env);
    eng.start(o.nogem ? src.replace("dim nogem,0", `dim nogem,${o.nogem}`) : src);
    runTicks(eng, o.ticks ?? 60);
    const say = st.logs.join("\n");
    return { st, eng, say, warps: st.chats.filter((c) => c.startsWith("/qwarp")) };
  };
  const shell = it("不可思议的贝壳");
  const gems = (n: number) => it("萨姆吉尔的勾玉", n, 10);

  // 任务已完成、勾玉不满 5 块：换不到了——说明清楚、不去找孙女、正常结束
  for (const n of [0, 3]) {
    const r = run({ quest: "已完成", inv: n ? [gems(n)] : [], floor: n ? 1000 : 5500 });
    assert.ok(!r.eng.running, `已完成 + 勾玉 ${n} 块：脚本要正常结束`);
    assert.match(r.say, /勾玉不满 5 块[\s\S]*换不回来了/, "说明勾玉只有打龙王之前才换得到");
    assert.deepEqual(r.warps, [], "不去找孙女（单块勾玉去换只会换到英雄的祝福、白白烧掉勾玉）");
    assert.ok(!/\[异常\]/.test(r.say), "不报错");
  }
  // 已完成、勾玉满 5 块、还没换：直接回萨村找孙女
  {
    const r = run({ quest: "已完成", inv: [gems(5)], floor: 5500, ticks: 6 });
    assert.deepEqual(r.warps[0], "/qwarp 1000 79 110", "直接去换首饰");
    assert.ok(!/勾玉|回复药|黑乌力/.test(r.say.replace(/提示：.*回复药.*/g, "")), "不重做前面的段落");
  }
  // 刚打完龙王就停在龙穴里（还没拿龙王的守护）：回龙穴那段补拿守护、不传送；已经拿过就直接去换首饰
  {
    const r = run({ quest: "已完成", inv: [gems(5)], floor: 5511, ticks: 6 });
    assert.match(r.say, /龙王把年幼的巴朵兰恩/, "龙穴里：先拿龙王的守护");
    assert.deepEqual(r.warps, [], "拿完守护之前不传送");
    const r2 = run({ quest: "已完成", inv: [gems(5), it("龙王的守护", 1, 11)], floor: 5511, ticks: 6 });
    assert.deepEqual(r2.warps[0], "/qwarp 1000 79 110", "守护已经拿到：直接去换首饰");
  }
  // 首饰已经换过：提示全部完成
  {
    const r = run({ quest: "已完成", inv: [it("萨姆吉尔的首饰")], floor: 1000 });
    assert.ok(!r.eng.running);
    assert.match(r.say, /已全部完成/);
    assert.deepEqual(r.warps, []);
  }
  // 没接任务：等级不够就说明；够了先领贝壳 / 找黑乌力
  assert.match(run({ quest: null, level: 50 }).say, /80 级/);
  assert.deepEqual(run({ quest: null, inv: [shell], ticks: 6 }).warps[0], "/qwarp 1000 72 49", "没接：从萨村黑乌力开始");
  assert.deepEqual(run({ quest: null, inv: [shell], ticks: 6, party: 5 }).st.chats.filter((c) => c.startsWith("/clone")), ["/clone clear"], "没接：上一个任务留下的分身先收掉");
  assert.match(run({ quest: null, inv: [shell], petCount: 5 }).say, /宠物栏要留 1 格/);
  // 已接、勾玉 0~5 块
  {
    const medicine = [it("耐久力回复药")];
    const r0 = run({ quest: "进行中", inv: [shell], floor: 5500, gold: 100, ticks: 12 });
    assert.match(r0.say, /买药要 1200 石币/, "勾玉 0、没药没钱：停在打龙王之前");
    assert.deepEqual(r0.warps, []);
    const r0b = run({ quest: "进行中", inv: [shell], floor: 5500, gold: 5000, ticks: 6 });
    assert.deepEqual(r0b.warps[0], "/qwarp 5501 43 6", "勾玉 0：先去水坝换勾玉（缺药 @gem_trade 自己去买）");
    const r0c = run({ quest: "进行中", inv: [shell, ...medicine], floor: 5500, gold: 0, ticks: 6 });
    assert.deepEqual(r0c.warps[0], "/qwarp 5501 43 6", "手上已有药就不卡钱");
    for (const n of [2, 3, 4]) {
      const r = run({ quest: "进行中", inv: [shell, gems(n)], floor: 5502, ticks: 6 });
      assert.deepEqual(r.warps[0], "/qwarp 5501 43 6", `勾玉 ${n}：回水坝换齐再打龙王`);
    }
    const r5 = run({ quest: "进行中", inv: [shell, gems(5)], floor: 5502, ticks: 8 });
    assert.ok(r5.warps.includes("/qwarp 5501 3 56"), "勾玉 5：直接走上波拉山顶");
    assert.ok(!r5.warps.includes("/qwarp 5501 43 6"), "勾玉 5：不再回去换");
    // 在龙穴门口 / 龙穴里、勾玉没齐：先回去换（打完龙王就换不到了）
    for (const f of [5510, 5511]) assert.deepEqual(run({ quest: "进行中", inv: [shell, gems(3)], floor: f, ticks: 6 }).warps[0], "/qwarp 5501 43 6", `在 ${f} 勾玉没齐：先回水坝`);
    // 勾玉齐了在龙穴门口：不再传送，直接打龙王的守卫（头目战准备）
    const gate = run({ quest: "进行中", inv: [shell, gems(5)], floor: 5510, ticks: 12 });
    assert.deepEqual(gate.warps, [], "龙穴门口：不传送");
    assert.ok(gate.st.chats.includes("/clone full"), "头目战准备：叫分身");
    // 只要红暴（nogem=1）：勾玉没齐也直接去打龙王
    const ng = run({ quest: "进行中", inv: [shell], floor: 5502, ticks: 8, nogem: 1 });
    assert.ok(!ng.warps.includes("/qwarp 5501 43 6") && ng.warps.includes("/qwarp 5501 3 56"), "nogem=1：不回去换勾玉，直接上山顶");
  }
  // 脚本改过的开关（自动吃肉、丢非血肉）结束时恢复；这一套结束路径走 .end.
  assert.ok(/\nlabel \.end\.\ncall @flags_restore\nend\n/.test(src));
}

// 7o. 碧青的洞窟、伐木任务精简（用户 2026-11-27）：碧青不再去水苍洞窟找贤者合成水晶（女神直接收石头和水）；
//     伐木不再拿空壶去地下７楼找科巴尔特装水（哈恩看依赖书直接给斧头）。旧存档有水晶 / 壶的照样能接着交。
{
  const heki = Object.entries(BUILTIN_SCRIPTS).find(([k]) => k.startsWith("【1.82四大】碧青的洞窟"));
  assert.ok(heki, "找不到碧青的洞窟脚本");
  const hs = heki![1];
  for (const bad of [/^label to_sage$/m, /^talk 右上$/m, /^chmap 26,11,/m, /^talk 看门人$/m, /贤者没有合成/]) {
    assert.ok(!bad.test(hs), `碧青: 不应再有 ${bad}`);
  }
  assert.ok(/ifitem 群青的水,<,1,get_water\ngoto deliver\n/.test(hs), "碧青: 石头和水齐了直接下洞找女神");
  assert.ok(/^ifitem 碧青水晶,>=,1,deliver$/m.test(hs), "碧青: 旧存档身上有碧青水晶照样拿去交");
  assert.ok(!/^label k08$/m.test(hs) && !/^ifmap 213\d\d,/m.test(hs), "碧青: 水苍的洞窟旧存档兼容段已删（用户 2026-11-27 C8）");
  const boss = hs.slice(hs.indexOf("label @boss_on\n"));
  const order = ["heal 100", "ride", "say /clone full", "say /clone preset grind", "say /clone focus on"].map((s) => boss.indexOf(`\n${s}\n`));
  assert.ok(order.every((v, i) => v > 0 && (i === 0 || v > order[i - 1])), "碧青: boss_on 要依序 补满血 → 骑上骑宠 → 叫分身 → preset grind → focus on");

  const famu = Object.entries(BUILTIN_SCRIPTS).find(([k]) => k.startsWith("【1.82红利】伐木任务"));
  assert.ok(famu, "找不到伐木任务脚本");
  const fs = famu![1];
  for (const bad of [/^talk 看守用水的科巴尔特$/m, /to_water/, /^let g=/m, /w7_water/, /哈恩的壶,>=/]) {
    assert.ok(!bad.test(fs), `伐木: 不应再有 ${bad}`);
  }
  assert.ok(/label to_hahn\n[\s\S]*?call nav\ncall talk_hahn\nifitem 哈恩的斧头,>=,1,to_bal\n/.test(fs), "伐木: 找哈恩后直接拿斧头回去交巴尔");
}

// 7p. 头目战一律做足准备（用户 2026-11-27「只要是 boss 战就要做足准备，打完遇敌逃跑自动解散」）：
//     原版 NPCEnemy 头目（gamedata/npc 里 functionset=NPCEnemy 的 sb_*.create / event69_5）在任务路线上的每一场，
//     开打的 talk 前都要 call @boss_on（补满血 → 骑宠 → 叫分身 → preset grind、focus on）；打输走 @boss_retry，打赢走 @boss_off。
//     例外：五兄弟之谜的布鲁德在 31706（服务端 noPartyFloor 禁止组队、叫不出分身），只 call @boss_solo（补满血 → 骑宠）。
//     头目组是共用片段（scripts/snippets.ts），检查对展开后的脚本做；原始脚本里不准再有自己的一份。
{
  // [脚本前缀, 开打那一行, 至少几处, 准备子程序, 每一处同名 talk 都要准备]
  const FIGHTS: [string, string, number, "@boss_on" | "@boss_solo", boolean][] = [
    ["【1.82红利】梦德洞窟", "talk 右上", 1, "@boss_on", false],               // 11107 悟/唐 (100/sb_gd.create)
    ["【1.82红利】老人萨顿的请求", "talk 怪力的小阵", 1, "@boss_on", true],    // 10701 (100/sb_nusu.create:3)
    ["【1.82红利】老人萨顿的请求", "talk 铁壁的小守", 2, "@boss_on", true],    // 10703 (100/sb_nusu.create:14)，回程再打一次
    ["【1.82红利】老人萨顿的请求", "talk 疾风的咪雅", 1, "@boss_on", true],    // 10705 (100/sb_nusu.create:25)
    ["【1.82红利】强恩一族", "talk 右", 1, "@boss_on", false],                 // 20607 玛裘菈三人组 (200/sb_jan.create)
    ["【1.82支线】打矿", "talk 右", 1, "@boss_on", false],                     // 31805 矿工巴卡斯 (300/sb_bac.create)
    ["【1.82支线】五兄弟之谜", "talk 布鲁德", 1, "@boss_solo", true],          // 31706 布鲁德 (300/sb_5b.create:51)，不能组队
    ["【1.82支线】梦幻洞窟", "talk 卡卡金宝", 1, "@boss_on", true],            // 41/42 (400/sb_mugen.create)
    ["【1.82支线】梦幻洞窟", "talk 奇卡洛斯", 1, "@boss_on", true],
    ["【1.82四大】琉璃洞窟", "talk 右", 1, "@boss_on", false],                 // 21009 大地的守护兽 (200/sb_ruri.create:3)
    ["【1.82四大】琉璃洞窟", "talk 上", 1, "@boss_on", false],                 // 21014 (200/sb_ruri.create:15)
    ["【1.82四大】深红洞窟", "talk 上", 2, "@boss_on", false],                 // 20309 奇宝 ×2 处 (200/sb_fusi.create)
    ["【1.82四大】深红洞窟", "talk 下", 1, "@boss_on", false],                 // 30007 火的守护兽 (300/sb_sinku.create:3)
    ["【1.82四大】深红洞窟", "talk 右上", 1, "@boss_on", false],               // 30016 (300/sb_sinku.create:26)
    ["【1.82四大】玄黄洞窟", "talk 右", 2, "@boss_on", false],                 // 100 宝卡 (100/sb_dpd.create:14)、11214 风的守护兽
    ["【1.82四大】玄黄洞窟", "talk 下", 1, "@boss_on", false],                 // 11208 风的守护兽 (100/sb_geno.create)
    ["【1.82四大】玄黄洞窟", "talk 右上", 1, "@boss_on", false],               // 11107 悟/唐
    ["【1.82四大】碧青的洞窟", "talk 左上", 1, "@boss_on", false],             // 21208 水的守护兽 (200/sb_heki.create:15)
    ["【1.82四大】碧青的洞窟", "talk 上", 1, "@boss_on", false],               // 21214 (200/sb_heki.create:3)
    ["【1.82转生】漆黑洞窟全程", "talk 漆黑的守护兽", 1, "@boss_on", true],      // 32010 (300/sb_sikkoku.create:3)
    ["【1.82转生】漆黑洞窟全程", "talk 帖拉所伊朵", 1, "@boss_on", true],        // 32020 (300/sb_sikkoku.create:15)
    // 宠物转生第二次进漆黑：两只头目不看任务旗标（300/sb_skr.arg、sb_skt.arg），照样挡在 10F→11F、20F→21F 的路上
    ["【2.5主线】漆黑洞窟·宠物转生", "talk 漆黑的守护兽", 1, "@boss_on", true],
    ["【2.5主线】漆黑洞窟·宠物转生", "talk 帖拉所伊朵", 1, "@boss_on", true],
    ["【2.0主线】萨姆吉尔任务", "talk 龙王的守卫", 1, "@boss_on", true],       // 5510 (poru/boss.create:303)
    ["【2.5主线】精灵王·黑蛙王", "talk 里昂蛙王", 1, "@boss_on", false],       // 30605 (add80/king/event69_alpha.create:4)；第二次 talk 是打赢后换黑玉
  ];
  const order = ["heal 100", "ride", "say /clone full", "say /clone preset grind", "say /clone focus on"];
  for (const [prefix, talkLine, min, prep, every] of FIGHTS) {
    const name = Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith(prefix));
    assert.ok(name, `找不到脚本 ${prefix}`);
    const lines = BUILTIN_SCRIPTS[name!].split("\n");
    const labelBody = (lb: string) => {
      const at = lines.indexOf(`label ${lb}`);
      return at < 0 ? "" : lines.slice(at + 1, at + 8).join("\n");
    };
    let n = 0;
    lines.forEach((l, i) => {
      if (l !== talkLine) return;
      const prepped = lines[i - 1] === `call ${prep}`;
      if (every) assert.ok(prepped, `${prefix}: 第 ${i + 1} 行「${talkLine}」是头目战，前一行要 call ${prep}`);
      if (!prepped) return;
      n++;
      // 开打后 10 行内要有打输的跳转（iflost / waitpos / waitmap / ifitem 的跳转标签），跳过去要走重来的流程
      const after = lines.slice(i + 1, i + 11);
      const jumps = after.flatMap((a) => {
        const m = /^(?:iflost|waitpos|waitmap|ifitem) (.*)$/.exec(a);
        return m ? m[1].split(",").filter((x) => /^@?[a-z_][a-z0-9_]*$/i.test(x) && x !== "none") : [];
      });
      const retry = "call @boss_retry";
      assert.ok(jumps.some((j) => labelBody(j).includes(retry)), `${prefix}: 第 ${i + 1} 行「${talkLine}」打输要跳去 ${retry} 重来（找到的跳转：${jumps.join("、")}）`);
      assert.ok(after.includes("call @boss_off") || jumps.some((j) => labelBody(j).includes("call @boss_off")),
        `${prefix}: 第 ${i + 1} 行「${talkLine}」打赢要 call @boss_off（开赶路逃跑，靠遇敌逃跑解散分身队；输的次数归零）`);
    });
    assert.ok(n >= min, `${prefix}: 「${talkLine}」前面有 call ${prep} 的头目战要有 ${min} 处，只找到 ${n} 处`);
    const src = BUILTIN_SCRIPTS[name!];
    assert.ok(!/^label boss_|^label @boss_/m.test(RAW_SCRIPTS[name!]), `${prefix}: 头目组要用共用片段，不要自己再抄一份`);
    if (prep === "@boss_on") {
      const boss = src.slice(src.indexOf("label @boss_on\n"));
      const pos = order.map((s) => boss.indexOf(`\n${s}\n`));
      assert.ok(pos.every((v, i) => v > 0 && (i === 0 || v > pos[i - 1])), `${prefix}: @boss_on 要依序 补满血 → 骑上骑宠 → 叫分身 → preset grind → focus on`);
    } else {
      assert.match(src, /noPartyFloor/, `${prefix}: 要注明为什么不叫分身`);
    }
  }
}
// 头目组片段：@boss_retry 先解散分身队；@boss_off 开赶路逃跑、输的次数归零（「连续 10 次」才名副其实）；@boss_solo 不叫分身
{
  const boss = SHARED_SNIPPETS.find((s) => s.text.includes("label @boss_on\n"))!.text;
  assert.match(boss, /\nlabel @boss_retry\ninc boss_n\nif boss_n,>,10,@boss_give_up\n[\s\S]*?\nsay \/clone clear\n[\s\S]*?\nreturn\n/, "@boss_retry 要数输的次数、先解散分身队");
  assert.match(boss, /\nlabel @boss_off\nlet boss_n=0\n/, "@boss_off 要把输的次数归零");
  assert.match(boss, /\nlabel @boss_off_do\nset 赶路逃跑,1\nreturn\n/, "@boss_off 要开赶路逃跑（遇敌逃跑自动解散分身队）");
  const solo = boss.slice(boss.indexOf("label @boss_solo\n"), boss.indexOf("\nreturn\n", boss.indexOf("label @boss_solo\n")));
  assert.ok(/\nheal 100\nride$/.test(solo), "@boss_solo 要 补满血 → 骑上骑宠");
  assert.ok(!/\/clone/.test(solo), "@boss_solo 在不能组队的楼层，不叫分身");
  // 实跑：两场头目战各输 6 次（合计 12 次）不会放弃，因为打赢第一场时归零
  const st: MockState = {
    floor: 2000, x: 10, y: 10, gold: 0, eo: false, battle: false, moving: false, inv: [], npcs: [],
    pets: [], npcWin: null, shopWin: null, chats: [], logs: [], replies: [], usedItems: [], flags: {}, lockPet: "",
  };
  const eng = new AssaScriptEngine(makeEnv(st));
  eng.start("let k=0\nlabel a\ncall @boss_retry\ninc k\nif k,<,6,a\ncall @boss_off\nlet k=0\nlabel b\ncall @boss_retry\ninc k\nif k,<,6,b\nprint 两场都没放弃\nend");
  runTicks(eng, 400);
  assert.ok(st.logs.some((l) => l.includes("两场都没放弃")) && !st.logs.some((l) => l.includes("连续 10 次")), "打赢一场后输的次数要归零");
}


// 7p2. 原地打道具的「准头目」（用户 2026-11-27 B5）：开刷前补满血、骑上骑宠，不叫分身 —— 开 eo 之前要 call @boss_solo
{
  const SPOTS: [string, string][] = [
    ["【1.82红利】龙穴之谜全自动", "label f4_farm"], ["【1.82红利】龙穴之谜全自动", "label f5_farm"], ["【1.82红利】龙穴之谜全自动", "label f6_farm"],
    ["【1.82支线】黄金羚羊之谜", "label farm"], ["【1.82支线】四宝玉之谜", "label farm_on"],
  ];
  for (const [prefix, at] of SPOTS) {
    const name = Object.keys(RAW_SCRIPTS).find((k) => k.startsWith(prefix))!;
    const lines = RAW_SCRIPTS[name].split("\n");
    const i = lines.indexOf(at);
    assert.ok(i >= 0, `${prefix}: 找不到 ${at}`);
    const seg = lines.slice(i, lines.indexOf("eo", i));
    assert.ok(seg.includes("call @boss_solo"), `${prefix} ${at}: 开刷前要 call @boss_solo（补满血、骑上，不叫分身）`);
    assert.ok(!seg.some((l) => /\/clone (full|add)/.test(l)), `${prefix} ${at}: 准头目不叫分身`);
  }
}

// 7p3. 找人改成变量循环（琉璃找伊布 8 处、卡坦沿沙漠找卡坦 11 处）：传送的地点和顺序要跟原本手动展开的一样
{
  const seg = (prefix: string, from: string, to: string) => {
    const src = RAW_SCRIPTS[Object.keys(RAW_SCRIPTS).find((k) => k.startsWith(prefix))!];
    return src.slice(src.indexOf(from), src.indexOf(to));
  };
  const run = (source: string) => {
    const st: MockState = {
      floor: 200, x: 10, y: 10, gold: 0, eo: false, battle: false, moving: false, inv: [{ slot: 9, name: "x" } as InvItem], npcs: [],
      pets: [], npcWin: null, shopWin: null, chats: [], logs: [], replies: [], usedItems: [], flags: {}, lockPet: "",
    };
    const env = makeEnv(st);
    env.sendChat = (t) => { st.chats.push(t); const m = /^\/qwarp (\d+) /.exec(t); if (m) st.floor = Number(m[1]); };
    const eng = new AssaScriptEngine(env);
    eng.start(source);
    let now = 1000;
    for (let i = 0; i < 3000 && eng.running; i++) { eng.tick(now); now += 300; }
    return st;
  };
  const ib = run(`goto need_diary\nlabel to_cave\nprint GOT\nend\nlabel bagfull\nend\nlabel .err.\nprint ERR\nend\n${seg("【1.82四大】琉璃洞窟", "label need_diary\n", "label to_cave\n")}`);
  assert.deepEqual(ib.chats, [[160, 1005], [215, 1019], [198, 1003], [186, 1034], [173, 1010], [99, 1087], [115, 1013], [218, 955]].map(([x, y]) => `/qwarp 200 ${x} ${y}`), "琉璃：8 处轮流找伊布");
  assert.ok(ib.logs.some((l) => l.includes("找不到伊布")), "8 处都没有要说找不到");
  const kt = run(`call find_katan\nprint BACK\nend\nlabel .err.\nprint ERR\nend\n${seg("【1.82红利】卡坦双任务", "label find_katan\n", "label go_katan\n")}`);
  assert.deepEqual(kt.chats, [244, 522, 272, 496, 300, 468, 328, 440, 356, 412, 384].map((x) => `/qwarp 100 ${x} 190`), "卡坦：两头交替往中间找 11 处");
  assert.ok(kt.logs.some((l) => l.includes("沿沙漠找了一遍没找到卡坦")) && !kt.logs.some((l) => l.includes("ERR")), "11 处都没有要说没找到");
}

// 7q. 共用片段机制：开跑时接在脚本尾巴（中间先 end，跑完不会掉进片段）；展开是幂等的；用到不存在的 @片段 要报错、不能静默略过
{
  const ex = expandSnippets("print A\ncall @trip_on\nprint B");
  assert.deepEqual(ex.missing, []);
  assert.ok(/print B\n; =+ 以下是共用片段[^\n]*\nend\n[\s\S]*label @trip_on\n/.test(ex.text), "片段接在尾巴，前面先 end");
  assert.equal(expandSnippets(ex.text).text, ex.text, "展开过的再展开不变（导出的脚本贴回来照样能跑）");
  assert.equal(expandSnippets("print 只有自己\nend").text, "print 只有自己\nend", "没用到片段的脚本原样不动");
  // 片段再用到片段也一起接上；脚本自己定义了同名 @标签就用脚本自己的
  assert.ok(expandSnippets("call @boss_retry").text.includes("label @boss_give_up"), "片段内部的标签一起接上");
  assert.ok(!expandSnippets("call @trip_on\nend\nlabel @trip_on\nreturn").text.includes("以下是共用片段"), "自己定义了就不接");
  // 每个内置脚本展开后自成一体：用到的 @标签都有，原始脚本里没有片段的正文
  for (const [k, v] of Object.entries(RAW_SCRIPTS)) {
    assert.deepEqual(expandSnippets(v).missing, [], `${k}: 用到不存在的片段`);
    assert.ok(!v.includes("以下是共用片段"), `${k}: 原始脚本不该带展开后的片段`);
  }
  const mk = (): MockState => ({
    floor: 2000, x: 10, y: 10, gold: 0, eo: false, battle: false, moving: false, inv: [], npcs: [],
    pets: [], npcWin: null, shopWin: null, chats: [], logs: [], replies: [], usedItems: [], flags: {}, lockPet: "",
  });
  // 实跑：片段能 call / return，脚本跑完停在分隔的 end，不会掉进片段
  {
    const st = mk();
    const flags: Record<string, boolean> = {};
    const env = makeEnv(st);
    env.setFlag = (k, on) => { flags[k] = on; };
    const eng = new AssaScriptEngine(env);
    eng.start("call @trip_on\nprint 回来了");
    runTicks(eng, 20);
    assert.ok(!eng.running && st.logs.some((l) => l.includes("回来了")), "call 片段要回到原处接着跑");
    assert.deepEqual(flags, { 自动战斗: true, 快速战斗: true, 赶路逃跑: true }, "@trip_on 开三开关，而且只跑一次（跑完不掉进片段）");
  }
  // 用到不存在的片段：开跑前就报错停下
  {
    const st = mk();
    const eng = new AssaScriptEngine(makeEnv(st));
    eng.start("print 不该跑到\ncall @没有这个\nend");
    runTicks(eng, 10);
    assert.ok(!eng.running && /@没有这个|不存在的共用片段/.test(eng.status + st.logs.join()), `call @不存在 要报错（${eng.status}）`);
    assert.ok(!st.logs.some((l) => l.includes("不该跑到")), "用到不存在的片段就不开跑");
    const eng2 = new AssaScriptEngine(makeEnv(st));
    eng2.start("call @nope_x\nend");
    assert.ok(!eng2.running && eng2.status.includes("@nope_x"), `ASCII 名字也一样报错（${eng2.status}）`);
  }
}

// 7r. 脚本改过的 ASSA 开关（抓非1级宠、控血抓宠、猛毒抓宠、自动清包、丢非血肉、自动吃肉）：开头 call @flags_save 记下，
//     结束时 .end. 钩子 call @flags_restore 恢复（跑完、打输放弃、出错结束都会走 .end.）
{
  const FLAGS = ["抓非1级宠", "控血抓宠", "猛毒抓宠", "自动清包", "丢非血肉", "自动吃肉"];
  for (const [name, raw] of Object.entries(RAW_SCRIPTS)) {
    const touched = FLAGS.filter((f) => new RegExp(`^set ${f},`, "m").test(raw));
    if (!touched.length) continue;
    assert.match(raw, /^call @flags_save$/m, `${name}: 改了 ${touched.join("、")}，开头要 call @flags_save 记下原设定`);
    assert.match(raw, /\nlabel \.end\.\n(?:[^\n]*\n)*?call @flags_restore\nend\n/, `${name}: 改了 ${touched.join("、")}，要在 .end. 恢复`);
    const save = raw.indexOf("call @flags_save"), firstSet = Math.min(...touched.map((f) => raw.search(new RegExp(`^set ${f},`, "m"))));
    assert.ok(save < firstSet, `${name}: 要先记下原设定再改`);
    const log = raw.indexOf("label .log.");
    assert.ok(log < 0 || save < log, `${name}: 记设定要放在 .log. 前面（断线重连跳回 .log. 时不会把改过的当成原设定）`);
  }
  for (const k of ["【1.82红利】卡坦双任务", "【1.82转生】漆黑洞窟全程", "【1.82支线】猜谜三兄弟", "【2.0主线】萨姆吉尔任务", "【1.82红利】恐龙博士", "【1.82支线】四宝玉之谜"]) {
    assert.ok(Object.keys(RAW_SCRIPTS).some((n) => n.startsWith(k) && /^call @flags_save$/m.test(RAW_SCRIPTS[n])), `${k}: 要记下 / 恢复 ASSA 开关`);
  }
  // 实跑：中途出错结束（.err. → end → .end.）也会恢复；本来就开着的「丢非血肉」不会再打开一次（打开会马上丢肉）
  for (const orig of [false, true]) {
    const st: MockState = {
      floor: 2000, x: 10, y: 10, gold: 0, eo: false, battle: false, moving: false, inv: [], npcs: [],
      pets: [], npcWin: null, shopWin: null, chats: [], logs: [], replies: [], usedItems: [], flags: {}, lockPet: "",
    };
    const flags: Record<string, boolean> = Object.fromEntries(FLAGS.map((f) => [f, orig]));
    const sets: string[] = [];
    const env = makeEnv(st);
    env.getFlag = (k) => flags[k];
    env.setFlag = (k, on) => { flags[k] = on; sets.push(`${k}=${on ? 1 : 0}`); };
    const eng = new AssaScriptEngine(env);
    eng.start(`call @flags_save\n${FLAGS.map((f) => `set ${f},${orig ? 0 : 1}`).join("\n")}\nset 丢非血肉,${orig ? 1 : 0}\ngoto .err.\nlabel .end.\ncall @flags_restore\nend\nlabel .err.\nprint 出错\nend`);
    runTicks(eng, 40);
    assert.ok(!eng.running, "跑完要停");
    for (const f of FLAGS) assert.equal(flags[f], orig, `${f} 要恢复成原本的${orig ? "开" : "关"}`);
    const meatSets = sets.filter((x) => x.startsWith("丢非血肉")).length;
    assert.equal(meatSets, orig ? 2 : 3, "丢非血肉：现在已经是原本的设定就不再 set（打开会马上丢一次肉）");
  }
  // 没记过就不恢复（以免把开关全关掉）
  {
    const st: MockState = {
      floor: 2000, x: 10, y: 10, gold: 0, eo: false, battle: false, moving: false, inv: [], npcs: [],
      pets: [], npcWin: null, shopWin: null, chats: [], logs: [], replies: [], usedItems: [], flags: {}, lockPet: "",
    };
    const sets: string[] = [];
    const env = makeEnv(st);
    env.setFlag = (k) => { sets.push(k); };
    const eng = new AssaScriptEngine(env);
    eng.start("call @flags_restore\nend");
    runTicks(eng, 20);
    assert.deepEqual(sets, [], "没 call @flags_save 过，@flags_restore 什么都不做");
  }
}

// 四圣石找公文：空站无需等待对话，集齐立即回队员处交付。
{
  const [, source] = Object.entries(BUILTIN_SCRIPTS).find(([title]) => title.includes("四圣石任务"))!;
  const documents = ["给米兰达队长的公文", "给爱丽儿队长的公文"];
  const river = "/qwarp 500 437 408";
  for (const alreadyHave of [0, 1, 2]) {
    const st = mkState({ floor: 500, x: 147, y: 305, inv: documents.slice(0, alreadyHave).map((name, i) => ({ slot: 9 + i, name }) as InvItem) });
    const env = makeEnv(st);
    const teleport = env.sendChat;
    env.quests = () => [{ name: "萨姆吉尔任务", state: "已完成" }, { name: "四圣石任务", state: "进行中" }];
    env.sendChat = (text) => {
      teleport(text);
      const [x, y] = env.pos();
      st.npcs = text === river ? [{ id: 1, name: "泰坦队队员", x: x + 1, y: y - 1, kind: "npc" }]
        : [{ id: 2, name: "萨姆吉尔", x, y: y - ([228, 163].includes(x) ? 1 : 2), kind: "npc" }];
    };
    const talks: number[] = [];
    env.talk = (id) => {
      talks.push(id);
      st.npcWin = { t: "NpcWindow", id, kind: "msg", buttons: 4, seq: id, text: "继续" };
    };
    let count = alreadyHave, traded = false;
    env.replyNpc = (win) => {
      if (win.id === 2 && count < 2) st.inv.push({ slot: 9 + count, name: documents[count++] } as InvItem);
      if (win.id === 1 && count === 2) {
        st.inv = [{ slot: 9, name: "泰坦部队的通行证" } as InvItem];
        traded = true;
      }
      st.npcWin = null;
    };
    const engine = new AssaScriptEngine(env);
    engine.start(source);
    try {
      for (let now = 1000; !traded && engine.running && now < 14000; now += 120) engine.tick(now);
      assert.ok(traded, `${alreadyHave} 封公文起跑应换到通行证`);
      const stops = ["/qwarp 500 306 317", "/qwarp 500 228 294", "/qwarp 500 218 298", "/qwarp 500 163 374"];
      assert.deepEqual(st.chats, alreadyHave === 2 ? [river] : [river, ...stops.slice(0, alreadyHave === 1 ? 2 : 4), river]);
      assert.equal(talks.filter((id) => id === 2).length, 2 - alreadyHave, "只在萨姆吉尔就在正上方时才对话");
    } finally {
      engine.stop();
    }
  }
}

// 8. 全部内置任务脚本的静态检查：跳转标签都存在、不含 GM 指令、靠任务日志或道具确认结果
{
  const JUMP_LAST = new Set(["ifnpc", "iflost", "ifquest", "ifitem", "ifpet", "ifpos", "ifmap", "ifdlg", "ifsay", "iffight", "ifstone", "if", "check", "waitmap", "chmap", "walkwarp", "waitpos", "dlgauto", "waitdlg"]);
  for (const [name, src] of Object.entries(BUILTIN_SCRIPTS)) {
    const lines = src.split("\n").map((l) => l.trim()).filter((l) => l && !l.startsWith(";"));
    const labels = new Set(lines.filter((l) => l.startsWith("label ")).map((l) => l.slice(6).trim()));
    for (const l of lines) {
      const sp = l.indexOf(" ");
      const cmd = sp < 0 ? l : l.slice(0, sp);
      const arg = sp < 0 ? "" : l.slice(sp + 1).trim();
      let target = "";
      if (cmd === "goto" || cmd === "call") target = arg;
      else if (JUMP_LAST.has(cmd)) {
        const args = arg.split(",").map((s) => s.trim());
        const last = args[args.length - 1] ?? "";
        if ((args.length >= 2 || cmd === "iffight") && last && !/^-?\d+(\.\d+)?$/.test(last) && last.toLowerCase() !== "none") target = last;
      }
      if (target) assert.ok(labels.has(target), `${name}: 「${l}」跳到不存在的标签 ${target}`);
      // 玩家自己能用的指令（快捷传送、分身、原地遇敌……）可以，GM 指令不行；清单同引擎 say 的 playerSlash
      assert.ok(cmd !== "gm" && !/^say\s+\/(?!(ps_|eo\b|stay\b|qwarp\b|clone\b|era\b|mapinfo\b|pokedex|petrecycle\b|petbox\b|clan\b|tell\b))/.test(l), `${name}: 不应含 GM 指令「${l}」`);
    }
    assert.ok(/^ifquest |^ifitem /m.test(src), `${name}: 应该用任务日志或道具确认进度`);
    if (name.includes("精灵王·封印迷宫与天空之岛")) {
      const navigationOnly = new Set(["label", "goto", "ifmap", "ifpos", "ifquest", "ifitem",
        "inc", "if", "let", "print", "questhint", "walkpos", "walkwarp"]);
      // 寻路段只准额外开「赶路逃跑」（只在这次脚本运行中有效，不改玩家的 ASSA 设定）、每次踩传送点补到六成血（用户 2026-11-27 B1）
      for (const line of lines) assert.ok(navigationOnly.has(line.split(" ")[0]) || line === "set 赶路逃跑,1" || line === "heal 60", line);
      assert.match(src, /\nlabel kz\nifmap 30620,guide_seal\n(?:;.*\n)*heal 60\n/, "封印迷宫：每踩一次传送点（换层）先补到六成血");
      assert.match(src, /\nlabel vz_in\n(?:;.*\n)*heal 60\n/, "虚空之界：每踩一次传送点先补到六成血");
      // 十年前的封印迷宫（30611～30618，打原石、宝石的地方）也要带路，走到封印之间 30619（用户 2026-11-30 报：在那套迷宫里运行只给一句提示就停）
      assert.match(src, /\nlabel kp\nifmap 30619,guide_past\nheal 60\n/, "十年前的封印迷宫：每踩一次传送点先补到六成血");
      for (let f = 30611; f <= 30618; f++) {
        assert.ok(src.includes(`\nifmap ${f},kp_start\n`), `在 ${f} 运行要进十年前迷宫的寻路`);
        assert.ok(src.includes(`\nlabel kp_f${f}\n`), `十年前的封印迷宫要有 ${f} 的路线表`);
      }
      assert.ok(src.includes("\nifmap 30619,guide_past\n") && src.includes("\nlabel guide_past\n"), "到了封印之间要有收尾");
    } else if (/^【\d+(?:\.\d+)?指引】/.test(name)) {
      // 3.0 以后的阶段指引：只看进度、印下一步，不走路、不对话、不战斗、不传送
      const guideOnly = new Set(["label", "goto", "ifmap", "ifpos", "ifquest", "ifitem", "ifpet", "print", "questhint"]);
      for (const line of lines) assert.ok(guideOnly.has(line.split(" ")[0]), `${name}: 指引脚本不该有「${line}」`);
      assert.ok(/^questhint /m.test(src), `${name}: 进行中要用 questhint 读服务端的阶段指引`);
    } else if (/^【\d+(?:\.\d+)?任务】.*迷宫寻路/.test(name)) {
      // 3.0–4.0 只做迷宫寻路的脚本（标题注明「迷宫寻路」，如神秘老人）：不打怪、不对话，只准用寻路类指令；细则在 scripts3040.test.ts
    } else if (/^(walkpos|chmap) /m.test(src)) {
      // 开头三开关：自己写，或用共用片段 call @trip_on
      const trip = lines.slice(0, 40).includes("call @trip_on");
      const tripBody = trip ? lines.slice(lines.indexOf("label @trip_on")) : [];
      for (const need of ["set 自动战斗,1", "set 快速战斗,1", "set 赶路逃跑,1"]) {
        assert.ok(lines.slice(0, 40).includes(need) || (trip && tripBody.slice(0, tripBody.indexOf("return")).includes(need)), `${name}: 开头要有「${need}」`);
      }
    }
  }
}

// chpet 宠栏（原版 ASSA）：chpet 4 换第 4 格出战、chpet 0 出战宠休息；ifpet 宠名@等级 / 可交: / 技能:、ifitem 精灵:
{
  const st = mkState({ pets: [
      { slot: 0, name: "加格", level: 26, state: "rest" } as PetInfo,
      { slot: 1, name: "巴朵兰恩", level: 130, state: "battle" } as PetInfo,
      { slot: 2, name: "格鲁西斯", level: 130, state: "ride" } as PetInfo,
      { slot: 3, name: "加格", level: 19, state: "rest" } as PetInfo,
    ] });
  const env = makeEnv(st);
  env.petState = (slot, state) => { for (const p of st.pets) { if (state === "battle" && p.state === "battle") p.state = "rest"; if (p.slot === slot) p.state = state as PetInfo["state"]; } };
  const eng = new AssaScriptEngine(env);
  eng.start(`chpet 4\ndelay 100\ncheck 战宠等级,=,19,ok\nprint WRONG\nend\nlabel ok\nchpet 0\ndelay 100\nprint BACK\nend`);
  runTicks(eng, 20);
  assert.ok(!st.logs.some((l) => l.includes("WRONG")), "chpet 4 应换上第 4 格当出战宠");
  assert.ok(st.logs.some((l) => l.includes("BACK")) && !st.pets.some((p) => p.state === "battle"), "chpet 0 应让出战宠休息");
  // ifpet 技能:名字：身上会这个技能的宠物有几只
  st.logs.length = 0;
  st.pets[2].skills = [{ slot: 0, id: 1, name: "料理", memo: "", field: 0, target: 0, func: "PETSKILL_Merge", option: "" }];
  for (const p of st.pets) p.skills ??= [];
  const eng1 = new AssaScriptEngine(env);
  eng1.start(`ifpet 技能:料理,=,1,good\nprint BAD\nend\nlabel good\nprint GOOD\nend`);
  runTicks(eng1, 10);
  assert.ok(st.logs.some((l) => l.includes("GOOD")), "ifpet 技能:料理 应认得会料理的宠物");
  // ifpet 宠名@等级：只算刚好这个等级的
  st.logs.length = 0;
  const eng2 = new AssaScriptEngine(env);
  eng2.start(`ifpet 加格@25,>=,1,bad\nifpet 加格@19,=,1,good\nprint BAD\nend\nlabel bad\nprint BAD\nend\nlabel good\nprint GOOD\nend`);
  runTicks(eng2, 10);
  assert.ok(st.logs.some((l) => l.includes("GOOD")) && !st.logs.some((l) => l.includes("BAD")), "ifpet 宠名@等级 应只算刚好那个等级的");
  // ifpet 宠名@等级+：这个等级以上的（加格 26、19 两只）
  st.logs.length = 0;
  const eng2b = new AssaScriptEngine(env);
  eng2b.start(`ifpet 加格@27+,>=,1,bad\nifpet 加格@19+,=,2,two\nprint BAD\nend\nlabel two\nifpet 加格@20+,=,1,good\nprint BAD\nend\nlabel bad\nprint BAD\nend\nlabel good\nprint GOOD\nend`);
  runTicks(eng2b, 10);
  assert.ok(st.logs.some((l) => l.includes("GOOD")) && !st.logs.some((l) => l.includes("BAD")), "ifpet 宠名@等级+ 应算这个等级以上的");
  // ifpet 可交:宠名：不算出战中、骑乘中的（出战的加格、骑着的格鲁西斯都不算）
  st.logs.length = 0;
  for (const p of st.pets) p.state = p.slot === 0 ? "battle" : p.slot === 2 ? "ride" : "rest";
  const eng2c = new AssaScriptEngine(env);
  eng2c.start(`ifpet 可交:加格,=,1,one\nprint BAD\nend\nlabel one\nifpet 可交:格鲁西斯,>=,1,bad\nifpet 可交:巴朵兰恩,=,1,good\nprint BAD\nend\nlabel bad\nprint BAD\nend\nlabel good\nprint GOOD\nend`);
  runTicks(eng2c, 10);
  assert.ok(st.logs.some((l) => l.includes("GOOD")) && !st.logs.some((l) => l.includes("BAD")), "ifpet 可交:宠名 应不算出战、骑乘中的");
  // ifitem 精灵:关键字：只算装备着的（slot < 9）带这个精灵的
  st.logs.length = 0;
  st.inv = [{ slot: 2, name: "新手猛毒枪", magic: "猛毒的精灵 Lv4" } as InvItem, { slot: 9, name: "贝诺美斯Lv2棍棒", magic: "猛毒的精灵 Lv2" } as InvItem];
  const eng3 = new AssaScriptEngine(env);
  eng3.start(`ifitem 精灵:猛毒,=,1,one\nprint BAD\nend\nlabel one\nifitem 精灵:硬化,>=,1,bad\nprint GOOD\nend\nlabel bad\nprint BAD\nend`);
  runTicks(eng3, 10);
  assert.ok(st.logs.some((l) => l.includes("GOOD")) && !st.logs.some((l) => l.includes("BAD")), "ifitem 精灵:关键字 应只算装备着的");
  // ifitem 装备:名字：只算正装备着的（slot < 9）这件，道具栏里的不算（抓宠棍棒的开跑检查：装备着、道具栏里两处都要看）
  st.logs.length = 0;
  st.inv = [{ slot: 2, name: "贝诺美斯Lv4棍棒", magic: "猛毒的精灵 Lv4" } as InvItem, { slot: 9, name: "贝诺美斯Lv2棍棒" } as InvItem];
  const eng3b = new AssaScriptEngine(env);
  eng3b.start(`ifitem 装备:贝诺美斯Lv4棍棒,=,1,one\nprint BAD\nend\nlabel one\nifitem 装备:贝诺美斯Lv2棍棒,>=,1,bad\nifitem 贝诺美斯Lv4棍棒,>=,1,bad\nifitem 贝诺美斯Lv2棍棒,=,1,good\nprint BAD\nend\nlabel bad\nprint BAD\nend\nlabel good\nprint GOOD\nend`);
  runTicks(eng3b, 10);
  assert.ok(st.logs.some((l) => l.includes("GOOD")) && !st.logs.some((l) => l.includes("BAD")), "ifitem 装备:名字 只算装备着的；不带前缀的 ifitem 只算道具栏里的");
}

// 9. ISS-001 + ISS-002 回归：虚空之界/封印迷宫 30621~30624 在 readHitMap 大物件碰撞下全连通块无撞墙、无误踩、无环直达 30625
{
  const mapDir = new URL("../../gamedata/map/", import.meta.url);
  const mapset = new Map<number, number>();
  for (const raw of readFileSync(new URL("mapset.txt", mapDir), "latin1").split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    const cols = line.split(/\s+/);
    if (cols.length < 5) continue;
    const num = Number(cols[0]), walk = Number(cols[3]);
    if (!Number.isNaN(num)) mapset.set(num, walk);
  }
  const hitPoints = new Map<number, [number, number, number]>();
  for (const raw of readFileSync(new URL("hitpoints.txt", mapDir), "latin1").split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    const cols = line.split(/\s+/);
    if (cols.length < 4) continue;
    hitPoints.set(Number(cols[0]), [Number(cols[1]), Number(cols[2]), Number(cols[3])]);
  }
  const warps = new Map<number, Map<string, [number, number, number]>>();
  const inbound = new Map<number, Set<string>>();
  for (const raw of readFileSync(new URL("mapwarp.txt", mapDir), "latin1").split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    const parts = line.split(":");
    if (parts.length < 4) continue;
    const f = parts[2].split(",").map(Number), t = parts[3].split(",").map(Number);
    if (f.length < 3 || t.length < 3 || f.some(Number.isNaN) || t.some(Number.isNaN)) continue;
    if (!warps.has(f[0])) warps.set(f[0], new Map());
    warps.get(f[0])!.set(`${f[1]},${f[2]}`, [t[0], t[1], t[2]]);
    if (!inbound.has(t[0])) inbound.set(t[0], new Set());
    inbound.get(t[0])!.add(`${t[1]},${t[2]}`);
  }
  inbound.get(30621)?.add("25,22");
  // 十年前的封印迷宫（30611～30618）的传送点不在 mapwarp.txt 里，是 NPC 传送点（npc/genout/kingwarp.create 的 npcgen_warp）
  {
    let fl = -1, bx = -1, by = -1;
    for (const raw of readFileSync(new URL("../npc/genout/kingwarp.create", mapDir), "latin1").split(/\r?\n/)) {
      const line = raw.trim();
      let m: RegExpMatchArray | null;
      if ((m = line.match(/^floorid=(\d+)/))) fl = Number(m[1]);
      else if ((m = line.match(/^borncorner=(\d+),(\d+)/))) { bx = Number(m[1]); by = Number(m[2]); }
      else if ((m = line.match(/^enemy=npcgen_warp\|(\d+)\|(\d+)\|(\d+)/))) {
        const t = [Number(m[1]), Number(m[2]), Number(m[3])] as [number, number, number];
        if (!warps.has(fl)) warps.set(fl, new Map());
        warps.get(fl)!.set(`${bx},${by}`, t);
        if (!inbound.has(t[0])) inbound.set(t[0], new Set());
        inbound.get(t[0])!.add(`${t[1]},${t[2]}`);
      }
    }
  }
  const pastFloors = [30611, 30612, 30613, 30614, 30615, 30616, 30617, 30618];

  const patchedFloors = [30621, 30622, 30623, 30624];
  interface FloorInfo { w: number; h: number; wk: Uint8Array; comp: Int32Array; activeComps: Set<number>; }
  const floors = new Map<number, FloorInfo>();
  for (const fid of [...patchedFloors, 30625, 30626, 30627, 30628, ...pastFloors, 30619, 30689, 5540, 5542]) {
    const buf = readFileSync(new URL(`${fid < 10000 ? "poru" : "king"}/${fid}`, mapDir));
    const w = buf.readUInt16BE(40), h = buf.readUInt16BE(42), n = w * h;
    const tiles = new Uint16Array(n), objs = new Uint16Array(n);
    for (let i = 0; i < n; i++) {
      tiles[i] = buf.readUInt16BE(44 + i * 2);
      objs[i] = buf.readUInt16BE(44 + n * 2 + i * 2);
    }
    const mask = new Uint8Array(n);
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        const hp = hitPoints.get(objs[y * w + x]);
        if (!hp) continue;
        const [px, py, ph] = hp;
        for (let k = 0; k < py; k++) {
          for (let l = 0; l < px; l++) {
            const yy = y - k, xx = x + l;
            if (yy < 0 || xx >= w) continue;
            const idx = yy * w + xx;
            if (ph === 0) { if (mask[idx] !== 2) mask[idx] = 1; }
            else if (ph === 2) mask[idx] = 2;
          }
        }
      }
    }
    const fWarps = warps.get(fid)!;
    for (const key of fWarps.keys()) {
      const [wx, wy] = key.split(",").map(Number);
      if (wx >= 0 && wy >= 0 && wx < w && wy < h && mask[wy * w + wx] === 1) mask[wy * w + wx] = 0;
    }
    const wk = new Uint8Array(n);
    for (let i = 0; i < n; i++) {
      if (mask[i] === 1 || (tiles[i] === 0 && objs[i] === 0)) continue;
      const ow = mapset.get(objs[i]) ?? 0;
      if (ow === 1) wk[i] = (mapset.get(tiles[i]) ?? 0) === 1 ? 1 : 0;
      else if (ow === 2) wk[i] = 1;
    }
    const comp = new Int32Array(n).fill(-1);
    let cid = 0;
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        const idx = y * w + x;
        if (!wk[idx] || comp[idx] !== -1) continue;
        const q = [idx];
        comp[idx] = cid;
        for (let qi = 0; qi < q.length; qi++) {
          const cur = q[qi], cx = cur % w, cy = Math.floor(cur / w);
          for (const [dx, dy] of MOVE) {
            const nx = cx + dx, ny = cy + dy;
            if (nx < 0 || ny < 0 || nx >= w || ny >= h) continue;
            const ni = ny * w + nx;
            if (wk[ni] && comp[ni] === -1) { comp[ni] = cid; q.push(ni); }
          }
        }
        cid++;
      }
    }
    const activeComps = new Set<number>();
    for (const key of fWarps.keys()) {
      const [wx, wy] = key.split(",").map(Number);
      activeComps.add(comp[wy * w + wx]);
    }
    floors.set(fid, { w, h, wk, comp, activeComps });
  }
  const totalActiveComps = patchedFloors.reduce((n, fid) => n + floors.get(fid)!.activeComps.size, 0);
  assert.equal(totalActiveComps, 16, "30621~30624 在 readHitMap 下应有 16 个含传送点连通块");

  const skyKey = Object.keys(BUILTIN_SCRIPTS).find((k) => k.includes("精灵王·封印迷宫与天空之岛"))!;
  assert.ok(skyKey, "应存在精灵王·封印迷宫与天空之岛内置脚本");
  const skyLines = BUILTIN_SCRIPTS[skyKey].split("\n").map((l) => l.trim());
  const kzLabels = new Map<string, string[]>();
  let curLbl = "";
  for (const line of skyLines) {
    if (line.startsWith("label ")) { curLbl = line.slice(6).trim(); kzLabels.set(curLbl, []); }
    else if (curLbl && line && !line.startsWith(";")) kzLabels.get(curLbl)!.push(line);
  }

  const VIEW = 15;
  function clientWalk(fid: number, sx: number, sy: number, tx: number, ty: number, avoidWarps = false): { x: number; y: number; hitWarp: boolean } {
    const fl = floors.get(fid)!;
    const fWarps = warps.get(fid)!;
    const canEnter = (x: number, y: number) =>
      x >= 0 && y >= 0 && x < fl.w && y < fl.h && Math.abs(x - sx) <= VIEW && Math.abs(y - sy) <= VIEW && fl.wk[y * fl.w + x] === 1;
    const r = routeTo(sx, sy, tx, ty, (x, y) => !canEnter(x, y)
      || (avoidWarps && (x !== tx || y !== ty) && fWarps.has(`${x},${y}`)));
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
          const kx = k % W, ky = Math.floor(k / W);
          const isWarp = fWarps.has(`${kx},${ky}`);
          if (dist(k) < dist(best) && (!isWarp || dist(k) === 0)) best = k;
          if (dist(k) === 0) { q = []; break; }
          if (k !== start && isWarp) continue;
          for (let d = 0; d < 8; d++) {
            const nx = kx + MOVE[d][0], ny = ky + MOVE[d][1], nk = key(nx, ny);
            if (prev.has(nk) || !canEnter(nx, ny)) continue;
            prev.set(nk, [k, d]);
            next.push(nk);
          }
        }
        q = next;
      }
      const bfs: number[] = [];
      for (let k = best; k !== start; k = prev.get(k)![0]) bfs.unshift(prev.get(k)![1]);
      const [bx, by] = endOf(bfs);
      if (bfs.length > 0 && ((bx === tx && by === ty) || r.route.length === 0)) chosen = bfs;
    }
    let cx = sx, cy = sy;
    for (const d of chosen) {
      cx += MOVE[d][0]; cy += MOVE[d][1];
      if (fWarps.has(`${cx},${cy}`)) return { x: cx, y: cy, hitWarp: true };
    }
    return { x: cx, y: cy, hitWarp: false };
  }

  function simTo30625(startFid: number, startX: number, startY: number): number {
    let fid = startFid, x = startX, y = startY;
    const seen = new Set<string>();
    for (let step = 0; step < 250; step++) {
      if (fid === 30625) return step;
      const flCmds = kzLabels.get(`kz_f${fid}`);
      assert.ok(flCmds, `缺少楼层分发标签 kz_f${fid}`);
      let chosen = "";
      for (const cmd of flCmds) {
        if (!cmd.startsWith("ifpos ")) continue;
        const p = cmd.slice(6).split(",");
        if (p[0].includes("..")) {
          const [x1, x2] = p[0].split("..").map(Number), [y1, y2] = p[1].split("..").map(Number);
          if (x >= x1 && x <= x2 && y >= y1 && y <= y2) { chosen = p[2]; break; }
        } else {
          const px = Number(p[0]), py = Number(p[1]), r = Number(p[2]);
          if (Math.abs(x - px) <= r && Math.abs(y - py) <= r) { chosen = p[3]; break; }
        }
      }
      assert.ok(chosen, `楼层 ${fid} (${x},${y}) 未命中任何分发规则`);
      let cmds = kzLabels.get(chosen)!;
      if (cmds[0]?.startsWith("ifpos ")) {
        const p = cmds[0].slice(6).split(",");
        if (x === Number(p[0]) && y === Number(p[1])) { chosen = p[3]; cmds = kzLabels.get(chosen)!; }
      }
      const stateKey = `${fid}:${x},${y}:${chosen}`;
      assert.ok(!seen.has(stateKey), `虚空之界寻路死循环：${stateKey}（起点 ${startFid}(${startX},${startY})）`);
      seen.add(stateKey);
      for (const cmd of cmds) {
        if (cmd.startsWith("walkpos ")) {
          const [tx, ty] = cmd.slice(8).split(",").map(Number);
          const res = clientWalk(fid, x, y, tx, ty);
          assert.equal(res.hitWarp, false, `walkpos 误踩传送点：${fid} (${x},${y})->(${tx},${ty}) 踩中 (${res.x},${res.y}) in ${chosen}`);
          assert.ok(res.x === tx && res.y === ty, `walkpos 被墙阻挡：${fid} (${x},${y})->(${tx},${ty}) 停在 (${res.x},${res.y}) in ${chosen}`);
          x = res.x; y = res.y;
        } else if (cmd.startsWith("walkwarp ")) {
          const p = cmd.slice(9).split(",");
          const tx = Number(p[0]), ty = Number(p[1]);
          const res = clientWalk(fid, x, y, tx, ty, true);
          if (res.hitWarp) {
            const dst = warps.get(fid)!.get(`${res.x},${res.y}`)!;
            fid = dst[0]; x = dst[1]; y = dst[2];
          } else { x = res.x; y = res.y; }
          break;
        }
      }
    }
    assert.fail(`虚空之界寻路超步数未达 30625（起点 ${startFid}(${startX},${startY})）`);
  }

  let testedWarps = 0, testedTiles = 0, maxKzN = 0;
  for (const fid of patchedFloors) {
    const fl = floors.get(fid)!;
    for (const pt of inbound.get(fid) ?? []) {
      const [px, py] = pt.split(",").map(Number);
      if (!fl.activeComps.has(fl.comp[py * fl.w + px])) continue;
      maxKzN = Math.max(maxKzN, simTo30625(fid, px, py));
      testedWarps++;
    }
    for (let y = 0; y < fl.h; y++) {
      for (let x = 0; x < fl.w; x++) {
        if (!fl.wk[y * fl.w + x] || !fl.activeComps.has(fl.comp[y * fl.w + x])) continue;
        maxKzN = Math.max(maxKzN, simTo30625(fid, x, y));
        testedTiles++;
      }
    }
  }
  assert.ok(testedWarps >= 30 && testedTiles > 3000, "应覆盖全部入口传送点与全部可走格");
  assert.ok(maxKzN <= 24, `最大切图步数 ${maxKzN} 应远低于 80`);

  // 十年前的封印迷宫（30611～30618，打原石、宝石的地方）：站在任何能站人的格子上运行，都要照路线表走到封印之间 30619。
  // 路线表每一段（走到中转点、走到传送点旁、踩传送点）都要一次走到，不能撞墙、不能误踩别的传送点、不能兜圈。
  function simPast(startFid: number, startX: number, startY: number): number {
    let fid = startFid, x = startX, y = startY;
    const seen = new Set<string>();
    const inSpec = (sp: string, v: number) => {
      if (sp.includes("..")) { const [a, b] = sp.split("..").map(Number); return v >= a && v <= b; }
      return Number(sp) === v;
    };
    for (let step = 0; step < 400; step++) {
      if (fid === 30619) return step;
      const flCmds = kzLabels.get(`kp_f${fid}`);
      assert.ok(flCmds, `缺少楼层分发标签 kp_f${fid}`);
      let chosen = "";
      for (const cmd of flCmds) {
        if (!cmd.startsWith("ifpos ")) continue;
        const p = cmd.slice(6).split(",");
        if (p.length === 3 && inSpec(p[0], x) && inSpec(p[1], y)) { chosen = p[2]; break; }
      }
      assert.ok(chosen, `十年前的封印迷宫 ${fid} (${x},${y}) 未命中任何分发规则（起点 ${startFid}(${startX},${startY})）`);
      let cmds = kzLabels.get(chosen)!;
      if (cmds[0]?.startsWith("ifpos ")) {
        const p = cmds[0].slice(6).split(",");
        if (x === Number(p[0]) && y === Number(p[1])) { chosen = p[2]; cmds = kzLabels.get(chosen)!; }
      }
      const stateKey = `${fid}:${x},${y}:${chosen}`;
      assert.ok(!seen.has(stateKey), `十年前的封印迷宫寻路兜圈：${stateKey}（起点 ${startFid}(${startX},${startY})）`);
      seen.add(stateKey);
      const ww = cmds.find((c) => c.startsWith("walkwarp "));
      assert.ok(ww, `${chosen} 要有 walkwarp`);
      const [tx, ty] = ww!.slice(9).split(",").map(Number);
      const res = clientWalk(fid, x, y, tx, ty, true);
      assert.deepEqual([res.x, res.y], [tx, ty], `十年前的封印迷宫 ${fid} (${x},${y}) 走不到 (${tx},${ty})，停在 (${res.x},${res.y})（${chosen}）`);
      if (res.hitWarp) [fid, x, y] = warps.get(fid)!.get(`${tx},${ty}`)!;
      else { x = tx; y = ty; }
    }
    assert.fail(`十年前的封印迷宫寻路超步数未到 30619（起点 ${startFid}(${startX},${startY})）`);
  }
  let pastTiles = 0, pastMax = 0;
  for (const fid of pastFloors) {
    const fl = floors.get(fid)!;
    for (let y = 0; y < fl.h; y++) {
      for (let x = 0; x < fl.w; x++) {
        if (!fl.wk[y * fl.w + x] || !fl.activeComps.has(fl.comp[y * fl.w + x])) continue;
        pastMax = Math.max(pastMax, simPast(fid, x, y));
        pastTiles++;
      }
    }
  }
  assert.ok(pastTiles > 7000, `十年前的封印迷宫含传送点的区域全部可走格都要测到（${pastTiles}）`);
  assert.ok(pastMax <= 120, `十年前的封印迷宫最多走 ${pastMax} 段，应远低于 400`);

  function runGuide(floor: number, x: number, y: number, hint?: string, ticks = 200) {
    const st = mkState({ floor, x, y });
    let entry = 0;
    const env = makeEnv(st);
    env.partyCount = () => 5;
    env.floorEntry = () => entry;
    env.plainWalkable = (px, py) => !!floors.get(st.floor)?.wk[py * floors.get(st.floor)!.w + px]
      && !warps.get(st.floor)?.has(`${px},${py}`);
    env.quests = () => [{ name: "精灵王任务", state: "进行中", hint }];
    env.walkTo = (tx, ty, avoidWarps) => {
      const res = clientWalk(st.floor, st.x, st.y, tx, ty, avoidWarps);
      st.x = res.x;
      st.y = res.y;
      if (res.hitWarp) {
        assert.deepEqual([res.x, res.y], [tx, ty], `误踩传送点 ${st.floor} ${res.x},${res.y}，目标 ${tx},${ty}`);
        [st.floor, st.x, st.y] = warps.get(st.floor)!.get(`${res.x},${res.y}`)!;
        entry++;
      } else {
        assert.deepEqual([st.x, st.y], [tx, ty], `走不到 ${st.floor} ${tx},${ty}`);
      }
    };
    const engine = new AssaScriptEngine(env);
    engine.start(BUILTIN_SCRIPTS[skyKey]);
    try {
      runTicks(engine, ticks);
      assert.equal(engine.running, false, `应在迷宫出口或指引提示后结束：${st.floor}(${st.x},${st.y}) ${engine.status}`);
      assert.deepEqual(st.chats, [], "指引或寻路结束不能自动解散分身或聊天");
      assert.deepEqual(st.replies, []);
      // 两座迷宫寻路只准开「赶路逃跑」（只在这次脚本运行中有效）
      assert.deepEqual(Object.keys(st.flags).filter((k) => k !== "赶路逃跑"), []);
      return st;
    } finally {
      if (engine.running) engine.stop();
    }
  }

  const guidance = "当前阶段：收集宝石。下一步：补齐风之宝石。";
  // 封印之间（十年前）：走到海精灵玛丽娜丝、黑暗精灵王旁边再给阶段提示
  {
    const st = runGuide(30619, 14, 20, guidance);
    assert.ok(st.logs.some((line) => line.includes(guidance)));
    assert.deepEqual([st.floor, st.x, st.y], [30619, 20, 18], "在封印之间运行：走到玛丽娜丝旁边");
  }
  // 十年前的封印迷宫：真的跑引擎，从每一层的每个落点出发都走到封印之间、停在玛丽娜丝旁边，并给出阶段提示
  for (const fid of pastFloors) {
    for (const pt of inbound.get(fid) ?? []) {
      const [x, y] = pt.split(",").map(Number);
      const st = runGuide(fid, x, y, guidance, 3000);
      assert.deepEqual([st.floor, st.x, st.y], [30619, 20, 18], `十年前的封印迷宫续跑起点 ${fid}(${x},${y})`);
      assert.ok(st.logs.some((line) => line.includes(guidance)), `十年前的封印迷宫 ${fid}(${x},${y}) 走到后要给阶段提示`);
      assert.equal(st.flags["赶路逃跑"], true, "十年前的封印迷宫寻路开赶路逃跑");
    }
  }
  assert.equal(runGuide(30621, 25, 22).floor, 30620);
  for (const fid of [30625, 30626, 30627, 30628]) {
    for (const pt of inbound.get(fid) ?? []) {
      const [x, y] = pt.split(",").map(Number);
      assert.equal(runGuide(fid, x, y).floor, 30620, `封印迷宫续跑起点 ${fid}(${x},${y})`);
    }
  }
  assert.ok(runGuide(30670, 15, 9).logs.some((line) => line.includes("和他对话领取邦达霍恩")));

  // 同层传送的八个正常落点，以及每个落点可不经传送格走到的普通格，均可直接续跑。
  const voidFloor = floors.get(30689)!;
  const voidWarps = warps.get(30689)!;
  const starts = [[12, 34], [28, 11], [35, 26], [23, 51], [43, 49], [19, 38], [37, 19], [42, 29]];
  const seenVoid = new Set(starts.map(([x, y]) => `${x},${y}`));
  for (const [x, y] of starts) {
    const st = runGuide(30689, x, y);
    assert.deepEqual([st.floor, st.x, st.y], [30689, 45, 28], `虚空之界续跑起点 ${x},${y}`);
    assert.ok(st.logs.some((line) => line.includes("自行和柯黑穆肯对话开战")));
    for (const [dx, dy] of MOVE) {
      const nx = x + dx, ny = y + dy;
      const key = `${nx},${ny}`;
      if (!voidFloor.wk[ny * voidFloor.w + nx] || voidWarps.has(key) || seenVoid.has(key)) continue;
      seenVoid.add(key);
      starts.push([nx, ny]);
    }
  }
  assert.ok(seenVoid.size > 250);
  assert.equal(runGuide(30621, 25, 22).flags["赶路逃跑"], true, "封印迷宫寻路开赶路逃跑");
  assert.equal(runGuide(30689, 12, 34).flags["赶路逃跑"], true, "虚空之界寻路开赶路逃跑");

  // 踩错同层传送落进的死路区（落点本身就是要踩回去的传送格也算），以及虚空之界所有同层落点，都要能回正路走到柯黑穆肯面前。
  const voidLand = new Set<string>();
  for (const [, t] of voidWarps) if (t[0] === 30689) voidLand.add(`${t[1]},${t[2]}`);
  const warpComps = new Set<number>();
  for (const key of voidWarps.keys()) { const [x, y] = key.split(",").map(Number); warpComps.add(voidFloor.comp[y * voidFloor.w + x]); }
  let deadTiles = 0;
  for (let y = 0; y < voidFloor.h; y++) {
    for (let x = 0; x < voidFloor.w; x++) {
      const key = `${x},${y}`;
      if (!voidFloor.wk[y * voidFloor.w + x] || !warpComps.has(voidFloor.comp[y * voidFloor.w + x])) continue;
      if (voidWarps.has(key) && !voidLand.has(key)) continue; // 不会站在非落点的传送格上
      const st = runGuide(30689, x, y);
      assert.deepEqual([st.floor, st.x, st.y], [30689, 45, 28], `虚空之界死路区续跑起点 ${x},${y}`);
      deadTiles++;
    }
  }
  assert.ok(deadTiles > 380, `虚空之界含传送点的区域全部可走格都要测到（${deadTiles}）`);
  for (const [x, y] of [[32, 35], [12, 19], [24, 36], [9, 47], [33, 51], [20, 11], [24, 26], [12, 51], [29, 27]]) {
    assert.deepEqual(runGuide(30689, x, y).floor, 30689, `踩错落点 ${x},${y}`);
  }

  // 四圣石拿到钥匙后，走已有的现代波拉岛落点到泰坦洞穴。
  const fire = mkState({ floor: 5532, x: 29, y: 32, inv: ["岳之圣石", "涛之圣石", "岚之圣石", "埋龙王守护的钥匙"].map((name, i) => ({ slot: i + 9, name }) as InvItem) });
  const env = makeEnv(fire);
  env.quests = () => [{ name: "萨姆吉尔任务", state: "已完成" }, { name: "四圣石任务", state: "进行中" }];
  const plain = () => !warps.get(fire.floor)?.has(`${fire.x},${fire.y}`);
  env.plainWalkable = plain;
  let entry = 0;
  env.floorEntry = () => entry;
  env.walkTo = (tx, ty, avoidWarps) => {
    const target = clientWalk(fire.floor, fire.x, fire.y, tx, ty, avoidWarps);
    assert.deepEqual([target.x, target.y], [tx, ty], `现代波拉岛走不到 ${fire.floor}(${tx},${ty})`);
    fire.x = target.x;
    fire.y = target.y;
    if (target.hitWarp) {
      [fire.floor, fire.x, fire.y] = warps.get(fire.floor)!.get(`${target.x},${target.y}`)!;
      entry++;
    }
  };
  const flamePath = new AssaScriptEngine(env);
  flamePath.start(Object.entries(BUILTIN_SCRIPTS).find(([title]) => title.includes("四圣石任务"))![1]);
  try {
    for (let now = 1000; flamePath.running && fire.floor !== 5541 && now < 60_000; now += 250) flamePath.tick(now);
    assert.deepEqual([fire.floor, fire.x, fire.y], [5541, 0, 22]);
    assert.deepEqual(fire.chats, ["/qwarp 5542 30 16"]);
  } finally {
    flamePath.stop();
  }
}

// 8c. 3.0 阶段指引脚本：没接时自己说怎么接（含前置），进行中 / 已完成用 questhint 印服务端的指引，二选一的水城爱情故事互相提醒
{
  const runGuide = (title: string, quests: Record<string, [string, string?]>, inv: string[] = [], pets: string[] = []) => {
    const st = mkState({ floor: 7000, x: 100, y: 100, inv: inv.map((name, i) => ({ slot: 9 + i, name, pile: 1 } as InvItem)), pets: pets.map((name, i) => ({ slot: i, name, level: 1, state: "rest" } as PetInfo)) });
    const env = makeEnv(st);
    env.quests = () => Object.entries(quests).map(([name, [state, hint]]) => ({ name, state, hint }));
    const eng = new AssaScriptEngine(env);
    eng.start(BUILTIN_SCRIPTS[title]);
    for (let t = 1000; eng.running && t < 20000; t += 100) eng.tick(t);
    assert.equal(eng.running, false, `${title} 应该印完指引就结束`);
    assert.deepEqual(st.chats, [], `${title} 不该说话或传送`);
    assert.deepEqual(st.replies, [], `${title} 不该点 NPC 对话框`);
    return st.logs.join("\n");
  };
  const T = (n: string) => `【3.0指引】${n} (阶段指引)`;
  for (const n of ["金飞任务", "动物园任务", "神秘老人任务", "流浪铸造师", "盐矿任务", "水怪任务", "水城爱情故事A", "水城爱情故事B"]) {
    assert.ok(T(n) in BUILTIN_SCRIPTS, `缺少指引脚本 ${T(n)}`);
  }
  // 金飞：没接时按身上的推荐函 / 证明书 / 飞龙说下一步；进行中读服务端指引
  assert.match(runGuide(T("金飞任务"), {}), /还没接金飞任务.*3\.0任务行商/);
  assert.match(runGuide(T("金飞任务"), {}, ["打工少年的推荐函"]), /霍特雷敦/);
  assert.match(runGuide(T("金飞任务"), {}, ["捕捉飞龙证明书"]), /门的洞窟/);
  assert.match(runGuide(T("金飞任务"), {}, ["捕捉飞龙证明书"], ["加宝格恩"]), /飞龙都有了/);
  assert.match(runGuide(T("金飞任务"), { 金飞任务: ["进行中", "当前阶段：甲。下一步：乙。"] }), /当前阶段：甲。下一步：乙。/);
  assert.match(runGuide(T("金飞任务"), { 金飞任务: ["已完成", "当前阶段：金飞任务已完成。下一步：动物园。"] }), /金飞任务已完成/);
  // 前置没做时说先做什么
  assert.match(runGuide(T("动物园任务"), {}), /先做完金飞任务/);
  assert.match(runGuide(T("动物园任务"), { 金飞任务: ["已完成"] }), /沙利斯园长/);
  assert.match(runGuide(T("神秘老人任务"), { 金飞任务: ["已完成"] }), /先做完动物园任务/);
  assert.match(runGuide(T("神秘老人任务"), { 动物园任务: ["已完成"], 精灵王任务: ["进行中"] }), /先做完精灵王任务/);
  assert.match(runGuide(T("神秘老人任务"), { 动物园任务: ["已完成"], 精灵王任务: ["已完成"] }), /神秘老人接任务/);
  // 神秘老人不再是纪元门槛：指引里不能再说「进入 4.0」
  assert.doesNotMatch(BUILTIN_SCRIPTS[T("神秘老人任务")], /进入 4\.0/);
  assert.match(runGuide(T("流浪铸造师"), { 神秘老人任务: ["进行中"] }), /现在不收石头/);
  assert.match(runGuide(T("流浪铸造师"), { 神秘老人任务: ["已完成"] }, ["奇特的石头"]), /\(147,153\)/);
  assert.match(runGuide(T("盐矿任务"), { 金飞任务: ["已完成"] }), /91 级.*盐商比兹/);
  assert.match(runGuide(T("水怪任务"), { 金飞任务: ["已完成"] }), /邬莉叶.*巴克/);
  // 捉迷藏的里奥（单机补的，没有任务旗标）：没接时（任务日志里没有）印固定的说明——纪元、15 个点的顺序和第 1 点、奖励、可重复；进行中读服务端指引
  assert.ok(T("捉迷藏的里奥") in BUILTIN_SCRIPTS, "缺少里奥的指引脚本");
  const leoOff = runGuide(T("捉迷藏的里奥"), {});
  assert.match(leoOff, /身上没有「里奥的愿藏娃娃」（还没开始，或上一轮已经领过奖）/);
  assert.doesNotMatch(leoOff, /晋级|版本纪元导师/, "3.0-4.0 已对所有人开放：指引里不再提晋级、找导师");
  assert.doesNotMatch(leoOff, /背包各留 1 格/);
  assert.match(leoOff, /宠物栏要留 1 格/);
  assert.match(leoOff, /第 1 点是卡坦村外左方 \(215,92\)/);
  assert.match(leoOff, /15 阿布洞口前不远处 \(167,399\)/);
  assert.match(leoOff, /3 萨姆吉尔村内酒保上方（村内）\(126,64\)/);
  assert.match(leoOff, /一件随机素材.*一只随机 1 级宠物/);
  assert.match(leoOff, /重新开始，可以重复做/);
  assert.match(runGuide(T("捉迷藏的里奥"), { 捉迷藏的里奥: ["进行中", "当前阶段：愿藏娃娃 3/10。下一步：再找里奥对话。"] }), /愿藏娃娃 3\/10/);
  assert.doesNotMatch(runGuide(T("捉迷藏的里奥"), { 捉迷藏的里奥: ["进行中", "当前阶段：愿藏娃娃 3/10。下一步：再找里奥对话。"] }), /身上没有「里奥的愿藏娃娃」/);
  // 水城爱情故事 A / B 二选一
  assert.match(runGuide(T("水城爱情故事A"), { 金飞任务: ["已完成"] }), /100 级.*麦特说「卡蜜儿」/);
  assert.match(runGuide(T("水城爱情故事B"), { 金飞任务: ["已完成"] }), /100 级.*对莉娜说「卡蜜儿」/);
  assert.match(runGuide(T("水城爱情故事A"), { 水城爱情故事B: ["已完成"] }), /心之手环线做不了/);
  assert.match(runGuide(T("水城爱情故事B"), { 水城爱情故事A: ["进行中", "当前阶段：心之手环线（A）：x。下一步：y。"] }), /你走的是心之手环线/);
  assert.match(runGuide(T("水城爱情故事A"), { 水城爱情故事A: ["进行中", "当前阶段：心之手环线（A）：x。下一步：y。"] }), /心之手环线（A）：x/);
}

// 8d. 4.0 阶段指引脚本：没接时说怎么接、列出还差的前置；接了以后（进行中 / 已完成）用 questhint 印服务端的指引
{
  const runGuide40 = (title: string, quests: Record<string, [string, string?]>, inv: string[] = []) => {
    const st = mkState({ floor: 7300, x: 40, y: 48, inv: inv.map((name, i) => ({ slot: 9 + i, name, pile: 1 } as InvItem)) });
    const env = makeEnv(st);
    env.quests = () => Object.entries(quests).map(([name, [state, hint]]) => ({ name, state, hint }));
    const eng = new AssaScriptEngine(env);
    eng.start(BUILTIN_SCRIPTS[title]);
    for (let t = 1000; eng.running && t < 20000; t += 100) eng.tick(t);
    assert.equal(eng.running, false, `${title} 应该印完指引就结束`);
    assert.deepEqual(st.chats, [], `${title} 不该说话或传送`);
    assert.deepEqual(st.replies, [], `${title} 不该点 NPC 对话框`);
    return st.logs.join("\n");
  };
  const T = (n: string) => `【4.0指引】${n} (阶段指引)`;
  const names = ["小小战士大大志向", "火神祭任务", "火灵勇士任务", "火城黑虎任务", "风城小猪任务", "风城王子任务", "贪婪的林务局长", "水城顽皮公主", "讦谯龙任务"];
  // 地城古瓜官方是 3.0 的地城任务，标题是【3.0指引】，其余 4.0
  const TT = (n: string) => n === "小小战士大大志向" ? `【3.0指引】${n} (阶段指引)` : T(n);
  assert.ok(!(T("小小战士大大志向") in BUILTIN_SCRIPTS), "地城古瓜不该再标 4.0");
  for (const n0 of names) {
    const n = n0;
    const title = TT(n);
    assert.ok(title in BUILTIN_SCRIPTS, `缺少指引脚本 ${title}`);
    // 进行中、已完成都读服务端的指引
    assert.match(runGuide40(title, { [n]: ["进行中", "当前阶段：甲。下一步：乙。"] }), /当前阶段：甲。下一步：乙。/);
    assert.match(runGuide40(title, { [n]: ["已完成", `当前阶段：${n}已完成。下一步：丙。`] }), new RegExp(`${n}已完成`));
    assert.match(runGuide40(title, {}), new RegExp(`还没接${n}`));
    assert.doesNotMatch(BUILTIN_SCRIPTS[title], /进入 4\.0/, `${n}: 不该再有「进入 4.0」的纪元说法`);
  }
  // 讦谯龙任务没接时的说明：小象区、雷诛的路线说法要和服务端指引一致
  const gan = runGuide40(T("讦谯龙任务"), {});
  assert.match(gan, /还没接讦谯龙任务/);
  assert.match(gan, /分级练级 → 五兄弟的山寨/);
  assert.match(gan, /分级练级 → 吉鲁北玛摩那斯区/);
  assert.match(gan, /活捉时不要带分身，否则会被分身打死/);
  assert.doesNotMatch(gan, /抓宠定位/); // 抓宠定位已取消（2026-11-27 用户定）
  assert.match(gan, /石头洞穴只是备用路线/);
  assert.doesNotMatch(gan, /别的路都是死路/);
  // 没接时列出还差的前置，做完的不列
  const lumber = runGuide40(T("贪婪的林务局长"), { 成人礼: ["已完成"], 金飞任务: ["已完成"], 火城黑虎任务: ["已完成"] });
  assert.match(lumber, /前置还差：风城小猪任务/);
  assert.match(lumber, /前置还差：风城王子任务/);
  assert.doesNotMatch(lumber, /前置还差：(成人礼|金飞任务|火城黑虎任务)/);
  // 地城古瓜：原版接任务（fight-kuga REQUEST）要 ENDEV=84，神秘老人照原版保留为前置
  assert.match(runGuide40(TT("小小战士大大志向"), { 金飞任务: ["已完成"], 精灵王任务: ["已完成"] }), /前置还差：神秘老人任务/);
  assert.match(runGuide40(T("火灵勇士任务"), { 成人礼: ["已完成"], 金飞任务: ["已完成"] }), /前置还差：火神祭任务/);
  assert.match(runGuide40(T("火神祭任务"), { 成人礼: ["已完成"], 金飞任务: ["已完成"] }), /德夫 \(13,10\)/);
  // 前置：火神祭、火城黑虎、水城顽皮公主（4.0 的源头任务）要先完成 2.5 精灵王（3.0-4.0 已对所有人开放，不用再找导师开启）；
  // 神秘老人不是它们的原版前置（npc REQUEST 只要 LV、成人礼、金飞，公主再加黑虎），不能列
  for (const n of ["火神祭任务", "火城黑虎任务", "水城顽皮公主"]) {
    const pre = n === "水城顽皮公主" ? { 成人礼: ["已完成"], 金飞任务: ["已完成"], 火城黑虎任务: ["已完成"] } : { 成人礼: ["已完成"], 金飞任务: ["已完成"] };
    const out = runGuide40(T(n), pre as Record<string, [string]>);
    assert.match(out, /前置还差：精灵王任务/, `${n}: 没做完精灵王要提醒`);
    assert.doesNotMatch(out, /版本纪元导师|晋级/, `${n}: 不再提找导师、晋级`);
    assert.match(out, /要先完成 2\.5 精灵王任务/, `${n}: 纪元前置写成先完成 2.5 精灵王`);
    assert.doesNotMatch(out, /神秘老人/, `${n}: 神秘老人不是原版前置`);
    assert.doesNotMatch(runGuide40(T(n), { ...pre, 精灵王任务: ["已完成"] } as Record<string, [string]>), /前置还差/, `${n}: 前置都做完就不列`);
  }
  // 黑虎：没接但身上有葳娜的缎带 → 晚上找查拉
  assert.match(runGuide40(T("火城黑虎任务"), {}, ["葳娜的缎带"]), /带着缎带.*查拉 \(6,24\)/);
  assert.doesNotMatch(runGuide40(T("火城黑虎任务"), {}, ["葳娜的缎带"]), /前置还差/);
}

// 8f. 漆黑洞窟·宠物转生（用户 2026-11-27：只寻路到精灵王面前）：路线和「漆黑洞窟全程」共用片段 @qh_*，不另贴一份；
//     开跑前检查玛蕾菲雅（有、只有一只、79 级、没出战 / 骑乘）、要转的宠物、人物 80 级、四个洞窟；到精灵王面前不对话
{
  const PET = Object.keys(RAW_SCRIPTS).find((k) => k.startsWith("【2.5主线】漆黑洞窟·宠物转生"))!;
  const FULL = Object.keys(RAW_SCRIPTS).find((k) => k.startsWith("【1.82转生】漆黑洞窟全程"))!;
  assert.ok(PET && FULL, "要有漆黑洞窟·宠物转生与漆黑洞窟全程");
  const route = SHARED_SNIPPETS.find((s) => s.text.includes("label @qh_go\n"));
  assert.ok(route, "漆黑路线要是共用片段");
  for (const k of [PET, FULL]) {
    const raw = RAW_SCRIPTS[k];
    assert.match(raw, /^goto @qh_go$/m, `${k}: 走路线用 goto @qh_go`);
    assert.ok(!/^(chmap|waitmap 320\d\d)[ ,]/m.test(raw) && (raw.match(/^walkpos /gm) ?? []).length <= 1, `${k}: 洞窟里的路要用共用片段，不要自己再贴一份`);
    assert.ok(!/^talk (漆黑的守护兽|帖拉所伊朵|守门人)$/m.test(raw), `${k}: 头目、守门人在片段里`);
  }
  const pet = RAW_SCRIPTS[PET];
  assert.ok(!/^talk 精灵王$/m.test(pet) && !/^dlgauto /m.test(pet), "宠物转生只寻路，不代对话");
  assert.match(pet, /\nlabel qh_arch16\ngoto @qh_gate\n/, "宠物转生不问 16F 考古家，直接找守门人");
  assert.match(pet, /\nlabel qh_king\ncall @qh_king_walk\n(?:;.*\n)*walkpos 31,30\nprint /, "到精灵王殿走到精灵王面前（31,30），印下一步");
  assert.ok(!/^set (抓非1级宠|控血抓宠|猛毒抓宠|自动抓宠),/m.test(pet), "宠物转生不抓宠，不动抓宠开关");

  // 开跑前检查：不符合的印原因后停下，不传送
  const base = () => ({
    quests: [{ name: "成人礼", state: "已完成" }, { name: "精灵王任务", state: "进行中" },
      { name: "琉璃洞窟(一)", state: "已完成" }, { name: "深红洞窟", state: "已完成" }, { name: "玄黄洞窟(一)", state: "已完成" }, { name: "碧青的洞窟", state: "已完成" }],
    pets: [
      { slot: 0, name: "玛蕾菲雅", level: 79, state: "rest", hp: 300 } as PetInfo,
      { slot: 1, name: "帖拉所伊朵", level: 120, state: "battle", hp: 900 } as PetInfo,
    ],
    level: 120,
  });
  const run = (o: ReturnType<typeof base>) => {
    const st = mkState({ pets: o.pets });
    const env = makeEnv(st);
    env.quests = () => o.quests;
    env.status = () => ({ level: o.level, hp: 900, maxHp: 900, mp: 100, maxMp: 100, name: "测试侠" } as S2CStatus);
    const eng = new AssaScriptEngine(env);
    eng.start(RAW_SCRIPTS[PET]);
    runTicks(eng, 30);
    if (eng.running) eng.stop("test");
    return st;
  };
  const stopped = (st: MockState, re: RegExp, why: string) => {
    assert.ok(st.logs.some((l) => re.test(l)), `${why}：要印原因（${st.logs.join(" / ")}）`);
    assert.ok(!st.chats.some((c) => c.startsWith("/qwarp")), `${why}：要停下，不能出发`);
  };
  { const o = base(); o.pets = o.pets.filter((p) => !p.name.includes("玛蕾")); stopped(run(o), /没有玛蕾菲雅/, "没带玛蕾菲雅"); }
  { const o = base(); o.pets[0].level = 60; stopped(run(o), /还没到 79 级.*MM记忆/, "玛蕾菲雅不到 79"); }
  { const o = base(); o.pets.push({ slot: 2, name: "玛蕾菲雅", level: 79, state: "rest", hp: 1 } as PetInfo); stopped(run(o), /不只一只玛蕾菲雅/, "两只玛蕾菲雅"); }
  { const o = base(); o.pets[0].state = "battle"; o.pets[1].state = "rest"; stopped(run(o), /正在出战/, "玛蕾菲雅出战中"); }
  { const o = base(); o.pets[1].level = 79; stopped(run(o), /没有 80 级以上的宠物/, "没有能转的宠物"); }
  { const o = base(); o.level = 79; stopped(run(o), /80 级以上/, "人物不到 80"); }
  { const o = base(); o.quests = o.quests.filter((q) => q.name !== "碧青的洞窟"); stopped(run(o), /四个洞窟/, "四个洞窟没做完"); }
  { const o = base(); o.quests = o.quests.filter((q) => q.name !== "精灵王任务"); stopped(run(o), /黑蛙王/, "精灵王任务没接"); }
  // 条件都对：出发去 1F 入口
  { const st = run(base()); assert.ok(st.chats.includes("/qwarp 32001 28 26"), `条件都对要出发去漆黑 1F：${st.logs.join(" / ")}`); }
}

// 7a7. 玛蕾菲雅·一条龙（喂满那一段）用到的引擎指令（2026-11-29）：按格位指定宠物（#3、玛蕾菲雅#3、#变量）、petvar 空位 / 出战 / 骑乘、petstore / petfetch / petpool / poolvar（寄放栏里的宠物）、
//      stashbag / unstashbag / itemfetch / itemvar / stashvar（寄放道具）、print 里的 {变量}
{
  const mm = (o: Partial<PetInfo> = {}) => ({ slot: 2, name: "玛蕾菲雅", level: 1, state: "rest", hp: 100, maxHp: 200, exp: 0, nextExp: 100,
    ext: { alloc: [25, 25, 25, 25] } as PetInfo["ext"], ...o } as PetInfo);
  const run = (src: string, st: MockState, tweak?: (env: ScriptEnv) => void, ticks = 40) => {
    const env = makeEnv(st);
    tweak?.(env);
    const eng = new AssaScriptEngine(env);
    eng.start(src);
    runTicks(eng, ticks);
    const wasRunning = eng.running;
    if (eng.running) eng.stop("done");
    return { eng, wasRunning };
  };
  const said = (st: MockState, kw: string) => st.logs.some((l) => l.includes(kw));

  // 按格位指定宠物：同时有三只玛蕾菲雅时，petvar / ifpet 成长点 / petinfo / useitem / chpet 都能指定第几格；「名字#N」格位上不是这个名字就当没有
  {
    const st = mkState({ inv: [{ slot: 9, id: 1, name: "项链", pile: 1 } as InvItem], pets: [mm({ slot: 0, ext: { alloc: [30, 30, 30, 30] } as PetInfo["ext"] }), { slot: 1, name: "乌力", level: 5, state: "battle" } as PetInfo,
      mm({ slot: 2, level: 65, ext: { alloc: [50, 40, 50, 41] } as PetInfo["ext"] }), mm({ slot: 4, state: "battle", ext: { alloc: [10, 11, 12, 13] } as PetInfo["ext"] })] });
    const used: [number, number][] = [], states: string[] = [];
    run(`let k=3
petvar a,#k,合
petvar b,玛蕾菲雅#5,体
petvar c,玛蕾菲雅#2,等级
petvar d,#4,等级
petvar e,玛蕾菲雅#3,等级
petvar f,玛蕾菲雅#5,出战
petvar g,玛蕾菲雅#3,出战
petvar h,玛蕾菲雅,合
ifpet 成长点:玛蕾菲雅#k.腕,=,40,Y1
print BAD1
label Y1
ifpet 成长点:玛蕾菲雅#5.合,=,46,Y2
print BAD2
label Y2
ifpet 成长点:玛蕾菲雅#2.合,=,-1,Y3
print BAD3
label Y3
petinfo 玛蕾菲雅#k
useitem =项链,k
chpet 5,0
chpet k,1
print R {a} {b} {c} {d} {e} {f} {g} {h}
end`, st, (env) => {
      env.useItem = (s, t) => { used.push([s, t]); };
      env.petState = (s, m) => { states.push(`${s}:${m}`); };
    });
    assert.ok(!said(st, "BAD"), `格位写法：${st.logs.join(" | ")}`);
    assert.ok(said(st, "R 181 10 -1 -1 65 1 0 120"), `petvar：#k = 第 3 格合计 181、玛蕾菲雅#5 体 10、第 2 格是乌力（玛蕾菲雅#2 = -1）、#4 空格 -1、第 5 格出战 1、第 3 格出战 0、只写名字 = 第一只（合计 120）：${st.logs.join(" | ")}`);
    assert.ok(said(st, "玛蕾菲雅 Lv65：成长率 体 50　腕 40　耐 50　敏 41"), "petinfo 玛蕾菲雅#k 读第 3 格");
    assert.deepEqual(used, [[9, 3]], "useitem 道具,k：目标是第 3 格（slot + 1）");
    assert.deepEqual(states, ["4:rest", "2:battle"], "chpet 5,0 让第 5 格休息；chpet k,1 让第 3 格出战");
  }

  // petvar 骑乘：这一格的宠物正在骑（1 / 0）
  {
    const st = mkState({ pets: [{ slot: 0, name: "骑宠", level: 5, state: "ride" } as PetInfo, mm({ slot: 1 })] });
    run("petvar a,#1,骑乘\npetvar b,#2,骑乘\npetvar c,#3,骑乘\nprint RIDE {a} {b} {c}\nend", st);
    assert.ok(said(st, "RIDE 1 0 -1"), st.logs.join(" | "));
  }

  // petvar 空位,栏位：宠物栏第一个空格是第几格（从 1 起），满了是 0
  {
    const st = mkState({ pets: [mm({ slot: 0 }), mm({ slot: 1 }), mm({ slot: 3 })] });
    run("petvar f,空位,栏位\nprint FREE {f}\nend", st);
    assert.ok(said(st, "FREE 3"), "第 3 格是空的");
    const st2 = mkState({ pets: [0, 1, 2, 3, 4].map((i) => mm({ slot: i })) });
    run("petvar f,空位,栏位\nprint FREE {f}\nend", st2);
    assert.ok(said(st2, "FREE 0"), "宠物栏满了回 0");
  }

  // petstore 栏位 / petfetch 序号 / itemfetch 道具名[,件数]：送服务端 /petstore /petfetch /itemfetch；petpool 向服务端要清单
  {
    const st = mkState();
    run("let k=4\npetstore k\npetstore 9\npetstore 0\nlet p=2\npetfetch p\npetfetch 0\npetpool 玛蕾菲雅\npetpool\nitemfetch 地灵石,6\nitemfetch 水灵石\nitemfetch\nend", st);
    assert.deepEqual(st.chats, ["/petstore 4", "/petfetch 2", "/petpool 玛蕾菲雅", "/petpool", "/itemfetch 地灵石 6", "/itemfetch 水灵石"],
      `栏位只收 1~5、序号只收 ≥1；不写件数 = 全部（不带数）：${st.chats.join(" | ")}`);
    assert.ok(said(st, "petstore 要写宠物栏第几格"), "栏位不对要说一声");
  }

  // stashbag 保留|…：背包里名字对不上的道具按名字存进寄放（每种名字一条 /itemstore），记下存了几件（存在 env.saveMemo，重跑还在）；stash_left = 背包里还没存进去的格数；
  // unstashbag 照记的取回；itemvar 数件数；stashvar 数记下的件数；itemstore / itemfetch 单独存取也记账
  {
    const mkBag = () => mkState({ inv: [
      { slot: 9, id: 1, name: "项链", pile: 1 }, { slot: 10, id: 2, name: "牛肉", pile: 1 }, { slot: 11, id: 2, name: "牛肉", pile: 1 }, { slot: 12, id: 3, name: "斧头", pile: 1 },
      { slot: 13, id: 4, name: "地灵石", pile: 1 }, { slot: 14, id: 5, name: "水灵项链", pile: 1 }] as InvItem[] });
    const memo: Record<string, string> = {};
    const pool: string[] = [];
    const hook = (st: MockState, cap: number) => (env: ScriptEnv) => {
      env.loadMemo = (k) => memo[k] ?? null;
      env.saveMemo = (k, v) => { memo[k] = v; };
      env.sendChat = (text) => {
        st.chats.push(text);
        let m: RegExpExecArray | null;
        if ((m = /^\/itemstore (\S+)$/.exec(text))) for (const it of [...st.inv]) if (it.name === m[1] && pool.length < cap) { st.inv.splice(st.inv.indexOf(it), 1); pool.push(it.name); }
        if ((m = /^\/itemfetch (\S+)(?: (\d+))?$/.exec(text))) { let n = m[2] ? Number(m[2]) : 99; while (n-- > 0 && pool.includes(m[1])) { pool.splice(pool.indexOf(m[1]), 1); st.inv.push({ slot: 20 + st.inv.length, id: 9, name: m[1], pile: 1 } as InvItem); } }
      };
    };
    const st = mkBag();
    run("stashbag =项链|=地灵石|灵项链\nstashvar sv\nitemvar nb,牛肉\nprint S {stash_left} {sv} {nb}\nend", st, hook(st, 30), 40);
    assert.deepEqual(st.chats, ["/itemstore 牛肉", "/itemstore 斧头"], `保留的（项链、地灵石、水灵项链）不动，别的每种名字一条：${st.chats.join(" | ")}`);
    assert.ok(said(st, "S 0 3 0") && st.inv.map((i) => i.name).join() === "项链,地灵石,水灵项链", `存完 stash_left 0、记了 3 件、背包里牛肉 0 件：${st.logs.join(" | ")}`);
    assert.deepEqual(JSON.parse(memo["stash:测试侠"]), { 牛肉: 2, 斧头: 1 }, "记账（按名字、几件）");
    const st2 = mkState({ inv: [{ slot: 9, id: 1, name: "项链", pile: 1 } as InvItem] });
    run("unstashbag\nstashvar sv\nprint U {stash_left} {sv}\nend", st2, hook(st2, 30), 40);
    assert.deepEqual(st2.chats, ["/itemfetch 牛肉 2", "/itemfetch 斧头 1"], `照记的名字与件数取回：${st2.chats.join(" | ")}`);
    assert.ok(said(st2, "U 0 0") && Object.keys(JSON.parse(memo["stash:测试侠"])).length === 0 && pool.length === 0, "取回之后记录清空；寄放里原有的（这里没有）不碰");
    // 寄放放不下：存一半，stash_left 是还留在背包里的格数，记账只记真存进去的
    pool.length = 0;
    const st3 = mkBag();
    run("stashbag =项链|=地灵石|灵项链\nprint F {stash_left}\nend", st3, hook(st3, 1), 40);
    assert.ok(said(st3, "F 2") && pool.length === 1, `寄放只放得下 1 件：背包里剩 2 格没存进去：${st3.logs.join(" | ")}`);
    assert.deepEqual(JSON.parse(memo["stash:测试侠"]), { 牛肉: 1 }, "只记真存进去的");
    // stashforget：划掉记录后 unstashbag 不再取它（它留在寄放里）
    pool.length = 0;
    const st4 = mkBag();
    run("stashbag =项链|=地灵石|灵项链\nstashforget 斧头\nunstashbag\nend", st4, hook(st4, 30), 60);
    assert.ok(st4.chats.some((c) => c.startsWith("/itemfetch 牛肉")) && !st4.chats.some((c) => c.startsWith("/itemfetch 斧头")), `划掉的斧头不取回：${st4.chats.join(" | ")}`);
    assert.ok(pool.includes("斧头"), "斧头留在寄放里");
    // dropbag：名字对不上保留的全丢到地上（地面一时满了等几秒再丢）；itemstore：存一种道具、不记账
    const st5 = mkBag();
    const dropped: string[] = [];
    run("dropbag =项链|=地灵石|灵项链\nprint D {stash_left}\nend", st5, (env) => { env.dropItem = (slot) => { const it = st5.inv.find((i) => i.slot === slot); if (it) { st5.inv.splice(st5.inv.indexOf(it), 1); dropped.push(it.name); } }; }, 60);
    assert.ok(said(st5, "D 0") && dropped.join() === "牛肉,牛肉,斧头" && st5.inv.map((i) => i.name).join() === "项链,地灵石,水灵项链", `dropbag：${dropped} ${st5.inv.map((i) => i.name)}`);
    const st6 = mkBag();
    let blocked = 3;
    run("dropbag =项链\nprint D {stash_left}\nend", st6, (env) => { env.dropItem = (slot) => { if (blocked-- > 0) return; const it = st6.inv.find((i) => i.slot === slot); if (it) st6.inv.splice(st6.inv.indexOf(it), 1); }; }, 400);
    assert.ok(said(st6, "D 0"), `地面一时满了：等几次再丢，最终丢完：${st6.logs.join(" | ")}`);
    const st7 = mkBag();
    run("itemstore 牛肉\nstashvar sv\nprint I {sv}\nend", st7, hook(st7, 30), 40);
    assert.deepEqual(st7.chats, ["/itemstore 牛肉"], "itemstore 送一条指令");
    assert.deepEqual(JSON.parse(memo["stash:测试侠"]), { 牛肉: 1 }, "itemstore 不记账（记录还是原来的）");
  }

  // 等级上限（玛蕾菲雅恢复记忆的进度）：petvar / poolvar 的「上限」；服务端写 0 = 不限，脚本里读到 999
  {
    const st = mkState({ pets: [mm({ slot: 0, ext: { alloc: [50, 50, 50, 50], limit: 25 } as PetInfo["ext"] }), mm({ slot: 1, ext: { alloc: [50, 50, 50, 50] } as PetInfo["ext"] })] });
    const pool = [{ pool: 1, name: "玛蕾菲雅", level: 1, alloc: [1, 2, 3, 4], custom: "", limit: 10 }, { pool: 2, name: "玛蕾菲雅", level: 1, alloc: [1, 2, 3, 4], custom: "", limit: 0 }];
    run("petvar a,#1,上限\npetvar b,#2,上限\npetvar c,#3,上限\npoolvar d,1,上限\npoolvar e,2,上限\npoolvar f,3,上限\nprint L {a} {b} {c} {d} {e} {f}\nend", st, (env) => { env.poolPets = () => pool; });
    assert.ok(said(st, "L 25 999 -1 10 999 -1"), `上限：${st.logs.join(" | ")}`);
  }

  // poolvar 变量,第几只,项：读 petpool 回的清单（数量、序号、等级、体 腕 耐 敏 合）；没有那一只 -1
  {
    const st = mkState();
    const pool = [{ pool: 1, name: "玛蕾菲雅", level: 1, alloc: [50, 50, 50, 50], custom: "满石玛蕾菲雅" }, { pool: 4, name: "玛蕾菲雅", level: 61, alloc: [30, 31, 32, 33], custom: "" }];
    run("poolvar c,0,数量\npoolvar i,2,序号\npoolvar l,2,等级\npoolvar t,2,体\npoolvar d,2,敏\npoolvar s,2,合\npoolvar x,3,等级\npoolvar g1,1,名:满石\npoolvar g2,2,名:满石\nprint P {c} {i} {l} {t} {d} {s} {x} {g1} {g2}\nend", st, (env) => { env.poolPets = () => pool; });
    assert.ok(said(st, "P 2 4 61 30 33 126 -1 1 0"), `poolvar：${st.logs.join(" | ")}`);
    const st2 = mkState();
    run("poolvar c,0,数量\nprint N {c}\nend", st2);
    assert.ok(said(st2, "N 0"), "没有清单：数量 0");
  }

  // memoset / memoget：记一个数在浏览器里（按角色名分开），重跑还在；没记过是 -1
  {
    const store: Record<string, string> = {};
    const st = mkState();
    run("memoget k1,a\nmemoset k1,7\nmemoget k1,b\nlet c=3\nmemoset k2,c\nmemoget k2,d\nmemoset k1,-1\nmemoget k1,e\nprint M {a} {b} {d} {e}\nend", st, (env) => { env.loadMemo = (k) => store[k] ?? null; env.saveMemo = (k, v) => { store[k] = v; }; });
    assert.ok(said(st, "M -1 7 3 -1"), `memo：${st.logs.join(" | ")}`);
    assert.deepEqual(Object.keys(store).sort(), ["m:测试侠:k1", "m:测试侠:k2"], "按角色名分开存");
  }

  // print 里的 {变量}：只换脚本里定义过的变量，别的原样留着
  {
    const st = mkState();
    run("let a=7\nlet w=问我\nprint 数 {a} 字 {w} 没定义 {nope}\nend", st);
    assert.ok(said(st, "数 7 字 问我 没定义 {nope}"), st.logs.join(" | "));
  }
}

// 8d2b. set 够数停遇敌 / itemvar 空位（2026-11-29）：送 /eo stopitem 给服务端；写 0 取消；脚本停下时自动取消
{
  const st = mkState({ inv: [{ slot: 9, name: "项链" }, { slot: 10, name: "地灵石" }, { slot: 11, name: "地灵石" }] as never });
  const env = makeEnv(st);
  const eng = new AssaScriptEngine(env);
  eng.start("itemvar a,=地灵石\nitemvar b,空位\nlet a=a+b\nset 够数停遇敌,地灵石,a\nprint 数 {a} 空 {b}\npause 等");
  runTicks(eng, 20);
  assert.ok(st.logs.some((l) => l.includes("数 14 空 12")), `itemvar 空位：${st.logs.join(" | ")}`);
  assert.deepEqual(st.chats, ["/eo stopitem 地灵石 14"]);
  eng.stop("t");
  assert.deepEqual(st.chats, ["/eo stopitem 地灵石 14", "/eo stopitem off"], "脚本停下时取消");
  const st2 = mkState({});
  const eng2 = new AssaScriptEngine(makeEnv(st2));
  eng2.start("set 够数停遇敌,地灵石,3\nset 够数停遇敌,0\npause 等");
  runTicks(eng2, 20);
  eng2.stop("t");
  assert.deepEqual(st2.chats, ["/eo stopitem 地灵石 3", "/eo stopitem off"], "写 0 取消；已经取消的停下时不再送一次");
}

// 8d3. 玛蕾菲雅·一条龙里「喂满」那一段的静态约定与「喂不喂」规则（v25mm.ts，2026-11-29）。
//      一条龙从头跑到尾的全流程（假世界：宠物栏 / 寄放栏、打灵石、镶 / 验 / 喂、改名、道具寄放、倒下、重跑……）在 mm9dragon.test.ts；
//      这里只放脚本文字上的约定和 judge 那一段的定点用例（一键喂满等七套单独脚本已在 2026-11-29 删掉，原来测它们的整套假世界测试一起删了）
{
  const TITLE = Object.keys(RAW_SCRIPTS).find((t) => t.startsWith("【2.5主线】玛蕾菲雅·一条龙"))!;
  assert.ok(TITLE, "一条龙要在");
  const src = RAW_SCRIPTS[TITLE];
  // 静态：喂不喂的规则、丢项链、不弹窗、不买
  assert.ok(!/^choose\b/m.test(src) && !/^buy\b/m.test(src) && !/玛蕾菲雅精华专柜/.test(src.replace(/^;.*$/gm, "")), "开头不弹窗、不去专柜买");
  assert.ok(/^if q,>,4,discard$/m.test(src) && /^if mv,>=,50,discard_full$/m.test(src) && /^if ga,>=,3,feed$/m.test(src) && /^label jd_norm$/m.test(src), "规则：稍差 / 很差丢；本项 50 丢；还好 a≥3 喂、普通只在 a=1 且 b 是奇数时喂");
  assert.ok(/^doffitem 灵项链$/m.test(src) && !/^trash\b/m.test(src), "丢项链用 doffitem（灵石项链是任务道具类，服务端 /trash 不收）");
  assert.ok(!/^pause\b/m.test(src) && !/^waituser\b/m.test(src), "中间不停下来问玩家");
  assert.ok(/^label lost\nstopeo\ncheck 战败次数,>=,2,farm_dead\n/m.test(src) && /^check 人物血%,>=,35,loop$/m.test(src), "倒下一次补血回去接着打，倒下两次才停；补不上血停下说明");
  assert.ok(src.split("\n").filter((l) => /^ifitem 空位,<=,留格,fm\d_done$/.test(l)).length === 4 && src.split("\n").filter((l) => /^iffight fm\d_capd$/.test(l)).length === 8, "打灵石满包：先停遇敌、等这一场打完、等 1.5 秒再数一次空位，真的满才回村");
  assert.ok(/^let 留格=0$/m.test(src), "留格默认 0（祖母收一颗灵石才给项链，背包满着也能换）");
  assert.ok(/^call @flags_save$/m.test(src) && /^call @flags_restore$/m.test(src) && /^label \.end\.\n/m.test(src), "改过的开关开头记下、结束恢复");
  assert.ok(/^stashbag =项链\|=地灵石\|=水灵石\|=火灵石\|=风灵石\|灵项链$/m.test(src) && /^call drop_flowers$/m.test(src) && /^unstashbag$/m.test(src) && /^chname ms,满石玛蕾菲雅$/m.test(src) && /^petstore ms$/m.test(src) && /^petfetch pidx$/m.test(src), "整理背包、改名、存寄放、按序号取");
  // 四个洞窟：楼层、灵石、灵兽、守人门槛都对得上资料（打灵石的块是一条龙里四个洞窟各一块）
  for (const [floor, stone, beast, lv] of [[21001, "地灵石", "地灵兽", 65], [21201, "水灵石", "水灵兽", 65], [30001, "火灵石", "火灵兽", 65], [11201, "风灵石", "风灵兽", 70]] as const) {
    assert.ok(new RegExp(`^qwarp ${floor},\\d+,\\d+$`, "m").test(src) && src.includes(`check 人物等级,<,${lv},fm`) && src.includes(`要${stone}`) && src.includes(`打${beast}`), `${stone}：洞窟楼层 ${floor}、Lv${lv} 门槛`);
  }
  // 喂不喂的定点用例：把脚本里 judge 那一段单独拿出来，给定 q（1 很好 2 还好 4 普通 5 差）、本项 mv、对项 ov
  {
    const i = src.indexOf("label judge\n"), j = src.indexOf("label discard_full\n");
    const seg = src.slice(i, j);
    const decide = (q: number, mv: number, ov: number) => {
      const st = mkState({});
      const eng = new AssaScriptEngine(makeEnv(st));
      eng.start(`dim q,0\ndim mv,0\ndim ov,0\ndim ga,0\ndim gb,0\ndim gh,0\ndim gq,0\ndim gm,0\nlet q=${q}\nlet mv=${mv}\nlet ov=${ov}\ngoto judge\n${seg}\nlabel feed\nprint R_FEED\nend\nlabel discard\nprint R_DISC\nend\nlabel discard_full\nprint R_FULL\nend`);
      runTicks(eng, 60);
      return st.logs.find((l) => l.includes("R_"))?.replace(/.*R_/, "") ?? "?";
    };
    const cases: [number, number, number, string, string][] = [
      [2, 48, 50, "DISC", "(50,50,48,50) 遇到「还好」要丢，等「很好」"], [1, 48, 50, "FEED", "(50,50,48,50) 遇到「很好」喂"],
      [2, 49, 49, "FEED", "两项都 49，「还好」喂"], [4, 49, 49, "FEED", "两项都 49，「普通」喂"], [1, 49, 49, "FEED", "两项都 49，「很好」也喂"],
      [2, 47, 50, "FEED", "本项差 3，「还好」照喂"], [2, 40, 50, "FEED", "本项差 10，「还好」照喂"], [2, 48, 49, "FEED", "a=2、b=1：「还好」喂"],
      [2, 49, 50, "DISC", "a=1、b=0（偶数）：「还好」丢"], [2, 49, 48, "DISC", "a=1、b=2（偶数）：「还好」丢"], [2, 49, 47, "FEED", "a=1、b=3（奇数）：「还好」喂"],
      [4, 49, 50, "DISC", "a=1、b=0：「普通」丢"], [4, 48, 49, "DISC", "a=2：「普通」丢"], [4, 40, 40, "DISC", "a=10：「普通」丢"], [4, 49, 45, "FEED", "a=1、b=5（奇数）：「普通」喂"],
      [5, 40, 40, "DISC", "稍差 / 很差：丢"], [1, 50, 40, "FULL", "本项已经 50：丢"], [2, 50, 50, "FULL", "本项已经 50：丢"],
    ];
    for (const [q, mv, ov, want, why] of cases) assert.equal(decide(q, mv, ov), want, `${why}（q=${q} 本项 ${mv} 对项 ${ov}）`);
    // 一定收敛：从各种起点（四项各 25~50），随机抽品质，按规则喂，直到本项 / 对项都 50（模拟：品质 2/9 很好、3/9 还好、2/9 普通、1/9 稍差、1/9 很差）；合计不减、不会连续两步不增
    const eff: Record<number, [number, number]> = { 1: [2, 0], 2: [2, -1], 4: [1, -1], 5: [-1, 0] };
    const qs = [1, 1, 2, 2, 2, 4, 4, 5, 5];
    let seed = 99;
    const rnd = () => { seed = (seed * 1664525 + 1013904223) % 4294967296; return seed / 4294967296; };
    for (let t = 0; t < 400; t++) {
      let mv = 25 + Math.floor(rnd() * 26), ov = 25 + Math.floor(rnd() * 26), idle = 0, steps = 0;
      const rule = (q: number) => { const a = 50 - mv, b = 50 - ov; if (a < 1) return false; if (q === 1) return true; if (q === 2) return a >= 3 || (a === 2 && b >= 1) || (a === 1 && b % 2 === 1); if (q === 4) return a === 1 && b % 2 === 1; return false; };
      while (mv < 50 && steps++ < 2000) {
        const q = qs[Math.floor(rnd() * 9)];
        if (!rule(q)) continue;
        const before = mv + ov;
        mv = Math.min(50, mv + eff[q][0]); ov = Math.max(0, Math.min(50, ov + eff[q][1]));
        const after = mv + ov;
        assert.ok(after >= before, "合计不减少");
        idle = after === before ? idle + 1 : 0;
        assert.ok(idle < 2, "不会连续两步不增");
      }
      assert.equal(mv, 50, "本项一定收敛到 50");
    }
  }


  // 宠物转生按原名「玛蕾菲雅」认她（宠物原名不变，满石玛蕾菲雅是自订的名字、另外存）
  {
    const tr = Object.keys(RAW_SCRIPTS).find((t) => t.includes("漆黑洞窟·宠物转生"))!;
    assert.ok(RAW_SCRIPTS[tr].includes("玛蕾菲雅") && !/满石/.test(RAW_SCRIPTS[tr]), "宠物转生按原名「玛蕾菲雅」认她，改名不影响");
  }
}

// 8e. 内置脚本只能用引擎认得的指令（打错字，例如 walkpso，引擎会静默略过、整套脚本悄悄跑偏）
{
  const engineSrc = readFileSync(new URL("../src/assascript.ts", import.meta.url), "utf8");
  const body = engineSrc.slice(engineSrc.indexOf("export class AssaScriptEngine"));
  const known = new Set([...body.matchAll(/^\s+case "([a-z]+)":/gm)].map((m) => m[1]));
  known.add("label");
  assert.ok(known.has("walkpos") && known.has("ifquest") && !known.has("petskill"), `引擎指令清单抓得不对：${[...known].join(" ")}`);
  for (const [name, src] of Object.entries(BUILTIN_SCRIPTS)) {
    for (const raw of src.split("\n")) {
      const l = raw.trim();
      if (!l || l.startsWith(";") || l.startsWith("'") || l.startsWith("//") || (l.endsWith(":") && !l.includes(" "))) continue;
      const cmd = l.split(" ")[0].toLowerCase();
      assert.ok(known.has(cmd), `${name}: 「${l}」的指令 ${cmd} 引擎不认得`);
    }
  }
}

// 8f. 四圣石任务脚本（2026-11-27）：遇敌石不能被当成真的圣石；交宠自动、中间不暂停；任务宠被设成出战 / 骑乘时说明白再停
{
  const [FOUR_TITLE, FOUR] = Object.entries(BUILTIN_SCRIPTS).find(([title]) => title.includes("四圣石任务"))!;
  const ENCOUNTER_STONES = ["岳之遇敌石", "涛之遇敌石", "岚之遇敌石"]; // 服务端 encounteritems.go 的三颗复制品
  const REAL = ["岳之圣石", "涛之圣石", "岚之圣石", "炎之圣石"];

  // 原因重现：ifitem 是「名字包含」比对，旧名字「涛之圣石(遇敌用)」会被当成已经有涛之圣石；新名字不会
  const have = (name: string, key: string) => {
    const st = mkState({ inv: [{ slot: 9, name, pile: 1 } as InvItem] });
    const eng = new AssaScriptEngine(makeEnv(st));
    eng.start(`ifitem ${key},>=,1,yes\nprint NO\nend\nlabel yes\nprint YES\nend`);
    runTicks(eng, 10);
    return st.logs.some((l) => l.includes("YES"));
  };
  assert.ok(have("涛之圣石(遇敌用)", "涛之圣石"), "旧名字包含「涛之圣石」，会被脚本当成真的（这就是 bug 的原因）");
  for (const stone of ENCOUNTER_STONES) {
    for (const key of REAL) assert.ok(!have(stone, key), `${stone} 不该被 ifitem ${key} 当成真的圣石`);
    for (const key of REAL) assert.ok(!stone.includes(key) && !key.includes(stone), `${stone} 和 ${key} 互相包含`);
  }
  assert.ok(have("涛之圣石", "涛之圣石"), "真的涛之圣石照样认得");

  // 脚本里每个 ifitem / ifpet 的名字都不会误把遇敌石算进去
  for (const m of FOUR.matchAll(/^ifitem ([^,]+),/gm)) {
    for (const stone of ENCOUNTER_STONES) assert.ok(!stone.includes(m[1]) || m[1] === "空位", `四圣石脚本的 ifitem ${m[1]} 会把 ${stone} 算进去`);
  }

  // 没有任何暂停：交宠全自动（服务端只收任务专用宠，出战 / 骑乘中的不交）；只有任务宠被设成出战 / 骑乘才停下来说明
  assert.ok(!/^pause\b|^waituser\b|交任务宠/m.test(FOUR), "四圣石脚本不该再有 pause / waituser / 交任务宠 设定");
  assert.ok(/ifpet 可交:鲁乌,<,1,busy_luu/.test(FOUR) && /ifpet 可交:迪欧,<,1,busy_dio/.test(FOUR) && /ifpet 可交:爱丽儿队的加美,<,1,busy_gami/.test(FOUR), "交宠前要确认任务宠没有被设成出战 / 骑乘");

  // 带着三颗遇敌石、任务进行中、手上没有真圣石：照样先去泰坦队（不能跳去炎之圣石 / 交萨姆吉尔）
  {
    const st = mkState({ floor: 500, x: 300, y: 300, inv: ["泰坦部队的通行证", ...ENCOUNTER_STONES, "龙王的守护"].map((name, i) => ({ slot: 9 + i, name, pile: 1 } as InvItem)) });
    const env = makeEnv(st);
    env.quests = () => [{ name: "萨姆吉尔任务", state: "已完成" }, { name: "四圣石任务", state: "进行中" }];
    const eng = new AssaScriptEngine(env);
    eng.start(FOUR);
    runTicks(eng, 40);
    eng.stop("done");
    const log = st.logs.join("\n");
    assert.ok(/泰坦|qwarp/.test(log + st.chats.join("")), `带遇敌石也该去泰坦队：${log}`);
    assert.ok(!/龙王的守护交给|炎之圣石|交给海底洞窟的萨姆吉尔/.test(log), `带遇敌石不该跳去后面的步骤：${log}`);
  }

  // 泰坦队长交宠：全自动，没有暂停；任务宠被设成出战时说明白再停，不去开对话
  for (const petState of ["rest", "battle", "ride"] as const) {
    const st = mkState({ floor: 5532, x: 20, y: 16, inv: ["泰坦部队的通行证"].map((name, i) => ({ slot: 9 + i, name, pile: 1 } as InvItem)),
      pets: [{ slot: 0, name: "鲁乌", level: 1, state: petState } as PetInfo] });
    const env = makeEnv(st);
    env.quests = () => [{ name: "萨姆吉尔任务", state: "已完成" }, { name: "四圣石任务", state: "进行中" }];
    env.nearbyNpcs = () => [{ id: 7, name: "泰坦队长", x: 31, y: 13, kind: "npc" }];
    const talked: number[] = [];
    let onYes: (() => void) | undefined;
    env.talk = (id) => {
      talked.push(id);
      st.npcWin = { t: "NpcWindow", id, kind: "message", buttons: 12, seq: 1, text: "太好了！你把鲁乌带回来了！我的战力又加强不少～～" } as S2CNpcWindow;
      onYes = () => { st.pets = []; st.inv.push({ slot: 10, name: "岳之圣石", pile: 1 } as InvItem); };
    };
    env.replyNpc = (_w, button) => { if (button === 4) onYes?.(); st.npcWin = null; };
    const eng = new AssaScriptEngine(env);
    eng.start(FOUR);
    let sawPause = false;
    for (let now = 1000, i = 0; i < 80 && eng.running; i++, now += 250) { eng.tick(now); if (eng.paused) sawPause = true; }
    eng.stop("done");
    assert.ok(!sawPause, `${petState}: 交宠不该暂停`);
    if (petState === "rest") {
      assert.ok(talked.length > 0 && st.inv.some((i) => i.name === "岳之圣石"), "休息中的任务宠：自动交给泰坦队长，拿到岳之圣石");
    } else {
      assert.equal(talked.length, 1, `${petState}: 只开一次对话（看到队长要收鲁乌才发现它在出战 / 骑乘）`);
      assert.ok(st.replies.every((r) => r.button === 8), `${petState}: 对话框只能点 NO(8) 收掉，不能点 YES：${JSON.stringify(st.replies)}`);
      assert.ok(st.logs.some((l) => l.includes("正在出战或骑乘")), `${petState}: 要说明鲁乌在出战 / 骑乘`);
      assert.ok(st.pets.length === 1 && !st.inv.some((i) => i.name === "岳之圣石"), "宠物没动、没拿到圣石");
    }
  }
  assert.ok(FOUR_TITLE.includes("四圣石"));
}

// 7y. 原版道具店样式的买道具清单（ShopWindow.plain，单机 NPC：任务行商、素材行商的清单、初级军需官等）：buy 按名字找项、直接回传「第几项|1」（不经过数量窗与确认窗）、
//     清单重开后核对钱 / 声望 / 背包；没有的项就按「0」退回上一层换下一类；钱不够 / 被锁住 / 背包满：印原因、不卡死、脚本接着跑
{
  type It = { name: string; sealed?: boolean; state?: string; act?: string; info?: string };
  const plain = (title: string, items: It[], o: { sellOnly?: boolean } = {}): S2CShopWindow => ({
    t: "ShopWindow", id: 9, seq: 9371, mode: "buy", title, msg: "", main: "说明", what: "", level: "", realy: "", full: "", stone: "", sellOnly: o.sellOnly ?? true,
    maxGold: 0, fame: 0, rest: 0, plain: true, purse: [], sections: [],
    items: items.map((i) => ({ name: i.name, level: 0, price: 0, image: 0, info: i.info ?? "", sealed: !!i.sealed, slot: 0, pile: 0, fame: -1, cur: "", costs: [{ unit: "声望", amount: 10 }], state: i.state ?? "", act: i.act ?? "", unitText: "", priceText: "", noPrice: false })),
  });
  /** 假服务端：onShop(win, data, st)（data 是回传的「第几项|个数」或「0」）里设下一个窗口 / 改背包；rep 记所有回传 */
  const mkP = (first: S2CShopWindow | null, onShop: (w: S2CShopWindow, data: string, st: MockState) => void) => {
    const st = mkState();
    st.shopWin = first;
    const env = makeEnv(st);
    const rep: string[] = [];
    env.replyShop = (w, data) => { rep.push(data); st.shopWin = null; onShop(w, data, st); };
    const run = (src: string, steps = 80) => {
      const eng = new AssaScriptEngine(env);
      eng.start(src);
      let now = 1_000_000;
      for (let i = 0; i < steps && eng.running; i++) { eng.tick(now); now += 600; }
      if (eng.running) eng.stop("done");
      return eng;
    };
    return { st, rep, run };
  };
  const quest = (extra: It[] = []) => plain("3.0任务行商", [{ name: "圣兽之鳞" }, { name: "伊甸托运行李三件礼包" }, { name: "打工少年的推荐函" }, ...extra]);
  const give = (st: MockState, id: number, name: string) => st.inv.push({ slot: 9 + st.inv.length, id, name, pile: 1 } as InvItem);
  const after = "\nprint AFTER\nend";

  // 1) 照脚本原样的写法（talk 之后 buy 名字,1、button 0、ifitem）：只买 1 件，直接回传「第几项|1」，清单重开后 ifitem 通过
  {
    const w = mkP(quest(), (_win, data, st) => { if (data === "3|1") { give(st, 19696, "打工少年的推荐函"); st.shopWin = quest(); } });
    w.run("buy 打工少年的推荐函,1\nbutton 0\nifitem 打工少年的推荐函,>=,1,got\nprint NOGOT\nend\nlabel got\nprint GOT\nend");
    assert.deepEqual(w.rep, ["3|1", "0"], "按名字找到第 3 项，回传 3|1（只买 1 件，不经过数量窗与确认窗），再 button 0 关窗：" + w.rep.join(" "));
    assert.ok(w.st.logs.some((l) => l.includes("GOT")) && !w.st.logs.some((l) => l.includes("NOGOT")), "ifitem 通过");
    assert.ok(w.st.logs.some((l) => l.includes("成交 1 件")), "日志印成交：" + w.st.logs.join(" | "));
  }
  // 1b) 圣兽之鳞（第 1 项）、不写数量（默认 1）；buy 之后写 button 确定 不动（免得被服务端当成返回）
  {
    const w = mkP(quest(), (_win, data, st) => { if (data === "1|1") { give(st, 13085, "圣兽之鳞"); st.shopWin = quest(); } });
    w.run("buy 圣兽之鳞\nbutton 确定\nbutton 0\nifitem 圣兽之鳞,>=,1,got\nprint NOGOT\nend\nlabel got\nprint GOT\nend");
    assert.deepEqual(w.rep, ["1|1", "0"], "button 确定 不动：" + w.rep.join(" "));
    assert.ok(w.st.logs.some((l) => l.includes("GOT")) && w.st.logs.some((l) => l.includes("没动")), w.st.logs.join(" | "));
  }
  // 2) 一次买两件：重复两次，每次一件
  {
    let n = 0;
    const w = mkP(quest(), (_win, data, st) => { if (data === "1|1") { n++; give(st, 13085, "圣兽之鳞"); st.shopWin = quest(); } });
    w.run("buy 圣兽之鳞,2\nend");
    assert.equal(n, 2, "买两件：" + w.rep.join(" "));
    assert.deepEqual(w.rep, ["1|1", "1|1"]);
  }
  // 3) 失败：找不到 / 锁住 / 钱不够（清单重开、什么都没变）/ 清单没来——都印原因、不卡死、脚本接着跑
  {
    const nf = mkP(quest(), () => {});
    nf.run("buy 不存在的货,1" + after);
    assert.deepEqual(nf.rep, [], "找不到：不回传");
    assert.ok(nf.st.logs.some((l) => l.includes("找不到「不存在的货」")) && nf.st.logs.some((l) => l.includes("AFTER")));

    const lk = mkP(quest([{ name: "天空之羽", sealed: true, state: "版本未到" }]), () => {});
    lk.run("buy 天空之羽,1" + after);
    assert.deepEqual(lk.rep, [], "锁住的项不回传");
    assert.ok(lk.st.logs.some((l) => l.includes("被锁住") && l.includes("版本未到")) && lk.st.logs.some((l) => l.includes("AFTER")));

    // 单机清单的锁住原因写在说明区：第一行是版本行「版本 X，未达到。」，其他原因在第二行（不再有 state）
    const lk2 = mkP(quest([{ name: "天空之羽", sealed: true, info: "版本 3.0-4.0，未达到。\n双击传送。" }, { name: "深层羽毛", sealed: true, info: "版本 2.5，已达到。\n要先亲自走到那一层一次，才能买。" }]), () => {});
    lk2.run("buy 天空之羽,1\nbuy 深层羽毛,1" + after);
    assert.deepEqual(lk2.rep, [], "锁住的项不回传");
    assert.ok(lk2.st.logs.some((l) => l.includes("被锁住") && l.includes("版本 3.0-4.0，未达到。")), "版本没到：写版本行");
    assert.ok(lk2.st.logs.some((l) => l.includes("被锁住") && l.includes("要先亲自走到那一层一次")), "其他原因：写第二行");

    const broke = mkP(quest(), (_win, _d, st) => { st.shopWin = quest(); }); // 声望不够：服务端只送一句话，清单照样重开
    broke.run("buy 圣兽之鳞,1\nifitem 圣兽之鳞,>=,1,got" + after + "\nlabel got\nprint GOT\nend");
    assert.deepEqual(broke.rep, ["1|1"]);
    assert.ok(broke.st.logs.some((l) => l.includes("没买成")) && !broke.st.logs.some((l) => l.includes("GOT")) && broke.st.logs.some((l) => l.includes("AFTER")), broke.st.logs.join(" | "));

    const dead = mkP(quest(), () => {}); // 回传后清单再没来
    dead.run("buy 圣兽之鳞,1" + after);
    assert.ok(dead.st.logs.some((l) => l.includes("没买成")) && dead.st.logs.some((l) => l.includes("AFTER")), "清单没重开：超时不卡死");
  }
  // 4) 素材行商第一层也是道具店样式（2026-11-28）：分类行（act = enter）点一下进下一层清单；脚本只给货品名，自己进类找、找不到按「0」退回换下一类；
  //     要先确认的兑换（act = deal：骑乘证、买宠物……）脚本不替玩家决定，印原因、不回传、不卡死
  {
    const cats = ["物理素材", "精灵素材"];
    const top = () => plain("合成素材行商", cats.map((c) => ({ name: c, act: "enter" })));
    const list = (c: number) => plain(cats[c], c === 0 ? [{ name: "龙骨化石×5包" }] : [{ name: "千年花×5包" }, { name: "神木×5包" }], { sellOnly: false });
    const w = mkP(top(), (win, data, st) => {
      if (win.title === "合成素材行商") st.shopWin = list(Number(data.split("|")[0]) - 1);
      else if (data === "0") st.shopWin = top();
      else if (data === "1|1" && win.title === "精灵素材") { give(st, 11899, "千年花(10)×5包"); st.shopWin = list(1); }
    });
    w.run("buy 千年花,1\nbutton 0\nbutton 0\nifitem 千年花(10)×5包,>=,1,got\nprint NOGOT\nend\nlabel got\nprint GOT\nend");
    assert.deepEqual(w.rep, ["1|1", "0", "2|1", "1|1", "0", "0"], "进物理素材没有千年花 → 「0」退回 → 进精灵素材 → 买第 1 项 → button 0 回分类 → button 0 关窗：" + w.rep.join(" "));
    assert.ok(w.st.logs.some((l) => l.includes("GOT")) && !w.st.logs.some((l) => l.includes("NOGOT")) && w.st.logs.some((l) => l.includes("成交 1 件")), "千年花包买到：" + w.st.logs.join(" | "));
    // 到处都没有：每个分类只进一次，最后明确失败，脚本接着往下
    const w2 = mkP(top(), (win, data, st) => { st.shopWin = win.title === "合成素材行商" ? list(Number(data.split("|")[0]) - 1) : data === "0" ? top() : win; });
    w2.run("buy 不存在的货,1" + after);
    assert.deepEqual(w2.rep, ["1|1", "0", "2|1", "0"], "每类进一次：" + w2.rep.join(" "));
    assert.ok(w2.st.logs.some((l) => l.includes("找不到「不存在的货」")) && w2.st.logs.some((l) => l.includes("AFTER")), w2.st.logs.join(" | "));
    // 锁住的分类不进
    const lockedTop = () => plain("合成素材行商", [{ name: "物理素材", act: "enter", sealed: true, state: "版本未到" }]);
    const w3 = mkP(lockedTop(), () => {});
    w3.run("buy 龙骨化石,1" + after);
    assert.deepEqual(w3.rep, [], "锁住的分类不回传");
    assert.ok(w3.st.logs.some((l) => l.includes("AFTER")));
  }
  // 4b) 要先确认的兑换（act = deal）：buy 名字 / 行号都不回传，印「要先确认」，脚本接着跑
  {
    const rides = () => plain("中级点券商城", [{ name: "左迪洛斯骑乘证", act: "deal" }, { name: "四维洗点重置", act: "deal" }]);
    const w = mkP(rides(), () => {});
    w.run("buy 左迪洛斯,1" + after);
    assert.deepEqual(w.rep, [], "要确认的兑换不回传");
    assert.ok(w.st.logs.some((l) => l.includes("要先确认")) && w.st.logs.some((l) => l.includes("AFTER")), w.st.logs.join(" | "));
    const w2 = mkP(rides(), () => {});
    w2.run("buy 2,1" + after);
    assert.deepEqual(w2.rep, [], "按行号也不回传");
    assert.ok(w2.st.logs.some((l) => l.includes("要先确认")), w2.st.logs.join(" | "));
  }
  // 5) 旧式（非 plain）道具店照旧：buy 直接回传，不核对
  {
    const old = plain("柯奥的武器店", [{ name: "贝诺美斯Lv1投掷斧头" }]);
    old.plain = false;
    const w = mkP(old, () => {});
    w.run("buy 贝诺美斯Lv1投掷斧头,1\nend");
    assert.deepEqual(w.rep, ["1|1"], "旧式道具店 buy 的行为没变");
    assert.ok(!w.st.logs.some((l) => l.includes("成交") || l.includes("没买成")), "旧式不印成交 / 没买成");
  }
}

// 7z. 旧式道具店的 buy 不受影响；talk 对战斗型 NPC 的距离；@clone_clr_ret
{
  // 8) 旧式道具店的 buy 照旧（直接回传、不核对）
  {
    const st = mkState({ shopWin: { t: "ShopWindow", id: 1, seq: 1, mode: "buy", title: "", msg: "", main: "", items: [{ name: "大片的肉", slot: 0 }, { name: "回复药", slot: 1 }] } as unknown as S2CShopWindow });
    const eng = new AssaScriptEngine(makeEnv(st));
    eng.start("buy 回复药,2\nend");
    runTicks(eng, 5);
    assert.deepEqual(st.shopReplies, ["2|2"]);
  }
  // 9) talk 对战斗型 NPC：距离 2 先靠近一格（那一格是平地才走）、紧贴着先转向再发话；柜台挡着（不是平地）就照旧直接发话
  {
    const mkTalk = (npcX: number, npcY: number, plain: boolean | undefined, canWalk = true) => {
      const st = mkState({ x: 10, y: 10, npcs: [{ id: 5, name: "PC团盗贼", x: npcX, y: npcY, kind: "npc" }] });
      const env = makeEnv(st);
      const ev: string[] = [];
      env.talk = (id) => { ev.push(`talk${id}@${st.x},${st.y}`); };
      env.turn = (d) => { ev.push(`turn${d}`); };
      const walk = env.walkTo;
      env.walkTo = (x, y, a) => { ev.push(`walk${x},${y}`); if (canWalk) walk(x, y, a); };
      if (plain !== undefined) env.plainWalkable = () => plain;
      const eng = new AssaScriptEngine(env);
      eng.start("talk PC团盗贼\nprint DONE\nend");
      let now = 1_000_000;
      for (let i = 0; i < 40 && eng.running; i++) { eng.tick(now); now += 600; }
      if (eng.running) eng.stop("done");
      return { ev, logs: st.logs };
    };
    // 向右 2 格：靠到 (11,10)，转向右（脚本方向 6 → 服务端 5），再发话
    const r2 = mkTalk(12, 10, true);
    assert.deepEqual(r2.ev, ["walk11,10", "turn5", "talk5@11,10"], "距离 2：先走一格再面对再发话：" + r2.ev.join(" "));
    // 柜台挡着 / 没有平地信息：直接发话（不走冤枉路）
    assert.deepEqual(mkTalk(12, 10, false).ev, ["turn5", "talk5@10,10"], "那一格不是平地：不走，转向后直接发话（隔柜台服务端要玩家面向它）");
    assert.deepEqual(mkTalk(12, 10, undefined).ev, ["turn5", "talk5@10,10"], "不知道是不是平地：不走，转向后直接发话");
    // 走不过去（目标格有东西挡）：3 秒后不报错、照样发话，脚本接着跑
    const stuck = mkTalk(12, 10, true, false);
    assert.ok(stuck.ev.includes("talk5@10,10") && stuck.logs.some((l) => l.includes("DONE")), "走不动也不报错：" + stuck.ev.join(" "));
    // 紧贴着：转向后发话（下方 → 脚本方向 0 → 服务端 7）
    assert.deepEqual(mkTalk(10, 11, true).ev, ["turn7", "talk5@10,10"], "距离 1：先转向再发话");
    // 斜对角 2 格 (12,12)：靠到 (11,11)，转向右下（脚本方向 7 → 服务端 6）
    assert.deepEqual(mkTalk(12, 12, true).ev, ["walk11,11", "turn6", "talk5@11,11"], "斜着 2 格也行");
  }
  // 9b) talk 隔柜台的 NPC（24H 大厅地方特产品贩卖员 (27,37)：柜台 x=26 走不上去，客人站 x≤25）：
  //     服务端 faceToFace 要「2 格内同一直线 + 面向」，所以要走到 (25,37) 一类正对面隔一格的平地、转向、再发话；以前没对齐就直接发话，店窗不开
  {
    const mkCounter = (sx: number, sy: number) => {
      const st = mkState({ floor: 2009, x: sx, y: sy, npcs: [{ id: 9, name: "地方特产品贩卖员", x: 27, y: 37, kind: "npc" }] });
      const env = makeEnv(st);
      const ev: string[] = [];
      env.talk = (id) => { ev.push(`talk${id}@${st.x},${st.y}`); };
      env.turn = (d) => { ev.push(`turn${d}`); };
      const walk = env.walkTo;
      env.walkTo = (x, y, a) => { ev.push(`walk${x},${y}`); walk(x, y, a); };
      env.plainWalkable = (x, y) => x <= 25 && x >= 11 && y >= 28 && y <= 47; // 柜台（x=26）和后面都走不上去
      const eng = new AssaScriptEngine(env);
      eng.start("talk 地方特产品贩卖员\nprint DONE\nend");
      let now = 1_000_000;
      for (let i = 0; i < 40 && eng.running; i++) { eng.tick(now); now += 600; }
      if (eng.running) eng.stop("done");
      return { ev, logs: st.logs };
    };
    assert.deepEqual(mkCounter(20, 35).ev, ["walk25,37", "turn5", "talk9@25,37"], "远处：走到正对面隔一格，转向右，再发话");
    assert.deepEqual(mkCounter(25, 36).ev, ["walk25,37", "turn5", "talk9@25,37"], "距离 2 没对齐（差 1 行）：先走到对齐的格子");
    assert.deepEqual(mkCounter(25, 37).ev, ["turn5", "talk9@25,37"], "已经正对面隔一格：转向后发话，不乱走");
    assert.deepEqual(mkCounter(25, 39).ev, ["turn4", "talk9@25,39"], "斜对角 2 格也算对齐：只转向（右上 → 服务端 4）再发话");
  }
  // 10) @clone_clr_ret 可以 call、可以用好几处；收不掉就提示后结束；本来没分身不多发
  {
    const mkParty = (partyAfter: number) => {
      let party = 3;
      const st = mkState();
      const env = makeEnv(st);
      env.partyCount = () => party;
      env.sendChat = (t) => { st.chats.push(t); if (t === "/clone clear") party = partyAfter; };
      return { st, env };
    };
    const src = "call @clone_clr_ret\nprint ONE\ncall @clone_clr_ret\nprint TWO\nend";
    const a = mkParty(1);
    const e1 = new AssaScriptEngine(a.env);
    e1.start(src);
    runTicks(e1, 40);
    assert.ok(a.st.logs.some((l) => l.includes("ONE")) && a.st.logs.some((l) => l.includes("TWO")), "一个脚本 call 两次都能返回");
    assert.equal(a.st.chats.filter((c) => c === "/clone clear").length, 1, "第二次已经没分身：不多发 /clone clear");
    const b = mkParty(3);
    const e2 = new AssaScriptEngine(b.env);
    e2.start(src);
    runTicks(e2, 40);
    assert.ok(!b.st.logs.some((l) => l.includes("ONE")) && b.st.logs.some((l) => l.includes("没收掉")), "收不掉：提示并结束，不往下跑");
    assert.ok(expandSnippets("goto @clone_clr").text.includes("label @clone_clr\n") && !expandSnippets("goto @clone_clr").text.includes("@clone_clr_ret"), "原来的 @clone_clr 还在、没被动");
  }

}

// 走路目标格被挡住（人停在目标旁边 1 格、1.5 秒没动）：当作到了、接着往下跑；这一拍不能抛错（以前掉进 walkTo(this.waitWalk[0]) 读到 null）
{
  const st = mkState({ x: 10, y: 10 });
  const env = makeEnv(st);
  env.walkTo = () => { /* 走不上去：人原地不动 */ };
  const eng = new AssaScriptEngine(env);
  eng.start("walkpos 11,10\nprint ARRIVED\nend");
  let now = 1_000_000;
  for (let i = 0; i < 40 && eng.running; i++) { eng.tick(now); now += 300; } // 一拍都不能抛错
  assert.ok(st.logs.some((l) => l.includes("ARRIVED")), "贴在旁边 1.5 秒没动：当作到了，接着跑");
}

console.log("PASS assascript.test.ts (engine checks, 弥生 quest-log simulations, built-in script checks, King quest maze simulations)");
