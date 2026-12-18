// 复制建队工作台（clonewnd.ts）：选择格的内容（默认 / 随机 + 服务端送来的清单）、加点与属性的键和服务端对得上、长字截短、面板文字没有 5.0 以后的东西。
// 运行：node client/test/clonewnd.test.ts
import { readFileSync } from "node:fs";
import { ELEM_OPTS, PICK_TITLE, ROLES, STAT_OPTS, clipText, elemLabel, pickEntries, roleLabel, statLabel } from "../src/clonewnd.ts";
import type { CloneSlot, S2CCloneRoster } from "../src/proto.gen.ts";

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

const slot = (over: Partial<CloneSlot> = {}): CloneSlot => ({
  slot: 1, name: "队友", level: 140, role: "dps", stat: "", elem: "", weapon: 0, armor: 0, deco1: 0, deco2: 0,
  weaponName: "", armorName: "", deco1Name: "", deco2Name: "", pet: "", petName: "随机", spare: "", spareName: "随机", ride: "", rideName: "默认",
  vital: 0, str: 0, tgh: 0, dex: 0, atk: 0, def: 0, quick: 0, hp: 0, maxHp: 0, mp: 0, maxMp: 0, earth: 0, water: 0, fire: 0, wind: 0, ...over,
});
const roster = (over: Partial<S2CCloneRoster> = {}): S2CCloneRoster => ({
  t: "CloneRoster", mode: "boss", focus: true, mirror: false, plain: false, slots: [slot()],
  weapons: [{ id: 5072, name: "合成爪 10", info: "攻+29 石化精灵 Lv5", where: "穿着" }, { id: 191, name: "贝洛萨Lv5棍棒", info: "攻 +39 毒雾的精灵 Lv5", where: "寄放" }],
  armors: [], decos: [{ id: 2159, name: "青藤护身符", info: "魅+8 复活守护精灵 Lv1", where: "道具栏" }],
  pets: [{ ref: "b:0", name: "红人龙", level: 35, trans: 0, where: "宠物栏", info: "体1 腕2 耐3 敏4" }, { ref: "p:0", name: "老虎", level: 100, trans: 1, where: "寄放", info: "1转 体1 腕2 耐3 敏4" }],
  rides: [{ ref: "p:0", name: "老虎", level: 100, trans: 1, where: "寄放", info: "1转 体1 腕2 耐3 敏4" }],
  profiles: [{ slot: 1, saved: true, mode: "boss", count: 4, summary: "头目 4名 · 攻/攻/控/奶" }, { slot: 2, saved: false, mode: "", count: 0, summary: "" }],
  ...over,
});

// 武器格：第一项是「默认」，后面只有服务端送来的（玩家自己有的）
{
  const e = pickEntries(roster(), slot(), "weapon");
  ok(e.length === 3 && e[0].value === "auto" && e[0].label === "默认", "武器：第一项默认，后面是服务端清单（2 件）");
  ok(e[1].value === "5072" && e[1].tag === "穿着" && e[2].tag === "寄放", "每项带来源（穿着 / 寄放）");
  ok(e[0].on && !e[1].on, "没指定时选着的是默认");
  const e2 = pickEntries(roster(), slot({ weapon: 191 }), "weapon");
  ok(!e2[0].on && e2[2].on && !e2[1].on, "指定了 191 就高亮它");
  ok(e.every((x) => x.value === "auto" || x.info.length > 0), "每件装备都有一句效果说明（悬停时显示）");
}
// 铠甲格：玩家没有铠甲时只剩默认
{
  const e = pickEntries(roster(), slot(), "armor");
  ok(e.length === 1 && e[0].label === "默认", "没有铠甲：只剩默认");
}
// 两个饰品格各看各的指定
{
  const r = roster(), s = slot({ deco1: 2159 });
  ok(pickEntries(r, s, "deco1")[1].on && !pickEntries(r, s, "deco2")[1].on, "饰品1 选了 2159，饰品2 没选");
}
// 宠物：第一项随机；ref 对得上才高亮
{
  const e = pickEntries(roster(), slot({ pet: "p:0" }), "pet");
  ok(e[0].label === "随机" && !e[0].on && e[2].on && e[2].value === "p:0", "宠物：指定寄放的 p:0 时高亮它");
  ok(e[1].label === "红人龙 Lv.35" && e[1].tag === "宠物栏" && e[2].tag === "寄放", "宠物标明在宠物栏还是寄放");
  const sp = pickEntries(roster(), slot({ spare: "b:0" }), "spare");
  ok(sp[1].on && !sp[2].on, "备用宠看 spare，不看 pet");
}
// 一件都没有
{
  const e = pickEntries(roster({ weapons: [], pets: [] }), slot(), "pet");
  ok(e.length === 1 && e[0].value === "auto", "没有宠物：只剩随机");
}
// 坐骑与统一坐骑：读取 r.rides，统一时高亮对应坐骑，混用时不高亮单项
{
  const r = roster({ slots: [slot({ slot: 1, ride: "p:0" }), slot({ slot: 2, ride: "p:0" })] });
  const rd = pickEntries(r, r.slots[0], "ride");
  ok(rd.length === 2 && rd[0].label === "默认" && !rd[0].on && rd[1].on && rd[1].value === "p:0", "单人坐骑：列出可选坐骑并高亮当前 p:0");
  const ra = pickEntries(r, r.slots[0], "ride_all");
  ok(ra.length === 2 && ra[0].label === "全部默认" && !ra[0].on && ra[1].on, "统一坐骑：全员同骑 p:0 时高亮 p:0");
  const mixed = roster({ slots: [slot({ slot: 1, ride: "p:0" }), slot({ slot: 2, ride: "" })] });
  const rm = pickEntries(mixed, mixed.slots[0], "ride_all");
  ok(!rm[0].on && !rm[1].on, "统一坐骑：队友坐骑不一致时不误高亮");
}

// 键和服务端对得上（server/internal/world/clonecustom.go）
{
  const go = readFileSync(new URL("../../server/internal/world/clonecustom.go", import.meta.url), "utf8");
  const keys = (name: string) => {
    const m = new RegExp(`var ${name} = map\\[string\\]\\[4\\]int\\{([\\s\\S]*?)\\n\\}`).exec(go);
    return m ? [...m[1].matchAll(/"(\w+)":/g)].map((x) => x[1]).sort() : [];
  };
  const sk = keys("cloneStatProfiles"), ek = keys("cloneElemProfiles");
  ok(sk.length === 7 && JSON.stringify(sk) === JSON.stringify(STAT_OPTS.filter((o) => o.key !== "auto").map((o) => o.key).sort()), "加点方案：默认 + 7 种，键和服务端一致");
  ok(ek.length === 8 && JSON.stringify(ek) === JSON.stringify(ELEM_OPTS.filter((o) => o.key !== "auto").map((o) => o.key).sort()), "四属性：跟本体 + 8 种，键和服务端一致");
}
ok(STAT_OPTS.length === 8 && ELEM_OPTS.length === 9, "加点 8 档、四属性 9 档");

// 标签
ok(roleLabel("healer") === "奶妈" && roleLabel("control") === "控场" && roleLabel("x") === "输出", "定位名");
ok(statLabel("") === "默认" && statLabel("pwr_atk") === "重攻暴力" && elemLabel("") === "跟本体" && elemLabel("w5f5") === "水5火5", "加点、属性名；空串就是默认");

// 长字截短
{
  const w = (s: string) => [...s].length * 14;
  ok(clipText("短", 100, w) === "短", "短字不动");
  const c = clipText("非常非常非常长的名字", 70, w);
  ok(c.endsWith("…") && w(c) <= 70, `长字截短（${c}）`);
}

// 界面少字、没有 5.0 以后的东西：所有写死的按钮文字都很短，不出现青龙、朱雀、玄武
{
  const labels = [...STAT_OPTS.map((o) => o.label), ...ELEM_OPTS.map((o) => o.label), ...ROLES.map((o) => o.label), ...Object.values(PICK_TITLE)];
  ok(labels.every((l) => [...l].length <= 6), "按钮文字都是短词（≤6 字）");
  const src = readFileSync(new URL("../src/clonewnd.ts", import.meta.url), "utf8");
  ok(!/青龙|朱雀|玄武|气瓶|经典 ?PK|手动/.test(src), "面板里没有青龙 / 朱雀 / 玄武、气瓶、PK 五人阵、手动开关");
  ok(src.includes("profile_save") && src.includes("profile_load") && src.includes("profile_del"), "面板包含建队方案保存/读取/清空");
  const btlSrc = readFileSync(new URL("../src/battle.ts", import.meta.url), "utf8");
  ok(!btlSrc.includes("btl-auto-tog") && btlSrc.includes("btl-squad-tog"), "战斗画面已移除左上角自动战斗标记，保留右下角开关");
}

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
