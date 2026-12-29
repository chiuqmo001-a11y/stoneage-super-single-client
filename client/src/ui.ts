// 立即模式界面，对应原客户端的 StockDispBuffer / StockFontBuffer / MakeHitBox / HitDispNo：
// 每帧重新登记要画的图和文字；鼠标命中按"上一帧最上层的那个"判定（原版也是用上一帧的 HitDispNo）。
// 坐标为 800×600 逻辑像素。原版 640×480 坐标的界面用 OFFSET_640 平移到画面中央。

import type { Assets } from "./assets.ts";
import type { Quad } from "./renderer.ts";

export const OFFSET_640: [number, number] = [80, 60];

// 原版文字调色（loadrealbin.h FontPal）
export const FONT = {
  WHITE: "#ffffff", AQUA: "#00ffff", PURPLE: "#ff00ff", BLUE: "#4848fa", YELLOW: "#ffea39",
  GREEN: "#a0f43a", RED: "#b53817", GRAY: "#a0a0a4", BLUE2: "#a6caf0", GREEN2: "#c0dcc0",
};
// 原版系统色（directdraw.h SYSTEM_PAL_*，属性条等用）
export const SYS = { GREEN: "#00ff00", GREEN2: "#008000", AQUA: "#00ffff", AQUA2: "#008080", RED: "#ff0000", RED2: "#800000", YELLOW: "#ffff00", YELLOW2: "#808000", BLACK: "#000000" };

export const FONT_SIZE = 14; // FONT_SIZE1

/**
 * 2.5 以后才有的界面元素（道具耐久度 6.0、世界 / 星球频道 7.0、Alt 心情图示 4.0、队伍页「踢」4.0）：
 * 代码留着，单机版现在只做到 3.0，一律藏起来、玩家用不到（热键也停掉）。以后开放到对应版本时把这里改成 false。
 */
export const HIDE_POST25_UI = true;

/** 矩形范围 [x1, y1, x2, y2]（窗口的遮挡区） */
export type Rect = [number, number, number, number];
/** 文字（左上角 x、y，宽 w，高 h）有没有被任何一个窗口挡住：名字、聊天这些 2D 覆盖层的字原版在最底层，会被窗口盖住 */
export function coveredBy(rects: readonly Rect[], x: number, y: number, w: number, h: number): boolean {
  return rects.some(([x1, y1, x2, y2]) => x + w > x1 && x < x2 && y + h > y1 && y < y2);
}

// 原版悬停框的颜色（mouse.cpp BoxColorTbl，每帧换一格、60 帧一轮）：
// 调色板 250（亮绿）45 帧，再 15 / 2 / 15（directdraw.cpp 系统色 #28e128 / #008000）各 5 帧，看起来是一闪一闪的绿框
const BOX_COLOR_TBL: [string, number][] = [["#00ff00", 45], ["#28e128", 5], ["#008000", 5], ["#28e128", 5]];
export function boxColor(now = performance.now()): string {
  let f = Math.floor(now / (1000 / 60)) % 60;
  for (const [c, n] of BOX_COLOR_TBL) { if (f < n) return c; f -= n; }
  return BOX_COLOR_TBL[0][0];
}

export interface Text { x: number; y: number; text: string; color: string; size?: number; align?: CanvasTextAlign; weight?: number; strokeWidth?: number; }
interface Hit { id: string; x1: number; y1: number; x2: number; y2: number; }
export interface Box { x1: number; y1: number; x2: number; y2: number; color: string; fill: boolean; }
/** 直接画在 2D 覆盖层上的小画布（自动地图这种逐像素画的东西），在方框与文字之前 */
export interface Pic { canvas: HTMLCanvasElement; x: number; y: number; scale?: number; }

// 地圖寬度可擴展，但既有 800×600 介面始終以原點為中央區域的左上角。
export let sceneWidth = 800;
export const sceneInset = () => (sceneWidth - 800) / 2;

/** 保留 600 邏輯像素的垂直視野；擴寬到可用比例，使用相同的 x/y 縮放。 */
export function fitFieldViewport(availableWidth: number, availableHeight: number) {
  const width = Math.max(800, Math.min(2048, Math.floor(availableWidth / availableHeight * 300) * 2));
  const scale = Math.min(availableWidth / width, availableHeight / 600);
  return { width, displayWidth: width * scale, displayHeight: 600 * scale };
}

function setViewportProperty(el: HTMLElement, name: string, value: string): boolean {
  if (el.style.getPropertyValue(name) === value) return false;
  if (value) el.style.setProperty(name, value);
  else el.style.removeProperty(name);
  return true;
}

/** 僅手機橫向地圖啟用；回傳座標轉換是否改變，以清除旋轉時未完成的點擊。 */
export function setFieldViewport(canvas: HTMLCanvasElement, wide: boolean): boolean {
  const body = document.body, stage = canvas.parentElement!;
  const modeChanged = body.classList.contains("wide-field") !== wide;
  if (modeChanged) body.classList.toggle("wide-field", wide);
  let width = 800;
  let resized = modeChanged;
  if (wide) {
    // Safari 的網址列、分頁列及鍵盤都可能改變可視高度；不干涉使用者的捏合縮放。
    const vv = window.visualViewport;
    const visible = vv && Math.abs(vv.scale - 1) < 0.01 ? vv : null;
    resized = setViewportProperty(body, "--field-visible-height", visible && visible.height > 0 ? `${visible.height}px` : "") || resized;
    const style = getComputedStyle(body);
    const px = (value: string) => Number.parseFloat(value) || 0;
    const w = Math.min(body.clientWidth, visible?.width ?? Infinity) - px(style.paddingLeft) - px(style.paddingRight);
    const h = Math.min(body.clientHeight, visible?.height ?? Infinity) - px(style.paddingTop) - px(style.paddingBottom);
    if (w > 0 && h > 0) {
      const fit = fitFieldViewport(w, h);
      width = fit.width;
      resized = setViewportProperty(stage, "--field-display-width", `${fit.displayWidth}px`) || resized;
      resized = setViewportProperty(stage, "--field-display-height", `${fit.displayHeight}px`) || resized;
    } else {
      // 旋轉時 Safari 偶爾暫時回報 0，保留上一幀，避免重建為錯誤尺寸。
      width = sceneWidth;
    }
  } else if (modeChanged) {
    setViewportProperty(body, "--field-visible-height", "");
    setViewportProperty(stage, "--field-display-width", "");
    setViewportProperty(stage, "--field-display-height", "");
  }
  const changed = resized || width !== sceneWidth;
  sceneWidth = width;
  return changed;
}

export class Mouse {
  x = -1; y = -1; down = false; clicked = false; rightClicked = false;
  downAt = 0; // 左键按下的时刻（原版 mouseLeftPushTime 用）
  wheelSteps = 0; // 上一帧以来滚轮滚了几格（正数往下）；Ui.begin 取走变成 Ui.wheel
  attach(canvas: HTMLCanvasElement) {
    // 滚轮只绑在游戏画布上，避免滚动右侧 ASSA 面板时顺带滚到游戏聊天栏
    canvas.addEventListener("wheel", (e) => { this.wheelSteps += Math.sign(e.deltaY); }, { passive: true });
    const pos = (e: PointerEvent) => {
      const r = canvas.getBoundingClientRect(); // 画布的像素数跟着显示大小变（fitView），指针要换算成 800×600 的逻辑座标
      this.x = (e.clientX - r.left) * (sceneWidth / r.width) - sceneInset();
      this.y = (e.clientY - r.top) * (600 / r.height);
    };
    const focusCanvas = () => {
      try { window.focus(); } catch { /* ignore */ }
      const ae = document.activeElement as HTMLElement | null;
      if (ae && ae !== canvas && typeof ae.blur === "function") ae.blur();
      if (document.activeElement !== canvas) canvas.focus({ preventScroll: true });
    };
    // Pointer Events 同时处理桌面鼠标与手机触控，避免 iPhone 只收到 pointerdown 却没有可靠的 mousedown。
    canvas.addEventListener("pointermove", pos);
    canvas.addEventListener("pointerdown", (e) => {
      focusCanvas();
      pos(e);
      if (e.button === 0 && e.isPrimary) { this.down = true; this.clicked = true; this.downAt = performance.now(); }
      if (e.pointerType === "mouse" && e.button === 2) this.rightClicked = true;
      try { canvas.setPointerCapture(e.pointerId); } catch { /* 浏览器不支持时仍可点击 */ }
      e.preventDefault();
    });
    addEventListener("pointerup", (e) => { if (e.button === 0) this.down = false; });
    addEventListener("pointercancel", () => { this.down = false; });
    canvas.addEventListener("pointerleave", () => { if (!this.down) this.x = this.y = -1; });
    canvas.addEventListener("contextmenu", (e) => {
      focusCanvas();
      e.preventDefault();
    });
  }
}

export class Ui {
  quads: Quad[] = [];
  texts: Text[] = [];
  boxes: Box[] = [];
  pics: Pic[] = [];
  private hits: Hit[] = [];
  private hot = "";     // 上一帧鼠标下最上层的元素
  private clickHot = ""; // 本帧要触发点击的元素
  bottomLine = "";      // 原版 ShowBottomLineString：画面左下角的说明文字
  bottomLineColor = FONT.WHITE; // 左下角文字颜色（默认白；悬停人物时按官方转生次数着色）
  // 地图画面平常显示的人物状态（原版悬停自己时的那一行）；按钮说明、悬停目标会盖过它，盖过时用自己的颜色
  bottomDefault = "";
  bottomDefaultColor = FONT.WHITE;
  // 这一帧点到了看得见的按钮（图、可点的字、会亮框的热区；窗口底图那种不亮框的不算）：主程序在帧末放点击声（SE 217）
  clickSound = false;
  /** 这一帧滚轮滚了几格（正数往下）：聊天记录窗口、任务追踪器共用 */
  wheel = 0;
  private interactive = new Set<string>();
  bottomLineY = 580;    // 原版状态行在画面最下面，垫着木纹底条（bottomBar）；任务栏的七个钮不做
  bottomLineBg = false; // 战斗里手动指挥的名牌占了木纹栏：说明条上移，垫一块木色底框（每帧用完复位，只有战斗画面会设）
  /** 这一帧用 window()（九宫格）画出的窗口范围；prevWindowRects 是上一帧的，名字、聊天字用它判断有没有被窗口挡住 */
  windowRects: Rect[] = [];
  prevWindowRects: Rect[] = [];
  /**
   * 弹出层（对话框、确认窗）的叠放：字、框、小图都画在 2D 覆盖层里，总是盖在 WebGL 的窗口底图上面，
   * 所以后画的窗口会被先画的窗口的字「穿透」。beginModalLayer() 之后，弹出层每画一张图（window() 也是一格一格的图），
   * 就把「弹出层开始之前」已排好、落在这张图范围里的字、框、小图拿掉（弹出层自己后画的不动），endModalLayer() 结束。
   * 所有「窗口上再弹窗口」（拍卖行上的确认窗等）都靠这一个机制。
   */
  private modalMark: { t: number; b: number; p: number } | null = null;
  debug = new URLSearchParams(location.search).has("hits"); // ?hits：画出所有热区，调布局用
  readonly assets: Assets;
  readonly mouse: Mouse;

  constructor(assets: Assets, mouse: Mouse) {
    this.assets = assets;
    this.mouse = mouse;
  }

  begin() {
    // 点击按按下那一刻的鼠标位置、对照上一帧的热区判定（鼠标移过去立刻按下，也不能漏掉）
    if (this.mouse.clicked) this.hot = this.hitAt(this.mouse.x, this.mouse.y);
    this.clickHot = this.mouse.clicked ? this.hot : "";
    this.wheel = this.mouse.wheelSteps; this.mouse.wheelSteps = 0;
    this.quads = []; this.texts = []; this.boxes = []; this.hits = []; this.pics = [];
    this.prevWindowRects = this.windowRects; this.windowRects = [];
    this.modalMark = null;
    this.bottomLine = "";
    this.bottomLineColor = FONT.WHITE;
    this.bottomDefault = "";
    this.bottomDefaultColor = FONT.WHITE;
    this.clickSound = false;
    this.interactive.clear();
  }

  private hitAt(x: number, y: number): string {
    for (let i = this.hits.length - 1; i >= 0; i--) {
      const h = this.hits[i];
      if (x >= h.x1 && x < h.x2 && y >= h.y1 && y < h.y2) return h.id;
    }
    return "";
  }

  /** 帧末：算出鼠标下最上层的元素，供下一帧判定悬停与点击 */
  end() {
    this.hot = this.hitAt(this.mouse.x, this.mouse.y);
    const line = this.bottomLine || this.bottomDefault;
    if (line && this.bottomLineBg) {
      const tw = Math.min(786, Math.ceil(measure(line)) + 18), by1 = this.bottomLineY - 4, by2 = this.bottomLineY + 18;
      this.box(6, by1, 6 + tw, by2, "rgba(26, 17, 9, 0.90)", true);
      this.box(6, by1, 6 + tw, by2, "#9a7744", false);
      this.text(14, this.bottomLineY, line, this.bottomLine ? this.bottomLineColor : this.bottomDefaultColor);
    } else if (this.bottomLine) this.text(8, this.bottomLineY, this.bottomLine, this.bottomLineColor);
    else if (this.bottomDefault) this.text(8, this.bottomLineY, this.bottomDefault, this.bottomDefaultColor);
    this.bottomLineY = 580;
    this.bottomLineBg = false;
    if (this.debug) for (const h of this.hits) if (h.id !== "modal-block") this.box(h.x1, h.y1, h.x2, h.y2, "#ff00ff", false);
    this.mouse.clicked = false;
    this.mouse.rightClicked = false;
  }

  hovered(id: string) { return this.hot === id; }
  /** 鼠标是否停在某个界面元素上（此时地图上的点击不生效） */
  overUi() { return this.hot !== ""; }
  clicked(id: string) {
    const c = this.clickHot === id;
    if (c && this.interactive.has(id)) this.clickSound = true;
    return c;
  }

  /**
   * 画一张图：num 默认是地图图号（原版 StockDispBuffer 的 CG 编号，经 realGetNo 换算），≥1000000 为高彩图号；
   * rawIndex 为 true 时 num 直接是图像索引（动画帧）。给了 id 就参与命中，返回是否悬停。
   * 悬停时照原版 HitMouseCursor（hitFlag 2）在图外围 2 像素画闪烁的框；highlight 为 false 相当于 hitFlag 1。
   */
  image(num: number, x: number, y: number, id?: string, rawIndex = false, highlight = true): boolean {
    const idx = rawIndex || num >= 1000000 ? num : this.assets.tile(num);
    if (idx === undefined) return false;
    const e = this.assets.image(idx);
    if (!e || e.page < 0) return false;
    const tex = this.assets.page(e.set, e.page);
    const qx = Math.round(x + e.ox), qy = Math.round(y + e.oy);
    if (tex) this.quads.push({ tex, x: qx, y: qy, u: e.x, v: e.y, w: e.w, h: e.h });
    if (this.modalMark) this.cover(qx, qy, qx + e.w, qy + e.h);
    if (id) {
      this.hits.push({ id, x1: qx, y1: qy, x2: qx + e.w, y2: qy + e.h });
      if (highlight) this.interactive.add(id);
      const on = this.hovered(id);
      if (on && highlight) this.box(qx - 2, qy - 2, qx + e.w + 2, qy + e.h + 2, boxColor(), false);
      return on;
    }
    return false;
  }

  /**
   * 画面最下面的木纹底条（原版 CG_TASK_BAR_BACK 26012，640×24，常驻垫在状态行下面）。
   * 画面是 800 宽，右边不够的 160 像素用同一张图的开头接上。原版鼠标移到底部会升起来的七个钮
   * （地图、状态、宠物、道具、邮件、相簿、系统）不做（用户 2026-11-29 定：只要木纹，不要那排钮）。
   * 每帧一开始就叫，排在所有界面图的最下面，窗口盖得住它。
   */
  bottomBar() {
    const idx = this.assets.tile(26012);
    const e = idx === undefined ? null : this.assets.image(idx);
    if (!e || e.page < 0) return;
    const tex = this.assets.page(e.set, e.page);
    if (!tex) return;
    const y = 600 - e.h;
    const inset = sceneInset();
    for (let x = -inset; x < 800 + inset; x += e.w) this.quads.push({ tex, x, y, u: e.x, v: e.y, w: Math.min(e.w, 800 + inset - x), h: e.h });
  }

  beginModalLayer() { this.modalMark = { t: this.texts.length, b: this.boxes.length, p: this.pics.length }; }
  endModalLayer() { this.modalMark = null; }

  /** 拿掉弹出层开始之前排好、和 [x1,y1,x2,y2] 有重叠的字、框、小图（见 modalMark） */
  private cover(x1: number, y1: number, x2: number, y2: number) {
    const m = this.modalMark!;
    const hit = (a1: number, b1: number, a2: number, b2: number) => a1 < x2 && a2 > x1 && b1 < y2 && b2 > y1;
    const texts = this.texts.slice(0, m.t).filter((t) => {
      const size = t.size ?? FONT_SIZE, w = Math.max(measure(t.text, size), monoWidth(t.text) * size / 14);
      return !hit(t.x - 3, t.y - 3, t.x + w + 3, t.y + size + 3);
    });
    const boxes = this.boxes.slice(0, m.b).filter((b) => !hit(b.x1, b.y1, b.x2, b.y2));
    const pics = this.pics.slice(0, m.p).filter((p) => !hit(p.x, p.y, p.x + p.canvas.width * (p.scale ?? 1), p.y + p.canvas.height * (p.scale ?? 1)));
    if (texts.length === m.t && boxes.length === m.b && pics.length === m.p) return;
    this.texts = texts.concat(this.texts.slice(m.t)); m.t = texts.length;
    this.boxes = boxes.concat(this.boxes.slice(m.b)); m.b = boxes.length;
    this.pics = pics.concat(this.pics.slice(m.p)); m.p = pics.length;
  }

  /** 画一张图，但只画 x 在 [minX, maxX) 之间的部分（右上角日月转盘裁在底图的小窗里用） */
  imageClipX(num: number, x: number, y: number, minX: number, maxX: number) {
    const idx = this.assets.tile(num);
    if (idx === undefined) return;
    const e = this.assets.image(idx);
    if (!e || e.page < 0) return;
    const tex = this.assets.page(e.set, e.page);
    const qx = Math.round(x + e.ox), qy = Math.round(y + e.oy);
    const x1 = Math.max(qx, minX), x2 = Math.min(qx + e.w, maxX);
    if (!tex || x2 <= x1) return;
    this.quads.push({ tex, x: x1, y: qy, u: e.x + (x1 - qx), v: e.y, w: x2 - x1, h: e.h });
  }

  /** 画一张图，只画落在矩形 [x1, x2) × [y1, y2) 里的部分（单机现代窗口里把宠物站立图框在格子里用）。rawIndex 同 image() */
  imageClip(num: number, x: number, y: number, x1: number, y1: number, x2: number, y2: number, rawIndex = false) {
    const idx = rawIndex || num >= 1000000 ? num : this.assets.tile(num);
    if (idx === undefined) return;
    const e = this.assets.image(idx);
    if (!e || e.page < 0) return;
    const tex = this.assets.page(e.set, e.page);
    const qx = Math.round(x + e.ox), qy = Math.round(y + e.oy);
    const cx1 = Math.max(qx, x1), cy1 = Math.max(qy, y1), cx2 = Math.min(qx + e.w, x2), cy2 = Math.min(qy + e.h, y2);
    if (!tex || cx2 <= cx1 || cy2 <= cy1) return;
    this.quads.push({ tex, x: cx1, y: cy1, u: e.x + (cx1 - qx), v: e.y + (cy1 - qy), w: cx2 - cx1, h: cy2 - cy1 });
  }

  /** 原版的按钮：图本身就是热区，按下时可换一张"按下"图 */
  button(num: number, x: number, y: number, id: string, downNum?: number): boolean {
    const showDown = downNum !== undefined && this.hovered(id) && this.mouse.down;
    this.image(showDown ? downNum : num, x, y, id);
    return this.clicked(id);
  }

  /** MakeHitBox：矩形热区，悬停时画原版的闪烁框 */
  hitBox(x1: number, y1: number, x2: number, y2: number, id: string, highlight = true): boolean {
    this.hits.push({ id, x1, y1, x2, y2 });
    if (highlight) this.interactive.add(id);
    const on = this.hovered(id);
    if (on && highlight) this.box(x1, y1, x2, y2, boxColor(), false);
    return on;
  }

  /** 只變換剛加入的既有圖、框、文字、點擊範圍；不改其他 UI 或指針座標。 */
  markGroup() { return { q: this.quads.length, p: this.pics.length, b: this.boxes.length, h: this.hits.length, t: this.texts.length }; }
  transformGroup(start: ReturnType<Ui["markGroup"]>, scale: number, dx: number, dy: number) {
    if (scale === 1 && dx === 0 && dy === 0) return;
    const X = (x: number) => x * scale + dx, Y = (y: number) => y * scale + dy;
    for (let i = start.q; i < this.quads.length; i++) { const q = this.quads[i]; q.x = X(q.x); q.y = Y(q.y); q.scale = (q.scale ?? 1) * scale; }
    for (let i = start.p; i < this.pics.length; i++) { const p = this.pics[i]; p.x = X(p.x); p.y = Y(p.y); p.scale = (p.scale ?? 1) * scale; }
    for (let i = start.b; i < this.boxes.length; i++) { const b = this.boxes[i]; b.x1 = X(b.x1); b.y1 = Y(b.y1); b.x2 = X(b.x2); b.y2 = Y(b.y2); }
    for (let i = start.h; i < this.hits.length; i++) { const h = this.hits[i]; h.x1 = X(h.x1); h.y1 = Y(h.y1); h.x2 = X(h.x2); h.y2 = Y(h.y2); }
    for (let i = start.t; i < this.texts.length; i++) { const t = this.texts[i]; t.x = X(t.x); t.y = Y(t.y); t.size = (t.size ?? FONT_SIZE) * scale; }
  }

  /** 強化指定視窗群組的文字字重與描邊，避免小字被粗黑邊吃掉。 */
  clarifyTextGroup(start: ReturnType<Ui["markGroup"]>, weight = 500, strokeWidth = 1.25, sizeScale = 1.2) {
    for (let i = start.t; i < this.texts.length; i++) {
      const text = this.texts[i];
      text.weight = weight;
      text.strokeWidth = strokeWidth;
      // 放大的是實際字級，不只放大視窗座標；避免 14px 小字在手機上仍難閱讀。
      text.size = (text.size ?? FONT_SIZE) * sizeScale;
    }
  }

  /** StockFontBuffer：左上角对齐。给了 id 则文字可点击，悬停时照原版（hitFlag 2）加闪烁框 (x-3, y-4)–(x+宽+2, y+字高+4) */
  text(x: number, y: number, text: string, color: string, id?: string, size = FONT_SIZE): boolean {
    if (id) {
      let x1 = x, w = measure(text, size);
      if (text.startsWith(" ") || text.endsWith(" ")) {
        // 前后补了空格的字串，drawOverlay 把字放在宋体等宽时那段字的中点；框也以那里为中心、宽是整串的等宽宽度
        // （黑体的空格窄，用 measure 量会让框偏到字的左边）
        const lead = text.length - text.trimStart().length;
        const cx = x + (lead * 7 + monoWidth(text.trim()) / 2) * size / 14;
        w = monoWidth(text) * size / 14;
        x1 = Math.round(cx - w / 2);
      }
      this.hits.push({ id, x1: x1 - 2, y1: y - 2, x2: x1 + w + 2, y2: y + size + 2 });
      this.interactive.add(id);
      if (this.hovered(id)) this.box(x1 - 3, y - 4, x1 + w + 2, y + size + 4, boxColor(), false);
    }
    this.texts.push({ x, y, text, color, size });
    return id ? this.clicked(id) : false;
  }

  /** 画一个动画角色（原版 pattern()）。帧给出的是图像索引，不是地图图号 */
  actor(a: { frameOf(assets: Assets, now: number, walking: boolean): [number, number, number] | null },
    x: number, y: number, now: number, walking: boolean) {
    const f = a.frameOf(this.assets, now, walking);
    if (f) this.image(f[0], x + f[1], y + f[2], undefined, true);
  }

  textButton(x: number, y: number, text: string, color: string, id: string): boolean {
    return this.text(x, y, text, color, id);
  }

  pic(canvas: HTMLCanvasElement, x: number, y: number) { this.pics.push({ canvas, x, y }); }

  box(x1: number, y1: number, x2: number, y2: number, color: string, fill: boolean) {
    this.boxes.push({ x1, y1, x2, y2, color, fill });
  }

  /** MakeWindowDisp：原版九宫格窗口（CG_WND_G_0 = 26001 起 9 张 64×48），sizeX × sizeY 格 */
  window(x: number, y: number, sizeX: number, sizeY: number, id?: string) {
    const base = 26001;
    for (let j = 0; j < sizeY; j++) for (let i = 0; i < sizeX; i++) {
      const row = j === 0 ? 0 : j === sizeY - 1 ? 6 : 3;
      const col = i === 0 ? 0 : i === sizeX - 1 ? 2 : 1;
      this.image(base + row + col, x + 32 + i * 64, y + 24 + j * 48);
    }
    this.windowRects.push([x, y, x + sizeX * 64, y + sizeY * 48]);
    if (id) this.hits.push({ id, x1: x, y1: y, x2: x + sizeX * 64, y2: y + sizeY * 48 });
  }
}

/** 宋体等宽时的宽度（14 像素字：半角 7、全角 14） */
function monoWidth(text: string): number {
  let w = 0;
  for (const ch of text) w += ch.charCodeAt(0) < 0x100 || (ch >= "｡" && ch <= "ﾟ") ? 7 : 14;
  return w;
}

let measureCtx: CanvasRenderingContext2D | null = null;
let measureSize = 0; // measureCtx 现在设的字号：字号没变就不重设 font（设 font 字串要重新解析字型）
// 每帧都会量到的字（头顶名字、聊天行、可点的字）记下宽度；记太多（换了很多不同的字）就整个清掉重来
const measureCache = new Map<string, number>();
export function measure(text: string, size = FONT_SIZE): number {
  const key = size === FONT_SIZE ? text : `${size}|${text}`;
  const hit = measureCache.get(key);
  if (hit !== undefined) return hit;
  measureCtx ??= document.createElement("canvas").getContext("2d");
  if (measureSize !== size) { measureCtx!.font = `${size}px ${FONT_FAMILY}`; measureSize = size; }
  const w = measureCtx!.measureText(text).width;
  if (measureCache.size >= 4000) measureCache.clear();
  measureCache.set(key, w);
  return w;
}

// 黑体类（笔画粗细均匀），不用宋体：宋体的横很细，放大后加上阴影在浅色地面上看起来像重影
export const FONT_FAMILY = `"Microsoft YaHei", "PingFang SC", "Hiragino Sans GB", "Noto Sans CJK SC", "Source Han Sans SC", "WenQuanYi Micro Hei", sans-serif`;

/**
 * 画布的像素数跟着它在屏幕上的实际像素数走（CSS 大小 × devicePixelRatio，ResizeObserver 的 device-pixel-content-box，
 * 浏览器不支持时用 contentRect × devicePixelRatio），放大、缩小、高分屏都按实际像素画，不让浏览器拉伸 800×600 的画布。
 * 尺寸用 ResizeObserver 记下，避免每帧读布局；有上限（显卡纹理与 2D 画布每帧清屏重画的开销），超过就由浏览器再缩放。
 */
const deviceSize = new WeakMap<HTMLCanvasElement, [number, number]>();
function trackDeviceSize(canvas: HTMLCanvasElement, maxW: number, maxH: number): [number, number] {
  if (!deviceSize.has(canvas)) {
    deviceSize.set(canvas, [800, 600]);
    const set = (w: number, h: number) => deviceSize.set(canvas, [Math.max(1, Math.min(maxW, Math.round(w))), Math.max(1, Math.min(maxH, Math.round(h)))]);
    const ro = new ResizeObserver(([e]) => {
      const d = e.devicePixelContentBoxSize?.[0];
      if (d) set(d.inlineSize, d.blockSize);
      else set(e.contentRect.width * devicePixelRatio, e.contentRect.height * devicePixelRatio);
    });
    try { ro.observe(canvas, { box: "device-pixel-content-box" }); } catch { ro.observe(canvas); }
  }
  return deviceSize.get(canvas)!;
}

/** WebGL 画布：场景在 Renderer 里按 800×600 画，再放大到这个大小 */
export function fitView(canvas: HTMLCanvasElement) {
  const [w, h] = trackDeviceSize(canvas, 4096, 3072);
  if (canvas.width !== w || canvas.height !== h) { canvas.width = w; canvas.height = h; }
}

/** 2D 覆盖层：字与方框按实际像素画（800×600 的字被拉大后，字和 1 像素的黑色阴影会糊成重影），逻辑座标仍是 800×600 */
export function fitOverlay(canvas: HTMLCanvasElement, ctx: CanvasRenderingContext2D) {
  const [w, h] = trackDeviceSize(canvas, 4096, 3072);
  if (canvas.width !== w || canvas.height !== h) { canvas.width = w; canvas.height = h; }
  const kx = canvas.width / sceneWidth;
  ctx.setTransform(kx, 0, 0, canvas.height / 600, sceneInset() * kx, 0);
}

/** 把界面的文字与方框画到 2D 覆盖层。原版是字右下错开 1 像素的黑影；放大后错开的黑影在浅色背景上看起来像重影，
 * 这里改成一圈贴着字的深色描边（四周一样粗），字形不偏、浅色地面上也清楚 */
export function drawOverlay(ctx: CanvasRenderingContext2D, ui: Ui) {
  ctx.imageSmoothingEnabled = false;
  for (const p of ui.pics) {
    if (p.scale === undefined) ctx.drawImage(p.canvas, p.x, p.y);
    else ctx.drawImage(p.canvas, p.x, p.y, p.canvas.width * p.scale, p.canvas.height * p.scale);
  }
  for (const b of ui.boxes) {
    if (b.fill) { ctx.fillStyle = b.color; ctx.fillRect(b.x1, b.y1, b.x2 - b.x1, b.y2 - b.y1); }
    else { ctx.strokeStyle = b.color; ctx.lineWidth = 1; ctx.strokeRect(b.x1 + 0.5, b.y1 + 0.5, b.x2 - b.x1 - 1, b.y2 - b.y1 - 1); }
  }
  // 字的位置：原版是宋体（半角 7 像素、全角 14 像素等宽，字身贴着 y 往下 14 像素），界面的数字靠 padStart 补空格对齐。
  // 换成黑体后宽度不等宽、字身也偏低，所以：垂直用字身中线（y + 字高/2）对齐；前后补了空格的字串，
  // 按宋体等宽时那段字的中点放（数字栏、选单项目才对得齐），其余照原样
  ctx.textBaseline = "middle";
  ctx.lineJoin = "round";
  ctx.miterLimit = 2;
  ctx.lineWidth = 2.5;
  ctx.strokeStyle = "rgba(0,0,0,0.8)";
  let lastSize = -1, lastWeight = -1;
  let lastAlign: CanvasTextAlign | "" = "";
  for (const t of ui.texts) {
    const size = t.size ?? FONT_SIZE;
    const weight = t.weight ?? 400;
    if (size !== lastSize || weight !== lastWeight) { ctx.font = `${weight} ${size}px ${FONT_FAMILY}`; lastSize = size; lastWeight = weight; }
    ctx.lineWidth = t.strokeWidth ?? 2.5;
    let x = t.x, text = t.text, align = t.align ?? "left";
    if (align === "left" && (text.startsWith(" ") || text.endsWith(" "))) {
      const lead = text.length - text.trimStart().length;
      text = text.trim();
      x = t.x + (lead * 7 + monoWidth(text) / 2) * size / 14;
      align = "center";
    }
    const y = t.y + size / 2 + 0.5;
    if (align !== lastAlign) { ctx.textAlign = align; lastAlign = align; }
    ctx.strokeText(text, x, y);
    ctx.fillStyle = t.color;
    ctx.fillText(text, x, y);
  }
}

/** 画布在它父元素里的位置（CSS 像素）与缩放（逻辑座标 1 = k 个 CSS 像素） */
interface CanvasPlace { left: number; top: number; k: number; }
function canvasPlace(canvas: HTMLCanvasElement): CanvasPlace {
  const r = canvas.getBoundingClientRect(), p = canvas.parentElement!.getBoundingClientRect();
  const k = r.width / sceneWidth;
  return { left: r.left - p.left + sceneInset() * k, top: r.top - p.top, k };
}

/**
 * 叠在画布上的 HTML 输入框（中文输入法要靠真实的输入框），位置用 800×600 逻辑坐标给出，随画布缩放。
 */
export class InputBox {
  static live = new Set<InputBox>();
  /** 画布大小、位置随窗口变化，每帧重新定位所有输入框：画布只量一次（同一帧几个框共用），位置没变的框不写样式 */
  static layoutAll() {
    let canvas: HTMLCanvasElement | null = null, at: CanvasPlace | null = null;
    for (const b of InputBox.live) {
      if (b.canvas !== canvas) { canvas = b.canvas; at = canvasPlace(canvas); }
      b.place(at!);
    }
  }

  readonly el: HTMLInputElement;
  private canvas: HTMLCanvasElement;
  private rect: [number, number, number, number];
  private placed = ""; // 上次写进样式的位置（没变就不再写，免得每帧改样式让浏览器重排）

  constructor(canvas: HTMLCanvasElement, x: number, y: number, w: number, h: number, opts: { password?: boolean; maxLength?: number } = {}) {
    this.canvas = canvas;
    this.rect = [x, y, w, h];
    const el = document.createElement("input");
    el.type = opts.password ? "password" : "text";
    if (opts.maxLength) el.maxLength = opts.maxLength;
    el.autocomplete = "off";
    el.spellcheck = false;
    Object.assign(el.style, {
      position: "absolute", background: "transparent", border: "0", outline: "none", padding: "0",
      color: FONT.WHITE, fontFamily: FONT_FAMILY, textShadow: "1px 1px 0 #000", caretColor: "#fff",
    });
    canvas.parentElement!.append(el);
    this.el = el;
    this.layout();
    InputBox.live.add(this);
  }

  layout() { this.place(canvasPlace(this.canvas)); }

  private place({ left, top, k }: CanvasPlace) {
    const [x, y, w, h] = this.rect;
    const key = `${left}|${top}|${k}`;
    if (key === this.placed) return;
    this.placed = key;
    Object.assign(this.el.style, {
      left: `${left + x * k}px`, top: `${top + y * k}px`,
      width: `${w * k}px`, height: `${h * k}px`, lineHeight: `${h * k}px`, fontSize: `${FONT_SIZE * k}px`,
    });
  }

  get value() { return this.el.value; }
  set value(v: string) { this.el.value = v; }
  focus() { this.el.focus(); }
  remove() { this.el.remove(); InputBox.live.delete(this); }
}

/** 一个字在原版（GBK）里占几个字节：ASCII 1，其余（中文、全角，0x80 以上的符号在 GBK 里也是双字节）2 */
const charBytes = (ch: string) => ch.charCodeAt(0) < 0x80 ? 1 : 2;
/** 字串的 GBK 字节数（原版字串长度、栏宽都按字节算） */
export function byteLen(s: string): number { let n = 0; for (const ch of s) n += charBytes(ch); return n; }

/**
 * 原版 getStrSplit：先按换行切段，每段再按字节宽折行（每行最多 max 个字节，全角字不切开），最多 lines 行。
 * NPC 对话（40 / 58）、店的说明（38 / 44 / 28）、宠物技能说明（24）、咒术说明（22）都用这个。每段的最后一行即使是空的也留着（空行是排版）。
 */
export function splitBytes(text: string, max: number, lines = Infinity): string[] {
  const out: string[] = [];
  for (const para of text.split("\n")) {
    let line = "", n = 0;
    for (const ch of para) {
      const w = charBytes(ch);
      if (n + w > max) { out.push(line); line = ""; n = 0; }
      line += ch; n += w;
    }
    out.push(line);
    if (out.length >= lines) break;
  }
  return out.slice(0, lines);
}

/** NPC 窗口按钮位元 0..5 的字（login.cpp btnTitle）：OK、CANCEL、YES、NO、上一页、下一页 */
export const NPC_BTN = ["确  定", "取  消", "确  定", "取  消", "上一页", "下一页"];
/**
 * NPC 窗口（serverWindowType0 / 1 / 2）底部的按钮列：窗口有的按钮位元由左到右在 cols 格宽里均分（最多 4 个），字的 y 是 y。
 * 回传这一帧按下的按钮位元值（1 << 位元），没按回传 0。label 可以换掉某个位元的字（选单第一页的「上一页」改「返回」）
 */
export function npcButtons(ui: Ui, x: number, y: number, cols: number, buttons: number, id: string, label: (bit: number) => string = (b) => NPC_BTN[b]): number {
  const bits = [0, 1, 2, 3, 4, 5].filter((i) => buttons & (1 << i)).slice(0, 4);
  const bw = cols * 64 / (bits.length + 1);
  let hit = 0;
  bits.forEach((bit, k) => { if (ui.text(x + bw * (k + 1) - 27, y, label(bit), FONT.YELLOW, `${id}${bit}`)) hit = 1 << bit; });
  return hit;
}

/** 转生次数的大写写法（壹转、贰转……陆转）；没转生回空字串 */
export function transUpper(trans: number): string {
  const n = Math.max(0, Math.min(6, trans | 0));
  return n > 0 ? `${"壹贰叁肆伍陆"[n - 1]}转` : "";
}

/**
 * 画面最下面那一行写人物的字（2026-11-28 用户定）：「家族」名字 贰转 125级 骑宠名。
 * 只写这些：不写血、气，也不写骑宠的等级；没有家族、没转生、没骑宠的那一段就不写。
 */
export function statusLineText(o: { family?: string; name: string; trans: number; level: number; ride?: string }): string {
  return [o.family ? `「${o.family}」${o.name}` : o.name, transUpper(o.trans), o.level > 0 ? `${o.level}级` : "", o.ride ?? ""].filter(Boolean).join(" ");
}
