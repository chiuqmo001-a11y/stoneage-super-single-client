// 3.0 任务行动脚本的汇总：一个任务一个档（本目录下），这里把它们收成一张表。
// 档案已经全部建好，之后每个任务只改自己的那一个档，这个汇总档不用动。
// （浏览器端没有「扫整个目录」的办法，build.mjs 靠 import 收档，所以这里一次把全部列出来。）
import type { TaskScriptFile } from "../taskfile.ts";
import { TASK as jinfei } from "./jinfei.ts";
import { TASK as zoo } from "./zoo.ts";
import { TASK as salt } from "./salt.ts";
import { TASK as kraken } from "./kraken.ts";
import { TASK as loveA } from "./loveA.ts";
import { TASK as loveB } from "./loveB.ts";
import { TASK as smith } from "./smith.ts";
import { TASK as gugua } from "./gugua.ts";
import { TASK as leo } from "./leo.ts";
import { TASK as oldman } from "./oldman.ts";

export const TASK_FILES_30: TaskScriptFile[] = [jinfei, zoo, salt, kraken, loveA, loveB, smith, gugua, leo, oldman];
