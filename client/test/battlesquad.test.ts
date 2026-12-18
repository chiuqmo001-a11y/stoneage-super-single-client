// 手动指挥陪打队友（用户 2026-12-02 定）的客户端流程测试：不画画面，直接驱动 BattleScreen 的指令流程。
// 运行：node test/battlesquad.test.ts
(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
const { BattleScreen, setBattleSpeed } = await import("../src/battle.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

const base = { name: "", sprite: 100000, level: 100, hp: 500, maxHp: 500, mp: 100, maxMp: 100, rideName: "", rideLevel: 0, rideHp: 0, rideMaxHp: 0, fallSprite: 0 };
const fighters = [
  { ...base, slot: 0, name: "本体" }, { ...base, slot: 5, name: "本体宠", sprite: 100374 },
  { ...base, slot: 1, name: "队友" }, { ...base, slot: 6, name: "队友宠", sprite: 100374 },
  { ...base, slot: 10, name: "敌人" },
];
const petInfo = (slot: number) => ({ slot, hp: 500, maxHp: 500, name: "宠", freeName: "", state: "battle", level: 50, skills: [{ slot: 0, name: "攻击", field: 0, target: 1, memo: "" }], maxSkill: 7, attrs: [], loyalty: 100 });
const mateUnit = (extra: object = {}) => ({ slot: 1, name: "队友", role: "dps", items: [], battlePet: 0, ridePet: -1, pets: [petInfo(0)], mp: 80, maxMp: 100, ...extra });

function make(opts: { auto?: boolean; quick?: boolean } = {}) {
  const log: any[][] = [];
  const state = { auto: !!opts.auto };
  const host: any = {
    quick: () => opts.quick ?? true, auto: () => state.auto,
    pets: () => ({ pets: [petInfo(0)], battle: 0, ride: -1 }),
    inventory: () => ({ gold: 0, items: [] }),
    chat: (t: string) => log.push(["chat", t]),
    aiMemory: () => ({ observe: () => {}, save: () => {} }),
    send: (...a: any[]) => log.push(["send", ...a]),
    sendPet: (...a: any[]) => log.push(["sendPet", ...a]),
    sendSquadCmd: (...a: any[]) => log.push(["squadCmd", ...a]),
    sendSquadPet: (...a: any[]) => log.push(["squadPet", ...a]),
    sendSquadMode: (...a: any[]) => log.push(["squadMode", ...a]),
  };
  const scr: any = new BattleScreen(host, { mySlot: 0, pvp: false, event: false, turnTime: 30000, speed: 500, surprise: 0, field: 0, fighters } as any);
  return { scr, log, state };
}
const names = (log: any[][]) => log.map((l) => l[0]).join(",");

// 1. 没带队友：和以前完全一样（BattleCommand / BattlePetCommand，没有任何手动指挥的消息）
{
  const { scr, log } = make();
  scr.openMenu(1000);
  ok(!scr.manualOn() && scr.activeSlot() === 0, "没带队友：不是手动，指令的是本体");
  scr.submit("attack", 10);
  scr.sendPet(0, 10);
  ok(names(log) === "send,sendPet" && log[0].length === 3 && log[0][1] === "attack" && log[0][2] === 10, "没带队友：只发 BattleCommand 与 BattlePetCommand");
}

// 2. 手动：本体 → 本体宠 → 队友 → 队友宠，队友的指令走 BattleSquadCmd / BattleSquadPetCmd，带队友的位置
{
  const { scr, log } = make();
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.openMenu(1000);
  ok(scr.manualOn() && scr.activeSlot() === 0, "手动：先轮到本体");
  scr.submit("attack", 10);
  ok(scr.activeSlot() === 0 && !scr.petSent, "本体下完人物指令后轮到他的宠物");
  scr.sendPet(0, 10);
  ok(scr.activeSlot() === 1 && !scr.sent, "本体与宠物下完后自动跳到队友");
  scr.submit("guard", -1);
  scr.sendPet(0, 10);
  ok(names(log) === "send,sendPet,squadCmd,squadPet", `发出的消息顺序（实测 ${names(log)}）`);
  ok(log[2][1] === 1 && log[2][2] === "guard" && log[3][1] === 1 && log[3][2] === 0, "队友的指令带着他的位置 1");
  ok(scr.sent && scr.petSent, "全部下完：选单收起，等服务端结算");
}

// 3. 队友用道具：格位是本体道具栏的格位，目标按队友的位置（只能对自己的道具送队友自己）
{
  const { scr, log } = make();
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.openMenu(1000);
  scr.submit("guard", -1); scr.sendPet(-1, -1); // 本体
  scr.submitItem(11, 1);
  const c = log.find((l) => l[0] === "squadCmd")!;
  ok(c && c[1] === 1 && c[2] === "item" && c[3] === 1 && c[4] === 11, "队友用道具：BattleSquadCmd(slot 1, item, 目标 1, 本体道具栏第 11 格)");
}

// 4. 队友不能逃跑、捕捉：没有这样的指令能发（按钮禁用，flow 里 mate 为真）
{
  const { scr } = make();
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.openMenu(1000);
  scr.submit("guard", -1); scr.sendPet(-1, -1);
  ok(scr.isMate(), "轮到队友时 isMate 为真（逃跑 / 捕捉 / 求救按钮据此禁用）");
}

// 5. 自动战斗开着（非快速战斗）：手动不生效，队友照 AI；进战斗提示一次；不改开关
{
  const { scr, log } = make({ auto: true, quick: false });
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.openMenu(1000);
  scr.onSquad({ manual: true, units: [mateUnit()] });
  const modes = log.filter((l) => l[0] === "squadMode");
  ok(!scr.manualOn() && scr.activeSlot() === 0, "自动战斗开着：不是手动");
  ok(modes.length === 1 && modes[0][1] === true && modes[0][2] === true, "让路：发「其余交给 AI」，同一回合只发一次，不改存着的开关（manual 仍是 true）");
  ok(log.filter((l) => l[0] === "chat").length === 1, "聊天栏只提示一次");
  ok(scr.squadManual === true, "存着的开关没被改");
  const before = log.filter((l) => l[0] === "squadMode").length;
  scr.onTurn({ turn: 1, events: [] });
  ok(log.filter((l) => l[0] === "squadMode").length === before + 1, "新的一回合开始就先说让路（不等服务端再送队友资料）");
}

// 6. 手动的回合里切成自动：本体没下完就接着下，队友交给服务端；下回合不再手动
{
  const { scr, log } = make();
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.openMenu(1000);
  scr.submit("attack", 10); scr.sendPet(0, 10); // 本体下完，现在轮到队友
  scr.squadManual = false; scr.leaveManualTurn();
  ok(!scr.manualOn() && scr.sent && scr.petSent, "本体已下完：切成自动后选单收起，队友由服务端 AI 补");
  scr.onTurn({ turn: 1, events: [] });
  scr.onSquad({ manual: false, units: [mateUnit()] });
  scr.openMenu(2000);
  ok(!scr.turnManual && scr.activeSlot() === 0, "下一回合仍是自动");
  ok(log.filter((l) => l[0] === "squadCmd").length === 0, "没有替队友发过指令");
}

// 7. 自动时切成手动：这一回合不动，下一回合才轮到玩家
{
  const { scr } = make();
  scr.onSquad({ manual: false, units: [mateUnit()] });
  scr.openMenu(1000);
  ok(!scr.turnManual, "自动的回合开始");
  scr.onSquad({ manual: true, units: [mateUnit()] });
  ok(!scr.manualOn(), "回合中间切成手动：这一回合不算手动");
  scr.onTurn({ turn: 1, events: [] });
  scr.openMenu(2000);
  ok(scr.manualOn(), "下一回合起手动");
}

// 8. 回合时间到：本体什么也不做，其余交给服务端 AI
{
  const { scr, log } = make();
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.openMenu(1000);
  scr.timeoutManual();
  ok(names(log) === "send,sendPet,squadMode" && log[0][1] === "none" && log[2][2] === true, `时间到：本体 none，宠物 none，其余交给 AI（实测 ${names(log)}）`);
  ok(scr.sent && scr.petSent, "时间到后选单收起");
}

// 9. 本体倒下后仍能指挥队友（跳过本体）
{
  const { scr } = make();
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.fighters.get(0).dead = true;
  scr.openMenu(1000);
  ok(scr.manualOn() && scr.activeSlot() === 1 && !scr.sent, "本体倒下：直接轮到队友");
}

// 10. 指令带回合号：替队友下的指令带着客户端看到的回合号
{
  const { scr, log } = make();
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.openMenu(1000);
  scr.submit("guard", -1); scr.sendPet(-1, -1);
  scr.submit("guard", -1); scr.sendPet(-1, -1);
  ok(log.filter((l) => l[0] === "squadCmd")[0][5] === 0 && log.filter((l) => l[0] === "squadPet")[0][4] === 0, "第 0 回合的指令带回合号 0");
  scr.onTurn({ turn: 1, events: [] });
  scr.openMenu(2000);
  scr.submit("guard", -1); scr.sendPet(-1, -1);
  scr.submit("guard", -1); scr.sendPet(-1, -1);
  ok(log.filter((l) => l[0] === "squadCmd")[1][5] === 1, "下一回合的指令带回合号 1");
}

// 11. 争最后一件道具：队友选时清单扣掉已被占用的；本体后选同一件，占用它的队友回到待选
{
  const { scr, log } = make();
  scr.host.inventory = () => ({ gold: 0, items: [{ slot: 12, pile: 1, name: "药", target: 1, usable: true }] });
  scr.onSquad({ manual: true, units: [mateUnit(), mateUnit({ slot: 2 })] });
  scr.fighters.set(7, scr.fighters.get(6)); // 补一个队友 2 的宠物占位，避免空引用
  scr.openMenu(1000);
  scr.itemClaims.set(1, 12); // 队友 1 先占了唯一一件
  scr.slotDone.add(1); scr.slotLabel.set(1, "物");
  scr.ctrlSlot = 0;
  scr.submitItem(12, 0); // 本体选了同一件
  ok(!scr.itemClaims.has(1) && !scr.slotDone.has(1) && !scr.slotLabel.has(1), "本体后选同一件：队友的占用作废、名牌回到待选");
  ok(scr.itemClaims.get(0) === 12, "本体占着这件");
  // 队友选时清单里扣掉了
  scr.ctrlSlot = 1; scr.turnManual = true;
  const taken = [...scr.itemClaims].filter(([s, v]) => v === 12 && s !== 1).length;
  ok(taken === 1, "替队友选道具时，本体占用的件数被扣掉（唯一一件已被占）");
}

// 12. 行动脚本运行中（squadAutoYield 为真但 auto 为假）：手动不生效并主动让路，但不影响本体自己下指令
{
  const { scr, log } = make({ auto: false });
  scr.host.squadAutoYield = () => true;
  scr.onSquad({ manual: true, units: [mateUnit()] });
  scr.openMenu(1000);
  const modes = log.filter((l) => l[0] === "squadMode");
  ok(!scr.manualOn() && scr.activeSlot() === 0, "脚本运行中：手动不生效，本体照旧自己下指令");
  ok(modes.length >= 1 && modes[0][1] === true && modes[0][2] === true, "脚本运行中应向服务端发本回合其余交给 AI");
}

// 13. 快速战斗与连续自动遇敌：不反复刷「自动战斗开着，陪打队友全部由 AI 代打」
{
  const { scr: q1, log: ql } = make({ auto: true, quick: true });
  q1.onSquad({ manual: true, units: [mateUnit()] });
  q1.openMenu(1000);
  ok(ql.filter((l) => l[0] === "chat").length === 0, "快速战斗挂机不刷聊天栏提示");

  // 关掉自动战斗重进一场后，连续两场非快速自动战斗只提示一次
  const { scr: reset } = make({ auto: false, quick: false });
  reset.onSquad({ manual: true, units: [mateUnit()] });
  const { scr: a1, log: l1 } = make({ auto: true, quick: false });
  a1.onSquad({ manual: true, units: [mateUnit()] });
  const { scr: a2, log: l2 } = make({ auto: true, quick: false });
  a2.onSquad({ manual: true, units: [mateUnit()] });
  ok(l1.filter((l) => l[0] === "chat").length === 1 && l2.filter((l) => l[0] === "chat").length === 0, "连续原地自动遇敌只提示一次，不每场刷屏");
}

setBattleSpeed(1);
if (fail) { console.error(`\n${fail} 项失败`); process.exit(1); }
console.log("\nPASS battlesquad.test.ts");
