// 客户端 /qwarp 楼层白名单要和服务端 qwarpAllowedFloor 一致。运行：node client/test/qwarpfloors.test.ts
import assert from "node:assert/strict";
import fs from "node:fs";
import { QWARP_ALLOWED_FLOORS } from "../src/qwarpfloors.ts";

const go = fs.readFileSync(new URL("../../server/internal/world/pseconomy_v2.go", import.meta.url), "utf8");
const fn = /func qwarpAllowedFloor\(fl int\) bool \{([\s\S]*?)\n\}/.exec(go);
assert.ok(fn, "找不到服务端 qwarpAllowedFloor");
const server = new Set<number>();
for (const m of fn[1].matchAll(/case ([\d,\s]+):/g)) for (const n of m[1].split(",")) if (n.trim()) server.add(Number(n.trim()));
assert.ok(server.size > 30);
assert.deepEqual([...QWARP_ALLOWED_FLOORS].sort((a, b) => a - b), [...server].sort((a, b) => a - b));
for (const f of [10201, 31302, 30301, 5501]) assert.ok(QWARP_ALLOWED_FLOORS.has(f), `${f} 应该传得回去`);
// 快捷传送清单里每一个点的楼层都在白名单里（深红洞窟 30502、伊甸园区 700、塔耳塔城区 708 是「只放这一个落点」的楼层，服务端另外放行）
import { QUICK_WARP_CATEGORIES, floorRequiredEra } from "../src/quickwarp.ts";
for (const c of QUICK_WARP_CATEGORIES) {
  for (const e of c.entries) {
    if (e.floor === 30502 || e.floor === 700 || e.floor === 708) continue;
    assert.ok(QWARP_ALLOWED_FLOORS.has(e.floor), `${c.label}「${e.name}」楼层 ${e.floor} 不在 /qwarp 白名单`);
  }
}
// 2026-11-28 补的 4.0 / 5.0 落点：客户端的版本门槛要等于服务端 floorRequiredEra（era.go；服务端那边 TestQuickWarpHighVersionEntries 守同一张表）
// 纪元编号：Era40 = 3（3.0-4.0），Era50 = 4（5.0）
// 第二轮（2026-11-28）：新庄园门口 700/708/702 是 3.0（Era30 = 2）、704 与 4.0 洞窟 60053/60057/7402 是 Era40 = 3；职业公会 8216-8221 是 7.0（Era70 = 6）
const wantEra: Record<number, number> = {
  7500: 4, 60049: 3, 60051: 3, 817: 4, 60063: 2, 60072: 2, 8001: 4, 8010: 4, 60050: 3, // 萨伊洛山洞 60063、库沙达洞窟 60072 自 2026-12-01 起照 3.0 开放抓宠
  700: 2, 708: 2, 702: 2, 705: 2, 704: 3, 7402: 3, 60053: 3, 60057: 3,
  8216: 6, 8217: 6, 8218: 6, 8219: 6, 8220: 6, 8221: 6,
  // 弗烈顿庄园 8030–8038 是 4.0（Era40 = 3），前后的 8029、8039 仍是 5.0
  8030: 3, 8031: 3, 8038: 3, 8029: 4, 8039: 4,
  // 旧账归位：无息之境 7600 是 5.0（跟瑞尔亚斯之都一段）、流冰回廊 78-99 是 6.0、魔域 61000 起是 8.0
  7600: 4, 78: 5, 99: 5, 61000: 7, 61120: 7,
  // 同一段 8100..8999 里其余的楼层一点没变（魔法之城 4.0），8000..8099 除弗烈顿庄园外仍是 5.0；沉船 8100、8101 只出 6.0 的怪，算 6.0
  8100: 5, 8101: 5, 8102: 3, 8215: 3, 8222: 3, 8257: 3, 8000: 4, 8010: 4,
};
for (const [fl, era] of Object.entries(wantEra)) assert.equal(floorRequiredEra(Number(fl)), era, `楼层 ${fl} 的版本门槛应是纪元 ${era}`);
// 二楼 60050 不放行；6.0 以后（遇敌区是空的）与 7.0 公会（门槛不对）没有落点
assert.ok(!QWARP_ALLOWED_FLOORS.has(60050));
for (const c of QUICK_WARP_CATEGORIES) for (const e of c.entries) assert.ok(!(e.floor >= 61000 || e.floor === 7600 || (e.floor >= 8100 && e.floor <= 8999 && e.floor !== 8257 && (e.floor < 8216 || e.floor > 8218))), `${e.name} 属于 6.0 以后`);
console.log(`PASS qwarpfloors.test.ts（${server.size} 层与服务端一致）`);

// 2026-12-01 开放封顶在 3.0-4.0：ESC 快捷传送（VISIBLE_WARP_CATEGORIES）里要 5.0 以后才进得去的点整个不列（不是灰着写「需 5.0」），3.0-4.0 及以前的点都在
import { VISIBLE_WARP_CATEGORIES, ERA_CAP, eraBeyondCap } from "../src/quickwarp.ts";
const visible = VISIBLE_WARP_CATEGORIES.flatMap((c) => c.entries);
for (const e of visible) assert.ok(!eraBeyondCap(Math.max(e.minEra ?? 1, floorRequiredEra(e.floor))), `${e.name} 要 5.0 以后才进得去，不该列出`);
const visNames = new Set(visible.map((e) => e.name));
for (const n of ["瑞尔亚斯之都", "白狼勇士公会", "追猎者公会", "暗灵法师公会", "泪之海海底深处", "史东尔洞窟1F入口", "沙己夫洞窟1F入口"]) assert.ok(!visNames.has(n), `${n} 是 5.0 以后的点，不该列出`);
for (const n of ["萨伊洛山洞1F入口", "库沙达洞窟1F入口"]) assert.ok(visNames.has(n), `${n} 自 2026-12-01 起照 3.0 开放抓宠，要列出`);
assert.ok(visible.some((e) => e.floor === 2009) && visible.some((e) => e.floor === 7300), "2.5 和 3.0-4.0 的点要在");
assert.ok(visible.length >= 40 && visible.length < QUICK_WARP_CATEGORIES.flatMap((c) => c.entries).length, "封顶以内的点是大多数，但确实拿掉了一些");
assert.equal(ERA_CAP, 3);
console.log(`PASS qwarpfloors.test.ts 封顶（可见 ${visible.length} 个传送点）`);
