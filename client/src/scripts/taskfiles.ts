// 3.0 / 4.0 全部任务档的总表（scriptmeta.ts 读它补前置与完成判断，index.ts 读它并进 BUILTIN_SCRIPTS）。
import type { TaskScriptFile } from "./taskfile.ts";
import { mergeTaskScripts } from "./taskfile.ts";
import { TASK_FILES_30 } from "./v30/index.ts";
import { TASK_FILES_40 } from "./v40/index.ts";

export const TASK_FILES: TaskScriptFile[] = [...TASK_FILES_30, ...TASK_FILES_40];
/** 3.0–4.0 全部行动脚本（标题 → 文字） */
export const ACTION_SCRIPTS_3040: Record<string, string> = mergeTaskScripts(TASK_FILES).scripts;
