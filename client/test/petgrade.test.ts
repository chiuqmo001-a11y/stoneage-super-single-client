// 宠物成长率与六档评级（客户端只显示，评级由服务端 petgrade.go 算好随 ext.rate / ext.grade 发来）。运行：node client/test/petgrade.test.ts
import assert from "node:assert/strict";
import { BOT_DEFAULTS, MIN_GRADE_OPTIONS, PET_GRADES, calcCardsHtml, migrateMinPetDelta, parseBotOpts, petGradeIdx } from "../src/assa.ts";
import type { PetInfo } from "../src/proto.gen.ts";

// assa.ts 载入时可能碰到 localStorage，给个空的
const store = new Map<string, string>();
Object.defineProperty(globalThis, "localStorage", {
  configurable: true,
  value: {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => { store.set(k, String(v)); },
    removeItem: (k: string) => { store.delete(k); },
  },
});

const pet = (rate: number, grade: number, level = 50, name = "测试宠") => ({
  slot: 0, name, freeName: "", state: "rest", level, maxHp: 300, atk: 100, def: 80, agi: 90, loyalty: 100, rideable: false, trans: 0,
  ext: { rank: 0, grow: [], real: [250, 200, 220, 400], getLevel: 1, alloc: [], std: [], rate, grade },
} as unknown as PetInfo);

// 六档由低到高，颜色集中在 PET_GRADES 一处
assert.deepEqual(PET_GRADES.map((g) => g.grade), ["垃圾", "次品", "普通", "上等", "极品", "超极品"]);
assert.deepEqual(PET_GRADES.map((g) => g.color), ["#ff7b72", "#ffa657", "#e6edf3", "#7ee787", "#ffd84a", "#c77dff"]);

// 服务端发来的档位（1..6，0 = 没有）原样显示，客户端不自己算
for (let g = 1; g <= 6; g++) {
  const p = pet(500 + g, g);
  assert.equal(petGradeIdx(p), g - 1);
  const html = calcCardsHtml([p]);
  assert.ok(new RegExp(`class="assa-sc-grade"[^>]*>${PET_GRADES[g - 1].grade}</span>`).test(html), `档位 ${g}：${PET_GRADES[g - 1].grade}`);
  assert.ok(html.includes(`成长率 <b style="color:${PET_GRADES[g - 1].color}">5.0${g}</b>`), "成长率数字是服务端给的，跟着档位颜色走");
}
assert.equal(petGradeIdx(pet(0, 0)), -1, "没有评级");
assert.equal(petGradeIdx({ name: "x" } as unknown as PetInfo), -1, "没有 ext");

// 客户端不再有 Alloc 差值那套：就算 ext 里带着 alloc / std，档位也只认 ext.grade
{
  const p = pet(480, 2);
  (p.ext as unknown as { alloc: number[]; std: number[] }).alloc = [99, 99, 99, 99];
  (p.ext as unknown as { alloc: number[]; std: number[] }).std = [10, 10, 10, 10];
  assert.ok(/assa-sc-grade"[^>]*>次品</.test(calcCardsHtml([p])), "档位只认服务端发来的 grade");
}

// 抓宠筛选「评级≥」：预设是普通以上（2）；选项 不限 / 次品 / 普通 / 上等 / 极品 / 超极品
assert.equal(BOT_DEFAULTS.minPetGrade, 2);
assert.equal(parseBotOpts(null).minPetGrade, 2);
assert.deepEqual(MIN_GRADE_OPTIONS.map(([, t]) => t), ["不限", ...PET_GRADES.slice(1).map((g) => g.grade)]);
assert.equal(parseBotOpts({ minPetGrade: 4 }).minPetGrade, 4);
assert.equal(parseBotOpts({ minPetGrade: 9 }).minPetGrade, 2, "不合法退回预设");
assert.ok(!("minPetRank" in parseBotOpts({ minPetRank: 3 })) && !("minPetDelta" in parseBotOpts({ minPetDelta: 3 })), "档次与 Alloc 差值的旧设定不再有");

// 旧设定「个体≥」（开局分配点差值）平稳换成「评级≥」：不限 / 次品 / 普通 / 上等 / 极品 → 同名；更早的旧线先按新线算
for (const [old, now] of [[-99, 0], [-4, 1], [-1, 2], [3, 3], [6, 4], [-5, 1], [-2, 2], [1, 3], [4, 4], [8, 4]]) {
  assert.equal(parseBotOpts({ minPetDelta: old }).minPetGrade, now, `旧设定 ${old} → 评级下标 ${now}`);
}
assert.equal(migrateMinPetDelta(-99), 0);
assert.equal(parseBotOpts({ minPetDelta: "坏数据" }).minPetGrade, 2, "旧设定读不出来按预设（普通以上）");
assert.equal(parseBotOpts({ minPetDelta: 6, minPetGrade: 1 }).minPetGrade, 1, "新旧都有，认新的");

console.log("pet grade client ok");
