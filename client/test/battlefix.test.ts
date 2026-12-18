// 第一批战斗演出修复回归测试：高战速攻防不吞帧/截断、连续击退不推歪、Fighter.play 清空定格残留、换宠不弹旧宠选单。
// 运行：node test/battlefix.test.ts
import { readFileSync } from "node:fs";
(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
const { Fighter, BattleScreen, animFrameMs, setBattleSpeed } = await import("../src/battle.ts");
const { ANIM } = await import("../src/assets.ts");
const { BUILTIN_AI_PROFILES, defaultAi, normalizeAi } = await import("../src/ai.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

const FRAME = 1000 / 60;
const def = JSON.parse(readFileSync(new URL("../../assets/anim/100374.json", import.meta.url), "utf8")); // 帖拉所伊朵
const assets = { anim: (id: number) => (id === 100374 ? def : null), tile: () => undefined } as any;

// 1. animFrameMs 曲线检查
ok(Math.abs(animFrameMs(4, ANIM.ATTACK, false, 1) - 4 * FRAME) < 0.01, "战速 1 攻击帧间隔与原版一致");
ok(Math.abs(animFrameMs(4, ANIM.WALK, false, 5) - (4 * FRAME) / 5) < 0.01, "走路动画仍按完整 battleSpeed=5 加速");
ok(animFrameMs(3, ANIM.ATTACK, false, 5) >= 17 && animFrameMs(6, ANIM.ATTACK, false, 5) < animFrameMs(6, ANIM.ATTACK, false, 2), "战速 5 下短攻击动作保底 ≥ 17ms 且整体按最高 3.8× 提速");

// 2. 帖拉所伊朵在 battleSpeed = 5 且带顿帧（8 帧 ÷ 3.75）下：6 次 midHit 各自在独立渲染帧触发，绝不与最终 onHit 同帧挤爆
{
  setBattleSpeed(5);
  const a = new Fighter({ slot: 10, sprite: 100374, hp: 100, mp: 0, rideMaxHp: 0, rideHp: 0 } as any);
  const freezeMs = 8 * FRAME / Math.max(1, 5 * 0.75);
  let hitTick = -1, hitAt = -1;
  const midTicks: number[] = [];
  let sameTickCollision = false;
  let tick = 0, now = 0;
  a.play(ANIM.ATTACK, 0, false, () => {
    hitTick = tick; hitAt = now;
    if (midTicks.includes(tick)) sameTickCollision = true;
    a.freeze(now, 32 * FRAME / 3.75);
  }, () => {
    midTicks.push(tick);
    a.freeze(now, freezeMs);
  });
  let idleBeforeHit = false;
  while (now < 6000 && !a.idle(assets, now)) {
    tick++;
    now += FRAME;
    a.frame(assets, now);
    if (hitAt < 0 && a.idle(assets, now)) idleBeforeHit = true;
  }
  ok(midTicks.length === 6, `战速 5 + 定格下完整触发 6 次中间命中（实测 ${midTicks.length}）`);
  ok(new Set(midTicks).size === 6, "6 次中间命中分布在不同渲染帧");
  ok(hitTick > midTicks[midTicks.length - 1] && !sameTickCollision, "最终 HIT_EVENT 绝不与中间定格同帧触发");
  ok(!idleBeforeHit && a.idle(assets, now), "最终命中定格与收招帧完整播完后 idle() 才返回 true");
  setBattleSpeed(1);
}

// 3. Fighter.play() 清空上一动作残留的 pauseAt / pauseMs
{
  const a = new Fighter({ slot: 0, sprite: 100374, hp: 100, mp: 0, rideMaxHp: 0, rideHp: 0 } as any);
  a.play(ANIM.ATTACK, 0, false);
  a.freeze(100, 1000);
  a.play(ANIM.STAND, 120, true);
  ok((a as any).pauseAt === 0 && (a as any).pauseMs === 0, "Fighter.play() 清空残留定格状态");
}

// 4. 连续击退时保留真正归位点 rest=[homeX, homeY] 并把落点钳制在画面内，不再一路退到屏幕边缘
{
  const f0 = { slot: 0, name: "我方", sprite: 100374, level: 100, hp: 500, maxHp: 500, mp: 100, maxMp: 100, rideName: "", rideLevel: 0, rideHp: 0, rideMaxHp: 0, fallSprite: 0 };
  const f1 = { ...f0, slot: 10, name: "敌人" };
  const scr = new BattleScreen({ quick: () => true } as any, {
    mySlot: 0, pvp: false, event: false, turnTime: 30000, speed: 500, surprise: 0, field: 0, fighters: [f0, f1],
  } as any);
  const attacker = scr.fighters.get(0)!;
  const target = scr.fighters.get(10)!;
  const hx = target.homeX, hy = target.homeY;
  target.x = hx; target.y = hy;
  // 第 1 下击退从原位触发，后续 5 下在未走回原位（motion 未结束）时连续命中
  for (let i = 0; i < 6; i++) {
    (scr as any).knockback(target, attacker, i * 30, false, false);
    target.x -= 52.5; target.y -= 30;
  }
  ok(target.motion !== null && target.motion.rest[0] === hx && target.motion.rest[1] === hy,
    `连续 6 次击退后归位点仍牢牢锁在 home=[${hx},${hy}]（实测 ${JSON.stringify(target.motion?.rest)}）`);
  ok(target.motion!.to[0] >= 40 && target.motion!.to[0] <= 760 && target.motion!.to[1] >= 60 && target.motion!.to[1] <= 540,
    `击退目标坐标被钳制在安全范围内（${JSON.stringify(target.motion?.to)}）`);
  setBattleSpeed(1);
}

// 5. 选完换宠后不再弹出旧宠指令面板，直接 sendPet(-1, -1)
{
  let sentPet: [number, number] | null = null;
  const f0 = { slot: 0, name: "人", sprite: 100000, level: 100, hp: 500, maxHp: 500, mp: 100, maxMp: 100, rideName: "", rideLevel: 0, rideHp: 0, rideMaxHp: 0, fallSprite: 0 };
  const f5 = { ...f0, slot: 5, name: "旧宠", sprite: 100374 };
  const scr = new BattleScreen({
    quick: () => true,
    auto: () => false,
    pets: () => ({ pets: [{ slot: 0, hp: 500, maxHp: 500, skills: [] }], battle: 0 }),
    sendPet: (sk: number, tg: number) => { sentPet = [sk, tg]; },
  } as any, { mySlot: 0, pvp: false, event: false, turnTime: 30000, speed: 500, surprise: 0, field: 0, fighters: [f0, f5] } as any);
  (scr as any).petSent = false;
  (scr as any).afterPlayer("pet");
  ok(sentPet !== null && sentPet[0] === -1 && sentPet[1] === -1 && !(scr as any).petWnd,
    "选完换宠后直接发送 pet(-1,-1) 且不再弹出旧宠指令窗");
  ok((scr as any).participatedPets.has(0), "初始出战宠已记入本场参战列表，收回后 state=rest 仍可重新叫出");
  setBattleSpeed(1);
}

// 6. 日常效率练级预设为全普攻，且旧存档里的智能判断("auto")统一转为普攻
{
  const p = BUILTIN_AI_PROFILES["日常效率练级"];
  ok(p.first.kind === "attack" && p.intervalEvery === 0 && p.interval.kind === "attack" && p.then.kind === "attack",
    "日常效率练级：人物首回合/每N回/常规均为普攻且无智能判断间隔");
  ok(p.petFirst.kind === "attack" && p.petIntervalEvery === 0 && p.petInterval.kind === "attack" && p.petThen.kind === "attack",
    "日常效率练级：战宠设置为攻击/攻击/攻击");
  const d = defaultAi();
  ok(d.first.kind === "attack" && d.petThen.kind === "attack", "defaultAi 默认行动全为普通攻击");
  const leg = normalizeAi({ v: 2, first: { kind: "auto", target: "enemy" }, petThen: { kind: "auto", target: "auto" } });
  ok(leg.first.kind === "attack" && leg.petThen.kind === "attack", "normalizeAi 自动将旧档智能判断升级为普通攻击");
}

// 7. 左下角敌宠(slot 18)在已偏移 home 超过 8px 时再被命中，归位点仍严格锁死在 [homeX, homeY] 不漂移
{
  const f0 = { slot: 0, name: "我方", sprite: 100374, level: 100, hp: 500, maxHp: 500, mp: 100, maxMp: 100, rideName: "", rideLevel: 0, rideHp: 0, rideMaxHp: 0, fallSprite: 0 };
  const f18 = { ...f0, slot: 18, name: "左下敌宠" };
  const scr = new BattleScreen({ quick: () => true } as any, {
    mySlot: 0, pvp: false, event: false, turnTime: 30000, speed: 500, surprise: 0, field: 0, fighters: [f0, f18],
  } as any);
  const attacker = scr.fighters.get(0)!;
  const target = scr.fighters.get(18)!;
  const hx = target.homeX, hy = target.homeY;
  // 模拟受击时因上一轮未归位或护主而偏离 home 达 45px
  target.x = hx + 35; target.y = hy - 28;
  target.motion = null;
  (scr as any).knockback(target, attacker, 100, false, false, true);
  ok(target.motion !== null && target.motion.rest[0] === hx && target.motion.rest[1] === hy,
    `左下角敌宠(slot 18)偏移受击后仍归位到 home=[${hx},${hy}]（实测 ${JSON.stringify(target.motion?.rest)}）`);
}

// 8. 护主宠物(右上角 slot 5)承伤致死后，motion 结束/结算不会漏掉 die() 而定格冻帧
{
  const f0 = { slot: 0, name: "我方人", sprite: 100000, level: 100, hp: 500, maxHp: 500, mp: 100, maxMp: 100, rideName: "", rideLevel: 0, rideHp: 0, rideMaxHp: 0, fallSprite: 0 };
  const f5 = { ...f0, slot: 5, name: "右上角我方宠", sprite: 100374 };
  const f15 = { ...f0, slot: 15, name: "敌宠", sprite: 100374 };
  const scr = new BattleScreen({ quick: () => true } as any, {
    mySlot: 0, pvp: false, event: false, turnTime: 30000, speed: 500, surprise: 0, field: 0, fighters: [f0, f5, f15],
  } as any);
  const g = scr.fighters.get(5)!;
  const a = scr.fighters.get(15)!;
  // 模拟护主宠物站到主人身前并承伤致死（忠犬护主不带防御，进入击退归位后倒地流程）
  g.x = scr.fighters.get(0)!.homeX - 30;
  g.y = scr.fighters.get(0)!.homeY - 10;
  (scr as any).applyHit({ actor: 15, target: 0, guardian: 5, kind: "attack", result: "normal", damage: 999, hp: 0, dead: true, guarded: false, petDamage: 0, mpDamage: 0, rideHp: 0, actorHp: 500, actorMp: 0, fall: false, fly: 0, status: 0 }, g, a, 100);
  ok(g.dead && g.dying && g.motion !== null, "护主宠致死时标记 dead+dying 并进入击退/归位 motion");
  // 模拟 settleStep 超时兜底（例如极端情况下 motion 未在 1200ms 内走完）
  const step = (scr as any).settleStep();
  step(100);
  const settled = step(1400);
  ok(settled && g.motion === null && g.x === g.homeX && g.y === g.homeY && !g.dying && g.deadAt > 0 && (g as any).action === ANIM.DEAD,
    `护主宠致死后必归位并切入 ANIM.DEAD（不冻格：dying=${g.dying} deadAt=${g.deadAt} action=${(g as any).action}）`);
}

if (fail) { console.error(`\n${fail} 项失败`); process.exit(1); }
console.log("\nPASS battlefix.test.ts");
