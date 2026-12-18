// 战斗演出的两个纯函数（battle.ts hitPose / knockbackRest）的回归。运行：node client/test/battlepose.test.ts
(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
const { hitPose, knockbackRest } = await import("../src/battle.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

// 挨打姿势：防御中或整下被挡 → 防御动作；其余 → 挨打动作（合击的中间合击者也走这条，打到防御中的敌人每一下都要摆防御动作）
ok(hitPose({ result: "normal", guarded: true }) === "guard", "目标在防御、有伤害 → 防御动作");
ok(hitPose({ result: "critical", guarded: true }) === "guard", "目标在防御、会心 → 防御动作");
ok(hitPose({ result: "guard", guarded: true }) === "guard", "整下被挡（伤害 0）→ 防御动作");
ok(hitPose({ result: "guard", guarded: false }) === "guard", "result=guard 即使 guarded 没带也是防御动作");
ok(hitPose({ result: "normal", guarded: false }) === "damage", "没防御 → 挨打动作");
ok(hitPose({ result: "critical", guarded: false }) === "damage", "会心、没防御 → 挨打动作");

// 击退后走回哪：站在原位回原位；站在别处（走到对方面前的攻击者挨了还击）回挨打前站的地方
ok(JSON.stringify(knockbackRest(197, 202, 197, 202)) === "[197,202]", "站在原位 → 回原位");
ok(JSON.stringify(knockbackRest(200, 205, 197, 202)) === "[197,202]", "离原位 ≤ 8 像素也算在原位");
ok(JSON.stringify(knockbackRest(653, 449, 197, 202)) === "[653,449]", "站在对方面前 → 回挨打前的位置，不走回老远的原位");

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
