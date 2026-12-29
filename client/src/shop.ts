// 道具店窗口（原客户端 login.cpp serverWindowType5：shopWindow1..8、shopWindow10）。
// 服务端发 ShopWindow（menu / buy / sell），这里按原版的流程一步步问：
//   买：清单 →（等级不够先问 level_msg）→ 个数 → realy_msg 确认 → 回传"第几项|个数"；道具栏满了显示 itemfull_msg
//   卖：清单 →（会超过金钱上限显示 stone_msg）→ 个数（_ITEM_PILENUMS）→ 回传"格位|个数"
//   寄放 / 取回（serverWindowType7：poolShopWindow2..4）：清单 → realy_msg 确认 → 回传"格位 + 1" / "第几件"
// 清单上的"回"回传 "0"（服务端回选单），Esc 直接关掉。窗口座标照原版 800×600（_NEW_RESOMODE）。
// 声望照 _NEW_MANOR_LAW 的客户端：有声望价的道具显示"声望Ｆ 价钱Ｓ"，声望不够标灰。
// 单机版加了一种「朴素」的买清单（ShopWindow.plain，24H 大厅的任务行商、初级军需官用）：版面照原版道具店，
// 但每行只有 名称、货币单位（石币 / 声望 / 点券 / 精华）、价钱（靠右；两种货币的写成「声望 200 + 石币 1,000,000」），
// 不放道具图——滑鼠停在某行时，下面只显示那件道具的说明；版本没到的行灰掉、名字后写原因，点了没反应。
// 买的流程不变：点一项 → 个数窗 → 「确定要买吗」→ 回传"第几项|个数"。钱不够显示一个说明窗。
// 货分几类的清单（初级军需官、PK 军需官、点券商城）：ShopWindow.sections 把各类货分页列出，每一类从新的一页开始，
// 那一页的标题与说明行用这一类的（pageMapOf）；回传的「第几项」仍是各类连起来数的。
// 只看不办的行（排行榜、对手资料）act = "view"：点了没反应，滑鼠停着时下面照样写说明。
// 不是「买一件道具」的窗口（点券商城买宠物 / 蛋、换骑乘证、觉醒、声望换点券、素材行商的分类层）也是这种清单（2026-11-28 用户定：窗口要改就全改）：
//   ShopItem.act = "deal"（一次一份的兑换）或 "enter"（进下一层）的行，点一下就回传「第几项|1」，不开个数窗与确认窗，后面的
//   「你的宠物」清单（也是这种清单，seq 9398）与确认窗由服务端接着发：mode = "ask" 是「确定要……吗？是 / 否」（可多行，回传 1 是 / 0 否），
//   mode = "note" 是只有「是」的说明窗（回传 0）。ShopItem.unitText / priceText 换掉单位栏与价钱栏的字（「宠物 1 只」「石币 25,000起」），noPrice 是两栏都空。

import { FONT, Ui, measure, splitBytes } from "./ui.ts";
import type { S2CShopWindow, ShopItem } from "./proto.gen.ts";

const CG = {
  ITEMSHOP_WIN: 26138, SKILLSHOP_WIN: 26139, ITEMSHOP_KOSU_WIN: 26140,
  BUY_BTN: 26098, SEAL_BTN: 26097, EXIT_BTN: 26096, RETURN_BTN: 26043,
  PREV_BTN: 26180, PREV_BTN_DOWN: 26181, NEXT_BTN: 26182, NEXT_BTN_DOWN: 26183,
  UP_BTN: 26188, UP_BTN_DOWN: 26189, DOWN_BTN: 26190, DOWN_BTN_DOWN: 26191,
  OK_BTN: 26093, CANCEL_BTN: 26050, YES_BTN: 26094, NO_BTN: 26095,
};
const PAGE_ITEMS = 8; // MAX_SHOP_ITEM

export interface ShopHost {
  reply(win: S2CShopWindow, data: string): void;
  gold(): number;
  level(): number;
  freeSlots(): number; // 道具栏空格数（nowUserItemCnt）
  vouchers?(): number;  // 单机版点券（私服商店用点券标价的道具，ShopItem.cur = "券"）
}

const split = splitBytes; // getStrSplit：先按换行切，再按 GBK 字节宽（全角 2）折行，最多 lines 行
export const pad = (n: number, width: number) => String(n).padStart(width);

/** 清单的页数（每页 8 项，没有东西也算 1 页） */
const pages = (count: number) => count > 0 ? Math.floor((count + PAGE_ITEMS - 1) / PAGE_ITEMS) : 1;

/**
 * 道具店（shopWindow2 / 7）与宠物技能店（skillShopWindow1）共用的清单窗口：432×428 的底图 bg 置中，店名、说明（最多 2 行），
 * 上下页钮与「n/m 页」，每页 8 项、每项一行 372×20 的热区（滑鼠停着亮框）。每一项的字由 row 画（x 是窗口左缘、ty 是那一行字的 y），
 * 点到某项时呼叫 pick。回传窗口左上角、翻页后的页码与滑鼠停着的那一项（没有为 −1）；底下的说明与离开钮各自画。
 */
export function pagedList(ui: Ui, o: { bg: number; id: string; rowId: string; title: string; msg: string[]; page: number; count: number;
  pageMap?: [number, number][]; head?(page: number): { title: string; msg: string[] };
  row(k: number, x: number, ty: number): void; pick(k: number): void }): { x: number; y: number; page: number; focus: number } {
  // pageMap：每页是哪几项（[起, 止)）；没有就是每 8 项一页。head：按页换标题与说明行
  const w = 432, h = 428, x = (800 - w) / 2, y = (600 - h) / 2, max = o.pageMap ? Math.max(1, o.pageMap.length) : pages(o.count);
  let page = Math.max(0, Math.min(o.page, max - 1)), focus = -1;
  const head = o.head?.(page) ?? { title: o.title, msg: o.msg };
  ui.image(o.bg, x + w / 2, y + h / 2);
  ui.text(x + (w - measure(head.title)) / 2, y + 18, head.title, FONT.WHITE);
  head.msg.forEach((l, i) => ui.text(x + 18, y + 48 + i * 18, l, FONT.WHITE));
  if (ui.button(CG.PREV_BTN, x + 32, y + 100, `${o.id}-prev`, CG.PREV_BTN_DOWN) && page > 0) page--;
  if (ui.button(CG.NEXT_BTN, x + 200, y + 100, `${o.id}-next`, CG.NEXT_BTN_DOWN) && page + 1 < max) page++;
  ui.text(x + 66, y + 92, `${pad(page + 1, 2)}/${pad(max, 2)} 页`, FONT.WHITE);
  const [from, to] = o.pageMap ? (o.pageMap[page] ?? [0, 0]) : [page * PAGE_ITEMS, o.count];
  for (let i = 0; i < PAGE_ITEMS; i++) {
    const k = from + i;
    if (k >= to) break;
    const y1 = y + i * 21 + 116, id = `${o.rowId}${k}`;
    if (ui.hitBox(x + 32, y1, x + 32 + 372, y1 + 20, id)) focus = k;
    o.row(k, x, y + 118 + i * 21);
    if (ui.clicked(id)) o.pick(k);
  }
  return { x, y, page, focus };
}
/** 分类的清单：每一类从新的一页开始（一类超过 8 项就占几页）。回 [起, 止) 的列表；没有分类（或数目对不上）回 null，照每 8 项一页 */
export function pageMapOf(m: { items: unknown[]; sections?: { count: number }[] }): [number, number][] | null {
  const secs = m.sections ?? [];
  if (!secs.length || secs.reduce((a, s) => a + s.count, 0) !== m.items.length) return null;
  const out: [number, number][] = [];
  let start = 0;
  for (const s of secs) {
    for (let off = 0; off < s.count; off += PAGE_ITEMS) out.push([start + off, start + off + Math.min(PAGE_ITEMS, s.count - off)]);
    start += s.count;
  }
  return out;
}
/** 价钱的单位：原版是石币"Ｓ"；单机版私服商店有用点券标价的（cur = "券"），游乐场换奖用积分（cur = "积分"） */
const unit = (it: ShopItem) => it.cur || "Ｓ";
/** 朴素清单的数字：加千位逗号 */
export const fmtNum = (n: number) => n.toLocaleString("en-US");
/** 朴素清单一行的价钱字：「声望 200 + 石币 1,000,000」（没有费用就是「免费」） */
export const costText = (costs: { unit: string; amount: number }[], times = 1) =>
  costs.length ? costs.map((c) => `${c.unit} ${fmtNum(c.amount * times)}`).join(" + ") : "免费";
/** 确认窗的合计，念起来顺口：「200 声望 + 1,000,000 石币」 */
export const costSum = (costs: { unit: string; amount: number }[], times = 1) =>
  costs.length ? costs.map((c) => `${fmtNum(c.amount * times)} ${c.unit}`).join(" + ") : "免费";

/**
 * 朴素清单右上角的余额怎么摆（x 是离窗口左缘的距离，align = r 表示 x 是文字的右缘，y 是离窗口上缘的距离）。
 * 窗口底图在 y+101 有一条分隔线，下面就是清单：一两行照老样子（一列、行距 20、y+64 起）；三行、四行改成两列、字号 12，
 * 左列靠左、右列（含最后一种货币石币）靠右排，两排都落在分隔线上面，不压线、也不和清单的价钱重叠。
 */
export function purseSlots(n: number): { x: number; y: number; align: "l" | "r"; size: number | undefined }[] {
  if (n <= 2) return Array.from({ length: n }, (_, i) => ({ x: 244, y: 64 + i * 20, align: "l" as const, size: undefined }));
  const per = Math.ceil(n / 2), pitch = per <= 2 ? 18 : 13;
  return Array.from({ length: n }, (_, i) => i < per
    ? { x: 226, y: 66 + i * pitch, align: "l" as const, size: 12 }
    : { x: 404, y: 66 + (i - per) * pitch, align: "r" as const, size: 12 });
}

type Step = "menu" | "list" | "level" | "count" | "confirm" | "full" | "stone" | "short" | "ask" | "note";

/**
 * 清单一行的名称栏：名称加上后面括号里的原因（「（版本未到）」）放进 room 个像素里。放得下就原样；放不下先截短名称（加「…」，至少留 4 个字）；
 * 还是放不下就不写括号，只写名称（太长再截短）。cut 说明有没有被省掉东西（说明区要补写全名）。m 是量字宽的函数（测试用假的）。
 */
export function fitLabel(name: string, suffix: string, room: number, m: (t: string) => number = measure): { text: string; cut: boolean } {
  if (m(name + suffix) <= room) return { text: name + suffix, cut: false };
  const cs = Array.from(name);
  if (suffix) {
    const keep = cs.slice();
    while (keep.length > 4 && m(keep.join("") + "…" + suffix) > room) keep.pop();
    if (m(keep.join("") + "…" + suffix) <= room) return { text: keep.join("") + "…" + suffix, cut: true };
    if (m(name) <= room) return { text: name, cut: true };
  }
  while (cs.length > 1 && m(cs.join("") + "…") > room) cs.pop();
  return { text: cs.join("") + "…", cut: true };
}

/** 确认窗 / 说明窗的文字：每行最多 48 个半角字（服务端 psAskLineBytes 同），不限行数 */
export const askLines = (text: string) => splitBytes(text, 48);
/** 确认窗 / 说明窗要几个 64×48 的格高：文字行数 × 20 加上按钮的位置，至少 2 格（和原版是 / 否窗一样大） */
export const askRows = (lines: number) => Math.max(2, Math.ceil((lines * 20 + 56) / 48));
/** 服务端为「挑宠物 / 确认 / 说明」自己开的窗口编号（psplainask.go）；换窗口时不要拿它们记「翻到第几页」 */
const FOLLOW_SEQ = [9397, 9398, 9399];
/** 平时「要对谁使用？」的挑对象清单（道具 9464、精灵 9465，服务端 usepick.go）：除了「离开」与 Esc，右键也能关 */
export const USE_PICK_SEQ = [9464, 9465];

export class Shop {
  win: S2CShopWindow | null = null;
  private step: Step = "menu";
  private page = 0;
  private sel = -1;
  private inspect = -1; // 觸控裝置先點選查看說明，再點第二次才進入購買流程
  private count = 1;
  private keep: { seq: number; page: number; at: number } | null = null; // 回传后服务端重开同一张清单时，回到刚才翻到的那一页
  private readonly host: ShopHost;

  constructor(host: ShopHost) { this.host = host; }

  get open() { return this.win !== null; }

  /** 收到 ShopWindow：选单从头开始；同一种清单（买完、卖完后服务端再发）留在原来那页 */
  show(m: S2CShopWindow) {
    const same = this.win?.mode === m.mode && this.win.seq === m.seq;
    this.win = m;
    this.step = m.mode === "menu" ? "menu" : m.mode === "ask" ? "ask" : m.mode === "note" ? "note" : "list";
    if (!same) {
      this.inspect = -1;
      const k = this.keep;
      this.page = k && k.seq === m.seq && m.mode === "buy" && Date.now() - k.at < 120_000 ? k.page : 0;
      if (this.page > 0) this.keep = null;
    }
    this.page = Math.min(this.page, this.maxPage() - 1);
  }

  close() { this.win = null; this.keep = null; }

  private maxPage() {
    const m = this.win;
    const map = m?.plain ? pageMapOf(m) : null;
    return map ? map.length : pages(m?.items.length ?? 0);
  }

  private send(data: string) {
    const w = this.win!;
    if (w.mode === "buy" && !FOLLOW_SEQ.includes(w.seq)) this.keep = data === "0" ? null : { seq: w.seq, page: this.page, at: Date.now() };
    this.win = null;
    this.host.reply(w, data);
  }

  draw(ui: Ui, esc: boolean) {
    const m = this.win;
    if (!m) return;
    ui.hitBox(0, 0, 800, 600, "modal-block", false);
    if (esc || ui.mouse.rightClicked && USE_PICK_SEQ.includes(m.seq)) { this.close(); return; }
    switch (this.step) {
      case "menu": this.drawMenu(ui, m); break;
      case "list": this.drawList(ui, m); break;
      case "count": this.drawCount(ui, m); break;
      case "level": this.drawAsk(ui, m.level, () => (this.step = "count"), () => (this.step = "list")); break;
      case "confirm": {
        const pool = m.mode === "pool" || m.mode === "draw";
        const data = pool ? `${m.items[this.sel].slot}` : `${this.sel + 1}|${this.count}`;
        if (m.plain) { // 说清楚买几个、一共花什么
          const it = m.items[this.sel];
          this.drawAsk(ui, `确定要买「${it.name}」${this.count}个吗？\n共需 ${costSum(it.costs, this.count)}`, () => this.send(data), () => (this.step = "count"), 46);
          break;
        }
        this.drawAsk(ui, m.realy, () => this.send(data), () => (this.step = pool ? "list" : "count"));
        break;
      }
      case "ask": this.drawAskBox(ui, m.main, () => this.send("1"), () => this.send("0")); break;
      case "note": this.drawAskBox(ui, m.main, () => this.send("0")); break;
      case "full": this.drawOk(ui, m.full); break;
      case "stone": this.drawOk(ui, m.stone); break;
      case "short": this.drawOk(ui, this.shortText(m, m.items[this.sel])); break;
    }
  }

  /** shopWindow1：4×3 格，店名、main_msg，买 / 卖 / 离开（回传 1 / 2 / 3） */
  private drawMenu(ui: Ui, m: S2CShopWindow) {
    const w = 4, h = 3, x = (800 - w * 64) / 2, y = (600 - h * 48) / 2;
    ui.window(x, y, w, h);
    ui.text(x + (w * 64 - measure(m.title)) / 2, y + 12, m.title, FONT.WHITE);
    ui.text(x + (w * 64 - measure(m.msg)) / 2, y + 32, m.msg, FONT.WHITE);
    if (ui.button(CG.BUY_BTN, x + w * 32, y + 8 + 66, "shop-buy")) this.send("1");
    else if (ui.button(CG.SEAL_BTN, x + w * 32, y + 8 + 90, "shop-sell")) this.send("2");
    else if (ui.button(CG.EXIT_BTN, x + w * 32, y + 8 + 114, "shop-exit")) this.send("3");
  }

  /** shopWindow2（买）/ shopWindow7（卖）：432×428，每页 8 项，滑鼠停在某项上显示图与说明 */
  private drawList(ui: Ui, m: S2CShopWindow) {
    if (m.plain) { this.drawPlainList(ui, m); return; }
    const gold = this.host.gold(), buy = m.mode === "buy", pool = m.mode === "pool", draw = m.mode === "draw";
    // 寄放：寄放格满了改显示 poolfull_msg；取回：道具栏满了改显示 itemfull_msg
    const blocked = pool ? m.rest <= 0 : draw ? this.host.freeSlots() <= 0 : false;
    const { x, y, page, focus: fk } = pagedList(ui, {
      bg: CG.ITEMSHOP_WIN, id: "shop", rowId: "shop-item", title: m.title, msg: split(blocked ? m.full : m.main, buy || pool || draw ? 44 : 38, 2),
      page: this.page, count: m.items.length,
      row: (k, x, ty) => {
        const it = m.items[k];
        let color = FONT.WHITE;
        if (buy) {
          if (it.level > this.host.level()) color = FONT.RED;
          if (it.sealed || it.price > this.wallet(it) || it.fame > m.fame) color = FONT.GRAY;
        } else if (pool) {
          if (it.sealed || it.price > gold || blocked) color = FONT.GRAY;
        } else if (draw) {
          if (it.sealed || blocked) color = FONT.GRAY;
        } else {
          if (it.sealed) color = FONT.GRAY;
          if (gold + it.price > m.maxGold) color = FONT.GRAY; // 原版用 7 号色（灰）
        }
        ui.text(x + 34, ty, it.name, color);
        if (!buy) ui.text(x + 34 + 250, ty, `x${it.pile}`, color);
        if (buy && it.fame > -1) ui.text(x + 242, ty, `${pad(it.fame, 8)}Ｆ${pad(it.price, 8)}Ｓ`, color);
        else if (!draw) ui.text(x + 312, ty, `${pad(it.price, 8)}${unit(it)}`, color);
      },
      pick: (k) => this.pick(k, m.items[k]),
    });
    this.page = page;
    const usesV = buy && m.items.some((it) => it.cur === "券");
    const usesP = buy && m.items.some((it) => it.cur === "积分");
    if (usesP) ui.text(x + 244, y + 64, `积分 ${pad(this.points(), 8)}分`, FONT.WHITE);
    else if (usesV) ui.text(x + 244, y + 64, `点券 ${pad(this.host.vouchers?.() ?? 0, 8)}券`, FONT.WHITE);
    else if (buy) ui.text(x + 244, y + 64, `声望 ${pad(m.fame, 8)}Ｆ`, FONT.WHITE); // _NEW_MANOR_LAW（只有买的清单有）
    ui.text(x + 244, y + 84, `金钱 ${pad(gold, 8)}Ｓ`, FONT.WHITE);
    const focus = fk >= 0 ? m.items[fk] : this.inspect >= 0 ? m.items[this.inspect] : null;
    if (focus) {
      ui.image(focus.image, x + 64, y + 350);
      split(focus.info.trimEnd(), 28, 3).forEach((l, i) => ui.text(x + 120, y + 308 + i * 20, l, FONT.WHITE));
    }
    const back = m.sellOnly ? CG.EXIT_BTN : CG.RETURN_BTN;
    if (ui.button(back, x + 216, y + 402, "shop-back")) this.send("0");
  }

  /** 服务端发来的确认窗（mode = "ask"，是 / 否）与说明窗（mode = "note"，只有是）：照原版 shopWindow4 / 6 的样子，但可多行、窗口随行数加高 */
  private drawAskBox(ui: Ui, text: string, yes: () => void, no?: () => void) {
    const lines = askLines(text), w = 8, h = askRows(lines.length), x = (800 - w * 64) / 2, y = (600 - h * 48) / 2;
    ui.window(x, y, w, h);
    lines.forEach((l, i) => ui.text(x + 24, y + 20 + i * 20, l, FONT.WHITE));
    const by = y + h * 48 - 24;
    if (!no) { if (ui.button(CG.YES_BTN, x + w * 32, by, "shop-yes")) yes(); return; }
    if (ui.button(CG.YES_BTN, x + w * 64 / 3, by, "shop-yes")) yes();
    else if (ui.button(CG.NO_BTN, x + w * 128 / 3, by, "shop-no")) no();
  }

  private pick(k: number, it: ShopItem) {
    if (!this.win || this.step !== "list") return;
    // iPhone 沒有真正的 hover：第一次點選只鎖定道具並顯示說明；再次點同一列才開始購買／交易。
    if (this.inspect !== k) { this.inspect = k; return; }
    this.inspect = -1;
    const gold = this.host.gold();
    this.sel = k; this.count = 1;
    const m = this.win;
    if (m.mode === "pool") {
      if (!it.sealed && it.price <= gold && m.rest > 0) this.step = "confirm";
    } else if (m.mode === "draw") {
      if (!it.sealed && this.host.freeSlots() > 0) this.step = "confirm";
    } else if (m.mode === "buy" && m.plain) {
      if (it.sealed || it.act === "view") return; // 版本没到之类：锁住，点了没反应（服务端成交时仍会再查）；只看的行（排行榜、对手资料）也没反应
      if (this.short(m, it, 1)) this.step = "short";
      else if (it.act) this.send(`${k + 1}|1`); // 一次一份的兑换 / 进下一层：不选个数、不在这里确认，后面的窗口服务端接着发
      else this.step = this.host.freeSlots() <= 0 ? "full" : "count";
    } else if (m.mode === "buy") {
      if (it.sealed || it.price > this.wallet(it) || it.fame > m.fame) return; // 原版播放不能选的音效
      if (this.host.freeSlots() <= 0) this.step = "full";
      else this.step = it.level > this.host.level() ? "level" : "count";
    } else {
      if (it.sealed) return;
      this.step = it.price + gold > this.win.maxGold ? "stone" : "count";
    }
  }

  /** 朴素清单：身上某种货币有多少（服务端随窗口送来，ShopWindow.purse） */
  private have(m: S2CShopWindow, unit: string) { return m.purse.find((c) => c.unit === unit)?.amount ?? 0; }
  /** 朴素清单：买 n 个哪一种货币不够（第一个不够的），都够回 null */
  private short(m: S2CShopWindow, it: ShopItem, n: number) {
    return it.costs.find((c) => c.amount * n > this.have(m, c.unit)) ?? null;
  }
  private shortText(m: S2CShopWindow, it: ShopItem) {
    const c = this.short(m, it, 1);
    if (!c) return "";
    const have = this.have(m, c.unit);
    return `${c.unit}不足！购买「${it.name}」需要 ${fmtNum(c.amount)} ${c.unit}（当前 ${fmtNum(have)}，还差 ${fmtNum(c.amount - have)}）。`;
  }

  /**
   * 朴素的买清单：版面照 shopWindow2（pagedList），每行 名称（版本没到的后面写原因）、货币单位、价钱（靠右）；
   * 两种货币的行，最后一种（石币）照标准栏位，前面的往左排成「声望 200 +」。上方右侧列这张清单用到的货币余额，
   * 滑鼠停着的那一行，下面写说明（不放图：用技能店的底图，说明占满整个宽度）。
   */
  private drawPlainList(ui: Ui, m: S2CShopWindow) {
    const map = pageMapOf(m);
    // 分类的清单：翻到哪一页，标题与说明行就换成那一类的
    const secOf = (page: number) => {
      if (!map) return null;
      let acc = 0;
      const first = map[page]?.[0] ?? 0;
      for (const s of m.sections) { if (first < acc + s.count) return s; acc += s.count; }
      return null;
    };
    const cut = new Set<number>(); // 名称被截短的行
    const { x, y, page, focus: fk } = pagedList(ui, {
      bg: CG.SKILLSHOP_WIN, id: "shop", rowId: "shop-item", title: m.title, msg: split(m.main, 44, 2), // 技能店的底图：说明区没有放道具图的石座
      page: this.page, count: m.items.length, pageMap: map ?? undefined,
      head: (pg) => { const s = secOf(pg); return s ? { title: s.title || m.title, msg: split(s.msg, 44, 2) } : { title: m.title, msg: split(m.main, 44, 2) }; },
      row: (k, x, ty) => {
        const it = m.items[k];
        const color = it.sealed || this.short(m, it, 1) ? FONT.GRAY : FONT.WHITE;
        let edge = x + 296; // 名称能用到的右缘（单位栏之前；两种以上货币时，往左排的那几段货币之前）
        const cs = it.costs;
        if (it.noPrice) { /* 「你的宠物」清单：没有价钱 */ }
        else if (it.unitText || it.priceText) { // 换掉单位栏与价钱栏的字（分类行、要交宠物的行）
          if (it.unitText) ui.text(x + 298, ty, it.unitText, color);
          if (it.priceText) ui.text(x + 400 - measure(it.priceText), ty, it.priceText, color);
        } else if (!cs.length) ui.text(x + 400 - measure("免费"), ty, "免费", color);
        else {
          const last = cs[cs.length - 1];
          ui.text(x + 298, ty, last.unit, color);
          const amt = fmtNum(last.amount);
          ui.text(x + 400 - measure(amt), ty, amt, color);
          let right = x + 290;
          for (let i = cs.length - 2; i >= 0; i--) {
            const seg = `${cs[i].unit} ${fmtNum(cs[i].amount)} +`;
            right -= measure(seg);
            ui.text(right, ty, seg, color);
            right -= 10;
          }
          edge = right + 4;
        }
        // 名称（版本没到之类的原因写在后面的括号里）放不下：先把名称截短、加「…」；连名称加括号都留不出 4 个字的，就不写括号
        //（灰字照样灰，原因在滑鼠停着时的说明区写完整）。名称被截短 / 括号被省掉的行，全名与原因在说明区第一行写出来
        const lab = fitLabel(it.name, it.state ? `（${it.state}）` : "", edge - (x + 34));
        if (lab.cut) cut.add(k);
        const nm = lab.text, suffix = "";
        ui.text(x + 34, ty, nm + suffix, color);
      },
      pick: (k) => this.pick(k, m.items[k]),
    });
    this.page = page;
    const slots = purseSlots(m.purse.length);
    m.purse.forEach((c, i) => {
      const sl = slots[i];
      if (!sl.size) { ui.text(x + sl.x, y + sl.y, `${c.unit} ${pad(fmtNum(c.amount), 10)}`, FONT.WHITE); return; } // 一两行：老样子
      const t = `${c.unit} ${fmtNum(c.amount)}`;
      ui.text(sl.align === "r" ? x + sl.x - measure(t, sl.size) : x + sl.x, y + sl.y, t, FONT.WHITE, undefined, sl.size);
    });
    const focus = fk >= 0 ? m.items[fk] : this.inspect >= 0 ? m.items[this.inspect] : null;
    if (focus) split((cut.has(fk) ? `${focus.name}${focus.state ? `（${focus.state}）` : ""}\n` : "") + focus.info.trim(), 52, 4).forEach((l, i) => ui.text(x + 27, y + 308 + i * 18, l.trimStart(), FONT.WHITE));
    const back = m.sellOnly ? CG.EXIT_BTN : CG.RETURN_BTN;
    if (ui.button(back, x + 216, y + 402, "shop-back")) this.send("0");
  }

  /** 朴素清单的个数窗：名字、个数，每种货币一行「单价 x 个数 = 合计」，右边是这件东西用到的货币余额 */
  private drawPlainCount(ui: Ui, m: S2CShopWindow) {
    const w = 440, h = 160, x = (800 - w) / 2, y = (600 - h) / 2;
    const it = m.items[this.sel];
    ui.image(CG.ITEMSHOP_KOSU_WIN, x + w / 2, y + h / 2);
    if (m.what) ui.text(x + (w - measure(m.what)) / 2, y + 20, m.what, FONT.WHITE);
    ui.text(x + 16, y + 52, it.name, FONT.WHITE);
    ui.text(x + 300, y + 52, `${pad(this.count, 2)}个`, FONT.WHITE);
    if (!it.costs.length) ui.text(x + 16, y + 82, "免费", FONT.WHITE);
    it.costs.forEach((c, i) => {
      ui.text(x + 16, y + 82 + i * 20, `${c.unit} ${pad(fmtNum(c.amount), 9)} x ${pad(this.count, 2)} = ${pad(fmtNum(c.amount * this.count), 10)}`, FONT.WHITE);
      ui.text(x + 262, y + 100 + i * 20, `${c.unit} ${pad(fmtNum(this.have(m, c.unit)), 10)}`, FONT.WHITE);
    });
    if (ui.button(CG.DOWN_BTN, x + 364, y + 60, "shop-down", CG.DOWN_BTN_DOWN) && this.count > 1) this.count--;
    if (ui.button(CG.UP_BTN, x + 404, y + 60, "shop-up", CG.UP_BTN_DOWN)) {
      const n = this.count + 1;
      if (n <= Math.min(20, it.pile > 0 ? it.pile : 20, this.host.freeSlots()) && !this.short(m, it, n)) this.count = n;
    }
    if (ui.button(CG.OK_BTN, x + 64, y + 140, "shop-ok")) this.step = "confirm";
    else if (ui.button(CG.CANCEL_BTN, x + 164, y + 140, "shop-cancel")) this.step = "list";
  }

  /** 买这项要付的那种货币身上有多少：点券标价的看点券，其余看石币 */
  private wallet(it: ShopItem) {
    if (it.cur === "积分") return this.points();
    return it.cur === "券" ? (this.host.vouchers?.() ?? 0) : this.host.gold();
  }
  /** 游乐场积分（伊甸游乐场银行换奖，ShopItem.cur = "积分"）：服务端没有单独下发，写在窗口说明「你有N积分」里 */
  private points() {
    const mm = /你有(\d+)积分/.exec(this.win?.main ?? "");
    return mm ? Number(mm[1]) : 0;
  }

  /** shopWindow3（买）/ shopWindow10（卖）：440×160 的个数窗口，▼▲ 调个数，ＯＫ / 取消 */
  private drawCount(ui: Ui, m: S2CShopWindow) {
    if (m.plain) { this.drawPlainCount(ui, m); return; }
    const w = 440, h = 160, x = (800 - w) / 2, y = (600 - h) / 2;
    const it = m.items[this.sel], gold = this.host.gold(), buy = m.mode === "buy";
    ui.image(CG.ITEMSHOP_KOSU_WIN, x + w / 2, y + h / 2);
    if (buy && m.what) ui.text(x + (w - measure(m.what)) / 2, y + 20, m.what, FONT.WHITE);
    ui.text(x + 16, y + 52, it.name, FONT.WHITE);
    ui.text(x + 300, y + 52, `${pad(this.count, 2)}个`, FONT.WHITE);
    ui.text(x + (buy ? 16 : 146), y + 82, `${pad(it.price, 8)}${unit(it)} x ${pad(this.count, 2)} = ${pad(it.price * this.count, 8)}${unit(it)}`, FONT.WHITE);
    if (buy && it.fame > -1) ui.text(x + 16, y + 102, `${pad(it.fame, 8)}Ｆ x ${pad(this.count, 2)} = ${pad(it.fame * this.count, 8)}Ｆ`, FONT.WHITE);
    if (buy) ui.text(x + 248, y + 100, `声望 ${pad(m.fame, 8)}Ｆ`, FONT.WHITE);
    ui.text(x + 248, y + 120, `金钱 ${pad(gold, 8)}Ｓ`, FONT.WHITE);
    if (ui.button(CG.DOWN_BTN, x + 364, y + 60, "shop-down", CG.DOWN_BTN_DOWN) && this.count > 1) this.count--;
    if (ui.button(CG.UP_BTN, x + 404, y + 60, "shop-up", CG.UP_BTN_DOWN)) {
      const n = this.count + 1;
      const ok = buy ? n <= this.host.freeSlots() && it.price * n <= this.wallet(it) && Math.max(0, it.fame) * n <= m.fame
        : n <= it.pile && it.price * n + gold <= m.maxGold;
      if (ok) this.count = n;
    }
    if (ui.button(CG.OK_BTN, x + 64, y + 140, "shop-ok")) {
      if (buy) this.step = "confirm";
      else this.send(`${it.slot}|${this.count}`);
    } else if (ui.button(CG.CANCEL_BTN, x + 164, y + 140, "shop-cancel")) this.step = "list";
  }

  /** shopWindow4 / shopWindow5：6×2 格，两行文字，是 / 否 */
  private drawAsk(ui: Ui, text: string, yes: () => void, no: () => void, width = 38) {
    const w = 6, h = 2, x = (800 - w * 64) / 2, y = (600 - h * 48) / 2;
    ui.window(x, y, w, h);
    split(text, width, 2).forEach((l, i) => ui.text(x + 20, y + 20 + i * 20, l, FONT.WHITE));
    if (ui.button(CG.YES_BTN, x + 128, y + 72, "shop-yes")) yes();
    else if (ui.button(CG.NO_BTN, x + 256, y + 72, "shop-no")) no();
  }

  /** shopWindow6 / shopWindow8：只有"是"，回到清单 */
  private drawOk(ui: Ui, text: string) {
    const w = 6, h = 2, x = (800 - w * 64) / 2, y = (600 - h * 48) / 2;
    ui.window(x, y, w, h);
    split(text, 38, 2).forEach((l, i) => ui.text(x + 20, y + 20 + i * 20, l, FONT.WHITE));
    if (ui.button(CG.YES_BTN, x + 192, y + 72, "shop-yes")) this.step = "list";
  }
}
