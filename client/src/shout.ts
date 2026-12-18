// 悬赏官每 10 分钟的公共频道喊话（服务端 psbounty.go：ChatMsg channel=world、没有发言者、「【悬赏】」开头）。
// 以前只当一般聊天文字塞进聊天栏（最近 6 行），挂机打怪时战报、掉落一行行把它顶走，一眼没看到就没了。
// 现在收到后另外在画面上方显示一块不挡操作的横幅，停留几秒（shoutMs）；聊天栏里照旧有一行，想回头看还能翻。
// 只认悬赏官的喊话：GM 的 /announce（【公告】）、系统提示等别的 world 文字都不动。

/** 横幅停留的时间：8 秒起，文字超过 SHOUT_FREE_CHARS 个字之后每多一个字加 SHOUT_PER_CHAR_MS，封顶 12 秒 */
export const SHOUT_BASE_MS = 8000;
export const SHOUT_MAX_MS = 12000;
export const SHOUT_FREE_CHARS = 40;
export const SHOUT_PER_CHAR_MS = 60;

/** 是不是悬赏官的全服喊话 */
export function isBountyShout(m: { channel: string; from?: string; text: string }): boolean {
  return m.channel === "world" && !m.from && m.text.startsWith("【悬赏】");
}

/** 这段喊话在画面上停留几毫秒 */
export function shoutMs(text: string): number {
  const n = [...text].length;
  return Math.min(SHOUT_MAX_MS, SHOUT_BASE_MS + Math.max(0, n - SHOUT_FREE_CHARS) * SHOUT_PER_CHAR_MS);
}
