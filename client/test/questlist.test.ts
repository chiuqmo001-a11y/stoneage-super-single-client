// ESC「任务一览」（questlist.ts）与「骑宠资质」（ridewindow.ts）的纯函数单元测试。运行：node client/test/questlist.test.ts
import { readFileSync } from "node:fs";
import { MAX_SHORT, buildOverview, nameUnits, shortName, statusOf, wrapText } from "../src/questlist.ts";
import { parseRide, rideCounts, rideLayout } from "../src/ridewindow.ts";
import { buildDexLines, parseDex } from "../src/dexwindow.ts";
import type { QuestEntry } from "../src/proto.gen.ts";
import { statusLineText, transUpper } from "../src/ui.ts";

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };
const q = (id: number, ver: string, name: string, state: string, hint = ""): QuestEntry => ({ id, name: `[${ver}] ${name}`, state, hint });

// 画面最下面那一行（2026-11-28 用户定）：「家族」名字 贰转 125级 骑宠名；不写血、气，不写骑宠等级
ok(statusLineText({ family: "家族", name: "阿斯蒂芬", trans: 2, level: 125, ride: "巴朵兰恩" }) === "「家族」阿斯蒂芬 贰转 125级 巴朵兰恩", "状态行：用户给的例子一字不差");
ok(statusLineText({ name: "甲", trans: 0, level: 9 }) === "甲 9级", "状态行：没有家族、没转生、没骑宠的段落不写");
ok(statusLineText({ family: "", name: "乙", trans: 5, level: 140, ride: "" }) === "乙 伍转 140级", "状态行：伍转");
ok([1, 2, 3, 4, 5, 6].map(transUpper).join("") === "壹转贰转叁转肆转伍转陆转" && transUpper(0) === "" && transUpper(9) === "陆转", "转生次数的大写");
ok(!/[耐气]|Lv|[0-9]+／/.test(statusLineText({ family: "族", name: "丙", trans: 1, level: 80, ride: "贝鲁卡" })), "状态行：没有血、气、Lv 字样");

// 状态字样
ok(statusOf(q(1, "1.82", "a", "[已做]")) === "done", "状态：已做 = 已完成");
ok(statusOf(q(1, "1.82", "a", "[进行中]")) === "going", "状态：进行中");
ok(statusOf(q(1, "1.82", "a", "[可做]")) === "todo" && statusOf(q(1, "1.82", "a", "[差前置]")) === "unmet", "状态：可做 = 未完成，差前置另算");
ok(statusOf(q(1, "5.0", "a", "[锁·需5.0]")) === "locked", "状态：锁 = 未开放");

// 简称：每个任务名都不超过 8 个全角字（用原版任务表里所有的名字验）
{
  const raw = new TextDecoder("gbk").decode(readFileSync(new URL("../../gamedata/jobdaily.txt", import.meta.url)));
  const names = new Set<string>(["讦谯龙任务", "捉迷藏的里奥"]);
  for (const line of raw.split(/\r?\n/)) {
    const f = line.split("|");
    if (f.length >= 4 && /^\d+$/.test(f[0]) && Number(f[0]) <= 100) names.add(f[2]);
  }
  const bad = [...names].filter((n) => nameUnits(shortName(`[2.0] ${n}`)) > MAX_SHORT);
  ok(names.size > 70 && bad.length === 0, `简称：${names.size} 个任务名全部在 ${MAX_SHORT} 个全角字以内${bad.length ? "（超长：" + bad.join("、") + "）" : ""}`);
  ok(shortName("[1.82] 玛蕾菲雅全新宠物力量之谜") === "宠物力量之谜" && shortName("[2.0] 萨姆吉尔任务") === "萨姆吉尔任务", "简称：长的用简称表，短的照原名并拿掉版本前缀");
}

// 分组 / 筛选 / 折叠未开放
const cat: QuestEntry[] = [
  q(1, "1.82", "甲", "[已做]"), q(2, "1.82", "乙", "[进行中]"), q(3, "1.82", "丙", "[可做]", "某人（某层）"),
  q(32, "3.0", "金飞", "[差前置]", "某人　还差：先做完乙"), q(76, "3.0", "里奥", "[可做]"),
  q(40, "4.0", "火神祭", "[可做]"),
  q(47, "5.0", "子", "[锁·需5.0]"), q(49, "6.0", "丑", "[锁·需6.0]"), q(63, "8.0", "寅", "[锁·需8.0]"),
];
{
  const all = buildOverview(cat, "all");
  ok(all.done === 1 && all.going === 1 && all.todo === 4 && all.locked === 3, `统计：已完成 1、进行中 1、未完成 4（可做+差前置）、未开放 3，实际 ${all.done}/${all.going}/${all.todo}/${all.locked}`);
  // 每个版本一行标题，未开放的版本也各自列出（不再并成「X 以后：未开放」）
  const heads = all.rows.filter((r) => r.kind === "group");
  ok(heads.map((r) => r.kind === "group" && r.ver).join(",") === "1.82,3.0,4.0,5.0,6.0,8.0", "全部：六个版本各有一行标题：" + heads.map((r) => r.kind === "group" && r.ver).join(","));
  const head = (ov: ReturnType<typeof buildOverview>, ver: string) => { const r = ov.rows.find((x) => x.kind === "group" && x.ver === ver); return r && r.kind === "group" ? r : undefined; };
  // 预设：有进行中任务的 1.82 展开（它也是最前面一个没做完的）；3.0、4.0 已开放但不是手上在做的，收起；未开放的收起
  ok(head(all, "1.82")!.open && !head(all, "3.0")!.open && !head(all, "4.0")!.open, "预设：手上在做的版本展开，其余已开放的收起");
  ok(["5.0", "6.0", "8.0"].every((v) => { const h = head(all, v)!; return h.locked && !h.open && h.total === 1; }), "未开放的版本标记为未开放、预设收起");
  ok(all.rows.map((r) => r.kind[0]).join("") === "gtttggggg", "全部（预设）：只有展开的版本列任务：" + all.rows.map((r) => r.kind[0]).join(""));
  const g = all.rows[0];
  ok(g.kind === "group" && g.done === 1 && g.total === 3 && g.count === 3, "版本标题带「完成 / 全部」");
  // 点开 / 收起：玩家点过的照玩家的
  const opened = buildOverview(cat, "all", new Map([["3.0", false], ["5.0", false], ["1.82", true]]));
  ok(opened.rows.map((r) => r.kind[0]).join("") === "ggttggtgg", "点过之后：1.82 收起，3.0 与 5.0 展开：" + opened.rows.map((r) => r.kind[0]).join(""));
  ok(opened.rows.some((r) => r.kind === "task" && r.status === "locked"), "未开放的版本点开看得到里面的任务（状态未开放）");
  const everything = buildOverview(cat, "all", new Map(["1.82", "3.0", "4.0", "5.0", "6.0", "8.0"].map((v) => [v, false])));
  ok(everything.rows.filter((r) => r.kind === "task").length === cat.length, "全部展开：每个任务都列出");
  // 筛选
  const todo = buildOverview(cat, "todo", new Map(["1.82", "3.0", "4.0", "5.0", "6.0", "8.0"].map((v) => [v, false])));
  ok(todo.rows.filter((r) => r.kind === "task" && r.status !== "locked").length === 4, "未完成筛选：可做 + 差前置");
  ok(todo.rows.filter((r) => r.kind === "group").length === 6 && todo.rows.filter((r) => r.kind === "task" && r.status === "locked").length === 3, "未完成筛选：未开放的版本也列出（它们也还没做）");
  ok(head(buildOverview(cat, "todo"), "1.82")!.count === 1, "未完成筛选：标题上的项数是筛选后的");
  const going = buildOverview(cat, "going");
  ok(going.rows.length === 2 && going.rows[0].kind === "group", "进行中筛选：没有任务的版本不出现");
  const done = buildOverview(cat, "done", new Map([["1.82", false]]));
  ok(done.rows.filter((r) => r.kind === "task").length === 1 && done.rows.filter((r) => r.kind === "group").length === 1, "已完成筛选");
  // 晋级前：3.0、4.0 各自列出标题，写未开放
  const early: QuestEntry[] = [q(1, "1.82", "甲", "[已做]"), q(32, "3.0", "金飞", "[锁·需3.0]"), q(40, "4.0", "火", "[锁·需4.0]")];
  const e = buildOverview(early, "all");
  ok(e.rows.length === 3 && e.rows.every((r) => r.kind === "group") && head(e, "3.0")!.locked && head(e, "4.0")!.locked && !head(e, "1.82")!.locked, "没晋级：3.0、4.0 各有一行「未开放」，看得到");
  ok(!head(e, "1.82")!.open, "整个版本都做完了：预设收起");
  const et = buildOverview(early, "todo");
  ok(et.rows.length === 2 && head(et, "3.0") !== undefined && head(et, "4.0") !== undefined, "没晋级时的未完成筛选：仍看得到 3.0、4.0");
}
// 折行
{
  const m = (t: string) => [...t].length * 14;
  const lines = wrapText("甲".repeat(40), 14 * 10, 2, m);
  ok(lines.length === 2 && lines[1].endsWith("…"), "折行：超过最多行数用「…」收尾");
  ok(wrapText("短", 100, 2, m).length === 1, "折行：短的一行");
}

// 骑宠资质：解析服务端文字
{
  const info = parseRide("foot|取得：大厅\nrow|出生自带|格鲁西斯|ok|红虎|ride\nrow|2.5|左迪洛斯|need|交1转Lv140本体|have\nrow|8.0|罗多克雷|locked|8.0 纪元开放|\nrow|x|坏的|oops|a|\nrow|短");
  ok(info.foot === "取得：大厅" && info.rows.length === 3, "资质表：脚注与三行（坏状态、栏位不全的略过）");
  ok(info.rows[0].held === "ride" && info.rows[1].held === "have" && info.rows[0].held === "ride", "资质表：持有 / 骑乘中");
  const c = rideCounts(info);
  ok(c.ok === 1 && c.need === 1 && c.locked === 1, "资质表：每种状态的数量");
  const lay = rideLayout(info);
  ok(lay.rows.length === 2 && lay.lockedCount === 1 && lay.lockedVers[0] === "8.0", "资质表：未开放折成一行，只列可骑与未取得");
  ok(parseRide("row|出生自带|贝鲁卡|mismatch|绿虎|").rows.length === 0, "资质表：旧的形象不符行略过");
  ok(parseRide("").rows.length === 0, "资质表：空文字不出错");
}

// 宠物图鉴：解析服务端文字、按系别分组、筛选、折叠未开放
{
  const info = parseDex([
    "head|3|6|2|5|2|3.0-4.0", "lock|40|5.0",
    "row|193|格鲁西斯|1|格鲁西斯|0,0,100,0|2.5|w|野外：吉鲁岛西南",
    "row|194|贝鲁卡|0||0,100,0,0|2.5|w|野外：加鲁卡南岛、吉鲁岛",
    "row|91|利则诺顿|1|小绿|0,0,0,100|2.5|w|野外：琉璃洞窟",
    "row|353|帖拉所伊朵|0||50,0,50,0|3.0-4.0|x|兑换：高级点券商城",
    "row|9999|怪宠|1|怪宠|0,0,0,0|3.0-4.0|o|",
    "row|坏", "row|1|2|3",
  ].join("\n"));
  ok(info.n === 3 && info.total === 6 && info.pct === 2 && info.need === 5 && info.nextPct === 2 && info.ver === "3.0-4.0", "图鉴：head（已收录、共、加成、下一档、纪元）");
  ok(info.lockCount === 40 && info.lockVer === "5.0" && info.rows.length === 5, "图鉴：没开放的数量与五行（坏行略过）");
  ok(info.rows[2].gotName === "小绿" && info.rows[0].attr[2] === 100 && info.rows[3].got === false, "图鉴：收录时的名字、属性、未收录");
  const all = buildDexLines(info, "all");
  const labels = all.filter((l) => l.kind === "group").map((l) => (l as { label: string }).label);
  ok(labels.includes("老虎系") && labels.includes("人龙系") && labels.includes("暴龙系") && labels.includes("其他"), "图鉴：按系别分组 " + labels.join("、"));
  const tiger = all.find((l) => l.kind === "group" && l.label === "老虎系");
  ok(!!tiger && tiger.kind === "group" && tiger.got === 1 && tiger.total === 2, "图鉴：组名旁已收录 1 / 2");
  const last = all[all.length - 1];
  ok(last.kind === "fold" && last.ver === "5.0" && last.count === 40, "图鉴：没开放的整组折成一行");
  const got = buildDexLines(info, "got");
  ok(got.filter((l) => l.kind === "pet").length === 3 && !got.some((l) => l.kind === "fold"), "图鉴：已收录筛选（不显示折叠行）");
  const miss = buildDexLines(info, "miss");
  ok(miss.filter((l) => l.kind === "pet").length === 2 && !miss.some((l) => l.kind === "group" && l.label === "人龙系"), "图鉴：未收录筛选，全收录的组不出现");
  ok(parseDex("").rows.length === 0, "图鉴：空文字不出错");
  ok(!labels.includes("虎系"), "图鉴：系别用正式名「老虎系」，不再有「虎系」");
}

// 任务追踪整个取消了：窗口不再有追踪 / 钉选 / 右上角显示，旧版存的追踪资料读到也不出错（只清掉）
{
  const store = new Map<string, string>([["sa.quest.track.甲", "[1,2,xx"], ["sa.quest.pin.甲", "7|某任务"], ["sa.quest.pin.乙", "x"]]);
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => { store.set(k, v); }, removeItem: (k: string) => { store.delete(k); } },
  });
  const { QuestWindow } = await import("../src/quests.ts");
  const logs: string[] = [];
  const qw = new QuestWindow({ ui: {} as never, chat: (t) => logs.push(t), se: () => {}, refresh: () => {} });
  qw.load("甲");
  ok(!store.has("sa.quest.track.甲") && !store.has("sa.quest.pin.甲") && store.has("sa.quest.pin.乙"), "追踪：进游戏清掉这个角色旧的追踪资料（坏资料也不出错）");
  for (const api of ["hud", "tracking", "togglePin", "isPinned", "pinnedQuest"]) ok(!(api in qw), `追踪：QuestWindow 没有 ${api}`);
  // 接到任务、完成任务的聊天提示保留
  qw.set([], [], []);
  qw.set([{ id: 1, name: "[2.5] 某任务", state: "进行中", hint: "找甲", repeat: false } as never], [], []);
  qw.set([{ id: 1, name: "[2.5] 某任务", state: "已完成", hint: "", repeat: false } as never], [], []);
  ok(logs.some((l) => l.startsWith("接到任务：")) && logs.some((l) => l.startsWith("任务完成：")), "追踪：接到任务、完成任务的聊天提示还在 " + logs.join(" / "));
  const src = (f: string) => readFileSync(new URL(`../src/${f}`, import.meta.url), "utf8").split("\n").filter((l) => !l.trim().startsWith("//") && !l.trim().startsWith("*")).join("\n");
  for (const [f, banned] of [["main.ts", [".hud("]], ["menus.ts", ["isPinned", "togglePin"]], ["questlist.ts", ["isPinned", "togglePin", "【追踪】", "取消追踪"]], ["quests.ts", ["togglePin", "setItem"]]] as const) {
    for (const b of banned) ok(!src(f).includes(b), `追踪：${f} 里不该还有「${b}」`);
  }
}

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
