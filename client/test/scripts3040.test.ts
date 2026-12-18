// 3.0–4.0 任务行动脚本的结构性检查（一个任务一个档：scripts/v30/、scripts/v40/）。运行：node client/test/scripts3040.test.ts
// 不写死脚本数量：各任务档写了几套就检查几套；每套都要标题格式对、对得上任务、能被引擎接受、守规范（SCRIPT3040_BRIEF.md）。
// 内置脚本通用的静态检查（跳转标签存在、没有 GM 指令、指令都是引擎认得的、三开关、靠任务日志 / 道具确认进度）在 assascript.test.ts 第 8 节，对所有脚本都做；这里是 3.0–4.0 专属的几条。
import assert from "node:assert/strict";
import { AssaScriptEngine, BUILTIN_SCRIPTS, expandSnippets, type ScriptEnv } from "../src/assascript.ts";
import { TASK_META, missingPrereqs, scriptTitleVer, taskMetaOf } from "../src/scriptmeta.ts";
import { ACTION_TITLE_RE, mergeTaskScripts, type TaskScriptFile } from "../src/scripts/taskfile.ts";
import { TASK_FILES } from "../src/scripts/taskfiles.ts";
import { TASK_FILES_30 } from "../src/scripts/v30/index.ts";
import { TASK_FILES_40 } from "../src/scripts/v40/index.ts";

/** 18 个任务：档名（不含 .ts）→ TASK_META 代号。档名与代号的对照也写在规范档里 */
const EXPECT: { dir: "v30" | "v40"; ver: "3.0" | "4.0"; file: string; id: string }[] = [
  ...[["jinfei", "金飞任务"], ["zoo", "动物园任务"], ["salt", "盐矿任务"], ["kraken", "水怪任务"], ["loveA", "水城爱情故事A"],
    ["loveB", "水城爱情故事B"], ["smith", "流浪铸造师"], ["gugua", "小小战士大大志向"], ["leo", "捉迷藏的里奥"], ["oldman", "神秘老人任务"]]
    .map(([file, id]) => ({ dir: "v30" as const, ver: "3.0" as const, file, id })),
  ...[["heihu", "火城黑虎任务"], ["huoshen", "火神祭任务"], ["xiaozhu", "风城小猪任务"], ["huoling", "火灵勇士任务"], ["wangzi", "风城王子任务"],
    ["gongzhu", "水城顽皮公主"], ["linwu", "贪婪的林务局长"], ["gan", "讦谯龙任务"]]
    .map(([file, id]) => ({ dir: "v40" as const, ver: "4.0" as const, file, id })),
];

// ---------------- 一、档案摆法：18 个档都在、代号对得上、汇总没漏没重 ----------------
{
  assert.equal(EXPECT.length, 18);
  for (const e of EXPECT) {
    const mod = await import(`../src/scripts/${e.dir}/${e.file}.ts`);
    const f = mod.TASK as TaskScriptFile;
    assert.ok(f && typeof f.scripts === "object", `${e.dir}/${e.file}.ts 要导出 TASK = { id, scripts }`);
    assert.equal(f.id, e.id, `${e.dir}/${e.file}.ts 的任务代号应是「${e.id}」`);
    const row = TASK_META.find((t) => t.id === e.id);
    assert.ok(row, `scriptmeta 的 TASK_META 里没有任务「${e.id}」`);
    assert.equal(row!.ver, e.ver, `${e.id} 在 TASK_META 里的版本应是 ${e.ver}`);
    assert.ok(TASK_FILES.includes(f), `${e.dir}/${e.file}.ts 没被汇总档收进去`);
  }
  assert.deepEqual(TASK_FILES_30.map((f) => f.id), EXPECT.filter((e) => e.dir === "v30").map((e) => e.id));
  assert.deepEqual(TASK_FILES_40.map((f) => f.id), EXPECT.filter((e) => e.dir === "v40").map((e) => e.id));
  assert.equal(new Set(TASK_FILES.map((f) => f.id)).size, TASK_FILES.length, "任务代号不能重复");
  const merged = mergeTaskScripts(TASK_FILES);
  assert.deepEqual(merged.dup, [], `不同任务档里有重复的标题：${merged.dup.join("、")}`);
  for (const title of Object.keys(merged.scripts)) assert.ok(title in BUILTIN_SCRIPTS, `${title} 没并进 BUILTIN_SCRIPTS`);
  // 任务档补充的前置 / 完成判断要指得到表里的任务
  const ids = new Set(TASK_META.map((t) => t.id));
  for (const f of TASK_FILES) for (const p of f.pre ?? []) for (const a of p.split("|")) assert.ok(ids.has(a), `${f.id} 的 pre 里的 ${a} 不在 TASK_META 里`);
}

// ---------------- 二、每套行动脚本的结构检查（同一份检查函数，下面还拿假脚本自测一遍） ----------------
const NAV_OK = new Set(["label", "goto", "call", "return", "end", "exit", "if", "ifmap", "ifpos", "ifquest", "ifitem", "ifpet", "ifnpc", "check",
  "inc", "dec", "let", "dim", "print", "pause", "waituser", "beep", "questhint", "walkpos", "walkwarp", "chmap", "waitmap", "waitpos", "delay", "heal", "qwarp", "w", "stopeo"]);

function stubEnv(): ScriptEnv {
  return {
    status: () => null, inv: () => [], gold: () => 0, floor: () => 2000, pos: () => [10, 10],
    isBattle: () => false, isMoving: () => false, pets: () => [], partyCount: () => 1, nearbyNpcs: () => [],
    currentNpcWin: () => null, currentShopWin: () => null,
    walkTo() {}, turn() {}, talk() {}, replyNpc() {}, replyShop() {}, useItem() {}, moveItem() {}, dropItem() {}, useMagic() {}, pickUp() {},
    petState() {}, petRide() {}, petRename() {}, dropPet() {}, returnHome() {},
    autoEncount: () => false, setAutoEncount() {}, setFlag() {}, setLockPet() {}, sendChat() {},
    quests: () => [], log() {},
  };
}

/** 回传这套脚本违反的规范（空阵列 = 合格） */
function problems(file: TaskScriptFile, dirVer: string, title: string, src: string): string[] {
  const bad: string[] = [];
  // 1. 标题：【3.0任务】<任务名> (<路线概要>)；版本与所在目录一致，对得到本档的任务
  if (!/^【(3\.0|4\.0)任务】\S+ \(.+\)$/.test(title)) bad.push("标题格式应为「【3.0任务】<任务名> (<路线概要>)」（4.0 的写【4.0任务】；括号用半形、前面一个空格）");
  if (!ACTION_TITLE_RE.test(title) || scriptTitleVer(title) !== dirVer) bad.push(`标题的版本号应是 ${dirVer}（和目录一致）`);
  if (taskMetaOf(title)?.id !== file.id) bad.push(`标题里的任务名对不到任务「${file.id}」（scriptmeta 的 match 要包含在任务名里）`);
  // 2. 共用片段都在；引擎接受
  const ex = expandSnippets(src);
  if (ex.missing.length) bad.push(`用到不存在的共用片段 ${ex.missing.join("、")}`);
  else {
    const eng = new AssaScriptEngine(stubEnv());
    try {
      eng.start(src);
      if (!eng.running) bad.push(`引擎没有接受这套脚本：${eng.status}`);
      for (let t = 1_000_000, i = 0; i < 40 && eng.running; i++, t += 700) eng.tick(t);
    } catch (e) {
      bad.push(`引擎跑这套脚本时抛错：${(e as Error).message}`);
    } finally {
      eng.stop();
    }
  }
  const lines = src.split("\n").map((l) => l.trim()).filter((l) => l && !l.startsWith(";") && !l.startsWith("'") && !l.startsWith("//"));
  const has = (re: RegExp) => lines.some((l) => re.test(l));
  // 3. 断点续跑：.log. 标签（断线重连跳这里）
  if (!has(/^label \.log\.$/)) bad.push("缺 label .log.（断线重连后从这里按任务进度接着跑）");
  // 4. 记下的开关要在 .end. 里恢复
  if (has(/^call @flags_save$/) && !(has(/^label \.end\.$/) && has(/^call @flags_restore$/))) bad.push("call @flags_save 了，但没有 label .end. + call @flags_restore");
  // 5. 头目战一套用：@boss_on / @boss_retry / @boss_off 要成套（准头目用 @boss_solo 不在此列）
  if (has(/^call @boss_on$/) && !(has(/^call @boss_retry$/) && has(/^call @boss_off$/))) bad.push("call @boss_on 了，但没有成套的 @boss_retry（打输）与 @boss_off（打赢）");
  // 6. 暂停与等玩家都要写提示文字（让玩家知道在等什么）
  for (const l of lines) if (/^(pause|waituser)$/.test(l)) bad.push(`「${l}」没写提示文字`);
  // 7. 大厅坐标只写在共用片段里；不依赖「买智慧果 / 忠诚 / 常规宠技」
  for (const l of lines) {
    if (/^(say\s+\/)?qwarp[\s,]+2009\b/.test(l.replace(/^say\s+\//, "qwarp "))) bad.push(`「${l}」去 24H 大厅要用 call @hall_arrive，不要写死大厅坐标`);
    if (/^buy\s.*(智慧果|忠诚|宠技)/.test(l)) bad.push(`「${l}」不要依赖买智慧果 / 忠诚 / 常规宠技（军需官、行商的货在调整）`);
  }
  // 8. 只做寻路的脚本（标题注明「迷宫寻路」）：不打怪、不对话、不买卖，只准寻路类指令，开关只准动「赶路逃跑」
  if (/迷宫寻路/.test(title)) {
    for (const l of lines) {
      const cmd = l.split(/\s/)[0].toLowerCase();
      if (cmd === "set") { if (l !== "set 赶路逃跑,1") bad.push(`寻路脚本只准「set 赶路逃跑,1」，不该有「${l}」`); continue; }
      if (!NAV_OK.has(cmd)) bad.push(`寻路脚本不该有「${l}」`);
    }
  }
  return bad;
}

// 真实的脚本
let checked = 0;
for (const e of EXPECT) {
  const f = TASK_FILES.find((x) => x.id === e.id)!;
  for (const [title, src] of Object.entries(f.scripts)) {
    const bad = problems(f, e.ver, title, src);
    assert.deepEqual(bad, [], `${e.dir}/${e.file}.ts：${title}\n  - ${bad.join("\n  - ")}`);
    checked++;
  }
}

// ---------------- 三、自测：检查函数本身抓得到问题（假脚本）、放得过合格的 ----------------
{
  const fake: TaskScriptFile = { id: "金飞任务", scripts: {} };
  const T = "【3.0任务】金飞任务 (飞龙航空→霍特雷敦)";
  const good = `; 金飞\ncall @flags_save\nlabel .log.\nifquest 金飞任务,已完成,done\ncall @trip_on\ncall @boss_on\ntalk 霍特雷敦\ncall @boss_retry\ncall @boss_off\npause 要交宠物了，确认就续跑\nlabel done\nend\nlabel .end.\ncall @flags_restore\nend\nlabel .err.\nend`;
  assert.deepEqual(problems(fake, "3.0", T, good), []);
  const has = (src: string, title = T, f = fake, ver = "3.0") => problems(f, ver, title, src).join("|");
  assert.match(has(good, "【3.0指引】金飞任务 (阶段指引)"), /标题格式/);
  assert.match(has(good, "【3.0任务】金飞任务 阶段"), /标题格式/);
  assert.match(has(good, "【4.0任务】金飞任务 (x)"), /版本号应是 3\.0/);
  assert.match(has(good, "【3.0任务】动物园任务 (x)"), /对不到任务「金飞任务」/);
  assert.match(has(good.replace("label .log.\n", "")), /缺 label \.log\./);
  assert.match(has(good.replace("label .end.\ncall @flags_restore\n", "")), /flags_restore/);
  assert.match(has(good.replace("call @boss_off\n", "")), /成套的 @boss_retry/);
  assert.match(has(good.replace("pause 要交宠物了，确认就续跑", "pause")), /没写提示文字/);
  assert.match(has(good + "\nqwarp 2009,12,35"), /call @hall_arrive/);
  assert.match(has(good + "\nbuy 智慧果,1"), /不要依赖买智慧果/);
  assert.match(has(good.replace("talk 霍特雷敦", "call @不存在的片段")), /不存在的共用片段/);
  const nav = "label .log.\nifquest 神秘老人任务,已完成,x\nset 赶路逃跑,1\nwalkpos 1,1\nlabel x\nend";
  const NT = "【3.0任务】神秘老人任务 (阶段指引／迷宫寻路)";
  const oldman: TaskScriptFile = { id: "神秘老人任务", scripts: {} };
  assert.deepEqual(problems(oldman, "3.0", NT, nav), []);
  assert.match(has(nav + "\ntalk 老人", NT, oldman), /寻路脚本不该有「talk 老人」/);
  assert.match(has(nav + "\nset 自动战斗,1", NT, oldman), /只准「set 赶路逃跑,1」/);
}

// ---------------- 四、前置条件：行动脚本用任务档的 pre，指引脚本不受影响 ----------------
{
  const f = TASK_FILES.find((x) => x.id === "动物园任务")!;
  const oldPre = f.pre;
  try {
    f.pre = ["金飞任务"];
    assert.deepEqual(missingPrereqs("【3.0任务】动物园任务 (x)", { quests: [] }), ["金飞任务"], "行动脚本启动前要提示任务档里写的前置");
    assert.deepEqual(missingPrereqs("【3.0任务】动物园任务 (x)", { quests: [{ name: "金飞任务", state: "已完成" }] }), []);
    assert.deepEqual(missingPrereqs("【3.0指引】动物园任务 (阶段指引)", { quests: [] }), [], "指引脚本随时可看，不受任务档 pre 影响");
    f.pre = undefined;
    assert.deepEqual(missingPrereqs("【3.0任务】动物园任务 (x)", { quests: [] }), [], "任务档没写 pre 就不检查");
  } finally {
    f.pre = oldPre;
  }
}

console.log(`PASS scripts3040.test.ts (18 个任务档、汇总、标题与结构规范；已检查 ${checked} 套行动脚本)`);
