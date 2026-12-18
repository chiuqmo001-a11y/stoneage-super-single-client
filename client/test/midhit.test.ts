// 攻击动画中间的命中（帧记号 10100..10199）：很多怪物、宠物的攻击是连打几下，最后一下（10000..10099）才结算。
// 用户 2026-11-30 报「机暴的攻击动作不全也不对」：帖拉所伊朵是六下 10101 再一下 10001，以前只演最后一下。
// 运行：node client/test/midhit.test.ts
import { readFileSync } from "node:fs";
(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
const { Fighter, midHitsBetween, MID_HIT_EVENT } = await import("../src/battle.ts");
const { ANIM } = await import("../src/assets.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

const FRAME = 1000 / 60;
const def = JSON.parse(readFileSync(new URL("../../assets/anim/100374.json", import.meta.url), "utf8")); // 帖拉所伊朵
const assets = { anim: (id: number) => (id === 100374 ? def : null), tile: () => undefined } as any;
const atk = def.actions.find((a: any) => a.type === ANIM.ATTACK && a.dir === 7);
const marks = atk.frames.map((f: number[]) => f[3]).filter((e: number) => e >= 10000);
ok(marks.length === 7 && marks.slice(0, 6).every((m: number) => m === 10101) && marks[6] === 10001, `帖拉所伊朵的攻击是六下中间命中再一下结算（${marks.join(",")}）`);
ok(MID_HIT_EVENT(10101) && MID_HIT_EVENT(10107) && !MID_HIT_EVENT(10001) && !MID_HIT_EVENT(254), "10100..10199 才算中间命中");

// midHitsBetween：一段一段看、跳帧补演、碰到最后一下就停
{
  const [a, na, fa] = midHitsBetween(atk.frames, 0, 5);
  ok(a.length === 1 && na === 6 && !fa, "看到第 5 帧：只有第 2 帧那一下");
  const [b, nb, fb] = midHitsBetween(atk.frames, na, 18);
  ok(b.length === 5 && nb === 19 && !fb, "接着看到第 18 帧：补上后面五下");
  const [c, , fc] = midHitsBetween(atk.frames, nb, 21);
  ok(c.length === 0 && fc, "再往后：碰到最后一下就停，不再有中间命中");
  const [d, , fd] = midHitsBetween(atk.frames, 0, 21);
  ok(d.length === 6 && fd, "一次跳到底：六下都补演");
}

// Fighter：播攻击动作，中间六下各叫一次 onMid，最后一下叫 onHit；画面帧率再慢也不漏
function attack(step: number, freezeMs: number) {
  const a = new Fighter({ slot: 10, sprite: 100374, hp: 100, mp: 0, rideMaxHp: 0, rideHp: 0 } as any);
  const mids: number[] = []; let hitAt = -1, midAfterHit = 0;
  a.play(ANIM.ATTACK, 0, false, () => { hitAt = now; }, (mk: number) => { if (hitAt >= 0) midAfterHit++; mids.push(mk); if (freezeMs) a.freeze(now, freezeMs); });
  let now = 0;
  for (; now < 6000 && hitAt < 0; now += step) a.frame(assets, now);
  for (let k = 0; k < 20; k++, now += step) a.frame(assets, now);
  return { mids, hitAt, midAfterHit, marker: a.hitMarker };
}
{
  const r = attack(FRAME, 0);
  ok(r.mids.length === 6 && r.mids.every((m) => m === 10101), `每帧都画：中间六下各一次（${r.mids.length}）`);
  ok(r.marker === 10001 && r.midAfterHit === 0, "最后一下的记号是 10001，之后不再有中间命中");
  ok(Math.abs(r.hitAt - 19 * 4 * FRAME) <= FRAME * 1.5, `最后一下在第 19 帧（${Math.round(r.hitAt)} ms）`);
  const f = attack(FRAME, 8 * FRAME);
  ok(f.mids.length === 6 && f.hitAt >= r.hitAt + 6 * 8 * FRAME - FRAME * 2, `每一下定格 8 帧：最后一下晚 48 帧左右（${Math.round(f.hitAt - r.hitAt)} ms）`);
  const slow = attack(250, 0);
  ok(slow.mids.length === 6 && slow.hitAt >= 0, `画面很卡（一秒 4 帧）：六下照样补演（${slow.mids.length}）`);
}

// 挨打的人：连打中一直摆着挨打姿势，到最后一下才放开
{
  const t = new Fighter({ slot: 0, sprite: 100374, hp: 100, mp: 0, rideMaxHp: 0, rideHp: 0 } as any);
  t.play(ANIM.DAMAGE, 0);
  t.holdUntil = 4000;
  for (let now = 0; now < 2000; now += FRAME) t.frame(assets, now);
  ok((t as any).action === ANIM.DAMAGE, "连打中：挨打姿势播完也撑着，不站回去");
  t.holdUntil = 0;
  t.frame(assets, 2000);
  ok((t as any).action === ANIM.STAND, "放开之后：站回去");
}

if (fail) { console.error(`\n${fail} 项失败`); process.exit(1); }
console.log("\nPASS midhit.test.ts");
