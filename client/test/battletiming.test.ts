// 战斗演出时长算式（battle.ts hitStopMs / endIdleMs / exitFadeMs）的回归测试。运行：node client/test/battletiming.test.ts
// 战速 1 时必须等于原版 / 改前的写死值（8 帧 / 32 帧 / 700 ms / 350 ms）；战速越高越短，单调不增。
(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
const { hitStopMs, endIdleMs, exitFadeMs } = await import("../src/battle.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };
const near = (a: number, b: number, eps = 0.01) => Math.abs(a - b) < eps;
const FRAME = 1000 / 60;

// 战速 1：等于旧值
ok(near(hitStopMs(false, 1), 8 * FRAME), `战速 1 一般受击抖动 = 8 帧（${hitStopMs(false, 1).toFixed(2)} ms）`);
ok(near(hitStopMs(true, 1), 32 * FRAME), `战速 1 会心受击抖动 = 32 帧（${hitStopMs(true, 1).toFixed(2)} ms）`);
ok(near(endIdleMs(1), 700), `战速 1 收场静止 = 700 ms（${endIdleMs(1).toFixed(2)}）`);
ok(near(exitFadeMs(1), 350), `战速 1 收场淡出 = 350 ms（${exitFadeMs(1).toFixed(2)}）`);

// 战速 0.25..1：因子被夹在 1，不能比原版更慢
ok(near(hitStopMs(false, 0.25), 8 * FRAME) && near(endIdleMs(0.25), 700), "战速低于 1 时不比原版更慢（因子夹在 1）");

// 战速 3：除数 2.25（抖动）/ 2.55（收场）
ok(near(hitStopMs(false, 3), 8 * FRAME / 2.25), `战速 3 一般抖动 ${hitStopMs(false, 3).toFixed(1)} ms`);
ok(near(hitStopMs(true, 3), 32 * FRAME / 2.25), `战速 3 会心抖动 ${hitStopMs(true, 3).toFixed(1)} ms`);
ok(near(endIdleMs(3), 700 / 2.55) && near(exitFadeMs(3), 350 / 2.55), `战速 3 收场 ${endIdleMs(3).toFixed(0)} + ${exitFadeMs(3).toFixed(0)} ms`);

// 战速 5：除数 3.75（抖动）/ 4.25（收场）；击杀慢放真实耗时 = 抖动 × 4
ok(near(hitStopMs(false, 5), 8 * FRAME / 3.75), `战速 5 一般抖动 ${hitStopMs(false, 5).toFixed(1)} ms（改前 133.3）`);
ok(near(hitStopMs(true, 5), 32 * FRAME / 3.75), `战速 5 会心抖动 ${hitStopMs(true, 5).toFixed(1)} ms（改前 533.3）`);
ok(near(hitStopMs(false, 5) * 4, 142.2, 0.5), `战速 5 一般击杀慢放真实耗时 ≈ ${(hitStopMs(false, 5) * 4).toFixed(0)} ms（改前 533）`);
ok(near(hitStopMs(true, 5) * 4, 568.9, 0.5), `战速 5 会心击杀慢放真实耗时 ≈ ${(hitStopMs(true, 5) * 4).toFixed(0)} ms（改前 2133）`);
ok(near(endIdleMs(5), 700 / 4.25) && near(exitFadeMs(5), 350 / 4.25), `战速 5 收场 ${endIdleMs(5).toFixed(0)} + ${exitFadeMs(5).toFixed(0)} ms（改前 700 + 350）`);

// 会心比一般长，战速越高越短
ok(hitStopMs(true, 5) > hitStopMs(false, 5), "同战速下会心抖动比一般长");
ok(hitStopMs(false, 5) < hitStopMs(false, 3) && hitStopMs(false, 3) < hitStopMs(false, 1), "抖动随战速单调变短");

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
