// 3.0 / 4.0 任务行动脚本的「一个任务一个档」规格与汇总工具。
// 每个任务一个档（scripts/v30/<任务>.ts、scripts/v40/<任务>.ts），档里导出一个 TASK；
// scripts/v30/index.ts、v40/index.ts 把各档收成一张表，scripts/taskfiles.ts 再合并成总表，
// scripts/index.ts 把里面的脚本并进 BUILTIN_SCRIPTS，scriptmeta.ts 读总表补前置条件 / 完成判断。
// 写脚本的人只改自己任务的那一个档；汇总档、scriptmeta.ts、测试、build.mjs 都不用动（规范见 reports/marathon_tools/SCRIPT3040_BRIEF.md）。

import type { PrereqCtx } from "../scriptmeta.ts";

export interface TaskScriptFile {
  /** 对应 scriptmeta.ts TASK_META 里的任务代号（例「金飞任务」），档名与代号的对照见规范档 */
  id: string;
  /** 这个任务的行动脚本：键 = 标题，值 = 脚本文字。没写好之前留空物件 {} */
  scripts: Record<string, string>;
  /**
   * 前置任务（写法同 TaskMeta.pre：每项是 TASK_META 的代号，"A|B" 表示做完其中一个就行）。
   * 只管本档的行动脚本（【3.0任务】【4.0任务】标题）；「【3.0指引】【4.0指引】」随时可看，不受影响。
   */
  pre?: string[];
  /** 任务日志里的任务名，全部「已完成」才算做完（同 TaskMeta.done）；不写就沿用 TASK_META 里的。大多数任务不用填 */
  done?: string[];
  /** 自订完成判断（同 TaskMeta.doneCheck，取代 done）；大多数任务不用填 */
  doneCheck?: (ctx: PrereqCtx) => boolean | null;
}

/** 行动脚本的标题：「【3.0任务】金飞任务 (路线概要)」「【4.0任务】…」；指引脚本是「【3.0指引】…」 */
export const ACTION_TITLE_RE = /^【(\d+(?:\.\d+)?)任务】/;

/** 把一批任务档的脚本合成一张表；同一个标题出现两次会记在 dup 里（测试会挡，运行时后面的盖前面的） */
export function mergeTaskScripts(files: TaskScriptFile[]): { scripts: Record<string, string>; dup: string[] } {
  const scripts: Record<string, string> = {};
  const dup: string[] = [];
  for (const f of files) {
    for (const [title, text] of Object.entries(f.scripts)) {
      if (title in scripts) dup.push(title);
      scripts[title] = text;
    }
  }
  return { scripts, dup };
}
