// ASSA 面板小工具测试（宠物系别与百科、按角色存设定、满级换宠预设、任务页按钮、已删功能不回来、宠物页、战斗方案）。运行：node client/test/assa.test.ts
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  BOT_DEFAULTS, PROFILE_DAILY_KEYS, pickBackupPet, isMarefiaPet, isMeat, meatUse, applyProfileDaily, pickProfileDaily, bagUseKind, botStoreKey, calcCardsHtml, dexAttrText, dexGrowText, fmtWan, isNoDrop, loadBotStore, loadDexFamilyMarks, orderFamilyGroups, parseBotOpts, parsePetDexRow, petFamilyOf, saveBotStore, saveDexFamilyMarks, scriptCtrlState,
} from "../src/assa.ts";
import { groupByFamily } from "../src/petfamily.ts";
import { petStillFrame, PET_STILL_DIR } from "../src/petsprite.ts";
import { aiProfileDaily, aiProfileDeletable, defaultAi, deleteAiProfile, loadAiProfiles, normalizeAi, saveAiProfile } from "../src/ai.ts";
import type { InvItem, PetInfo } from "../src/proto.gen.ts";

// 测试用的 localStorage（node 没开 --localstorage-file 时没有）
const store = new Map<string, string>();
Object.defineProperty(globalThis, "localStorage", {
  configurable: true,
  value: {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => { store.set(k, String(v)); },
    removeItem: (k: string) => { store.delete(k); },
  },
});

// 宠物系别：用原版相簿 / 17173 图鉴目录的正式叫法（「老虎系」不是「虎系」），ESC 宠物图鉴与 ASSA 宠物百科共用 petfamily.ts
{
  const fam = (n: string, wild = true) => petFamilyOf(n, wild).label;
  const expect: [string, string][] = [
    ["乌力", "乌力系"], ["布比", "布比/布伊系"], ["加美", "加美系"], ["乌宝宝", "乌宝宝/威威系"], ["贝洛恩", "贝洛恩系"], ["绿龟", "龟系"],
    ["阿哥亚", "阿哥亚系"], ["拉奇鲁哥", "拉奇鲁哥/呼拔拔系"], ["卡达鲁卡斯", "卡达鲁卡斯系"], ["利则诺顿", "人龙系"], ["克雷尔", "克雷尔系"],
    ["凯比", "凯比/卡比特系"], ["格尔顿", "格尔顿系"], ["修宝", "修宝系"], ["卡克尔", "卡克尔系"], ["贝鲁卡", "老虎系"], ["普鲁夏", "老虎系"],
    ["佩露夏", "老虎系"], ["多利诺布斯", "多利诺布斯系"], ["克邦凯斯", "克邦凯斯系"], ["奇卡洛斯", "蛙系"], ["邦奇", "邦奇系"],
    ["布洛多斯", "雷龙系"], ["嘎吱拉", "雷龙系"], ["玛恩摩", "玛恩摩系"], ["帖拉格恩", "飞龙系"], ["火鸡", "火鸡系"], ["奥卡洛斯", "暴龙系"],
    ["帖拉所伊朵", "暴龙系"], ["摩娜西普", "霍恩系"], ["史多拉奇顿", "史多拉奇顿系"], ["邦洛洛克斯", "邦洛洛克斯系"], ["葛雷基欧", "马年年兽"],
    ["凯恩", "杂项"], ["卡恩格登", "卡恩格登系"], ["2D利则诺顿", "人龙系"],
  ];
  for (const [n, label] of expect) assert.equal(fam(n), label, `${n} 的系别`);
  assert.equal(fam("贝鲁卡(绿虎)"), "老虎系", "带括号的旧写法也认得正式名");
  assert.equal(fam("巴朵兰恩/左迪洛斯", false), "暴龙系");
  assert.equal(fam("四圣兽", false), "兑换限定");
  assert.equal(fam("没这只", true), "其他");
  // 同一套系别：groupByFamily 按相簿先后排、组内保持顺序；ESC 与 ASSA 都走它
  const g = groupByFamily([
    { name: "贝鲁卡", src: "w" }, { name: "利则诺顿", src: "w" }, { name: "佩露夏", src: "x" }, { name: "没这只", src: "o" }, { name: "四圣兽", src: "x" },
  ]);
  assert.deepEqual(g.map((x) => x.label), ["人龙系", "老虎系", "其他", "兑换限定"]);
  assert.deepEqual(g[1].rows.map((r) => r.name), ["贝鲁卡", "佩露夏"]);
}

// 宠物百科：服务端行的解析、属性与成长范围的写法（用户给的格式「贝鲁卡 [2.5] 地7水3 4.1/4.8/4.5」：最低/最高/平均）
{
  const r = parsePetDexRow("191|贝鲁卡|2.5|60,40,0,0|424|457|490|1|0|w|101234")!;
  assert.deepEqual([r.temp, r.name, r.ver, r.lo, r.avg, r.hi, r.got, r.locked, r.src, r.sprite], [191, "贝鲁卡", "2.5", 424, 457, 490, true, false, "w", 101234]);
  assert.equal(r.where, "", "旧格式没有去哪抓");
  assert.equal(r.warp, false, "旧格式不能送");
  const rw = parsePetDexRow("21|加美|2.5|0,0,0,100|424|457|490|0|0|w|101234|1 级：拉多拉的回廊 (175,75)|1")!;
  assert.equal(rw.where, "1 级：拉多拉的回廊 (175,75)");
  assert.equal(rw.warp, true);
  assert.equal(parsePetDexRow("2|乌力乌力|2.5|100,0,0,0|1|2|3|0|0|w|1|1 级：8.0 任务行商免费领。|0")!.warp, false);
  assert.equal(parsePetDexRow("191|贝鲁卡|2.5|60,40,0,0|424|457|490|1|0|w")!.sprite, 0, "旧格式没有贴图栏：0 = 没有");
  assert.equal(dexAttrText(r.attr), "地6水4");
  assert.equal(dexAttrText([0, 0, 0, 0]), "无");
  assert.equal(dexAttrText([0, 0, 50, 50]), "火5风5");
  assert.equal(dexGrowText(r), "4.2/4.9/4.6", "最低/最高/平均，一位小数");
  assert.equal(dexGrowText(r, 2), "4.24/4.90/4.57");
  assert.equal(parsePetDexRow("坏行"), null);
  assert.equal(parsePetDexRow("1|2|3"), null);
  assert.equal(parsePetDexRow("5|某|3.0-4.0|0,0,0,0|1|2|3|0|1|x")!.locked, true);
}

// 平时页「满级换宠」：1~5 号的满级等级预设 140；已有玩家存下来的设定不覆盖
{
  assert.deepEqual(BOT_DEFAULTS.rotateSlotLvs, [140, 140, 140, 140, 140]);
  assert.equal(BOT_DEFAULTS.rotateTargetLv, 140);
  assert.deepEqual(parseBotOpts(null).rotateSlotLvs, [140, 140, 140, 140, 140]);
  assert.deepEqual(parseBotOpts({ rotateSlotLvs: [80, 80, 80, 80, 80], rotateTargetLv: 80 }).rotateSlotLvs, [80, 80, 80, 80, 80], "旧存档存的 80 不被新预设覆盖");
  assert.deepEqual(parseBotOpts({ rotateSlotLvs: [100, 0, 120, 140, 90], rotateTargetLv: 90 }).rotateSlotLvs, [100, 0, 120, 140, 90]);
  assert.deepEqual(parseBotOpts({ rotateTargetLv: 90 }).rotateSlotLvs, [90, 90, 90, 90, 90], "只有旧的单一目标：五格都用它");
}

// 删掉的东西不能回来：任务页的脚本内容区、说明、取坐标 / 导入 / 展开 / 导出；战斗页的本图遇敌与「传去抓」；百科的俗称、地点、传送；地图页的说明
{
  const code = readFileSync(new URL("../src/assa.ts", import.meta.url), "utf8").split("\n").filter((l) => !l.trim().startsWith("//") && !l.trim().startsWith("*")).join("\n");
  const banned = [
    "assa-script-ta", "支持范围续跑", "取当前坐标", "导入.asc", "展开片段", "导出.asc", "downloadTextFile", "expandSnippets",
    "本图遇敌", "enc-catch", "enc-refresh", "/mapinfo", "传去抓", "传送查看", "传送去抓", "CLASSIC_POKEDEX_RADAR", "/pokedex_sync",
    "滑鼠移到地图上看坐标", "Ctrl+M 打开这一页", "还没去过", "m.seen",
    "满级自动换宠练级", "满级缓冲",
  ];
  for (const b of banned) assert.ok(!code.includes(b), `assa.ts 里不该还有「${b}」`);
  // 全面板不该有宠物俗称（用宠物正式名）
  const nick = ["蓝虎", "绿虎", "红虎", "黄虎", "金虎", "白虎", "红暴", "蓝暴", "绿暴", "金暴", "机暴", "绿人龙", "蓝人龙", "红人龙", "红雷", "蓝雷", "金雷", "地雷龙", "石龟", "海骑"];
  for (const f of ["assa.ts", "petfamily.ts", "dexwindow.ts"]) {
    const c = readFileSync(new URL(`../src/${f}`, import.meta.url), "utf8").split("\n").filter((l) => !l.trim().startsWith("//") && !l.trim().startsWith("*")).join("\n");
    for (const n of nick) assert.ok(!c.includes(n), `${f} 里不该有宠物俗称「${n}」`);
  }
}
// C2：平时页设定按角色存。旧的全帐号共用设定（sa.assa.bot）第一次读时迁移给当前角色，迁完删掉，别的角色从预设开始
{
  store.clear();
  store.set("sa.assa.bot", JSON.stringify({ autoStat: true, statTarget: [97, 139, 55, 146], postHeal: false }));
  const a = parseBotOpts(loadBotStore("甲"));
  assert.equal(a.autoStat, true, "旧设定迁移给第一个读的角色");
  assert.deepEqual(a.statTarget, [97, 139, 55, 146]);
  assert.equal(a.postHeal, false);
  assert.ok(store.has(botStoreKey("甲")) && !store.has("sa.assa.bot"), "迁完旧的共用设定要删掉");
  const b = parseBotOpts(loadBotStore("乙"));
  assert.equal(b.autoStat, false, "另一个角色不继承别人的自动加点");
  assert.deepEqual(b.statTarget, [0, 0, 0, 0], "另一个角色的加点目标是预设");
  assert.deepEqual(b, parseBotOpts(null), "没存过 = 全部预设（换角色时整份换掉，不留上一个角色的值）");
  saveBotStore("乙", { ...b, autoStat: true, statTarget: [1, 2, 3, 4] });
  assert.deepEqual(parseBotOpts(loadBotStore("乙")).statTarget, [1, 2, 3, 4]);
  assert.deepEqual(parseBotOpts(loadBotStore("甲")).statTarget, [97, 139, 55, 146], "存乙不影响甲");
  saveBotStore("", { autoStat: true });
  assert.ok(!store.has(botStoreKey("")), "还没进游戏（没有角色名）不存");
  assert.equal(parseBotOpts(loadBotStore("")).autoStat, false);
  // 预设与解析：每个预设栏位都读得回来；旧版慢速快战预设换新；只有 quickDelayMs 的旧存档当攻击延迟
  assert.deepEqual(Object.keys(parseBotOpts({})).sort(), Object.keys(BOT_DEFAULTS).sort());
  assert.equal(parseBotOpts({ quickFirstMs: 350, quickAttackMs: 450, quickMinMs: 800, quickEncountMs: 600 }).quickAttackMs, 260);
  assert.equal(parseBotOpts({ quickDelayMs: 400 }).quickAttackMs, 400);
  assert.equal(parseBotOpts({ statRatio: [1, 2] }).statRatio.length, 4, "格式不对的阵列用预设");
  const p1 = parseBotOpts({}), p2 = parseBotOpts({});
  p1.statTarget[0] = 99;
  assert.equal(p2.statTarget[0], 0, "每次解析都给新的阵列（不共用预设那一份）");
  assert.equal(BOT_DEFAULTS.statTarget[0], 0);
}

// 任务页按钮：停在 pause / waituser 时主钮「续跑」、副钮「停止」；跑着时「停止」+「暂停」；没跑只有「运行」
{
  assert.deepEqual(scriptCtrlState(false, false), { main: "run", second: null });
  assert.deepEqual(scriptCtrlState(true, false), { main: "stop", second: "pause" });
  assert.deepEqual(scriptCtrlState(true, true), { main: "resume", second: "stop" }, "暂停中也能直接停止");
}

// 宠物页：同样的宠物资料画出一样的 HTML（0.5 秒刷新时不重画，按钮按得到）；按钮带 data-act / data-slot 给外框委派
{
  const pet = (slot: number, state: string, extra: Partial<PetInfo> = {}) => ({
    slot, name: `宠${slot}`, freeName: "", state, level: 50, maxHp: 300, atk: 100, def: 80, agi: 90, loyalty: 100, rideable: false,
    ext: { rank: 0, grow: [], real: [250, 200, 220, 400], getLevel: 1, alloc: [], std: [], rate: 470, grade: 3 }, ...extra,
  } as unknown as PetInfo);
  const list = [pet(0, "battle"), pet(1, "rest", { rideable: true })];
  const h1 = calcCardsHtml(list), h2 = calcCardsHtml(list.map((p) => ({ ...p })));
  assert.equal(h1, h2, "资料没变 HTML 就一样（不重画）");
  assert.ok(h1.includes(`data-act="state" data-slot="0"`) && h1.includes(`data-act="ride" data-slot="1"`) && h1.includes(`data-act="recycle" data-slot="1"`));
  assert.ok(!h1.includes(`data-act="recycle" data-slot="0"`), "出战中的不能分解 / 放生");
  assert.ok(!calcCardsHtml([pet(2, "rest", { level: 125 })]).includes("分解") && !calcCardsHtml([pet(2, "rest", { level: 125 })]).includes(`data-act="recycle"`), "Lv120+ 不放分解钮（回收去 NPC）");
  // 旧存档的「分解/放生」= 自动分解：读进来当关闭，不转成自动放生；「直接放生」照旧
  assert.equal(parseBotOpts({ autoFilterPet: true, petFilterMode: "recycle" }).autoFilterPet, false);
  assert.equal(parseBotOpts({ autoFilterPet: true, petFilterMode: "drop" }).autoFilterPet, true);
  assert.equal(parseBotOpts({ autoFilterPet: true }).autoFilterPet, true, "新存档没有 petFilterMode，照存的开关");
  assert.notEqual(calcCardsHtml([pet(0, "rest"), list[1]]), h1, "状态变了要重画");
  assert.ok(calcCardsHtml([]).includes("没有携带宠物"));
  // 玛蕾菲雅的四项成长率直接写数字（喂灵石项链时她只说「大幅提高」，看不到吃到了多少）；别的宠物不写
  const mm = { ...pet(3, "rest"), name: "玛蕾菲雅", ext: { ...(pet(3, "rest").ext ?? {}), alloc: [25, 50, 22, 41] } } as ReturnType<typeof pet>;
  const mmHtml = calcCardsHtml([mm]).replace(/<[^>]+>/g, "");
  assert.ok(mmHtml.includes("成长率：体25 腕50 耐22 敏41") && mmHtml.includes("合计 138／200"), "玛蕾菲雅：算档卡写出体腕耐敏四项成长率与合计：" + mmHtml);
  assert.ok(calcCardsHtml([mm]).includes(`<b>50</b>`), "到 50 的那一项用粗体，不另外上色（颜色在下面一起查）");
  {
    // 宠物页的颜色（用户 2026-11-29）：字一律白色，只有成长率数字和评级跟着评级的颜色；评级前面不写「个体：」
    const gp = pet(4, "rest", { ext: { rank: 0, grow: [], real: [300, 200, 100, 400], getLevel: 1, alloc: [], std: [], rate: 612, grade: 6 } } as unknown as Partial<PetInfo>);
    const html = calcCardsHtml([gp]);
    const colors = [...html.matchAll(/color:(#[0-9a-fA-F]{3,6})/g)].map((m) => m[1].toLowerCase());
    const gradeColor = /<span class="assa-sc-grade" style="color:(#[0-9a-fA-F]{3,6});border-color:\1">超极品<\/span>/.exec(html)![1].toLowerCase();
    assert.equal(gradeColor, "#c77dff", "超极品是紫色");
    assert.ok(colors.every((c) => c === "#fff" || c === gradeColor), `宠物页只有白色和评级的颜色：${[...new Set(colors)].join(" ")}`);
    assert.ok(new RegExp(`成长率 <b style="color:${gradeColor}">6.12</b>`, "i").test(html), "成长率数字用评级的颜色");
    assert.ok(!html.includes("个体") && !html.includes("物种") && !html.includes("总成长") && !html.includes("档"), "评级前面不写「个体」，不露档次");
    // 1 级没有成长率与评级：写「—」，不上色
    const lv1 = calcCardsHtml([pet(5, "rest", { level: 1, ext: { rank: 0, grow: [], real: [], getLevel: 1, alloc: [], std: [], rate: 0, grade: 0 } } as unknown as Partial<PetInfo>)]);
    assert.ok(lv1.includes(`成长率 <b style="color:#fff">—</b>`) && />—<\/span>/.test(lv1), "1 级：成长率与评级都是「—」");
    assert.ok(!lv1.includes("标成长改名"), "没有成长率不给改名钮");
    // 玛蕾菲雅不评级：没有评级框，四项数值照写
    assert.ok(!mmHtml.includes("超极品") && !calcCardsHtml([mm]).includes("assa-sc-grade"), "玛蕾菲雅不评级");
  }
  assert.ok(!calcCardsHtml([pet(0, "rest")]).includes("成长率："), "别的宠物不显示这一行");
}

// 战斗方案：内置方案删不掉（以前按两下确认后什么也没发生），删钮要反灰；自订的能删，删掉同名自订就回到内置的
{
  store.clear();
  assert.equal(aiProfileDeletable("日常效率练级"), false);
  assert.equal(deleteAiProfile("日常效率练级"), false);
  assert.ok("日常效率练级" in loadAiProfiles());
  saveAiProfile("我的方案", defaultAi());
  assert.equal(aiProfileDeletable("我的方案"), true);
  assert.equal(deleteAiProfile("我的方案"), true);
  assert.ok(!("我的方案" in loadAiProfiles()));
  saveAiProfile("日常效率练级", { ...defaultAi(), healAt: 70 });
  assert.equal(loadAiProfiles()["日常效率练级"].healAt, 70, "同名自订盖过内置");
  assert.equal(aiProfileDeletable("日常效率练级"), true);
  deleteAiProfile("日常效率练级");
  assert.equal(loadAiProfiles()["日常效率练级"].healAt, 35, "删掉自订回到内置");
}
// 内置方案「日常效率练级」（2026-12-01 并入 Gemini 的改动、用户同意：「智能判断」选项拿掉）：人物与宠物三段都是普通攻击、「每 N 回」关着；
// 战斗内补血全部 35%、补气 30%、战宠残血防御 10%、目标策略前排；平时页人物、战宠回血 100%
{
  store.clear();
  const d = loadAiProfiles()["日常效率练级"];
  assert.deepEqual([d.first.kind, d.interval.kind, d.then.kind], ["attack", "attack", "attack"]);
  assert.deepEqual([d.petFirst.kind, d.petInterval.kind, d.petThen.kind], ["attack", "attack", "attack"]);
  assert.ok(d.intervalEvery === 0 && d.petIntervalEvery === 0, "每 N 回合关着，人物与宠物一致");
  assert.deepEqual([d.healAt, d.petHealAt, d.allyHealAt, d.mpAt, d.petGuardAt, d.targetPolicy], [35, 35, 35, 30, 10, "front"]);
  assert.deepEqual(normalizeAi(JSON.parse(JSON.stringify(d))), d, "存进角色设定再读回来一模一样");
  assert.deepEqual(aiProfileDaily("日常效率练级"), { postHpPct: 100, postPetHpPct: 100 });
  assert.equal(aiProfileDaily("高难Boss/爬塔"), null, "没写平时设定的内置方案：加载时平时页不动");
}
// 平时页回血线：预设人物、战宠都是 100%；100 存得住（以前上限写 95，存了 100 再读会退回预设）；
// 旧预设 80 / 80 的旧存档换成新预设，特意调过的不动，新存档（带 postV）里的 80 也不动
{
  assert.deepEqual([BOT_DEFAULTS.postHpPct, BOT_DEFAULTS.postPetHpPct], [100, 100]);
  assert.deepEqual([parseBotOpts({}).postHpPct, parseBotOpts({}).postPetHpPct], [100, 100]);
  assert.equal(parseBotOpts({ postHpPct: 100, postPetHpPct: 60, postMpPct: 100 }).postMpPct, 100);
  const old = parseBotOpts({ postHpPct: 80, postPetHpPct: 80 });
  assert.deepEqual([old.postHpPct, old.postPetHpPct, old.postV], [100, 100, 2], "旧预设 80 / 80：换成 100 / 100");
  const tuned = parseBotOpts({ postHpPct: 60, postPetHpPct: 80 });
  assert.deepEqual([tuned.postHpPct, tuned.postPetHpPct], [60, 80], "调过的旧存档不动");
  const kept = parseBotOpts(JSON.parse(JSON.stringify({ ...parseBotOpts({}), postHpPct: 80, postPetHpPct: 80 })));
  assert.deepEqual([kept.postHpPct, kept.postPetHpPct], [80, 80], "新存档里自己选的 80 / 80 不会被换掉");
}
// 战斗方案连「平时」页补给与清包的设定一起存取：另存时带上，加载时套上；自动加点、满级换宠不进方案；旧版自订方案没带的不动平时页
{
  store.clear();
  const cur = { ...parseBotOpts({}), postHpPct: 70, postPetHpPct: 65, postMpPct: 50, postMagicHeal: true, autoPickup: true, lootDropWords: "石头", autoStat: true, rotateTargetLv: 99 };
  const daily = pickProfileDaily(cur as unknown as Record<string, unknown>);
  assert.deepEqual(Object.keys(daily).sort(), [...PROFILE_DAILY_KEYS].sort());
  assert.ok(!("autoStat" in daily) && !("rotateTargetLv" in daily) && !("statTarget" in daily), "自动加点、满级换宠不进方案");
  saveAiProfile("刷灵石", { ...defaultAi(), onlyFightNames: "灵兽" }, daily);
  assert.equal(loadAiProfiles()["刷灵石"].onlyFightNames, "灵兽", "战斗设定照旧读得回（含「只打」）");
  const got = aiProfileDaily("刷灵石")!;
  const applied = applyProfileDaily(parseBotOpts({}), got);
  assert.deepEqual([applied.postHpPct, applied.postPetHpPct, applied.postMpPct, applied.postMagicHeal, applied.autoPickup, applied.lootDropWords], [70, 65, 50, true, true, "石头"]);
  assert.equal(applied.autoStat, false, "加载方案不会打开自动加点");
  const builtin = applyProfileDaily({ ...parseBotOpts({}), postHpPct: 50, postPetHpPct: 50, postMpPct: 15, autoPickup: true }, aiProfileDaily("日常效率练级")!);
  assert.deepEqual([builtin.postHpPct, builtin.postPetHpPct, builtin.postMpPct, builtin.autoPickup], [100, 100, 15, true], "内置方案只改它写了的两项，其余不动");
  assert.equal(applyProfileDaily(parseBotOpts({}), { postHpPct: 999, autoStat: true, 乱写: 1 }).postHpPct, 100, "不合法的值退回预设，不认识的键不理");
  assert.equal(applyProfileDaily(parseBotOpts({}), { autoStat: true }).autoStat, false);
  saveAiProfile("旧方案", defaultAi());
  assert.equal(aiProfileDaily("旧方案"), null, "没带平时设定的自订方案：加载时平时页不动");
  saveAiProfile("日常效率练级", defaultAi());
  assert.equal(aiProfileDaily("日常效率练级"), null, "同名自订盖过内置：以自订那份为准");
}
// 宠物的游戏贴图（petsprite.ts，ASSA 宠物百科与 ESC 宠物图鉴共用）：站立动画的第一帧；资料缺的回 null（调用端画空白）
{
  const acts = [
    { dir: 0, type: 3, ticks: 5, frames: [[900, 1, 2, 0]] },
    { dir: PET_STILL_DIR, type: 3, ticks: 5, frames: [[1234567, -10, -20, 0], [1234568, 0, 0, 0]] },
    { dir: PET_STILL_DIR, type: 4, ticks: 5, frames: [[5555555, 0, 0, 0]] },
  ];
  const assets = { anim: (id: number) => (id === 100250 ? { id, actions: acts, pages: [] } : null), tile: (n: number) => (n === 8000 ? 42 : undefined) } as never;
  assert.deepEqual(petStillFrame(assets, 100250), [1234567, -10, -20], "站立动作的第一帧，不是走路、不是动画的后几帧");
  assert.equal(petStillFrame(assets, 100251), null, "没有这个形象：null");
  assert.equal(petStillFrame(assets, 0), null, "资料里没有贴图编号：null");
  assert.deepEqual(petStillFrame(assets, 8000), [42, 0, 0], "小于 100000 的是地图图号的静态图");
  assert.equal(PET_STILL_DIR, 1, "宠物贴图朝左下（约 7–8 点钟），不是右上");
}
// 状态卡石币：不足 1 万照写数字，1 万以上只写到万位
{
  assert.equal(fmtWan(0), "0");
  assert.equal(fmtWan(9999), "9999", "不足 1 万照原样");
  assert.equal(fmtWan(10000), "1万");
  assert.equal(fmtWan(99999), "9万", "去掉零头，不四舍五入");
  assert.equal(fmtWan(1884321), "188万");
  assert.equal(fmtWan(10000000), "1000万");
}
// 宠物百科系别标记：被标记的系整组排到最前，标记之间、未标记之间都保持原顺序；记在 localStorage，读坏了当没有；旧的单只收藏键不读
{
  const groups = ["暴龙系", "老虎系", "乌力系", "猛犸系", "兑换限定"].map((label) => ({ label }));
  const labels = (marks: string[]) => orderFamilyGroups(groups, new Set(marks)).map((g) => g.label);
  assert.deepEqual(labels(["兑换限定", "老虎系"]), ["老虎系", "兑换限定", "暴龙系", "乌力系", "猛犸系"], "标记的系排最前，彼此保持原来的相对顺序（不是点的先后）");
  assert.deepEqual(labels([]), ["暴龙系", "老虎系", "乌力系", "猛犸系", "兑换限定"], "没标记：顺序不变");
  assert.deepEqual(labels(["老虎系"]).slice(1), ["暴龙系", "乌力系", "猛犸系", "兑换限定"], "其余保持原顺序");
  assert.deepEqual(labels(["不存在的系"]), labels([]), "标记了已不存在的系：不影响");
  saveDexFamilyMarks(["乌力系", "暴龙系"]);
  assert.deepEqual(loadDexFamilyMarks(), ["乌力系", "暴龙系"], "存了能读回来");
  store.set("assa_dex_fam_mark", "{坏的");
  assert.deepEqual(loadDexFamilyMarks(), [], "读坏了当没有标记");
  store.set("assa_dex_fam_mark", JSON.stringify({ a: 1 }));
  assert.deepEqual(loadDexFamilyMarks(), [], "格式不对当没有标记");
  store.set("assa_dex_fam_mark", JSON.stringify([1, "", "老虎系", null]));
  assert.deepEqual(loadDexFamilyMarks(), ["老虎系"], "混进去的坏项丢掉");
  store.delete("assa_dex_fam_mark");
  assert.deepEqual(loadDexFamilyMarks(), [], "没存过当没有标记");
  store.set("assa_dex_fav", JSON.stringify([1, 2, 3]));
  assert.deepEqual(loadDexFamilyMarks(), [], "旧的按单只收藏的记录不读");
  store.delete("assa_dex_fav");
  const src = readFileSync(new URL("../src/assa.ts", import.meta.url), "utf8");
  assert.ok(!src.includes("data-fav") && !src.includes("★ 收藏"), "宠物行上没有星号、没有「★ 收藏」组");
}
// 状态卡宠物行：有转生次数栏，「战」「骑」按钮的亮暗不跟战斗状态走
{
  const src = readFileSync(new URL("../src/assa.ts", import.meta.url), "utf8");
  assert.ok(src.includes('title="转生次数">${p.trans}转'), "宠物行显示转生次数");
  assert.ok(!/canAct\s*&&/.test(src), "按钮是否 disabled 不再取决于 canAct（战斗中）");
}
// 道具栏：丢弃只看服务端的「不能丢」位（128）；任务道具位（64）里的野外素材、料理成品照样能丢
{
  const it = (o: Partial<InvItem>): InvItem => ({
    slot: 9, id: 1, name: "道具", image: 1, memo: "", level: 0, pile: 1, type: 16, field: 0, target: 0, usable: false, equip: -1,
    params: "", damage: "", magic: "", magicMemo: "", magicMp: 0, magicField: 0, magicTarget: 0, magicDead: false, magicFunc: "",
    magicOption: "", flags: 0, alch: "杂", merged: false, jigsaw: "", ...o,
  });
  assert.equal(isNoDrop(it({ flags: 0 })), false, "普通道具能丢");
  assert.equal(isNoDrop(it({ name: "天空的三连贝", flags: 64 })), false, "天空的三连贝（任务位 64、没有不能丢位）能丢");
  assert.equal(isNoDrop(it({ name: "逃走呼拔拔的骨", flags: 64 | 128 })), true, "真正的任务道具（64+128）不能丢");
  assert.equal(isNoDrop(it({ name: "经验之壶", flags: 64 | 128 })), true);
  assert.equal(isNoDrop(it({ flags: 2 | 4 })), false, "别的位不影响");
  assert.equal(isNoDrop(it({ flags: undefined as unknown as number })), false, "没有 flags 当能丢");
  // 使用：照道具窗口双击的规则
  assert.equal(bagUseKind(it({ usable: true, target: 0 })), "self", "智慧果这类：直接用");
  assert.equal(bagUseKind(it({ usable: true, target: 100 })), "self", "目标栏 100 以上（可对倒下的人）仍按 %100 算");
  assert.equal(bagUseKind(it({ usable: true, target: 1 })), "pick", "给宠物吃的：要选对象");
  assert.equal(bagUseKind(it({ usable: true, target: 101, field: 2 })), "pick");
  assert.equal(bagUseKind(it({ usable: false, target: 0 })), "none", "素材、装备、任务物（服务端说不能用）：灰掉");
  assert.equal(bagUseKind(it({ usable: true, field: 1 })), "none", "战斗专用的：地图上不能用");
  assert.equal(bagUseKind(it({ usable: true, target: 2 })), "none", "全体类的：地图上没反应");
  assert.equal(bagUseKind(it({ usable: true, target: 4 })), "none");
  assert.equal(bagUseKind(it({ usable: true, image: 25151 })), "none", "拼图要先开底版，不从这里用");
  const src = readFileSync(new URL("../src/assa.ts", import.meta.url), "utf8");
  assert.ok(src.includes('data-act="bag-use"') && src.includes('data-act="bag-drop"'), "道具栏有使用与丢弃两个钮");
  // 肉全部都丢（用户 2026-11-29 定「肉都丢」）：回气力的肉也算肉；不是肉的不算
  assert.ok(isMeat({ image: 24010, name: "大片的肉" }) && isMeat({ image: 12345, name: "气力肉" }) && isMeat({ image: 24040, name: "气力之源" }), "回血的肉、回气的肉都算肉");
  assert.ok(!isMeat({ image: 100, name: "涛之遇敌石" }) && !isMeat({ image: 25000, name: "苹果" }), "不是肉的不算");
  assert.ok(!src.includes('!it.memo.includes("气力")'), "不再把回气的肉留下");
  // 出战宠倒下后服务端把它的血写成 1：外挂要靠战斗收场时记下的「倒下」来认（以前只认血 0，换宠 / 停遇敌从来不成立）
  assert.ok(src.includes("private petIsDown(") && src.includes("const down = this.petIsDown(battlePet)") && !src.includes("if (battlePet.hp <= 0) {"), "出战宠倒下用 petIsDown 判断");
  assert.ok(readFileSync(new URL("../src/main.ts", import.meta.url), "utf8").includes("assaPanel.onBattleVisualFinish(resumeEo, petDown)"), "战斗收场时把出战宠倒下告诉外挂");
  // 「危险时停止遇敌」要有开关（以前一律会停、关不掉）：预设开着，存档读得回关掉的状态
  assert.ok(src.includes('"危险时停止遇敌"') && src.includes("this.safeStopEo = v"), "战设页有「危险时停止遇敌」的勾选框");
  assert.equal(BOT_DEFAULTS.safeStopEo, true);
  assert.equal(parseBotOpts({ safeStopEo: false }).safeStopEo, false, "关掉之后读得回来");
  assert.ok(src.includes('class="assa-mini-btn use"'), "使用钮是主按钮（黄色）");
}
{
  // 「肉全吃掉」（用户 2026-11-29）：能补血的吃掉补血、能补气的吃掉补气，战斗外吃不了的才销毁；销毁走 /trash（整叠、不落地：
  // 丢到地上一次只丢一个、身边八格满了就丢不出去，实测背包被肉塞满），自动清包也走 /trash
  const src = readFileSync(new URL("../src/assa.ts", import.meta.url), "utf8");
  const body = (name: string) => { const i = src.indexOf(`private ${name}(`); return src.slice(i, src.indexOf("\n  }\n", i)); };
  for (const fn of ["dropAllMeat", "runLootCleanup"]) {
    assert.ok(body(fn).includes("this.trashItem(it.slot)"), `${fn} 销毁用整叠销毁`);
    assert.ok(!body(fn).includes("host.dropItem"), `${fn} 不再丢到地上`);
  }
  assert.ok(body("trashItem").includes("/trash ${slot}"), "销毁走聊天指令 /trash <格位>");
  assert.ok(body("dropAllMeat").includes("this.host.useItem(it.slot, t.target)") && body("dropAllMeat").includes("this.host.useItem(it.slot, 0)"), "补血的肉喂给血最少的，补气的肉人物吃");
  assert.ok(src.includes('this.mkChk(nGrid, "肉全吃掉", aiDaily.meat') && !src.includes('"丢弃肉类"'), "平时页的开关改名");
  const meat = (memo: string, extra: object = {}) => ({ slot: 12, usable: true, field: 0, flags: 0, image: 24010, name: "肉", memo, ...extra }) as never;
  assert.equal(meatUse(meat("回复耐久力 200")), "hp");
  assert.equal(meatUse(meat("回复气力 30")), "mp");
  assert.equal(meatUse(meat("回复耐久力 100、气力 10")), "hp", "又补血又补气的当补血的吃");
  assert.equal(meatUse(meat("解除石化状态")), "none", "解除状态的战斗外吃不了");
  assert.equal(meatUse(meat("回复耐久力 200", { field: 1 })), "none", "只能战斗中用的");
  assert.equal(meatUse(meat("回复耐久力 200", { usable: false })), "none");
}
// 自动换宠不碰玛蕾菲雅（用户实跑：打灵石时她总被自动推上去出战）：「战宠阵亡换宠」挑备用宠跳过她；「满级自动换宠」任务脚本在跑时不动
{
  const p = (slot: number, name: string, state: string, hp: number, freeName = "") => ({ slot, name, freeName, state, hp });
  const all = [p(0, "布鲁顿", "battle", 1), p(1, "玛蕾菲雅", "rest", 500, "满石玛蕾菲雅"), p(2, "格鲁西斯", "ride", 900), p(3, "玛蕾菲雅", "rest", 300), p(4, "利则诺顿", "rest", 800)];
  assert.equal(pickBackupPet(all, all[0])?.name, "利则诺顿", "备用宠：跳过骑乘的、跳过玛蕾菲雅（含改过名的），挑到利则诺顿");
  assert.equal(pickBackupPet([all[0], all[1], all[3]], all[0]), undefined, "只剩玛蕾菲雅：宁可没有备用宠，也不推她上去");
  assert.ok(isMarefiaPet({ name: "玛蕾菲雅" }) && !isMarefiaPet({ name: "布鲁顿" }));
  const src = readFileSync(new URL("../src/assa.ts", import.meta.url), "utf8");
  const i = src.indexOf("private tryAutoRotatePet()");
  assert.ok(src.slice(i, i + 400).includes("if (this.scriptEngine.running) return;"), "满级自动换宠：任务脚本在跑时不动作");
  assert.ok(src.includes("const backup = pickBackupPet(allPets, battlePet);"), "战宠阵亡换宠用 pickBackupPet 挑备用宠");
}

{
  // 不能有暗开关（用户 2026-11-29）：任务脚本的 set 赶路逃跑 / 只打 / 敌人上限 / 宠物防御 / 人物防御 / 宠物残血防御 / 宠物血线停遇敌 / 抓一只
  // 改的都是面板上看得到的设定，脚本运行结束后改回开跑前的值；战斗时不再往面板设定上叠任何只在脚本里生效的东西
  const src = readFileSync(new URL("../src/assa.ts", import.meta.url), "utf8");
  const main = readFileSync(new URL("../src/main.ts", import.meta.url), "utf8");
  for (const hidden of ["scriptTravelEscape", "scriptPetGuard", "scriptHumanGuard", "scriptPetGuardAt", "scriptEnemyCap", "scriptPetHpStop", "scriptOnly", "scriptCatchOne"]) {
    assert.ok(!new RegExp(`\\b${hidden}\\b`).test(src), `外挂里不再有只在脚本里生效的 ${hidden}`);
  }
  for (const fn of ["travelEscape()", "petGuardScript()", "humanGuardScript()", "scriptOnlyNames()", "scriptEnemyCapN()", "scriptPetGuardAtPct()", "catchOne()"]) {
    assert.ok(!main.includes(`assaPanel.${fn}`), `战斗取设定时不再叠 ${fn}`);
  }
  assert.ok(/aiSettings: \(\) => loadAi\(selfStatus\?\.name \?\? ""\),/.test(main), "战斗用的就是面板上存的那份设定");
  // 脚本的每个开关都落到面板上的一项
  for (const [k, field] of [["赶路逃跑", 'touchAi("escapeAll"'], ["只打", 'touchAi("onlyFightNames"'], ["敌人上限", 'touchAi("escapeEnemyCount"'], ["宠物残血防御", 'touchAi("petGuardAt"'],
    ["抓一只", 'touchAi("captureOne"'], ["宠物防御", '"ai.petActs"'], ["人物防御", '"ai.humanActs"'], ["宠物血线停遇敌", '"bot.petStopEoPct"']] as const) {
    const i = src.indexOf(`k === "${k}"`);
    assert.ok(i > 0 && src.slice(i, i + 700).includes(field), `脚本的「${k}」改的是面板设定 ${field}`);
  }
  // 面板上原来没有的两项补上了
  assert.ok(src.includes("战宠血低于%停EO") && src.includes('"一场只抓一只"'), "平时页「战宠血低于…停遇敌」、战设页「一场只抓一只」");
  assert.equal(parseBotOpts({ petStopEoPct: 60 }).petStopEoPct, 60);
  assert.equal(BOT_DEFAULTS.petStopEoPct, 0, "默认不开");
  assert.equal(normalizeAi({ v: 2, captureOne: true }).captureOne, true, "一场只抓一只存得住");
  // 脚本运行结束（含手动停止）后还原：定时检查里有这一步
  assert.ok(src.includes("this.tickScriptTouched();") && src.includes("private restoreScriptTouched()"), "脚本结束后还原它改过的设定");
}
console.log("PASS assa.test.ts (宠物系别与百科、按角色存设定、满级换宠预设、任务页按钮、已删功能不回来、宠物页、战斗方案)");
