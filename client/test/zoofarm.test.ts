// 动物园·救拉斯基（scripts/v30/zoo.ts 第二套）的三段刷怪（刷项圈、刷黑服、刷黑旗）：分身队被打散后要重新叫齐，开刷时显式关自动抓宠。运行：node client/test/zoofarm.test.ts
// 用真脚本里的刷怪段落（按标签截出来）加几个桩标签，在假世界里用真引擎跑。
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS, expandSnippets, type ScriptEnv } from "../src/assascript.ts";
import type { InvItem, S2CStatus } from "../src/proto.gen.ts";

const TITLE = Object.keys(BUILTIN_SCRIPTS).find((k) => k.startsWith("【3.0任务】动物园任务 (救拉斯基"))!;
assert.ok(TITLE, "第二套要在");
const SRC = BUILTIN_SCRIPTS[TITLE];
const cut = (from: string, to: string) => { const a = SRC.indexOf(from), b = SRC.indexOf(to, a + 1); assert.ok(a >= 0 && b > a, `${from} → ${to}`); return SRC.slice(a, b); };
const PREP = cut("label f_prep\n", "; ---------- 提示 ----------");

interface Farm { key: string; item: string; body: string; floorOk: number; stubs: string }
const FARMS: Farm[] = [
  { key: "项圈", item: "项圈", body: cut("label farm_collar\n", "; ========== 要黑色的服"), floorOk: 7000, stubs: "label to_collar\nreturn\n" },
  { key: "黑服", item: "黑色的服", body: cut("label farm_cloth\n", "; ========== 要拉斯基"), floorOk: 7000, stubs: "label to_cloth\nreturn\n" },
  { key: "黑旗", item: "黑色的旗", body: cut("label farm_flag\n", "; ---------- 刷怪前准备"), floorOk: 60041, stubs: "" },
];

function run(f: Farm, opt: { dissolveAt?: number; clone?: "是" | "否" } = {}) {
  const w = { party: 1, eo: false, inv: [] as InvItem[], chats: [] as string[], flags: [] as string[], logs: [] as string[], eoTicks: 0 };
  const env = {
    status: () => ({ level: 100, hp: 900, maxHp: 900, mp: 100, maxMp: 100, name: "刷怪侠" } as S2CStatus),
    inv: () => w.inv, gold: () => 0, floor: () => f.floorOk, pos: () => [10, 10], isBattle: () => false, isMoving: () => false, pets: () => [], partyCount: () => w.party,
    nearbyNpcs: () => [], currentNpcWin: () => null, currentShopWin: () => null, walkTo() {}, turn() {}, talk() {}, replyNpc() {}, replyShop() {}, useItem() {}, moveItem() {}, dropItem() {},
    useMagic() {}, pickUp() {}, petState() {}, petRide() {}, petRename() {}, dropPet() {}, returnHome() {},
    autoEncount: () => w.eo, setAutoEncount: (on: boolean) => { w.eo = on; },
    setFlag: (k: string, on: boolean) => { w.flags.push(`${k}:${on ? 1 : 0}`); }, setLockPet() {},
    sendChat: (t: string) => { w.chats.push(t); if (t === "/clone full") w.party = 5; if (t === "/clone clear") w.party = 1; },
    log: (t: string) => { w.logs.push(t); },
  } as unknown as ScriptEnv;
  const src = `let 刷怪分身=${opt.clone ?? "是"}\ngoto ${f.body.match(/^label (\w+)/)![1]}\n${f.body}\n${f.stubs}label lala_next\nprint 到下一步\nend\nlabel .err.\nend\n${PREP}`;
  const eng = new AssaScriptEngine(env);
  eng.start(src);
  let now = 1_000_000;
  for (let i = 0; i < 3000 && eng.running; i++) {
    if (w.eo) w.eoTicks++;
    if (opt.dissolveAt !== undefined && w.eoTicks === opt.dissolveAt) w.party = 1; // 本体逃跑过一次，分身队散了
    if (w.eoTicks === 60) w.inv.push({ slot: 9, name: f.item, pile: 1 } as InvItem); // 掉到了
    eng.tick(now); now += 600;
  }
  const said = (k: string) => w.logs.some((l) => l.includes(k));
  return { w, said, running: eng.running };
}

for (const f of FARMS) {
  // 分身队被打散：停遇敌、重新叫满（头目战准备）、再开遇敌，接着刷到掉落
  const a = run(f, { dissolveAt: 20 });
  assert.ok(!a.running && a.said("到下一步"), `${f.key}：刷到了照样往下走（${a.w.logs.slice(-3).join(" | ")}）`);
  assert.equal(a.w.chats.filter((c) => c === "/clone full").length, 2, `${f.key}：开刷前叫一次、被打散后重新叫一次（${a.w.chats.filter((c) => c.startsWith("/clone"))}）`);
  // 没被打散：不多叫
  const b = run(f);
  assert.equal(b.w.chats.filter((c) => c === "/clone full").length, 1, `${f.key}：队伍好好的不重叫`);
  // 刷怪分身=否：单人刷，不叫分身（被打散的概念不存在）
  const c = run(f, { clone: "否", dissolveAt: 20 });
  assert.equal(c.w.chats.filter((x) => x === "/clone full").length, 0, `${f.key}：单人刷不叫分身`);
  // 开刷那一步显式关自动抓宠
  assert.ok(a.w.flags.includes("自动抓宠:0"), `${f.key}：开刷时 set 自动抓宠,0`);
}
// 文字：只有这三段刷怪加了分身检查，每段一处
for (const f of FARMS) assert.equal((f.body.match(/^call @boss_on$/gm) ?? []).length, 1, `${f.key}：循环里一处分身检查`);
assert.ok(expandSnippets(SRC).text.includes("label @boss_on"), "头目战片段展开得出来");
console.log("PASS zoofarm.test.ts (刷项圈 / 黑服 / 黑旗：分身队打散后重新叫齐、单人刷不叫、开刷关自动抓宠)");
