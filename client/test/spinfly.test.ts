// 一下打飞（ATT_AKO2）的轨迹：转圈撞画面边缘反弹 3 次再飞出去（battle.ts spinFlyStep / spinFlyGone，原版 oft.cpp case 55）。
// 运行：node client/test/spinfly.test.ts
(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
const { spinFlyStep, spinFlyGone, SPIN_FLY, FLY_DIR } = await import("../src/battle.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

const FRAME = 1000 / 60;
// 从 (x, y) 朝 (dx, dy) 飞到离场：回传弹了几次、每次弹在哪条边、用了几帧、离场时的位置
function run(x: number, y: number, dx: number, dy: number) {
  const len = Math.hypot(dx, dy), v = SPIN_FLY.speed / FRAME;
  const s = { x, y, vx: dx / len * v, vy: dy / len * v, bounces: 0, acc: 0, ms: 0 };
  const edges: string[] = [];
  let frames = 0, inside = true;
  while (!spinFlyGone(s) && frames < 2000) {
    const before = { vx: s.vx, vy: s.vy };
    if (spinFlyStep(s, FRAME)) edges.push(before.vy !== s.vy ? (before.vy < 0 ? "上" : "下") : (before.vx > 0 ? "右" : "左"));
    frames++;
    // 弹满之前不会跑出画面太远（一帧最多 15.75 像素）
    if (s.bounces < SPIN_FLY.bounces && (s.x < -20 || s.x > SPIN_FLY.w + 20 || s.y < -20 || s.y > SPIN_FLY.h + 20)) inside = false;
  }
  return { s, edges, frames, inside };
}

// 敌人站在右上、被从左下打过来：往右上飞
const a = run(600, 150, 1, -1);
ok(a.s.bounces === 3 && a.edges.length === 3, `弹满 3 次才飞出去（${a.edges.join("、")}）`);
ok(a.edges[0] === "上" && a.edges[1] === "右", "往右上飞：先撞上边，再撞右边");
ok(a.inside, "弹满之前一直在画面里");
ok(spinFlyGone(a.s) && a.s.ms < 8000, "最后飞出画面外 106 像素离场，不是靠保底");
ok(a.frames > 60 && a.frames < 400, `每帧 15.75 像素，绕一圈要一两百帧，看得清（${a.frames} 帧）`);

// 每一步的速度大小不变
const sp = run(100, 500, -3, 1);
ok(Math.abs(Math.hypot(sp.s.vx, sp.s.vy) * FRAME - SPIN_FLY.speed) < 1e-9, "反弹只换方向，速度不变");
ok(sp.edges[0] === "左", "往左下飞：先撞左边");

// 正上正下、正左正右：在两条边之间来回弹 3 次再出去
const v = run(400, 300, 0, -1);
ok(v.edges.join("") === "上下上" && v.s.y > SPIN_FLY.h + SPIN_FLY.out, "正上方飞：上、下、上，最后从下面出去");
const h = run(400, 300, 1, 0);
ok(h.edges.join("") === "右左右" && h.s.x < -SPIN_FLY.out, "正右方飞：右、左、右，最后从左边出去");

// 弹满之后不再反弹
const done = { x: 790, y: 300, vx: 1, vy: 0, bounces: 3, acc: 0, ms: 0 };
ok(!spinFlyStep(done, 100) && done.vx === 1, "弹满 3 次后撞到边缘不再反弹");
ok(!spinFlyGone({ ...done, x: 850 }) && spinFlyGone({ ...done, x: 907 }), "离场线是画面外 106 像素");
// 没弹满时即使在画面外也不算离场（原版只在弹满后才看）；保底 8 秒
ok(!spinFlyGone({ x: -500, y: 0, vx: 0, vy: 0, bounces: 1, acc: 0, ms: 100 }), "没弹满不算离场");
ok(spinFlyGone({ x: 400, y: 300, vx: 0, vy: 0, bounces: 0, acc: 0, ms: 8001 }), "保底：8 秒还没出去也离场");

// 飞的方向只有八个，取打他那个人面朝的方向（原版 crs_change_tbl2 = {16,20,24,28,0,4,8,12}，CRS 0 朝上、8 朝右、16 朝下、24 朝左）
const crs = [16, 20, 24, 28, 0, 4, 8, 12];
let dirOk = FLY_DIR.length === 8;
for (let d = 0; d < 8; d++) {
  const ang = crs[d] / 32 * 2 * Math.PI; // 从正上方顺时针
  const want = [Math.sin(ang), -Math.cos(ang)];
  if (Math.abs(FLY_DIR[d][0] - want[0]) > 1e-9 || Math.abs(FLY_DIR[d][1] - want[1]) > 1e-9) dirOk = false;
  if (Math.abs(Math.hypot(FLY_DIR[d][0], FLY_DIR[d][1]) - 1) > 1e-9) dirOk = false;
}
ok(dirOk, "八个方向和原版的表一致，长度都是 1（斜向横竖等幅）");
ok(FLY_DIR[3][0] < 0 && FLY_DIR[3][1] < 0 && FLY_DIR[3][0] === FLY_DIR[3][1], "我方朝左上打（朝向 3）：怪往正左上飞");
ok(FLY_DIR[7][0] > 0 && FLY_DIR[7][1] > 0, "敌方朝右下打（朝向 7）：我方往正右下飞");

if (fail) { console.error(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
