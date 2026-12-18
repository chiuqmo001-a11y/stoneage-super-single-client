// D 批前端修复（2026-12-02）回归单测：
//   D1 audio.ts 环境音未加载完成时进战/静音不抛异常
//   D2 net.ts on/off + field.ts dispose() 彻底释放全部 16 个监听与缓存
//   D3 assa.ts 未显示时不轮询、onLogout 停脚本清状态（结构与行为校验）
//   D4 menus.ts/items.ts leave() 清理 DOM 输入框、battle.ts flushQuickEnd() 幂等触发战后收尾、main.ts EraSync/StatusSync 缓存回灌
// 运行：node client/test/cd_fix.test.ts

import fs from "node:fs";
import path from "node:path";

(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
(globalThis as any).addEventListener ??= () => {};

const { Sound } = await import("../src/audio.ts");
const { Field } = await import("../src/field.ts");
const { BattleScreen } = await import("../src/battle.ts");
const { ItemWindow } = await import("../src/items.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => {
  console.log(`${cond ? "✓" : "✗"} ${what}`);
  if (!cond) fail++;
};

// ---------------- D1: audio.ts ambientFrame voice=null 不崩溃 ----------------
{
  const snd = new Sound("/assets/", () => ({ bgmVolume: 15, seVolume: 15, stereo: true, mute: false, bgmPitches: {} }));
  (snd as any).ctx = {}; // 模拟已解锁 AudioContext
  // 场景 A：异步加载尚未完成，slot.voice 为 null
  (snd as any).ambient.set(20, { voice: null, se: 151, pan: 16, vol: 10 });
  let threw = false;
  try {
    snd.ambientFrame([], 0);
  } catch {
    threw = true;
  }
  ok(!threw && (snd as any).ambient.size === 0, "D1: 环境音 voice=null 时 ambientFrame([], 0) 不抛异常并清空槽位");

  // 场景 B：已加载完成的 voice 正常 stop + disconnect
  let stopped = 0, disconnected = 0;
  (snd as any).ambient.set(21, {
    voice: { src: { stop: () => { stopped++; }, disconnect: () => { disconnected++; } } },
    se: 152, pan: 16, vol: 10,
  });
  snd.ambientFrame([], 0);
  ok(stopped === 1 && disconnected === 1 && (snd as any).ambient.size === 0, "D1: 已加载的环境音仍正常 stop + disconnect");
}

// ---------------- D2: Field.dispose() 释放全部 16 条 net 监听 ----------------
{
  const handlers = new Map<string, ((m: any) => void)[]>();
  const fakeNet: any = {
    on(t: string, h: (m: any) => void) {
      handlers.set(t, [...(handlers.get(t) ?? []), h]);
      return () => fakeNet.off(t, h);
    },
    off(t: string, h: (m: any) => void) {
      const list = (handlers.get(t) ?? []).filter((x) => x !== h);
      if (list.length) handlers.set(t, list);
      else handlers.delete(t);
    },
    emit(t: string, m: any) {
      for (const h of handlers.get(t) ?? []) h(m);
    },
  };
  const countHandlers = () => [...handlers.values()].reduce((s, a) => s + a.length, 0);

  const f1 = new Field({} as any, fakeNet);
  ok(countHandlers() === 16, `D2: 构造 Field 挂上 16 条监听（实测 ${countHandlers()}）`);
  fakeNet.emit("Self", { t: "Self", id: 1, name: "甲", sprite: 100000 });
  ok(f1.self?.id === 1, "D2: Field 正常接收 Self 事件");

  f1.dispose();
  ok(countHandlers() === 0 && f1.self === null && f1.actors.size === 0, "D2: Field.dispose() 解绑全部监听并清空状态");

  const f2 = new Field({} as any, fakeNet);
  ok(countHandlers() === 16, `D2: 切角重建 Field 后监听总数仍为 16（不叠加，实测 ${countHandlers()}）`);
  f2.dispose();
  ok(countHandlers() === 0, "D2: 再次 dispose 后归零");
}

// ---------------- D4a: BattleScreen.flushQuickEnd 幂等收尾 ----------------
{
  const finishedEnds: any[] = [];
  const base = { name: "", sprite: 100000, level: 100, hp: 500, maxHp: 500, mp: 100, maxMp: 100, rideName: "", rideLevel: 0, rideHp: 0, rideMaxHp: 0, fallSprite: 0 };
  const host: any = {
    quick: () => true,
    auto: () => true,
    pets: () => ({ pets: [], battle: -1, ride: -1 }),
    inventory: () => ({ gold: 0, items: [] }),
    chat: () => {},
    aiMemory: () => ({ observe: () => {}, save: () => {} }),
    send: () => {},
    sendPet: () => {},
    finish: (end: any) => finishedEnds.push(end),
  };
  const b = new BattleScreen(host, {
    mySlot: 0, pvp: false, event: false, turnTime: 30000, speed: 500, surprise: 0, field: 0,
    fighters: [{ ...base, slot: 0, name: "本体" }, { ...base, slot: 10, name: "怪" }],
  } as any);
  const endMsg: any = { t: "BattleEnd", result: "win", exp: 100, levelUp: 0, items: [], pets: [] };
  b.onEnd(endMsg);
  const flushed1 = b.flushQuickEnd();
  const flushed2 = b.flushQuickEnd();
  b.quickFrame(performance.now() + 10000);
  ok(flushed1 === true && flushed2 === false && finishedEnds.length === 1 && finishedEnds[0] === endMsg,
    "D4: flushQuickEnd 同步触发一次 finish 且 quickFrame 不会重复触发");
}

// ---------------- D4b: ItemWindow.leave() 仅移除丢石币输入框而不关背包 ----------------
{
  let removed = 0;
  const iw = new ItemWindow({
    ui: {} as any, level: () => 1, trans: () => 0, mp: () => 0,
    move: () => {}, use: () => {}, drop: () => {}, magicUse: () => {}, dropGold: () => {},
    canvas: {} as any, petList: () => [], ridePet: () => -1, petItem: () => {}, notice: () => {}, petSkill: () => {},
  });
  iw.open = true;
  (iw as any).goldInput = { remove: () => { removed++; } };
  iw.leave();
  ok(removed === 1 && (iw as any).goldInput === null && iw.open === true, "D4: ItemWindow.leave() 移除 goldInput 且保留背包打开态");
}

// ---------------- D3 / D4c: 源码接线核对（assa.ts / menus.ts / main.ts） ----------------
{
  const srcDir = path.resolve(import.meta.dirname, "../src");
  const assaSrc = fs.readFileSync(path.join(srcDir, "assa.ts"), "utf8");
  const menusSrc = fs.readFileSync(path.join(srcDir, "menus.ts"), "utf8");
  const mainSrc = fs.readFileSync(path.join(srcDir, "main.ts"), "utf8");

  ok(assaSrc.includes("if (!this.host.charName()) return;") && assaSrc.includes("onLogout()"), "D3: assa.ts 500ms 定时轮询守 charName 且具备 onLogout()");
  ok(menusSrc.includes("this.items.leave()") && menusSrc.includes("this.family.close()") && menusSrc.includes("this.trade.close()"),
    "D4: menus.ts leave() 清理 items/family/trade DOM 输入框");
  ok(mainSrc.includes("function resetSessionState()") && mainSrc.includes("lastStatusSync") && mainSrc.includes("lastEraSync") && mainSrc.includes("battle.flushQuickEnd()"),
    "D3/D4: main.ts 具备 resetSessionState、StatusSync/EraSync 缓存回灌与快战 flushQuickEnd");
}

if (fail > 0) {
  console.error(`\nFAIL cd_fix.test.ts (${fail} failures)`);
  process.exit(1);
}
console.log("\nPASS cd_fix.test.ts");
