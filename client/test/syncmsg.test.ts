// 资料同步走正式讯息（StatusSync / EraSync / PetDex / StayEncount），不再解析聊天文字。运行：node client/test/syncmsg.test.ts
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { fillDefaults, type S2CPetDex, type S2CStatusSync, type S2CStayEncount } from "../src/proto.gen.ts";

Object.defineProperty(globalThis, "localStorage", {
  configurable: true,
  value: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
});
const { overviewFromSync } = await import("../src/assa.ts");

// 服务端省略零值（omitempty）：收到的 StatusSync 补回每个栏位；倍率是 ×10 的整数
{
  const m = fillDefaults({ t: "StatusSync", maxGold: 2000000, expX10: 200, effExpX10: 231, era: 2, eraName: "3.0 伊甸新大陆" } as unknown as S2CStatusSync);
  assert.equal(m.gold, 0, "省略的石币补成 0");
  assert.equal(m.fruitMin, 0);
  assert.deepEqual(overviewFromSync(m), { maxGold: 2000000, exp: 20, effExp: 23.1, era: 2 });
}
{
  const p = fillDefaults({ t: "PetDex", era: 1, pct: 2 } as unknown as S2CPetDex);
  assert.deepEqual(p.rows, [], "没有名册时 rows 补成空阵列");
  const s = fillDefaults({ t: "StayEncount" } as unknown as S2CStayEncount);
  assert.equal(s.on, false, "关掉原地遇敌时 on 省略，补成 false");
}

// 客户端不再比对聊天句子取资料：程式码里（注释除外）不该再有这些标签与比对
const dir = new URL("../src/", import.meta.url);
const banned = ["【状态总览同步|", "【图鉴同步|", "|ERA=", "MAXGOLD",
  'includes("恶魔宝石模式已开启', 'includes("【原地遇敌】已关闭', 'includes("已自动停止原地遇敌', 'includes("当前位置不是遇敌区域'];
for (const f of readdirSync(dir).filter((n) => n.endsWith(".ts") && n !== "proto.gen.ts")) {
  const code = readFileSync(new URL(f, dir), "utf8").split("\n").filter((l) => !l.trim().startsWith("//") && !l.trim().startsWith("*")).join("\n");
  for (const b of banned) assert.ok(!code.includes(b), `${f} 还在解析聊天文字「${b}」`);
}

// main.ts 收这四种讯息（宠物百科的名册是 PetDex）
{
  const main = readFileSync(new URL("main.ts", dir), "utf8");
  for (const t of ["StatusSync", "EraSync", "PetDex", "StayEncount"]) assert.ok(main.includes(`c.on("${t}"`), `main.ts 要收 ${t}`);
}
console.log("syncmsg ok");
