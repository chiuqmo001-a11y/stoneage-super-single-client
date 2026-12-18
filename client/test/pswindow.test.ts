// 随身寄放与银行窗口（pswindow.ts）解析服务端文字的单元测试。运行：node client/test/pswindow.test.ts
import { money, parseAmount, parseBank, parseHub, parsePoolPets } from "../src/pswindow.ts";

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

{
  const h = parseHub("gold|900000|1000000\nitem|3|30|50|5|10\npet|1|5|54|3|2\nbank|123456789012\nfmbank|1|500|石器家族");
  ok(h.gold === 900000 && h.maxGold === 1000000, "入口：身上石币与上限");
  ok(h.item.pooled === 3 && h.item.max === 30 && h.item.fee === 50 && h.item.canPool === 5 && h.item.bagFree === 10, "入口：道具寄放栏");
  ok(h.pet.pooled === 1 && h.pet.max === 5 && h.pet.fee === 54 && h.pet.onBody === 3 && h.pet.bodyFree === 2, "入口：宠物寄放栏");
  ok(h.bank === 123456789012, "入口：随身银行超过 1 亿也照实显示（不设上限）");
  ok(h.fm.in && h.fm.bank === 500 && h.fm.name === "石器家族", "入口：家族银行");
  const none = parseHub("fmbank|0|0|");
  ok(!none.fm.in && none.fm.name === "" && none.bank === 0, "入口：没有家族、缺栏位时当 0");
}
{
  const b = parseBank("bank|1000000|1000000|1000000|0||0|身上最多只能带 1000000 石币，已经带满了。|0");
  ok(!b.fam && b.gold === 1000000 && b.bank === 1000000 && b.maxGold === 1000000, "银行：数字");
  ok(!b.ok && b.note.includes("带满"), "银行：拒绝的说明与红字旗标");
  const f = parseBank("fmbank|10|20|1000000|1|族|300|存入 10 石币。|1");
  ok(f.fam && f.inFamily && f.fmName === "族" && f.fmGold === 300 && f.ok, "家族银行：家族名、共同帐户、成功");
}
{
  const p = parsePoolPets("7\n乌力|5|46|0\n凯比|80|900|1\n");
  ok(p.limit === 7 && p.pets.length === 2, "宠物领回：上限与只数");
  ok(p.pets[1].name === "凯比" && p.pets[1].level === 80 && p.pets[1].maxHp === 900 && p.pets[1].trans === 1, "宠物领回：栏位");
  ok(parsePoolPets("5").pets.length === 0, "宠物领回：空的");
}
ok(parseAmount("１２3,456") === 123456, "金额：全形数字与逗号");
ok(parseAmount("abc") === 0 && parseAmount("") === 0, "金额：不是数字当 0");
ok(money(1234567) === "1,234,567" && money(0) === "0", "千分位");

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
