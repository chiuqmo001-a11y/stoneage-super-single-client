// 原版道具店窗口（shop.ts）里「朴素清单」（ShopWindow.plain，24H 大厅的初级军需官与 3.0 任务行商）的数字与货币字。运行：node client/test/shop.test.ts
import { USE_PICK_SEQ, askLines, askRows, costSum, costText, fitLabel, fmtNum, pageMapOf, purseSlots } from "../src/shop.ts";

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

ok(USE_PICK_SEQ.join() === "9464,9465", "挑对象清单的窗口编号和服务端（usepick.go）一致，右键能关");
ok(fmtNum(1000000) === "1,000,000" && fmtNum(200) === "200" && fmtNum(0) === "0", "数字加千位逗号");
const dia = [{ unit: "声望", amount: 200 }, { unit: "石币", amount: 1000000 }];
ok(costText(dia) === "声望 200 + 石币 1,000,000", "两种货币：单位在前、用加号连起来");
ok(costText(dia, 3) === "声望 600 + 石币 3,000,000", "两种货币：乘个数");
ok(costSum(dia, 2) === "400 声望 + 2,000,000 石币", "确认窗的合计：数字在前、念起来顺口");
ok(costText([]) === "免费" && costSum([], 5) === "免费", "没有费用写「免费」");
ok(costText([{ unit: "点券", amount: 300 }, { unit: "石币", amount: 30000 }]) === "点券 300 + 石币 30,000", "点券加石币手续费");

// 分类的清单：每一类从新的一页开始，一类超过 8 项占几页；没有分类 / 数目对不上就回 null（照每 8 项一页）
const items = (n: number) => Array.from({ length: n }, () => ({}));
const sec = (...c: number[]) => c.map((count) => ({ count }));
ok(JSON.stringify(pageMapOf({ items: items(12), sections: sec(4, 2, 5, 1) })) === "[[0,4],[4,6],[6,11],[11,12]]", "初级军需官：四类各一页");
ok(JSON.stringify(pageMapOf({ items: items(19), sections: sec(6, 13) })) === "[[0,6],[6,14],[14,19]]", "一类超过 8 项占两页，下一类仍从新的一页开始");
ok(pageMapOf({ items: items(5), sections: [] }) === null && pageMapOf({ items: items(5) }) === null, "没有分类：照旧每 8 项一页");
ok(pageMapOf({ items: items(5), sections: sec(2, 2) }) === null, "项数对不上：不分页（宁可照旧也不漏项）");

// 名称栏：名称加原因放不下时的取舍（量字宽用假的：全角 14、半角 7）
const mm = (s: string) => Array.from(s).reduce((a, c) => a + (c.charCodeAt(0) < 128 ? 7 : 14), 0);
ok(JSON.stringify(fitLabel("左迪洛斯骑乘证", "（已拥有）", 260, mm)) === JSON.stringify({ text: "左迪洛斯骑乘证（已拥有）", cut: false }), "放得下：名称加原因原样");
const cut1 = fitLabel("湛蓝之铠3(防80血135伤-110)", "（版本未到）", 200, mm);
ok(cut1.cut && cut1.text.endsWith("…（版本未到）") && mm(cut1.text) <= 200, "放不下：先截短名称、保留括号");
const cut2 = fitLabel("帖伊诺斯觉醒", "（版本未到）", 126, mm);
ok(cut2.cut && cut2.text === "帖伊诺斯觉醒" && mm(cut2.text) <= 126, "连 4 个字加括号都留不出：不写括号，名称照写（说明区补原因）");
const cut3 = fitLabel("非常非常长的名称一二三四五六七八", "", 100, mm);
ok(cut3.cut && cut3.text.endsWith("…") && mm(cut3.text) <= 100, "名称本身太长：截短加「…」");

// 确认窗：每行最多 48 个半角字，窗口随行数加高（至少 2 格，和原版是 / 否窗一样大）
ok(askLines("确定要买「马年兽之蛋」吗？\n花费：点券 1,500").length === 2, "确认窗的文字按换行分行");
ok(askLines("字".repeat(30)).length === 2 && askLines("字".repeat(24)).length === 1, "确认窗一行 48 个半角字（24 个全角字）");
ok(askRows(2) === 2 && askRows(5) === 4 && askRows(10) === 6, "确认窗的高度随行数加高");

// 余额栏：一两行老样子；三行、四行排成两列，都落在 y+101 的分隔线上面，且右列不压住左列
const one = purseSlots(1), two = purseSlots(2);
ok(one.length === 1 && one[0].y === 64 && !one[0].size && two[1].y === 84 && two[1].x === 244 && two.every((q) => q.align === "l" && !q.size), "余额一两行：位置、字号和以前完全一样");
for (const n of [3, 4]) {
  const sl = purseSlots(n);
  ok(sl.length === n && sl.every((q) => q.y + (q.size ?? 14) <= 100), `余额 ${n} 行：每一行的底边都在分隔线（y+101）上面`);
  ok(new Set(sl.map((q) => `${q.align}${q.y}`)).size === n, `余额 ${n} 行：没有两行摆在同一个位置`);
}
const four = purseSlots(4);
ok(four.slice(0, 2).every((q) => q.align === "l") && four.slice(2).every((q) => q.align === "r" && q.x === 404), "余额 4 行：左列靠左两项、右列靠右两项（石币在右下）");

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
