// 单机版"随身寄放与银行"的原版样式窗口（服务端 psstorage.go，NpcWindow 的 npc 0）：
//   psstorage  入口：九宫格窗口（MakeWindowDisp），道具 / 宠物 / 随身银行 / 家族银行四栏，每栏有图、现况与按钮，底下原版"出去"钮
//   pspetdraw  领回寄放的宠物：和原版"请选择宠物"（serverWindowType2，petshop.ts drawPetSelect）同一个版面，一页 5 只
//   psride     ESC「骑宠资质」：只看不改的资质表（ridewindow.ts），关窗回传 BtnCancel
//   psdex      ESC「宠物图鉴」：只看不改的图鉴（dexwindow.ts），关窗回传 BtnCancel
//   psbank     存取款：现金 / 存款、金额输入框（只收数字）、+1万 / +10万 / +100万、存入 / 领出 / 全部存入 / 全部领出，
//              家族银行另有"捐给家族"；底下原版"回上一页""关掉"钮。上一次操作的结果写在窗口里（拒绝用红字）
// 道具寄放 / 取回走原版寄放道具的店（shop.ts 的 pool / draw），宠物寄放走原版 petselect，都不在这里。
// 回传：入口回传 "item_pool" 等字串（按钮 0）；存取款回传 "D|金额" 等；返回上一层是按钮位元 BtnPrev(16)，关掉是 BtnCancel(2)。

import { FONT, InputBox, measure, type Ui } from "./ui.ts";
import type { S2CNpcWindow } from "./proto.gen.ts";
import { drawRide, parseRide, type RideInfo } from "./ridewindow.ts";
import { DexView, parseDex } from "./dexwindow.ts";

const CG = {
  EXIT_BTN: 26096, RETURN_BTN: 26043, CLOSE_BTN: 26042,
  ICON_ITEM: 22415, ICON_PET: 22069, ICON_BANK: 24052, ICON_FMBANK: 24349, // 宝箱、宠物项圈、地上的一小堆石币、红包袋（像存折）的图
};
const BTN = { CANCEL: 2, PREV: 16, NEXT: 32 };
const PET_PAGE = 5; // 原版 NPC_getDrawPet 的 LINENUM
const RED = "#ff6040"; // 拒绝的说明：原版 FONT_PAL_RED 在石纹底上太暗，用亮一点的红

export interface PsWindowHost {
  canvas: HTMLCanvasElement;
  reply(win: S2CNpcWindow, button: number, data: string): void;
  gold(): number; // 身上的石币（Inventory 是最新的）
}

// ---------------------------------------------------------------- 解析服务端的文字（纯函数，test/pswindow.test.ts 会测）

export interface HubInfo {
  gold: number; maxGold: number;
  item: { pooled: number; max: number; fee: number; canPool: number; bagFree: number };
  pet: { pooled: number; max: number; fee: number; onBody: number; bodyFree: number };
  bank: number;
  fm: { in: boolean; bank: number; name: string };
}

const num = (s: string | undefined) => { const n = Number(s); return Number.isFinite(n) ? n : 0; };

export function parseHub(text: string): HubInfo {
  const rows = new Map<string, string[]>();
  for (const line of text.split("\n")) { const f = line.split("|"); rows.set(f[0], f.slice(1)); }
  const g = rows.get("gold") ?? [], it = rows.get("item") ?? [], pt = rows.get("pet") ?? [], fm = rows.get("fmbank") ?? [];
  return {
    gold: num(g[0]), maxGold: num(g[1]),
    item: { pooled: num(it[0]), max: num(it[1]), fee: num(it[2]), canPool: num(it[3]), bagFree: num(it[4]) },
    pet: { pooled: num(pt[0]), max: num(pt[1]), fee: num(pt[2]), onBody: num(pt[3]), bodyFree: num(pt[4]) },
    bank: num(rows.get("bank")?.[0]),
    fm: { in: fm[0] === "1", bank: num(fm[1]), name: fm[2] ?? "" },
  };
}

export interface BankInfo {
  fam: boolean; gold: number; bank: number; maxGold: number;
  inFamily: boolean; fmName: string; fmGold: number; note: string; ok: boolean;
}

export function parseBank(text: string): BankInfo {
  const f = text.split("|");
  return {
    fam: f[0] === "fmbank", gold: num(f[1]), bank: num(f[2]), maxGold: num(f[3]),
    inFamily: f[4] === "1", fmName: f[5] ?? "", fmGold: num(f[6]), note: f[7] ?? "", ok: f[8] !== "0",
  };
}

export interface PoolPet { name: string; level: number; maxHp: number; trans: number }

export function parsePoolPets(text: string): { limit: number; pets: PoolPet[] } {
  const [head, ...rows] = text.split("\n");
  return {
    limit: num(head),
    pets: rows.filter((r) => r !== "").map((r) => { const f = r.split("|"); return { name: f[0], level: num(f[1]), maxHp: num(f[2]), trans: num(f[3]) }; }),
  };
}

/** 输入框里的金额：只认数字（全形数字也收），空白或不是数字当 0 */
export function parseAmount(s: string): number {
  const d = s.replace(/[０-９]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xfee0)).replace(/[^0-9]/g, "");
  return d ? Math.min(Number(d), Number.MAX_SAFE_INTEGER) : 0;
}

/** 金额加上千分位（窗口里的大数字好读） */
export function money(n: number): string { return Math.trunc(n).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ","); }

// ---------------------------------------------------------------- 窗口

export class PsWindow {
  win: S2CNpcWindow | null = null;
  private hub: HubInfo | null = null;
  private bank: BankInfo | null = null;
  private pool: { limit: number; pets: PoolPet[] } | null = null;
  private ride: RideInfo | null = null;
  private dex: DexView | null = null;
  private page = 0;
  private input: InputBox | null = null;
  private amount = ""; // 换窗口（服务端每次存取后重送）时留着上次的金额
  private readonly host: PsWindowHost;

  constructor(host: PsWindowHost) { this.host = host; }

  get open() { return this.win !== null; }

  /** 收到 NpcWindow：是这里的窗口就接手、回 true */
  show(m: S2CNpcWindow): boolean {
    if (m.kind !== "psstorage" && m.kind !== "pspetdraw" && m.kind !== "psbank" && m.kind !== "psride" && m.kind !== "psdex") return false;
    const sameBank = m.kind === "psbank" && this.win?.kind === "psbank" && this.win.seq === m.seq;
    this.win = m;
    this.hub = m.kind === "psstorage" ? parseHub(m.text) : null;
    this.bank = m.kind === "psbank" ? parseBank(m.text) : null;
    this.ride = m.kind === "psride" ? parseRide(m.text) : null;
    this.dex = m.kind === "psdex" ? new DexView(parseDex(m.text)) : null;
    if (m.kind === "pspetdraw") {
      this.pool = parsePoolPets(m.text);
      this.page = Math.min(this.page, Math.max(0, Math.ceil(this.pool.pets.length / PET_PAGE) - 1));
    } else { this.pool = null; this.page = 0; }
    if (m.kind !== "psbank") this.dropInput();
    else if (!sameBank) { this.amount = ""; if (this.input) this.input.value = ""; }
    return true;
  }

  close() { this.win = null; this.hub = this.bank = this.pool = this.ride = this.dex = null; this.dropInput(); }

  private dropInput() { if (this.input) { this.amount = this.input.value; this.input.remove(); this.input = null; } }

  private send(button: number, data = "") {
    const w = this.win!;
    if (w.kind !== "psbank" || button !== 0) this.close(); // 存取款等服务端重送，窗口先留着（金额不清掉）
    this.host.reply(w, button, data);
  }

  draw(ui: Ui, esc: boolean) {
    if (!this.win) return;
    if (esc) { this.close(); return; }
    if (this.hub) this.drawHub(ui, this.hub);
    else if (this.bank) this.drawBank(ui, this.bank);
    else if (this.pool) this.drawPetDraw(ui, this.pool);
    else if (this.ride && drawRide(ui, this.ride)) this.send(BTN.CANCEL);
    else if (this.dex && this.dex.draw(ui)) this.send(BTN.CANCEL);
  }

  /** 入口：8×7 格，四栏（图、名称、现况、按钮），底下"出去" */
  private drawHub(ui: Ui, h: HubInfo) {
    const W = 8, H = 7, x = (800 - W * 64) / 2, y = (600 - H * 48) / 2;
    ui.window(x, y, W, H, "ps-hub");
    const title = "＝＝＝　随身寄放与银行　＝＝＝";
    ui.text(x + (W * 64 - measure(title)) / 2, y + 18, title, FONT.WHITE);
    const gold = `身上石币 ${money(this.host.gold())} Ｓ　（上限 ${money(h.maxGold)}）`;
    ui.text(x + (W * 64 - measure(gold)) / 2, y + 40, gold, FONT.WHITE);
    type Act = { label: string; data: string; ok: boolean };
    const rows: { icon: number; name: string; info: string; sub: string; acts: Act[] }[] = [
      { icon: CG.ICON_ITEM, name: "道具寄放", info: `已寄放 ${h.item.pooled} / ${h.item.max} 件`, sub: `寄放每件 ${h.item.fee} 石币，取回免费`,
        acts: [{ label: "寄  放", data: "item_pool", ok: h.item.pooled < h.item.max && h.item.canPool > 0 }, { label: "取  回", data: "item_draw", ok: h.item.pooled > 0 && h.item.bagFree > 0 }] },
      { icon: CG.ICON_PET, name: "宠物寄放", info: `已寄放 ${h.pet.pooled} / ${h.pet.max} 只`, sub: `寄放每只 ${h.pet.fee} 石币，领回免费`,
        acts: [{ label: "寄  放", data: "pet_pool", ok: h.pet.pooled < h.pet.max && h.pet.onBody > 0 }, { label: "领  回", data: "pet_draw", ok: h.pet.pooled > 0 && h.pet.bodyFree > 0 }] },
      { icon: CG.ICON_BANK, name: "随身银行", info: `存款 ${money(h.bank)} Ｓ`, sub: "存款不设上限，随时存取",
        acts: [{ label: "存  取", data: "bank", ok: true }] },
      { icon: CG.ICON_FMBANK, name: "家族银行", info: h.fm.in ? `个人帐户 ${money(h.fm.bank)} Ｓ` : h.fm.bank > 0 ? `个人帐户 ${money(h.fm.bank)} Ｓ（已离开家族）` : "尚未加入家族",
        sub: h.fm.in ? `家族：${h.fm.name}` : "加入家族后才能存入", acts: [{ label: "存  取", data: "fmbank", ok: h.fm.in || h.fm.bank > 0 }] },
    ];
    rows.forEach((r, i) => {
      const ry = y + 64 + i * 54;
      ui.image(r.icon, x + 52, ry + 20);
      ui.text(x + 92, ry + 6, r.name, FONT.YELLOW);
      ui.text(x + 170, ry + 6, r.info, FONT.WHITE);
      ui.text(x + 92, ry + 26, r.sub, FONT.GRAY);
      r.acts.forEach((a, k) => {
        const bx = x + W * 64 - 150 + k * 70 - (r.acts.length === 1 ? 35 : 0);
        // 不能用的按钮标灰但照样可按：服务端会回一个说明原因的窗口（每个拒绝都要有中文提示）
        if (ui.text(bx, ry + 16, a.label, a.ok ? FONT.YELLOW : FONT.GRAY, `ps-hub-${a.data}`)) this.send(0, a.data);
      });
    });
    if (ui.button(CG.EXIT_BTN, x + W * 64 / 2, y + H * 48 - 26, "ps-hub-exit")) this.send(BTN.CANCEL);
  }

  /** 领回寄放的宠物：原版"请选择宠物"的版面（7×5 格，一行一只：名字、LV、MaxHP），超过 5 只分页 */
  private drawPetDraw(ui: Ui, pool: { limit: number; pets: PoolPet[] }) {
    const W = 7, H = 5, x = (800 - W * 64) / 2, y = (600 - H * 48) / 2;
    ui.window(x, y, W, H, "npc-win");
    const pages = Math.max(1, Math.ceil(pool.pets.length / PET_PAGE));
    const title = `＝＝＝　领回寄放的宠物 ${pool.pets.length}/${pool.limit}　＝＝＝`;
    ui.text(x + (W * 64 - measure(title)) / 2, y + 21, title, FONT.WHITE);
    pool.pets.slice(this.page * PET_PAGE, (this.page + 1) * PET_PAGE).forEach((p, k) => {
      const j = k + 1, idx = this.page * PET_PAGE + k, ty = y + 21 + (j + 1) * 21, id = `ps-pool-${idx}`;
      ui.hitBox(x + 41, y + 18 + (j + 1) * 21, x + 41 + 366, y + 18 + (j + 1) * 21 + 20, id);
      ui.text(x + 42, ty, p.name, FONT.WHITE);
      if (p.trans > 0) ui.text(x + 200, ty, `${p.trans}转`, FONT.AQUA);
      ui.text(x + 260, ty, `LV.${p.level}`, FONT.WHITE);
      ui.text(x + 314, ty, `MaxHP ${p.maxHp}`, FONT.WHITE);
      if (ui.clicked(id)) this.send(0, String(idx + 1));
    });
    const btns: { label: string; act: () => void }[] = [{ label: "返  回", act: () => this.send(BTN.CANCEL) }];
    if (this.page > 0) btns.push({ label: "上一页", act: () => { this.page--; } });
    if (this.page + 1 < pages) btns.push({ label: "下一页", act: () => { this.page++; } });
    const bw = W * 64 / (btns.length + 1);
    btns.forEach((b, k) => { if (ui.text(x + bw * (k + 1) - 27, y + 196, b.label, FONT.YELLOW, `ps-pool-btn${k}`)) b.act(); });
  }

  /** 存取款：7×7 格 */
  private drawBank(ui: Ui, b: BankInfo) {
    const W = 7, H = 7, x = (800 - W * 64) / 2, y = (600 - H * 48) / 2, right = x + W * 64 - 48;
    ui.window(x, y, W, H, "ps-bank");
    const title = b.fam ? `＝＝＝　家族银行${b.fmName ? "・" + b.fmName : ""}　＝＝＝` : "＝＝＝　随身银行　＝＝＝";
    ui.text(x + (W * 64 - measure(title)) / 2, y + 18, title, FONT.WHITE);
    const row = (ry: number, label: string, value: string, color: string = FONT.WHITE) => {
      ui.text(x + 44, ry, label, FONT.YELLOW);
      ui.text(right - measure(value), ry, value, color);
    };
    const gold = this.host.gold();
    row(y + 48, "身上石币", `${money(gold)} Ｓ`);
    row(y + 70, "携带上限", `${money(b.maxGold)} Ｓ`, FONT.GRAY);
    row(y + 92, b.fam ? "个人帐户" : "银行存款", `${money(b.bank)} Ｓ`);
    if (b.fam) row(y + 114, "共同帐户", b.inFamily ? `${money(b.fmGold)} Ｓ` : "未加入家族", FONT.GRAY);
    else ui.text(x + 44, y + 114, "随身银行不设存款上限。", FONT.GRAY);

    // 金额：DOM 输入框（只收数字），后面一排快速加数
    const iy = y + 146;
    ui.text(x + 44, iy, "金　　额", FONT.YELLOW);
    ui.box(x + 118, iy - 4, right + 2, iy + 18, "rgba(0,0,0,0.55)", true);
    ui.box(x + 118, iy - 4, right + 2, iy + 18, "#c8b088", false);
    if (!this.input) {
      const box = new InputBox(this.host.canvas, x + 124, iy - 2, right - x - 128, 18, { maxLength: 16 });
      box.value = this.amount;
      box.el.inputMode = "numeric";
      box.el.placeholder = "输入金额";
      box.el.addEventListener("input", () => { const v = parseAmount(box.value); box.value = v ? String(v) : ""; });
      box.el.addEventListener("keydown", (e) => {
        if (e.key === "Escape") return; // 让 Esc 照常关窗口
        e.stopPropagation(); // 打数字时不触发地图上的快捷键
        if (e.key === "Enter") this.act("D");
      });
      this.input = box;
      setTimeout(() => this.input?.focus(), 0);
    }
    const chips: [string, number][] = [["+1万", 10_000], ["+10万", 100_000], ["+100万", 1_000_000], ["+1000万", 10_000_000]];
    chips.forEach(([label, v], k) => {
      if (ui.text(x + 118 + k * 64, iy + 26, label, FONT.AQUA, `ps-bank-chip${k}`) && this.input) {
        this.input.value = String(parseAmount(this.input.value) + v);
      }
    });
    if (ui.text(x + 118 + 4 * 64, iy + 26, "清除", FONT.AQUA, "ps-bank-clear") && this.input) this.input.value = "";

    // 操作按钮（原版 NPC 窗口的黄字按钮）
    const acts: [string, string][] = [["存  入", "D"], ["领  出", "W"], ["全部存入", "DA"], ["全部领出", "WA"]];
    if (b.fam && b.inFamily) acts.push(["捐给家族", "T"]); // 捐进家族共同帐户（原版家族银行 B|T）
    const bw = (W * 64 - 40) / acts.length;
    acts.forEach(([label, op], k) => {
      if (ui.text(x + 20 + bw * k + (bw - measure(label)) / 2, iy + 58, label, FONT.YELLOW, `ps-bank-${op}`)) this.act(op);
    });

    // 上一次操作的结果
    if (b.note) ui.text(x + (W * 64 - measure(b.note)) / 2, iy + 88, b.note, b.ok ? FONT.GREEN : RED);

    if (ui.button(CG.RETURN_BTN, x + W * 64 / 2 - 80, y + H * 48 - 26, "ps-bank-back")) this.send(BTN.PREV);
    if (ui.button(CG.CLOSE_BTN, x + W * 64 / 2 + 80, y + H * 48 - 26, "ps-bank-close")) this.send(BTN.CANCEL);
  }

  private act(op: string) {
    const amt = parseAmount(this.input?.value ?? "");
    this.send(0, op === "DA" || op === "WA" ? op : `${op}|${amt}`);
  }
}
