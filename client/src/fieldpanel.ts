// 画面上方的按钮（field.cpp drawField / fieldProc，VER25_RELEASE）与"游戏设定"窗口（etcSwitch，Ctrl+Q）。
//   左上：底图 CG_FIELD_MENU_LEFT_NEW 28553 在 (148, 27)；按钮图都画在锚点上（图本身的偏移把同一锚点的按钮分开）：
//     设定 26101 (52, 28)；原版组队 26105 (52, 28)、交易 26234 (114, 18)、家族 26237 (115, 28)；原版的摆摊钮 35227 (176, 19) 已拿掉（2026-11-28 摆摊改成拍卖行）。
//     原版还有名片 26103 与新邮件的灯 26107：邮件与名片单机版用不到，已删；名片钮空出来的那一格（32 像素），
//     组队以后的钮都往左挪 32 补齐（BTN_SHIFT），石板底图不动
//   右上（x = 504 + 160）：底图 26260 在 (rx + 54, 33)、参战 26111 与决斗 26113 在 (rx + 38, 32)、动作 26115 在 (rx + 68, 32)、
//     任务查询（原图 55237 不在资源里，用旧的 26248 / 26249）在 (rx + 115, 33)
//   有窗口开着时整排按钮都不画（drawFieldButtonFlag = 0）；送出的按钮共用 500 毫秒的间隔（FIELD_BTN_PUSH_WAIT）。
// 与原版不同：骑宠查询、队长切换、商城的图不在资源里（这台服务端按了也没有作用），不画；任务查询的窗口自己画（quests.ts）。
// 左上石板右边的空白处加「状态」「宠物」「道具」「拍卖」「相簿」五个钮（原版这几个在底部任务栏，任务栏没做；「拍卖」是单机版的拍卖行，原版没有）。
// 原版素材里没有这几个的方形图示钮（26150..26163 是任务栏的木牌钮，样式不同），所以照 MENU 钮 26101 / 26102 自己合成：
// 石框与石底取自 26101（平常）/ 26102（按下），把里面的绿 / 红字换成石底，再用同样的纯绿（按下纯红）＋右下深色影子画图示。
// 右上的日月转盘（field.cpp）：户外楼层按石器时间把 CG_FIELD_AM_PM_00..03（26117..26120，各 64 宽）横向并排、向左滚动，
// 裁在底图的小窗里（就是 26121 那块的位置与宽度）；固定调色板的楼层（房间等）改画 CG_FIELD_MENU_RIGHT_BACK 26121。

import { FONT, HIDE_POST25_UI, boxColor, type Ui } from "./ui.ts";

const CG = {
  LEFT: 28553, MENU: 26101, PARTY: 26105, TRADE: 26234, FAMILY: 26237,
  RIGHT: 26260, RIGHT_BACK: 26121, AM_PM: 26117, JOIN: 26111, DUEL: 26113, ACT: 26115, HELP: 26248, CLOSE: 26042,
};
const RX = 504 + 160;
// 名片钮删掉后空出的一格：MENU 以后的钮都往左挪这么多
const BTN_SHIFT = 32;
// 新加的五个钮（状态、宠物、道具、拍卖、相簿）：和那排钮同一列（左上角 y = 4），一格 31 像素，接在家族钮后面。
// 原来摆摊钮占的那一格拿掉了，五个钮整体左挪 31 像素补上，石板右端（PLAQUE_CUT）因此不变。
const EXTRA_Y = 4, EXTRA_X = [194, 225, 256, 287, 318].map((x) => x - BTN_SHIFT - 31);
// 石板长度配合钮：画到 PLAQUE_CUT，再接上原图最右边 PLAQUE_EDGE 像素宽的石框边（原图不够长时用中段石面补）。
// PLAQUE_CUT = 292 = 最后一个钮（相簿）右缘 284 + 8，右端留 8 像素石面，和钮左移（BTN_SHIFT）之前的松紧一样；
// 以前是 324（名片钮删掉、钮左移 32 以后没跟着收），石板右端多出 32 像素空石面。
const PLAQUE_CUT = 292, PLAQUE_EDGE = 14;

// 图示（每格 1 像素，# 为图示）：人物（状态）、脚印（宠物）。放在钮里面 22×23 的石底中间
const ICON_STATUS = [
  ".......####.......",
  "......######......",
  "......######......",
  "......######......",
  "......######......",
  ".......####.......",
  "..................",
  "...############...",
  "..##############..",
  ".####.######.####.",
  ".###..######..###.",
  ".###..######..###.",
  ".###..######..###.",
  ".###..######..###.",
  "......######......",
  "......###.###.....",
  "......###..###....",
  "......###..###....",
  "......###..###....",
  ".....####..####...",
]
const ICON_BAG = [
  "......######......",
  ".....##....##.....",
  ".....#......#.....",
  "...############...",
  "..##############..",
  ".################.",
  ".################.",
  ".######....######.",
  ".######.##.######.",
  ".######....######.",
  ".################.",
  ".################.",
  ".################.",
  ".################.",
  ".################.",
  "..##############..",
  "...############...",
]
// 拍卖锤：锤头、锤柄与下面的底座
const ICON_AUCTION = [
  "...############...",
  "..##############..",
  "..##############..",
  "..##############..",
  "...############...",
  ".......####.......",
  ".......####.......",
  ".......####.......",
  ".......####.......",
  ".......####.......",
  "..................",
  "..##############..",
  ".################.",
  ".################.",
  "..##############..",
]
const ICON_ALBUM = [
  "..################",
  ".##..............#",
  "##.##############.",
  "#.#.............#.",
  "#.#.###.....###.#.",
  "#.#.#..#...#..#.#.",
  "#.#.#..#...#..#.#.",
  "#.#.###.....###.#.",
  "#.#.............#.",
  "#.#.###########.#.",
  "#.#.............#.",
  "#.#.#########...#.",
  "#.#.............#.",
  "#.#.###########.#.",
  "#.#.............#.",
  "#.##############..",
  "##################",
]
const ICON_PET = [
  "......##....##......",
  ".....####..####.....",
  ".....####..####.....",
  ".....####..####.....",
  "......##....##......",
  ".##..............##.",
  "####............####",
  "####....####....####",
  ".##....######....##.",
  "......########......",
  ".....##########.....",
  "....############....",
  "....############....",
  "....############....",
  "....############....",
  ".....####..####.....",
  "......##....##......",
]

/** 用 base（26101 或 26102）的石框合成一个图示钮：里面的字换成石底，再画图示（颜色 rgb）与右下的深色影子 */
function composeButton(base: HTMLCanvasElement, icon: string[], rgb: [number, number, number]): HTMLCanvasElement {
  const w = base.width, h = base.height;
  const out = document.createElement("canvas");
  out.width = w; out.height = h;
  const g = out.getContext("2d")!;
  g.drawImage(base, 0, 0);
  const img = g.getImageData(0, 0, w, h), d = img.data;
  const at = (x: number, y: number) => (y * w + x) * 4;
  const x0 = 3, x1 = w - 4, y0 = 3, y1 = h - 4;
  // 石底样本：MENU 钮两行字中间那两行（第 15、16 行）全是石底；横向错开取样，免得直着重复成一条条竖纹
  const stone = (x: number, y: number) => at(x0 + (x * 7 + y * 11) % (x1 - x0 + 1), 15 + (y & 1));
  const isInk = (i: number) => d[i + 3] > 0 && ((d[i + 1] > 150 && d[i] < 120) || (d[i] > 150 && d[i + 1] < 100)); // 纯绿 / 纯红的字
  const ink = new Set<number>();
  for (let y = y0; y <= y1; y++) for (let x = x0; x <= x1; x++) if (isInk(at(x, y))) ink.add(y * w + x);
  // 字与字的影子（字右边、下面那一格的深色）都换成石底
  for (let y = y0; y <= y1; y++) for (let x = x0; x <= x1; x++) {
    const shadow = ink.has(y * w + x - 1) || ink.has((y - 1) * w + x) || ink.has((y - 1) * w + x - 1);
    if (ink.has(y * w + x) || shadow) { const i = at(x, y), j = stone(x, y); d[i] = d[j]; d[i + 1] = d[j + 1]; d[i + 2] = d[j + 2]; d[i + 3] = 255; }
  }
  const iw = icon[0].length, ih = icon.length;
  const ox = Math.round(x0 + (x1 - x0 + 1 - iw) / 2), oy = Math.round(y0 + (y1 - y0 + 1 - ih) / 2);
  const on = (x: number, y: number) => y >= 0 && y < ih && x >= 0 && x < iw && icon[y][x] === "#";
  for (let y = 0; y <= ih; y++) for (let x = 0; x <= iw; x++) {
    const i = at(ox + x, oy + y);
    if (on(x, y)) { d[i] = rgb[0]; d[i + 1] = rgb[1]; d[i + 2] = rgb[2]; d[i + 3] = 255; }
    else if (on(x - 1, y) || on(x, y - 1)) { d[i] = 40; d[i + 1] = 35; d[i + 2] = 30; d[i + 3] = 255; } // 影子（原版字的影子色 40,35,30）
  }
  g.putImageData(img, 0, 0);
  return out;
}
const PUSH_WAIT = 500;

// FS 的位元（PC_ETCFLAG_*；8 是名片交换，名片已删）
export const ETC = { PARTY: 1, DUEL: 2, PARTYCHAT: 4, TRADE: 16, TELL: 32, FM: 64, SAVE: 256, WORLD: 1024, ALL_SERV: 2048 };

// 组队钮不能按的楼层（field.cpp 2538-2558，比服务端的多）
function noPartyFloor(f: number): boolean {
  return [31706, 10204, 10919, 10920, 20711, 20712, 1008, 1021, 3008, 3021, 7025, 17001, 17003, 17005, 7027].includes(f)
    || f >= 10601 && f <= 10605 || f >= 8200 && f <= 8213 || f >= 30017 && f <= 30021;
}

export interface PanelHost {
  ui: Ui;
  floor(): number;
  hidden(): boolean;                 // 有窗口开着
  inParty(): boolean;
  isLeader(): boolean;
  front(): { battle: boolean } | null; // 面前那一格的玩家
  walking(): boolean;
  etc(): number;                     // pc.etcFlag
  setEtc(flags: number): void;       // lssproto_FS_send
  setEtcLocal(flags: number): void;  // 先改画面上的值（送出可能要等间隔）
  party(join: boolean): void;        // lssproto_PR_send
  trade(): void;                     // Ctrl+T → TD "D|D"
  auction(): void;                   // 「拍卖」钮：打开拍卖行（/ps_auction）
  joinBattle(): void;                // lssproto_JB_send
  duel(): void;                      // lssproto_DU_send
  family(): void;                    // 家族功能
  inFamily(): boolean;               // 真的加入了家族（家族频道开关要看它）
  saHour(): number;                  // 户外楼层的石器时间「时」（0..1023）；固定调色板的楼层为 −1
  broadcast(): boolean;             // 族长广播开着（pc.channel == 5，钮换成 CG_FIELD_CHANNEL_BTN_ON 26238）
  actions(): void;                   // 动作窗口
  quests(): void;                    // 任务查询窗口（quests.ts）
  system(): void;                    // 独立常驻入口：打开 / 关闭原有 SYSTEM 选单
  // 原版在底部任务栏的四个窗口（任务栏没做），放在上方石板右边
  menuWindow(kind: "status" | "pets" | "items" | "album"): { open: boolean; toggle(): void };
  chat(text: string, color: string): void;
  openClone(): void;                 // 面向空地按组队时直接打开单机五开分身建队
}

export class FieldPanel {
  private host: PanelHost;
  private pushAt = 0;
  etcOpen = false;          // 游戏设定窗口（MENU 钮、Ctrl+Q）
  private channelPage = false; // 频道开关（替换掉主窗口）
  private pendingFs = false;   // etcSwitchChangeFlag
  // 状态 / 宠物钮的图（平常、按下）：第一次画时从 26101 / 26102 合成，好了之前不画
  private extra: { status: [HTMLCanvasElement, HTMLCanvasElement]; pets: [HTMLCanvasElement, HTMLCanvasElement]; items: [HTMLCanvasElement, HTMLCanvasElement]; auction: [HTMLCanvasElement, HTMLCanvasElement]; album: [HTMLCanvasElement, HTMLCanvasElement] } | null = null;
  private extraLoading = false;
  private scaledOriginal: Map<number, HTMLCanvasElement> | null = null;
  private scaledOriginalLoading = false;

  private quickToolbar: HTMLDivElement | null = null;
  private quickToolbarOpen = false;

  constructor(host: PanelHost) {
    this.host = host;
    this.createQuickToolbar();
  }

  /** 放在遊戲 canvas 右側黑色留白的獨立 HTML 工具列，不佔用 800×600 遊戲畫布。 */
  private createQuickToolbar() {
    const canvas = document.getElementById("view") as HTMLCanvasElement | null;
    if (!canvas) return;
    const root = document.createElement("div");
    root.id = "sa-quick-toolbar";
    Object.assign(root.style, {
      position: "fixed", zIndex: "30", display: "flex", flexDirection: "column",
      gap: "4px", padding: "4px", boxSizing: "border-box",
      background: "rgba(18,25,20,.94)", border: "2px solid #b99a62",
      borderRadius: "9px", boxShadow: "0 2px 9px rgba(0,0,0,.65)",
      maxHeight: "78dvh", overflowY: "auto", overscrollBehavior: "contain",
    } as CSSStyleDeclaration);
    const makeButton = (label: string, title: string, action: () => void) => {
      const b = document.createElement("button");
      b.type = "button"; b.textContent = label; b.title = title; b.setAttribute("aria-label", title);
      Object.assign(b.style, {
        minHeight: "29px", padding: "3px 5px", border: "1px solid #b99a62",
        borderRadius: "5px", background: "linear-gradient(#45523d,#263326)",
        color: "#ffe078", font: "bold 13px system-ui,sans-serif",
        textShadow: "1px 1px 1px #000", touchAction: "manipulation",
        cursor: "pointer", whiteSpace: "nowrap",
      } as CSSStyleDeclaration);
      b.addEventListener("click", action);
      return b;
    };
    // SYSTEM 使用獨立固定按鈕，不受快捷工具列寬度或展開/收合狀態影響。
    const systemButton = makeButton("系統", "開啟原本 SYSTEM 選單", () => this.host.system());
    systemButton.id = "sa-system-shortcut";
    Object.assign(systemButton.style, {
      position: "fixed", zIndex: "10000", left: "4px", width: "76px",
      minWidth: "76px", height: "36px", minHeight: "36px",
      boxSizing: "border-box", fontSize: "14px",
      background: "linear-gradient(#665334,#352719)",
      border: "2px solid #d4b36e", borderRadius: "7px",
      boxShadow: "0 2px 8px rgba(0,0,0,.75)",
    } as CSSStyleDeclaration);
    document.body.append(systemButton);
    const launcher = makeButton("功能", "展開快捷功能", () => {
      this.quickToolbarOpen = !this.quickToolbarOpen;
      this.updateQuickToolbar();
    });
    root.append(launcher);
    const entries: [string, string, () => void][] = [
      ["設定", "遊戲設定", () => this.toggleEtc()],
      ["組隊", "加入或離開隊伍", () => {
        const h = this.host;
        if (noPartyFloor(h.floor())) return;
        if (h.inParty()) { if (this.canSend()) h.party(false); }
        else { const f = h.front(); if (f && !f.battle) { if (this.canSend()) h.party(true); } else h.openClone(); }
      }],
      ["交易", "與面前玩家交易", () => { const h = this.host; if (!h.walking() && !h.inParty() && h.front() && this.canSend()) h.trade(); }],
      ["家族", "家族功能", () => this.host.family()],
      ["狀態", "人物狀態", () => this.host.menuWindow("status").toggle()],
      ["寵物", "寵物功能", () => this.host.menuWindow("pets").toggle()],
      ["道具", "背包與裝備", () => this.host.menuWindow("items").toggle()],
      ["拍賣", "拍賣行", () => { if (this.canSend()) this.host.auction(); }],
      ["相簿", "寵物相簿", () => this.host.menuWindow("album").toggle()],
      ["參戰", "加入面前玩家的戰鬥", () => {
        const h = this.host, f = h.floor();
        const blocked = [1008,1021,3008,3021,10919,10920,20711,20712,10204].includes(f);
        if (!blocked && (!h.inParty() || h.isLeader()) && h.front()?.battle && this.canSend()) h.joinBattle();
      }],
      ["決鬥", "向面前玩家發起決鬥", () => { const h = this.host; if ((!h.inParty() || h.isLeader()) && h.front() && this.canSend()) h.duel(); }],
      ["任務", "任務查詢", () => this.host.quests()],
      ["動作", "人物動作", () => this.host.actions()],
    ];
    for (const [label, title, action] of entries) root.append(makeButton(label, title, action));
    document.body.append(root);
    this.quickToolbar = root;
    this.updateQuickToolbar();
    window.addEventListener("resize", () => this.updateQuickToolbar(), { passive: true });
    window.addEventListener("orientationchange", () => this.updateQuickToolbar(), { passive: true });
  }

  private updateQuickToolbar() {
    const root = this.quickToolbar;
    const canvas = document.getElementById("view") as HTMLCanvasElement | null;
    if (!root || !canvas) return;
    const r = canvas.getBoundingClientRect();
    const outside = Math.max(0, r.left);
    const narrow = outside < 145;
    const width = Math.max(76, Math.min(176, outside - 6));
    root.style.width = `${width}px`;
    root.style.left = "4px";
    const top = Math.max(6, Math.min(r.top + 6, window.innerHeight - Math.min(window.innerHeight * .78, 520) - 6));
    const menuTop = top + 42;
    root.style.top = `${menuTop}px`;
    // 展開選單時，將可視區底部限制在搖桿上緣；選單本身維持 overflow-y，
    // 因此底部項目不會被搖桿蓋住，仍可上下滑動瀏覽所有功能。
    const stick = document.getElementById("sa-mobile-joystick");
    const stickRect = stick && getComputedStyle(stick).display !== "none" ? stick.getBoundingClientRect() : null;
    const safeBottom = stickRect ? Math.max(8, window.innerHeight - stickRect.top + 8) : 8;
    const available = Math.max(96, window.innerHeight - menuTop - safeBottom - 8);
    root.style.maxHeight = `${Math.min(window.innerHeight * .78, available)}px`;
    root.style.overflowY = "auto";
    root.style.webkitOverflowScrolling = "touch";
    const systemButton = document.getElementById("sa-system-shortcut") as HTMLButtonElement | null;
    if (systemButton) systemButton.style.top = `${top}px`;
    const buttons = Array.from(root.querySelectorAll("button")) as HTMLButtonElement[];
    buttons[0].textContent = this.quickToolbarOpen ? "收合" : "功能";
    buttons[0].title = this.quickToolbarOpen ? "收合快捷功能" : "展開快捷功能";
    for (let i = 1; i < buttons.length; i++) {
      buttons[i].style.display = this.quickToolbarOpen ? "block" : "none";
      buttons[i].style.minHeight = narrow ? "27px" : "31px";
      buttons[i].style.fontSize = narrow ? "12px" : "13px";
    }
  }

  private scaleButton(src: HTMLCanvasElement, factor = 1.22): HTMLCanvasElement {
    const out = document.createElement("canvas");
    out.width = Math.round(src.width * factor);
    out.height = Math.round(src.height * factor);
    const g = out.getContext("2d")!;
    g.imageSmoothingEnabled = false;
    g.drawImage(src, 0, 0, out.width, out.height);
    return out;
  }

  private loadOriginalButtons() {
    if (this.scaledOriginalLoading || this.scaledOriginal) return;
    this.scaledOriginalLoading = true;
    const ids = [CG.MENU, CG.MENU + 1, CG.PARTY, CG.PARTY + 1, CG.TRADE, CG.TRADE + 1, CG.FAMILY, CG.FAMILY + 1];
    Promise.all(ids.map((id) => this.host.ui.assets.imageCanvas(id))).then((items) => {
      if (items.some((v) => !v)) { this.scaledOriginalLoading = false; return; }
      this.scaledOriginal = new Map(ids.map((id, i) => [id, this.scaleButton(items[i]![0])]));
      this.scaledOriginalLoading = false;
    }).catch(() => { this.scaledOriginalLoading = false; });
  }

  private loadExtra() {
    if (this.extraLoading) return;
    this.extraLoading = true;
    const a = this.host.ui.assets;
    Promise.all([a.imageCanvas(CG.MENU), a.imageCanvas(CG.MENU + 1)]).then(([up, down]) => {
      if (!up || !down) { this.extraLoading = false; return; } // 图还没载到：下一帧再试
      const G: [number, number, number] = [0, 255, 0], R: [number, number, number] = [255, 0, 0];
      this.extra = {
        status: [this.scaleButton(composeButton(up[0], ICON_STATUS, G)), this.scaleButton(composeButton(down[0], ICON_STATUS, R))],
        pets: [this.scaleButton(composeButton(up[0], ICON_PET, G)), this.scaleButton(composeButton(down[0], ICON_PET, R))],
        items: [this.scaleButton(composeButton(up[0], ICON_BAG, G)), this.scaleButton(composeButton(down[0], ICON_BAG, R))],
        auction: [this.scaleButton(composeButton(up[0], ICON_AUCTION, G)), this.scaleButton(composeButton(down[0], ICON_AUCTION, R))],
        album: [this.scaleButton(composeButton(up[0], ICON_ALBUM, G)), this.scaleButton(composeButton(down[0], ICON_ALBUM, R))],
      };
    }).catch(() => { this.extraLoading = false; });
  }

  /** 合成的钮：画在 2D 覆盖层（ui.pic），热区与悬停框照 ui.image 的样子（图外围 2 像素闪框） */
  private extraBtn(pics: [HTMLCanvasElement, HTMLCanvasElement], x: number, y: number, id: string): boolean {
    const ui = this.host.ui, [up, down] = pics, w = up.width, h = up.height;
    // 手机触控热区加高，横向不扩张，避免相邻功能钮互相覆盖。
    ui.hitBox(x - 2, y - 7, x + w + 2, y + h + 7, id);
    const shown = ui.mouse.down && ui.hovered(id) ? down : up;
    ui.pic(shown, x - Math.round((shown.width - w) / 2), y - Math.round((shown.height - h) / 2));
    return ui.clicked(id);
  }

  private canSend(): boolean {
    const now = performance.now();
    if (now - this.pushAt < PUSH_WAIT) return false;
    this.pushAt = now;
    return true;
  }

  toggleEtc() { this.etcOpen = !this.etcOpen; this.channelPage = false; }

  frame(rects: [number, number, number, number][]) {
    if (this.pendingFs && performance.now() - this.pushAt >= PUSH_WAIT) { this.pendingFs = false; this.pushAt = performance.now(); this.host.setEtc(this.host.etc()); }
    if (this.etcOpen) this.etcWindow(rects);
    // 常驻独立入口：即使上方功能列因其他窗口开启而隐藏，仍可直接打开原有 SYSTEM 选单。
    // 放在右上角楼层坐标下方，避免覆盖原本功能列与中央窗口。
    if (this.host.hidden() || this.etcOpen) return;
    const ui = this.host.ui, h = this.host;
    // 原版画在 (148, 27)，但这套资源的 28553 锚点偏了 17 像素（左边出画面、底图上的字和钮错开），右移对齐
    this.plaque(148 + 17, 27);
    rects.push([0, 0, PLAQUE_CUT + PLAQUE_EDGE, 54]);
    const tip = (id: string, text: string) => { if (ui.hovered(id)) ui.bottomLine = text; };
    const btn = (img: number, x: number, y: number, id: string, pressed = img + 1) => {
      const down = ui.mouse.down && ui.hovered(id);
      this.loadOriginalButtons();
      const shownId = down ? pressed : img;
      const idx = ui.assets.tile(shownId);
      const e = idx === undefined ? null : ui.assets.image(idx);
      const scaled = this.scaledOriginal?.get(shownId);
      if (e && scaled) {
        const dx = Math.round((scaled.width - e.w) / 2), dy = Math.round((scaled.height - e.h) / 2);
        ui.hitBox(x + e.ox - dx - 2, y + e.oy - dy - 7, x + e.ox - dx + scaled.width + 2, y + e.oy - dy + scaled.height + 7, id);
        ui.pic(scaled, x + e.ox - dx, y + e.oy - dy);
      } else if (e) {
        ui.hitBox(x + e.ox - 2, y + e.oy - 7, x + e.ox + e.w + 2, y + e.oy + e.h + 7, id);
        ui.image(shownId, x, y);
      }
      return ui.clicked(id);
    };
    if (btn(CG.MENU, 52, 28, "fp-menu")) this.toggleEtc(); // 原版：MENU 钮打开游戏设定
    tip("fp-menu", "游戏设定：组队、决斗、频道与交易的开关。（Ctrl+Q）");
    const partyOk = !noPartyFloor(h.floor());
    if (btn(CG.PARTY, 52 - BTN_SHIFT, 28, "fp-party") && partyOk) {
      if (h.inParty()) { if (this.canSend()) h.party(false); }
      else {
        const f = h.front();
        if (f && !f.battle) { if (this.canSend()) h.party(true); }
        else { h.openClone(); } // 单机模式面前无人时直接打开「复制建队」五开面板
      }
    }
    tip("fp-party", partyOk ? (h.inParty() ? "离开当前队伍。" : "加入面前队伍；面前无人时打开单机分身建队。") : "不能加入队伍。");
    if (btn(CG.TRADE, 114 - BTN_SHIFT, 18, "fp-trade") && !h.walking() && !h.inParty() && h.front() && this.canSend()) h.trade();
    tip("fp-trade", "进行交易。");
    if (btn(h.broadcast() ? CG.FAMILY + 1 : CG.FAMILY, 115 - BTN_SHIFT, 28, "fp-family", CG.FAMILY + 1)) h.family();
    tip("fp-family", "家族功能。");
    // 状态、宠物（原本在 MENU 选单里）
    if (!this.extra) this.loadExtra();
    else {
      if (this.extraBtn(this.extra.status, EXTRA_X[0], EXTRA_Y, "fp-status")) h.menuWindow("status").toggle();
      tip("fp-status", "人物状态：能力值、属性与升级点数。（C）");
      if (this.extraBtn(this.extra.pets, EXTRA_X[1], EXTRA_Y, "fp-pets")) h.menuWindow("pets").toggle();
      tip("fp-pets", "宠物：状态、技能与出战设定。（D）");
      if (this.extraBtn(this.extra.items, EXTRA_X[2], EXTRA_Y, "fp-items")) h.menuWindow("items").toggle();
      tip("fp-items", "道具：身上的道具与装备。（B）");
      if (this.extraBtn(this.extra.auction, EXTRA_X[3], EXTRA_Y, "fp-auction") && this.canSend()) h.auction();
      tip("fp-auction", "拍卖行：一口价买宠物、装备与素材，不用走到任何 NPC 面前。");
      if (this.extraBtn(this.extra.album, EXTRA_X[4], EXTRA_Y, "fp-album")) h.menuWindow("album").toggle();
      tip("fp-album", "宠物相簿。（Ctrl+A）");
    }

    // 右上
    ui.image(CG.RIGHT, RX + 54, 33);
    this.amPm(RX + 68, 32);
    rects.push([RX - 28, 0, RX + 136, 63]);
    const f = h.floor();
    const watchOnly = f < 10000 && Math.floor(f / 1000) > 0 && f % 1000 === 7 || f === 130;
    const noJoin = [1008, 1021, 3008, 3021, 10919, 10920, 20711, 20712, 10204].includes(f);
    if (btn(CG.JOIN, RX + 38, 32, "fp-join") && !noJoin && (!h.inParty() || h.isLeader())) {
      const t = h.front();
      if (t?.battle && this.canSend()) h.joinBattle();
    }
    tip("fp-join", watchOnly ? "观战。" : noJoin ? "不能加入战斗。" : "加入战斗。");
    if (btn(CG.DUEL, RX + 38, 32, "fp-duel") && (!h.inParty() || h.isLeader()) && h.front() && this.canSend()) h.duel();
    tip("fp-duel", "跟其他玩家决斗。");
    if (btn(CG.HELP, RX + 115, 33, "fp-help")) h.quests();
    tip("fp-help", "任务查询。");
    if (btn(CG.ACT, RX + 68, 32, "fp-act")) h.actions();
    tip("fp-act", "人物的各种动作。");
  }

  /** 左上石板（28553）配合钮的长度：左边画到 PLAQUE_CUT（原图不够长就用中段石面补），再接上原图最右边的石框边 */
  private plaque(x: number, y: number) {
    const ui = this.host.ui, idx = ui.assets.tile(CG.LEFT), e = idx !== undefined ? ui.assets.image(idx) : null;
    if (!e) { ui.image(CG.LEFT, x, y); return; }
    const right = Math.round(x + e.ox) + e.w; // 原图右缘
    const bodyEnd = right - PLAQUE_EDGE;       // 原图石框边开始的地方
    ui.imageClipX(CG.LEFT, x, y, -10000, Math.min(PLAQUE_CUT, bodyEnd));
    const FILL = 40; // 补长用的中段石面（石框边左边那一段，底边是直的）
    for (let at = bodyEnd; at < PLAQUE_CUT; at += FILL) {
      const to = Math.min(at + FILL, PLAQUE_CUT);
      ui.imageClipX(CG.LEFT, x + (at - (bodyEnd - FILL)), y, at, to); // 把原图 [bodyEnd−FILL, bodyEnd) 搬到 [at, at+FILL)
    }
    ui.imageClipX(CG.LEFT, x - (bodyEnd - PLAQUE_CUT), y, PLAQUE_CUT, PLAQUE_CUT + PLAQUE_EDGE); // 原图 [bodyEnd, right) 搬到 [CUT, CUT+EDGE)
  }

  /**
   * 日月转盘（field.cpp）：amPmAnimeTime = (SaTime.hour + 832) % 1024，index0 = time / 256、index1 = (index0 + 1) % 4，
   * amPmAnimeX = (time % 256) / 4；两张图横距 64 并排、整排往左移 amPmAnimeX，只露出小窗（26121 的范围）里的那一段。
   * 固定调色板的楼层不转，画 26121。
   */
  private amPm(x: number, y: number) {
    const ui = this.host.ui, hour = this.host.saHour();
    const win = ui.assets.tile(CG.RIGHT_BACK), e = win !== undefined ? ui.assets.image(win) : null;
    if (hour < 0 || !e) { ui.image(CG.RIGHT_BACK, x, y); return; }
    // amPmAnimeGraNo[] = { 01, 02, 03, 00 }：index 0 是 26118 … index 3 是 26117
    const GRA = [CG.AM_PM + 1, CG.AM_PM + 2, CG.AM_PM + 3, CG.AM_PM];
    const t = (hour + 832) % 1024, i0 = Math.floor(t / 256), i1 = (i0 + 1) % 4, dx = Math.floor((t % 256) / 4);
    // 原版画在 (rightUpPanelX + 104 − amPmAnimeX, 21) 与再右 64；只露出 26121 那块小窗的范围
    const left = Math.round(x + e.ox), right = left + e.w, px = x - 68 + 104; // x 是 rightUpPanelX + 68
    ui.imageClipX(GRA[i0], px - dx, 21, left, right);
    ui.imageClipX(GRA[i1], px + 64 - dx, 21, left, right);
  }

  /** 游戏设定（etcSwitch）：MakeWindowDisp(16, 16, 3, 5)，每行 (x + 20, y + 26 + 30i)，值在 x + 105，关闭钮在 (x + 96, 216) */
  private etcWindow(rects: [number, number, number, number][]) {
    const ui = this.host.ui, x = 16, y = 16;
    ui.window(x, y, 3, 5, "etc-wnd");
    rects.push([x, y, x + 192, y + 240]);
    // 频道页：世界 / 星球频道是 7.0 的（_CHANNEL_MODIFY），HIDE_POST25_UI 时不列出来
    const channels: [string, number, string][] = [["密语频道", ETC.TELL, ""], ["家族频道", ETC.FM, ""], ["对话储存", ETC.SAVE, ""], ["世界频道", ETC.WORLD, ""], ["星球频道", ETC.ALL_SERV, ""]];
    const rows: [string, number, string][] = this.channelPage
      ? channels.filter(([, bit]) => !HIDE_POST25_UI || (bit !== ETC.WORLD && bit !== ETC.ALL_SERV))
      : [["组    队：", ETC.PARTY, "设定是否接受其他人加入你的队伍。"], ["决    斗：", ETC.DUEL, "设定是否接受其他人的挑战。"],
        ["频    道    开    关", 0, "设定各个频道的开启或关闭。"],
        ["交    易：", ETC.TRADE, "设定是否接受交易。"]];
    rows.forEach(([label, bit, hint], i) => {
      const id = `etc-${i}`, ry = y + 26 + 30 * i;
      const on = ui.hitBox(x + 18, y + 23 + 30 * i, x + 175, y + 45 + 30 * i, id, false);
      if (on) { ui.box(x + 18, y + 23 + 30 * i, x + 175, y + 45 + 30 * i, boxColor(), false); if (hint) ui.bottomLine = hint; }
      ui.text(x + 20, ry, label, FONT.WHITE);
      if (bit) ui.text(x + 105, ry, this.host.etc() & bit ? " ＹＥＳ" : " Ｎ  Ｏ", FONT.WHITE);
      if (!ui.clicked(id)) return;
      if (!bit) { this.channelPage = true; return; }
      let flags = this.host.etc() ^ bit;
      // 家族频道：真的在家族里才开得了（以前不看就一律挡掉，永远打不开）
      if (bit === ETC.FM && flags & bit && !this.host.inFamily()) { this.host.chat("你尚未加入家族", FONT.RED); flags &= ~bit; }
      this.host.setEtcLocal(flags);
      if (performance.now() - this.pushAt >= PUSH_WAIT) { this.pushAt = performance.now(); this.host.setEtc(flags); } else this.pendingFs = true;
    });
    if (ui.image(CG.CLOSE, x + 96, 216, "etc-close") && ui.clicked("etc-close")) { this.etcOpen = false; this.channelPage = false; }
    if (ui.hovered("etc-close")) ui.bottomLine = "关闭选单视窗。";
  }
}
