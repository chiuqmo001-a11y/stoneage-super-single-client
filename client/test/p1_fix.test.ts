// P1 前端体验与交互修复回归单测（2026-12-02）
// 运行：node client/test/p1_fix.test.ts

import fs from "node:fs";
import path from "node:path";

(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
(globalThis as any).addEventListener ??= () => {};

const { BattleScreen } = await import("../src/battle.ts");
const { AssaPanel } = await import("../src/assa.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => {
  console.log(`${cond ? "✓" : "✗"} ${what}`);
  if (!cond) fail++;
};

// ---------------- 1. BattleScreen.closeSubMenu() 覆盖宠物技能窗与选目标 ----------------
{
  const base = { name: "", sprite: 100000, level: 100, hp: 500, maxHp: 500, mp: 100, maxMp: 100, rideName: "", rideLevel: 0, rideHp: 0, rideMaxHp: 0, fallSprite: 0 };
  const host: any = {
    quick: () => false, auto: () => false,
    pets: () => ({ pets: [], battle: -1, ride: -1 }),
    inventory: () => ({ gold: 0, items: [] }),
    chat: () => {}, aiMemory: () => ({ observe: () => {}, save: () => {} }),
    send: () => {}, sendPet: () => {},
  };
  const b: any = new BattleScreen(host, {
    mySlot: 10, pvp: true, event: false, turnTime: 30000, speed: 500, surprise: 0, field: 0,
    fighters: [{ ...base, slot: 0, name: "对方" }, { ...base, slot: 10, name: "我方1号边" }],
  } as any);

  b.petSelecting = true;
  b.petWnd = false;
  ok(b.closeSubMenu() === true && b.petSelecting === false && b.petWnd === true, "P1: ESC 在宠技能选目标阶段先退回宠技能窗");
  ok(b.closeSubMenu() === true && b.petWnd === false, "P1: ESC 在宠技能窗打开时先关闭宠技能窗");
  ok(b.closeSubMenu() === false, "P1: 无子窗口时 closeSubMenu 返回 false 交由系统菜单");
}

// ---------------- 2. AssaPanel 实时战况：field 不归零血量、MP 归零更新、revive 清死亡标、petin/petout/BattleJoin ----------------
{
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
  const origSetInterval = globalThis.setInterval;
  (globalThis as any).setInterval = () => 0;
  const host: any = new Proxy({
    charName: () => "测试侠", pos: () => [0, 0], floor: () => 2000, gold: () => 0, partyCount: () => 1,
    nearbyNpcs: () => [], currentNpcWin: () => null, currentShopWin: () => null, isMoving: () => false,
    isBattle: () => true, inv: () => [], pets: () => [], status: () => null, autoEncount: () => false,
    autoBattle: () => false, setAutoBattle: () => {}, quickBattle: () => true, setQuickBattle: () => {},
    sendChat: () => {},
  }, { get(t, p) { return (t as any)[p] ?? (() => undefined); } });
  const panel: any = new AssaPanel(host);
  (globalThis as any).setInterval = origSetInterval;

  panel.onBattleStart({
    t: "BattleStart", mySlot: 0, pvp: false, event: false, turnTime: 30000, speed: 500, surprise: 0, field: 0,
    fighters: [
      { slot: 0, name: "主角", level: 100, hp: 800, maxHp: 1000, mp: 20, maxMp: 100, rideName: "", rideHp: 0, rideMaxHp: 0 },
      { slot: 1, name: "队友", level: 100, hp: 0, maxHp: 1000, mp: 50, maxMp: 100, rideName: "", rideHp: 0, rideMaxHp: 0 },
      { slot: 5, name: "旧宠", level: 100, hp: 500, maxHp: 500, mp: 0, maxMp: 0, rideName: "", rideHp: 0, rideMaxHp: 0 },
    ],
  }, true);

  // 放场地精灵：target=-1, hp=0, actorMp=0 -> 主角 HP 不得归零，MP 应更新为 0
  panel.onBattleTurn({
    t: "BattleTurn", turn: 1,
    events: [{ kind: "field", actor: 0, target: -1, guardian: -1, hp: 0, actorHp: 0, actorMp: 0, dead: false }],
  });
  const hero = panel.fighters.get(0);
  ok(hero.hp === 800 && hero.mp === 0 && !hero.dead, `P1: 放场地精灵不归零血量且蓝归零正确更新（hp=${hero.hp}, mp=${hero.mp}）`);

  // 复活事件：清除 dead 标记
  panel.onBattleTurn({
    t: "BattleTurn", turn: 2,
    events: [{ kind: "revive", actor: 0, target: 1, guardian: -1, hp: 400, actorHp: 0, actorMp: 0, dead: false, result: "revive" }],
  });
  const mate = panel.fighters.get(1);
  ok(mate.hp === 400 && mate.dead === false, `P1: 复活后清除死亡标（hp=${mate.hp}, dead=${mate.dead}）`);

  // petin / petout / BattleJoin
  panel.onBattleTurn({
    t: "BattleTurn", turn: 3,
    events: [
      { kind: "petin", actor: 0, target: 5, guardian: -1, hp: 0 },
      { kind: "petout", actor: 0, target: 5, guardian: -1, name: "新宠", level: 120, hp: 900, maxHp: 900 },
    ],
  });
  ok(panel.fighters.get(5)?.name === "新宠" && panel.fighters.get(5)?.hp === 900, "P1: petin/petout 正确替换实时战况宠物");

  panel.onBattleJoin({
    t: "BattleJoin",
    fighters: [{ slot: 2, name: "援军", level: 110, hp: 700, maxHp: 700, mp: 80, maxMp: 80, rideName: "", rideHp: 0, rideMaxHp: 0 }],
  });
  ok(panel.fighters.get(2)?.name === "援军", "P1: onBattleJoin 正确加入实时战况");
}

// ---------------- 3. 源码关键修复项核对 ----------------
{
  const srcDir = path.resolve(import.meta.dirname, "../src");
  const cloneSrc = fs.readFileSync(path.join(srcDir, "clonewnd.ts"), "utf8");
  const menusSrc = fs.readFileSync(path.join(srcDir, "menus.ts"), "utf8");
  const uiSrc = fs.readFileSync(path.join(srcDir, "ui.ts"), "utf8");
  const assaSrc = fs.readFileSync(path.join(srcDir, "assa.ts"), "utf8");
  const screensSrc = fs.readFileSync(path.join(srcDir, "screens.ts"), "utf8");
  const mainSrc = fs.readFileSync(path.join(srcDir, "main.ts"), "utf8");

  ok(cloneSrc.includes("const PICK_ROWS = 11;"), "P1: clonewnd.ts PICK_ROWS=11 不溢出右面板");
  ok(menusSrc.includes("armed && !locked && ui.clicked(id)"), "P1: menus.ts 锁定传送点不可点击发送 /qwarp");
  ok(uiSrc.includes('canvas.addEventListener("wheel"'), "P1: ui.ts 滚轮绑定在 canvas 上，不串滚 ASSA");
  ok(assaSrc.includes("window.innerWidth < 1120"), "P1: assa.ts 折叠断点对齐 index.html 的 1120px");
  ok(screensSrc.includes("private sayLogin(") && screensSrc.includes("finally {") && screensSrc.includes("this.busy = false;"),
    "P1: screens.ts 登录报错防回车二次提交、选线/建角超时释放 busy");
  ok(mainSrc.includes("back.menus.closeSystem()"), "P1: main.ts 战斗中按 ESC 关闭系统菜单而非隐藏的地图背包");
}

if (fail > 0) {
  console.error(`\nFAIL p1_fix.test.ts (${fail} failures)`);
  process.exit(1);
}
console.log("\nPASS p1_fix.test.ts");
