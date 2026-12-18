// 道具窗口（items.ts）双击道具：对象是自己的直接送（格位, 0）；要选对象的（Target%100 == 1：肉、补血药、项链、项圈……）
// 不再切左上角的「请选择对象」名单，改送（格位, -1）请服务端开「要对谁使用？」的清单（usepick.go）。运行：node client/test/items.test.ts
import { ItemWindow, TARGET_ASK_PICK } from "../src/items.ts";

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

const sent: [number, number][] = [];
const host: any = {
  ui: {}, level: () => 1, trans: () => 0, mp: () => 5,
  move() {}, use: (s: number, t: number) => { sent.push([s, t]); },
  drop() {}, magicUse() {}, dropGold() {}, petList: () => [], petSkill() {}, ridePet: () => -1, petItem() {},
  notice() {}, canvas: {},
};
const item = (slot: number, name: string, target: number, field = 0) => ({
  slot, id: slot, name, image: 1, memo: "", level: 0, pile: 1, type: 16, field, target, usable: true, equip: -1,
  params: "", damage: "", magic: "", magicMemo: "", magicMp: 0, magicField: 0, magicTarget: 0, magicDead: false, magicFunc: "",
  magicOption: "", flags: 0, alch: "", merged: false, jigsaw: "",
});

const w: any = new ItemWindow(host);
w.inv = { t: "Inventory", gold: 0, items: [item(9, "项链", 1), item(10, "大块肉", 1), item(11, "神奇的药", 0), item(12, "战斗专用", 1, 1)] };
ok(TARGET_ASK_PICK === -1, "请求清单的对象是 -1");

for (const [slot, what] of [[9, "项链（只能对宠物用）"], [10, "肉（人物、宠物、队友都能吃）"]] as const) {
  sent.length = 0;
  w.usePanelItem(slot);
  ok(sent.length === 1 && sent[0][0] === slot && sent[0][1] === TARGET_ASK_PICK, `${what}：送 (格位, -1)，由服务端开清单`);
}

sent.length = 0;
w.usePanelItem(11);
ok(sent.length === 1 && sent[0][0] === 11 && sent[0][1] === 0, "对象是自己的：直接送 (格位, 0)");

sent.length = 0;
w.usePanelItem(12);
ok(sent.length === 0, "战斗专用的：地图上不送");

// 左上角的「请选择对象」名单整个不用了
ok(w.picking === undefined && w.pickRows === undefined && w.pickChoose === undefined && w.cancelPick === undefined, "旧的选目标名单（picking / pickRows / pickChoose）已经删掉");

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
