// ASSA「任务」页的任务分类与前置条件表测试。运行：node client/test/scriptmeta.test.ts
import assert from "node:assert/strict";
import { BUILTIN_SCRIPTS } from "../src/assascript.ts";
import { TASK_META, groupScriptTree, groupScripts, missingPrereqs, scriptCatLabel, scriptListed, scriptShortName, scriptTaskName, scriptTitleCat, scriptTitleVer, taskDone, taskMetaOf } from "../src/scriptmeta.ts";

const titles = Object.keys(BUILTIN_SCRIPTS);

// 标题拆解
assert.equal(scriptTaskName("【1.82红利】弥生与日美子的友谊 (渔村↔萨村全自动)"), "弥生与日美子的友谊");
assert.equal(scriptTaskName("【1.82四大】琉璃洞窟·大地的羁绊（拉鲁→伊布→女神蒂亚特）"), "琉璃洞窟·大地的羁绊");
assert.equal(scriptTaskName("【1.82红利】哥亚山小猪传情任务(一)(二) (年青人)"), "哥亚山小猪传情任务");
assert.equal(scriptTitleVer("【1.82转生】漆黑洞窟全程"), "1.82");
assert.equal(scriptTitleVer("我的脚本"), "");

// 每条内置脚本都对得到任务（对不到会掉进「其他」，表要补）
for (const t of titles) assert.ok(taskMetaOf(t), `对不到任务：${t}`);
// 表里的前置都指得到表里的任务
const ids = new Set(TASK_META.map((t) => t.id));
for (const t of TASK_META) for (const p of t.pre ?? []) for (const a of p.split("|")) assert.ok(ids.has(a), `${t.id} 的前置 ${a} 不在表里`);
// 标题微调也认得出来；完全陌生的归其他
assert.equal(taskMetaOf("【2.5主线】成人礼 (海底)")?.id, "成人礼");
assert.equal(taskMetaOf("【2.0主线】萨姆吉尔任务 (接任务→五勾玉→龙王赠红暴→孙女换首饰)")?.id, "萨姆吉尔任务");
assert.equal(taskMetaOf("【2.0英雄岛】萨姆吉尔任务 (五十年前)")?.id, "萨姆吉尔任务", "标题微调也认得出来");
// 萨姆吉尔只剩一套脚本（用户 2026-11-27：首饰任务和龙王任务合并），旧的「英雄首饰」「2.0英雄岛」标题不能再有
assert.equal(titles.filter((t) => taskMetaOf(t)?.id === "萨姆吉尔任务").length, 1, "萨姆吉尔任务只能有一套内置脚本");
assert.ok(titles.includes("【2.0主线】萨姆吉尔任务 (接任务→五勾玉→龙王赠红暴→孙女换首饰)"));
assert.ok(!titles.some((t) => t.includes("英雄首饰") || t.includes("2.0英雄岛")), "旧的两套标题已删");
assert.ok(!TASK_META.some((t) => t.id === "萨姆吉尔英雄首饰"), "任务表里没有「萨姆吉尔英雄首饰」");
assert.equal(taskMetaOf("【3.0】没听过的任务"), null);

// 分组：1.82 → 2.0 → 2.5，版本内照逻辑顺序；2.5 最后一条是封印迷宫与天空之岛（黑暗精灵王）
const groups = groupScripts([...titles, "【3.0】没听过的任务"]);
// 3.0 起有「【3.0指引】」阶段指引脚本（之后的版本也会接在后面），对不到的归最后的「其他」
// 2026-11-29 清单整理（用户定）：四大洞窟、玛蕾菲雅、转生单独一组「核心任务」，排在 2.0 之后、2.5 之前
assert.deepEqual(groups.map((g) => g.label).slice(0, 6), ["1.82 版本", "2.0 版本", "核心任务", "2.5 版本", "3.0 版本", "4.0 版本"]);
assert.equal(groups.at(-1)!.label, "其他");
assert.deepEqual(groups.at(-1)!.titles, ["【3.0】没听过的任务"]);
// 清单里只列 scriptListed 的：被连做 / 一条龙取代的单套脚本、已有行动脚本的阶段指引不列（脚本本身还在库里）
const listed = titles.filter((t) => scriptListed(t, titles));
assert.equal(groups.reduce((n, g) => n + g.titles.length, 0), listed.length + 1);
{
  const hiddenIds = new Set(titles.filter((t) => !scriptListed(t, titles) && !/指引】/.test(t)).map((t) => taskMetaOf(t)!.id));
  assert.deepEqual([...hiddenIds].sort(), ["琉璃洞窟", "深红洞窟", "玄黄洞窟", "碧青的洞窟", "动物园任务"].sort(), "不列出来的单套脚本（动物园任务的三段：只列连做）");
  // 不列的指引：那个任务已经有行动脚本；没有行动脚本的指引照列
  for (const t of titles.filter((x) => /指引】/.test(x))) {
    const hasAction = titles.some((x) => /^【\d+(?:\.\d+)?任务】/.test(x) && taskMetaOf(x)?.id === taskMetaOf(t)?.id);
    assert.equal(scriptListed(t, titles), !hasAction, `${t}：有行动脚本就不列，没有就列`);
  }
  // 连做要调用的四套单洞窟脚本还在脚本库里（玛蕾菲雅除一条龙以外的七套单独脚本已删）
  for (const k of ["琉璃洞窟", "深红洞窟", "玄黄洞窟", "碧青"]) assert.ok(titles.some((t) => t.includes(k) && !t.includes("连做")), `${k} 的单套脚本还在库里`);
}
const gCore = groups[2].titles.map((t) => taskMetaOf(t)!.id);
assert.deepEqual(gCore, ["四大洞窟连做", "玛蕾菲雅·一条龙", "漆黑洞窟", "漆黑洞窟·宠物转生"], "核心任务：四大洞窟 → 玛蕾菲雅 → 人物转生 → 宠物转生");
const g25 = groups[3].titles.map((t) => taskMetaOf(t)!.id);
// 2.5 只列精灵王两套（玛蕾菲雅、宠物转生归核心任务）
assert.deepEqual(g25, ["精灵王·黑蛙王与玛蕾菲雅", "精灵王·封印迷宫与天空之岛"]);
const g182 = groups[0].titles.map((t) => taskMetaOf(t)!.id);
assert.ok(!g182.some((id) => /洞窟连做|^漆黑洞窟|^琉璃|^深红|^玄黄|^碧青/.test(id)), "四大洞窟、漆黑洞窟不在 1.82 里（归核心任务）");
assert.ok(TASK_META.findIndex((t) => t.id === "琉璃洞窟") < TASK_META.findIndex((t) => t.id === "碧青的洞窟"), "任务表里碧青排在琉璃之后");
assert.ok(g182.includes("成人礼") && g182.indexOf("成人礼") < g182.indexOf("梦德洞窟"), "成人礼归 1.82，排在要它当前置的梦德洞窟之前");
assert.equal(TASK_META.find((t) => t.id === "漆黑洞窟")?.ver, "1.82", "漆黑洞窟（人物转生）版本号仍是 1.82，只是面板上归核心任务");
assert.equal(TASK_META.find((t) => t.id === "小小战士大大志向")?.ver, "3.0", "地城古瓜官方是 3.0");
for (const t of TASK_META) if (["火神祭任务", "火灵勇士任务", "火城黑虎任务", "风城小猪任务", "风城王子任务", "贪婪的林务局长", "水城顽皮公主", "讦谯龙任务"].includes(t.id)) assert.equal(t.ver, "4.0", t.id);
assert.equal(groups[1].titles.map((t) => taskMetaOf(t)!.id).at(-1), "四圣石任务");
// 版本以标题为准：标题写 2.5 就排进 2.5
assert.equal(groupScripts(["【2.5主线】成人礼全自动"])[0].label, "2.5 版本");

// 完成判断与前置
const done = (...names: string[]) => names.map((name) => ({ name, state: "已完成" }));
assert.equal(taskDone("成人礼", { quests: [] }), false);
assert.equal(taskDone("成人礼", { quests: done("成人礼") }), true);
assert.equal(taskDone("成人礼", { quests: [{ name: "成人礼", state: "进行中" }] }), false);
assert.equal(taskDone("塔姆塔姆医院麻痹解药", { quests: [] }), null, "任务日志没有的任务看不出来");
assert.equal(taskDone("卡坦双任务", { quests: done("亚姆亚姆的斧头(一)", "亚姆亚姆的斧头(二)") }), false);

const t = (id: string) => titles.find((x) => taskMetaOf(x)?.id === id)!;
assert.deepEqual(missingPrereqs(t("漆黑洞窟"), { quests: done("琉璃洞窟(一)", "深红洞窟") }), ["玄黄洞窟", "碧青的洞窟"]);
assert.deepEqual(missingPrereqs(t("漆黑洞窟"), { quests: done("琉璃洞窟(一)", "深红洞窟", "玄黄洞窟(一)", "碧青的洞窟") }), []);
assert.deepEqual(missingPrereqs(t("碧青的洞窟"), { quests: done("成人礼") }), ["琉璃洞窟、深红洞窟、玄黄洞窟其中一个"]);
assert.deepEqual(missingPrereqs(t("碧青的洞窟"), { quests: done("成人礼", "深红洞窟") }), []);
assert.deepEqual(missingPrereqs(t("梦德洞窟"), { quests: [] }), ["成人礼"]);
assert.deepEqual(missingPrereqs(t("弥生与日美子的友谊"), { quests: [] }), [], "没有前置的任务");
assert.deepEqual(missingPrereqs("我的自存脚本", { quests: [] }), [], "对不到任务的不检查");
// 精灵王后半段：前半段（黑蛙王）做完的判断 —— 有玛蕾菲雅、或任务日志已完成；进行中看不出来就不提示
const all4 = done("琉璃洞窟(一)", "深红洞窟", "玄黄洞窟(一)", "碧青的洞窟", "漆黑洞窟", "成人礼");
assert.deepEqual(missingPrereqs(t("精灵王·封印迷宫与天空之岛"), { quests: [] }), []);
assert.deepEqual(missingPrereqs(t("精灵王·封印迷宫与天空之岛"), { quests: [...all4, { name: "精灵王任务", state: "进行中" }] }), []);
assert.deepEqual(missingPrereqs(t("精灵王·封印迷宫与天空之岛"), { quests: all4, petNames: ["玛蕾菲雅"] }), []);
// 宠物转生：要领到玛蕾菲雅（黑蛙王那段）和四个洞窟（16F、21F 守门人）；不被「漆黑洞窟」抢走
assert.equal(taskMetaOf("【2.5主线】漆黑洞窟·宠物转生 (寻路)")?.id, "漆黑洞窟·宠物转生");
assert.equal(taskMetaOf("【2.5终章】漆黑洞窟全程 (1F→20F)")?.id, "漆黑洞窟");
const caves4 = done("琉璃洞窟(一)", "深红洞窟", "玄黄洞窟(一)", "碧青的洞窟", "成人礼");
assert.deepEqual(missingPrereqs(t("漆黑洞窟·宠物转生"), { quests: caves4, petNames: ["玛蕾菲雅"] }), []);
assert.deepEqual(missingPrereqs(t("漆黑洞窟·宠物转生"), { quests: caves4 }), ["精灵王·黑蛙王与玛蕾菲雅"]);
assert.deepEqual(missingPrereqs(t("漆黑洞窟·宠物转生"), { quests: done("成人礼"), petNames: ["玛蕾菲雅"] }), ["琉璃洞窟", "深红洞窟", "玄黄洞窟", "碧青的洞窟"]);
// 玛蕾菲雅·一条龙：前置是领到玛蕾菲雅；做过一次宠物转生的人（任务日志「精灵王任务」进行中、玛蕾菲雅是专柜买的 / 再领的）
// 看不出来、不提示，不能把事件 71 当成「不能做」。以前分开的七套已删，表里不该再有它们的行
{
  const title = t("玛蕾菲雅·一条龙"), id = "玛蕾菲雅·一条龙";
  assert.equal(taskMetaOf(title)?.id, id);
  assert.deepEqual(missingPrereqs(title, { quests: [] }), ["精灵王·黑蛙王与玛蕾菲雅"], `${id}：没做黑蛙王那段就提示`);
  assert.deepEqual(missingPrereqs(title, { quests: [{ name: "精灵王任务", state: "进行中" }] }), [], `${id}：精灵王任务进行中（含转生过一次的，事件 71）不拦`);
  assert.deepEqual(missingPrereqs(title, { quests: [], petNames: ["玛蕾菲雅"] }), [], `${id}：身上有玛蕾菲雅不拦`);
  assert.deepEqual(TASK_META.filter((m) => m.id.startsWith("玛蕾菲雅·")).map((m) => m.id), [id], "玛蕾菲雅只剩一条龙这一行");
  assert.ok(!titles.some((x) => /玛蕾菲雅·(一键|打|灵石项链|练级)/.test(x)), "七套旧脚本已删");
}
assert.deepEqual(missingPrereqs(t("四圣石任务"), { quests: done("萨姆吉尔任务") }), [], "四圣石与伐木脱钩（用户 2026-11-26 决定）");
assert.deepEqual(missingPrereqs(t("四圣石任务"), { quests: [] }), ["萨姆吉尔任务"], "四圣石的前置仍是萨姆吉尔任务");
assert.equal(taskDone("萨姆吉尔任务", { quests: done("萨姆吉尔任务") }), true, "合并后的萨姆吉尔任务做完打 ✓");
assert.equal(taskDone("萨姆吉尔任务", { quests: [{ name: "萨姆吉尔任务", state: "进行中" }] }), false);

// 3.0：伊甸大陆的任务排在 2.5 之后，水城爱情 A / B 分得开
const g30 = groupScripts(["【3.0支线】水城爱情故事B (马修)", "【3.0主线】动物园任务", "【3.0主线】金飞任务 (飞龙航空)", "【3.0支线】水城爱情故事A"]);
assert.deepEqual(g30.map((g) => g.label), ["3.0 版本"]);
assert.deepEqual(g30[0].titles.map((t) => taskMetaOf(t)!.id), ["金飞任务", "动物园任务", "水城爱情故事A", "水城爱情故事B"]);
// 3.0 只有阶段指引脚本，随时可看（和精灵王指引一样不挡前置），前置由指引自己说
assert.deepEqual(missingPrereqs("【3.0指引】金飞任务 (阶段指引)", { quests: [] }), []);
assert.deepEqual(missingPrereqs("【3.0指引】动物园任务 (阶段指引)", { quests: done("精灵王任务") }), []);
assert.deepEqual(missingPrereqs("【3.0指引】神秘老人任务 (阶段指引)", { quests: [] }), []);
const g30guide = groupScripts([
  "【3.0指引】水城爱情故事B (阶段指引)", "【3.0指引】流浪铸造师 (阶段指引)", "【3.0指引】水怪任务 (阶段指引)",
  "【3.0指引】盐矿任务 (阶段指引)", "【3.0指引】神秘老人任务 (阶段指引)", "【3.0指引】水城爱情故事A (阶段指引)",
  "【3.0指引】动物园任务 (阶段指引)", "【3.0指引】金飞任务 (阶段指引)",
]);
assert.deepEqual(g30guide.map((g) => g.label), ["3.0 版本"]);
assert.deepEqual(g30guide[0].titles.map((t) => taskMetaOf(t)!.id),
  ["金飞任务", "动物园任务", "神秘老人任务", "流浪铸造师", "盐矿任务", "水怪任务", "水城爱情故事A", "水城爱情故事B"]);
assert.equal(taskDone("水城爱情故事A", { quests: [{ name: "水城爱情故事B", state: "已完成" }] }), false);

// 地城古瓜（小小战士大大志向）官方是 3.0 的地城任务：【3.0指引】，排在 3.0 最后
const kuga = "【3.0指引】小小战士大大志向 (阶段指引)";
assert.ok(titles.includes(kuga), `缺少 ${kuga}`);
const leo = "【3.0指引】捉迷藏的里奥 (阶段指引)";
assert.ok(titles.includes(leo), `缺少 ${leo}`);
// 3.0 / 4.0 的行动脚本（【3.0任务】【4.0任务】）数量不定（各任务档写了才有），这里只看指引脚本的排序与数量
const isGuide = (t: string) => /^【\d+(?:\.\d+)?指引】/.test(t);
const g30all = groupScripts(titles.filter(isGuide)).find((g) => g.label === "3.0 版本")!.titles;
assert.equal(g30all.at(-2), kuga);
assert.equal(g30all.at(-1), leo, "捉迷藏的里奥（单机补的官方 3.0 任务）排在 3.0 指引的最后");
assert.equal(g30all.length, 10, "3.0 指引脚本库里共 10 套");
// 面板上 3.0 只列还没有行动脚本的指引：地城古瓜的行动脚本写好之后，3.0 十个任务都有行动脚本了，面板上不再单列指引（指引脚本还在脚本库里）
assert.deepEqual(groups.find((g) => g.label === "3.0 版本")!.titles.filter(isGuide), []);
assert.equal(taskMetaOf(leo)?.id, "捉迷藏的里奥");
assert.equal(TASK_META.find((t) => t.id === "捉迷藏的里奥")?.ver, "3.0");
assert.deepEqual(missingPrereqs(leo, { quests: [] }), [], "里奥的指引随时可看，前置由指引自己说");
assert.notEqual(taskDone("捉迷藏的里奥", { quests: [{ name: "捉迷藏的里奥", state: "已完成" }] }), true, "里奥可重复做，没有已完成，不会标成做完");

// 4.0：九大家族七个任务只有「【4.0指引】」阶段指引，排在 3.0 后面，随时可看
const T40 = ["火神祭任务", "火灵勇士任务", "火城黑虎任务", "风城小猪任务", "风城王子任务", "贪婪的林务局长", "水城顽皮公主", "讦谯龙任务"];
for (const n of T40) {
  const title = `【4.0指引】${n} (阶段指引)`;
  assert.ok(titles.includes(title), `缺少 4.0 指引脚本 ${title}`);
  assert.equal(taskMetaOf(title)?.id, n, `${title} 应对到任务 ${n}`);
  assert.equal(scriptTitleVer(title), "4.0");
  assert.deepEqual(missingPrereqs(title, { quests: [] }), [], `${title} 是指引，随时可看`);
}
const g40 = groupScripts([...T40].reverse().map((n) => `【4.0指引】${n} (阶段指引)`));
assert.deepEqual(g40.map((g) => g.label), ["4.0 版本"]);
assert.deepEqual(g40[0].titles.map((t) => taskMetaOf(t)!.id), T40);
assert.equal(titles.filter((t) => t.startsWith("【4.0指引】")).length, 8, "4.0 指引脚本库里共 8 套");
{
  const act40 = new Set(titles.filter((t) => t.startsWith("【4.0任务】")).map((t) => taskMetaOf(t)!.id));
  assert.equal(groups.find((g) => g.label === "4.0 版本")!.titles.filter(isGuide).length, 8 - act40.size, "4.0 面板上只列还没有行动脚本的指引");
}
assert.equal(taskDone("风城小猪任务", { quests: [{ name: "风城小猪任务", state: "进行中" }] }), false);
assert.equal(taskDone("风城小猪任务", { quests: done("风城小猪任务") }), true);

// 面板上的任务清单：版本 → 类别 → 只显示任务名（括号里的路线说明、「全自动」「全程」不显示；脚本完整标题不改）
{
  assert.equal(scriptTitleCat("【1.82红利】塔姆塔姆村药草 (哈罗山顶取药)"), "红利");
  assert.equal(scriptTitleCat("【3.0指引】金飞任务 (阶段指引)"), "指引");
  assert.equal(scriptTitleCat("我的脚本"), "");
  assert.equal(scriptShortName("【1.82主线】成人礼全自动 (海底→仪之试炼→回交15玉领仪之兜)"), "成人礼");
  assert.equal(scriptShortName("【1.82转生】漆黑洞窟全程 (1F→10F守护兽→20F→精灵王)"), "漆黑洞窟");
  assert.equal(scriptShortName("【1.82四大】琉璃洞窟·大地的羁绊（拉鲁→伊布→女神蒂亚特）"), "琉璃洞窟·大地的羁绊");
  assert.equal(scriptShortName("【2.5主线】漆黑洞窟·宠物转生 (带79级玛蕾菲雅寻路到精灵王面前)"), "漆黑洞窟·宠物转生");
  assert.equal(scriptShortName("【1.82红利】哥亚山小猪传情任务(一)(二) (年青人→商人贝壳)"), "哥亚山小猪传情任务");
  const tree = groupScriptTree(titles);
  assert.deepEqual(tree.map((g) => g.ver), ["1.82", "2.0", "核心", "2.5", "3.0", "4.0"], "版本顺序");
  assert.deepEqual(tree.map((g) => g.label), ["1.82 版本", "2.0 版本", "核心任务", "2.5 版本", "3.0 版本", "4.0 版本"]);
  assert.deepEqual(tree.find((g) => g.ver === "核心")!.cats.map((c) => [c.label, c.titles.length]), [["四大洞窟", 1], ["玛蕾菲雅", 1], ["转生", 2]], "核心任务的类别");
  assert.deepEqual(tree.find((g) => g.ver === "2.5")!.cats.flatMap((c) => c.titles).map((t) => scriptShortName(t)), ["精灵王·黑蛙王与玛蕾菲雅", "精灵王·封印迷宫与天空之岛"], "2.5 只有精灵王");
  // 每条脚本恰好出现一次（标题不改），版本以标题为准；显示名不带括号、不带路线说明
  const flat = tree.flatMap((g) => g.cats.flatMap((c) => c.titles));
  assert.deepEqual([...flat].sort(), [...listed].sort(), "清单里的脚本就是该列出来的那些，一条不多不少");
  for (const t of flat) {
    const nm = scriptShortName(t);
    assert.ok(nm && !/[()（）→↔\s]/.test(nm), `显示名只能是任务名：${nm}`);
    assert.ok(nm.length <= 14, `显示名太长：${nm}`);
  }
  const g182 = tree.find((g) => g.ver === "1.82")!;
  assert.deepEqual(g182.cats.map((c) => c.label), ["红利任务", "主线", "支线任务"], "1.82 的类别（四大洞窟、转生归核心任务）");
  assert.equal(scriptCatLabel("指引"), "阶段指引");
  // 3.0、4.0 的阶段指引脚本只在还没有行动脚本时才列；3.0 从 2026-11-28、4.0 从 2026-11-29 起有行动脚本（类别「任务」，排在指引前面），
  // 地城古瓜的行动脚本写好后 3.0 十个任务都有了，面板上只剩「任务」一个类别
  assert.deepEqual(tree.find((g) => g.ver === "3.0")!.cats.map((c) => c.label), ["任务"]);
  assert.equal(tree.find((g) => g.ver === "4.0")!.cats[0].label, "任务");
  assert.ok(tree.find((g) => g.ver === "4.0")!.cats.find((c) => c.label === "任务")!.titles.length >= 4, "4.0 的行动脚本（风城王子、林务局长、顽皮公主、讦谯龙……）");
}

// 动物园任务：库里有「连做」和三段单独的行动脚本 + 指引；面板的清单只列连做这一条（2026-11-29 用户定）
{
  const zooAll = titles.filter((x) => scriptTaskName(x).includes("动物园") && !/水怪/.test(scriptTaskName(x)));
  const zooAction = zooAll.filter((x) => /^【3\.0任务】/.test(x));
  const combo = zooAction.filter((x) => scriptTaskName(x).includes("连做"));
  assert.equal(combo.length, 1, "动物园任务有且只有一套连做");
  assert.equal(zooAction.length, 4, "库里：连做 + 三段单独的行动脚本");
  assert.deepEqual(zooAll.filter((x) => scriptListed(x, titles)), combo, "清单里动物园只列连做；三段和指引都不列");
  assert.equal(scriptListed("【3.0指引】动物园任务 (阶段指引)", titles), false, "指引：已有行动脚本，仍不列");
  // 面板：3.0 的「任务」类别里动物园只有一条，显示名就是任务名
  const tree3 = groupScriptTree(titles).find((g) => g.ver === "3.0")!;
  const zooRows = tree3.cats.flatMap((c) => c.titles).filter((x) => taskMetaOf(x)?.id === "动物园任务");
  assert.deepEqual(zooRows, combo);
  assert.equal(tree3.cats.find((c) => c.titles.includes(combo[0]))!.label, "任务");
  assert.ok(scriptShortName(combo[0]).startsWith("动物园任务") && scriptShortName(combo[0]).length <= 14 && !/[()（）\s]/.test(scriptShortName(combo[0])));
  // 完成打勾 = 任务日志「动物园任务」已完成；前置和原来第一段一样（金飞任务）
  assert.equal(taskDone("动物园任务", { quests: done("动物园任务") }), true);
  assert.equal(taskDone("动物园任务", { quests: [{ name: "动物园任务", state: "进行中" }] }), false);
  assert.deepEqual(missingPrereqs(combo[0], { quests: [] }), ["金飞任务"]);
  assert.deepEqual(missingPrereqs(combo[0], { quests: done("金飞任务") }), []);
  const seg1 = zooAction.find((x) => x.includes("沙利斯园长接任务"))!;
  assert.deepEqual(missingPrereqs(combo[0], { quests: [] }), missingPrereqs(seg1, { quests: [] }), "连做的前置和第一段一样");
  // 水怪任务的标题括号里有「动物园」，不能被对到动物园任务；别的 3.0 任务的清单不变
  const kr = titles.find((x) => /^【3\.0任务】水怪任务/.test(x))!;
  assert.equal(taskMetaOf(kr)?.id, "水怪任务");
  assert.ok(scriptListed(kr, titles));
  for (const id of ["金飞任务", "神秘老人任务", "流浪铸造师", "盐矿任务", "水怪任务", "水城爱情故事A", "水城爱情故事B"]) {
    assert.ok(titles.filter((x) => /^【3\.0任务】/.test(x) && taskMetaOf(x)?.id === id).every((x) => scriptListed(x, titles)), `${id} 的行动脚本照列`);
  }
}

console.log("PASS scriptmeta.test.ts (分类 / 排序 / 前置条件 / 面板清单)");
