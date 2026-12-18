// 宠物系别（ASSA「宠物百科」与 ESC「宠物图鉴」共用同一份）：依原版相簿表 PetAlbumTbl（albumdata.ts，每 8 格一个家族）分家族。
// 系别名用 17173 石器专区宠物图鉴目录的正式叫法（相簿编号 001–224 每 8 只一系，225–228 马年年兽，229–232 杂项；
// 见 research_notes/石器时代单机版优化报告/official_3_0.md「图鉴家族编排」）。
// 233 号以后（5.0 以后的新宠）目录没有系别名，沿用目录自己的命名规矩「<这一页第一只>系」。
import { PET_ALBUM_TBL } from "./albumdata.ts";

/** 相簿 0 起的编号：每 8 只一系，下标 = 家族序号（0 起） */
const OFFICIAL_FAMILIES = [
  "乌力系", "布比/布伊系", "加美系", "乌宝宝/威威系", "贝洛恩系", "龟系", "阿哥亚系", "拉奇鲁哥/呼拔拔系",
  "卡达鲁卡斯系", "人龙系", "克雷尔系", "凯比/卡比特系", "格尔顿系", "修宝系", "卡克尔系", "老虎系",
  "多利诺布斯系", "克邦凯斯系", "蛙系", "邦奇系", "雷龙系", "玛恩摩系", "飞龙系", "火鸡系",
  "暴龙系", "霍恩系", "史多拉奇顿系", "邦洛洛克斯系",
];
const NY_BEAST_FROM = 224, MISC_FROM = 228, NEW_FROM = 232; // 马年年兽 / 杂项 / 新宠 的起点（相簿 0 起编号）

/** 相簿里查名字：清单里「2D利则诺顿」「巨大玛恩摩」这种带前缀的，去掉前缀再对 */
function albumRow(name: string): [number, string, number] | undefined {
  for (const nm of name.split(/[\/／]/)) {
    const real = nm.replace(/[（(].*$/, "").trim();
    for (const cand of [real, real.replace(/^(2D|巨大)/, "")]) {
      const row = PET_ALBUM_TBL.find((r) => r[0] >= 0 && r[1].trim() === cand);
      if (row) return row;
    }
  }
  return undefined;
}

/** 宠物类别（key 只管排序：照原版相簿的先后）。相簿里没有的：wild 的归「其他」，兑换 / 限定的归「兑换限定」 */
export function petFamilyOf(name: string, wild: boolean): { key: number; label: string } {
  const row = albumRow(name);
  if (!row) return wild ? { key: 9000, label: "其他" } : { key: 9999, label: "兑换限定" };
  const no = row[0];
  if (no < NY_BEAST_FROM) { const fam = Math.floor(no / 8); return { key: fam, label: OFFICIAL_FAMILIES[fam] }; }
  if (no < MISC_FROM) return { key: 28, label: "马年年兽" };
  if (no < NEW_FROM) return { key: 29, label: "杂项" };
  const page = Math.floor(no / 8);
  const first = PET_ALBUM_TBL.filter((r) => r[0] >= page * 8 && r[0] < page * 8 + 8 && r[1].trim()).sort((a, b) => a[0] - b[0])[0];
  return { key: page + 1, label: `${first?.[1]?.trim() || row[1].trim()}系` };
}

/**
 * 按系别分组（ESC 宠物图鉴与 ASSA 宠物百科共用）：系别的先后照原版相簿的顺序，组内保持传进来的顺序；
 * src 是服务端给的来源（w 野外 x 兑换 o 其他），相簿里没有的宠物靠它分到「其他」或「兑换限定」。
 */
export function groupByFamily<T extends { name: string; src: string }>(rows: readonly T[]): { key: number; label: string; rows: T[] }[] {
  const groups = new Map<number, { key: number; label: string; rows: T[] }>();
  for (const r of rows) {
    const fam = petFamilyOf(r.name, r.src !== "x");
    let g = groups.get(fam.key);
    if (!g) { g = { key: fam.key, label: fam.label, rows: [] }; groups.set(fam.key, g); }
    g.rows.push(r);
  }
  return [...groups.values()].sort((a, b) => a.key - b.key);
}
