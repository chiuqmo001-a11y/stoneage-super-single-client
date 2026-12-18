// 悬赏官全服喊话的横幅（shout.ts）：只认悬赏喊话、停留时间 8 秒起、长文字按字数加、封顶 12 秒。运行：node client/test/shout.test.ts
import { isBountyShout, shoutMs, SHOUT_BASE_MS, SHOUT_MAX_MS } from "../src/shout.ts";

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };

// 只认悬赏官的喊话
ok(isBountyShout({ channel: "world", text: "【悬赏】今日讨伐 乌力 Lv140，奖500。" }), "world 频道、没有发言者、【悬赏】开头 → 是");
ok(!isBountyShout({ channel: "world", text: "【公告】停服维护" }), "GM 公告（【公告】）不是");
ok(!isBountyShout({ channel: "world", from: "某人", text: "【悬赏】我自己发的" }), "玩家发言即使以【悬赏】开头也不是");
ok(!isBountyShout({ channel: "near", text: "【悬赏】今日的悬赏已经完成了。" }), "附近频道的系统提示（交单、开战等）不是");
ok(!isBountyShout({ channel: "world", text: "悬赏官在喊" }), "不以【悬赏】开头不是");

// 停留时间
const short = "【悬赏】今日交宠 乌力 Lv120，奖500。";
ok(shoutMs(short) === SHOUT_BASE_MS, `短喊话停 ${shoutMs(short)} ms（= 8 秒）`);
const real = "【悬赏】今日讨伐 乌力乌力 Lv140，奖500；本周交宠 布伊 Lv140 极品，奖1500。奖励点券／精华／声望三选一，到渔村户外石墙围起来的那圈空地找悬赏官。";
ok(shoutMs(real) > SHOUT_BASE_MS && shoutMs(real) <= SHOUT_MAX_MS, `一般长度的真实喊话（${[...real].length} 字）停 ${shoutMs(real)} ms，在 8..12 秒之间`);
ok(shoutMs("【悬赏】" + "字".repeat(500)) === SHOUT_MAX_MS, "很长的文字封顶 12 秒");
ok(shoutMs(real) >= shoutMs(short), "字多不会比字少停得短");

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
