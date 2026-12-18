// 玩家自己走路时 NPC 挡路（field.ts solid）：终点不落在 NPC 身上、能绕就绕、绕不开才穿过；方向键不能走上去；
// 模拟玩家（带家族名）不挡；任务脚本走路（solid = false）照旧只看地形。运行：node client/test/fieldsolid.test.ts
import { Field } from "../src/field.ts";

(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

/** 造一张 w×h 的小地图：rows 里 '.' 可走、'#' 墙；人物站在 (sx, sy) */
function make(rows: string[], sx: number, sy: number) {
  const h: Record<string, (m: any) => void> = {};
  const sent: any[] = [];
  const net = { on: (t: string, fn: (m: any) => void) => { h[t] = fn; }, send: (m: any) => { sent.push(m); } };
  const f = new Field({} as any, net as any);
  const w = rows[0].length, hh = rows.length;
  h.Self({ id: 1, name: "我", sprite: 100000 });
  h.EnterFloor({ floor: 9, name: "测试", palette: 0, width: w, height: hh, x: sx, y: sy, dir: 0, step: 0, mapVer: "t", bgm: 0 });
  h.MapData({ floor: 9, x1: 0, y1: 0, x2: w, y2: hh, tiles: new Array(w * hh).fill(1), objs: new Array(w * hh).fill(0), walk: rows.join("").replace(/\./g, "1").replace(/#/g, "0"), ver: "t" });
  const npc = (id: number, x: number, y: number, o: { family?: string; kind?: string; name?: string; sprite?: number } = {}) =>
    h.ObjAppear({ objs: [{ id, kind: o.kind ?? "npc", name: o.name ?? "店员", sprite: o.sprite ?? 16000, x, y, dir: 0, level: 1, family: o.family ?? "" }] });
  /** 一直走到停下；回传走过的格子 */
  const walk = (max = 200) => {
    const trail: [number, number][] = [];
    let now = performance.now();
    for (let i = 0; i < max; i++) {
      now += 1000; // 每次都当作上一步已经走完
      f.update(now);
      const s = f.self!;
      const last = trail[trail.length - 1];
      if (!last || last[0] !== s.x || last[1] !== s.y) trail.push([s.x, s.y]);
      if (f.target === null && f.wantDir < 0) break;
    }
    return trail;
  };
  return { f, npc, walk, sent };
}
const at = (f: Field, x: number, y: number) => f.self!.x === x && f.self!.y === y;
const stepped = (trail: [number, number][], x: number, y: number) => trail.some(([a, b]) => a === x && b === y);

const OPEN = ["........", "........", "........", "........", "........"];
// 1. 点地面的终点正好是 NPC 站的格子：停在它旁边，不站上去
{
  const { f, npc, walk } = make(OPEN, 0, 2);
  npc(10, 5, 2);
  f.target = [5, 2]; f.solid = true;
  walk();
  ok(!at(f, 5, 2) && Math.max(Math.abs(f.self!.x - 5), Math.abs(f.self!.y - 2)) === 1, `终点是 NPC 的格子：停在旁边（停在 ${f.self!.x},${f.self!.y}）`);
}
// 2. 路上有 NPC：绕过去，不踩它的格子，照样走到终点
{
  const { f, npc, walk } = make(OPEN, 0, 2);
  npc(10, 3, 2);
  f.target = [7, 2]; f.solid = true;
  const trail = walk();
  ok(at(f, 7, 2) && !stepped(trail, 3, 2), `路上有 NPC：绕过去走到终点（经过 ${trail.map((p) => p.join(",")).join(" ")}）`);
}
// 3. NPC 堵住唯一的过道（上下都是墙的一条横过道，NPC 站在中间）：准许穿过去，终点不在 NPC 身上
{
  const { f, npc, walk } = make(["########", "########", "........", "########", "########"], 0, 2);
  npc(10, 3, 2);
  f.target = [7, 2]; f.solid = true;
  const trail = walk();
  ok(at(f, 7, 2) && stepped(trail, 3, 2), `NPC 堵住唯一的过道：穿过去走到终点（经过 ${trail.map((p) => p.join(",")).join(" ")}）`);
}
// 4. 方向键朝 NPC 走：走不上去，转过去面向它
{
  const { f, npc, walk } = make(OPEN, 2, 2);
  npc(10, 3, 2);
  f.wantDir = [0, 1, 2, 3, 4, 5, 6, 7].find((d) => { const g = make(OPEN, 2, 2); g.f.wantDir = d; g.f.update(performance.now() + 1000); return g.f.self!.x === 3 && g.f.self!.y === 2; })!;
  f.update(performance.now() + 1000);
  ok(at(f, 2, 2), `方向键朝 NPC 走：走不上去（在 ${f.self!.x},${f.self!.y}）`);
  void walk;
}
// 5. 模拟玩家（带家族名）、地上的宠物、别的玩家不挡路
{
  for (const [what, o] of [["模拟玩家", { family: "晨曦之翼" }], ["地上的宠物", { kind: "pet" }], ["别的玩家", { kind: "player" }], ["看不见的 NPC", { sprite: 0 }], ["没名字的 NPC", { name: "" }]] as const) {
    const { f, npc, walk } = make(["########", "########", "........", "########", "########"], 0, 2);
    npc(10, 3, 2, o as any);
    f.target = [3, 2]; f.solid = true;
    walk();
    ok(at(f, 3, 2), `${what}不挡路：可以走到它那一格`);
  }
}
// 6. 任务脚本走路（solid = false）：照旧只看地形，终点在 NPC 身上也走得到
{
  const { f, npc, walk } = make(OPEN, 0, 2);
  npc(10, 5, 2);
  f.target = [5, 2]; f.solid = false;
  walk();
  ok(at(f, 5, 2), "脚本走路不受影响：照旧走到指定的那一格");
}
// 7. 已经站在 NPC 身上：可以走开
{
  const { f, npc, walk } = make(OPEN, 3, 2);
  npc(10, 3, 2);
  f.target = [6, 2]; f.solid = true;
  walk();
  ok(at(f, 6, 2), "已经站在 NPC 身上：走得开");
}
console.log(fail ? `${fail} 项失败` : "全部通过");
if (fail) process.exit(1);
