// H5 客户端入口。登录前的画面在 screens.ts，游戏画面在这里（FieldScreen）。

import { Assets } from "./assets.ts";
import { petStillCanvas } from "./petsprite.ts";
import { Sound, setSfx } from "./audio.ts";
import { MAP_BGM } from "./soundtable.ts";
import { Connection, trafficRates } from "./net.ts";
import { Field, MIND_KEEP, MOVE, dirTo, transColor, type Label } from "./field.ts";
import { Renderer } from "./renderer.ts";
import { LineScreen, CharSelectScreen, LoginScreen, type App, type Screen, CG } from "./screens.ts";
import { FONT, FONT_FAMILY, FONT_SIZE, HIDE_POST25_UI, InputBox, Mouse, NPC_BTN, Ui, coveredBy, drawOverlay, fitOverlay, fitView, measure, npcButtons, splitBytes, statusLineText, type Rect } from "./ui.ts";
import { FONT_PAL, Menus, chatPhrase, saveSettings, settings } from "./menus.ts";
import { ACTION_KEYS } from "./actions.ts";
import { ETC, FieldPanel } from "./fieldpanel.ts";
import { TileColors } from "./worldmap.ts";
import { BattleScreen } from "./battle.ts";
import { Shop } from "./shop.ts";
import { PetSkillShop, drawPetSelect } from "./petshop.ts";
import { battleItemsLine, chatMsgVisible } from "./battlereward.ts";
import { isBountyShout, shoutMs } from "./shout.ts";
import { wrapText } from "./questlist.ts";
import { PsWindow } from "./pswindow.ts";
import { loadAi } from "./ai.ts";
import { AiMemory } from "./aismart.ts";
import { AssaPanel } from "./assa.ts";
import { bgSetInterval, bgWorkerActive } from "./bgtimer.ts";
import type { C2S, CharSummary, PartyMember, QuestEntry, S2CBattleEnd, S2CBattleSquad, S2CFamilyStatus, S2CInventory, S2CNpcWindow, S2CPets, S2CStatus, S2CStatusSync, ServerGroup } from "./proto.gen.ts";

const params = new URLSearchParams(location.search);
const ASSETS = params.get("assets") ?? "/assets/";
// 连到别的服务端只给调试用（?debug&ws=…）：不然一条带 ?ws= 的网址就能把账号密码送到别人的服务器
const WS_URL = (params.has("debug") ? params.get("ws") : null) ?? `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/ws`;


const canvas = document.getElementById("view") as HTMLCanvasElement;
const overlay = document.getElementById("overlay") as HTMLCanvasElement;
const ctx2d = overlay.getContext("2d")!;
const renderer = new Renderer(canvas);

// 畫布外部的故障提示：即使 WebGL 畫布停止繪製，也能看見錯誤原因。
const runtimeFault = document.createElement("div");
runtimeFault.id = "sa-runtime-fault";
runtimeFault.style.cssText = "display:none;position:fixed;left:8px;right:8px;top:8px;z-index:2147483647;padding:10px 12px;background:#7f1d1d;color:#fff;font:14px/1.45 system-ui,sans-serif;white-space:pre-wrap;overflow-wrap:anywhere;border:1px solid #fecaca;border-radius:8px;pointer-events:auto";
document.body.appendChild(runtimeFault);
function showRuntimeFault(message: string) {
  runtimeFault.textContent = message;
  runtimeFault.style.display = "block";
}
canvas.addEventListener("webglcontextlost", () => {
  showRuntimeFault("遊戲 WebGL 畫面上下文已遺失。此版本沒有完整重建 GPU 紋理的流程，請重新載入頁面；此提示用來確認是否為 GPU/畫布層故障。");
});
canvas.addEventListener("webglcontextrestored", () => {
  showRuntimeFault("WebGL 上下文已恢復，但遊戲紋理與緩衝尚未重建。請重新載入頁面。");
});
const assets = new Assets(ASSETS, renderer);
const audio = new Sound(ASSETS, () => settings); // 声音（audio.ts）
setSfx((no, x) => audio.se(no, x));
// 界面音效：这一帧放过开关窗口 / 错误等的声音，就不再放点击声 217（原版每个按钮只放一个声音）
let uiSeFrame = false, openPrev = 0;
function uiSe(no: number) { audio.se(no); uiSeFrame = true; }

// 战斗的背景音乐（battleproc.cpp BATTLE_SUBPROC_INIT）：头目 / 事件 / 决斗 6（伊甸 13，8519 楼 14），一般 5（伊甸 12）；
// 泪之海那几层一律 24。伊甸是指被打断的地图音乐是 15..21。
const TEAR_FLOORS = [817, 8007, 8101, 8100, 8027, 8028, 8029, 8015, 8113, 8114];
/** 战斗类的曲子（battleBgm 会选到的与抓宠的 BGM 0）：不能当成"地图音乐"记下来 */
const BATTLE_BGMS = new Set([0, 5, 6, 12, 13, 14, 24]);
/** 最近一次真正在地图上播的背景音乐。原地遇敌连续开战时，上一场的战斗音乐还在淡出，不能拿 audio.currentBgm 当地图音乐 */
let lastFieldBgm = -1;

function battleBgm(boss: boolean, floor: number, fieldBgm: number): number {
  const eden = fieldBgm >= 15 && fieldBgm <= 21;
  if (TEAR_FLOORS.includes(floor)) return 24;
  if (boss) return floor === 8519 ? 14 : eden ? 13 : 6;
  return eden ? 12 : 5;
}
const mouse = new Mouse();
mouse.attach(canvas);
const ui = new Ui(assets, mouse);

// ---------------------------------------------------------------------------
// 游戏内时间与昼夜调色板（handletime.cpp）：一个 SA 日 = 5400 秒，分 1024「时」；
// 早晨 (700,930]、傍晚 (200,300]、夜晚 (300,700]，其余为白天，对应 0..3 号调色板；切换时用 3600 帧渐变。

const SA_ERA = 912766409 + 5400, SA_DAY = 5400;
let serverTimeAt = { server: Math.floor(Date.now() / 1000), local: performance.now() };
function saHour(now: number): number {
  const secs = serverTimeAt.server + (now - serverTimeAt.local) / 1000 - SA_ERA;
  return Math.floor(((secs % SA_DAY) + SA_DAY) % SA_DAY * 1024 / SA_DAY);
}
function timeZone(hour: number): number {
  if (700 < hour && hour <= 930) return 3;   // 早晨
  if (200 < hour && hour <= 300) return 1;   // 傍晚
  if (300 < hour && hour <= 700) return 2;   // 夜晚
  return 0;                                   // 白天
}
const PAL_CHANGE_MS = 3600 * (1000 / 60);
const pal = { from: 0, to: 0, at: -1e9, fixed: false };
function updatePalette(now: number, floorPalette: number) {
  const target = floorPalette >= 0 ? floorPalette : timeZone(saHour(now));
  // 进出固定调色板的楼层（房间）都直接切换：出房间时外面本来就是晚上，不能先亮一下再慢慢变暗；只有户外的昼夜交替才渐变
  const fixed = floorPalette >= 0;
  if (target !== pal.to) { pal.from = pal.to; pal.to = target; pal.at = fixed || pal.fixed ? -1e9 : now; }
  pal.fixed = fixed;
  const t = Math.min(1, (now - pal.at) / PAL_CHANGE_MS);
  renderer.paletteA = pal.from; renderer.paletteB = pal.to; renderer.paletteMix = t;
}

// ---------------------------------------------------------------------------
// 模态窗口：commonMsgWin（宽度随文字、居中、黄色ＯＫ）与 commonYesNoWindow

type Modal = { kind: "msg"; lines: string[]; then?: () => void } | { kind: "yesno"; text: string; then: (yes: boolean) => void }
  | { kind: "npc"; win: S2CNpcWindow; lines: string[] } | { kind: "shop" } | { kind: "petskill" } | { kind: "ps" };
let modal: Modal | null = null;

// 道具店（shop.ts）：回传照 NPC 窗口的 NpcWindowReply，data 是原版的字串
const BAG_SLOTS = 15, EQUIP_SLOTS = 9;
addEventListener("pagehide", (e) => { field?.saveSeen(); if (!e.persisted) renderer.dispose(); }); // 真的关掉页面时交还显存
const petSkillShop = new PetSkillShop();
// 随身寄放与银行（pswindow.ts）：回传照 NPC 窗口的 NpcWindowReply（npc 0）
const psWindow = new PsWindow({
  canvas,
  reply: (win, button, data) => app.net?.send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button, data }),
  gold: () => inventory.gold,
});
const shop = new Shop({
  reply: (win, data) => app.net?.send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button: 0, data }),
  gold: () => inventory.gold,
  level: () => selfStatus?.level ?? 1,
  freeSlots: () => BAG_SLOTS - inventory.items.filter((it) => it.slot >= EQUIP_SLOTS).length,
  vouchers: () => selfStatus?.vouchers ?? 0,
});

/** 送给服务端（还没连上就不送） */
const send = (m: C2S) => app.net?.send(m);
/** 斜杠指令（/eo、/qwarp、/clone、/storage…）：走附近频道、不带颜色 */
const sendCmd = (text: string) => send({ t: "Chat", channel: "near", text, color: 0, area: 0 });
/** 地图上的动作，菜单（MenuHost）与 ASSA 外挂（AssaHost）共用同一份 */
const act = {
  itemMove: (from: number, to: number) => send({ t: "ItemMove", from, to }),
  itemUse: (slot: number, target: number) => send({ t: "ItemUse", slot, target }),
  magicUse: (slot: number, target: number) => send({ t: "MagicUse", slot, target }),
  statUp: (stat: number) => send({ t: "StatUp", stat }),
  petState: (slot: number, state: string) => send({ t: "PetState", slot, state }),
  petRename: (slot: number, name: string) => send({ t: "PetRename", slot, name }),
  petRide: (slot: number) => send({ t: "PetRide", slot }),
  petSkillUse: (pet: number, skill: number, data: string) => send({ t: "PetSkillUse", pet, skill, data }),
  returnHome: () => send({ t: "ReturnHome" }),
};
/** 自动战斗开关（PageUp / PageDown、战斗画面的钮、ASSA 面板共用）：say 时在聊天栏说一句；外挂面板要不要重画由呼叫的人决定 */
function setAutoBattle(on: boolean, say = false) {
  settings.autoBattle = on;
  saveSettings();
  if (say) chat(on ? "自动战斗开启！" : "自动战斗关闭！", FONT.YELLOW);
}

function wrap(text: string, max = 36): string[] {
  const out: string[] = [];
  for (const para of text.split(/\n/)) {
    let line = "";
    for (const ch of para) {
      if (measure(line + ch) > max * 7) { out.push(line); line = ""; }
      line += ch;
    }
    out.push(line);
  }
  return out;
}

/** 头顶气泡折好的行与宽度：同一句话说着的几秒内每帧都要画，折一次就记下来（句子换了很多就整个清掉） */
const bubbleCache = new Map<string, { lines: string[]; w: number }>();
function bubble(text: string): { lines: string[]; w: number } {
  let b = bubbleCache.get(text);
  if (!b) {
    const lines = wrap(text, 32).slice(0, 4);
    b = { lines, w: Math.max(...lines.map((t) => measure(t))) + 12 };
    if (bubbleCache.size >= 200) bubbleCache.clear();
    bubbleCache.set(text, b);
  }
  return b;
}

function drawModal() {
  // 输入框是 DOM 元素：窗口关掉（或换成别的窗口）就拿掉
  if (npcInput && !(modal?.kind === "npc" && (modal.win.kind === "wideinput" || modal.win.kind === "input"))) { npcInput.remove(); npcInput = null; }
  if (psWindow.open && modal?.kind !== "ps") psWindow.close(); // 换成别的窗口：拿掉随身银行的金额输入框
  if (!modal) return;
  ui.hitBox(0, 0, 800, 600, "modal-block", false); // 挡住下面画面的点击
  ui.beginModalLayer(); // 弹出层盖在下面的窗口上：被盖住的那部分字、框不再穿透（ui.ts modalMark）
  if (modal.kind === "msg") {
    const width = Math.max(...modal.lines.map((l) => measure(l)), measure("ＯＫ"));
    const w = Math.floor(width / 64) + 2, h = Math.max(2, Math.ceil((modal.lines.length * 30 + 40) / 48));
    const x = Math.floor((800 - w * 64) / 2), y = Math.floor((600 - h * 48) / 2);
    ui.window(x, y, w, h);
    modal.lines.forEach((l, j) => ui.text(x + (w * 64 - measure(l)) / 2, y + j * 30 + 30, l, FONT.WHITE));
    const okY = y + modal.lines.length * 30 + 26;
    if (ui.textButton(x + (w * 64 - measure("ＯＫ")) / 2, okY, "ＯＫ", FONT.YELLOW, "modal-ok") || keyPressed.has("Enter")) {
      const then = modal.then; modal = null; then?.();
    }
  } else if (modal.kind === "npc") {
    drawNpcWindow(modal.win, modal.lines);
  } else if (modal.kind === "shop") {
    shop.draw(ui, keyPressed.has("Escape"));
    if (!shop.open) modal = null;
  } else if (modal.kind === "ps") {
    psWindow.draw(ui, keyPressed.has("Escape"));
    if (!psWindow.open) modal = null;
  } else if (modal.kind === "petskill") {
    const w = petSkillShop.win!;
    petSkillShop.draw(ui, keyPressed.has("Escape"), inventory.gold, pets?.pets ?? [],
      (data) => app.net?.send({ t: "NpcWindowReply", id: w.id, seq: w.seq, button: 0, data }));
    if (!petSkillShop.open) modal = null;
  } else {
    ui.image(CG.COMMON_WIN_YORO, 400, 300);
    ui.text(400 - measure(modal.text) / 2, 260, modal.text, FONT.WHITE);
    const yes = ui.button(CG.COMMON_YES_BTN, 400, 300, "modal-yes"), no = ui.button(CG.COMMON_NO_BTN, 400, 300, "modal-no");
    if (yes || no) { const then = modal.then; modal = null; then(yes); }
  }
  ui.endModalLayer();
}

/**
 * NPC 对话窗口（login.cpp serverWindowType0 / serverWindowType1），7×5 格居中：
 *   message：每行 20 像素，最多 8 行；select：每行 21 像素，第 selStartLine（没写时为 1）行起可点，回传第几个可选行（从 1 起）
 *   按钮依位元由左到右均分：OK「确  定」、CANCEL「取  消」、YES「确  定」、NO「取  消」；Esc 关闭（选单回传取消）
 */
// 文字照原版 getStrSplit 切行（ui.ts splitBytes：按换行切开，每行最多 40 个半角宽，全角字算 2），底下的按钮列是 ui.ts npcButtons
/**
 * 文字加输入行（serverWindowType0 mode 1）：input 是 WINDOW_MESSAGETYPE_MESSAGEANDLINEINPUT（7×5 格、每行 40 个半角宽，猜谜写答案），
 * wideinput 是 WIDEMESSAGEANDLINEINPUT（9×9 格、每行 58 个半角宽，传言板）。行距 20，可显示行数 = (高 − 56) ÷ 20，
 * 最后一行放按钮、倒数第二行放输入框；回传的 data 是输入的文字，输入框里按 Enter 等于按"确定"。
 */
let npcInput: InputBox | null = null;
function drawInputWindow(win: S2CNpcWindow, text: string) {
  const wide = win.kind === "wideinput";
  const W = wide ? 9 : 7, H = wide ? 9 : 5, len = wide ? 58 : 40, x = (800 - W * 64) / 2, y = (600 - H * 48) / 2;
  const total = Math.floor((H * 48 - 56) / 20), step = Math.floor((H * 48 - 56) / total), top = (H * 48 - total * 20) / 2;
  const tx = x + (W * 64 - len * 9) / 2, lineY = (i: number) => y + step * i + top;
  ui.window(x, y, W, H, "npc-win");
  const reply = (button: number) => {
    const data = npcInput?.value ?? "";
    modal = null;
    app.net?.send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button, data });
  };
  if (!npcInput) {
    npcInput = new InputBox(canvas, tx, lineY(total - 2), len * 9, 16, { maxLength: len });
    npcInput.el.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && win.buttons & 1) { e.stopPropagation(); reply(1); }
    });
    setTimeout(() => npcInput?.focus(), 0);
  }
  splitBytes(text, len, total - 2).forEach((l, i) => { if (l) ui.text(tx, lineY(i), l, FONT.WHITE); });
  const btn = npcButtons(ui, x, lineY(total - 1) + 8, W, win.buttons, "npc-btn");
  if (btn) reply(btn);
  if (keyPressed.has("Escape") && modal) modal = null;
}

/** WIDEMESSAGE（9×9 格、每行 58 个半角宽，强者表）：文字从上往下，最后一行放按钮 */
function drawWideWindow(win: S2CNpcWindow) {
  const W = 9, H = 9, len = 58, x = (800 - W * 64) / 2, y = (600 - H * 48) / 2;
  const total = Math.floor((H * 48 - 56) / 20), top = (H * 48 - total * 20) / 2, tx = x + (W * 64 - len * 9) / 2;
  ui.window(x, y, W, H, "npc-win");
  splitBytes(win.text, len, total - 1).forEach((l, i) => { if (l) ui.text(tx, y + top + 20 * i, l, FONT.WHITE); });
  const btn = npcButtons(ui, x, y + top + 20 * (total - 1) + 8, W, win.buttons, "npc-btn");
  if (btn) { modal = null; send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button: btn, data: "" }); }
  if (keyPressed.has("Escape") && modal) modal = null;
}

function drawNpcWindow(win: S2CNpcWindow, lines: string[]) {
  if (win.kind === "wideinput" || win.kind === "input") { drawInputWindow(win, win.text); return; }
  if (win.kind === "widemessage") { drawWideWindow(win); return; }
  if (win.kind === "petselect") {
    // 宠物店选宠物（serverWindowType2）：Esc 关掉不回传
    drawPetSelect(ui, win, pets?.pets ?? [], (button, data) => {
      modal = null;
      if (button >= 0) app.net?.send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button, data });
    }, keyPressed.has("Escape"));
    return;
  }
  const W = 7, H = 5, x = (800 - W * 64) / 2, y = (600 - H * 48) / 2;
  ui.window(x, y, W, H, "npc-win");
  const reply = (button: number, data = "") => {
    modal = null;
    app.net?.send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button, data });
  };
  let start = 1, body = lines;
  if (win.kind === "select" && /^[0-7]$/.test(lines[0] ?? "")) { start = Number(lines[0]); body = lines.slice(1); }
  if (win.kind === "select") {
    body.slice(0, 10).forEach((l, i) => {
      if (!l) return;
      ui.text(x + 44, y + 21 + i * 21, l, FONT.WHITE);
      if (i >= start && ui.hitBox(x + 41, y + 18 + i * 21, x + 41 + 366, y + 18 + i * 21 + 20, `npc-sel${i}`) && ui.clicked(`npc-sel${i}`)) reply(0, String(i - start + 1));
    });
  } else {
    body.slice(0, 8).forEach((l, i) => { if (l) ui.text(x + 44, y + 30 + i * 20, l, FONT.WHITE); });
  }
  const btnText = (bit: number) => {
    if (bit === 4 && win.kind === "select") {
      const hdr = body[0] ?? "";
      const m = /\((\d+)\/\d+\)\s*$/.exec(hdr);
      if (!m || Number(m[1]) <= 1) return "返  回";
      return "上一页";
    }
    return NPC_BTN[bit];
  };
  const btn = npcButtons(ui, x, y + (win.kind === "select" ? 196 : 198), W, win.buttons, "npc-btn", btnText);
  if (btn) reply(btn);
  if (keyPressed.has("Escape") && modal) { if (win.kind === "select") reply(2); else modal = null; }
}

// ---------------------------------------------------------------------------

const app: App = {
  ui, canvas, net: null,
  groups: [] as ServerGroup[], lineName: "", chars: [] as CharSummary[], maxChars: 2,
  async connect() {
    if (app.net) return app.net;
    const c = new Connection(WS_URL);
    if (params.has("debug")) c.log = (d, m) => console.debug(d, m);
    c.onClose = (reason) => {
      if (app.net !== c) return;
      app.net = null;
      resetSessionState();
      app.go(new LoginScreen(app));
      app.message(`与服务器的连接中断：${reason}`);
      reloadIfStale();
    };
    c.on("Error", (m) => { if (m.code !== "rate") app.message(m.message); });
    c.on("CharListResult", (m) => { app.chars = m.chars; app.maxChars = m.maxChars; });
    c.on("EnterFloor", (m) => {
      floorEntry++;
      // 換樓層時若戰鬥仍在進行（例如被打飛傳送回記錄點），不強行中斷戰鬥演出。
      // 地圖資訊已在背景更新，待戰鬥畫面自然播放完畢後由 finish 切回地圖，避免狀態殘留。
      const hadFloor = lastEnteredFloor >= 0 && lastEnteredFloor !== m.floor;
      lastEnteredFloor = m.floor;
      // 服务端每次传送（placeOnFloor，包括同一张图里的 /qwarp）都会关掉原地遇敌，这边跟着关；
      // 不然同图传送后本地还以为开着，脚本的 eo 就不会再送 /eo on，人站着不遇敌
      if (stayEncount) { stayEncount = false; stayFloor = -1; assaPanel.render(); }
      if (hadFloor && !battle) {
        warpFadeAt = performance.now();
        audio.se(204); // 原版切图没有音效（204 在原版是宠物展示窗用的音）；这个切图音是用户 2026-11-26 要求加的，选用 204
      }
      if (screen instanceof FieldScreen) screen.onFloorBgm(m.bgm ?? 0, hadFloor);
      const wasLoggedOut = !(screen instanceof FieldScreen) && !battle;
      if (!battle && !(screen instanceof FieldScreen)) {
        const fs = new FieldScreen();
        fs.onFloorBgm(m.bgm ?? 0, true);
        app.go(fs);
        if (pendingBattleStart && field) { // 进地图前就收到的战斗：现在补开
          const nxt = pendingBattleStart;
          pendingBattleStart = null;
          startBattleScreenRef?.(nxt);
        }
      }
      if (wasLoggedOut) assaPanel.onReconnect();
      chat(`来到了${m.name}。`, FONT.GREEN);
    });
    c.on("QuestLog", (m) => { questLog = m.quests ?? []; questAvail = m.available ?? []; questCatalog = m.catalog ?? []; questEra = { now: m.eraNow ?? "", goal: m.eraGoal ?? "", state: m.eraState ?? "" }; if (screen instanceof FieldScreen) screen.setQuests(questLog); });
    // 玩家发言用发言者在聊天设定里选的颜色（原版 TK 协议带 color）
    // 没有发言者的是系统文字（原版 CHAR_talkToCli(..., -1, ...)，如"交出某某。"），只显示内容
    c.on("ChatMsg", (m) => {
      if (m.channel === "reward") { if (chatMsgVisible(settings.showExp, m.channel)) chat(m.text, FONT_PAL[m.color] ?? FONT.WHITE); return; } // 战斗奖励（点券彩蛋）：跟 ESC「战斗奖励」开关
      assaPanel.onChat(m.from, m.text);
      if (isBountyShout(m)) showShout(m.text); // 悬赏官的全服喊话：聊天栏照旧记一笔，另外在画面上方停几秒（shout.ts）
      if (!m.from) { const tell = /^(.+?)告诉你：/.exec(m.text); if (tell) lastTell = tell[1]; } // 密语：记住对方，Ctrl+R 回话
      chat(m.from ? `${m.channel === "world" ? "[世界]" : m.channel === "family" ? "[族]" : ""}${m.from}：${m.text}` : m.text, FONT_PAL[m.color] ?? FONT.WHITE);
    });
    // 资料同步（正式讯息，不进聊天栏）：状态总览、纪元、图鉴、原地遇敌开关
    // 战斗演出期间 screen 不是 FieldScreen，需同时缓存并送达 activeMenus，避免晋级 EraSync / StatusSync 丢失
    c.on("StatusSync", (m) => {
      lastStatusSync = m;
      if (m.era >= 1 && m.era <= 8) lastEraSync = m.era;
      activeMenus?.onStatusSync(m);
      assaPanel.onStatusSync(m);
    });
    c.on("EraSync", (m) => {
      if (m.era >= 1 && m.era <= 8) lastEraSync = m.era;
      activeMenus?.onEraSync(m.era);
      assaPanel.onEraSync(m.era);
    });
    c.on("PetDex", (m) => assaPanel.onPetDex(m));
    c.on("StayEncount", (m) => {
      stayEncount = m.on;
      stayFloor = m.on ? (field?.floor ?? -1) : -1;
      assaPanel.render();
    });

    // 家族（lssproto_FM_recv 与 F 状态）
    const familyWnd = () => screen instanceof FieldScreen ? screen.menus.family : null;
    c.on("FamilyMsg", (m) => familyWnd()?.onMsg(m.text));
    c.on("FamilyStatus", (m) => {
      familyStatus = m;
      if (field?.self) field.self.family = m.index > 0 ? m.name : "";
      const w = familyWnd(); if (w) w.status = m;
    });
    c.on("Status", (m) => {
      selfStatus = m;
      if (field?.self) { field.self.level = m.level; field.self.trans = m.trans; }
    });
    c.on("Inventory", (m) => { inventory = m; if (screen instanceof FieldScreen) screen.setInventory(m); });
    // 服务端 /petpool 回的寄放栏宠物清单（行动脚本的 petpool / poolvar 读）：每行「序号|名字|等级|体|腕|耐|敏|自订的名字|等级上限」
    c.on("PetPool", (m) => {
      poolPets = (m.rows ?? []).map((r) => r.split("|")).filter((f) => f.length >= 7)
        .map((f) => ({ pool: Number(f[0]), name: f[1], level: Number(f[2]), alloc: f.slice(3, 7).map(Number), custom: f[7] ?? "", limit: Number(f[8] ?? 0) || 0 }));
    });
    c.on("Pets", (m) => { pets = m; if (screen instanceof FieldScreen) screen.setPets(m); assaPanel.onPetsUpdate(m.pets ?? []); });
    c.on("PetSkillResult", (m) => { if (screen instanceof FieldScreen) screen.menus.items.mixResult(m.ok); });
    c.on("Flags", (m) => { etcFlag = m.flags; });
    // lssproto_PR_recv：离开（或被解散）时清掉队伍
    c.on("PartyResult", (m) => { if (m.request === 0 && m.ok) clearParty(); });
    // "N" 字串：空位清掉，只剩一个人时队伍没了
    c.on("PartyMember", (m) => {
      party[m.slot] = m.used ? m : null;
      if (!m.used && party.filter((p) => p).length <= 1) clearParty(); // 空位时才算剩几个人（kubun == 0）
      if (field) field.follower = partyActive() && party[0]?.id !== field.self?.id;
    });
    c.on("HelpFlag", (m) => battle?.setHelp(m.on));
    // 决斗结束（RD）：回到地图后显示 DP 结果
    c.on("DuelResult", (m) => { pendingDuel = m; });
    // 交易（lssproto_TD_recv）
    const tradeWnd = () => screen instanceof FieldScreen ? screen.menus.trade : null;
    c.on("TradeOpen", (m) => { if (screen instanceof FieldScreen) screen.menus.openTrade(m.name); });
    c.on("TradeItem", (m) => { if (m.items[0]) tradeWnd()?.partnerItem(m.count, m.items[0]); });
    c.on("TradeGold", (m) => tradeWnd()?.partnerGold(m.amount));
    c.on("TradePet", (m) => { if (m.pets[0]) tradeWnd()?.partnerPet(m.pets[0]); });
    c.on("TradeState", (m) => tradeWnd()?.partnerState(m.state));
    c.on("TradeClose", () => tradeWnd()?.close());
    c.on("BattleJoin", (m) => { battle?.join(m); assaPanel.onBattleJoin(m); });
    // 战斗：遇敌时切到战斗画面，打完回到原来的地图画面；若上一场视觉战斗仍在收尾，先排队不丢包！
    const startBattleScreen = (m: import("./proto.gen.ts").S2CBattleStart) => {
      // 还没进到地图画面（断线重登时服务端先送了还在打的那场战斗）：先排队，进地图后马上补开，不然人物一直卡在战斗中
      if (!field || !(screen instanceof FieldScreen)) {
        pendingBattleStart = m;
        return;
      }
      // 连续快速战斗：上一场仍在等最短停留时提前收到新 BattleStart，先同步跑完它的收尾钩子（丢肉 / 血线停 EO / 补血链），再开新战斗
      if (battle) {
        if (!battle.flushQuickEnd()) {
          battle = null;
          assaPanel.onBattleVisualFinish();
        }
      }
      const back = screen;
      field.target = null;
      // 快速战斗：留在地图画面、音乐不换，BattleScreen 只在背后跑（quickFrame）
      const quick = settings.quickBattle && !m.watch && !m.pvp; // 观战一定看画面；玩家决斗（PK）也一定看画面，不走快速战斗
      // 非快速战斗：关闭可能浮在画布上的 NPC / 随身窗口 DOM 输入框，并通知服务端暂缓原地遇敌
      if (!quick) {
        if (npcInput) { npcInput.remove(); npcInput = null; }
        psWindow.close();
        app.net?.send({ t: "Chat", channel: "near", text: "/eo_hold", color: 0, area: 0 });
      }
      assaPanel.onBattleStart(m, quick);
      // 遇敌：SE 215，地图音乐马上停（不淡出），记下来打完再从头播；环境音停掉
      const cur = audio.currentBgm;
      if (cur >= 0 && !BATTLE_BGMS.has(cur)) lastFieldBgm = cur;
      const fieldBgm = lastFieldBgm >= 0 ? lastFieldBgm : cur, bgm = battleBgm(m.pvp || m.event, field.floor, fieldBgm);
      if (!quick) {
        audio.se(215);
        audio.ambientFrame([], 0);
        audio.playBgm(bgm);
      }
      battle = new BattleScreen({
        ui, assets, root: ASSETS,
        send: (kind, target, item = -1) => app.net?.send({ t: "BattleCommand", kind, target, item }),
        sendHelp: (on) => app.net?.send({ t: "BattleHelp", on }),
        // 抓到宠物：放一次 BGM 0，255 帧后战斗音乐从头再播（oft.cpp 8675 / 8732）
        captured: () => { audio.playBgm(0); setTimeout(() => { if (battle) audio.playBgm(bgm); }, 255 * 1000 / 60); },
        sendPet: (skill, target) => app.net?.send({ t: "BattlePetCommand", skill, target }),
        // 手动指挥陪打队友（用户 2026-12-02 定）
        sendSquadCmd: (slot, kind, target, item = -1, turn = 0) => app.net?.send({ t: "BattleSquadCmd", slot, kind, target, item, turn }),
        sendSquadPet: (slot, skill, target, turn = 0) => app.net?.send({ t: "BattleSquadPetCmd", slot, skill, target, turn }),
        sendSquadMode: (manual, autoRest) => app.net?.send({ t: "BattleSquadMode", manual, autoRest }),
        pets: () => pets,
        inventory: () => inventory,
        chat,
        auto: () => settings.autoBattle || quick,
        squadAutoYield: () => settings.autoBattle || quick || assaPanel.isScriptRunning(),
        toggleAuto: () => { setAutoBattle(!settings.autoBattle, true); assaPanel.render(); },
        quick: () => quick,
        quickDelayMs: () => assaPanel.getQuickDelays().attack,
        quickDelays: () => assaPanel.getQuickDelays(),
        names: () => settings.names,
        onActorChange: (slot, act) => assaPanel.onBattleActor(slot, act),
        onEventsShown: (evs) => assaPanel.onBattleEventsShown(evs),
        // 战斗用的就是面板上存的那份设定，不在这里叠任何东西：任务脚本要改打法，改的也是面板上的那几项（assa.ts scriptTouch），没有暗开关
        aiSettings: () => loadAi(selfStatus?.name ?? ""),
        aiMemory: () => aiMemory(selfStatus?.name ?? ""),
        myAtk: () => selfStatus?.atk ?? 10,
        place: () => [field?.floor ?? -1, field?.self?.x ?? 0, field?.self?.y ?? 0],
        finish: (end) => {
          const petDown = battle?.myPetDown() ?? false; // 出战宠这一场倒下了（服务端战后把它的血写成 1，要在这里记下）
          battle = null;
          if (field?.self) {
            field.self.battle = 0;
            field.self.help = false;
          }
          if (field) {
            for (const pm of party) {
              if (!pm) continue;
              const actor = field.actors.get(pm.id);
              if (actor) { actor.battle = 0; actor.help = false; }
            }
          }
          // 画面战斗：补完血才通知服务端开下一场（/eo_resume）；快速战斗由 ASSA 自己视需要停住遇敌
          const resumeEo = !quick ? () => { if (!pendingBattleStart && !battle) app.net?.send({ t: "Chat", channel: "near", text: "/eo_resume", color: 0, area: 0 }); } : undefined;
          // 战斗结束淡出，回到地图后原来的地图音乐从头播（之后照地图记号）
          if (!quick) audio.fadeOutBgm(() => audio.playBgm(fieldBgm));
          if (end && (end.levelUp > 0 || end.pets?.some((p) => p.levelUp > 0))) audio.se(211); // 升级（结果窗口）
          // 自动丢肉只在 ASSA 一处执行（assa.ts onBattleVisualFinish → dropAllMeat，任务道具 flags 64 不丢），这里不再丢第二次
          if (!quick) app.go(back);
          assaPanel.onBattleVisualFinish(resumeEo, petDown);
          if (pendingDuel) { back.showDuelResult(pendingDuel.delta, pendingDuel.dp); pendingDuel = null; }
          else if (end?.result === "win" && !quick) back.showResult(end); // 原版：回到地图后显示战斗结果窗口（快速战斗只写在聊天栏）
          // 若收尾期间已排入下一场战斗，立刻进入避免状态失步
          if (pendingBattleStart) {
            const nxt = pendingBattleStart;
            pendingBattleStart = null;
            startBattleScreen(nxt);
          }
        },
      }, m);
      const b = battle;
      if (pendingSquad) { b.onSquad(pendingSquad); pendingSquad = null; } // 队友资料比战斗画面先到（上一场还在收尾排队）：补给它
      // 战斗画面注册完整 ESC 系统菜单与左下聊天栏叠加层，且 leave 时彻底重置状态
      if (!quick) app.go({
        frame: (now) => {
          if (field) updatePalette(now, field.palette);
          if (!modal && keyPressed.has("Escape")) {
            if (back.menus.systemOpen) {
              back.menus.closeSystem();
              uiSe(203);
            } else if (!b.closeSubMenu()) {
              back.menus.toggleSystem();
              uiSe(202);
            }
          }
          // PageUp / PageDown：战斗中也能切换自动战斗（不说话；开没开看 ESC 菜单或 ASSA 面板）
          if (!modal && (keyPressed.has("PageUp") || keyPressed.has("PageDown"))) { setAutoBattle(!settings.autoBattle); assaPanel.render(); }
          // 敌我头顶的名字画在 2D 覆盖层（永远在窗口图上面），b.frame 里就收好了：先把 ESC 系统菜单的范围（上一帧画的）给它，压到菜单的名字不画
          b.extraCover = back.menus.systemOpen ? back.menus.rects : [];
          b.frame(now, back.menus.systemOpen);
          // 战斗画面左下角照常显示聊天栏，方便查看状态信息、战报与清理聊天；
          // 聊天字原版在最底层（FONT_PRIO_BACK），被战斗里的窗口（道具、咒术、换宠、选目标、ESC 系统菜单）挡住的那几行不画
          const end = chatLog.length - chatScroll;
          const lines = settings.chatLines > 0 ? chatLog.slice(Math.max(0, end - settings.chatLines), end) : [];
          const cover: Rect[] = [...b.rects, ...ui.prevWindowRects, ...(back.menus.systemOpen ? back.menus.rects : [])];
          lines.forEach((l, i) => drawChatLine(l, 548 - (lines.length - i) * 17, cover));
          drawShout();
          back.menus.systemAbove = modal !== null;
          if (back.menus.systemOpen) back.menus.battleSystemFrame();
        },
        leave: () => {
          if (battle === b) battle = null;
          if (back.menus.systemOpen) back.menus.systemOpen = false;
        },
      });
    };
    startBattleScreenRef = startBattleScreen;
    c.on("CloneRoster", (m) => { if (screen instanceof FieldScreen) screen.menus.onCloneRoster(m); }); // 复制建队名册（clonewnd.ts）
    c.on("BattleStart", (m) => { pendingSquad = null; startBattleScreen(m); });
    c.on("BattleSquad", (m) => { if (battle && !pendingBattleStart) battle.onSquad(m); else pendingSquad = m; }); // 新一场排队等上一场收尾时先存着
    c.on("BattleTurn", (m) => {
      battle?.onTurn(m);
      assaPanel.onBattleTurn(m);
    });
    c.on("BattleEnd", (m) => {
      const pvp = battle?.pvp ?? false;
      battle?.onEnd(m);
      assaPanel.onBattleEnd(m, pvp);
      if (m.result === "win" && !pvp) {
        expStats.wins++;
        expStats.gained += m.exp ?? 0;
        expStats.lastExp = m.exp ?? 0;
        // ESC「战斗奖励」：只提示实际拿到的道具（点券彩蛋由服务端走 "reward" 频道，见下）；经验、升级、石币不提示
        const rewardLine = battleItemsLine(settings.showExp, m.items);
        if (rewardLine) chat(rewardLine, FONT.YELLOW);
      }
    });
    // 村民：说一句话（原版 CHAR_talkToCli，显示在聊天栏并冒头顶气泡）；告示牌：弹窗显示全文
    c.on("NpcWindow", (m) => {
      shop.close();
      if (familyWnd()?.onWindow(m)) { modal = null; return; }
      if (psWindow.show(m)) { modal = { kind: "ps" }; return; }
      if (m.kind === "petskillshop") { petSkillShop.show(m); if (petSkillShop.open) modal = { kind: "petskill" }; return; }
      if (m.kind === "petskillslot") { petSkillShop.showSlots(m); modal = { kind: "petskill" }; return; }
      petSkillShop.close();
      npcInput?.remove(); npcInput = null; // 传言板翻页、留言后重发的窗口重新建输入框
      modal = { kind: "npc", win: m, lines: splitBytes(m.text, 40) };
    });
    c.on("ShopWindow", (m) => { shop.show(m); modal = { kind: "shop" }; });
    c.on("NpcTalk", (m) => {
      if (m.window) { app.message(m.text); return; }
      chat(`${m.name}：${m.text}`, FONT.AQUA);
      const a = field?.actors.get(m.id);
      if (a) { a.speech = m.text; a.speechUntil = performance.now() + 6000; }
    });
    const hello = await c.once("Hello");
    serverTimeAt = { server: hello.serverTime, local: performance.now() };
    app.net = c;
    return c;
  },
  disconnect() { const c = app.net; app.net = null; resetSessionState(); c?.close(); },
  go(s: Screen) {
    screen.leave?.(); screen = s; s.enter?.();
    // ASSA 侧栏只在进入游戏后显示（地图画面与战斗画面）：登录、选线路、选人物、建人物的画面藏起来
    assaPanel.setVisible(s instanceof FieldScreen || battle !== null);
    audio.ambientFrame([], 0); // 离开地图画面（登出、断线）：海浪、风声等循环的环境音停掉，不然在选人物画面还一直响
    // 选人物的画面放 BGM 2（login.cpp 1672），回到标题、选线路淡出（原版标题、选线路都没有音乐）
    if (s instanceof CharSelectScreen) { if (audio.currentBgm !== 2) audio.playBgm(2); }
    else if (s instanceof LoginScreen || s instanceof LineScreen) audio.fadeOutBgm();
  },
  message(text, then) { modal = { kind: "msg", lines: wrap(text), then }; },
  confirm(text, then) { modal = { kind: "yesno", text, then }; },
  enterGame(id) {
    if (!app.net) return;
    resetSessionState();
    field = new Field(assets, app.net);
    field.hideOthers = settings.hideOthers;
    field.showNames = settings.names;
    resetExpStats();
    chatLog.length = 0;
    audio.fadeOutBgm(); // 选好人物：选人物的音乐淡出（PROC_CHAR_LOGIN_START）
    app.net.send({ t: "CharEnter", id });
  },
};

// ---------------------------------------------------------------------------
// 游戏画面

let field: Field | null = null;
let battle: BattleScreen | null = null;
let stayEncount = false;
let stayFloor = -1;
let pendingBattleStart: import("./proto.gen.ts").S2CBattleStart | null = null;
let pendingSquad: S2CBattleSquad | null = null; // 陪打队友的手动指挥资料比战斗画面先到
let startBattleScreenRef: ((m: import("./proto.gen.ts").S2CBattleStart) => void) | null = null;
let lastEnteredFloor = -1;
let floorEntry = 0;
let warpFadeAt = -1e9; // 进出场景/切图官方风格黑幕淡入过场（380ms）
let selfStatus: S2CStatus | null = null;
const expStats = { startedAt: Date.now(), gained: 0, lastExp: 0, wins: 0 };
function resetExpStats() { expStats.startedAt = Date.now(); expStats.gained = 0; expStats.lastExp = 0; expStats.wins = 0; }
let inventory: S2CInventory = { t: "Inventory", gold: 0, items: [] };
let pets: S2CPets | null = null; // 宠物栏（原版 pet[5] 与 pc.battlePetNo）
let poolPets: { pool: number; name: string; level: number; alloc: number[]; custom: string; limit?: number }[] = []; // 寄放栏里的宠物（/petpool 回的，脚本用）
// 组队（原版 party[5] 与 partyModeFlag）：0 是队长，空位是 null；etcFlag 是 FS 开关
const party: (PartyMember | null)[] = [null, null, null, null, null];
let etcFlag = 0;
let pendingDuel: { delta: number; dp: number } | null = null; // RD：决斗打完要显示的 DP
let familyStatus: S2CFamilyStatus | null = null; // F 状态（家族、职位、频道）
let questLog: QuestEntry[] = []; // 任务日志（QuestLog，上线与旗标变动时服务端送）
let questAvail: QuestEntry[] = []; // 可以接的任务（QuestLog.available）
let questCatalog: QuestEntry[] = []; // 全部大版本任务清册（QuestLog.catalog）
let questEra = { now: "", goal: "", state: "" }; // 纪元进度（QuestLog.eraNow / eraGoal / eraState）
let lastEraSync = 0;
let lastStatusSync: S2CStatusSync | null = null;
// 智能战斗学到的伤害：每个角色一份（换角色时换）
let aiMem: AiMemory | null = null;
function aiMemory(name: string): AiMemory {
  if (!aiMem || aiMem.name !== name) aiMem = new AiMemory(name);
  return aiMem;
}
function partyActive(): boolean { return party.some((p) => p !== null); }
function clearParty() { party.fill(null); if (field) field.follower = false; }
/** 登出 / 断线 / 切角色：释放旧 Field 监听、停掉外挂与脚本、清掉跨屏残留的全局状态与 DOM 输入框 */
function resetSessionState() {
  field?.dispose();
  field = null;
  battle = null;
  pendingBattleStart = null;
  pendingSquad = null;
  pendingDuel = null;
  selfStatus = null;
  inventory = { t: "Inventory", gold: 0, items: [] };
  pets = null;
  poolPets = [];
  clearParty();
  etcFlag = 0;
  familyStatus = null;
  questLog = [];
  questAvail = [];
  questCatalog = [];
  questEra = { now: "", goal: "", state: "" };
  lastEraSync = 0;
  lastStatusSync = null;
  activeMenus = null;
  stayEncount = false;
  stayFloor = -1;
  lastEnteredFloor = -1;
  lastTell = "";
  shoutBanner = null;
  modal = null;
  if (npcInput) { npcInput.remove(); npcInput = null; }
  shop.close();
  psWindow.close();
  petSkillShop.close();
  assaPanel.onLogout();
}
/** F12 截图（gamemain.cpp snapShot：screenshot\\sa年月日_序号.bmp；浏览器里存成 PNG 下载） */
function snapShot() {
  try {
    const c = document.createElement("canvas");
    c.width = canvas.width; c.height = canvas.height;
    const g = c.getContext("2d")!;
    g.drawImage(canvas, 0, 0);
    g.drawImage(overlay, 0, 0, c.width, c.height);
    const d = new Date(), p = (n: number) => String(n).padStart(2, "0");
    download(`sa${p(d.getFullYear() % 100)}${p(d.getMonth() + 1)}${p(d.getDate())}_${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}.png`, c.toDataURL("image/png"));
  } catch (e) { console.error(e); }
}

function download(name: string, href: string) {
  const a = document.createElement("a");
  a.href = href; a.download = name;
  document.body.appendChild(a); a.click(); a.remove();
}

/** 对话储存（netproc.cpp SaveChatData）：浏览器里存成一个文字文件下载 */
function saveChatFile() {
  const d = new Date(), p = (n: number) => String(n).padStart(2, "0");
  const blob = new Blob([chatSaved.join("\n") + "\n"], { type: "text/plain;charset=utf-8" });
  download(`chat${p(d.getFullYear() % 100)}${p(d.getMonth() + 1)}${p(d.getDate())}.txt`, URL.createObjectURL(blob));
  chatSaved.length = 0;
}

const chatLog: { text: string; color: string }[] = [];
let chatScroll = 0;            // 聊天栏往前翻了几行（新讯息来时回到最新，chat.cpp NowChatLine）
let lastChatClearAt = Date.now(); // 上次手动或自动清理聊天栏的时间（默认每 5 分钟自动清理一次）
const CHAT_AUTO_CLEAR_MS = 5 * 60 * 1000;
const chatHistory: string[] = []; // 输入历史（MAX_CHAT_HISTORY 64）
const chatSaved: string[] = [];   // 对话储存开着时记下的讯息（netproc.cpp SaveChatData：[时:分:秒]内容），关掉时存成文件
function clearAllChatLog() {
  chatLog.length = 0;
  chatScroll = 0;
  lastChatClearAt = Date.now();
}
setInterval(() => {
  if (chatLog.length > 0 && Date.now() - lastChatClearAt >= CHAT_AUTO_CLEAR_MS) {
    clearAllChatLog();
  }
}, 15_000);
// 悬赏官全服喊话的横幅（画面上方、不挡操作、不收鼠标）：折好的行与消失的时刻（performance.now）；shout.ts 定停留时间
let shoutBanner: { lines: string[]; until: number } | null = null;
function showShout(text: string) {
  shoutBanner = { lines: wrapText(text, 576, 5), until: performance.now() + shoutMs(text) };
}
function drawShout() {
  if (!shoutBanner) return;
  if (performance.now() >= shoutBanner.until) { shoutBanner = null; return; }
  const lines = shoutBanner.lines, h = lines.length * 20 + 12;
  ui.box(100, 70, 700, 70 + h, "rgba(0,0,0,0.72)", true);
  ui.box(100, 70, 700, 70 + h, "#e8c050", false);
  lines.forEach((t, i) => ui.texts.push({ x: 400, y: 76 + i * 20, text: t, color: FONT.YELLOW, align: "center" }));
}
function chat(text: string, color: string = FONT.WHITE) {
  for (const line of wrap(text, 96)) chatLog.push({ text: line, color }); // 聊天栏宽约 680 像素，长句折行
  while (chatLog.length > 200) chatLog.shift(); // MAX_CHAT_LINE
  chatScroll = 0;
  if (etcFlag & ETC.SAVE) { const d = new Date(), p = (n: number) => String(n).padStart(2, "0"); chatSaved.push(`[${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}]${text}`); }
}

/** 画一行聊天字（左下角 x = 8）：被窗口挡住就不画（原版聊天字在最底层，窗口会盖住它） */
function drawChatLine(l: { text: string; color: string }, y: number, cover: readonly Rect[]) {
  if (cover.length && coveredBy(cover, 8, y - 2, measure(l.text), 18)) return;
  ui.text(8, y, l.text, l.color);
}

/** 状态行的临时提示（例如「GM 指令已关闭，已跳过」）：画面最下面的状态行显示几秒，同时写进聊天栏留底 */
let statusNotice = { text: "", until: 0 };
function notice(text: string, color: string = FONT.YELLOW) {
  statusNotice = { text, until: performance.now() + 5000 };
  chat(text, color);
}

/** 断线后（多半是服务端重启换了新版）查 index.html 里 main.js 的版本号，和现在跑的不一样就整页重新载入：
 *  不然回到登录页再登录跑的还是旧代码。版本号由 client/build.mjs 写进 index.html 与各模块的 ?v=。 */
function reloadIfStale() {
  const cur = /[?&]v=([A-Za-z0-9]+)/.exec(import.meta.url)?.[1];
  if (!cur) return;
  fetch("index.html", { cache: "no-store" }).then((r) => r.text()).then((html) => {
    const v = /main\.js\?v=([A-Za-z0-9]+)/.exec(html)?.[1];
    if (v && v !== cur) location.reload();
  }).catch(() => { /* 服务端还没起来：下次断线再查 */ });
}

const keys = new Set<string>();
const joystickKeys = new Set<string>(); // 手機虛擬搖桿方向，與實體鍵盤方向合併
const keyPressed = new Set<string>(); // 本帧刚按下的键
/** 心情图示（oft/sys2.cpp：Alt + 键 → SPR_*）：Q 爱心 W 心碎 E 剪刀 R 石头 T 布 Y 尖叫 U 问号 I 青筋 O 乌云 P 汗 A 沉默 S 睡觉 D 咖啡 F 灯泡 G 强调 H 钱 J PK */
const MIND_KEYS: Record<string, number> = { q: 101296, w: 101297, e: 101300, r: 101301, t: 101302, y: 101299, u: 101289, i: 101292, o: 101293, p: 101298,
  a: 101291, s: 101290, d: 101294, f: 101295, g: 101288, h: 101303, j: 101304 };

/** 焦点在 DOM 的输入元素上（打字中） */
function typingInDom(): boolean {
  const a = document.activeElement as HTMLElement | null;
  return !!a && (a.tagName === "INPUT" || a.tagName === "TEXTAREA" || a.tagName === "SELECT" || a.isContentEditable);
}

addEventListener("keydown", (e) => {
  keyPressed.add(e.ctrlKey ? `Ctrl+${e.key.toLowerCase()}` : e.key);
  // C 状态、B 背包（道具）、D 宠物：直接按字母。焦点在任何输入框（聊天输入行、外挂面板、改名等）时不算，字母照常打字
  if (!e.ctrlKey && !e.altKey && !e.metaKey && !e.repeat && /^[cbd]$/i.test(e.key) && !typingInDom()) keyPressed.add(`Key+${e.key.toLowerCase()}`);
  // 心情图示是 4.0 的东西（_MIND_ICON），2.5 / 3.0 不开放：HIDE_POST25_UI 时热键也停掉
  if (!HIDE_POST25_UI && e.altKey && !e.ctrlKey && screen instanceof FieldScreen && document.activeElement?.tagName !== "INPUT" && MIND_KEYS[e.key.toLowerCase()]) {
    e.preventDefault();
    screen.sendMind(MIND_KEYS[e.key.toLowerCase()]);
  }
  // nameOverTheHeadFlag：设定与地图上的名字一起切换
  if (e.key === "F11" && screen instanceof FieldScreen) { e.preventDefault(); settings.names = !settings.names; saveSettings(); if (field) field.showNames = settings.names; }
  // F1~F8：记录文字（聊天设定里预存的 8 句话）。那一格有字才拦下浏览器的预设功能（F5 重新整理等）
  if (/^F[1-8]$/.test(e.key) && screen instanceof FieldScreen && !e.ctrlKey && !e.altKey && chatPhrase(Number(e.key.slice(1)) - 1)) e.preventDefault();
  if (e.key === "F12" && screen instanceof FieldScreen) { e.preventDefault(); snapShot(); }
  // 游戏里 Ctrl+S 是状态窗口、Ctrl+M 是地图、Ctrl+P 是宠物（原版 JOY_CTRL_S / JOY_CTRL_M / JOY_CTRL_P），不能让浏览器弹出"保存网页""打印"
  if (screen instanceof FieldScreen && e.ctrlKey && ["s", "i", "m", "p", "a", "t", "w", "q", "e", "r", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "-", "=", "\\"].includes(e.key.toLowerCase())) e.preventDefault(); // Ctrl+R 是密语回话，不能让浏览器重载
  if (screen instanceof FieldScreen && document.activeElement?.tagName !== "INPUT" && e.key.startsWith("Arrow")) {
    keys.add(e.key); e.preventDefault();
  }
});
addEventListener("keyup", (e) => keys.delete(e.key));
addEventListener("blur", () => { keys.clear(); clearStick(); });

function keyDir(): number {
  const held = (key: string) => keys.has(key) || joystickKeys.has(key);
  const u = held("ArrowUp"), d = held("ArrowDown"), l = held("ArrowLeft"), r = held("ArrowRight");
  if (u && r) return 5; if (u && l) return 3; if (d && r) return 7; if (d && l) return 1;
  if (u) return 4; if (d) return 0; if (l) return 2; if (r) return 6;
  return -1;
}

 
// 手機虛擬搖桿：固定在遊戲畫面左下角，方向直接共用鍵盤移動邏輯（八方向）。
const mobileStick = document.createElement("div");
mobileStick.id = "sa-mobile-joystick";
mobileStick.style.cssText = "position:fixed;z-index:2147483000;width:124px;height:124px;border-radius:50%;background:radial-gradient(circle,rgba(65,85,105,.42) 0 36%,rgba(20,28,38,.62) 38% 100%);border:2px solid rgba(230,240,255,.58);box-shadow:0 2px 12px #0008;touch-action:none;user-select:none;-webkit-user-select:none;display:none;pointer-events:auto";
const stickKnob = document.createElement("div");
stickKnob.style.cssText = "position:absolute;width:48px;height:48px;left:36px;top:36px;border-radius:50%;background:linear-gradient(145deg,rgba(245,248,255,.94),rgba(125,145,170,.86));border:2px solid rgba(255,255,255,.85);box-shadow:0 2px 7px #0009;pointer-events:none";
mobileStick.appendChild(stickKnob);
document.body.appendChild(mobileStick);
let stickPointer: number | null = null;
function clearStick() {
  joystickKeys.clear();
  stickPointer = null;
  stickKnob.style.transform = "translate(0px,0px)";
}
function moveStick(e: PointerEvent) {
  const r = mobileStick.getBoundingClientRect(), cx = r.left + r.width / 2, cy = r.top + r.height / 2;
  let dx = e.clientX - cx, dy = e.clientY - cy;
  const max = 38, distance = Math.hypot(dx, dy);
  if (distance > max) { dx = dx / distance * max; dy = dy / distance * max; }
  stickKnob.style.transform = `translate(${dx}px,${dy}px)`;
  const nx = dx / max, ny = dy / max, dead = 0.28;
  joystickKeys.clear();
  if (nx > dead) joystickKeys.add("ArrowRight");
  else if (nx < -dead) joystickKeys.add("ArrowLeft");
  if (ny > dead) joystickKeys.add("ArrowDown");
  else if (ny < -dead) joystickKeys.add("ArrowUp");
}
mobileStick.addEventListener("pointerdown", (e) => {
  e.preventDefault(); e.stopPropagation();
  stickPointer = e.pointerId;
  mobileStick.setPointerCapture(e.pointerId);
  moveStick(e);
});
mobileStick.addEventListener("pointermove", (e) => {
  if (stickPointer === e.pointerId) { e.preventDefault(); moveStick(e); }
});
for (const eventName of ["pointerup", "pointercancel", "lostpointercapture"] as const) {
  mobileStick.addEventListener(eventName, (e) => {
    if (stickPointer === e.pointerId) clearStick();
  });
}
function updateMobileStick() {
  const visible = navigator.maxTouchPoints > 0 && screen instanceof FieldScreen && !!field?.self && !battle && !modal && !typingInDom();
  mobileStick.style.display = visible ? "block" : "none";
  if (visible) {
    const r = canvas.getBoundingClientRect();
    const size = 124, gap = 8;
    const leftSpace = r.left;
    const rightSpace = window.innerWidth - r.right;
    const belowSpace = window.innerHeight - r.bottom;
    const aboveSpace = r.top;
    // 搖桿必須放在遊戲畫布外的黑邊／留白區，不遮住地圖、聊天文字或人物。
    if (leftSpace >= size + gap) {
      mobileStick.style.left = `${Math.round(r.left - size - gap)}px`;
      mobileStick.style.top = `${Math.round(Math.max(8, Math.min(window.innerHeight - size - 8, r.bottom - size - 8)))}px`;
      mobileStick.style.display = "block";
    } else if (rightSpace >= size + gap) {
      mobileStick.style.left = `${Math.round(r.right + gap)}px`;
      mobileStick.style.top = `${Math.round(Math.max(8, Math.min(window.innerHeight - size - 8, r.bottom - size - 8)))}px`;
      mobileStick.style.display = "block";
    } else if (belowSpace >= size + gap) {
      mobileStick.style.left = `${Math.round(Math.max(8, Math.min(window.innerWidth - size - 8, r.left + (r.width - size) / 2)))}px`;
      mobileStick.style.top = `${Math.round(r.bottom + gap)}px`;
      mobileStick.style.display = "block";
    } else if (aboveSpace >= size + gap) {
      mobileStick.style.left = `${Math.round(Math.max(8, Math.min(window.innerWidth - size - 8, r.left + (r.width - size) / 2)))}px`;
      mobileStick.style.top = `${Math.round(r.top - size - gap)}px`;
      mobileStick.style.display = "block";
    } else {
      // 沒有任何畫布外空間時寧可隱藏，也不蓋住遊戲畫面。
      mobileStick.style.display = "none";
      if (stickPointer !== null) clearStick();
    }
  } else if (stickPointer !== null) clearStick();
}
addEventListener("resize", updateMobileStick);

let activeMenus: Menus | null = null; // 地图画面的菜单（NPC 窗口画完后要补画 ESC 系统菜单）
class FieldScreen implements Screen {
  private input: InputBox | null = null;
  private channel: "near" | "party" | "family" | "world" | "allserv" = "near";
  private talkTarget: number | null = null;
  private moveMode = false; // 原版 MOUSE_CURSOR_MODE_MOVE
  private moveTick = 0;
  private turnAt = 0;
  constructor() { activeMenus = this.menus; }
  menus = new Menus(ui, {
    get status() { return selfStatus; },
    party: () => party,
    selfId: () => field?.self?.id ?? -1,
    trade: (cmd, slot, amount) => app.net?.send({ t: "Trade", cmd, slot, amount }),
    confirm: (text, then) => app.confirm(text, then),
    partyKick: (slot) => app.net?.send({ t: "PartyKick", slot }),
    action: (no) => { const s = field?.self; if (s) { app.net?.send({ t: "Action", x: s.x, y: s.y, action: no }); s.setAct(no); } },
    emote: (spr) => { if (field?.self) field.self.emote = spr; },
    chat,
    returnHome: act.returnHome,
    statUp: act.statUp,
    itemMove: act.itemMove,
    itemUse: act.itemUse,
    magicUse: (slot, target) => { audio.se(100); act.magicUse(slot, target); },
    dropGold: (amount) => app.net?.send({ t: "GoldDrop", amount }),
    // 丢道具不再问「要丢掉吗？」（2026-11-28 用户定：肉、道具、任务道具都一样，扔了就是扔了）；能不能丢仍由服务端判断
    itemDrop: (slot) => app.net?.send({ t: "ItemDrop", slot }),
    petItem: (pet, from, to) => app.net?.send({ t: "PetItemEquip", pet, from, to }),
    petSkill: act.petSkillUse,
    petState: act.petState,
    petRename: act.petRename,
    petRide: act.petRide,
    // _DROPPETWND：丢出前先问（原版 CG_DROPWND 上的"确定要丢出你的宠物吗？"），骑着的、绑定的由服务端拒绝；丢出的宠物放在地上
    petDrop: (slot) => app.confirm("确定要丢出你的宠物吗？", (yes) => { if (yes) app.net?.send({ t: "PetDrop", slot }); }),
    canvas,
    logout: () => {
      app.net?.send({ t: "Logout" });
      resetSessionState();
      app.go(new CharSelectScreen(app));
    },
    settingsChanged: () => { if (field) { field.hideOthers = settings.hideOthers; field.showNames = settings.names; } applyCursor(); audio.apply(); },
    field: () => field,
    family: (text) => app.net?.send({ t: "Family", text }),
    fmReply: (win, button, data) => app.net?.send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button, data }),
    walking: () => !!field?.self?.moving(performance.now()),
    esc: () => keyPressed.has("Escape"),
    currentBgm: () => audio.currentBgm,
    uiSe,
    sendCmd,
    sendCloneConfig: (slot, field, value) => send({ t: "CloneConfig", slot, field, value }), // 复制建队的头目配置定制（clonewnd.ts）
    clearChat: () => { clearAllChatLog(); this.chatWndScroll = 0; },
    questReq: () => app.net?.send({ t: "QuestReq" }),
    place: () => [field?.floor ?? -1, field?.self?.x ?? 0, field?.self?.y ?? 0],
  });
  private seenSavedAt = 0;

  /** 原地遇敌状态同步：手动移动或换地图时同步关闭本地与服务端状态 */
  private encountFrame(f: Field, _now: number) {
    if (!stayEncount) return;
    if (stayFloor < 0) stayFloor = f.floor;
    if (f.floor !== stayFloor || f.wantDir >= 0 || f.target !== null) {
      stayEncount = false;
      stayFloor = -1;
      app.net?.send({ t: "Chat", channel: "near", text: "/eo off", color: 0, area: 0 });
      assaPanel.render();
    }
  }

  leave() { this.input?.remove(); this.input = null; this.menus.leave(); }

  /** 心情图示（lssproto_MA_send）：自己先画（setCharMind），服务端广播给看得到的人；上一个还在播就不送 */
  sendMind(icon: number) {
    const s = field?.self;
    if (!s || battle || modal) return;
    if (s.mind && !MIND_KEEP.has(s.mind)) {
      const def = assets.anim(s.mind), act = def?.actions[0];
      if (act && performance.now() - s.mindAt < act.frames.length * Math.max(1, act.ticks) * (1000 / 60)) return;
    }
    s.mind = icon; s.mindAt = performance.now();
    app.net?.send({ t: "Mind", icon });
  }

  /** Tab / 频道钮：附近 → 队伍（组队时）→ 家族（有家族时）→ 世界（开关开着）→ 星球（开关开着）→ 附近（chat.cpp KeyboardTab）。
   *  世界 / 星球频道是 7.0 的（_CHANNEL_MODIFY），HIDE_POST25_UI 时不轮到 */
  private cycleChannel() {
    const inFamily = (familyStatus?.index ?? 0) > 0;
    const order = (["near", "party", "family", "world", "allserv"] as const).filter((c) => c !== "party" || partyActive()).filter((c) => c !== "family" || inFamily)
      .filter((c) => !HIDE_POST25_UI || (c !== "world" && c !== "allserv"))
      .filter((c) => c !== "world" || (etcFlag & ETC.WORLD) !== 0).filter((c) => c !== "allserv" || (etcFlag & ETC.ALL_SERV) !== 0);
    this.channel = order[(order.indexOf(this.channel) + 1) % order.length] ?? "near";
  }

  /** 打开画面下方的聊天输入行，text 是预先填进去的字（密语的 "/tell 名字 "） */
  private openChatInput(text = "") {
    this.input = new InputBox(canvas, 70, 554, 600, 16, { maxLength: 120 });
    this.input.el.style.color = FONT_PAL[settings.chatColor];
    if (text) this.input.el.value = text;
    let histNo = -1; // chat.cpp：↑↓ 翻输入历史（64 条），↓ 到底清空
    this.input.el.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.stopPropagation(); this.sendChat(); }
      if (e.key === "Escape") { e.stopPropagation(); this.input?.remove(); this.input = null; }
      if (e.key === "Tab") { e.preventDefault(); e.stopPropagation(); this.cycleChannel(); }
      // F1~F8：把记录文字插进输入行（chat.cpp：输入中按 F 键插入预存短句）
      if (/^F[1-8]$/.test(e.key) && this.input) {
        const p = chatPhrase(Number(e.key.slice(1)) - 1);
        if (p) {
          e.preventDefault(); e.stopPropagation();
          const el = this.input.el, at = el.selectionStart ?? el.value.length, to = el.selectionEnd ?? at;
          el.value = (el.value.slice(0, at) + p + el.value.slice(to)).slice(0, el.maxLength > 0 ? el.maxLength : 120);
          el.selectionStart = el.selectionEnd = Math.min(el.value.length, at + p.length);
        }
      }
      if ((e.key === "ArrowUp" || e.key === "ArrowDown") && chatHistory.length && this.input) {
        e.preventDefault(); e.stopPropagation();
        if (e.key === "ArrowUp") histNo = histNo < 0 ? chatHistory.length - 1 : Math.max(0, histNo - 1);
        else if (histNo < 0 || histNo >= chatHistory.length - 1) { histNo = -1; this.input.el.value = ""; return; }
        else histNo++;
        this.input.el.value = chatHistory[histNo];
      }
    });
    setTimeout(() => this.input?.focus(), 0);
  }

  showDuelResult(delta: number, dp: number) { this.menus.showDuelResult(delta, dp); }
  showResult(m: S2CBattleEnd) {
    // 结果窗口列出出战与待命的宠物（menu.cpp：pc.selectPetNo[i]），没有拿到经验的写 +0
    const list = (pets?.pets ?? []).filter((p) => p.state !== "rest").map((p) => {
      const r = m.pets?.find((x) => x.slot === p.slot);
      return { name: p.freeName || p.name, exp: r?.exp ?? 0, lvUp: (r?.levelUp ?? 0) > 0 };
    });
    this.menus.showResult(selfStatus?.name ?? "", m.exp, m.levelUp > 0, m.items ?? [], list);
  }

  setInventory(m: S2CInventory) { this.menus.items.inv = m; }

  setPets(m: S2CPets) { this.menus.setPets(m); }
  setQuests(q: QuestEntry[]) { this.menus.quests.set(q, questAvail, questCatalog, questEra); }

  enter() {
    this.menus.items.inv = inventory; if (pets) this.menus.setPets(pets);
    if (familyStatus) this.menus.family.status = familyStatus;
    if (lastStatusSync) this.menus.onStatusSync(lastStatusSync);
    else if (lastEraSync > 0) this.menus.onEraSync(lastEraSync);
    this.menus.quests.load(selfStatus?.name ?? ""); this.menus.quests.set(questLog, questAvail, questCatalog, questEra);
  }

  /** 开着的窗口数（开窗口 SE 202、关窗口 203 用） */
  openCount() { return this.menus.openCount() + (this.panel.etcOpen ? 1 : 0) + (this.chatWnd ? 1 : 0); }

  private chatWnd = false; private chatWndScroll = 0; // 完整聊天记录窗口：往前翻了几行
  /** 完整的聊天记录：(60, 40)..(740, 530) 的半透明窗口，最近 200 行，滚轮或右边的 ▲▼ 翻，Esc 或 ✕ 关 */
  private chatWindow() {
    const x1 = 60, y1 = 40, x2 = 740, y2 = 530, rows = 26, lh = 17;
    this.menus.rects.push([x1, y1, x2, y2]);
    ui.box(x1, y1, x2, y2, "rgba(0,0,0,0.82)", true);
    ui.box(x1, y1, x2, y2, "#c8a060", false);
    ui.hitBox(x1, y1, x2, y2, "chatwnd-bg", false); // 挡住下面的点击
    ui.text(x1 + 12, y1 + 8, `聊天记录（${chatLog.length} 行）`, FONT.YELLOW);
    if (ui.textButton(x2 - 24, y1 + 8, "✕", FONT.WHITE, "chatwnd-close")) { this.chatWnd = false; return; }
    const max = Math.max(0, chatLog.length - rows);
    if (ui.textButton(x2 - 24, y1 + 40, "▲", FONT.WHITE, "chatwnd-up")) this.chatWndScroll += rows - 1;
    if (ui.textButton(x2 - 24, y2 - 30, "▼", FONT.WHITE, "chatwnd-down")) this.chatWndScroll -= rows - 1;
    this.chatWndScroll = Math.max(0, Math.min(max, this.chatWndScroll - ui.wheel * 3));
    const end = chatLog.length - this.chatWndScroll, shown = chatLog.slice(Math.max(0, end - rows), end);
    shown.forEach((l, i) => ui.text(x1 + 12, y1 + 34 + i * lh, l.text, l.color));
    if (max > 0) { // 卷轴位置
      const top = y1 + 62, bottom = y2 - 38, h = Math.max(12, (bottom - top) * rows / chatLog.length);
      const y = top + (bottom - top - h) * (1 - this.chatWndScroll / max);
      ui.box(x2 - 20, y, x2 - 14, y + h, "#c8a060", true);
    }
  }

  private savedBgmTried = false;
  private bgmMarker = -1; // 现在播的背景音乐是哪个记号来的（还看得到它就不换曲）
  private floorDefaultBgm = 0; // 当前楼层整图解析出的默认原版音乐记号（40..55），解决洞窟中段/快捷传送视野外无记号不切洞窟BGM问题
  onFloorBgm(bgm: number, changed: boolean) {
    this.floorDefaultBgm = bgm;
    if (changed) this.bgmMarker = -1;
  }
  frame(now: number) {
    const f = field;
    if (!f) return;
    // 地图的声音记号：背景音乐（40..55）与环境音（20..37）
    const mk = f.soundMarkers(now);
    const bgmKey = `sa.bgm.${selfStatus?.name ?? ""}`;
    // 两个区域的记号同时看得到时（边界附近），原版每走几步就换一次曲子（淡出再从头播）；这里现在播的那个记号还看得到就不换（H5 加的滞后）
    let marker = this.bgmMarker >= 0 && mk.bgms.includes(this.bgmMarker) ? this.bgmMarker : mk.bgm;
    // 若视野内无局部记号（例如洞窟记号仅在楼梯口、快捷传送到洞窟中段或深层无记号地图），自动回落到该楼层原版主音乐记号
    if (marker < 0 && this.floorDefaultBgm >= 40 && this.floorDefaultBgm <= 55) {
      marker = this.floorDefaultBgm;
    }
    if (marker >= 0 && MAP_BGM[marker] !== undefined) {
      this.bgmMarker = marker;
      lastFieldBgm = MAP_BGM[marker];
      audio.mapBgm(MAP_BGM[marker]);
      if (marker <= 55) try { localStorage.setItem(bgmKey, String(marker)); } catch { /* */ }
    } else if (!this.savedBgmTried && f.floor >= 0) {
      this.savedBgmTried = true;
      let saved = 0;
      try { saved = Number(localStorage.getItem(bgmKey) ?? 0); } catch { /* */ }
      if (saved >= 40 && saved <= 55 && MAP_BGM[saved] !== undefined && (audio.currentBgm < 0 || audio.currentBgm === 2)) audio.mapBgm(MAP_BGM[saved]);
    }
    // 保险：回到地图却还在播战斗音乐（这张图视野里没有音乐记号时不会自己换回来），改回最近的地图音乐
    if (!battle && marker < 0 && BATTLE_BGMS.has(audio.currentBgm) && lastFieldBgm >= 0) audio.mapBgm(lastFieldBgm);
    audio.ambientFrame(mk.env, timeZone(saHour(now)));
    if (now - this.seenSavedAt > 5000) { this.seenSavedAt = now; f.saveSeen(); } // 看过的格子每 5 秒存一次
    // Esc 优先关闭所有已打开的界面（背包、宠物、状态、地图、聊天记录、系统等）并播放关闭音效，都没有时才打开系统窗口
    if (!modal && !this.input) {
      if (keyPressed.has("Escape")) {
        if (this.chatWnd) { this.chatWnd = false; uiSe(203); }
        else if (this.panel.etcOpen) { this.panel.etcOpen = false; uiSe(203); }
        else if (this.menus.closeTop()) { uiSe(203); }
        else this.menus.toggleSystem();
      }

      // PageUp / PageDown：切换自动战斗（gamemain.cpp，不说话）
      // 状态行上原版那行模式文字不画（用户 2026-11-29 定：删掉）；开没开看 ESC 菜单或 ASSA 面板
      if (keyPressed.has("PageUp") || keyPressed.has("PageDown")) { setAutoBattle(!settings.autoBattle); assaPanel.render(); }
      if (keyPressed.has("Ctrl+s") || keyPressed.has("Key+c")) this.menus.toggleStatus();
      if (keyPressed.has("Ctrl+i") || keyPressed.has("Key+b")) this.menus.toggleItems();
      if (keyPressed.has("Key+d")) this.menus.togglePets();
      if (keyPressed.has("Ctrl+m")) assaPanel.openMap(); // 地图已移到外挂的「地图」页
      if (keyPressed.has("Ctrl+p")) this.menus.togglePets(); // JOY_CTRL_P
      if (keyPressed.has("Ctrl+a")) this.menus.toggleAlbum(); // JOY_CTRL_A：相簿
      if (keyPressed.has("Ctrl+w")) this.menus.actions.toggle(); // JOY_CTRL_W：动作窗口
      // F1~F8：记录文字（chat.cpp MAX_CHAT_REGISTY_STR 8，聊天设定 → 记录文字里改；F8 原版预设 "Hi"）。
      // 说出那句话（冒泡）；面前 1~2 格有 NPC / 地上的宠物时改成跟它对话（原版 F8 "Hi" 就能开 NPC 的对话窗）
      const fKey = [1, 2, 3, 4, 5, 6, 7, 8].find((n) => keyPressed.has(`F${n}`));
      const phrase = fKey ? chatPhrase(fKey - 1) : "";
      if (phrase && field?.self && !battle) {
        const s = field.self;
        s.speech = phrase; s.speechUntil = now + 2200;
        const [dx, dy] = MOVE[s.dir] ?? [0, 0];
        let frontNpc: { id: number; name: string } | null = null;
        for (const dist of [1, 2]) {
          const tx = s.x + dx * dist, ty = s.y + dy * dist;
          for (const a of field.actors.values()) {
            if ((a.kind === "npc" || a.kind === "pet") && a.x === tx && a.y === ty) { frontNpc = a; break; }
          }
          if (frontNpc) break;
        }
        if (frontNpc) {
          app.net?.send({ t: "Talk", id: frontNpc.id });
        } else {
          app.net?.send({ t: "Chat", channel: this.channel, text: phrase, color: settings.chatColor, area: settings.voice });
        }
      }
      // actionShortCutKeyProc：站着不动时 Ctrl+数字等做动作
      if (field?.self && !field.self.moving(now)) ACTION_KEYS.forEach((k, no) => { if (keyPressed.has(`Ctrl+${k}`)) this.menus.actions.act(no); });
      // JOY_CTRL_T：交易（组队中不行；面向对方，服务端找面前的人）
      if (keyPressed.has("Ctrl+t") && !partyActive() && !this.menus.trade.open) app.net?.send({ t: "Trade", cmd: "request", slot: 0, amount: 0 });
    }
    // 回车开关聊天输入（原版：聊天输入行在画面下方）
    if (keyPressed.has("Enter") && !modal && !this.input) this.openChatInput();
    // Ctrl+R：把上次密语的对象填进输入行（原版 chat.cpp 的 JOY_CTRL_R）
    if (keyPressed.has("Ctrl+r") && !modal && !this.input && lastTell) this.openChatInput(`/tell ${lastTell} `);
    f.locked = !!f.self?.vendor; // 摆着摊不能走（iOnStreetVendor；单机版已没有摆摊入口，服务端旧逻辑还在）
    // 快速战斗中留在地图画面，但不能走
    f.wantDir = this.input || battle ? -1 : keyDir();
    this.encountFrame(f, now);

    // 鼠标操作（原版 map.cpp moveProc / drawGrid / turnAround）
    const onField = mouse.x >= 0 && !modal && !ui.overUi() && f.self !== null && !battle;
    const grid = onField ? f.screenToGrid(mouse.x, mouse.y, 400, 324) : null;
    // 按住左键 1 秒（MOVE_MODE_CHANGE_TIME）进入跟随模式：每 250ms 朝光标所在格重新走，再点一下退出
    if (mouse.down && onField && now - mouse.downAt >= 1000) this.moveMode = true;
    if (this.moveMode) {
      if (mouse.clicked) this.moveMode = false;
      else if (grid && now - this.moveTick >= 250) { this.moveTick = now; this.talkTarget = null; f.target = grid; f.solid = true; }
    } else if (mouse.clicked && grid && now - this.moveTick >= 250) {
      // 单击：点到 NPC（或地上的宠物）就走过去说话，点地面就走到那一格（两次点击至少间隔 250ms，MOVE_CLICK_WAIT_TIME）
      this.moveTick = now;
      // 優先依等角地圖格座標命中地上物，避免只靠寵物／道具圖片矩形造成手機觸控漏點。
      const npc = [...f.actors.values()].find((a) =>
        (a.kind === "item" || a.kind === "gold" || a.kind === "pet") && a.x === grid[0] && a.y === grid[1])
        ?? f.actorAt(mouse.x, mouse.y);
      if (npc && (npc.kind === "item" || npc.kind === "gold" || npc.kind === "pet")) {
        // 地上物旁邊有獨立的拾取按鈕；點物件本身不再誤觸移動。
        this.talkTarget = null;
      } else if (npc && npc.kind === "npc") {
        this.talkTarget = npc.id; f.target = [npc.x, npc.y];
      } else {
        this.talkTarget = null; f.target = grid;
      }
      f.solid = true; // 玩家自己點的：NPC 站着的格子走不上去（field.ts solid）
    }
    // 画面最下面的状态行（原版 ShowBottomLineString，y = 580）：平常显示自己，按转生次数着色；滑鼠停在别的东西上就改显示那个东西。
    // 写法（2026-11-28 用户定）：「家族」名字 贰转 125级 骑宠名——不写血和气，也不写骑宠的等级（ui.ts statusLineText）
    if (selfStatus) {
      const st = selfStatus, ride = pets?.pets.find((p) => p.state === "ride");
      ui.bottomDefault = statusLineText({ family: familyStatus && familyStatus.index > 0 ? familyStatus.name : "", name: st.name, trans: st.trans, level: st.level,
        ride: ride ? ride.freeName || ride.name : "" });
      ui.bottomDefaultColor = transColor(st.trans);
    }
    // 地上的东西与人物：滑鼠停着时显示名字/家族/转生/等级，人物按官方转生次数着色；别的玩家不显示耐久力与气（原版 mouse.cpp）。
    // 滑鼠停在窗口（含窗口的空白处）或对话框上时，不显示窗口后面的人
    const hov = !modal && !ui.overUi() ? f.actorAt(mouse.x, mouse.y) : null;
    if (hov && (hov.kind === "item" || hov.kind === "gold")) ui.bottomLine = hov.name;
    else if (hov && hov.kind === "pet") ui.bottomLine = `${hov.name}  Lv：${hov.level}`;
    else if (hov && hov.kind === "npc" && hov.name) {
      // 模拟玩家（带等级或显示用转数的 NPC）和别的玩家同一种写法、同一种颜色；普通 NPC 只写名字
      if (hov.trans > 0 || hov.level > 0) { ui.bottomLine = statusLineText({ family: hov.family, name: hov.name, trans: hov.trans, level: hov.level }); ui.bottomLineColor = transColor(hov.trans); }
      else ui.bottomLine = hov.name;
    }
    else if (hov && hov.kind === "player" && hov !== f.self) {
      ui.bottomLine = statusLineText({ family: hov.family, name: hov.name, trans: hov.trans, level: hov.level }); // 别的玩家同一种写法（不写骑宠）
      ui.bottomLineColor = transColor(hov.trans);
    }
    // 右键：点身边一格有地上的东西时捡起来（pc.cpp getItem → lssproto_PI_send），否则朝那格转身；0.5 秒内不重复发送（FIELD_BTN_PUSH_WAIT）
    const groundAt = (x: number, y: number) => [...f.actors.values()].some((a) => a.x === x && a.y === y && (a.kind === "item" || a.kind === "gold" || a.kind === "pet"));
    if (mouse.rightClicked && grid && f.self && !f.self.moving(now) && f.target === null && now - this.turnAt >= 500
      && Math.abs(grid[0] - f.self.x) <= 1 && Math.abs(grid[1] - f.self.y) <= 1 && groundAt(grid[0], grid[1])) {
      const own = grid[0] === f.self.x && grid[1] === f.self.y;
      const d = own ? -1 : dirTo(grid[0] - f.self.x, grid[1] - f.self.y);
      if (d >= 0) f.self.dir = d;
      app.net?.send({ t: "PickUp", dir: d });
      this.turnAt = now;
    }
    if (mouse.rightClicked && grid && f.self && !f.self.moving(now) && f.target === null && now - this.turnAt >= 500) {
      const d = dirTo(grid[0] - f.self.x, grid[1] - f.self.y);
      if ((grid[0] !== f.self.x || grid[1] !== f.self.y) && d !== f.self.dir) {
        f.self.dir = d;
        app.net?.send({ t: "Turn", dir: d });
        this.turnAt = now;
      }
    }
    if (this.talkTarget !== null) {
      const npc = f.actors.get(this.talkTarget), s = f.self;
      if (!npc || !s) this.talkTarget = null;
      else {
        // 走到旁边就说话；NPC 被围住（柜台、石圈）走不到旁边时，路走完停下后只要在 3 格内也送出，
        // 能不能说话由服务端按各种 NPC 的距离判定（记录点、传送员是前方 2 格，原版就能隔着柜台说话）
        const dist = Math.max(Math.abs(npc.x - s.x), Math.abs(npc.y - s.y));
        // 正好站在它身上（脚本走过来、登入时就在这一格）：先让到旁边一格再说话，不然面对不了它
        const side = dist === 0 && !s.moving(now) && f.target === null && f.solidNpcAt(npc.x, npc.y)
          ? [0, 1, 2, 3, 4, 5, 6, 7].map((d) => [s.x + MOVE[d][0], s.y + MOVE[d][1]] as [number, number]).find(([x, y]) => f.plainWalkable(x, y) && !f.solidNpcAt(x, y))
          : undefined;
        if (side) { f.target = side; f.solid = true; }
        else if (!s.moving(now) && (dist <= 1 || (f.target === null && dist <= 3))) {
          f.target = null;
          if (npc.x !== s.x || npc.y !== s.y) s.dir = dirTo(npc.x - s.x, npc.y - s.y);
          // 3.0+ 原版左键点击 NPC 走到面前默认冒泡 "hi"（不刷屏聊天栏、不受聊天音量误阻挡）
          s.speech = "hi"; s.speechUntil = now + 2000;
          app.net?.send({ t: "Talk", id: npc.id });
          this.talkTarget = null;
        } else if (!s.moving(now) && f.target === null) this.talkTarget = null; // 走不过去，放弃
      }
    }
    f.update(now);
    updatePalette(now, f.palette);
    const labels: Label[] = [];
    ui.quads.push(...f.build(now, 800, 600, labels));
    // 格子光标（CG_GRID_CURSOR，DISP_PRIO_GRID：画在地图和角色之上）；跟随模式下不显示
    if (grid && !this.moveMode) { const [gx, gy] = f.gridToScreen(grid[0], grid[1], now, 400, 324); ui.image(CG.GRID_CURSOR, gx, gy); }
    ui.bottomBar(); // 最下面的木纹底条：盖在地图上、垫在所有窗口下
    // 名字、聊天、楼层名都画在 2D 覆盖层（永远在窗口图上面），原版却在最底层（FONT_PRIO_BACK）会被窗口盖住：
    // 碰到窗口的就不画。遮挡区 = 上一帧画出的窗口（menus.rects，含道具说明浮窗、上方按钮列）+ 聊天记录窗口
    const cover: Rect[] = [...this.menus.rects, ...ui.prevWindowRects, ...(this.chatWnd ? [[60, 40, 740, 530] as Rect] : [])];
    // 名字的范围（画在 (x, y − 14) 置中）碰到窗口就不画，免得一半压在窗口边上
    const covered = (l: Label) => {
      const w = measure(l.text) / 2, top = l.bubble ? l.y - 70 : l.y - 14;
      return cover.some(([x1, y1, x2, y2]) => l.x + w > x1 && l.x - w < x2 && l.y > y1 && top < y2);
    };
    for (const l of labels) {
      if (modal || covered(l)) continue; // 对话框和窗口画在名字下面（名字在 2D 覆盖层），打开时先不画名字
      if (l.bubble && (l.x < -40 || l.x > 840 || l.y < -20 || l.y > 660)) continue; // 人走出画面就不画气泡（以前会贴在画面边上）
      if (l.bubble) {
        // 头顶气泡：每行最多约 16 个字，最多 4 行（折好的行记下来，不每帧重折）
        const { lines, w } = bubble(l.text), h = lines.length * 16 + 4;
        const x = Math.max(4 + w / 2, Math.min(796 - w / 2, l.x)), top = Math.max(4, l.y - 2 - h);
        ui.box(x - w / 2, top, x + w / 2, top + h, "rgba(0,0,0,0.6)", true);
        lines.forEach((t, i) => ui.texts.push({ x, y: top + 2 + i * 16, text: t, color: l.color, align: "center" }));
      } else ui.texts.push({ x: l.x, y: l.y - 14, text: l.text, color: l.color, align: "center" });
    }
    // 聊天栏：左下角最近几行（行数在系统 → 聊天设定里调）
    const end = chatLog.length - chatScroll, lines = settings.chatLines > 0 && !this.chatWnd ? chatLog.slice(Math.max(0, end - settings.chatLines), end) : []; // 完整记录开着时不画（会叠在一起）
    // 被窗口挡住的那几行不画（原版聊天字在窗口下面）
    lines.forEach((l, i) => drawChatLine(l, 548 - (lines.length - i) * 17, cover));
    drawShout();
    // 完整的聊天记录（额外新功能）：翻页钮上面的钮打开，列出最近 200 行
    if (chatLog.length > 0 && !this.chatWnd && ui.textButton(778, 473, "◆", FONT.YELLOW, "chat-all")) { this.chatWnd = true; this.chatWndScroll = 0; }
    if (ui.hovered("chat-all")) ui.bottomLine = "打开完整的聊天记录（最近 200 行）。";
    // 聊天信息上拉 / 下拉 / 恢复（menu.cpp _SA_LIAOTIAN_ 的三个钮在 (785, 505 / 530 / 555)；原版的图 55260.. 不在资源里，用文字）
    if (settings.chatLines > 0 && chatLog.length > settings.chatLines) {
      if (ui.textButton(778, 498, "▲", FONT.WHITE, "chat-up") && chatScroll < chatLog.length - settings.chatLines) chatScroll++;
      if (ui.textButton(778, 523, "▼", FONT.WHITE, "chat-down") && chatScroll > 0) chatScroll--;
      if (chatScroll > 0 && ui.textButton(778, 548, "●", FONT.YELLOW, "chat-reset")) chatScroll = 0;
      if (ui.hovered("chat-up")) ui.bottomLine = `聊天信息上拉，当前聊天信息位置 ${chatLog.length - chatScroll}`;
      if (ui.hovered("chat-down")) ui.bottomLine = `聊天信息下拉，当前聊天信息位置 ${chatLog.length - chatScroll}`;
      if (ui.hovered("chat-reset")) ui.bottomLine = "聊天信息正常显示";
    }
    // Mobile chat entry: open the existing HTML input and bring up the device keyboard.
    if (!this.input && !this.chatWnd && ui.textButton(700, 554, "[聊天]", FONT.YELLOW, "chat-open")) this.openChatInput();
    if (this.input) {
      ui.box(4, 550, 680, 574, "rgba(0,0,0,0.55)", true);
      // 频道：附近 → 队伍（组队时，CHAT_MODE）→ 家族（有家族时，TalkMode 3 的 /FM）→ 世界
      const inFamily = (familyStatus?.index ?? 0) > 0;
      if (ui.textButton(8, 554, { near: "[附近]", party: "[队伍]", family: "[家族]", world: "[世界]", allserv: "[星球]" }[this.channel], FONT.YELLOW, "chan")) this.cycleChannel();
      if (this.channel === "party" && !partyActive() || this.channel === "family" && !inFamily
        || HIDE_POST25_UI && (this.channel === "world" || this.channel === "allserv")) this.channel = "near";
    }
    // 右上角：楼层名与坐标（已移除多余的矩形经验状态栏与任务追踪）。
    // 任何窗口开着（含 ESC 系统菜单的子窗口、快捷传送窗、上方按钮的选单 / 游戏设定、聊天记录、对话框）都不画，免得压在窗口上
    const s = f.self;
    const anyWindow = this.menus.windowOpen() || this.panel.etcOpen || this.chatWnd || modal !== null;
    if (s && !anyWindow) {
      const label = `${f.floorName}  ${s.x},${s.y}`;
      ui.text(792 - measure(label), 68, label, FONT.WHITE);
    }
    this.menus.systemAbove = modal !== null; // NPC 窗口开着：ESC 菜单留到 drawModal 之后再画（盖在 NPC 窗口上面）
    this.menus.frame();
    this.panel.frame(this.menus.rects);
    // 每個可拾取的地上道具／石幣／寵物，在物件旁邊直接顯示專屬拾取按鈕。
    const pickupSelf = f.self;
    if (pickupSelf && !pickupSelf.moving(now) && !battle && !modal && !this.menus.windowOpen() && !this.panel.etcOpen && !this.chatWnd) {
      for (const a of f.actors.values()) {
        if (a.kind !== "item" && a.kind !== "gold" && a.kind !== "pet") continue;
        if (Math.max(Math.abs(a.x - pickupSelf.x), Math.abs(a.y - pickupSelf.y)) > 1) continue;
        const [px, py] = f.gridToScreen(a.x, a.y, now, 400, 324);
        const bx = Math.max(8, Math.min(690, px + 24));
        const by = Math.max(82, Math.min(510, py - 8));
        const id = `ground-pickup-${a.id}`;
        ui.box(bx, by, bx + 102, by + 34, "rgba(20,35,18,0.96)", true);
        ui.box(bx, by, bx + 102, by + 34, "#ffe36b", false);
        ui.hitBox(bx, by, bx + 102, by + 34, id);
        ui.text(bx + 10, by + 8, "拾取", FONT.YELLOW, undefined, 20);
        if (ui.clicked(id)) {
          const d = a.x === pickupSelf.x && a.y === pickupSelf.y ? -1 : dirTo(a.x - pickupSelf.x, a.y - pickupSelf.y);
          app.net?.send({ t: "PickUp", dir: d });
          this.turnAt = now;
        }
      }
    }
    if (this.chatWnd) this.chatWindow();
    if (keyPressed.has("Ctrl+q") && !modal && !this.input) this.panel.toggleEtc(); // JOY_CTRL_Q：游戏设定
  }

  // 画面上方的按钮（fieldpanel.ts）
  private panel = new FieldPanel({
    ui, floor: () => field?.floor ?? -1,
    hidden: () => this.menus.windowOpen() || modal !== null,
    inParty: partyActive, isLeader: () => partyActive() && party[0]?.id === field?.self?.id,
    front: () => {
      const s = field?.self;
      if (!s || !field) return null;
      const fx = s.x + MOVE[s.dir][0], fy = s.y + MOVE[s.dir][1];
      for (const a of field.actors.values()) if (a.kind === "player" && a.x === fx && a.y === fy) return { battle: a.battle > 0 };
      return null;
    },
    walking: () => !!field?.self?.moving(performance.now()),
    etc: () => etcFlag,
    setEtc: (flags) => app.net?.send({ t: "SetFlags", flags }),
    setEtcLocal: (flags) => {
      if (etcFlag & ETC.SAVE && !(flags & ETC.SAVE) && chatSaved.length) saveChatFile(); // 关掉对话储存：把记下的对话存成文件（原版 chat\\<类型><年月日>.TXT）
      etcFlag = flags;
    },
    party: (join) => app.net?.send({ t: "Party", request: join ? 1 : 0 }),
    trade: () => app.net?.send({ t: "Trade", cmd: "request", slot: 0, amount: 0 }),
    auction: () => sendCmd("/ps_auction"), // 左上角菜单的「拍卖」：开拍卖行窗口（服务端 pswin3_auction.go，战斗中不能开）
    joinBattle: () => app.net?.send({ t: "JoinBattle" }),
    duel: () => app.net?.send({ t: "Duel" }),
    family: () => this.menus.openFamily(),
    inFamily: () => (familyStatus?.index ?? 0) > 0,
    // 右上角日月转盘：户外（楼层没有固定调色板）给石器时间的「时」，房间等固定调色板的楼层给 −1（画 26121）
    saHour: () => field && field.palette < 0 ? saHour(performance.now()) : -1,
    broadcast: () => familyStatus?.channel === 5,
    actions: () => this.menus.actions.toggle(),
    quests: () => this.menus.toggleQuests(),
    system: () => this.menus.toggleSystem(),
    menuWindow: (kind) => {
      const m = this.menus;
      if (kind === "status") return { open: m.statusOpen, toggle: () => m.toggleStatus() };
      if (kind === "pets") return { open: m.petWnd.open, toggle: () => m.togglePets() };
      if (kind === "items") return { open: m.items.open, toggle: () => m.toggleItems() };
      return { open: m.albumOpen(), toggle: () => m.toggleAlbum() };
    },
    chat,
    openClone: () => this.menus.openClone(),
  });

  private sendChat() {
    const text = this.input?.value.trim();
    if (text) {
      if (chatHistory[chatHistory.length - 1] !== text && !/^\[.*\]$/.test(text)) { chatHistory.push(text); while (chatHistory.length > 64) chatHistory.shift(); }
      app.net?.send({ t: "Chat", channel: this.channel, text, color: settings.chatColor, area: settings.voice });
    }
    this.input?.remove();
    this.input = null;
  }
}

// ---------------------------------------------------------------------------

let screen: Screen = { frame() {} };
let lastTell = ""; // 上次密语我的人（Ctrl+R 回话）
let frames = 0, fps = 0, fpsAt = performance.now(), workMs = 0;
let closePendingAt = 0;       // 窗口数减少的时刻（关窗口的声音等 80 毫秒再放）
const DEBUG = params.has("debug");
const hud = document.getElementById("hud"); // ?debug 的效能数据（index.html #hud，平常是空的、不显示）
let hudText = "";

let lastFrameErrorLogAt = 0;
let lastRafAt = 0; // 浏览器上一次按画面刷新叫到 frame 的时刻（performance.now）：后台保活看它判断画面刷新是不是停了
function frame(now: number) {
  lastRafAt = performance.now();
  try {
    runFrame(now);
  } catch (e) {
    // runFrame 的外围步骤失败时，把错误显示在画布外；控制台日志节流，避免每帧刷屏。
    const message = e instanceof Error ? `${e.name}: ${e.message}` : String(e);
    showRuntimeFault("遊戲更新發生錯誤（動畫循環仍會繼續）：\\n" + message);
    const at = performance.now();
    if (at - lastFrameErrorLogAt > 5000) {
      lastFrameErrorLogAt = at;
      console.error("[SA frame] 单帧更新失败，下一帧继续", e);
    }
  } finally {
    requestAnimationFrame(frame);
  }
}
function runFrame(now: number) {
  const workAt = performance.now();
  ui.begin();
  // NPC 窗口和 ESC 菜单同时开着时，ESC 菜单在最上面：Esc 先关它，不让 NPC 窗口抢到这一下
  if (modal && activeMenus?.systemOpen && keyPressed.has("Escape")) { activeMenus.closeSystem(); uiSe(203); keyPressed.delete("Escape"); }
  if (!(screen instanceof FieldScreen) && !battle) updatePalette(now, 0); // 登录画面固定用 0 号调色板（PaletteChange(DEF_PAL)）
  try {
    screen.frame(now);
    updateMobileStick();
    if (battle?.quick) battle.quickFrame(now); // 快速战斗：画面还是地图，战斗在背后一口气打完
  } catch (e) {
    // 场景更新异常原本只写入控制台；同步显示在画布外，便于手机端直接回报。
    const message = e instanceof Error ? `${e.name}: ${e.message}` : String(e);
    showRuntimeFault("場景更新錯誤：\\n" + message);
    const at = performance.now();
    if (at - lastFrameErrorLogAt > 5000) {
      lastFrameErrorLogAt = at;
      console.error("[SA screen.frame] 场景更新失败", e);
    }
  }
  drawModal();
  // ESC 系统菜单盖在 NPC 窗口上面：modal 画完之后才画系统窗口（战斗中走 battleSystemFrame 那条）
  if (activeMenus?.systemOpen && (screen instanceof FieldScreen || battle)) activeMenus.frameSystemAbove(!!battle && !(screen instanceof FieldScreen));
  if (field && (screen instanceof FieldScreen || battle)) {
    // 临时提示（notice）：没有悬停说明时盖过平常的人物状态
    if (now < statusNotice.until) { ui.bottomDefault = statusNotice.text; ui.bottomDefaultColor = FONT.YELLOW; }
  }
  // 进出场景/切图官方黑幕过场（先短暂全黑 90ms 再平滑淡入 290ms，消除生硬硬切感）
  const warpAge = now - warpFadeAt;
  if (warpAge >= 0 && warpAge < 380) {
    const alpha = warpAge < 90 ? 0.96 : 0.96 * (1 - (warpAge - 90) / 290);
    ui.box(0, 0, 800, 600, `rgba(0,0,0,${Math.max(0, alpha).toFixed(3)})`, true);
  }
  // 开关窗口的声音（202 / 203），这一帧没有别的界面音效时，点到按钮放 217
  const open = (modal ? 1 : 0) + (screen instanceof FieldScreen ? screen.openCount() : 0);
  // 关闭非 NPC 菜单窗口（背包、状态、宠物等）立即播放关闭音效 203；NPC 窗口换页短暂延后 80ms 避免重音
  if (open > openPrev) { closePendingAt = 0; uiSe(202); }
  else if (open < openPrev) {
    if (modal) closePendingAt = now;
    else { closePendingAt = 0; uiSe(203); }
  }
  if (closePendingAt && now - closePendingAt >= 80) { closePendingAt = 0; uiSe(203); }
  openPrev = open;
  if (ui.clickSound && !uiSeFrame) audio.se(217);
  uiSeFrame = false;
  audio.update(now);
  ui.end();
  fitView(canvas);
  renderer.draw(ui.quads, [0, 0, 0]);
  fitOverlay(overlay, ctx2d);
  ctx2d.clearRect(0, 0, 800, 600);
  drawOverlay(ctx2d, ui);
  InputBox.layoutAll();
  keyPressed.clear();
  assets.tick();
  frames++;
  workMs = workMs * 0.95 + (performance.now() - workAt) * 0.05; // 每帧 JS 的耗时（平滑）：显示器或浏览器限了帧率时，看它才知道还有多少余裕
  if (now - fpsAt >= 1000) { fps = frames; frames = 0; fpsAt = now; }
  if (DEBUG && hud) { const t = debugText(now); if (t !== hudText) hud.textContent = hudText = t; } // 只有 ?debug 才写，内容变了才写
}

/**
 * 后台保活：整个游戏（走路、原地遇敌后的战斗决策、快速战斗、外挂脚本要看的画面状态）都由每帧的 runFrame 推动，
 * 而浏览器在页面没被显示时（切到别的分页、窗口最小化或被完全盖住、屏幕关掉）会停掉 requestAnimationFrame，挂机就停了。
 * 这里另开一个 Worker 当节拍器（Worker 里的定时器不受页面隐藏的限速影响），发现画面刷新停了超过 KEEPALIVE_STALL_MS，
 * 就由它来推一帧；页面正常显示时它什么都不做。浏览器被系统整个挂起（电脑睡眠）时谁也推不动，那要靠系统别睡眠。
 */
const KEEPALIVE_TICK_MS = 100, KEEPALIVE_STALL_MS = 250;
let keepAliveFrames = 0; // 由后台保活推的帧数（?debug 与测试用）
function startKeepAlive() {
  const onTick = () => {
    if (performance.now() - lastRafAt < KEEPALIVE_STALL_MS) return; // 画面刷新还在跑：不插手
    keepAliveFrames++;
    try {
      runFrame(performance.now()); // 停了：每个节拍推一帧（一秒十帧，够走路、战斗决策与脚本用）
    } catch (e) {
      // Worker 回呼中的单帧错误不能中断后续保活节拍。
      console.error("[SA keepalive] 单帧更新失败", e);
    }
  };
  bgSetInterval(onTick, KEEPALIVE_TICK_MS);
  (window as unknown as Record<string, unknown>).__saKeepAlive = () => ({ frames: keepAliveFrames, rafAgoMs: Math.round(performance.now() - lastRafAt), hidden: document.hidden, worker: bgWorkerActive() });
}

/** ?debug 的两行：画面效能；与服务端的往来（最近 2 分钟平均，KB 是压缩前的 JSON 大小，net.ts trafficRates） */
function debugText(now: number): string {
  const t = trafficRates();
  return `${fps} fps  每帧 ${workMs.toFixed(1)} ms  ${renderer.drawCalls} 次绘制  输出 ${canvas.width}×${canvas.height}  显存 ${assets.pageCount} 页 ${Math.round(assets.gpuBytes / 1048576)} MB  加载中 ${assets.pending}  SA 时 ${saHour(now)}
`
    + `服务端（近 ${Math.round(t.span)} 秒）  收 ${t.inMsg.toFixed(1)} msg/s ${t.inKB.toFixed(2)} KB/s  送 ${t.outMsg.toFixed(1)} msg/s ${t.outKB.toFixed(2)} KB/s（压缩前）`;
}

/** 进登录画面前的加载画面：先读资源索引，再把界面用的核心图集页传进显存（画在 2D 覆盖层上，进度 0..1） */
function drawLoading(text: string, p: number) {
  fitOverlay(overlay, ctx2d);
  ctx2d.clearRect(0, 0, 800, 600);
  ctx2d.font = `${FONT_SIZE}px ${FONT_FAMILY}`;
  ctx2d.textAlign = "center";
  ctx2d.textBaseline = "top";
  ctx2d.fillStyle = "#fff";
  ctx2d.fillText(text, 400, 270);
  ctx2d.strokeStyle = "#a0a0a4";
  ctx2d.strokeRect(200.5, 300.5, 400, 14);
  ctx2d.fillStyle = "#a0f43a";
  ctx2d.fillRect(202, 302, Math.round(396 * Math.max(0, Math.min(1, p))), 10);
  ctx2d.fillStyle = "#fff";
  ctx2d.fillText(`${Math.floor(p * 100)}%`, 400, 324);
  ctx2d.textAlign = "left";
}

(async () => {
  try {
    fitView(canvas);
    renderer.draw([], [0, 0, 0]);
    drawLoading("正在读取资源索引……", 0);
    await assets.init((p) => drawLoading("正在读取资源索引……", p * 0.15));
    const n = assets.coreCount;
    await assets.preloadCore((p) => drawLoading(`正在加载界面资源（${Math.round(p * n)} / ${n}）……`, 0.15 + p * 0.85));
  } catch (e) {
    ctx2d.fillStyle = "#fff";
    ctx2d.font = `${FONT_SIZE}px ${FONT_FAMILY}`;
    ctx2d.fillText(`资源加载失败：${(e as Error).message}`, 20, 30);
    return;
  }
  app.go(new LoginScreen(app));
  requestAnimationFrame(frame);
  startKeepAlive();
  // 原版鼠标光标（CG_MOUSE_CURSOR，原版画在鼠标点 +16,+16 处）。做成 CSS 光标由系统绘制，不随帧率卡顿
  const cur = await assets.imageCanvas(CG.MOUSE_CURSOR);
  if (cur) {
    const [c, ox, oy] = cur;
    const hx = Math.max(0, Math.min(c.width - 1, -(16 + ox))), hy = Math.max(0, Math.min(c.height - 1, -(16 + oy)));
    gameCursor = `url(${c.toDataURL()}) ${hx} ${hy}, auto`;
  }
  applyCursor();
})();

// 滑鼠设定：正常 = 原版光标，平滑 = 系统光标
let gameCursor = "auto";
function applyCursor() { canvas.style.cursor = settings.smoothCursor ? "auto" : gameCursor; }

// 调试与自动化测试入口
(globalThis as any).sa = { app, ui, get field() { return field; }, get battle() { return battle; }, get screen() { return screen; }, assets, renderer, shop, audio };

// ASSA / STA 完整外挂 + 战斗信息监控 + 战斗设置 + 平时/料理 + .asc脚本引擎 + 实时 GM 控制台侧边栏
// 外挂地图页用的地块颜色（原版自动地图 getAutoMapColor：每个地图图号不透明像素的平均色）
const assaTileColors = new TileColors(assets, ASSETS);
const assaPanel = new AssaPanel({
  tileColor: (n) => assaTileColors.color(n),
  tileColorVersion: () => assaTileColors.version,
  mapReq: (floor, x1, y1, x2, y2) => app.net?.send({ t: "MapReq", floor, x1, y1, x2, y2 }),
  petSprite: (sprite) => petStillCanvas(assets, sprite),
  // 外挂的地图页（原本游戏内的地图窗口移到这里当参考）：这层看过的格子 + 画面上的 NPC / 玩家
  floorMap: () => {
    const f = field;
    if (!f || f.floor < 0) return null;
    const v = f.floorView(f.floor);
    if (!v) return null;
    const marks = [...f.actors.values()].filter((a) => a !== f.self && (a.kind === "npc" || a.kind === "player"))
      .map((a) => ({ name: a.name, x: a.x, y: a.y, kind: a.kind }));
    return { floor: f.floor, name: f.floorName, w: v.w, h: v.h, version: v.version, walk: v.walk, tiles: v.tiles, objs: v.objs, self: f.self ? [f.self.x, f.self.y] : null, marks };
  },
  charName: () => selfStatus?.name ?? "",
  status: () => selfStatus,
  inv: () => inventory.items,
  gold: () => inventory.gold,
  floor: () => field?.floor ?? -1,
  floorEntry: () => floorEntry,
  plainWalkable: (x, y) => field?.plainWalkable(x, y) ?? false,
  pos: () => [field?.self?.x ?? 0, field?.self?.y ?? 0],
  isBattle: () => !!battle,
  isMoving: () => !!field?.self?.moving(performance.now()),
  partyCount: () => party.filter(Boolean).length || 1,
  nearbyNpcs: () => field ? [...field.actors.values()].map((a) => ({ id: a.id, name: a.name, x: a.x, y: a.y, kind: a.kind })) : [],
  // 宠物技能店（饲育员）的窗口也交给脚本（petskill 指令要读店里的技能表、回传要学的技能）
  currentNpcWin: () => modal?.kind === "npc" ? modal.win : modal?.kind === "petskill" ? petSkillShop.win : null,
  currentShopWin: () => shop.win,

  walkTo: (x, y, avoidWarps) => { if (field) { field.target = [x, y, avoidWarps]; field.solid = false; } }, // 脚本走路照旧只看地形（field.ts solid）
  turn: (dir) => app.net?.send({ t: "Turn", dir }),
  talk: (id) => app.net?.send({ t: "Talk", id }),
  quests: () => questLog,
  replyNpc: (win, button, data) => { modal = null; petSkillShop.close(); app.net?.send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button, data }); },
  replyShop: (win, data) => { shop.close(); modal = null; app.net?.send({ t: "NpcWindowReply", id: win.id, seq: win.seq, button: 0, data }); },
  useItem: act.itemUse,
  usePanelItem: (slot) => { if (screen instanceof FieldScreen) screen.menus.items.usePanelItem(slot); },
  moveItem: act.itemMove,
  dropItem: (slot) => app.net?.send({ t: "ItemDrop", slot }),
  useMagic: act.magicUse,
  pickUp: (dir) => app.net?.send({ t: "PickUp", dir }),
  statUp: act.statUp,
  petState: act.petState,
  petRide: act.petRide,
  petRename: act.petRename,
  dropPet: (slot) => app.net?.send({ t: "PetDrop", slot }),
  petSkillUse: act.petSkillUse,
  returnHome: act.returnHome,

  autoBattle: () => settings.autoBattle,
  setAutoBattle: (on) => setAutoBattle(on, true),
  quickBattle: () => settings.quickBattle,
  setQuickBattle: (on) => {
    settings.quickBattle = on;
    saveSettings();
    chat(on ? "快速战斗开启" : "快速战斗关闭", FONT.YELLOW);
  },
  autoEncount: () => stayEncount,
  setAutoEncount: (on) => {
    stayEncount = on;
    stayFloor = on ? (field?.floor ?? -1) : -1;
    // 注意：若服务端已下发待播 BattleStart，不可丢弃 pendingBattleStart，否则会造成客户端/服务端战斗状态失步
    const encMs = assaPanel.getQuickDelays().encount;
    sendCmd(on ? `/eo on ${encMs}` : "/eo off");
    assaPanel.render();
  },
  notice: (text) => notice(text),
  floorName: () => field?.floorName ?? "",
  sendChat: (text) => app.net?.send({ t: "Chat", channel: "near", text, color: settings.chatColor, area: 0 }),
  pets: () => pets?.pets ?? [],
  poolPets: () => poolPets,
  // 脚本的小纸条（一条龙记存进寄放的道具）：存在浏览器里，一个键一份
  loadMemo: (k) => { try { return localStorage.getItem(`sa.assa.memo.${k}`); } catch { return null; } },
  saveMemo: (k, v) => { try { localStorage.setItem(`sa.assa.memo.${k}`, v); } catch { /* ignore */ } },
  log: (text) => chat(`[ASSA] ${text}`, FONT.AQUA),
});
(globalThis as any).sa.assa = assaPanel;
