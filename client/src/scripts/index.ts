// 内置任务脚本库：按版本拆在几个档里，这里合成一张表（assascript.ts 再 re-export 成 BUILTIN_SCRIPTS，assa.ts、测试都不用改）。
// 下拉单的顺序由 scriptmeta.ts 的 groupScripts 按版本、任务顺序排，跟这里合并的先后无关；第一条（弥生）是面板预设选中的。
// 3.0–4.0 的行动脚本是「一个任务一个档」（scripts/v30/、scripts/v40/），由 taskfiles.ts 汇总；同一个任务里行动脚本排在指引前面。
import { SCRIPTS_182 } from "./v182.ts";
import { SCRIPTS_182_CAVES } from "./v182caves.ts";
import { SCRIPTS_20 } from "./v20.ts";
import { SCRIPTS_25 } from "./v25.ts";
import { SCRIPTS_25MM } from "./v25mm.ts";
import { GUIDES_30_40 } from "./guides.ts";
import { ACTION_SCRIPTS_3040 } from "./taskfiles.ts";

// v25mm.ts：2.5 精灵王任务里玛蕾菲雅养成那一段（打灵石、项链与喂食、练级与恢复记忆），接在 v25.ts「领到玛蕾菲雅」与「宠物转生」中间
export const BUILTIN_SCRIPTS: Record<string, string> = { ...SCRIPTS_182, ...SCRIPTS_182_CAVES, ...SCRIPTS_20, ...SCRIPTS_25, ...SCRIPTS_25MM, ...ACTION_SCRIPTS_3040, ...GUIDES_30_40 };
