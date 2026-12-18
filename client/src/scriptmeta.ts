// ASSA「任务」页：内置任务脚本的分类、排序与前置条件表。
// 脚本标题（assascript.ts 的 BUILTIN_SCRIPTS 键）长这样：「【1.82红利】弥生与日美子的友谊 (渔村↔萨村全自动)」。
// 比对用「】」后面、第一个空格或括号前的任务名（例「弥生与日美子的友谊」「成人礼全自动」），
// 表里的 match 是这个任务名里要含的字；标题微调（加减「全自动」之类）也认得出来，比对不到的归「其他」。
// 版本以标题【】里的版本号为准（标题没写才用表里的 ver），版本内按表的顺序（原版任务链的逻辑顺序，参考 gamedata/jobdaily.txt 编号）。
// 版本号一律照官方首发版本（17173 任务攻略总表的版本分组；用户 2026-11-27「所有任务要回归官方本身对应的版本号」），
// 与服务端 quest.go questEraInfo 一致。
// 完成判断用任务日志（QuestLog：jobdaily.txt 条件成立的行，「已完成」那一行出现就是做完了）。
// 3.0–4.0 的行动脚本（标题「【3.0任务】…」「【4.0任务】…」）是一个任务一个档（scripts/v30/、scripts/v40/）；
// 这张表只保留每个任务的基本资料，行动脚本的前置条件（pre）与完成判断的补充（done / doneCheck）由各任务档自己带，
// 在文件尾 applyTaskFiles 收进来——写脚本的人不用改这里（规范见 reports/marathon_tools/SCRIPT3040_BRIEF.md）。

import { TASK_FILES } from "./scripts/taskfiles.ts";
import { ACTION_TITLE_RE } from "./scripts/taskfile.ts";

export interface QuestRow { name: string; state: string }

/** 判断某个任务做完没有要用到的资料（任务日志 + 宠物名） */
export interface PrereqCtx {
  quests: QuestRow[];
  petNames?: string[];
}

export interface TaskMeta {
  /** 本表里的代号（前置条件用它互相引用），也是给玩家看的任务名 */
  id: string;
  /** 标题任务名里要含的字 */
  match: string;
  ver: "1.82" | "2.0" | "2.5" | "3.0" | "4.0";
  /** 任务日志里的任务名（jobdaily.txt 第三栏）：全部「已完成」才算做完；空 = 任务日志看不到，判断不了 */
  done: string[];
  /** 前置：每一项是代号；"A|B" 表示做完其中一个就行 */
  pre?: string[];
  /** 自订判断（取代 done）：true 做完、false 没做、null 看不出来 */
  doneCheck?: (ctx: PrereqCtx) => boolean | null;
  /** 面板上归到哪一组（不写就照标题里的版本）：「核心」= 核心任务（四大洞窟、玛蕾菲雅、转生），排在 2.0 之后、2.5 之前（用户 2026-11-29 定） */
  group?: "核心";
  /** 在那一组里的类别名（不写就照标题【】里的类别字） */
  cat?: string;
  /** 不在面板的清单里列出来：已经被连做 / 一条龙取代的单套脚本。脚本本身还在（连做要调用、测试也在用），只是不让选 */
  hidden?: boolean;
  /** 这个任务有一套「连做」行动脚本（标题的任务名里带这几个字，例「连做」）：同任务的其他行动脚本（【3.0任务】【4.0任务】）不列，只列连做；指引照原规矩（有行动脚本就不列） */
  combo?: string;
}

/** 版本内的排列就是这张表的顺序（任务档补充的 done / doneCheck 在文件尾收进来） */
export const TASK_META: TaskMeta[] = [
  // ---------- 1.82：渔村、萨村一带的红利任务 → 成人礼 → 各村支线 → 四大洞窟 → 漆黑洞窟（人物转生） ----------
  // 成人礼、四大洞窟、漆黑洞窟（人物转生）都是 2.0 以前的老任务（17173 的南岛 / 转生四洞窟组，不标版本；台服 2001 年初开放），不是 2.5
  { id: "塔姆塔姆村药草", match: "塔姆塔姆村药草", ver: "1.82", done: ["塔姆塔姆村药草"] },
  { id: "塔姆塔姆医院麻痹解药", match: "麻痹解药", ver: "1.82", done: [] },
  { id: "弥生与日美子的友谊", match: "弥生与日美子", ver: "1.82", done: ["弥生与日美子的友谊"] },
  { id: "卡坦双任务", match: "卡坦双任务", ver: "1.82", done: ["亚姆亚姆的斧头(一)", "亚姆亚姆的斧头(二)", "卡坦的愿望"] },
  { id: "哥亚山小猪传情任务", match: "哥亚山小猪", ver: "1.82", done: ["哥亚山小猪传情任务(二)"] },
  { id: "成人礼", match: "成人礼", ver: "1.82", done: ["成人礼"] },
  { id: "梦德洞窟", match: "梦德洞窟", ver: "1.82", done: ["梦德洞窟"], pre: ["成人礼"] },
  { id: "老人萨顿的请求", match: "萨顿", ver: "1.82", done: ["老人萨顿的请求"] },
  { id: "恐龙博士", match: "恐龙博士", ver: "1.82", done: ["恐龙博士(一)", "恐龙博士(二)"] },
  { id: "龙穴之谜", match: "龙穴之谜", ver: "1.82", done: ["龙穴之谜"] },
  { id: "伐木任务", match: "伐木", ver: "1.82", done: ["伐木任务"] },
  { id: "强恩一族", match: "强恩一族", ver: "1.82", done: ["强恩一族"] },
  { id: "小猪爱情故事", match: "小猪爱情故事", ver: "1.82", done: ["小猪爱情故事"] },
  { id: "打矿", match: "打矿", ver: "1.82", done: ["打矿"] },
  { id: "五兄弟之谜", match: "五兄弟之谜", ver: "1.82", done: ["五兄弟之谜"] },
  { id: "黄金羚羊之谜", match: "黄金羚羊", ver: "1.82", done: ["黄金羚羊之谜"], pre: ["成人礼"] },
  { id: "梦幻洞窟", match: "梦幻洞窟", ver: "1.82", done: ["梦幻洞窟"], pre: ["成人礼"] },
  { id: "信差马祖", match: "信差马祖", ver: "1.82", done: ["信差马祖"] },
  { id: "琉璃洞窟", match: "琉璃洞窟", ver: "1.82", done: ["琉璃洞窟(一)"], pre: ["成人礼"], hidden: true },
  { id: "深红洞窟", match: "深红洞窟", ver: "1.82", done: ["深红洞窟"], pre: ["成人礼"], hidden: true },
  { id: "玄黄洞窟", match: "玄黄洞窟", ver: "1.82", done: ["玄黄洞窟(一)"], pre: ["成人礼"], hidden: true },
  { id: "猜谜三兄弟", match: "猜谜三兄弟", ver: "1.82", done: ["猜谜三兄弟"] },
  { id: "四宝玉之谜", match: "四宝玉", ver: "1.82", done: ["四宝玉之谜"] },
  // 水的使者只派给受过大地、火或风加护的人
  { id: "碧青的洞窟", match: "碧青", ver: "1.82", done: ["碧青的洞窟"], pre: ["成人礼", "琉璃洞窟|深红洞窟|玄黄洞窟"], hidden: true },
  // 四大洞窟连做（scripts/v182caves.ts）：琉璃 → 深红 → 玄黄 → 碧青一路做完，奖励存进随身寄放；四个都做完才算做完
  {
    id: "四大洞窟连做", match: "四大洞窟连做", ver: "1.82", done: [], pre: ["成人礼"], group: "核心", cat: "四大洞窟",
    doneCheck: (c) => ["琉璃洞窟", "深红洞窟", "玄黄洞窟", "碧青的洞窟"].every((id) => taskDone(id, c) === true),
  },
  { id: "漆黑洞窟", match: "漆黑洞窟", ver: "1.82", done: ["漆黑洞窟"], pre: ["琉璃洞窟", "深红洞窟", "玄黄洞窟", "碧青的洞窟"], group: "核心", cat: "转生" },

  // ---------- 2.0：英雄岛（五十年前的波拉岛）。黑乌力要「不可思议的贝壳」 ----------
  // 贝壳来源（原版）：记录点萨村 / 卡鲁它那做「弥生与日美子的友谊」弥生会回送；记录点渔村 / 加加的弥生派任务会把贝壳交掉，
  // 这时要接过「哥亚山小猪传情任务(一)」，卡鲁它那的玛丽娜丝的商人才免费给（脚本没贝壳会自己去拿）。所以前置是这两个之一。
  // 只有一套脚本：接任务 → 顺路换五块勾玉（打完龙王就换不到了）→ 龙王赠红暴 → 孙女换首饰；任务日志只有「萨姆吉尔任务」，做完即打 ✓
  { id: "萨姆吉尔任务", match: "萨姆吉尔任务", ver: "2.0", done: ["萨姆吉尔任务"], pre: ["弥生与日美子的友谊|哥亚山小猪传情任务"] },
  // 玛丽娜丝要萨姆吉尔任务做完才派。原版米兰达还要伐木任务那一系列给的采伐许可证、曼模竿要带杉的手环才出现；
  // 用户 2026-11-26 决定四圣石与伐木脱钩（gamedata 已改），所以不再列伐木任务当前置
  { id: "四圣石任务", match: "四圣石", ver: "2.0", done: ["四圣石任务"], pre: ["萨姆吉尔任务"] },

  // ---------- 2.5：精灵王（前半黑蛙王、后半封印迷宫与天空之岛） ----------
  // 祖父那里接：要先完成成人礼（event69 的条件 ENDEV=4）；做完给 Lv1 玛蕾菲雅（原版 event69_7 GetPet:1479，敌人 1479 等级 1~1）。
  // 任务日志前后半段都叫「精灵王任务」：已完成或身上有玛蕾菲雅 = 做完；进行中分不出前半段做完没有，当看不出来（不提示）
  {
    id: "精灵王·黑蛙王与玛蕾菲雅", match: "黑蛙王", ver: "2.5", done: ["精灵王任务"], pre: ["成人礼"],
    doneCheck: (c) => {
      if ((c.petNames ?? []).some((n) => n.includes("玛蕾菲雅"))) return true;
      const q = c.quests.filter((x) => x.name === "精灵王任务");
      if (q.some((x) => x.state.includes("完成"))) return true;
      return q.length ? null : false;
    },
  },
  // 玛蕾菲雅·一条龙（用户 2026-11-29）：领到玛蕾菲雅之后、宠物转生之前，喂满 → 练级看风景 → 61 级补喂 → 79 级改名存寄放，一套做完。
  // 以前分开的七套（一键喂满、打地 / 水 / 火 / 风灵石、灵石项链与喂食、练级与恢复记忆）已经删掉，只留这一套。
  // 做过一次宠物转生的人（专柜买的 / 再领的玛蕾菲雅）一样能做：前置沿用黑蛙王那一行的判断
  // （任务日志「精灵王任务」进行中分不出前半段做完没有，当看不出来，不提示）；脚本会自己检查玛蕾菲雅在不在。
  { id: "玛蕾菲雅·一条龙", match: "玛蕾菲雅·一条", ver: "2.5", done: [], pre: ["精灵王·黑蛙王与玛蕾菲雅"], group: "核心", cat: "玛蕾菲雅" },
  // 宠物转生（用户 2026-11-27：只寻路到漆黑顶楼精灵王面前，不代对话）：精灵王要事件 4 / 69 / 70（= 领到玛蕾菲雅），
  // 16F、21F 守门人要四个洞窟（genout/wpm_32016_31_39、wpm_32021_31_51）；漆黑洞窟任务（换精灵王之弓）本身不用做。
  // 任务日志分不出宠物转生做了没有（事件 71 也算「精灵王任务 进行中」），done 留空。match 要比「漆黑洞窟」长，才不会被它抢走
  {
    id: "漆黑洞窟·宠物转生", match: "漆黑洞窟·宠物转生", ver: "2.5", done: [], group: "核心", cat: "转生",
    pre: ["精灵王·黑蛙王与玛蕾菲雅", "琉璃洞窟", "深红洞窟", "玄黄洞窟", "碧青的洞窟"],
  },
  // 阶段指引随时可看；水池与迷宫的进入条件由游戏检查。
  { id: "精灵王·封印迷宫与天空之岛", match: "封印迷宫", ver: "2.5", done: ["精灵王任务"] },

  // ---------- 3.0：伊甸大陆（gamedata/jobdaily.txt 第 32–39 条；原版 NPC 在 npc/add80/eden1、eden2） ----------
  // 3.0 与 4.0 已合并成一个纪元，对所有人开放。神秘老人只是普通任务，不是纪元门槛。
  // 金飞（飞龙航空）是去伊甸的正路，其余都要先到得了伊甸；动物园 → 神秘老人 → 流浪铸造师 / 地城古瓜（原版要先做完神秘老人）。
  // 每个任务有「【3.0指引】」阶段指引（随时可看，所以表里不设前置，前置由指引自己说）；
  // 用户 2026-11-27 晚改口要写行动脚本「【3.0任务】」：行动脚本的前置（金飞 → 动物园 → 神秘老人 / 流浪铸造师；盐矿、水怪、水城爱情故事要金飞）
  // 写在各任务档（scripts/v30/<任务>.ts）的 pre 里，不在这张表。
  { id: "金飞任务", match: "金飞", ver: "3.0", done: ["金飞任务"] },
  // 动物园任务：面板只列「动物园任务连做」（用户 2026-11-29 定），三段单独的行动脚本不列，连做用 runscript 调用它们
  { id: "动物园任务", match: "动物园", ver: "3.0", done: ["动物园任务"], combo: "连做" },
  { id: "神秘老人任务", match: "神秘老人", ver: "3.0", done: ["神秘老人任务"] },
  { id: "流浪铸造师", match: "流浪铸造师", ver: "3.0", done: ["流浪铸造师"] },
  { id: "盐矿任务", match: "盐矿", ver: "3.0", done: ["盐矿任务"] },
  { id: "水怪任务", match: "水怪", ver: "3.0", done: ["水怪任务"] },
  // A / B 二选一：任务日志里两行都叫「水城爱情故事」加 A / B，标题照抄才分得开
  { id: "水城爱情故事A", match: "水城爱情故事A", ver: "3.0", done: ["水城爱情故事A"] },
  { id: "水城爱情故事B", match: "水城爱情故事B", ver: "3.0", done: ["水城爱情故事B"] },
  // 「小小战士大大志向」（地城古瓜，jobdaily 39）官方是 3.0 的地城任务（17173「地城任务1：料理铁人的修业」）；原版接任务要先做完神秘老人（ENDEV=84）
  { id: "小小战士大大志向", match: "小小战士", ver: "3.0", done: ["小小战士大大志向"] },
  // 「捉迷藏的里奥」（单机补的官方 3.0 任务，jobdaily 76）：靠身上的愿藏娃娃记进度，没有「已完成」（拿完奖励可以重新从 1/10 再做），所以 done 留空
  { id: "捉迷藏的里奥", match: "捉迷藏的里奥", ver: "3.0", done: [] },

  // ---------- 4.0：九大家族（gamedata/jobdaily.txt 第 40–46 条；原版 NPC 在 npc/eden3、npc/add80/eden3） ----------
  // 和 3.0 一样：「【4.0指引】」随时可看、表里不设前置；行动脚本「【4.0任务】」的前置写在各任务档（scripts/v40/<任务>.ts）的 pre 里。
  // 顺序照原版任务链：火神祭 → 火灵勇士；黑虎 → 小猪 → 王子 → 林务局长；黑虎 → 顽皮公主。
  { id: "火神祭任务", match: "火神祭", ver: "4.0", done: ["火神祭任务"] },
  { id: "火灵勇士任务", match: "火灵勇士", ver: "4.0", done: ["火灵勇士任务"] },
  { id: "火城黑虎任务", match: "火城黑虎", ver: "4.0", done: ["火城黑虎任务"] },
  { id: "风城小猪任务", match: "风城小猪", ver: "4.0", done: ["风城小猪任务"] },
  { id: "风城王子任务", match: "风城王子", ver: "4.0", done: ["风城王子任务"] },
  { id: "贪婪的林务局长", match: "林务局长", ver: "4.0", done: ["贪婪的林务局长"] },
  { id: "水城顽皮公主", match: "顽皮公主", ver: "4.0", done: ["水城顽皮公主"] },
  // 讦谯龙任务（蜥蜴任务，jobdaily 77）：原版没有任务旗标，任务日志只有「进行中」（身上有任务道具 / 人宠），没有已完成，done 留空；可重复做
  { id: "讦谯龙任务", match: "讦谯龙", ver: "4.0", done: [] },
];

/** 3.0–4.0 任务档补充的完成判断（done / doneCheck）：直接盖在表里对应的那一行上（档里没写的栏位沿用表里的） */
function applyTaskFiles(): void {
  for (const f of TASK_FILES) {
    const row = TASK_META.find((t) => t.id === f.id);
    if (!row) continue; // 代号对不上表：测试会挡
    if (f.done) row.done = f.done;
    if (f.doneCheck) row.doneCheck = f.doneCheck;
  }
}
applyTaskFiles();

export const VERSION_ORDER = ["1.82", "2.0", "核心", "2.5", "3.0", "4.0"] as const;
/** 核心任务那一组里的先后：四大洞窟 → 玛蕾菲雅 → 转生（人物、宠物） */
const CORE_ORDER = ["四大洞窟连做", "玛蕾菲雅·一条龙", "漆黑洞窟", "漆黑洞窟·宠物转生"];
/** 面板上那一组的名字 */
export function groupLabel(key: string): string { return key === "其他" ? "其他" : key === "核心" ? "核心任务" : `${key} 版本`; }

/**
 * 这条脚本要不要列在面板的清单里（用户 2026-11-29 整理清单）：
 *   - 表里标了 hidden 的不列（四大洞窟的四套单独脚本：已被连做取代，连做还要调用它们）；
 *   - 表里标了 combo 的任务：只列任务名带「连做」的那一套行动脚本，同任务的其他行动脚本（连做要调用的几段）不列；
 *   - 「【3.0指引】【4.0指引】」阶段指引，那个任务已经有代跑的行动脚本（【3.0任务】【4.0任务】）就不列，没有的照列。
 */
export function scriptListed(title: string, all: readonly string[]): boolean {
  const meta = taskMetaOf(title);
  if (meta?.hidden) return false;
  if (meta?.combo && ACTION_TITLE_RE.test(title.trim()) && !scriptTaskName(title).includes(meta.combo)) return false;
  if (meta && /^【\d+(?:\.\d+)?指引】/.test(title.trim())) {
    if (all.some((t) => ACTION_TITLE_RE.test(t.trim()) && taskMetaOf(t)?.id === meta.id)) return false;
  }
  return true;
}

/** 标题里「】」后、第一个空格或括号前的任务名 */
export function scriptTaskName(title: string): string {
  const i = title.indexOf("】");
  const rest = (i >= 0 ? title.slice(i + 1) : title).trim();
  const m = /^[^\s(（]+/.exec(rest);
  return m ? m[0] : rest;
}

/** 标题【】里的版本号（「【1.82红利】」→ "1.82"）；没有就是空字串 */
export function scriptTitleVer(title: string): string {
  const m = /^【\s*(\d+(?:\.\d+)?)/.exec(title.trim());
  return m ? m[1] : "";
}

/** 标题对到的任务；对不到回传 null（归「其他」） */
export function taskMetaOf(title: string): TaskMeta | null {
  const nm = scriptTaskName(title);
  // 表里较长的 match 先比（例：「漆黑洞窟·宠物转生」不能被「漆黑洞窟」抢走；本表本来就不重叠，这里只是保险）
  const sorted = [...TASK_META].sort((a, b) => b.match.length - a.match.length);
  return sorted.find((t) => nm.includes(t.match)) ?? null;
}

export interface ScriptGroup { label: string; titles: string[] }

/**
 * 把内置脚本标题分组排好：1.82 → 2.0 → 2.5 → 3.0 → 4.0 → 其他；版本以标题为准，
 * 版本内照 TASK_META 的顺序，同一个任务有好几条脚本时照原本的先后。
 */
export function groupScripts(titles: string[]): ScriptGroup[] {
  const order = new Map(TASK_META.map((t, i) => [t.id, i]));
  const byVer = new Map<string, { title: string; rank: number; idx: number }[]>();
  titles.forEach((title, idx) => {
    if (!scriptListed(title, titles)) return;
    const meta = taskMetaOf(title);
    const ver = meta ? (meta.group ?? (scriptTitleVer(title) || meta.ver)) : "";
    const key = meta && (VERSION_ORDER as readonly string[]).includes(ver) ? ver : "其他";
    const rank = meta ? (key === "核心" ? CORE_ORDER.indexOf(meta.id) : (order.get(meta.id) ?? 999)) : 999;
    if (!byVer.has(key)) byVer.set(key, []);
    byVer.get(key)!.push({ title, rank, idx });
  });
  const out: ScriptGroup[] = [];
  for (const key of [...VERSION_ORDER, "其他"]) {
    const list = byVer.get(key);
    if (!list?.length) continue;
    list.sort((a, b) => a.rank - b.rank || a.idx - b.idx);
    out.push({ label: groupLabel(key), titles: list.map((x) => x.title) });
  }
  return out;
}

/** 标题【】里版本号后面的类别字（「【1.82红利】」→ "红利"、「【3.0指引】」→ "指引"）；没有就是空字串 */
export function scriptTitleCat(title: string): string {
  const m = /^【\s*\d+(?:\.\d+)?([^】]*)】/.exec(title.trim());
  return m ? m[1].trim() : "";
}

/** 面板上显示的类别名 */
const CAT_LABEL: Record<string, string> = { 红利: "红利任务", 主线: "主线", 支线: "支线任务", 四大: "四大洞窟", 转生: "转生", 指引: "阶段指引" };
export function scriptCatLabel(cat: string): string { return CAT_LABEL[cat] ?? (cat || "其他"); }

/** 面板上只显示的任务名：标题里「】」后的任务名，去掉「全自动」「全程」这类尾巴（脚本完整标题不改，引擎和测试靠它） */
export function scriptShortName(title: string): string {
  return scriptTaskName(title).replace(/(?:全自动|全程)$/, "") || scriptTaskName(title);
}

export interface VersionTree { ver: string; label: string; cats: { label: string; titles: string[] }[] }

/** 面板的任务清单：版本 → 类别 → 任务（版本、版本内顺序沿用 groupScripts；类别照它在版本里第一次出现的先后，「阶段指引」固定排最后） */
export function groupScriptTree(titles: string[]): VersionTree[] {
  return groupScripts(titles).map((g) => {
    const cats = new Map<string, string[]>();
    for (const t of g.titles) {
      const c = taskMetaOf(t)?.cat ?? scriptCatLabel(scriptTitleCat(t));
      if (!cats.has(c)) cats.set(c, []);
      cats.get(c)!.push(t);
    }
    // 「阶段指引」一律排在最后：能代跑的行动脚本在前，只给提示的指引在后（不然哪一类在前要看第一个任务有没有行动脚本）
    const list = [...cats].map(([label, ts]) => ({ label, titles: ts }));
    const guide = scriptCatLabel("指引");
    return { ver: g.label === groupLabel("核心") ? "核心" : g.label.replace(/ 版本$/, ""), label: g.label, cats: [...list.filter((c) => c.label !== guide), ...list.filter((c) => c.label === guide)] };
  });
}

/** 这个任务做完没有：true 做完、false 没做完、null 任务日志看不出来 */
export function taskDone(id: string, ctx: PrereqCtx): boolean | null {
  const meta = TASK_META.find((t) => t.id === id);
  if (!meta) return null;
  if (meta.doneCheck) return meta.doneCheck(ctx);
  if (!meta.done.length) return null;
  return meta.done.every((qn) => ctx.quests.some((q) => q.name === qn && q.state.includes("完成")));
}

/**
 * 这条脚本的前置：行动脚本（【3.0任务】【4.0任务】）用任务档自己写的 pre（没写就沿用表里的）；
 * 其余脚本（含「【3.0指引】【4.0指引】」，随时可看）用表里的 pre。
 */
export function prereqsOf(title: string, meta: TaskMeta | null = taskMetaOf(title)): string[] {
  if (!meta) return [];
  if (ACTION_TITLE_RE.test(title.trim())) {
    const f = TASK_FILES.find((x) => x.id === meta.id);
    if (f?.pre) return f.pre;
  }
  return meta.pre ?? [];
}

/**
 * 启动脚本前看前置：回传还没做的任务名（"A|B" 的只要一个做完就算；任务日志看不出来的不算没做）。
 * 对不到任务、或前置都做完，回传空阵列。
 */
export function missingPrereqs(title: string, ctx: PrereqCtx): string[] {
  const meta = taskMetaOf(title);
  const pre = prereqsOf(title, meta);
  if (!pre.length) return [];
  const miss: string[] = [];
  for (const p of pre) {
    const alts = p.split("|");
    const ok = alts.some((a) => taskDone(a, ctx) !== false);
    if (!ok) miss.push(alts.length > 1 ? `${alts.join("、")}其中一个` : alts[0]);
  }
  return miss;
}
