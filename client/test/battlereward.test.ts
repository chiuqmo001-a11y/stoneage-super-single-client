import assert from "node:assert/strict";
import { battleItemsLine, chatMsgVisible } from "../src/battlereward.ts";

// 开：只有道具一行，没有经验 / 升级 / 石币
const on = battleItemsLine(true, ["肉", "石头"]);
assert.equal(on, "得到物品：[ 肉  石头 ]");
assert.doesNotMatch(on ?? "", /经验|LvUp|石币|赏金/);
assert.equal(battleItemsLine(true, []), null, "没拿到道具就什么都不提示");
assert.equal(battleItemsLine(true, undefined), null);
// 关：什么都不显示
assert.equal(battleItemsLine(false, ["肉"]), null);
// 点券彩蛋（reward 频道）跟开关；别的频道不受影响
assert.equal(chatMsgVisible(true, "reward"), true);
assert.equal(chatMsgVisible(false, "reward"), false);
assert.equal(chatMsgVisible(false, "near"), true);
assert.equal(chatMsgVisible(false, "family"), true);
console.log("battlereward.test.ts ok");
