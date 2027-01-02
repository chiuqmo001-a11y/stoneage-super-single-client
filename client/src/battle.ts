// 战斗画面，按原客户端的语义实现：
//   战斗背景    battlemap.cpp ReadBattleMap：battleNN.sab（"SAB " + 20×20 地块图号，BE u16），斜向铺开
//   站位        oft.cpp oft_test：己方在右下、敌方在左上，每排 5 人，monster_place_no 决定中间优先
//   指令面板    battlemenu.cpp BattleMenuProc：CG_BTL_BUTTON_*，从右侧滑入；选攻击后点目标（BattleTargetSelect）
//   倒数        BattleCntDownDisp：CG_CNT_DOWN_0..9，30 秒
//   血条        HpMeterDisp：己方头顶的 CG_BATTLE_BAR_*，绿线 HP、黄线 MP
//   伤害数字    damage_num：红色数字上浮；Miss / Guard / Escape 等用 CG_ICON_*
//   命中特效    set_hit_mark：CG_HIT_MARK_22（被防御时 _12）三帧递减；会心一击放出 5 个 CG_HIT_MARK_01 火花
//   异常状态    头顶 64 像素处的状态动画（SPR_poison / shock / sleep / stone / drunk / conf）
//   偷袭        SurprisalDisp：" 遭敌偷袭 " / "出其不意的攻击"
//   自动战斗    系统菜单的"自动战斗"（原版 AI_SELECT）：照"战斗设定"补血、复活、补气、攻击或逃跑（ai.ts）
// 每回合服务端给出按速度排好的行动列表（BattleTurn），这里按顺序播放：
// 攻击者走到目标面前 → 攻击动画 → 在动画的命中帧（事件 10000..10099）让目标受伤 / 闪避 → 走回原位；连击时中途不走回去。

import { ANIM, findAction, type AnimAction, type Assets } from "./assets.ts";
import { sfx, setSfx } from "./audio.ts";
import type { BattleEvent, BattleFighter, InvItem, PetInfo, S2CBattleEnd, S2CBattleJoin, S2CBattleSquad, S2CBattleStart, S2CBattleTurn, S2CInventory, S2CPets, SquadUnit } from "./proto.gen.ts";
import { battleItems } from "./items.ts";
import { album } from "./album.ts";
import type { AiSettings } from "./ai.ts";
import { smartChoose, newCaptureState, type AiMemory, type SmartFighter } from "./aismart.ts";
import { FONT, SYS, boxColor, coveredBy, measure, splitBytes, type Rect, type Ui } from "./ui.ts";

const CG = {
  BTN_ATTACK: 25100, BTN_JUJUTU: 25102, BTN_CAPTURE: 25104, BTN_HELP: 25106, BTN_GUARD: 25108,
  BTN_ITEM: 25110, BTN_PET: 25112, BTN_ESCAPE: 25114, BTN_BASE: 25116, BTN_CROSS: 25117,
  PET_BTN_BASE: 25140, PET_BTN_WAZA: 25141, PET_BTN_CANCEL: 25143,
  PET_WAZA_WND: 26130, PET_WAZA_BAR_1: 26131, CLOSE_BTN: 26042, // directdraw.cpp SetAnimTbl 的 8 位图分支
  CNT_DOWN_0: 25900,
  BAR_PLAYER: 26019, BAR_PET: 26014,
  ICON_MISS: 26504, ICON_FAIL: 26505, ICON_GET: 26506, ICON_COUNTER: 26507, ICON_NO: 26509, ICON_GUARD: 26510,
  ICON_ESCAPE: 26511, ICON_CAPTURE: 26512, ICON_LEAVE: 26513, ICON_GUARD_BREAK: 26514, ICON_COME_ON: 26501, ICON_GO: 26502,
  HIT_MARK_00: 25500, HIT_MARK_01: 25501, HIT_MARK_10: 25502, HIT_MARK_12: 25504, HIT_MARK_20: 25505, HIT_MARK_22: 25507,
};
// 异常状态动画（oft.cpp set_single_jujutsu），下标为状态编号 1 毒 2 麻 3 眠 4 石 5 醉 6 乱 7 虚 8 剧 9 障 10 默
const STATUS_SPR = [0, 100555, 100551, 100553, 100550, 100552, 100554, 101420, 101417, 101421, 101419];
const ST_NOCAST = 10;
// 咒术（battlemenu.cpp BattleButtonJujutsu）：窗口 MakeWindowDisp(520, 140, 271, 281)（_NEW_WIN_POS_，不平移），底图 CG_JUJUTU_WND
const JUJUTU = { WND: 26068, X: 520, Y: 140, W: 271, H: 281, EFFECT_USER: 100600 };
// MAGIC_TARGET_*（magic.h）与 MAGIC_FIELD_MAP
const M_MYSELF = 0, M_OTHER = 1, M_ALLMYSIDE = 2, M_ALLOTHERSIDE = 3, M_ALL = 4, M_WHOLEOTHERSIDE = 8, M_SINGLE = 9, M_ONE_ROW = 10, M_ALL_ROWS = 11;
const MAGIC_FIELD_MAP = 2;
const ITEM_EFFECT_USER = 100612; // SPR_item3
const ELEM = ["", "地", "水", "火", "风"];
// 换宠物（BattleButtonPet）：MakeWindowDisp(520, 160, 271, 281)（不平移），底图 CG_BTL_PET_CHANGE_WND，收回钮 CG_BTL_PET_RETURN_BTN
const PETCHG = { WND: 26040, RETURN_BTN: 26041, X: 520, Y: 160, W: 271, H: 281 };
const ATR_ICONS: [number, number][] = [[25120, 25122], [25123, 25125], [25126, 25128], [25129, 25131]]; // CG_ATR_ICON_*_BIG / _SML

// oft.cpp 的站位：四排的起点与间距（800×600 模式，己方加了 DISPLACEMENT）
const ROWS: [number, number, number, number][] = [
  [613, 552, 32, -24],  // 0..4  己方人物
  [453, 528, 64, -48],  // 5..9  己方宠物
  [37, 198, 32, -24],   // 10..14 敌方后排
  [69, 298, 64, -48],   // 15..19 敌方前排
];
const PLACE = [2, 1, 3, 0, 4, 7, 6, 8, 5, 9, 12, 11, 13, 10, 14, 17, 16, 18, 15, 19]; // monster_place_no
function slotPos(slot: number): [number, number] {
  const place = PLACE[slot], row = Math.floor(place / 5), i = place % 5;
  const [x, y, dx, dy] = ROWS[row];
  return [x + dx * i, y + dy * i];
}

const HIT_EVENT = (e: number) => e >= 10000 && e < 10100;
/** 攻击动画中间的命中（10100 + 武器种类）：很多怪物、宠物的攻击是连打几下，最后一下才是 HIT_EVENT（例：帖拉所伊朵 = 六下 10101 再一下 10001） */
export const MID_HIT_EVENT = (e: number) => e >= 10100 && e < 10200;
/**
 * 一个攻击动作里，到第 upto 帧为止还没演过的中间命中记号（from = 上次看到第几帧的下一帧），遇到最后一下（HIT_EVENT）就停。
 * 回传 [记号们, 下次从第几帧看起, 是否碰到最后一下]。画面帧率比动画慢、一次跳过好几帧时，跳过的那几下也要补演。
 */
export function midHitsBetween(frames: readonly (readonly number[])[], from: number, upto: number): [number[], number, boolean] {
  const out: number[] = [];
  let k = Math.max(0, from);
  for (; k <= upto && k < frames.length; k++) {
    const ev = frames[k][3];
    if (HIT_EVENT(ev)) return [out, k, true];
    if (MID_HIT_EVENT(ev)) out.push(ev);
  }
  return [out, k, false];
}

/**
 * play_damage（oft.cpp 1097）：挨打的声音按攻击动画的命中帧记号（武器种类）：10000 空手 250、10001 爪 254、10002 斧 / 10003 棍 251、
 * 10004 枪 252、10005 弓 / 10006 投掷斧 没有、10007 咒术 254，其余 250；10100 以上（连击）先减 100。
 */
function damageSe(marker: number): number {
  const m = marker >= 10100 ? marker - 100 : marker;
  return ({ 10000: 250, 10001: 254, 10002: 251, 10003: 251, 10004: 252, 10005: 0, 10006: 0, 10007: 254 } as Record<number, number>)[m] ?? 250;
}
const FRAME = 1000 / 60;
/**
 * 战斗演出的速度倍数（额外新功能，rules.battleSpeed，和地图上的 walkSpeed 分开），BattleStart.speed 是它的百分比：
 * 走动（moveStep、walkStep）、走路与攻击等动作的动画（Fighter.frame）都按它加速；站立、倒地的循环动画照常速。
 */
let speedMul = 1;
const battleSpeed = () => speedMul;
export function setBattleSpeed(v: number) { speedMul = Math.max(0.25, Math.min(16, v)); }
/** 动作每帧时长（ms）：站立/倒地不随战速；走路按完整 battleSpeed；攻击/挨打/防御/施法等动作最高按 3.8× 加速且每帧保底 ≥ 17ms（speed≤1 时保持原版），保证 60Hz 下帧帧完整且出招干净利落。 */
export function animFrameMs(ticks: number, action: number, walkFast: boolean, speed = battleSpeed()): number {
  const base = Math.max(1, ticks) * FRAME;
  if (action === ANIM.STAND || action === ANIM.DEAD) return base;
  if (action === ANIM.WALK) return base / (walkFast ? 2 : 1) / speed;
  if (speed <= 1) return base / speed;
  return Math.max(Math.min(base, 17), base / Math.min(speed, 3.8));
}
/**
 * 目标挨打时的 hit stop（原地抖动）时长 ms：原版 8 帧（会心 32 帧），随战速缩放，和攻击者那边的定顿（a.freeze）同一个算式。
 * 目标被打死时战斗时钟会在这段时间里只走 1/4（slowUntil），所以这个值也决定击杀慢动作的真实耗时（原版演出保留，只是基数随战速变短）。
 * 战速 1 时除数为 1，与原版相同。
 */
export function hitStopMs(crit: boolean, speed: number): number {
  return (crit ? 32 : 8) * FRAME / Math.max(1, speed * 0.75);
}
/**
 * 一下命中演出里被打的人该摆的姿势：处于防御（guarded）或整下被挡（result=guard）时是防御动作，否则是挨打动作。
 * 单人攻击（applyHit）与合击里每一个中间合击者共用这一条，免得合击打到防御中的敌人时只有最后一下才有防御动作。
 */
export function hitPose(e: { result: string; guarded: boolean }): "guard" | "damage" {
  return e.guarded || e.result === "guard" ? "guard" : "damage";
}
/**
 * 挨打击退后走回哪里：站在自己原位（离原位 ≤ 8 像素）就回原位；站在别处（刚走到对方面前攻击的人挨了还击、守护者）就回挨打前站的地方，
 * 不能一路走回自己的原位（那样下一轮还击会从老远的原位出手，而且他的击退动作要走很久才结束）。
 */
/**
 * 一下打飞（ATT_AKO2，原版 oft.cpp case 55 的 ATR_AKO_FLG == 2）：不是直线飞出去，而是撞到画面的上、右、下、左边缘就反弹
 * （crs_bound_tbl 就是把那个方向的分量反过来），每弹一次放 SE 66，弹满 3 次之后才真的飞出画面；人在空中一帧转一个方向。
 * 速度是 SPD 63 = 每帧 15.75 像素。飞出画面外 106 像素（SCREEN_OUT）才算离场，而且只在弹满之后才看。
 */
/**
 * 被打飞时往哪边飞：原版只有八个方向，取的是打他那个人面朝的方向（挨打的 CRS = crs_change_tbl2[攻击者 CHR_ANG]，
 * oft.cpp:111-112、:7289），斜向时横竖等幅。下标是朝向 0..7（0 朝下、2 朝左、4 朝上、6 朝右）。
 */
const D = Math.SQRT1_2;
export const FLY_DIR: [number, number][] = [[0, 1], [-D, D], [-1, 0], [-D, -D], [0, -1], [D, -D], [1, 0], [D, D]];

export const SPIN_FLY = { w: 800, h: 600, out: 106, bounces: 3, speed: 63 / 4 };
export interface SpinFly { x: number; y: number; vx: number; vy: number; bounces: number; acc: number; ms: number }
/** 往前飞 dt 毫秒；这一步撞到边缘反弹了回 true（一步最多弹一次，和原版一帧只看一条边一样，顺序：上、右、下、左）。 */
export function spinFlyStep(s: SpinFly, dt: number): boolean {
  s.x += s.vx * dt; s.y += s.vy * dt; s.ms += dt;
  if (s.bounces >= SPIN_FLY.bounces) return false;
  if (s.vy < 0 && s.y <= 0) s.vy = -s.vy;
  else if (s.vx > 0 && s.x >= SPIN_FLY.w) s.vx = -s.vx;
  else if (s.vy > 0 && s.y >= SPIN_FLY.h) s.vy = -s.vy;
  else if (s.vx < 0 && s.x <= 0) s.vx = -s.vx;
  else return false;
  s.bounces++;
  return true;
}
/** 弹满之后飞出画面外就离场；保底：飞了 8 秒还没出去（不该发生）也算离场，免得战斗卡住。 */
export function spinFlyGone(s: SpinFly): boolean {
  if (s.ms > 8000) return true;
  return s.bounces >= SPIN_FLY.bounces
    && (s.x > SPIN_FLY.w + SPIN_FLY.out || s.x < -SPIN_FLY.out || s.y > SPIN_FLY.h + SPIN_FLY.out || s.y < -SPIN_FLY.out);
}

export function knockbackRest(x: number, y: number, homeX: number, homeY: number): [number, number] {
  return Math.hypot(x - homeX, y - homeY) <= 8 ? [homeX, homeY] : [x, y];
}
/** 战斗收场：最后一下演完后的静止时间 ms（战速 1 时 700，与原版相同；战速越快越短） */
export function endIdleMs(speed: number): number { return 700 / Math.max(1, speed * 0.85); }
/** 战斗收场：淡出黑幕的时间 ms（战速 1 时 350，与原版相同；战速越快越短） */
export function exitFadeMs(speed: number): number { return EXIT_FADE_MS / Math.max(1, speed * 0.85); }
/** 远程武器的飞行物（anim_tbl.h）：箭 CG_ARROW_00..15 按 32 方向的 crs/2 选图、影子 +20；碎石器 25785 / 影子 25786；投掷斧 SPR_ono / SPR_onokage。
 *  回力镖 SPR_boomerang 100502 在这套（和 8.0 的）客户端资源里都没有，照原版代码里留的备选改用投掷斧的图。 */
/** 光 / 镜 / 守挨打的记号（set_guard_mark）、攻击者头上的技能图示（set_damage_num 的图示型）、倒地的星星、属性反转、战场属性 */
const FX = { MIRROR: 100650, BARRIER: 100651, ABSORB: 100652, STAR: 100501, REVERSE: 100556, FIELD: 100600, ATR_ICON: 25131 };
const SKILL_ICON: Record<number, number> = { 1: 26514, 2: 101415, 3: 101403, 4: 101404, 5: 101402, 6: 101405, 7: 101408, 8: 101409, 9: 101407, 10: 101410, 11: 25869, 12: 101418 };
const MISSILE = { ARROW: 25630, STONE: 25785, STONE_SHADOW: 25786, AXE: 100504, AXE_SHADOW: 100505, BOOMERANG: 100502, SPEED: 32 };
const ANGRY = 8; // loadsprbin.h ANIM_ANGRY

// PETSKILL_TARGET_*（pet_skill.h）与 PETSKILL_FIELD_MAP
const T_MYSELF = 0, T_OTHER = 1, T_ALLMYSIDE = 2, T_ALLOTHERSIDE = 3, T_ALL = 4, T_NONE = 5, T_WITHOUTME = 6, T_WITHOUTMEANDPET = 7;
const FIELD_MAP = 2;

/** 屏幕上的方向 → 角色方向 0..7（等距投影下，屏幕向量换回格子向量再取方向） */
function dirToward(sx: number, sy: number): number {
  const gx = sx / 64 - sy / 48, gy = sx / 64 + sy / 48; // 反解 sx=(gx+gy)*32, sy=(gy-gx)*24
  const deg = (Math.atan2(gy, gx) * 180) / Math.PI - 135 + 22.5;
  return Math.floor((((deg % 360) + 360) % 360) / 45) & 7;
}

/** 战斗中的一个角色。动作播一次就停在最后一帧（死亡）或回到站立。 */
export class Fighter {
  f: BattleFighter;
  x: number; y: number;      // 当前绘制位置
  homeX: number; homeY: number;
  dir: number;
  hp: number; mp: number;
  rideHp: number;           // 骑着的宠物的 HP（没骑为 0；落马后为 0）
  status = 0;
  dead = false; gone = false; hidden = false;
  fly: [number, number] | null = null; // 被击飞：每毫秒的位移，飞出画面就 gone（oft.cpp case 55）
  spin: SpinFly | null = null;         // 一下打飞（ATT_AKO2）：转着圈撞画面边缘反弹 3 次再飞出去；有它时 fly 只当「正在飞」的记号
  shakeUntil = 0;        // 挨打后原地抖动到几时（hit stop：普通 8 帧、会心 / 反射 32 帧）
  motion: { phase: "back" | "wait" | "return"; from: [number, number]; to: [number, number]; at: number; ms: number; rest: [number, number] } | null = null; // 击退 → 停 → 走回原位（rest：回哪里，见 knockbackRest）
  dying = false;         // 走回原位后才倒下（VCT_NO_DIE）
  deadAt = 0;            // 倒地动画开始的时刻（播完放星星与 SE 6）
  stars = false;         // 倒地后头上绕着星星（set_piyo_loop）
  reversed = false;      // 属性反转中（BR，头上 SPR_zokusei）
  private action = ANIM.STAND; private loop = true; private actAt = 0;
  private onHit: (() => void) | null = null; private hitDone = false;
  private onMid: ((marker: number) => void) | null = null; private midFrom = 0; // 攻击动画中间的命中（MID_HIT_EVENT），每一下叫一次
  holdUntil = 0;         // 挨打姿势撑到几时（连打的中间几下：一直摆着挨打姿势抖，到最后一下才结算）
  private lastFrame = -1;
  private lastAct: AnimAction | null = null; // lastFrame 是哪个动作的
  hitMarker = 10000; // 这次攻击动画的命中帧记号（ATR_HIT，挨打的声音按它选）
  private pauseAt = 0; private pauseMs = 0; // hit stop：攻击动画在命中帧定住几帧（oft.cpp case 2 的 ATR_HIT_STOP）
  /** 动画在 now 这一刻定住 ms 毫秒，之后从定住的那一格接着播 */
  freeze(now: number, ms: number) { this.pauseAt = now; this.pauseMs = ms; }
  walkFast = false; // 走过去时走路动画两倍速
  /** 当前是否处于走路循环动作中（用于兜底防原地跑步） */
  isWalking(): boolean { return this.action === ANIM.WALK; }
  /** 不循环的动作已经播完、回到站立（或本来就在站立 / 循环的动作） */
  idle(assets: Assets, now: number): boolean {
    if (this.loop || this.action === ANIM.STAND) return true;
    if (this.pauseAt && now < this.pauseAt + this.pauseMs) return false;
    const def = assets.anim(this.f.sprite), act = def && findAction(def, this.dir, this.action);
    if (!act || act.frames.length === 0) return true;
    const ms = animFrameMs(act.ticks, this.action, this.walkFast);
    const effNow = this.pauseAt ? now - this.pauseMs : now;
    return effNow - this.actAt >= act.frames.length * ms;
  }
  rect: [number, number, number, number] | null = null; // 上一帧画出的范围（点选目标用）

  constructor(f: BattleFighter) {
    this.f = f;
    [this.homeX, this.homeY] = slotPos(f.slot);
    this.x = this.homeX; this.y = this.homeY;
    this.dir = this.homeDir();
    this.hp = f.hp; this.mp = f.mp; this.rideHp = f.rideMaxHp > 0 ? f.rideHp : 0;
  }

  homeDir() { return this.f.slot < 10 ? 3 : 7; } // 己方朝左上，敌方朝右下

  play(action: number, now: number, loop = false, onHit: (() => void) | null = null, onMid: ((marker: number) => void) | null = null) {
    this.action = action; this.loop = loop; this.actAt = now; this.onHit = onHit; this.hitDone = false; this.lastFrame = -1;
    this.onMid = onMid; this.midFrom = 0;
    this.pauseAt = 0; this.pauseMs = 0;
  }

  frame(assets: Assets, now: number): [number, number, number] | null {
    const real = now; // 没被定格改过的时刻（holdUntil 用）
    if (this.pauseAt) {
      if (now < this.pauseAt + this.pauseMs) now = this.pauseAt;
      else { this.actAt += this.pauseMs; this.pauseAt = 0; this.pauseMs = 0; }
    }
    if (this.f.sprite > 0 && this.f.sprite < 100000) {
      // 不是动画编号而是地图图号（矿石、药草、火山口等）：照原版 pattern.cpp 画那张静态图（realGetNo / realGetPos，
      // 位移在图像资料里，ui.image 会套上）；没有动作可播，命中帧直接触发
      if (this.onHit && !this.hitDone) { this.hitDone = true; this.onHit(); }
      const idx = assets.tile(this.f.sprite);
      return idx === undefined ? null : [idx, 0, 0];
    }
    const def = assets.anim(this.f.sprite);
    if (!def) return null;
    let act: AnimAction | undefined = findAction(def, this.dir, this.action);
    if (!act || act.frames.length === 0) return null;
    const ms = animFrameMs(act.ticks, this.action, this.walkFast);
    let i = Math.max(0, Math.floor((now - this.actAt) / ms)); // 动作可能在本帧稍后才开始（actAt 略大于 now）
    if (this.onHit && !this.hitDone && !this.pauseAt) {
      // 中间的命中（10100..）与最终命中（10000..10099）按帧序扫描：一旦触发了定格（pauseAt > 0），就停在那一帧，不能同一渲染帧里连带把后面的命中也吞掉
      const upto = Math.min(i, act.frames.length - 1);
      for (let k = Math.max(0, this.midFrom); k <= upto; k++) {
        const ev = act.frames[k][3];
        if (this.onMid && MID_HIT_EVENT(ev)) {
          this.midFrom = k + 1;
          this.onMid(ev);
          if (this.pauseAt > 0) {
            if (k < i) { this.actAt = now - k * ms; this.pauseAt = now; }
            i = k;
            break;
          }
        } else if (HIT_EVENT(ev)) {
          this.hitMarker = ev;
          this.hitDone = true;
          this.midFrom = k + 1;
          this.onHit();
          if (this.pauseAt > 0) {
            if (k < i) { this.actAt = now - k * ms; this.pauseAt = now; }
            i = k;
          }
          break;
        } else {
          this.midFrom = k + 1;
        }
      }
    }
    if (i >= act.frames.length) {
      if (this.onHit && !this.hitDone) { this.hitDone = true; this.onHit(); } // 没有命中帧的动作在结束时触发
      if (this.pauseAt > 0) i = act.frames.length - 1;
      else if (this.loop) i %= act.frames.length;
      else if (this.dead || this.action === ANIM.DEAD) i = act.frames.length - 1;
      else if (real < this.holdUntil && (this.action === ANIM.DAMAGE || this.action === ANIM.GUARD)) i = act.frames.length - 1; // 连打中：挨打姿势撑着
      else { this.play(ANIM.STAND, now, true); act = findAction(def, this.dir, ANIM.STAND)!; i = 0; }
    }
    // 帧事件 1..9999 是音效（pattern.cpp），这一帧刚变成当前帧时放；画面帧率比动画慢时会跳过几帧，跳过的帧上的音效也补放
    // （刚开始播或同一个动作里往前走才补；循环回头只放当前这帧）
    const idx = Math.min(i, act.frames.length - 1);
    if (idx !== this.lastFrame || act !== this.lastAct) {
      const from = this.lastFrame < 0 || (act === this.lastAct && idx > this.lastFrame) ? this.lastFrame + 1 : idx; // 刚开始播（play 把 lastFrame 设成 -1）从第 0 帧补
      this.lastFrame = idx; this.lastAct = act;
      for (let k = from; k <= idx; k++) {
        const ev = act.frames[k][3];
        if (ev > 0 && ev < 10000) sfx(ev, this.x);
      }
    }
    const [img, fx, fy] = act.frames[idx];
    return img < 0 ? null : [img, fx, fy];
  }
}

/** 一个会随时间变化的小特效：浮起的数字 / 图示、命中火花 */
interface Fx { at: number; ms: number; draw(t: number, age: number): void; }

type Step = (now: number) => boolean; // 返回 true 表示这一步播完

export interface BattleHost {
  ui: Ui;
  assets: Assets;
  root: string; // 资源根目录（读 battlemap）
  sendHelp(on: boolean): void; // lssproto_HL_send
  captured(): void;            // 自己抓到宠物（放抓宠的音乐）
  send(kind: string, target: number, item?: number): void;
  sendPet(skill: number, target: number): void; // 宠物的指令（lssproto_B "W|技能|目标"，-1 为什么也不做）
  // 手动指挥陪打队友（用户 2026-12-02 定）：替站在 slot 的队友下人物 / 宠物指令；开关；autoRest 为真是「本回合其余交给 AI」（自动战斗、快速战斗让路用，不改存着的开关）
  // turn 是客户端看到的回合号（已收到几次 BattleTurn）：服务端对不上的丢弃，上一回合晚到的指令不落进这一回合
  sendSquadCmd?: (slot: number, kind: string, target: number, item?: number, turn?: number) => void;
  sendSquadPet?: (slot: number, skill: number, target: number, turn?: number) => void;
  sendSquadMode?: (manual: boolean, autoRest: boolean) => void;
  pets(): S2CPets | null;
  inventory(): S2CInventory;
  chat(text: string, color: string): void;
  auto(): boolean; // 是否开着自动战斗
  squadAutoYield?: () => boolean; // 是否由自动战斗 / 快速战斗 / 行动脚本接管手动队友（默认回退 auto()）
  aiSettings(): AiSettings; // 战斗设定（ai.ts）
  aiMemory(): AiMemory;     // 智能战斗学到的伤害（aismart.ts）
  myAtk(): number;          // 自己的攻击力（状态窗口的数字）
  place(): [number, number, number]; // 楼层、x、y（自动抓宠在楼层 500 的部分区域不动作）
  finish(end: S2CBattleEnd | null): void; // 战斗画面结束，回到地图（结果窗口画在地图上）
  quick(): boolean;         // 快速战斗：不画战斗画面（quickFrame），开战时决定
  quickDelayMs?: () => number; // 快速战斗基础回合展示间隔（ms）
  quickDelays?: () => { first: number; attack: number; minTime: number; encount: number }; // ASSA 4 项快速战斗延迟（ms）
  names(): boolean;         // F11：头顶名字（BattleNameDisp）
  toggleAuto?: () => void;  // 战斗画面内一键开关「自动战斗（非快速战斗）」
  onActorChange?: (slot: number, action: string) => void; // 实时通知外挂 HUD 当前行动格位（名字前显示 * 星号）
  onEventsShown?: (evs: BattleEvent[]) => void;           // 这几个事件的演出播完了（外挂实时战况此时才更新血量、捕获）
}

const EXIT_FADE_MS = 350; // 战斗收场淡出黑幕的时间

/** 战斗背景（battleNN.sab：20×20 地块图号）按编号记下来，同一种背景不必每场战斗再抓一次、再解析一次；抓不到时这场不画背景 */
const battleMaps = new Map<string, Promise<Uint16Array>>();
function battleMap(root: string, field: number): Promise<Uint16Array> {
  const url = `${root}battlemap/battle${String(Math.max(0, field)).padStart(2, "0")}.sab`;
  let p = battleMaps.get(url);
  if (!p) {
    p = fetch(url).then((r) => r.ok ? r.arrayBuffer() : Promise.reject(r.status)).then((b) => {
      const v = new DataView(b), t = new Uint16Array(400);
      for (let i = 0; i < 400 && 4 + i * 2 + 1 < b.byteLength; i++) t[i] = v.getUint16(4 + i * 2);
      return t;
    }).catch(() => { battleMaps.delete(url); return new Uint16Array(0); }); // 抓失败（断线等）不记，下一场再试
    battleMaps.set(url, p);
  }
  return p;
}

export class BattleScreen {
  private host: BattleHost;
  private fighters = new Map<number, Fighter>();
  private me: number;
  private watch = false;         // 观战（BattleStart.watch）：没有指令面板，只看；"离开观战"送 BattleCommand leave
  private turnMs: number;
  private surprise: number;
  private tiles: Uint16Array | null = null;
  private startAt = performance.now();
  private queue: Step[] = [];
  private fx: Fx[] = [];
  private banner = { text: "", until: 0 }; // 技能名（原版 p_kanji 在画面上方显示技能名）
  private menuAt = 0;            // 指令面板出现的时刻；0 表示不显示
  private deadline = 0;          // 本回合倒数结束的时刻
  private selecting = false;     // 选目标中
  private itemMenu = false;      // 道具选单（BattleButtonItem）
  // 上回合按的按钮（battleButtonBak2：攻击 / 捕捉下回合直接选目标、咒术直接开窗口）与宠物选好的技能格（battleWazaTargetBak）。
  // 原版只记在这一场里；这里存进 localStorage（sa.battle.<角色名>），下一场战斗也沿用
  private mem = { lastButton: "attack", petSkill: -1 };
  private memKey = "";
  // 手动指挥时队友各记各的上回合按钮与宠物技能格（只在这一场里；只有本体的存 localStorage）
  private slotMem = new Map<number, { lastButton: string; petSkill: number }>();
  private slotMemFor(slot: number) {
    if (slot === this.me) return this.mem;
    let m = this.slotMem.get(slot);
    if (!m) {
      const role = this.squadUnits.get(slot)?.role;
      m = { lastButton: role === "healer" || role === "control" ? "magic" : "attack", petSkill: -1 };
      this.slotMem.set(slot, m);
    }
    return m;
  }
  private get lastButton() { return this.slotMemFor(this.activeSlot()).lastButton; }
  private set lastButton(v: string) { this.slotMemFor(this.activeSlot()).lastButton = v; if (!this.isMate()) this.saveMem(); }
  private get petSkill() { return this.slotMemFor(this.activeSlot()).petSkill; }
  private set petSkill(v: number) { this.slotMemFor(this.activeSlot()).petSkill = v; if (!this.isMate()) this.saveMem(); }
  private saveMem() {
    try { if (this.memKey) localStorage.setItem(this.memKey, JSON.stringify(this.mem)); } catch { /* 无痕模式等存不了就算了 */ }
  }
  private capturing = false;     // 选目标是为了捕捉（BATTLE_CAPTURE）
  private capturedOk = false;    // 这场自己已经抓到过一只（AI 设定「一场只抓一只」用）
  private magicMenu = false;     // 咒术窗口（BattleButtonJujutsu）
  private itemPick: InvItem | null = null; // 选好的道具，选目标中
  private petChange = false;     // 换宠物的窗口（BattleButtonPet）
  private participatedPets = new Set<number>(); // 本场出战过（包含已收回）的宠物格位，换回后仍可再次派出
  private matePartPets = new Map<number, Set<number>>(); // 手动指挥时队友各自出战过的宠物格位
  private participatedFor(slot: number): Set<number> {
    if (slot === this.me) return this.participatedPets;
    let x = this.matePartPets.get(slot);
    if (!x) { x = new Set<number>(); this.matePartPets.set(slot, x); }
    return x;
  }
  private magicItem: (InvItem & { selectedMagicId?: number }) | null = null; // 选好的咒术（BattleJujutuNo），选目标中
  private magicRing: InvItem | null = null; // 多魔法戒指的第二层选单
  private fieldAttr = 0;         // 战场属性（BV）：0 无 1 地 2 水 3 火 4 风
  private sent = false;
  // 手动指挥陪打队友（用户 2026-12-02 定）：squadManual 是存着的开关（服务端按角色记），squadUnits 是队友资料（装备、宠物与宠物技能；道具用本体的）。
  // turnManual 是这一回合开始时是不是手动：回合中间才切成手动，这一回合 AI 已经替队友定好了，下一回合才轮到玩家（切成自动或自动战斗开了就马上不算）
  private squadManual = false;
  private squadUnits = new Map<number, SquadUnit>();
  private turnManual = false;
  private ctrlSlot = -1;                 // 手动时现在在替谁下指令（站位）
  private slotDone = new Set<number>();  // 这回合已经下完人物与宠物指令的位置
  private slotLabel = new Map<number, string>(); // 名牌上写的这回合的指令
  private static squadYieldNoted = false; // 跨连续自动遇敌只提示一次（关掉自动战斗再开或手动点开关时复位）
  private ownerHumanSent = false;        // 这回合本体的人物指令已经送出去了（服务端不收第二次）
  private yieldTurn = -1;                // 哪一回合已经发过「其余交给 AI」
  private itemClaims = new Map<number, number>(); // 这回合各位（站位）已经选了本体道具栏的哪一格道具
  // 宠物的指令面板（BattleMenuProc 的 BATTLE_MENU_PET）：人下完指令后滑入
  private petMenuAt = 0;
  private petSent = true;
  private petWnd = false;        // 技能窗口（BattleButtonWaza）
  private petSelecting = false;
  private turns = 0;
  // 自动战斗：这场的第一回合（AI_First）、决定的事（AI_Choosen，播放时显示）、宠物的指令
  private aiFirst = true;
  private aiLabel = "";
  private aiPet: [number, number] = [-1, -1];
  private end: S2CBattleEnd | null = null;
  private helpFlag = false;
  pvp = false; // DuelFlag：决斗
  private event = false; // eventEnemyFlag：NPC 开的战斗（智能战斗不考虑逃跑）
  private aiKey = ""; private aiPetKey = ""; // 智能战斗这回合选的行动（学习用）
  private endIdleAt = 0;
  private exitAt = 0;    // 收场淡出黑幕开始的时间
  private finished = false;
  // 快速战斗（额外新功能）：不切到战斗画面，适当留出回合间隔让外挂面板清晰展示实时战况后再自动出招
  readonly quick: boolean;
  private clock = 0;
  private quickNextAt = 0;
  private quickEndAt = 0;

  /** lssproto_HL_recv：服务端的求救旗标 */
  setHelp(on: boolean) { this.helpFlag = on; }

  /** 有人中途加入（BATTLE_RescueEntry 的 BP|…|JOIN）：从画面外滑进来 */
  join(m: S2CBattleJoin) {
    const added: Fighter[] = [];
    for (const f of m.fighters) {
      const a = new Fighter(f);
      const off = f.slot < 10 ? 300 : -300;
      a.x += off; a.y += off;
      this.fighters.set(f.slot, a);
      added.push(a);
    }
    let at = -1;
    this.queue.push((now) => {
      if (at < 0) at = now;
      const t = Math.min(1, (now - at) / 600);
      for (const a of added) {
        const off = (a.f.slot < 10 ? 300 : -300) * (1 - t);
        a.x = a.homeX + off; a.y = a.homeY + off;
      }
      return t >= 1;
    });
  }

  constructor(host: BattleHost, m: S2CBattleStart) {
    this.host = host;
    this.quick = host.quick();
    this.me = m.mySlot;
    this.watch = !!m.watch;
    if (this.watch) { this.sent = true; this.petSent = true; }
    this.pvp = m.pvp;
    this.event = m.event;
    this.turnMs = m.turnTime;
    speedMul = m.speed > 0 ? Math.max(0.25, Math.min(16, m.speed / 100)) : 1;
    this.surprise = m.surprise;
    for (const f of m.fighters) {
      album.seen(f.sprite); // CheckBattleNewPet
      const a = new Fighter(f);
      // 入场：从画面外滑进来（oft.cpp：起点在定位点 ±300）
      const off = f.slot < 10 ? 300 : -300;
      a.x += off; a.y += off;
      this.fighters.set(f.slot, a);
    }
    const bp = host.pets?.()?.battle ?? -1;
    if (bp >= 0) this.participatedPets.add(bp);
    if (this.quick) this.tiles = new Uint16Array(0); // 不画背景
    else battleMap(host.root, m.field).then((t) => { this.tiles = t; });
    if (!this.quick) this.queue.push(this.enterStep());
    const self = m.fighters.find((f) => f.slot === m.mySlot);
    this.memKey = self ? `sa.battle.${self.name}` : "";
    try {
      const saved = this.memKey ? JSON.parse(localStorage.getItem(this.memKey) ?? "null") : null;
      if (saved && typeof saved.lastButton === "string" && typeof saved.petSkill === "number") this.mem = saved;
    } catch { /* 坏掉的资料不用 */ }
  }

  onTurn(m: S2CBattleTurn) {
    this.menuAt = 0; this.selecting = false; this.turns++;
    // 新的一回合开始：存着是手动、但自动战斗 / 快速战斗 / 行动脚本开着，队友照 AI（不等服务端再送队友资料就先说，战斗不会停下来等指令）
    if (this.hasSquad() && this.squadManual && this.squadYielding()) { this.sendYield(); this.noteSquadYield(); }
    const ev = m.events;
    if (ev.some((e) => e.kind === "capture" && e.ok && e.actor === this.me)) this.capturedOk = true;
    // 智能战斗：看这回合的结果学习（敌人一次打我方多少、自己与宠物这回合的行动打掉多少）；观战不学
    if (!this.watch) {
      const mem = this.host.aiMemory(), mySide = (s: number) => (s < 10) === (this.me < 10);
      mem.observe(ev, (s) => this.fighters.get(s)?.f.name ?? "", mySide, this.me, this.aiKey, this.aiPetKey);
      mem.save();
      this.aiKey = ""; this.aiPetKey = "";
    }
    for (let i = 0; i < ev.length; i++) {
      if (ev[i].actor < 0) {
        // 战场属性的回合数到了，回到无属性
        if (ev[i].kind === "field") this.queue.push(this.waitStep(1, () => { this.fieldAttr = 0; }));
        continue;
      }
      // 正统石器【合击 (Co-op Attack)】：相同 coop 组号的所有连续攻击合成一次同步冲锋合击演出！
      if (ev[i].coop > 0) {
        let j = i;
        while (j < ev.length - 1 && ev[j + 1].coop === ev[i].coop) j++;
        const coopGrp = ev.slice(i, j + 1);
        this.queue.push(...this.coopSteps(coopGrp));
        this.queue.push(this.settleStep());
        this.queue.push(this.waitStep(1, () => { this.host.onEventsShown?.(coopGrp); }));
        i = j;
        continue;
      }
      // 同一个人的连击合成一组：只在第一下前走过去、最后一下后走回来
      let j = i;
      while (j < ev.length - 1 && ev[j].combo && ev[j + 1].actor === ev[i].actor) j++;
      const grp = ev.slice(i, j + 1);
      // 紧随近战攻击后的连续往返反击（最多 5 轮）：攻击者停在目标身前，双方原地互反完毕后攻击者再走回原位！
      const pairedCounters: BattleEvent[] = [];
      if (grp[0].kind === "attack" && grp[0].shoot === 0) {
        const atkSlot = grp[0].actor;
        const defSlot = grp[grp.length - 1].guardian >= 0 ? grp[grp.length - 1].guardian : grp[grp.length - 1].target;
        let expectActor = defSlot, expectTarget = atkSlot;
        while (j + 1 < ev.length) {
          const nxt = ev[j + 1];
          if (nxt.kind === "counter" && nxt.shoot === 0 && nxt.actor === expectActor && nxt.target === expectTarget) {
            pairedCounters.push(nxt);
            j++;
            [expectActor, expectTarget] = [expectTarget, expectActor];
          } else {
            break;
          }
        }
      }
      this.queue.push(...this.eventSteps(grp, pairedCounters));
      this.queue.push(this.settleStep());
      const shown = [...grp, ...pairedCounters];
      this.queue.push(this.waitStep(1, () => { this.host.onEventsShown?.(shown); }));
      i = j;
    }
    this.queue.push(this.waitStep(1, () => { this.host.onActorChange?.(-1, ""); }));
  }

  onEnd(m: S2CBattleEnd) { this.end = m; }

  /**
   * 手动指挥陪打队友（用户 2026-12-02 定）：服务端每回合送来的队友资料与存着的开关。
   * 自动战斗、快速战斗、行动脚本开着时手动不生效：马上请服务端把队友交给 AI（autoRest，只管这一回合，不改存着的开关），聊天栏提示一次。
   */
  onSquad(m: S2CBattleSquad) {
    const prev = this.squadManual;
    this.squadManual = !!m.manual;
    this.squadUnits.clear();
    for (const u of m.units ?? []) {
      this.squadUnits.set(u.slot, u);
      if (u.battlePet >= 0) this.participatedFor(u.slot).add(u.battlePet);
    }
    if (this.watch) return;
    if (this.squadManual && this.squadYielding()) {
      this.sendYield();
      this.noteSquadYield();
    } else if (!this.squadYielding()) {
      BattleScreen.squadYieldNoted = false;
    }
    // 别处（另一个窗口）改了开关：照点开关牌的做法处理
    if (prev && !this.squadManual && this.turnManual) this.leaveManualTurn();
  }

  /** 「本回合其余交给 AI」：同一回合只发一次（服务端也对一回合幂等，多发会白占消息） */
  private sendYield() {
    if (this.yieldTurn === this.turns) return;
    this.yieldTurn = this.turns;
    this.host.sendSquadMode?.(true, true);
  }

  private noteSquadYield(force = false) {
    if (this.quick && !force) return; // 快速战斗挂机不进画面，不刷聊天栏提示
    if (!force && BattleScreen.squadYieldNoted) return;
    BattleScreen.squadYieldNoted = true;
    this.host.chat("自动战斗开着，陪打队友全部由 AI 代打。", FONT.YELLOW);
  }

  // ---------------- 手动指挥：谁在下指令 ----------------

  private squadYielding(): boolean { return this.host.squadAutoYield ? this.host.squadAutoYield() : this.host.auto(); }
  private hasSquad(): boolean { return !this.watch && this.squadUnits.size > 0; }
  /** 这一回合是不是由玩家替队友下指令（回合开始时手动、自动战斗与行动脚本均未接管） */
  private manualOn(): boolean { return this.hasSquad() && this.turnManual && !this.squadYielding(); }
  /** 现在在替谁下指令的位置；不是手动时永远是本体（和以前完全一样） */
  private activeSlot(): number { return this.manualOn() && this.ctrlSlot >= 0 ? this.ctrlSlot : this.me; }
  private isMate(): boolean { return this.activeSlot() !== this.me; }
  private controlledSlots(): number[] {
    return [this.me, ...[...this.squadUnits.keys()].filter((x) => x !== this.me).sort((a, b) => a - b)];
  }
  /** 现在这位的装备（带咒术的），本体取道具栏里的装备位，队友取服务端送来的 */
  private activeEquip(): InvItem[] {
    const s = this.activeSlot();
    return s === this.me ? this.host.inventory().items : (this.squadUnits.get(s)?.items ?? []);
  }
  private activePets(): S2CPets | null {
    const s = this.activeSlot();
    if (s === this.me) return this.host.pets();
    const u = this.squadUnits.get(s);
    return u ? { t: "Pets", battle: u.battlePet, ride: u.ridePet, pets: u.pets } : null;
  }
  /** 现在这位的气：本体看战斗里跟着事件走的，队友看服务端每回合送来的 */
  private activeMp(): number {
    const s = this.activeSlot();
    return s === this.me ? (this.fighters.get(s)?.mp ?? 0) : (this.squadUnits.get(s)?.mp ?? this.fighters.get(s)?.mp ?? 0);
  }
  private nextPendingSlot(): number {
    for (const x of this.controlledSlots()) {
      const f = this.fighters.get(x);
      if (f && !f.gone && !f.dead && !this.slotDone.has(x)) return x;
    }
    return -1;
  }
  /** 轮到 slot 下指令（点名牌、下完一位自动跳下一位都走这里）；队友的指令结算前可以改，本体的服务端不收第二次 */
  private selectCtrlSlot(slot: number, now: number) {
    this.ctrlSlot = slot;
    this.slotDone.delete(slot);
    this.offButtons();
    this.petMenuAt = 0; this.petWnd = false; this.petSelecting = false;
    const f = this.fighters.get(slot);
    if (!f || f.gone || f.dead) { this.sent = true; this.petSent = true; return; }
    this.petSent = this.myPet(slot) === null;
    if (slot === this.me && this.ownerHumanSent) { // 本体的人物指令已经送出去了：只剩宠物
      this.sent = true;
      const pet = this.myPet(slot);
      if (pet) this.startPetStage(pet);
      else this.finishCurrentSlot();
      return;
    }
    this.sent = false;
    this.capturing = slot === this.me && this.lastButton === "capture" && this.petCount() < 5;
    this.selecting = this.lastButton === "attack" || this.capturing;
    this.magicMenu = this.lastButton === "magic" && f.status !== ST_NOCAST;
  }
  /** 这位的人物与宠物都下完了：自动跳到下一位还没下的；都下完了就收起选单等服务端结算 */
  private finishCurrentSlot() {
    this.slotDone.add(this.activeSlot());
    const nxt = this.nextPendingSlot();
    if (nxt >= 0) { this.selectCtrlSlot(nxt, this.vnow); return; }
    this.sent = true; this.petSent = true; this.petMenuAt = 0; this.offButtons();
  }
  /** 手动 → 自动（点开关牌、开了自动战斗）：这一回合不再由玩家下指令，没下的队友服务端用 AI 补；本体没下完的接着照平常的选单下 */
  private leaveManualTurn() {
    this.turnManual = false;
    if (this.menuAt <= 0 || this.end || this.watch) return;
    const f = this.fighters.get(this.me);
    this.petMenuAt = 0; this.petWnd = false; this.petSelecting = false;
    if (this.slotDone.has(this.me) || !f || f.gone || f.dead) { this.ctrlSlot = this.me; this.sent = true; this.petSent = true; this.offButtons(); return; }
    this.selectCtrlSlot(this.me, this.vnow);
  }
  /** 自动战斗 / 行动脚本在回合中途开了：手动不生效，队友交给 AI */
  private checkAutoYield() {
    if (!this.turnManual || !this.squadYielding()) return;
    this.sendYield();
    this.noteSquadYield();
    this.leaveManualTurn();
  }
  /** 回合时间到：本体照现有的超时（什么也不做），没下完的队友交给服务端的 AI 补上再结算（用户 2026-12-02 定） */
  private timeoutManual() {
    const f = this.fighters.get(this.me);
    if (!this.slotDone.has(this.me) && f && !f.gone && !f.dead) {
      if (!this.ownerHumanSent) this.host.send("none", -1);
      if (this.myPet(this.me)) this.host.sendPet(-1, -1);
    }
    this.sendYield();
    for (const x of this.controlledSlots()) this.slotDone.add(x);
    this.sent = true; this.petSent = true; this.petMenuAt = 0; this.offButtons();
  }

  // ---------------- 播放 ----------------

  private enterStep(): Step {
    let started = false;
    return (now) => {
      if (!started) { started = true; this.startAt = now; }
      // 入场滑入原版约 600ms；战速倍率只轻微影响（倍率 5 约 430ms），不再像以前那样一闪就到位
      const dur = 600 / (1 + Math.max(0, battleSpeed() - 1) * 0.1);
      const t = Math.min(1, (now - this.startAt) / dur);
      for (const a of this.fighters.values()) {
        const off = (a.f.slot < 10 ? 300 : -300) * (1 - t);
        a.x = a.homeX + off; a.y = a.homeY + off;
      }
      return t >= 1;
    };
  }

  private moveStep(a: Fighter, tx: () => [number, number], ms: number, face = true, animate = true, fast = false): Step {
    let from: [number, number] | null = null, to: [number, number] = [0, 0], at = 0;
    return (now) => {
      if (!from) {
        a.motion = null;
        from = [a.x, a.y]; to = tx(); at = now;
        const dist = Math.hypot(to[0] - from[0], to[1] - from[1]);
        if (dist < 2) {
          a.x = to[0]; a.y = to[1];
          a.walkFast = false;
          if (animate && !a.dead) a.play(ANIM.STAND, now, true);
          return true;
        }
        ms = Math.max(FRAME, ms / battleSpeed()); // 跟着 rules.battleSpeed 加速
        a.walkFast = fast;
        if (animate && !a.dead) a.play(ANIM.WALK, now, true);
        if (face) a.dir = dirToward(to[0] - a.x, to[1] - a.y);
      }
      const t = Math.min(1, (now - at) / ms);
      a.x = from[0] + (to[0] - from[0]) * t; a.y = from[1] + (to[1] - from[1]) * t;
      if (t >= 1) {
        a.walkFast = false;
        if (animate && !a.dead) a.play(ANIM.STAND, now, true);
        return true;
      }
      return false;
    };
  }

  /**
   * 走过去 / 走回来：战斗内冲锋 / 归位（一格 40 像素走 150 ms，走路动画两倍速），再按 rules.battleSpeed 加速。
   */
  private walkStep(a: Fighter, tx: () => [number, number]): Step {
    let inner: Step | null = null;
    return (now) => {
      if (!inner) { const [x, y] = tx(); inner = this.moveStep(a, () => [x, y], Math.max(FRAME, Math.hypot(x - a.x, y - a.y) / 40 * 150), true, true, true); }
      return inner(now);
    };
  }

  private waitStep(ms: number, fn?: (now: number) => void): Step {
    let at = -1;
    return (now) => {
      if (at < 0) { at = now; fn?.(now); }
      const scaled = ms <= 1 ? ms : Math.max(FRAME, ms / Math.max(1, battleSpeed() * 0.85));
      return now - at >= scaled;
    };
  }

  /** 等所有还在击退 / 闪避位移中的角色走回原位再播下一动，避免连续受击把位置推歪（最多等 1.2 秒保底并收尾归位/倒地）。 */
  private settleStep(): Step {
    let at = -1;
    return (now) => {
      if (at < 0) at = now;
      if (now - at > 1200) {
        for (const f of this.fighters.values()) {
          if (!f.gone && !f.fly && (f.motion || f.dying)) {
            if (f.motion) { f.x = f.motion.rest[0]; f.y = f.motion.rest[1]; f.motion = null; }
            if (f.dying || (f.dead && f.deadAt === 0)) this.die(f, now);
            else if (!f.dead) { f.dir = f.homeDir(); f.play(ANIM.STAND, now, true); }
          }
        }
        return true;
      }
      for (const f of this.fighters.values()) {
        if (!f.gone && !f.fly && (f.motion || f.dying)) return false;
      }
      return true;
    };
  }

  /** 战斗内不再在顶部弹招式 / 合击横幅 */
  private showSkill(_name: string, _now: number) {}

  /**
   * damage_num（oft.cpp 348-430）：在 (x, y-64) 出现，速度 24 每帧减 2 往上 12 帧（共 39 像素，先快后慢），
   * 再往下加速 12 帧落回原处，停 60 帧后消失，共 84 帧。stay 为真时是图示型的（Guard 等）原地不动。
   */
  private popup(a: Fighter, now: number, p: { text?: string; icon?: number; color?: string; dy?: number; stay?: boolean }) {
    const x = a.x, y = a.y - 64 + (p.dy ?? 0), ui = this.host.ui;
    this.fx.push({ at: now, ms: 84 * FRAME, draw: (_t, age) => {
      const f = age / FRAME;
      // 上升：第 i 帧移动 (24 − 2i)/4；落下对称
      const up = (n: number) => { const m = Math.min(12, Math.max(0, n)); return (24 * m - m * (m - 1)) / 4; };
      const yy = p.stay ? y : f < 12 ? y - up(f) : f < 24 ? y - 39 + (39 - up(24 - f)) : y;
      if (p.icon) ui.image(p.icon, x, yy);
      if (p.text) ui.texts.push({ x, y: yy - 8, text: p.text, color: p.color ?? FONT.RED, align: "center" });
    } });
  }

  /** set_hit_mark：普通命中一个三帧递减的火花（8 帧）；会心一击放出 5 个向外飞的火花 */
  private hitMark(t: Fighter, now: number, guarded: boolean, critical: boolean) {
    const ui = this.host.ui, x = t.x, y = t.y - 32;
    const base = guarded ? CG.HIT_MARK_12 : CG.HIT_MARK_22;
    const life = (critical ? 32 : 8) * FRAME;
    if (!critical) { this.fx.push({ at: now, ms: life, draw: (k) => ui.image(base - Math.min(2, Math.floor(k * 3)), x, y) }); return; }
    for (let d = 5; d > 0; d--) {
      const crs = d * 6, ang = crs / 32 * Math.PI * 2, spd = (4 + Math.floor(Math.random() * 4)) / 4;
      this.fx.push({ at: now, ms: life, draw: (k, age) => {
        const dist = spd * age / FRAME;
        ui.image(k < 0.5 ? CG.HIT_MARK_01 : CG.HIT_MARK_00, x + Math.sin(ang) * dist, y - Math.cos(ang) * dist);
      } });
    }
  }

  private eventSteps(group: BattleEvent[], pairedCounters: BattleEvent[] = []): Step[] {
    const e = group[0];
    const a = this.fighters.get(e.actor);
    if (!a || a.gone) return [];
    const kindLabel: Record<string, string> = {
      attack: e.skill || "攻击", counter: "反击", guard: e.skill || "防御", magic: e.skill || "咒术",
      item: e.skill || "道具", capture: "捕捉", escape: "逃跑", heal: e.skill || "回复", revive: e.skill || "复活",
    };
    const steps: Step[] = [this.waitStep(1, () => { this.host.onActorChange?.(a.f.slot, kindLabel[e.kind] ?? e.kind); })];
    switch (e.kind) {
      case "attack":
      case "counter":
        return [...steps, ...this.attackSteps(a, group, pairedCounters)];
      case "guard":
        steps.push(this.waitStep(400, (now) => { this.showSkill(e.skill, now); a.play(ANIM.GUARD, now); this.popup(a, now, { icon: CG.ICON_GUARD }); }));
        break;
      case "stat":
        // 不再在角色头上弹攻防敏上下百分比技能效果文字
        break;
      case "escape":
        if (e.ok) {
          // BATTLE_Exit：玩家逃走时出场的宠物一起离开；若是本体逃脱，播完离场动画立刻截断后续分身/怪物演出直接回地图
          const pet = a.f.slot % 10 < 5 ? this.fighters.get(a.f.slot + 5) : undefined;
          const runners = [a, ...(pet && !pet.dead && !pet.gone ? [pet] : [])];
          steps.push(this.waitStep(1, (now) => { for (const r of runners) r.dir = (r.dir + 4) & 7; this.popup(a, now, { icon: CG.ICON_ESCAPE }); }));
          const off = a.f.slot < 10 ? 400 : -400;
          const moves = runners.map((r) => this.moveStep(r, () => [r.homeX + off, r.homeY + off], 900, false));
          steps.push((now) => moves.map((m) => m(now)).every(Boolean));
          steps.push(this.waitStep(1, () => {
            for (const r of runners) r.gone = true;
            if (a.f.slot === this.me && this.end) this.queue.length = 0;
          }));
        } else {
          steps.push(this.waitStep(1, () => { a.dir = (a.dir + 4) & 7; }));
          const off = a.f.slot < 10 ? 40 : -40;
          steps.push(this.moveStep(a, () => [a.homeX + off, a.homeY + off], 300, false));
          steps.push(this.waitStep(1, (now) => { this.popup(a, now, { icon: CG.ICON_FAIL }); a.dir = (a.dir + 4) & 7; }));
          steps.push(this.moveStep(a, () => [a.homeX, a.homeY], 300, false));
          steps.push(this.waitStep(1, () => { a.dir = a.homeDir(); }));
        }
        break;
      case "capture":
        return this.captureSteps(a, e);
      case "magic":
        return this.magicSteps(a, group);
      case "disobey":
        // 宠物不听话（BX）："No!" 并按战斗时钟左右摇头（不走 setTimeout）
        steps.push((() => {
          let at = -1, baseDir = 0;
          const seq = [0, 1, 7, 0];
          return (now: number) => {
            if (at < 0) { at = now; baseDir = a.dir; this.popup(a, now, { icon: CG.ICON_NO }); }
            const dur = Math.max(200, 700 / Math.max(1, battleSpeed() * 0.85));
            const el = now - at;
            const stage = Math.min(3, Math.floor((el / dur) * 4));
            a.dir = (baseDir + seq[stage]) & 7;
            if (el >= dur) { a.dir = baseDir; return true; }
            return false;
          };
        })());
        break;
      case "leave": {
        // 宠物逃走（BATTLE_LostEscape）："Leave!" 后跑出画面
        steps.push(this.waitStep(400, (now) => { this.popup(a, now, { icon: CG.ICON_LEAVE }); a.dir = (a.dir + 4) & 7; }));
        const off = a.f.slot < 10 ? 400 : -400;
        steps.push(this.moveStep(a, () => [a.homeX + off, a.homeY + off], 900, false));
        steps.push(this.waitStep(1, () => { a.gone = true; }));
        break;
      }
      case "flee": {
        // 被赶出战场 / 自己离开（怯战、旅程伙伴、偷窃：BATTLE_Exit）：转身跑出画面
        steps.push(this.waitStep(1, () => { a.dir = (a.homeDir() + 4) & 7; }));
        const off = a.f.slot < 10 ? 400 : -400;
        steps.push(this.moveStep(a, () => [a.homeX + off, a.homeY + off], 700, false));
        steps.push(this.waitStep(1, () => { a.gone = true; }));
        break;
      }
      case "abduct":
      case "steal": {
        // 旅程伙伴（B!）/ 偷窃（B#）：走到对方面前，完整播完攻击动作并在命中帧冒"Get!!" / "Fail..."
        const t = this.fighters.get(e.target);
        steps.push(this.waitStep(1, (now) => this.showSkill(e.skill, now)));
        if (!t) break;
        const front = (): [number, number] => {
          const dx = a.homeX - t.homeX, dy = a.homeY - t.homeY, len = Math.hypot(dx, dy) || 1;
          return [t.homeX + dx / len * 50, t.homeY + dy / len * 50];
        };
        steps.push(this.moveStep(a, front, 350));
        let doneHit = false, startAt = 0;
        steps.push((now) => {
          if (startAt === 0) {
            startAt = now;
            a.dir = dirToward(t.x - a.x, t.y - a.y);
            a.play(ANIM.ATTACK, now, false, () => { doneHit = true; this.popup(t, this.vnow, { icon: e.ok ? CG.ICON_GET : CG.ICON_FAIL }); });
          }
          if (!doneHit && now - startAt > 2500) { doneHit = true; this.popup(t, now, { icon: e.ok ? CG.ICON_GET : CG.ICON_FAIL }); }
          return doneHit && (a.idle(this.host.assets, now) || now - startAt > 2500);
        });
        if (!e.ok || e.kind === "abduct") steps.push(this.moveStep(a, () => [a.homeX, a.homeY], 350, false));
        steps.push(this.waitStep(1, () => { a.dir = a.homeDir(); }));
        break;
      }
      case "vary":
        // 暗月变身：放出效果后换图（变回来时也一样）
        steps.push(this.waitStep(600, (now) => {
          this.showSkill(e.skill, now);
          this.animOnce(101120, a.x, a.y, now);
          a.f.sprite = e.sprite;
        }));
        break;
      case "petin": {
        // BATTLE_PetIn（BS f0，oft.cpp case 60-61）：主人朝己方站好、头上冒"Come On!" + SE 216 等 40 帧 → 旧宠走回主人位置（倒地宠保持躺姿滑回）并离场
        const t = this.fighters.get(e.target);
        if (!t || t.gone) break;
        steps.push(this.waitStep(40 * FRAME, (now) => {
          a.dir = a.homeDir();
          this.popup(a, now, { icon: CG.ICON_COME_ON, dy: -16, stay: true });
          sfx(216, t.x);
        }));
        const dIn = Math.hypot(a.homeX - t.x, a.homeY - t.y);
        steps.push(this.moveStep(t, () => [a.homeX, a.homeY], Math.max(FRAME, dIn / 3 * FRAME), !t.dead, !t.dead));
        steps.push(this.waitStep(1, () => { t.gone = true; this.fighters.delete(e.target); }));
        break;
      }
      case "petout": {
        // BATTLE_PetOut（BS f1，oft.cpp case 62-63）：主人冒"Go!" + SE 216，新宠在主人位置站定 40 帧，再走回自己的站位
        const f: BattleFighter = { slot: e.target, name: e.name, sprite: e.sprite, level: e.level, hp: e.hp, maxHp: e.maxHp, mp: 0, maxMp: 0,
          rideName: "", rideLevel: 0, rideHp: 0, rideMaxHp: 0, fallSprite: 0 };
        const n = new Fighter(f);
        steps.push(this.waitStep(40 * FRAME, (now) => {
          a.dir = a.homeDir();
          this.popup(a, now, { icon: CG.ICON_GO, dy: -16, stay: true });
          sfx(216, a.x);
          n.x = a.homeX; n.y = a.homeY - 1;
          n.dir = dirToward(n.homeX - n.x, n.homeY - n.y);
          n.play(ANIM.STAND, now, true);
          this.fighters.set(f.slot, n);
        }));
        const dOut = Math.hypot(n.homeX - a.homeX, n.homeY - (a.homeY - 1));
        steps.push(this.moveStep(n, () => [n.homeX, n.homeY], Math.max(FRAME, dOut / 3 * FRAME), true, true));
        steps.push(this.waitStep(1, (now) => { n.dir = n.homeDir(); n.play(ANIM.STAND, now, true); }));
        break;
      }
      case "field":
        // BV：战场属性改变；回合数到了（actor -1，不会走到这里）在 onTurn 处理
        // case 85 / 86：施法者转回自己那一边站着，SPR_effect01 放在身体中央，播完属性才换
        steps.push(this.waitStep(900, (now) => { this.showSkill(e.skill, now); a.dir = a.homeDir(); a.play(ANIM.STAND, now, true); this.animOnce(FX.FIELD, a.x, a.y - 32, now); }));
        steps.push(this.waitStep(1, () => { this.fieldAttr = e.status; }));
        break;
      case "poison":
        // BD|r|0|0|人|p骑宠|：骑宠的那一份另外显示；剧毒致死时播倒地动画
        steps.push(this.waitStep(500, (now) => {
          a.hp = e.hp; a.status = e.status;
          if (a.f.rideMaxHp > 0) a.rideHp = e.rideHp;
          if (e.damage > 0) this.popup(a, now, { text: String(e.damage), color: FONT.PURPLE });
          if (e.petDamage > 0) this.popup(a, now, { text: String(e.petDamage), color: FONT.PURPLE, dy: 25 });
          if (e.dead || e.hp <= 0) {
            a.dead = true; a.status = 0;
            this.die(a, now);
          } else {
            a.play(ANIM.DAMAGE, now);
          }
        }));
        break;
      case "cure":
        steps.push(this.waitStep(200, () => { a.status = e.status; }));
        break;
      case "stun":
        steps.push(this.waitStep(400, () => { a.status = e.status; }));
        break;
      case "charge":
      case "noguard":
        steps.push(this.waitStep(500, (now) => { this.showSkill(e.skill || "蓄力", now); a.play(ANIM.GUARD, now); }));
        break;
      case "hide": {
        // 地球一周（BF，oft.cpp monster case 80）：朝自己背后走出画面（己方方向 7 往右下、敌方方向 3 往左上），
        // 下回合（BI，ATT_IN）从画面另一头进场攻击，像绕了地球一圈
        steps.push(this.waitStep(1, (now) => this.showSkill(e.skill, now)));
        const out: [number, number] = a.f.slot < 10 ? [880, a.homeY + (880 - a.homeX) * 0.75] : [-80, a.homeY - (a.homeX + 80) * 0.75];
        steps.push(this.walkStep(a, () => out));
        steps.push(this.waitStep(1, () => { a.hidden = true; a.x = a.homeX; a.y = a.homeY; }));
        break;
      }
      case "item":
        // 道具（BJ，使用者身上放出 SPR_item3）：播放同咒术
        return this.magicSteps(a, group, ITEM_EFFECT_USER);
      case "regen":
        // 咒 / 恩 / 祝每回合的增减（BD）：HP 绿字、MP 黄字（减少时红字）
        steps.push(this.waitStep(500, (now) => {
          a.hp = e.hp; if (a.f.slot === this.me) a.mp = e.actorMp;
          if (e.damage !== 0) this.popup(a, now, { text: String(Math.abs(e.damage)), color: e.damage > 0 ? FONT.GREEN : FONT.RED });
          if (e.mpDamage !== 0) this.popup(a, now, { text: String(Math.abs(e.mpDamage)), color: e.mpDamage > 0 ? FONT.YELLOW : FONT.RED, dy: 14 });
          if (e.damage > 0 || e.mpDamage > 0) sfx(102, a.x); // master：HP / MP 回复时 SE 102
        }));
        break;
      case "heal":
      case "revive": {
        const t = this.fighters.get(e.target);
        if (!t) break;
        let doneHit = false, startAt = 0;
        const settleHeal = (now: number) => {
          if (doneHit) return;
          doneHit = true;
          t.hp = e.hp; t.status = e.status;
          if (e.kind === "revive") { t.dead = false; t.stars = false; t.deadAt = 0; t.dying = false; t.play(ANIM.STAND, now, true); }
          this.popup(t, now, { text: String(e.damage), color: FONT.GREEN });
          sfx(102, t.x);
        };
        steps.push((now) => {
          if (startAt === 0) {
            startAt = now;
            this.showSkill(e.skill, now);
            a.play(ANIM.ATTACK, now, false, () => settleHeal(this.vnow));
          }
          if (!doneHit && now - startAt > 2500) settleHeal(now);
          return doneHit && (a.idle(this.host.assets, now) || now - startAt > 2500);
        });
        break;
      }
    }
    return steps;
  }

  /**
   * 咒术（BJ）：施法者转回原来的方向站着、身上放出 MAGIC_EFFECT_USER，接着每个对象身上放出效果动画（回复 / 状态 / 攻击魔法的图），
   * 播完时一起结算：回复与复活冒绿字，攻击魔法冒红字，附加状态失败冒"Fail..."，闪开冒"Miss"。没有对象（MP 不够、沉默）时只冒"Fail..."。
   */
  private magicSteps(a: Fighter, group: BattleEvent[], userEffect = JUJUTU.EFFECT_USER): Step[] {
    const first = group[0];
    const steps: Step[] = [];
    steps.push(this.waitStep(380, (now) => {
      this.showSkill(first.skill, now);
      a.dir = a.homeDir();
      a.play(ANIM.STAND, now, true);
      a.mp = first.actorMp;

      this.animOnce(userEffect, a.x, a.y, now);
      if (first.target < 0 && first.result === "fail") this.popup(a, now, { icon: CG.ICON_FAIL });
    }));
    const hits = group.filter((e) => e.target >= 0 && this.fighters.has(e.target));
    if (hits.length === 0) return steps;
    const spd = Math.max(1, battleSpeed() * 0.75);
    let wait = Math.max(140, Math.round(450 / spd));
    steps.push(this.waitStep(1, (now) => {
      const att = first.att ? first.att.split("|").map(Number) : null;
      if (att && first.effect) {
        const [type, slice, show, sx, sy] = att;
        if (show === 1 || type === 2 || type === 4) {
          let x = sx + 80, y = sy + 60;
          if (show !== 1) {
            const ts = hits.map((e) => this.fighters.get(e.target)!);
            x = sx + ts.reduce((s, t) => s + t.homeX, 0) / ts.length;
            y = sy + ts.reduce((s, t) => s + t.homeY, 0) / ts.length;
          }
          wait = Math.max(wait, Math.min(2200, this.animOnce(first.effect, x, y, now)));
        } else {
          hits.forEach((e, i) => {
            const t = this.fighters.get(e.target)!, delay = type === 0 ? 0 : Math.round((i * slice) / spd);
            wait = Math.max(wait, Math.min(2200, delay + this.animOnce(first.effect, t.homeX + sx, t.homeY + sy, now + delay)));
          });
        }
        return;
      }
      for (const e of hits) {
        const t = this.fighters.get(e.target)!;
        if (e.effect) wait = Math.max(wait, Math.min(2200, this.animOnce(e.effect, t.x, t.y, now)));
      }
    }));
    let at = -1;
    steps.push((now) => {
      if (at < 0) at = now;
      if (now - at < wait) return false;
      for (const e of hits) this.applyMagic(e, this.fighters.get(e.target)!, a, now);
      return true;
    });
    steps.push(this.waitStep(150));
    return steps;
  }

  private applyMagic(e: BattleEvent, t: Fighter, a: Fighter, now: number) {
    if (e.effect === 100606) t.reversed = e.ok; // MAGIC_AttReverse（BR）：头上的反转记号
    switch (e.result) {
      case "heal":
      case "revive":
        if (e.result === "revive" && e.hp > 0) { t.dead = false; t.stars = false; t.deadAt = 0; t.dying = false; t.play(ANIM.STAND, now, true); }
        if (e.damage > 0 || e.result === "revive") this.popup(t, now, { text: String(e.damage), color: FONT.GREEN });
        if (e.damage > 0 || e.mpDamage > 0 || e.result === "revive") sfx(102, t.x); // master：HP / MP 回复时 SE 102
        if (e.mpDamage > 0) { if (t !== a) t.mp += e.mpDamage; this.popup(t, now, { text: String(e.mpDamage), color: FONT.YELLOW, dy: 14 }); } // 对自己用时 actorMp 已经是回复后的
        if (e.petDamage > 0) this.popup(t, now, { text: String(e.petDamage), color: FONT.GREEN, dy: 25 });
        break;
      case "fail":
        this.popup(t, now, { icon: CG.ICON_FAIL });
        break;
      case "dodge":
        this.popup(t, now, { icon: CG.ICON_MISS });
        break;
      case "damage":
        // 咒术的伤害（oft.cpp master 的 set_jujutsu_hit_mark）不放 play_damage，原地抖动不套近战击退
        this.applyHit(e, t, a, now, 0, true);
        return;
    }
    t.hp = e.hp; t.status = e.status;
    if (t.f.rideMaxHp > 0) t.rideHp = e.rideHp;
  }

  /** 在 (x, y) 放一次动画（不循环，随 battleSpeed 缩放避免施法卡顿）；回传播放时间 */
  private animOnce(id: number, x: number, y: number, now: number): number {
    const def = this.host.assets.anim(id);
    const act = def && findAction(def, 0, ANIM.STAND);
    const spd = Math.max(1, battleSpeed() * 0.75);
    const rawMs = act && act.frames.length > 0 ? act.frames.length * Math.max(1, act.ticks) * FRAME : 480;
    const ms = Math.max(140, Math.round(rawMs / spd));
    let last = -1; // 放过音效的最后一帧
    this.fx.push({ at: now, ms, draw: (_k, age) => {
      if (age < 0) return; // 还没轮到（轮流攻击的时间差）
      const d = this.host.assets.anim(id), ac = d && findAction(d, 0, ANIM.STAND);
      if (!ac || ac.frames.length === 0) return;
      const frameMs = Math.max(1, ac.ticks) * FRAME / spd;
      const i = Math.min(ac.frames.length - 1, Math.floor(age / frameMs));
      // 咒术、技能的效果动画和角色一样由 pattern() 播：帧事件 1..9999 是音效（跳过的帧也补放）
      for (let k = last + 1; k <= i; k++) { const ev = ac.frames[k][3]; if (ev > 0 && ev < 10000) sfx(ev, x); }
      last = Math.max(last, i);
      const [img, fx, fy] = ac.frames[i];
      if (img >= 0) this.host.ui.image(img, x + fx, y + fy, undefined, true);
    } });
    return ms;
  }

  /**
   * 捕捉（oft.cpp 35..45）：走到敌人面前做攻击动作，命中帧冒"Capture!"，然后拖着敌人往回走；
   * 成功时回到原位冒"Get!!"、敌人消失；失败时敌人挣脱，冒"Fail..."、生气一下再走回去。
   */
  private captureSteps(a: Fighter, e: BattleEvent): Step[] {
    const t = this.fighters.get(e.target);
    if (!t) return [];
    const front = (): [number, number] => {
      const dx = a.homeX - t.homeX, dy = a.homeY - t.homeY, len = Math.hypot(dx, dy) || 1;
      return [t.homeX + dx / len * 50, t.homeY + dy / len * 50];
    };
    const steps: Step[] = [this.moveStep(a, front, 350)];
    let hit = false, at = 0;
    steps.push((now) => {
      if (at === 0) {
        at = now;
        a.dir = dirToward(t.x - a.x, t.y - a.y);
        a.play(ANIM.ATTACK, now, false, () => { hit = true; this.popup(a, this.vnow, { icon: CG.ICON_CAPTURE }); });
      }
      if (!hit && now - at > 2500) hit = true;
      return hit && (a.idle(this.host.assets, now) || now - at > 2500);
    });
    // 拖着敌人往回走：敌人跟在身后
    const pull = e.ok ? 1 : 0.4;
    // 起点要在开始拖的那一刻才记（走到敌人面前之后）；以前在排步骤时就记，记到的是原位，人一下子跳回去、敌人也没被拖，看起来像原地抓
    let ax = 0, ay = 0, tx0 = 0, ty0 = 0;
    let from = 0;
    steps.push((now) => {
      if (from === 0) {
        from = now; ax = a.x; ay = a.y; tx0 = t.x; ty0 = t.y;
        a.play(ANIM.WALK, now, true); t.play(ANIM.WALK, now, true); a.dir = (a.dir + 4) & 7;
      }
      const pullMs = Math.max(FRAME, 900 / Math.max(1, battleSpeed() * 0.85));
      const k = Math.min(1, (now - from) / pullMs) * pull;
      a.x = ax + (a.homeX - ax) * k; a.y = ay + (a.homeY - ay) * k;
      t.x = tx0 + (a.x - ax); t.y = ty0 + (a.y - ay); // 敌人跟在身后被拖着走
      return now - from >= pullMs * pull;
    });
    if (e.ok) {
      steps.push(this.waitStep(900, (now) => {
        a.play(ANIM.STAND, now, true); a.dir = a.homeDir();
        t.gone = true;
        this.popup(a, now, { icon: CG.ICON_GET });
        if (a.f.slot === this.me && !this.quick) this.host.captured(); // 抓到宠物的音乐（oft.cpp 8675：play_bgm(0)）
      }));
    } else {
      steps.push(this.waitStep(700, (now) => { this.popup(a, now, { icon: CG.ICON_FAIL }); a.play(ANGRY, now, true); }));
      steps.push((now) => { t.play(ANIM.STAND, now, true); return true; });
      steps.push(this.moveStep(t, () => [t.homeX, t.homeY], 300));
      steps.push(this.moveStep(a, () => [a.homeX, a.homeY], 300, false));
      steps.push(this.waitStep(80, () => { a.dir = a.homeDir(); t.dir = t.homeDir(); }));
    }
    return steps;
  }

  /**
   * 正统石器【合击 (Co-op Attack)】，照原版 oft.cpp 的 ATT_SYNCHRONOUS（BY 指令）：
   *   1. 所有参战者同时从各自原位冲向目标，各自停在「自己原位→目标」那条线上离目标 64 像素处（case 1），
   *      所以会围在目标身边散开站，不叠成一团（以前叠在同一点，10 人合击时后面的人被前面的人挡住，看起来像没出手）
   *   2. 全员到齐（case 19 等 LONG_WORK 归零）才由敏捷最高的人先打；每个人打到命中帧时，下一个人接着出手（ATR_BODY_WORK(1)）
   *   3. 每个人自己的攻击动作播完、稍停（case 3 的 STIMER）就自己走回原位（ATR_SYNC_FLG → VCT 4），
   *      不等后面的人，所以敏高的先出手也先归位
   *   4. 最后一人（ATR_SYNC_FLG 2）带着合击总伤害结算，只弹一个总数字
   */
  private coopSteps(group: BattleEvent[]): Step[] {
    const first = group[0];
    const t0 = this.fighters.get(first.target);
    if (!t0) return [];
    const entries = group.map((e) => ({ e, a: this.fighters.get(e.actor) })).filter((x): x is { e: BattleEvent; a: Fighter } => !!x.a && !x.a.gone);
    if (entries.length === 0) return [];
    const n = entries.length;
    const label = first.skill || `合击×${n}`;
    const steps: Step[] = [
      this.waitStep(1, () => {
        this.host.onActorChange?.(entries[0].a.f.slot, label);
      }),
    ];

    // 1) 所有合击者同时从各自原位冲向目标，停在自己那条线上离目标 64 像素处（和单人近战 attackSteps 的落点一样）
    const front = (a: Fighter): [number, number] => {
      const dx = a.homeX - t0.homeX, dy = a.homeY - t0.homeY, len = Math.hypot(dx, dy) || 1;
      return [t0.homeX + dx / len * 64, t0.homeY + dy / len * 64];
    };
    const walks = entries.map(({ a }) => this.walkStep(a, () => front(a)));
    const walkDone = entries.map(() => false);
    steps.push((now) => {
      let all = true;
      for (let i = 0; i < n; i++) {
        if (walkDone[i]) continue;
        if (walks[i](now)) {
          walkDone[i] = true;
          const a = entries[i].a;
          a.dir = dirToward(t0.homeX - a.x, t0.homeY - a.y);
          a.play(ANIM.STAND, now, true);
        } else {
          all = false;
        }
      }
      return all;
    });

    // 汇总整个合击的实际有效伤害（吸收/反射/守无效不计入目标掉血总和！）
    const lastEvt = entries[n - 1].e;
    const isHitDmg = (r: string) => r !== "absorb" && r !== "reflect" && r !== "vanish" && r !== "dodge" && r !== "miss";
    const totalDamage = entries.reduce((sum, x) => sum + (isHitDmg(x.e.result) ? Math.max(0, x.e.damage) : 0), 0);
    const totalPetDamage = entries.reduce((sum, x) => sum + (isHitDmg(x.e.result) ? Math.max(0, x.e.petDamage) : 0), 0);
    const totalMpDamage = entries.reduce((sum, x) => sum + (isHitDmg(x.e.result) ? Math.max(0, x.e.mpDamage) : 0), 0);
    const anyCrit = entries.some((x) => x.e.result === "critical");
    const anyGuarded = entries.some((x) => x.e.guarded);
    const anyDead = entries.some((x) => x.e.dead);
    const anyFall = entries.some((x) => x.e.fall);
    const maxFly = entries.reduce((mx, x) => Math.max(mx, x.e.fly), 0);
    const mergedFinal: BattleEvent = {
      ...lastEvt,
      result: totalDamage > 0 ? (anyCrit ? "critical" : "normal") : lastEvt.result,
      damage: totalDamage,
      petDamage: totalPetDamage,
      mpDamage: totalMpDamage,
      guarded: anyGuarded,
      dead: anyDead,
      fall: anyFall,
      fly: maxFly,
    };

    // 2) 接力出手 + 各自归位（一个复合步骤里同时推动全员）：
    //    第 k 人打到命中帧 → 第 k+1 人开始攻击；第 k 人自己的攻击动作播完、稍停后就自己走回原位，不等后面的人。
    //    光/镜/守的那一下单独结算；普通中间人只出火花与挨打抖动；最后一人带合击总伤害统一结算、弹一个总数字。
    type Phase = "wait" | "attack" | "back" | "done";
    const st = entries.map(() => ({ phase: "wait" as Phase, at: 0, hit: false, ended: 0, back: null as Step | null }));
    const strike = (idx: number, ts: number) => {
      const s = st[idx];
      if (s.hit) return;
      s.hit = true;
      const { e, a } = entries[idx];
      const isLast = idx === n - 1;
      const t = this.fighters.get(e.target) ?? t0;
      const g = e.guardian >= 0 ? this.fighters.get(e.guardian) : undefined;
      const victim = g ?? t;
      if (isLast) {
        this.applyHit(mergedFinal, victim, a, ts);
        if (totalDamage > 0) a.freeze(ts, (anyCrit ? 32 : 8) * FRAME / Math.max(1, battleSpeed() * 0.75));
      } else if (e.result === "absorb" || e.result === "reflect" || e.result === "vanish") {
        this.applyHit(e, victim, a, ts);
      } else {
        // 中间合击者：放武器命中音效 + 命中火花 + 轻微抖动，不单独弹碎数字、不提前击退/倒地
        // 目标在防御（或这一下被整个挡下）就和单人攻击一样摆防御动作、放蓝色火花，不能每一下都像挨打、只有最后一下才防御
        const guardPose = hitPose(e) === "guard";
        sfx(damageSe(a.hitMarker), victim.x);
        this.hitMark(victim, ts, guardPose, e.result === "critical");
        victim.play(guardPose ? ANIM.GUARD : ANIM.DAMAGE, ts);
        victim.shakeUntil = ts + 5 * FRAME / Math.max(1, battleSpeed() * 0.75);
        if (e.actorHp > a.hp) this.popup(a, ts, { text: String(e.actorHp - a.hp), color: FONT.GREEN });
        a.hp = e.actorHp;
      }
      // 原版 case 2 命中时 ATR_VCT_NO(下一个) = 2：下一个人马上接着打
      if (idx + 1 < n && st[idx + 1].phase === "wait") startAttack(idx + 1, ts);
    };
    const startAttack = (idx: number, now: number) => {
      const s = st[idx], { a } = entries[idx];
      s.phase = "attack"; s.at = now;
      const t = this.fighters.get(entries[idx].e.target) ?? t0;
      this.host.onActorChange?.(a.f.slot, `${label}(${idx + 1}/${n})`);
      a.dir = dirToward(t.x - a.x, t.y - a.y);
      // 中间的命中打在这一下实际挨打的人身上（有守护者就是守护者）；攻击者每被定格一次，保底计时跟着往后挪
      a.play(ANIM.ATTACK, now, false, () => strike(idx, this.vnow), (mk) => {
        const ev = entries[idx].e, g = ev.guardian >= 0 ? this.fighters.get(ev.guardian) : undefined;
        s.at += this.midHit(ev, g ?? t, a, mk, this.vnow);
      });
    };
    steps.push((now) => {
      if (st[0].phase === "wait") startAttack(0, now);
      let all = true;
      for (let i = 0; i < n; i++) {
        const s = st[i], { a } = entries[i];
        if (s.phase === "done" || s.phase === "wait") { if (s.phase === "wait") all = false; continue; }
        if (s.phase === "attack") {
          all = false;
          if (!s.hit && now - s.at > 1500) strike(i, now); // 没有命中帧的动画：保底
          if (!s.hit) continue;
          if (s.ended === 0 && a.idle(this.host.assets, now)) s.ended = now;
          if (s.ended === 0 && now - s.at > 2200) s.ended = now;
          // case 3 的 STIMER：动作播完稍停再走；最后一人多停一下让总数字看得清
          const post = (i === n - 1 ? 8 : 3) * FRAME / Math.max(1, battleSpeed());
          if (s.ended > 0 && now - s.ended >= post) {
            if (a.fly || a.gone || a.dead) { s.phase = "done"; continue; } // 被镜之精灵反射打死的合击者留在原地倒下（击退动作结束时 die）
            s.phase = "back";
            s.back = this.walkStep(a, () => [a.homeX, a.homeY]);
          } else continue;
        }
        if (s.phase === "back") {
          if (a.fly || a.gone || s.back!(now)) {
            s.phase = "done";
            if (!a.fly && !a.gone) {
              a.dir = a.homeDir();
              if (!a.dead) a.play(ANIM.STAND, now, true);
            }
          } else all = false;
        }
      }
      return all;
    });
    return steps;
  }

  /** 攻击（含连击、最多 5 轮原地连续反击、守护）：走到目标面前 → 攻击并在命中帧结算 → 若触发近战反击则双方原地连续互反 → 最后走回原位 */
  private attackSteps(a: Fighter, group: BattleEvent[], pairedCounters: BattleEvent[] = []): Step[] {
    const steps: Step[] = [];
    const first = group[0];
    if (first.shoot > 0 && !a.hidden) return first.shoot === 4 ? this.boomerangSteps(a, group) : this.shootSteps(a, group);
    const t0 = this.fighters.get(first.target);
    if (!t0) return [];
    const front = (t: Fighter): [number, number] => {
      const dx = a.homeX - t.homeX, dy = a.homeY - t.homeY, len = Math.hypot(dx, dy) || 1;
      return [t.homeX + dx / len * 64, t.homeY + dy / len * 64]; // case 1：距离 ≤ 32×2 就到了
    };
    if (a.hidden) {
      // 地球一周的第二回合（BI，oft.cpp ATT_IN）：己方从左上角 (−SCREEN_OUT, 8)、敌方从右下角进场，走到目标面前攻击，打完照常走回原位
      steps.push(this.waitStep(1, (now) => {
        a.hidden = false;
        [a.x, a.y] = a.f.slot < 10 ? [-80, 8] : [880, 592];
        this.showSkill(first.skill, now);
      }));
      steps.push(this.walkStep(a, () => front(t0)));
    } else {
      steps.push(this.waitStep(1, (now) => {
        this.showSkill(first.skill, now);
        this.skillIcon(a, first.icon, now);
        if (first.kind === "counter") this.popup(a, now, { icon: CG.ICON_COUNTER });
      }));
      steps.push(this.walkStep(a, () => front(t0)));
    }
    for (const e of group) {
      const t = this.fighters.get(e.target);
      if (!t) continue;
      const g = e.guardian >= 0 ? this.fighters.get(e.guardian) : undefined;
      if (g) {
        // 守护者冲到被守护者身前替他挨打
        steps.push(this.moveStep(g, () => {
          const [fx, fy] = front(t);
          return [(fx + t.homeX) / 2, (fy + t.homeY) / 2];
        }, 200));
      }
      // case 2：播攻击动作，命中帧结算并定住 hit stop（随 battleSpeed 缩放），连击或紧接反击时不等顿直接衔接
      let hit = false, at = 0, ended = 0;
      const strike = (now: number) => {
        if (hit) return;
        hit = true; this.applyHit(e, g ?? t, a, now);
        if (e.damage > 0 || e.result === "vanish" || e.result === "absorb") {
          a.freeze(now, (e.result === "critical" ? 32 : 8) * FRAME / Math.max(1, battleSpeed() * 0.75));
        }
      };
      steps.push((now) => {
        if (at === 0) {
          at = now;
          a.dir = dirToward(t.x - a.x, t.y - a.y);
          a.play(ANIM.ATTACK, now, false, () => strike(this.vnow), (mk) => { at += this.midHit(e, g ?? t, a, mk, this.vnow); });
        }
        if (!hit && now - at > 2500) strike(now);
        if (!hit) return false;
        if (ended === 0 && a.idle(this.host.assets, now)) ended = now;
        if (ended === 0 && now - at > 4000) ended = now;
        const hasCounter = pairedCounters.length > 0;
        const postDelay = (e.combo || hasCounter) ? 0 : (20 * FRAME / Math.max(1, battleSpeed()));
        return ended > 0 && now - ended >= postDelay;
      });
      if (g && pairedCounters.length === 0) {
        steps.push((now) => {
          if (g.gone || g.fly) return true;
          if (g.motion) return false;
          if (g.dead) {
            if (g.deadAt === 0) this.die(g, now);
            return true;
          }
          if (Math.hypot(g.x - g.homeX, g.y - g.homeY) > 2) {
            g.x = g.homeX; g.y = g.homeY;
          }
          g.dir = g.homeDir();
          g.play(ANIM.STAND, now, true);
          return true;
        });
      }
    }
    // 若紧接连续近战反击（最多 5 轮）：双方就地往返互反，全部反击结束后再归位！
    if (pairedCounters.length > 0) {
      const defFighter = this.fighters.get(pairedCounters[0].actor);
      for (let ci = 0; ci < pairedCounters.length; ci++) {
        const pc = pairedCounters[ci];
        const isLastCounter = ci === pairedCounters.length - 1;
        const cActor = this.fighters.get(pc.actor);
        const cTarget = this.fighters.get(pc.target);
        if (!cActor || !cTarget) continue;
        let cHit = false, cAt = 0, cEnd = 0;
        const cStrike = (now: number) => {
          if (cHit) return;
          cHit = true;
          // 反击打在冲过来贴身的进攻者 a 身上时，归位点保持当前贴身处；打在守方身上时归位点始终是其原位 home
          this.applyHit(pc, cTarget, cActor, now, damageSe(cActor.hitMarker), false, cTarget !== a);
          if (pc.damage > 0 || pc.result === "vanish" || pc.result === "absorb") {
            cActor.freeze(now, (pc.result === "critical" ? 32 : 8) * FRAME / Math.max(1, battleSpeed() * 0.75));
          }
        };
        let cWait = 0;
        steps.push((now) => {
          if (cActor.gone || cActor.dead || cTarget.gone) return true;
          if (cAt === 0 && cActor.motion) {
            // 还击的人刚挨完上一下，还在被击退 → 停 → 走回站位。要等他站稳再出手：击退动作结束时会把他的动作换成走路 / 站立，
            // 还击的攻击动作会被这一下盖掉（没有还击动作，命中帧也到不了，只能等 2.5 秒的保底才结算）。最多等 1.5 秒，防卡死。
            if (cWait === 0) cWait = now;
            if (now - cWait < 1500) return false;
            cActor.motion = null;
          }
          if (cAt === 0) {
            cAt = now;
            this.host.onActorChange?.(cActor.f.slot, ci > 0 ? `连反×${ci + 1}` : "反击");
            this.popup(cActor, now, { icon: CG.ICON_COUNTER });
            cActor.dir = dirToward(cTarget.x - cActor.x, cTarget.y - cActor.y);
            cActor.play(ANIM.ATTACK, now, false, () => cStrike(this.vnow), (mk) => { cAt += this.midHit(pc, cTarget, cActor, mk, this.vnow); });
          }
          if (!cHit && now - cAt > 2500) cStrike(now);
          if (!cHit) return false;
          if (cEnd === 0 && cActor.idle(this.host.assets, now)) cEnd = now;
          if (cEnd === 0 && now - cAt > 4000) cEnd = now;
          const tail = isLastCounter ? (12 * FRAME / Math.max(1, battleSpeed())) : 0;
          return cEnd > 0 && now - cEnd >= tail;
        });
      }
      if (defFighter) steps.push(this.waitStep(1, () => { defFighter.dir = defFighter.homeDir(); }));
      // 若有守护者也顺便归位（不强杀正在击退/倒地的 motion，避免死亡宠冻格）
      const lastG = group[group.length - 1].guardian;
      if (lastG >= 0) {
        const g = this.fighters.get(lastG);
        if (g) {
          steps.push((now) => {
            if (g.gone || g.fly) return true;
            if (g.motion) return false;
            if (g.dead) {
              if (g.deadAt === 0) this.die(g, now);
              return true;
            }
            if (Math.hypot(g.x - g.homeX, g.y - g.homeY) > 2) {
              g.x = g.homeX; g.y = g.homeY;
            }
            g.dir = g.homeDir();
            g.play(ANIM.STAND, now, true);
            return true;
          });
        }
      }
    }
    // 若攻击者在反击 / 被镜之精灵反射中被击飞或阵亡，则不再走回原位：等击退动作演完后倒下（motion 结束时 die），
    // 以前这里照样走回去，打死他的那一下之后他走回原位站着，倒地动画根本没播
    const backStep = this.walkStep(a, () => [a.homeX, a.homeY]);
    let deadWait = 0;
    steps.push((now) => {
      if (a.fly || a.gone) return true;
      if (a.dead) {
        if (a.motion && a.deadAt === 0) {
          if (deadWait === 0) deadWait = now;
          if (now - deadWait < 2000) return false;
          a.motion = null;
        }
        if (a.deadAt === 0) this.die(a, now);
        return true;
      }
      return backStep(now);
    });
    steps.push(this.waitStep(1, (now) => { a.dir = a.homeDir(); if (!a.dead && !a.gone) a.play(ANIM.STAND, now, true); }));
    return steps;
  }

  /**
   * 飞行物（oft.cpp 的 T_PRIO_BOW 物件）：每帧按 pos() 的位置画，pos() 回 null 就消失。
   * 图号 ≥ 100000 是动画（按 dir 取攻击动作，循环播放），否则是地图图号。
   */
  private missile(img: number, dir: number, now: number, pos: () => [number, number] | null) {
    const fx: Fx = { at: now, ms: 1e9, draw: (_k, age) => {
      const p = pos();
      if (!p) { fx.ms = 0; return; }
      if (img >= 100000) this.animAt(img, p[0], p[1], age, dir, ANIM.ATTACK);
      else this.host.ui.image(img, p[0], p[1]);
    } };
    this.fx.push(fx);
  }

  /** 原版 radar 的 32 方向（0 朝上、顺时针），箭的图按 crs / 2 选 */
  private crs32(dx: number, dy: number): number {
    return ((Math.round(Math.atan2(dx, -dy) / (Math.PI * 2) * 32) % 32) + 32) % 32;
  }

  /**
   * 弓 / 投掷斧 / 碎石器（oft.cpp ATT_BOW，向量 30..33）：站在原地做攻击（弓）或投掷动作，命中帧飞出飞行物与地上的影子，
   * 每帧 32 像素飞到目标、落到时结算；连击就一支一支射。
   */
  private shootSteps(a: Fighter, group: BattleEvent[]): Step[] {
    const steps: Step[] = [];
    const kind = group[0].shoot; // 1 弓、2 投掷斧、3 碎石器
    for (const e of group) {
      const t0 = this.fighters.get(e.target);
      if (!t0) continue;
      const g = e.guardian >= 0 ? this.fighters.get(e.guardian) : undefined;
      const t = g ?? t0;
      let launched = false, at = 0;
      steps.push((now) => {
        if (at === 0) {
          at = now;
          this.showSkill(e.skill, now);
          if (e === group[0]) this.skillIcon(a, e.icon, now);
          a.dir = dirToward(t.x - a.x, t.y - a.y);
          a.play(kind === 1 ? ANIM.ATTACK : ANIM.THROW, now, false, () => { launched = true; });
        }
        if (!launched && now - at > 2500) launched = true; // 动画数据没到时也不能卡住
        return launched;
      });
      let from: [number, number] | null = null, start = 0, ms = 0, hit = false, done = 0;
      const spd = Math.max(1, battleSpeed() * 0.75);
      steps.push((now) => {
        if (!from) {
          from = [a.x, a.y]; start = now;
          const dx = t.x - from[0], dy = t.y - from[1], dist = Math.hypot(dx, dy);
          ms = Math.max(60, dist / MISSILE.SPEED * FRAME / spd);
          const crs = this.crs32(dx, dy), dir = dirToward(dx, dy);
          const img = kind === 1 ? MISSILE.ARROW + (crs >> 1) : kind === 2 ? MISSILE.AXE : MISSILE.STONE;
          const shadow = kind === 1 ? img + 20 : kind === 2 ? MISSILE.AXE_SHADOW : MISSILE.STONE_SHADOW;
          const [sx, sy] = from;
          const k = () => Math.min(1, (this.vnow - start) / ms);
          // 影子贴着地面直飞；飞行物从 28 像素高射出，中途再抛高一点（原版用 ATR_V_MINI 的抛物线）
          this.missile(shadow, dir, now, () => hit ? null : [sx + dx * k(), sy + dy * k()]);
          this.missile(img, dir, now, () => { if (hit) return null; const q = k(); return [sx + dx * q, sy + dy * q - 28 - 36 * Math.sin(Math.PI * q)]; });
        }
        if (!hit && now - start >= ms) {
          hit = true; done = now;
          this.applyHit(e, t, a, now, kind === 1 ? 12 : 252);
          // axe_shadow：打中后斧头弹开（hit stop 8 帧 + 弹 35 帧）落地，SE 251（打空了没有弹开）
          if (kind === 2 && (e.damage > 0 || e.result === "vanish" || e.result === "absorb")) this.later(now, (8 + 35) * FRAME / spd, () => sfx(251, t.x));
        }
        return hit && now - done >= 300 / spd && (a.idle(this.host.assets, now) || now - done > 2000);
      });
    }
    steps.push(this.waitStep(150, (now) => { a.dir = a.homeDir(); a.play(ANIM.STAND, now, true); }));
    return steps;
  }

  /**
   * 回力镖（oft.cpp ATT_BOOMERANG，向量 70..73）：攻击动作的命中帧丢出，飞过对方那一排（服务端 BoomerangVsTbl 的顺序）、
   * 经过每个人时结算，再飞回手上；接住时做挥手动作 16 帧。
   */
  private boomerangSteps(a: Fighter, group: BattleEvent[]): Step[] {
    const hits = group.flatMap((e) => { const t = this.fighters.get(e.target); return t ? [{ e, t }] : []; });
    if (hits.length === 0) return [];
    const steps: Step[] = [];
    let launched = false, at = 0;
    steps.push((now) => {
      if (at === 0) {
        at = now;
        this.showSkill(group[0].skill, now);
        this.skillIcon(a, group[0].icon, now);
        a.dir = dirToward(hits[0].t.x - a.x, hits[0].t.y - a.y);
        a.play(ANIM.ATTACK, now, false, () => { launched = true; });
      }
      if (!launched && now - at > 2500) launched = true;
      return launched;
    });
    type Leg = { from: [number, number]; to: [number, number]; ms: number; hit: { e: BattleEvent; t: Fighter } | null };
    const legs: Leg[] = [];
    let idx = 0, legAt = 0, cur: [number, number] | null = null, flying = false, caught = false;
    steps.push((now) => {
      if (!flying) {
        flying = true; legAt = now;
        const spd = Math.max(1, battleSpeed() * 0.75);
        let p: [number, number] = [a.x, a.y];
        const stops = [...hits.map((h) => ({ pt: [h.t.x, h.t.y] as [number, number], hit: h as Leg["hit"] })), { pt: [a.x, a.y] as [number, number], hit: null }];
        for (const s of stops) {
          legs.push({ from: p, to: s.pt, ms: Math.max(60, Math.hypot(s.pt[0] - p[0], s.pt[1] - p[1]) / 24 * FRAME / spd), hit: s.hit });
          p = s.pt;
        }
        cur = [a.x, a.y];
        const img = this.host.assets.anim(MISSILE.BOOMERANG) ? MISSILE.BOOMERANG : MISSILE.AXE;
        this.missile(img, a.dir, now, () => caught || !cur ? null : [cur[0], cur[1] - 28]);
      }
      const leg = legs[idx], q = Math.min(1, (now - legAt) / leg.ms);
      cur = [leg.from[0] + (leg.to[0] - leg.from[0]) * q, leg.from[1] + (leg.to[1] - leg.from[1]) * q];
      if (q < 1) return false;
      if (leg.hit) this.applyHit(leg.hit.e, leg.hit.t, a, now, 252); // boomerang：打中 SE 252
      idx++; legAt = now;
      if (idx < legs.length) return false;
      caught = true;
      return true;
    });
    steps.push(this.waitStep(16 * FRAME, (now) => { a.play(ANIM.HAND, now, true); }));
    steps.push(this.waitStep(80, (now) => { a.dir = a.homeDir(); a.play(ANIM.STAND, now, true); }));
    return steps;
  }

  /** 过 ms 之后做一次 fn（跟着战斗的时钟走，挂在特效清单上） */
  private later(now: number, ms: number, fn: () => void) {
    let done = false;
    this.fx.push({ at: now, ms: ms + 100, draw: (_k, age) => { if (!done && age >= ms) { done = true; fn(); } } });
  }

  /**
   * 结算一下的演出。hitSe 是挨打的声音：近战照攻击动画的命中帧记号（play_damage）；远程武器由飞行物自己放
   * （oft.cpp bow 12、axe_shadow / stone_shadow / boomerang 252），所以呼叫的地方另外给。
   */
  private applyHit(e: BattleEvent, t: Fighter, a: Fighter, now: number, hitSe = damageSe(a.hitMarker), noKnockback = false, restHome = true) {
    if (t.holdUntil > 0) { t.holdUntil = 0; t.shakeUntil = Math.min(t.shakeUntil, now); } // 连打的最后一下：前面几下撑着的姿势与抖动到此为止，下面照常结算
    switch (e.result) {
      case "dodge": {
        // 闪避：往攻击者的反方向退一步再走回原位（跟随战斗时钟 t.motion，不用 setTimeout 防连闪位置错乱）
        sfx(8, t.x);
        const rest: [number, number] = restHome ? [t.homeX, t.homeY] : (t.motion ? t.motion.rest : knockbackRest(t.x, t.y, t.homeX, t.homeY));
        const [rx, ry] = rest;
        this.popup(t, now, { icon: CG.ICON_MISS });
        const dx = rx - a.x, dy = ry - a.y, len = Math.hypot(dx, dy);
        const rawX = len > 0 ? rx + dx / len * 42 : rx - 32;
        const rawY = len > 0 ? ry + dy / len * 32 : ry - 24;
        const toX = Math.max(40, Math.min(760, rawX)), toY = Math.max(60, Math.min(540, rawY));
        const spd = Math.max(1, battleSpeed() * 0.75);
        t.motion = { phase: "back", from: [t.x, t.y], to: [toX, toY], at: now, ms: Math.max(FRAME, 8 * FRAME / spd), rest };
        return;
      }
      case "miss":
        sfx(8, t.x);
        this.popup(t, now, { icon: CG.ICON_MISS });
        break;
      case "guard":
        sfx(hitSe, t.x);
        this.popup(t, now, { icon: CG.ICON_GUARD, dy: 16, stay: true });
        this.hitMark(t, now, true, false);
        t.play(ANIM.GUARD, now);
        break;
      case "vanish":
        // 守之精灵（ATT_BALLIA）：SPR_barrior 盖在目标 y-32，没有数字、没有受伤动作，但有火花与声音、抖 8 帧
        sfx(hitSe, t.x);
        this.animOnce(FX.BARRIER, t.x, t.y - 32, now);
        this.hitMark(t, now, false, false);
        t.shakeUntil = now + 8 * FRAME;
        break;
      case "absorb":
        // 光之精灵（ATT_ABSORPTION）：SPR_kyusyu，伤害变成绿字回血（y-64），有火花与声音、抖 8 帧
        sfx(hitSe, t.x);
        this.animOnce(FX.ABSORB, t.x, t.y - 32, now);
        this.hitMark(t, now, false, false);
        this.popup(t, now, { text: String(e.damage), color: FONT.GREEN });
        t.shakeUntil = now + 8 * FRAME;
        break;
      case "reflect": {
        // 镜之精灵（ATT_REFLEX）：SPR_mirror 盖在目标身上，攻击者自己挨这一下：红字、受伤动作、抖 32 帧，死了就倒
        this.animOnce(FX.MIRROR, t.x, t.y - 32, now);
        sfx(hitSe, a.x);
        this.hitMark(a, now, false, false);
        this.popup(a, now, { text: String(e.damage), color: FONT.RED });
        a.play(ANIM.DAMAGE, now);
        a.shakeUntil = now + 32 * FRAME;
        if (e.actorHp <= 0) { a.dead = true; a.status = 0; a.dying = true; a.deadAt = 0; this.knockback(a, t, now, true, true, false); }
        break;
      }
      default: {
        const crit = e.result === "critical";
        sfx(hitSe, t.x);
        this.hitMark(t, now, e.guarded, crit);
        this.popup(t, now, { text: String(e.damage), color: crit ? FONT.YELLOW : FONT.RED });
        if (e.mpDamage > 0) this.popup(t, now, { text: String(e.mpDamage), color: FONT.YELLOW, dy: 14 });
        t.play(hitPose(e) === "guard" ? ANIM.GUARD : ANIM.DAMAGE, now);
        // hit stop：原地抖 8 帧（会心 32），然后被击退 52.5 像素（会心 81）、停 16 帧再走回原位（oft.cpp case 10..14）
        // 抖动时长随战速缩放（hitStopMs）；战速 1 时仍是 8 / 32 帧，与原版相同
        t.shakeUntil = now + hitStopMs(crit, battleSpeed());
        if (!e.fly && !e.guarded && !noKnockback) this.knockback(t, a, now, crit, !!e.dead, restHome);
      }
    }
    t.hp = e.hp; t.status = e.status;
    if (t.f.rideMaxHp > 0 && t.rideHp > 0) {
      // BATTLE_DamageSub：骑宠分到的伤害（BH 的 p），骑宠 HP 到 0 就落马，换回人的形象
      if (e.petDamage > 0) this.popup(t, now, { text: String(e.petDamage), color: FONT.RED, dy: 25 });
      t.rideHp = e.rideHp;
      if (e.fall) {
        t.rideHp = 0;
        t.f.sprite = t.f.fallSprite;
        if (t.f.slot === this.me) this.host.chat("你的座骑受伤过重，已退出战斗。", FONT.YELLOW);
      }
    }
    if (e.actorHp > a.hp) this.popup(a, now, { text: String(e.actorHp - a.hp), color: FONT.GREEN });
    a.hp = e.actorHp;
    if (e.fly) {
      t.motion = null;
      // 击飞（oft.cpp case 55：ATT_AKO1 / AKO2）：朝打他那个人面朝的方向（八向，FLY_DIR）飞出画面，飞出去就离场；服务端已把他请出战斗
      t.dead = true; t.status = 0; t.play(ANIM.DAMAGE, now);
      const [dx, dy] = FLY_DIR[a.dir & 7], len = 1;
      if (e.fly === 2 && !this.quick) {
        // 一下打飞（ATT_AKO2）：转圈、撞边反弹，没有起飞那一声（SE 11 只有直线飞的才放），每弹一次 SE 66
        const v = SPIN_FLY.speed / FRAME * Math.max(1, battleSpeed() * 0.75);
        t.spin = { x: t.x, y: t.y, vx: dx / len * v, vy: dy / len * v, bounces: 0, acc: 0, ms: 0 };
        t.fly = [0, 0];
      } else {
        sfx(11, t.x);
        t.fly = [dx / len * 63 / FRAME, dy / len * 63 / FRAME];
      }
      if (t.f.slot === this.me) {
        this.host.chat("你被击飞了！", FONT.YELLOW);
        // 本体被击飞后略留飞出动画，立刻截断本回合后续分身/怪物演出退出战斗画面
        if (this.end) {
          this.queue.splice(0, this.queue.length, this.waitStep(550));
        }
      }
    } else if (e.dead) {
      t.dead = true; t.status = 0;
      if (!this.quick) this.slowUntil = Math.max(this.slowUntil, now + Math.max(0, t.shakeUntil - now)); // 打倒的瞬间到他抖完：慢动作
      // 走回原位后才倒下（VCT_NO_DIE）；没有击退动作（防御中、无效……）就直接倒
      if (t.motion) t.dying = true; else this.die(t, now);
    }
  }

  /**
   * 攻击动画中间的命中（帧记号 10100..10199；原版 oft.cpp monster case 2 对 ATR_HIT ≥ 10100 的处理，目标 ATR_COMBO = 1）：
   * 每一下都有命中火花、挨打的声音（play_damage(记号 − 100)）、攻击者定格 8 帧；目标摆挨打（防御中是防御）姿势一直抖，
   * 不弹数字、不扣血、不击退，到最后一下（10000..10099，applyHit）才一起结算。
   * 这一击没打中（闪避、落空）、被守 / 光 / 镜之精灵挡下的不演，等最后一下照原来的演法。回传攻击者被定格了几毫秒（调用方把保底计时往后挪）。
   */
  private midHit(e: BattleEvent, t: Fighter, a: Fighter, marker: number, now: number): number {
    if (e.result === "dodge" || e.result === "miss" || e.result === "vanish" || e.result === "absorb" || e.result === "reflect") return 0;
    if (t.dead || t.gone || t.fly || t.hidden) return 0;
    const guard = hitPose(e) === "guard";
    sfx(damageSe(marker), t.x);
    this.hitMark(t, now, guard, false);
    t.play(guard ? ANIM.GUARD : ANIM.DAMAGE, now);
    t.shakeUntil = t.holdUntil = now + 4000; // 抖到最后一下为止（applyHit 解除）；最后一下万一没来，4 秒后自己停
    const ms = 8 * FRAME / Math.max(1, battleSpeed() * 0.75);
    a.freeze(now, ms);
    return ms;
  }

  /** 被击退：朝攻击者的反方向退 52.5 像素（会心 81），停顿并随 battleSpeed 加速走回原位（守方受击始终归回 homeX/homeY，杜绝连续受击/守护后漂移脱位） */
  private knockback(t: Fighter, a: Fighter, now: number, crit: boolean, dying: boolean, restHome = true) {
    const rest: [number, number] = restHome ? [t.homeX, t.homeY] : (t.motion ? t.motion.rest : knockbackRest(t.x, t.y, t.homeX, t.homeY));
    const [rx, ry] = rest;
    const dx = rx - a.x, dy = ry - a.y, len = Math.hypot(dx, dy) || 1, dist = crit ? 81 : 52.5;
    const toX = Math.max(40, Math.min(760, rx + dx / len * dist));
    const toY = Math.max(60, Math.min(540, ry + dy / len * dist * 0.75));
    const spd = Math.max(1, battleSpeed() * 0.75);
    const shake = Math.max(0, t.shakeUntil - now);
    t.motion = { phase: "back", from: [t.x, t.y], to: [toX, toY], at: now + shake, ms: Math.max(FRAME, (crit ? 18 : 15) * FRAME / spd), rest };
    t.dying = dying;
  }

  /** 倒下：播一次倒地动画，播完头上绕星星、SE 6（VCT_NO_DIE+2 set_piyo_loop） */
  private die(t: Fighter, now: number) {
    t.dying = false; t.holdUntil = 0; t.shakeUntil = 0; t.deadAt = now; t.play(ANIM.DEAD, now);
  }

  /** 攻击者头上的技能图示（set_damage_num 的图示型：目标 y-48，静止 84 帧） */
  private skillIcon(a: Fighter, code: number, now: number) {
    const img = SKILL_ICON[code];
    if (!img) return;
    const x = a.x, y = a.y - 48;
    this.fx.push({ at: now, ms: 84 * FRAME, draw: (_k, age) => { if (img >= 100000) this.animAt(img, x, y, age); else this.host.ui.image(img, x, y); } });
  }

  // ---------------- 每帧 ----------------

  private lastNow = 0;
  /** 战斗的时钟：平常跟着真实时间走，慢动作（slowUntil 之前）时只走 1/4 */
  private vnow = performance.now();
  private slowUntil = 0;

  /** 战斗中按 Esc 时优先关闭咒术/道具/换宠/宠物技能子窗口；若无子窗口打开返回 false 交由系统菜单打开 ESC */
  closeSubMenu(): boolean {
    if (this.magicMenu || this.itemMenu || this.petChange || this.magicItem || this.itemPick) {
      this.offButtons();
      return true;
    }
    if (this.petSelecting) {
      this.petSkill = -1;
      this.petSelecting = false;
      this.petWnd = true;
      return true;
    }
    if (this.petWnd) {
      this.petWnd = false;
      return true;
    }
    return false;
  }

  /** 这一帧战斗里画出的整图窗口（换宠、咒术、宠物技能）：main.ts 拿它把被挡住的聊天字略去，头顶名字也用（flushNames） */
  rects: Rect[] = [];

  frame(realNow: number, blockInput = false) {
    const ui = this.host.ui;
    this.rects = [];
    const rdt =this.lastNow > 0 ? Math.min(100, realNow - this.lastNow) : FRAME;
    this.lastNow = realNow;
    const dt = this.vnow < this.slowUntil ? rdt / 4 : rdt;
    this.vnow += dt;
    const now = this.vnow;
    const spd = Math.max(1, battleSpeed() * 0.75);
    for (const f of this.fighters.values()) {
      if (f.gone) continue;
      if (f.fly && f.spin) {
        const sp = f.spin;
        if (spinFlyStep(sp, dt)) sfx(66, sp.x);
        f.x = sp.x; f.y = sp.y;
        // 一帧转一个方向（CHR_ANG ±1），弹过奇数次就反着转
        for (sp.acc += dt * spd; sp.acc >= FRAME; sp.acc -= FRAME) f.dir = (f.dir + (sp.bounces & 1 ? 7 : 1)) & 7;
        if (spinFlyGone(sp)) { f.gone = true; f.fly = null; f.spin = null; }
        continue;
      }
      if (f.fly) {
        f.x += f.fly[0] * dt; f.y += f.fly[1] * dt;
        if (f.x < -120 || f.x > 920 || f.y < -120 || f.y > 720) { f.gone = true; f.fly = null; }
        continue;
      }
      const m = f.motion;
      if (m && now >= m.at) {
        const k = Math.min(1, (now - m.at) / m.ms);
        f.x = m.from[0] + (m.to[0] - m.from[0]) * k; f.y = m.from[1] + (m.to[1] - m.from[1]) * k;
        if (k >= 1) {
          if (m.phase === "back") f.motion = { phase: "wait", from: m.to, to: m.to, at: now, ms: Math.max(FRAME, 16 * FRAME / spd), rest: m.rest };
          else if (m.phase === "wait") {
            const [rx, ry] = m.rest;
            const d = Math.hypot(rx - f.x, ry - f.y);
            if (d < 2) {
              f.x = rx; f.y = ry; f.motion = null;
              if (f.dying) this.die(f, now); else if (!f.dead) f.play(ANIM.STAND, now, true);
            } else {
              f.motion = { phase: "return", from: [f.x, f.y], to: [rx, ry], at: now, ms: Math.max(FRAME, d / (f.dying ? 1 : 2.5) * FRAME / spd), rest: m.rest };
              f.play(ANIM.WALK, now, true);
            }
          } else {
            f.motion = null;
            if (f.dying) this.die(f, now); else if (!f.dead) f.play(ANIM.STAND, now, true);
          }
        }
      }
      // 保底防冻格：已死亡且没有位移/击飞的角色，若因守护打断或计时超时还没进入倒地动画，立刻触发倒地
      if (f.dead && !f.gone && !f.fly && !f.motion && (f.dying || f.deadAt === 0)) {
        this.die(f, now);
      }
      // 倒地动画播完：星星绕头 + SE 6（VCT_NO_DIE+2）
      if (f.dead && f.deadAt > 0 && !f.stars) {
        const def = this.host.assets.anim(f.f.sprite), act = def && findAction(def, f.dir, ANIM.DEAD);
        const len = act && act.frames.length ? act.frames.length * Math.max(1, act.ticks) * FRAME : 600;
        if (now - f.deadAt >= len) { f.stars = true; sfx(6, f.x); }
      }
    }
    while (this.queue.length > 0 && this.queue[0](now)) this.queue.shift();
    let spinning = false;
    for (const f of this.fighters.values()) if (f.spin && !f.gone) { spinning = true; break; }
    const idle = this.queue.length === 0 && !spinning; // 还有人在转圈飞就不算演完，不然最后一只被打飞时战斗画面会先关掉
    // 回合演出结束后兜底校正所有存活且无位移的角色恢复原位站立（彻底消除任何位置漂移或原地跑步）
    if (idle) {
      for (const f of this.fighters.values()) {
        if (!f.gone && !f.dead && !f.fly && !f.motion) {
          const drifted = Math.hypot(f.x - f.homeX, f.y - f.homeY) > 1 || f.dir !== f.homeDir() || f.isWalking();
          if (drifted) {
            f.x = f.homeX; f.y = f.homeY; f.dir = f.homeDir();
            if (f.isWalking()) f.play(ANIM.STAND, now, true);
          }
        }
      }
    }
    if (idle && !this.end && this.menuAt === 0 && this.tiles !== null && !(this.surprise === 2 && this.turns === 0)) this.openMenu(now);

    this.drawBackground();
    this.drawFighters(now);
    this.drawCtrlArrow(now); // 手动指挥时正在下指令的那个单位头顶的小箭头
    this.drawFx(now);
    ui.bottomBar(); // 最下面的木纹底条（和地图画面一样）：盖在战斗场景上、垫在战斗选单下
    if (!this.watch && this.hasSquad()) this.drawSquadHud(blockInput, now); // 带了陪打队友：木纹栏上的开关牌（手动开着时再加五块名牌）
    if (this.watch) { // 观战：上方写着观战中，右下角可以离开
      ui.box(400 - 80, 40, 400 + 80, 62, "rgba(0,0,0,0.6)", true);
      ui.texts.push({ x: 400, y: 44, text: `观战中　第 ${this.turns + 1} 回合`, color: FONT.YELLOW, align: "center" });
      if (!blockInput && ui.text(640, 500, "【 离开观战 】", FONT.AQUA, "watch-leave")) this.host.send("leave", -1);
    }
    // 战场属性（BV）：画在左上角
    if (this.fieldAttr > 0 && this.fieldAttr < ELEM.length) { ui.text(16, 16, `战场属性：${ELEM[this.fieldAttr]}`, FONT.YELLOW); ui.image(FX.ATR_ICON + this.fieldAttr, 688, 476); } // disp_attrib：右下角 CG_ATR_ICON_*_BATTLE
    // SurprisalDisp：第一回合播完之前显示。窗口放在 y = 160（以前在 252，盖住画在 y = 300 的倒计时）
    if (this.surprise && this.turns === 0) {
      ui.window(304, 160, 3, 2);
      ui.text(304 + 38, 160 + 40, this.surprise === 2 ? " 遭敌偷袭 " : "出其不意的攻击", FONT.WHITE);
    }
    if (!blockInput) this.hoverLine();
    if (!blockInput && this.menuAt > 0 && !this.end) this.menu(now);
    if (!blockInput && this.petMenuAt > 0 && !this.petSent && !this.end) this.petMenu(now);
    this.flushNames();
    if (idle && this.end && !this.finished) {
      // 最后一下演完先停一会儿让人看清结果，再淡出黑幕回地图（原版 PRODUCE 收场），不再演完 0.45 秒就切走
      if (!this.endIdleAt) this.endIdleAt = now;
      // 静止与淡出时长随战速缩短（endIdleMs / exitFadeMs）；战速 1 时仍是 700 + 350 ms，与原版相同
      const fadeMs = exitFadeMs(battleSpeed());
      if (now - this.endIdleAt > endIdleMs(battleSpeed())) {
        if (!this.exitAt) this.exitAt = now;
        if (now - this.exitAt > fadeMs) {
          this.finished = true;
          this.host.finish(this.end);
        }
      }
    }
    const fade = 1 - Math.min(1, (now - this.startAt) / 400);
    if (fade > 0) ui.box(0, 0, 800, 600, `rgba(0,0,0,${fade.toFixed(2)})`, true);
    if (this.exitAt) {
      const out = Math.min(1, (now - this.exitAt) / exitFadeMs(battleSpeed()));
      ui.box(0, 0, 800, 600, `rgba(0,0,0,${out.toFixed(2)})`, true);
    }
  }

  /** 快速战斗已收到 BattleEnd 但还在等最短停留时，下一场提前到来：立刻同步跑完 finish 钩子（不丢战后补血/丢肉） */
  flushQuickEnd(): boolean {
    if (!this.quick || this.finished) return false;
    this.finished = true;
    this.host.finish(this.end);
    return true;
  }

  /** 快速战斗的一帧：支持 ASSA 首次/攻击/最少时间 3 项细分延迟（遇敌延迟由地图层控制），兼顾效率与战况可读性 */
  quickFrame(now: number) {
    const base = Math.max(120, Math.min(2000, this.host.quickDelayMs?.() ?? 450));
    const d = this.host.quickDelays?.() ?? { first: base, attack: base, minTime: Math.max(500, base), encount: 600 };
    const firstMs = Math.max(100, Math.min(9900, d.first));
    const atkMs = Math.max(100, Math.min(9900, d.attack));
    const minMs = Math.max(200, Math.min(9900, d.minTime));
    if (this.startAt === 0) this.startAt = now;
    if (this.queue.length > 0) {
      const mute = sfx;
      setSfx(() => {});
      let t = Math.max(this.clock, now), n = 0;
      try {
        while (this.queue.length > 0 && n++ < 200000) { if (this.queue[0](t)) this.queue.shift(); else t += 50; }
      } finally { setSfx(mute); }
      this.queue.length = 0;
      this.clock = t;
      this.fx = [];
      this.quickNextAt = Math.max(this.quickNextAt, now + atkMs);
    }
    if (this.end) {
      if (!this.quickEndAt) this.quickEndAt = Math.max(this.startAt + minMs, now + Math.max(150, Math.round(atkMs * 0.75)));
      if (now >= this.quickEndAt && !this.finished) {
        this.finished = true;
        this.host.finish(this.end);
      }
      return;
    }
    if (this.menuAt === 0 && !(this.surprise === 2 && this.turns === 0)) {
      this.openMenu(now);
      if (this.quickNextAt === 0) this.quickNextAt = now + (this.turns === 0 ? firstMs : atkMs);
    }
    if (this.menuAt > 0 && !this.sent && now >= this.quickNextAt) {
      this.autoCommand();
      this.quickNextAt = now + atkMs;
    }
    // "快速战斗中"的提示只在打得久的时候显示
    if (this.quickAt === 0) this.quickAt = now;
    if (now - this.quickAt < 1200) return;
    const label = `快速战斗中…　第 ${this.turns + 1} 回合`, ui = this.host.ui;
    ui.box(400 - 90, 40, 400 + 90, 62, "rgba(0,0,0,0.6)", true);
    ui.texts.push({ x: 400, y: 44, text: label, color: FONT.YELLOW, align: "center" });
  }
  private quickAt = 0; // 快速战斗开始画的时刻
  private capState = newCaptureState(); // 猛毒抓宠这一场放了几次毒（aismart.ts）
  private aiSaid = new Set<string>(); // 智能战斗这一场说过的话（每回合都缺补血时不要一直刷）

  private openMenu(now: number) {
    if (this.watch) return;
    const me = this.fighters.get(this.me);
    if (!me || me.gone) return;
    this.menuAt = now; this.deadline = now + this.turnMs;
    if (!this.quick) sfx(202, 400); // BattleMenuProc：面板出现（快速战斗没有面板，不放）
    // 手动指挥陪打队友：回合开始时开关是手动、自动战斗没开，这一回合就由玩家依次下指令（本体 → 他的宠物 → 队友甲 → 甲的宠物 …），
    // 本体倒下了就跳过他；自动战斗开着时全部照 AI。没带队友时这里什么也不变
    this.slotDone.clear(); this.slotLabel.clear(); this.ownerHumanSent = false; this.itemClaims.clear();
    this.turnManual = this.hasSquad() && this.squadManual && !this.squadYielding();
    if (this.hasSquad() && this.squadManual && this.squadYielding()) this.sendYield();
    this.ctrlSlot = this.me;
    if (this.manualOn()) {
      const first = this.nextPendingSlot();
      this.petMenuAt = 0;
      if (first < 0) { this.sent = true; this.petSent = true; return; }
      this.selectCtrlSlot(first, now);
      return;
    }
    this.petMenuAt = 0; this.petSent = this.myPet() === null;
    if (me.dead) {
      // 自己倒下（用户定，2026-11-30，取代「倒下后还能指挥宠物」）：人物与宠物都没有指令选单，也不发任何指令（包括自动战斗）。
      // 没组队时服务端这一回合演完就按战败结束；组队时留在场上看队友打，宠物由服务端替它每回合随机行动。
      this.sent = true; this.petSent = true;
      return;
    }
    this.sent = false;
    this.offButtons();
    this.capturing = this.lastButton === "capture" && this.petCount() < 5;
    this.selecting = this.lastButton === "attack" || this.capturing;
    // 上回合用了咒术：直接打开咒术窗口（battleButtonBak2 = 1），沉默中不开
    this.magicMenu = this.lastButton === "magic" && me.status !== ST_NOCAST;
  }

  /** 出场中还站着的自己的宠物（p_party[BattleMyNo + 5]）与它在宠物栏的资料 */
  /**
   * 这一场里自己的出战宠是不是倒下了（收场时还倒着，没被收回）。服务端战后会把倒下的宠物的血写回 1，
   * 光看宠物栏的血认不出它倒下过，外挂的「战宠阵亡换宠 / 停遇敌」要靠这个（assa.ts petFell）。
   */
  myPetDown(): boolean {
    const a = this.fighters.get(this.me + 5);
    return !!a && !a.gone && (a.dead || a.hp <= 0);
  }

  private myPet(slot = this.activeSlot()): { a: Fighter; info: PetInfo } | null {
    const a = this.fighters.get(slot + 5);
    const u = slot !== this.me ? this.squadUnits.get(slot) : undefined;
    const p: { battle: number; pets: PetInfo[] } | null = slot === this.me ? this.host.pets() : u ? { battle: u.battlePet, pets: u.pets } : null;
    const info = p?.pets.find((x) => x.slot === p.battle);
    if (!a || a.dead || a.gone || !info) return null;
    return { a, info };
  }

  private petCount(): number { return this.host.pets()?.pets.length ?? 0; }

  private drawBackground() {
    const ui = this.host.ui, t = this.tiles;
    if (!t || t.length < 400) return;
    // 20×20 的图样斜向铺开；800×600 下 20×20 盖不满四角（原版 800 模式改用 33×33 的 .sabex），这里按 20 取模铺 30×30
    const R = 30, c = (R - 1) / 2;
    for (let i = 0; i < R; i++) for (let j = 0; j < R; j++) {
      const n = t[((i + 25) % 20) * 20 + ((j + 25) % 20)];
      if (!n) continue;
      ui.image(n, 400 + (i - c) * 32 + (j - c) * 32, 300 + (i - c) * 24 - (j - c) * 24);
    }
  }

  private drawFighters(now: number) {
    const ui = this.host.ui, assets = this.host.assets;
    const list = [...this.fighters.values()].filter((a) => !a.gone && !a.hidden).sort((p, q) => p.y - q.y);
    for (const a of list) {
      const fr = a.frame(assets, now);
      a.rect = null;
      if (!fr) {
        // 这套资源没有它的动画（如奇宝 104152、霍尔克 104153 是后来补丁包的图，原客户端 spradrn 最大只到 103277）：
        // 画一个虚框占位，点选目标时照样能点到（以前没有范围就选不到它）
        if (!a.dead) {
          a.rect = [a.x - 30, a.y - 84, 60, 88];
          ui.box(a.x - 30, a.y - 84, a.x + 30, a.y + 4, "rgba(255,255,255,0.35)", false);
          ui.texts.push({ x: Math.round(a.x), y: Math.round(a.y - 48), text: "？", color: FONT.GRAY, align: "center" });
        }
        continue;
      }
      const e = assets.image(fr[0]);
      const shake = now < a.shakeUntil ? (Math.floor(now / FRAME) % 2 ? 4 : -4) : 0; // case 11：以 4 像素幅度来回抖
      ui.image(fr[0], a.x + fr[1] + shake, a.y + fr[2], undefined, true);
      if (e) a.rect = [a.x + fr[1] + e.ox, a.y + fr[2] + e.oy, e.w, e.h];
      // 倒地后的星星（set_piyo_loop）：3 颗 SPR_star 绕着头顶转，椭圆 ±24 × ±10，一圈 60 帧，相位各差 1/3
      if (a.stars && e) {
        const cx = a.x, cy = a.y + fr[2] + e.oy, t = Math.floor(now / FRAME);
        for (let i = 0; i < 3; i++) { const th = ((t + i * 20) % 60) / 60 * Math.PI * 2; this.animAt(FX.STAR, cx + Math.cos(th) * 24, cy + Math.sin(th) * 10, now); }
      }
      if (a.reversed && !a.dead) this.animAt(FX.REVERSE, a.x, a.y - 64, now); // BR：属性反转中（SPR_zokusei 循环）
    }
    const mySide = this.me >= 10 ? 1 : 0;
    for (const a of list) {
      // 战斗中不显示头顶名字与等级（悬停单位只看底部状态栏）
      // 异常状态动画（katino）
      if (a.status > 0 && !a.dead) this.animAt(STATUS_SPR[a.status], a.x, a.y - 64, now);
      // 己方头顶的血条（HpMeterDisp）：按己方阵营判断，PvP 1 号边（me >= 10）也正确画在己方身上
      if ((a.f.slot >= 10 ? 1 : 0) !== mySide || a.dead || a.hp <= 0) continue;
      const mx = Math.round(a.x), my = Math.round(a.y - 80);
      ui.image(a.f.slot === this.me ? CG.BAR_PLAYER : CG.BAR_PET, mx, my);
      const w = Math.round(a.hp / Math.max(1, a.f.maxHp) * 40);
      ui.box(mx - 21, my - 3, mx - 21 + w, my - 1, SYS.GREEN, true);
      if (a.f.slot === this.me) {
        const m = Math.round(a.mp / Math.max(1, a.f.maxMp) * 40);
        ui.box(mx - 21, my + 1, mx - 21 + m, my + 3, SYS.YELLOW, true);
      }
      // 骑着宠物时下方再画骑宠的血条（HpMeterDisp：onRide > 0 时 meterX + 20、meterY + 25）
      if (a.f.rideMaxHp > 0 && a.rideHp > 0) {
        const rx = mx + 20, ry = my + 25;
        ui.image(CG.BAR_PET, rx, ry);
        ui.box(rx - 21, ry - 1, rx - 21 + Math.round(a.rideHp / a.f.rideMaxHp * 40), ry + 1, SYS.GREEN, true);
      }
    }
  }

  /** 头顶名字（drawFighters 收的）：原版名字在窗口下面，被换宠 / 咒术 / 道具 / 选目标窗口或 ESC 系统菜单挡住的不画 */
  private pendingNames: { x: number; y: number; text: string; color: string; align: CanvasTextAlign }[] = [];
  /** main.ts 每帧在 frame 之前给的额外遮挡区：战斗中按 Esc 开的系统菜单（上一帧画的范围，菜单在 frame 之后才画） */
  extraCover: Rect[] = [];
  private flushNames() {
    const ui = this.host.ui, cover = [...this.rects, ...ui.windowRects, ...this.extraCover];
    for (const n of this.pendingNames) {
      const w = measure(n.text);
      if (!coveredBy(cover, n.x - w / 2, n.y - 2, w, 18)) ui.texts.push(n);
    }
    this.pendingNames = [];
  }

  /**
   * 战斗中滑鼠停在单位上时的状态行（mouse.cpp）：自己「名字 Lv 耐 x／y 气 z」（骑乘时接着骑宠的名字、Lv、耐），
   * 同一边的（队友、宠物）「名字 Lv 耐 x／y」，对方只有「名字 Lv」。滑鼠在按钮 / 窗口上时不管（那里有自己的说明）
   */
  private hoverLine() {
    const ui = this.host.ui, mx = ui.mouse.x, my = ui.mouse.y;
    if (mx < 0) return;
    const hotTarget = (a: Fighter) => ui.hovered(`t-${a.f.slot}`) || ui.hovered(`mt-${a.f.slot}`) || ui.hovered(`pt-${a.f.slot}`);
    const list = [...this.fighters.values()].filter((a) => !a.gone && !a.hidden && a.rect).sort((p, q) => q.y - p.y); // 前面（画在上层）的先
    const a = list.find((x) => hotTarget(x)) ?? (ui.overUi() ? undefined : list.find((x) => {
      const [x0, y0, w, h] = x.rect!;
      return mx >= x0 && mx < x0 + w && my >= y0 && my < y0 + h;
    }));
    if (!a) return;
    const mine = (a.f.slot < 10) === (this.me < 10);
    const hp = a.dead ? 0 : a.hp;
    let s = `${a.f.name}  Lv：${a.f.level}`;
    if (a.f.slot === this.me) {
      s += `  耐：${hp}／${a.f.maxHp}  气：${a.mp}`;
      if (a.f.rideMaxHp > 0 && a.rideHp > 0) s += `   ${a.f.rideName}  Lv：${a.f.rideLevel}  耐：${a.rideHp}／${a.f.rideMaxHp}`; // 落马后不再算骑乘
    } else if (mine) {
      s += `  耐：${hp}／${a.f.maxHp}`;
      if (this.squadManual && this.squadUnits.has(a.f.slot)) s += `  气：${this.squadUnits.get(a.f.slot)!.mp}`; // 手动指挥时看得到队友的气
    }
    ui.bottomLine = s;
  }

  /** 画一个循环播放的动画（状态标记、飞行物） */
  private animAt(id: number, x: number, y: number, now: number, dir = 0, type = ANIM.STAND) {
    const def = this.host.assets.anim(id);
    const act = def && findAction(def, dir, type);
    if (!act || act.frames.length === 0) return;
    const ms = Math.max(1, act.ticks) * FRAME;
    const [img, fx, fy] = act.frames[((Math.floor(now / ms) % act.frames.length) + act.frames.length) % act.frames.length]; // now 可能略小于 0（特效在这一帧稍后才建立）
    if (img >= 0) this.host.ui.image(img, x + fx, y + fy, undefined, true);
  }

  private drawFx(now: number) {
    this.fx = this.fx.filter((f) => now - f.at < f.ms);
    for (const f of this.fx) f.draw(Math.min(1, (now - f.at) / f.ms), now - f.at);
  }

  private menu(now: number) {
    const ui = this.host.ui;
    this.checkAutoYield();
    if (this.sent) return;
    // 面板从右边滑入：每帧移动量 24、23 … 0，共 300 像素（buttonX 820+160 → 680）
    const f = Math.min(25, Math.floor((now - this.menuAt) / FRAME));
    const moved = 25 * f - f * (f + 1) / 2;
    const bx = 680 + (300 - moved), by = 65;
    if (!this.sent) {
      const rest = Math.max(0, this.deadline - now);
      this.countdown(rest);
      if (rest <= 0) { if (this.manualOn()) this.timeoutManual(); else this.submit("none", -1); return; }
      if (this.host.auto() && this.turnMs - rest >= 250) { this.autoCommand(); return; }
    }
    ui.image(CG.BTN_BASE, bx, by); // 底板在下（DISP_PRIO_MENU），按钮在上（DISP_PRIO_IME3）
    const btn = (num: number, id: string, on: boolean) => {
      ui.image(num + (on ? 1 : 0), bx, by, id);
      return ui.clicked(id);
    };
    if (btn(CG.BTN_ATTACK, "b-attack", this.selecting && !this.capturing && !this.magicItem)) {
      const on = !(this.selecting && !this.capturing && !this.magicItem);
      this.offButtons(); this.selecting = on;
    }
    const todo = (name: string) => { this.host.chat(`${name}尚未开放。`, FONT.RED); };
    // BattleButtonJujutsu：沉默中按不下去（NoCastFlag）
    const mate = this.isMate(); // 替队友下指令：不能逃跑、捕捉、求救（队友跟着本体一起逃）
    const nocast = this.fighters.get(this.activeSlot())?.status === ST_NOCAST;
    if (nocast) this.magicMenu = false;
    if (btn(CG.BTN_JUJUTU, "b-jujutu", this.magicMenu || this.magicItem !== null) && !nocast) {
      const open = !(this.magicMenu || this.magicItem);
      this.offButtons(); this.magicMenu = open;
    }
    const full = mate || this.petCount() >= 5; // BattleButtonCapture：宠物栏满了不能捕捉，按钮上打叉
    if (btn(CG.BTN_CAPTURE, "b-capture", this.capturing) && !full) {
      const on = !this.capturing;
      this.offButtons(); this.capturing = on; this.selecting = on;
    }
    if (full) ui.image(CG.BTN_CROSS, bx + 28, by - 18);
    // BattleButtonHelp：切换求救（lssproto_HL_send），服务端回 HL 盖过去；不能求救的地方按钮打叉（NoHelpFlag）
    const [floor] = this.host.place();
    const noHelp = mate || this.pvp || floor >= 8200 && floor <= 8213 || floor >= 30017 && floor <= 30021; // PvP 不能求救（NoHelpFlag）
    if (btn(CG.BTN_HELP, "b-help", this.helpFlag) && !noHelp) { this.helpFlag = !this.helpFlag; this.host.sendHelp(this.helpFlag); }
    if (noHelp) ui.image(CG.BTN_CROSS, bx + 82, by - 18);
    if (btn(CG.BTN_GUARD, "b-guard", false)) { this.lastButton = "guard"; this.submit("guard", -1); }
    if (btn(CG.BTN_ITEM, "b-item", this.itemMenu)) { const on = !this.itemMenu; this.offButtons(); this.itemMenu = on; }
    if (btn(CG.BTN_PET, "b-pet", this.petChange)) { const on = !this.petChange; this.offButtons(); this.petChange = on; }
    if (btn(CG.BTN_ESCAPE, "b-escape", false) && !mate) { this.lastButton = "escape"; this.submit("escape", -1); }
    const tips: Record<string, string> = { "b-attack": "攻击。", "b-guard": "防御。", "b-escape": mate ? "队友跟着一起逃。" : "逃脱。", "b-help": "求救。", "b-item": mate ? "使用你的道具。" : "使用道具。",
      "b-capture": mate ? "队友不能捕获。" : full ? "不能再捕获更多的宠物了。" : "捕获。", "b-jujutu": nocast ? "沉默中无法吟唱咒术。" : "吟唱咒术。", "b-pet": "更换宠物。" };
    for (const id in tips) if (ui.hovered(id)) ui.bottomLine = tips[id];
    if (this.magicItem) this.magicTarget(this.magicItem);
    else if (this.itemPick) this.itemTarget(this.itemPick);
    else if (this.selecting) this.selectTarget();
    if (this.itemMenu) this.itemList();
    if (this.magicMenu) this.magicWindow();
    if (this.petChange) this.petChangeWindow();
  }

  /**
   * 换宠物的窗口：列出待命 / 出战的宠物（pc.selectPetNo），名字水蓝（倒下的红、出战中的黄）居中画在 (x + 17, y + 10)，
   * 属性图在 (x + 214, 行 + 8)；下一行等级 "%3d"、HP "%4d" / 最大 HP "%4d"，再下一行忠诚度 "%3d"，每只占 87。
   * 点了还站着、不是出战中的宠物就送 "S|格位"；有出战的宠物时左下"收回"送 "S|-1"、右下关闭，否则关闭在中间。
   */
  private petChangeWindow() {
    const ui = this.host.ui, wx = PETCHG.X, wy = PETCHG.Y, mx = wx + Math.floor(PETCHG.W / 2), my = wy + Math.floor(PETCHG.H / 2);
    if (ui.mouse.rightClicked) { this.petChange = false; return; }
    ui.hitBox(wx, wy, wx + PETCHG.W, wy + 380, "bpet-wnd", false);
    this.rects.push([wx, wy, wx + PETCHG.W, wy + 380]);
    ui.image(PETCHG.WND, mx, my);
    const as = this.activeSlot(), p = this.activePets(), part = this.participatedFor(as); // 手动指挥时是队友的宠物栏
    const cur = p?.battle ?? -1;
    if (cur >= 0) part.add(cur);
    // 换回来的宠物（state 可能已变为 rest）在本场内仍允许重新派出（服务端按格位叫出，骑乘宠除外）
    // 手动指挥队友时：队友带的备用宠在资料里是 rest（队友没有「待命」这回事），除了骑着的那只都列出来，不然换不了备用宠（实机测试 2026-12-02 抓到）
    const mate = as !== this.me;
    const list = (p?.pets ?? []).filter((x) => x.state === "standby" || x.state === "battle" || (part.has(x.slot) && x.state !== "ride") || (mate && x.state !== "ride"));
    const x = wx + 17;
    let y = wy + 10;
    for (const pet of list) {
      const a = pet.slot === cur ? this.fighters.get(as + 5) : undefined;
      const hp = a && !a.gone ? a.hp : pet.hp;
      const color = pet.slot === cur ? FONT.YELLOW : hp <= 0 ? FONT.RED : FONT.AQUA;
      const name = pet.freeName || pet.name, id = `bpet-${pet.slot}`;
      ui.hitBox(wx + 16, y - 3, wx + PETCHG.W - 18, y + 19, id);
      ui.text(x + Math.max(0, (16 * 7 - measure(name)) / 2), y, name, color);
      const clicked = ui.clicked(id);
      const icons: number[] = [];
      ATR_ICONS.forEach(([big, sml], i) => { const v = pet.attrs[i] ?? 0; if (v > 0) icons.push(v > 50 ? big : sml); });
      icons.slice(0, 2).forEach((g, i) => ui.image(g, wx + 214 + i * 16, y + 8));
      y += 26;
      ui.text(x + 27, y, String(pet.level).padStart(3, " "), color);
      ui.text(x + 110, y, String(hp).padStart(4, " "), color);
      ui.text(x + 160, y, String(pet.maxHp).padStart(4, " "), color);
      y += 25;
      ui.text(x + 60, y, String(pet.loyalty).padStart(3, " "), color);
      y += 36;
      if (clicked && hp > 0 && pet.slot !== cur) { this.submitPet(pet.slot); return; }
    }
    if (list.length === 0) ui.text(x + 11, y, "没有参战的宠物", FONT.WHITE);
    if (list.length > 0 && cur >= 0) {
      if (ui.image(PETCHG.RETURN_BTN, wx + 70, wy + 367, "bpet-return") && ui.clicked("bpet-return")) { this.submitPet(-1); return; }
      if (ui.image(CG.CLOSE_BTN, wx + 187, wy + 367, "bpet-close") && ui.clicked("bpet-close")) this.petChange = false;
    } else if (ui.image(CG.CLOSE_BTN, mx, wy + 367, "bpet-close") && ui.clicked("bpet-close")) this.petChange = false;
  }

  private submitPet(slot: number) {
    if (this.sent) return;
    const cur = this.activePets()?.battle ?? -1, part = this.participatedFor(this.activeSlot());
    if (cur >= 0) part.add(cur);
    if (slot >= 0) part.add(slot);
    this.sent = true; this.offButtons(); this.lastButton = "pet";
    if (!this.quick) sfx(203, 400);
    this.sendCmd("pet", -1, slot);
    this.afterPlayer("pet");
  }

  /**
   * 送出人物的指令：本体走 BattleCommand（和以前一样），手动指挥时替队友下的走 BattleSquadCmd（带队友的位置）。
   * 道具指令里的格位永远是本体道具栏的格位（用的是本体的道具，服务端扣本体的）。
   */
  /** 本体选了 item 这一格：件数不够本体加队友各一份时，本体优先，占用它的队友（站位靠后的先让）回到待选（服务端同一规则，提示由服务端说） */
  private voidItemClaims(item: number) {
    const it = this.host.inventory().items.find((x) => x.slot === item);
    if (!it) return;
    const mates = [...this.itemClaims.entries()].filter(([s, v]) => s !== this.me && v === item).map(([s]) => s).sort((a, b) => a - b);
    while (mates.length > Math.max(0, it.pile - 1)) {
      const s = mates.pop()!;
      this.itemClaims.delete(s); this.slotDone.delete(s); this.slotLabel.delete(s);
    }
  }

  private sendCmd(kind: string, target: number, item?: number) {
    const s = this.activeSlot();
    if (s !== this.me && this.host.sendSquadCmd) this.host.sendSquadCmd(s, kind, target, item ?? -1, this.turns);
    else if (item === undefined) this.host.send(kind, target);
    else this.host.send(kind, target, item);
    if (s === this.me) this.ownerHumanSent = true;
    if (kind === "item" && item !== undefined) { this.itemClaims.set(s, item); if (s === this.me) this.voidItemClaims(item); } else this.itemClaims.delete(s);
    if (this.manualOn()) this.slotLabel.set(s, ({ attack: "攻", guard: "防", magic: "咒", item: "物", pet: "宠", none: "待" } as Record<string, string>)[kind] ?? "妥");
  }

  /** BattleButtonOff：按另一个按钮时先把其他按钮的状态（选目标、道具选单、咒术窗口）关掉 */
  private offButtons() {
    this.selecting = false; this.capturing = false; this.itemMenu = false; this.magicMenu = false; this.magicItem = null; this.magicRing = null; this.petChange = false;
    this.itemPick = null;
  }

  /** 装备着的道具带的咒术（magic[0..4]，来自 InvItem.magic） */
  private magics(): InvItem[] {
    return this.activeEquip().filter((i) => i.slot < 5 && (i.magic || i.magicOptions?.length)).sort((p, q) => p.slot - q.slot);
  }

  /**
   * 咒术窗口：名字在 (x + 30, y + 35 + 28n)（MP 不够红字、地图专用灰字）；鼠标停在名字上时 "%2d/%2d"（要的 MP / 现在的 MP）画在 (x + 155, y + 183)，
   * 说明从 (x + 74, y + 208) 起每 22 字节一行，道具图画在 (x + 37, y + 220)；关闭钮在 (mx, y + 272)。点了能用的咒术就进入选目标；右键关闭。
   */
  private magicWindow() {
    const ui = this.host.ui, x = JUJUTU.X, y = JUJUTU.Y, mx = x + Math.floor(JUJUTU.W / 2), my = y + Math.floor(JUJUTU.H / 2);
    if (ui.mouse.rightClicked) { if (this.magicRing) this.magicRing = null; else this.magicMenu = false; return; }
    ui.hitBox(x, y, x + JUJUTU.W, y + JUJUTU.H, "bmagic-wnd", false);
    this.rects.push([x, y, x + JUJUTU.W, y + JUJUTU.H]);
    ui.image(JUJUTU.WND, mx, my + 4);
    const mp = this.activeMp();
    const list = this.magics();
    if (this.magicRing) {
      const ring = this.magicRing;
      ui.text(x + 30, y + 16, ring.name, FONT.YELLOW);
      ui.text(x + 30, y + 35, "選擇要施放的魔法：", FONT.WHITE);
      (ring.magicOptions || []).slice(0, 7).forEach((spell, i) => {
        const id = `bmagic-spell-${ring.slot}-${spell.id}`, rowY = y + 48 + i * 22;
        const color = spell.field === MAGIC_FIELD_MAP ? FONT.GRAY : spell.mp > mp ? FONT.RED : FONT.WHITE;
        ui.hitBox(x + 22, rowY - 4, x + JUJUTU.W - 22, rowY + 18, id);
        ui.text(x + 30, rowY, spell.name, color);
        if (ui.hovered(id)) {
          ui.text(x + 155, y + 183, `${String(spell.mp).padStart(2, " ")}/${String(mp).padStart(2, " ")}`, FONT.WHITE);
          splitBytes(spell.memo, 22).forEach((l, k) => ui.text(x + 74, y + 208 + k * 24, l, FONT.WHITE));
          ui.image(ring.image, x + 37, y + 220);
        }
        if (ui.clicked(id) && spell.field !== MAGIC_FIELD_MAP && spell.mp <= mp) {
          const selected = { ...ring, magic: spell.name, magicMemo: spell.memo, magicMp: spell.mp, magicField: spell.field, magicTarget: spell.target, magicDead: spell.dead, magicFunc: spell.func, magicOption: spell.option, selectedMagicId: spell.id };
          this.magicRing = null; this.magicMenu = false; this.magicItem = selected;
          if (selected.magicTarget === M_MYSELF) this.submitMagic(selected, this.activeSlot());
        }
      });
      if (ui.image(CG.CLOSE_BTN, mx, y + 272, "bmagic-close") && ui.clicked("bmagic-close")) this.magicRing = null;
      return;
    }
    if (list.length === 0) ui.text(x + 30, y + 35, "沒有咒術", FONT.WHITE);
    list.slice(0, 7).forEach((m, i) => {
      const id = `bmagic-${m.slot}`, rowY = y + 35 + i * 28;
      ui.hitBox(x + 22, rowY - 4, x + JUJUTU.W - 22, rowY + 18, id);
      ui.text(x + 30, rowY, m.name, FONT.WHITE);
      if (ui.hovered(id)) {
        ui.text(x + 155, y + 183, `${String(m.magicMp).padStart(2, " ")}/${String(mp).padStart(2, " ")}`, FONT.WHITE);
        splitBytes(m.magicMemo, 22).forEach((l, k) => ui.text(x + 74, y + 208 + k * 24, l, FONT.WHITE));
        ui.image(m.image, x + 37, y + 220);
      }
      if (ui.clicked(id)) {
        if (m.magicOptions?.length) this.magicRing = m;
        else if (m.magic && m.magicField !== MAGIC_FIELD_MAP && m.magicMp <= mp) {
          this.magicMenu = false; this.magicItem = m;
          if (m.magicTarget === M_MYSELF) this.submitMagic(m, this.activeSlot());
        }
      }
    });
    if (ui.image(CG.CLOSE_BTN, mx, y + 272, "bmagic-close") && ui.clicked("bmagic-close")) this.magicMenu = false;
  }

  /**
   * 咒术的选目标（BattleTargetSelect 的 BATTLE_JUJUTU）：按咒术的目标种类决定哪些人能点、送出的目标编号：
   * 单人送位置；我方全体 20、敌方全体 21、全体 22；"点哪边就是哪边"按点的那边送 20 / 21；一排按点的人在哪排送 26 / 25 / 23 / 24；
   * 不能对倒下的人用的咒术（deadTargetFlag 为假）倒下的人不能点。鼠标停着时同一组的人一起框起来。右键回到咒术窗口。
   */
  private magicTarget(m: InvItem & { selectedMagicId?: number }) {
    this.chooseTarget(m.magicTarget, m.magicDead, (to) => this.submitMagic(m, to), () => { this.magicItem = null; this.magicMenu = true; });
  }

  /**
   * 战斗中道具的选目标（BattleTargetSelect 的 BATTLE_ITEM）：目标种类同咒术的 0..4（自己 / 其他人 / 我方全体 / 对方全体 / 全体），
   * 目标栏 100 以上可以点倒下的人。右键回到道具选单。
   */
  private itemTarget(it: InvItem) {
    this.chooseTarget(it.target % 100, it.target >= 100, (to) => this.submitItem(it.slot, to), () => { this.itemPick = null; this.itemMenu = true; });
  }

  /** 按目标种类决定能点的人与送出的目标编号（咒术与道具共用），onBack 是右键 */
  private chooseTarget(type: number, dead: boolean, onPick: (to: number) => void, onBack: () => void) {
    const ui = this.host.ui, me = this.activeSlot(), mine = me < 10;
    const m = { magicTarget: type, magicDead: dead };
    if (ui.mouse.rightClicked) { onBack(); return; }
    let wy = 416;
    if (ui.mouse.y > 400) wy = 4;
    ui.window(290, wy, 3, 2);
    ui.text(290 + 38, wy + 28, "请选择", FONT.YELLOW);
    ui.text(290 + 38, wy + 52, "您的目标", FONT.YELLOW);
    const side = (s: number) => s < 10;
    const row = (s: number) => Math.floor(s / 5);
    const ok = (s: number): boolean => {
      switch (m.magicTarget) {
        case M_MYSELF: return s === me;
        case M_ALLMYSIDE: return side(s) === mine;
        case M_ALLOTHERSIDE: case M_SINGLE: case M_ALL_ROWS: return side(s) !== mine;
      }
      return true;
    };
    const send = (s: number): number => {
      switch (m.magicTarget) {
        case M_ALLMYSIDE: return mine ? 20 : 21;
        case M_ALLOTHERSIDE: return mine ? 21 : 20;
        case M_ALL: return 22;
        case M_WHOLEOTHERSIDE: return s < 10 ? 20 : 21;
        case M_ALL_ROWS: return mine ? 21 : 20;
        case M_ONE_ROW: return [26, 25, 23, 24][row(s)];
      }
      return s;
    };
    // 同一组：单人只有自己；整边 / 全体 / 一排按目标编号相同；按 y 从后往前注册热区，前排优先命中
    let hot = -1;
    const cand = [...this.fighters.values()].filter((a) => ok(a.f.slot) && !a.gone && !a.hidden && a.rect && (m.magicDead || !a.dead)).sort((a, b) => a.y - b.y);
    for (const a of cand) {
      const [x, y, w, h] = a.rect!;
      if (ui.hitBox(x, y, x + w, y + h, `mt-${a.f.slot}`)) hot = a.f.slot;
      if (ui.clicked(`mt-${a.f.slot}`)) { onPick(send(a.f.slot)); return; }
    }
    if (hot < 0) return;
    const group = send(hot) >= 20 ? cand.filter((a) => send(a.f.slot) === send(hot)) : cand.filter((a) => a.f.slot === hot);
    for (const a of group) {
      const [x, y, w, h] = a.rect!;
      if (a.f.slot !== hot) ui.box(x, y, x + w, y + h, boxColor(), false);
    }
  }

  private submitMagic(m: InvItem & { selectedMagicId?: number }, target: number) {
    if (this.sent) return;
    this.sent = true; this.offButtons(); this.lastButton = "magic";
    this.sendCmd("magic", target, m.selectedMagicId === undefined ? m.slot : 1000000 + m.slot * 10000 + m.selectedMagicId);
    this.afterPlayer("magic");
  }

  /** 战斗中的道具选单：列出能在战斗中用的道具（背包 15 格全部列得下），点一下使用或进入选目标；右键关闭 */
  private itemList() {
    const ui = this.host.ui;
    if (ui.mouse.rightClicked) { this.itemMenu = false; return; }
    const taken = (slot: number) => { let n = 0; for (const [s, v] of this.itemClaims) if (v === slot && s !== this.activeSlot()) n++; return n; };
    const mate = this.isMate(); // 本体选的永远优先，不扣；替队友选时扣掉别人已经占用的
    const left = (it: InvItem) => mate ? it.pile - taken(it.slot) : it.pile;
    const list = battleItems(this.host.inventory()).filter((it) => left(it) > 0);
    // 15 件时 8 格高（120 + 384 = 504），不会出画面
    const w = 4, h = Math.max(2, Math.ceil((list.length * 22 + 50) / 48)), x = 520, y = 120;
    ui.window(x, y, w, h, "bitem-wnd");
    ui.text(x + 20, y + 16, "使用道具：", FONT.YELLOW);
    if (list.length === 0) ui.text(x + 20, y + 44, "没有可以使用的道具。", FONT.WHITE);
    list.slice(0, 15).forEach((it, i) => {
      const label = left(it) > 1 ? `${it.name} ×${left(it)}` : it.name;
      const rowY = y + 44 + i * 22, id = `bitem-${it.slot}`;
      ui.hitBox(x + 14, rowY - 3, x + w * 64 - 14, rowY + 17, id);
      ui.text(x + 20, rowY, label, FONT.WHITE);
      if (ui.clicked(id)) {
        this.itemMenu = false; this.lastButton = "item";
        if (it.target % 100 === 0) this.submitItem(it.slot, this.activeSlot()); // 只能对自己：直接送出（手动指挥时是队友自己）
        else this.itemPick = it;
      }
      if (ui.hovered(id)) ui.bottomLine = it.memo.trim();
    });
  }

  private submitItem(slot: number, target: number) {
    if (this.sent) return;
    this.sent = true; this.offButtons();
    this.sendCmd("item", target, slot);
    this.afterPlayer("item");
  }

  /** 自动战斗（aismart.ts smartChoose）：按"战斗设定"决定人和宠物这回合的指令；决定的事显示在右下角（原版 AI_Choosen 的位置） */
  private autoCommand() {
    const pet = this.myPet();
    const [floor, gx, gy] = this.host.place();
    const s = this.host.aiSettings(), capturePlace = (floor !== 500 || (gx >= 250 && gy >= 360)) && !(s.captureOne && this.capturedOk), petFull = this.petCount() >= 5; // 宠物栏满了抓不到（服务端不收）：单独传给 AI（aismart.ts），不算「这里不抓」
    const sf = new Map<number, SmartFighter>();
    for (const [slot, a] of this.fighters) {
      sf.set(slot, { slot, name: a.f.name, hp: a.dead ? 0 : a.hp, maxHp: a.f.maxHp, mp: a.mp, level: a.f.level, status: a.status, gone: a.gone || a.hidden,
        rideHp: a.rideHp, rideMaxHp: a.f.rideMaxHp });
    }
    const cmd = smartChoose(s, {
      me: this.me, first: this.aiFirst, turn: this.turns + 1, fighters: sf, inv: this.host.inventory().items, myAtk: this.host.myAtk(),
      pet: pet ? { name: pet.info.freeName || pet.info.name, atk: pet.info.atk, skills: pet.info.skills } : null,
      capturePlace, petFull, noEscape: this.pvp || this.event, mem: this.host.aiMemory(), capState: this.capState,
    });
    this.aiKey = cmd.key; this.aiPetKey = cmd.petKey;
    this.aiFirst = false;
    for (const t of cmd.chat) if (!this.aiSaid.has(t)) { this.aiSaid.add(t); this.host.chat(t, FONT.WHITE); } // 同一场同一句只说一次
    this.aiLabel = cmd.label;
    this.aiPet = cmd.pet;
    switch (cmd.kind) {
      case "magic": this.submitMagic({ slot: cmd.item } as InvItem, cmd.target); break;
      case "item": this.submitItem(cmd.item, cmd.target); break;
      case "skip": this.sent = true; if (!this.petSent) this.sendPet(...cmd.pet); break;
      default: this.submit(cmd.kind, cmd.target);
    }
  }

  /** BattleTargetSelect：提示窗口 + 点选敌人；右键取消 */
  private selectTarget() {
    const ui = this.host.ui;
    if (ui.mouse.rightClicked) { this.selecting = false; return; }
    // MakeWindowDisp(210, 356, 3, 2) 在 800 模式下平移到 (290, 416)；鼠标靠下时移到上方（_NEW_WIN_POS_）
    let wy = 416;
    if (ui.mouse.y > 400) wy = 4;
    ui.window(290, wy, 3, 2);
    ui.text(290 + 38, wy + 28, "请选择", FONT.YELLOW);
    ui.text(290 + 38, wy + 52, "您的目标", FONT.YELLOW);
    const boomerang = !this.capturing && this.activeEquip().some((i) => i.slot === 2 && i.type === 17); // 装着回力镖（ITEM_BOOMERANG）
    const self = this.activeSlot();
    const mySide = self >= 10 ? 1 : 0;
    const sorted = [...this.fighters.values()].sort((a, b) => a.y - b.y);
    for (const a of sorted) {
      // BattleButtonAttack：除了自己以外、还站着的 20 人都能点（打自己的宠物 / 队友也行，原版可以）；捕捉只能点敌人
      if ((this.capturing ? (a.f.slot >= 10 ? 1 : 0) === mySide : a.f.slot === self) || a.dead || a.gone || a.hidden || !a.rect) continue;
      const [x, y, w, h] = a.rect, id = `t-${a.f.slot}`;
      ui.hitBox(x, y, x + w, y + h, id);
      // 拿着回力镖时整排一起亮（battlemenu.cpp BATTLE_BP_BOOMERANG：ACT_ATR_HIT_BOX_ALLn）
      if (boomerang && ui.hovered(id)) for (const o of this.fighters.values()) if (Math.floor(o.f.slot / 5) === Math.floor(a.f.slot / 5) && o !== a && !o.dead && !o.gone && o.rect) ui.box(o.rect[0] - 2, o.rect[1] - 2, o.rect[0] + o.rect[2] + 2, o.rect[1] + o.rect[3] + 2, boxColor(), false);
      if (ui.clicked(id)) {
        sfx(217, 400); // BattleTargetSelect：选定目标
        const kind = this.capturing ? "capture" : "attack";
        this.lastButton = kind; this.capturing = false;
        this.submit(kind, a.f.slot);
        return;
      }
    }
  }

  private submit(kind: string, target: number) {
    if (this.sent) return;
    this.sent = true; this.offButtons();
    if (!this.quick) sfx(203, 400); // 指令送出（快速战斗不放，否则打完像有个看不见的框被关掉）
    this.sendCmd(kind, target);
    this.afterPlayer(kind);
  }

  // ---------------- 宠物的指令 ----------------

  /**
   * 人下完指令后轮到宠物（BattleMenuProc：battlePetMenuFlag）：人要逃跑时宠物不下指令（"W|FF|FF"）；
   * 否则面板滑入，上回合选过技能就直接选目标，没有就打开技能窗口。
   */
  private afterPlayer(kind: string) {
    const pet = this.myPet();
    if (!pet || this.petSent) { if (this.manualOn()) this.finishCurrentSlot(); return; }
    if (kind === "escape" || kind === "pet") { this.sendPet(-1, -1); return; }
    if (this.host.auto()) { this.sendPet(...this.aiPet); return; }
    this.startPetStage(pet);
  }

  /** 宠物的指令面板滑入：上回合选过技能就直接选目标，没有就打开技能窗口 */
  private startPetStage(pet: { a: Fighter; info: PetInfo }) {
    this.petMenuAt = this.vnow;
    const s = pet.info.skills.find((x) => x.slot === this.petSkill);
    this.petSelecting = !!s && s.field !== FIELD_MAP;
    if (!this.petSelecting) this.petSkill = -1;
    this.petWnd = !this.petSelecting;
  }

  private sendPet(skill: number, target: number) {
    if (this.petSent) return;
    this.petSent = true; this.petWnd = false; this.petSelecting = false;
    const s = this.activeSlot();
    if (s !== this.me && this.host.sendSquadPet) this.host.sendSquadPet(s, skill, target, this.turns);
    else this.host.sendPet(skill, target);
    if (this.manualOn()) this.finishCurrentSlot();
  }

  // 宠物的自动指令由 autoCommand 一起决定（aiPet）
  /** 宠物的指令面板：CG_PET_BTL_BUTTON_BASE 从 (815+160, 48) 滑入；选了技能时显示技能名与"取消"按钮 */
  private petMenu(now: number) {
    const ui = this.host.ui;
    this.checkAutoYield();
    if (this.petSent || this.petMenuAt === 0) return;
    const pet = this.myPet();
    if (!pet) { this.sendPet(-1, -1); return; }
    // 若在等待宠物指令期间玩家开启了「自动战斗」，立刻按智能战设为宠物出招，不卡 30 秒倒数！
    if (this.host.auto()) {
      const [floor, gx, gy] = this.host.place();
      const s = this.host.aiSettings(), capturePlace = (floor !== 500 || (gx >= 250 && gy >= 360)) && !(s.captureOne && this.capturedOk), petFull = this.petCount() >= 5; // 宠物栏满了抓不到（服务端不收）：单独传给 AI（aismart.ts），不算「这里不抓」
      const sf = new Map<number, SmartFighter>();
      for (const [slot, a] of this.fighters) {
        sf.set(slot, { slot, name: a.f.name, hp: a.dead ? 0 : a.hp, maxHp: a.f.maxHp, mp: a.mp, level: a.f.level, status: a.status, gone: a.gone || a.hidden, rideHp: a.rideHp, rideMaxHp: a.f.rideMaxHp });
      }
      const cmd = smartChoose(s, {
        me: this.me, first: this.aiFirst, turn: this.turns + 1, fighters: sf, inv: this.host.inventory().items, myAtk: this.host.myAtk(),
        pet: { name: pet.info.freeName || pet.info.name, atk: pet.info.atk, skills: pet.info.skills },
        capturePlace, petFull, noEscape: this.pvp || this.event, mem: this.host.aiMemory(), capState: this.capState,
      });
      this.sendPet(...cmd.pet);
      return;
    }
    const rest = Math.max(0, this.deadline - now);
    this.countdown(rest);
    if (rest <= 0) { if (this.manualOn()) this.timeoutManual(); else this.sendPet(-1, -1); return; }
    const f = Math.min(25, Math.floor((now - this.petMenuAt) / FRAME));
    const px = 675 + (300 - (25 * f - f * (f + 1) / 2)), py = 48;
    ui.image(CG.PET_BTN_BASE, px, py);
    const skill = pet.info.skills.find((x) => x.slot === this.petSkill);
    if (this.petSelecting && skill) {
      ui.texts.push({ x: px - 100, y: py - 7, text: skill.name, color: FONT.WHITE });
      ui.image(CG.PET_BTN_CANCEL, px, py, "pb-cancel");
      if (ui.clicked("pb-cancel")) { this.petSkill = -1; this.petSelecting = false; this.petWnd = true; }
    } else {
      ui.image(CG.PET_BTN_WAZA + (this.petWnd ? 1 : 0), px, py, "pb-waza");
      if (ui.clicked("pb-waza")) this.petWnd = !this.petWnd;
      if (ui.hovered("pb-waza")) ui.bottomLine = "使用技能。";
    }
    // 右键：回到技能窗口
    if (ui.mouse.rightClicked) { this.petSkill = -1; this.petSelecting = false; this.petWnd = true; return; }
    if (this.petWnd) this.petWindow(pet.info);
    else if (this.petSelecting && skill) this.petTarget(skill.target);
  }

  /** BattleButtonWaza 的技能窗口：MakeWindowDisp(364, 41, 272, 348) 在 800 模式下平移到 (444, 101) */
  private petWindow(info: PetInfo) {
    const ui = this.host.ui, wx = 444, wy = 101, mx = wx + 136;
    this.rects.push([wx, wy, wx + 272, wy + 348]);
    ui.image(CG.PET_WAZA_WND, mx, wy + 174);
    for (let i = 0; i < info.maxSkill && i < 7; i++) ui.image(CG.PET_WAZA_BAR_1 + i, mx, wy + 174);
    const name = info.freeName || info.name;
    ui.text(wx + 12 + Math.max(0, (16 * 7 - measure(name)) / 2), wy + 32, name, FONT.WHITE);
    for (let i = 0; i < info.maxSkill && i < 7; i++) {
      const s = info.skills.find((x) => x.slot === i);
      if (!s) continue;
      const y = wy + 58 + i * 25, id = `pw-${i}`;
      const usable = s.field !== FIELD_MAP;
      ui.hitBox(wx + 24, y - 4, wx + 248, y + 18, id);
      ui.text(wx + 15 + 44, y, s.name, usable ? FONT.WHITE : FONT.GRAY);
      if (ui.clicked(id) && usable) this.chooseSkill(s.slot, s.target);
      if (ui.hovered(id)) splitBytes(s.memo, 24).forEach((l, k) => ui.text(wx + 32, wy + 252 + k * 20, l, FONT.WHITE));
    }
    if (ui.image(CG.CLOSE_BTN, mx, wy + 330, "pw-close") && ui.clicked("pw-close")) this.petWnd = false;
  }

  /** BattleSetWazaHitBox：没有目标的技能直接送出（目标是宠物自己），其余进入选目标 */
  private chooseSkill(slot: number, target: number) {
    this.petWnd = false;
    if (target === T_NONE) { this.petSkill = -1; this.sendPet(slot, this.activeSlot() + 5); return; }
    this.petSkill = slot; this.petSelecting = true;
  }

  /** 宠物技能的选目标：按技能的目标种类决定哪些人可以点（全体类的点任何一个都行）；右键取消在 petMenu 处理 */
  private petTarget(type: number) {
    const ui = this.host.ui, me = this.activeSlot(), pet = me + 5;
    let wy = 416;
    if (ui.mouse.y > 400) wy = 4;
    ui.window(290, wy, 3, 2);
    ui.text(290 + 38, wy + 28, "请选择", FONT.YELLOW);
    ui.text(290 + 38, wy + 52, "您的目标", FONT.YELLOW);
    const mySide = me >= 10 ? 1 : 0;
    const sameSide = (slot: number) => (slot >= 10 ? 1 : 0) === mySide;
    const ok = (slot: number) => {
      switch (type) {
        case T_MYSELF: return slot === pet;
        case T_ALLMYSIDE: return sameSide(slot);
        case T_ALLOTHERSIDE: return !sameSide(slot);
        case T_OTHER: case T_ALL: return true;
        case T_WITHOUTME: return slot !== pet;
        case T_WITHOUTMEANDPET: return slot !== pet && slot !== me;
      }
      return !sameSide(slot);
    };
    const sorted = [...this.fighters.values()].sort((a, b) => a.y - b.y);
    for (const a of sorted) {
      if (!ok(a.f.slot) || a.dead || a.gone || a.hidden || !a.rect) continue;
      const [x, y, w, h] = a.rect, id = `pt-${a.f.slot}`;
      ui.hitBox(x, y, x + w, y + h, id);
      if (ui.clicked(id)) { this.sendPet(this.petSkill, a.f.slot); return; }
    }
  }

  /** 正在下指令的那个单位头顶的小箭头（只有箭头，不带字）：手动指挥、选单开着、这一位还没下完 */
  private drawCtrlArrow(now: number) {
    if (this.end || this.menuAt <= 0 || !this.manualOn() || (this.sent && this.petSent)) return;
    const cur = this.fighters.get(this.sent && !this.petSent ? this.ctrlSlot + 5 : this.ctrlSlot);
    if (!cur || cur.dead || cur.gone || cur.hidden) return;
    const ui = this.host.ui, cx = Math.round(cur.x), top = Math.round(cur.y - 108 + Math.sin(now / 150) * 3);
    for (let i = 0; i < 5; i++) { // 向下的小三角：深色描边垫底，金色在上
      ui.box(cx - (5 - i), top + i * 2 - 1, cx + (5 - i) + 1, top + i * 2 + 3, "rgba(24, 14, 4, 0.9)", true);
    }
    for (let i = 0; i < 5; i++) ui.box(cx - (4 - i), top + i * 2, cx + (4 - i) + 1, top + i * 2 + 2, "#ffd84a", true);
  }

  /**
   * 带了陪打队友进战斗时，底部木纹栏最右边那块「手动 / 自动」开关牌（用户 2026-12-02 定：只有这一个开关，只管队友；本体永远自己下指令）；
   * 手动开着（自动战斗没开）时左边再画五块名牌：编号、短名、状态、迷你血气条，点名牌跳去给那个人下指令。
   * 没带队友时不画，底栏和以前一样。解释都放在悬停说明里，说明条只在名牌出现时上移（贴着聊天最后一行太挤，留一段空）。
   */
  private drawSquadHud(blockInput: boolean, now: number) {
    const ui = this.host.ui;
    const y1 = 578, y2 = 598;
    const plaque = (x1: number, x2: number, bg: string, bd: string) => {
      ui.box(x1 - 1, y1 - 1, x2 + 1, y2 + 1, "rgba(18, 11, 5, 0.92)", false);
      ui.box(x1, y1, x2, y2, bg, true);
      ui.box(x1 + 1, y1 + 1, x2 - 1, y1 + 2, "rgba(255, 226, 160, 0.22)", true);
      ui.box(x1, y1, x2, y2, bd, false);
    };
    const yielded = this.squadManual && this.squadYielding(); // 存着是手动，但自动战斗 / 脚本开着：这一场队友全部照 AI
    const platesOn = this.squadManual && !yielded;
    // 开关牌
    const sx1 = 700, sx2 = 792;
    const hov = !blockInput && ui.hitBox(sx1, y1, sx2, y2, "btl-squad-tog", false);
    plaque(sx1, sx2, platesOn ? "rgba(116, 74, 18, 0.94)" : "rgba(34, 23, 13, 0.88)", platesOn || hov ? "#f3ca5a" : "#7b5e36");
    ui.texts.push({ x: (sx1 + sx2) / 2, y: y1 + 4, text: this.squadManual ? "手动" : "自动", color: platesOn ? FONT.YELLOW : hov ? FONT.WHITE : FONT.GRAY, size: 12, align: "center" });
    if (hov) ui.bottomLine = yielded ? "手动：自动战斗/脚本开着时队友全部由 AI 代打。点击切成全自动。"
      : this.squadManual ? "手动：队友和他们的宠物由你下指令，道具用你的。点击切成全自动。" : "全自动：队友由 AI 代打。点击切成手动，下一回合起由你下指令。";
    if (!blockInput && ui.clicked("btl-squad-tog")) {
      const nxt = !this.squadManual;
      this.squadManual = nxt;
      this.host.sendSquadMode?.(nxt, false);
      if (nxt && this.squadYielding()) this.noteSquadYield(true);
      if (!nxt && this.turnManual) this.leaveManualTurn(); // 手动的回合里切成自动：没下指令的队友立刻由 AI 补上
    }
    if (!platesOn) return;
    ui.bottomLineY = 559; ui.bottomLineBg = true; // 名牌占了底栏：说明条上移，和聊天最后一行之间留空
    // 五块名牌
    const slots = this.controlledSlots();
    const w = 130, gap = 4;
    const live = this.turnManual && this.menuAt > 0 && !this.end;
    slots.forEach((slot, idx) => {
      const x1 = 8 + idx * (w + gap), x2 = x1 + w;
      const f = this.fighters.get(slot);
      const u = this.squadUnits.get(slot);
      const dead = !f || f.gone || f.dead;
      const active = live && !(this.sent && this.petSent) && this.ctrlSlot === slot;
      const done = live && this.slotDone.has(slot);
      const canPick = live && !dead && (slot !== this.me || !this.slotDone.has(slot)); // 本体的指令服务端不收第二次
      const pid = `btl-sq-${slot}`;
      const hv = !blockInput && ui.hitBox(x1, y1, x2, y2, pid, false);
      const pulse = Math.floor(now / 260) % 2 ? "#ffe875" : "#d99b26";
      plaque(x1, x2,
        dead ? "rgba(28, 22, 18, 0.72)" : active ? "rgba(136, 86, 16, 0.96)" : done ? "rgba(34, 68, 36, 0.92)" : "rgba(36, 24, 14, 0.88)",
        dead ? "#56483c" : active ? pulse : hv && canPick ? "#f3ca5a" : done ? "#7fd86a" : "#8a693c");
      const name = [...(f?.f.name ?? u?.name ?? "")].slice(0, 3).join("");
      const st = dead ? "倒" : !this.turnManual && this.menuAt > 0 ? "自动" : !live ? "待" : active ? (this.sent && !this.petSent ? "▸宠" : "▸人")
        : done ? `✓${this.slotLabel.get(slot) ?? ""}` : "待选";
      ui.texts.push({ x: (x1 + x2) / 2, y: y1 + 3, text: `${idx + 1} ${name} ${st}`, color: dead ? FONT.GRAY : active ? FONT.YELLOW : done ? FONT.GREEN : FONT.WHITE, size: 12, align: "center" });
      if (!dead && f) { // 迷你血条（左）与气条（右）
        const bx = x1 + 4, bw = w - 8, hpW = Math.round(bw * 0.68), mpX = bx + hpW + 3, mpW = bw - hpW - 3;
        const hpR = Math.max(0, Math.min(1, f.hp / Math.max(1, f.f.maxHp)));
        const mp = slot === this.me ? f.mp : (u?.mp ?? f.mp), maxMp = slot === this.me ? f.f.maxMp : (u?.maxMp || f.f.maxMp);
        const mpR = Math.max(0, Math.min(1, mp / Math.max(1, maxMp || 100)));
        ui.box(bx, y2 - 3, bx + hpW, y2 - 1, "rgba(0,0,0,0.65)", true);
        if (hpR > 0) ui.box(bx, y2 - 3, bx + Math.max(1, Math.round(hpW * hpR)), y2 - 1, hpR < 0.3 ? "#e05538" : "#44df58", true);
        ui.box(mpX, y2 - 3, mpX + mpW, y2 - 1, "rgba(0,0,0,0.65)", true);
        if (mpR > 0) ui.box(mpX, y2 - 3, mpX + Math.max(1, Math.round(mpW * mpR)), y2 - 1, "#56b8ff", true);
      }
      if (hv) ui.bottomLine = `${f?.f.name ?? u?.name ?? ""}  耐：${dead ? 0 : f!.hp}／${f?.f.maxHp ?? 0}  气：${slot === this.me ? (f?.mp ?? 0) : (u?.mp ?? f?.mp ?? 0)}${canPick ? "　点击给他下指令" : ""}`;
      if (!blockInput && canPick && ui.clicked(pid)) this.selectCtrlSlot(slot, now);
    });
  }

  private countdown(ms: number) {
    if (this.pvp) this.host.ui.text(370, 245, `第 ${String(this.turns + 1).padStart(2, "0")} 回合`, FONT.YELLOW); // DuelFlag 时的回合数
    const s = String(Math.ceil(ms / 1000)).padStart(2, " ");
    let x = 384;
    for (const ch of s) {
      if (ch !== " ") this.host.ui.image(CG.CNT_DOWN_0 + Number(ch), x, 300);
      x += 32;
    }
  }
}
