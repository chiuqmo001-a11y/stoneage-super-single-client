// 宠物的「游戏贴图」：这只宠物站在地图上 / 战斗里的那个形象，静态一帧（站立动画的第一帧，朝左下约 7–8 点钟方向）。
// ASSA「宠物百科」与 ESC「宠物图鉴」共用这一个取图函数；取不到（资料里没有这只的形象）回 null，调用端画空白占位。
import { ANIM, findAction, type Assets } from "./assets.ts";

/** 站立图朝哪个方向：八方向里 0 朝下、顺时针数过去 1 = 左下（约 7–8 点钟）、3 = 左上（战斗里我方的朝向）、5 = 右上（以前的 2 点钟方向） */
export const PET_STILL_DIR = 1;

/** 静态一帧：[图像索引, 偏移 x, 偏移 y]（偏移以脚下为原点）；动画数据还没到（要等载入）或没有这个形象回 null */
export function petStillFrame(assets: Assets, sprite: number): [number, number, number] | null {
  if (!(sprite > 0)) return null;
  if (sprite < 100000) { // 编号小于 SPRSTART 的不是动画，按地图图号显示静态图
    const idx = assets.tile(sprite);
    return idx === undefined ? null : [idx, 0, 0];
  }
  const def = assets.anim(sprite);
  if (!def) return null;
  const act = findAction(def, PET_STILL_DIR, ANIM.STAND);
  if (!act || act.frames.length === 0) return null;
  const [img, fx, fy] = act.frames[0];
  return img < 0 ? null : [img, fx, fy];
}

const canvasCache = new Map<number, Promise<[HTMLCanvasElement, number, number] | null>>();

/**
 * 把静态一帧解码成画布（DOM 用，ASSA 宠物百科）；动画数据异步载入时最多等 2.5 秒，取不到回 null。
 * 解码一次就记住（面板重画很频繁，每次重画都重新解码会来不及显示）；每次回传的是一张新画布（拷贝），调用端可以放心塞进页面。
 */
export async function petStillCanvas(assets: Assets, sprite: number): Promise<[HTMLCanvasElement, number, number] | null> {
  let pending = canvasCache.get(sprite);
  if (!pending) {
    pending = (async () => {
      let f = petStillFrame(assets, sprite);
      for (let i = 0; !f && sprite > 0 && i < 50; i++) { await new Promise((r) => setTimeout(r, 50)); f = petStillFrame(assets, sprite); }
      if (!f) return null;
      const res = await assets.imageCanvas(f[0], true);
      return res ? [res[0], f[1] + res[1], f[2] + res[2]] as [HTMLCanvasElement, number, number] : null;
    })();
    canvasCache.set(sprite, pending);
  }
  const hit = await pending;
  if (!hit) { canvasCache.delete(sprite); return null; } // 没取到下次再试
  const [src, ox, oy] = hit;
  const cv = document.createElement("canvas");
  cv.width = src.width; cv.height = src.height;
  cv.getContext("2d")!.drawImage(src, 0, 0);
  return [cv, ox, oy];
}
