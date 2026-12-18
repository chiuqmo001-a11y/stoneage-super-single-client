// ESC「战斗奖励」开关（存档键 settings.showExp）：开着，战后只提示实际拿到的道具与点券彩蛋；经验、升级、石币都不提示；关着什么都不显示。

/** 战后道具提示一行；关着或没拿到道具回 null */
export function battleItemsLine(show: boolean, items: string[] | undefined): string | null {
  if (!show || !items || items.length === 0) return null;
  return `得到物品：[${items.map((n) => ` ${n} `).join("")}]`;
}

/** 服务端聊天讯息要不要显示：战斗奖励频道（点券彩蛋）跟开关，其他频道照常 */
export function chatMsgVisible(show: boolean, channel: string): boolean {
  return channel !== "reward" || show;
}
