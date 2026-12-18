// 4.0 任务行动脚本的汇总：一个任务一个档（本目录下），这里把它们收成一张表。
// 档案已经全部建好，之后每个任务只改自己的那一个档，这个汇总档不用动。
// （浏览器端没有「扫整个目录」的办法，build.mjs 靠 import 收档，所以这里一次把全部列出来。）
import type { TaskScriptFile } from "../taskfile.ts";
import { TASK as heihu } from "./heihu.ts";
import { TASK as huoshen } from "./huoshen.ts";
import { TASK as xiaozhu } from "./xiaozhu.ts";
import { TASK as huoling } from "./huoling.ts";
import { TASK as wangzi } from "./wangzi.ts";
import { TASK as gongzhu } from "./gongzhu.ts";
import { TASK as linwu } from "./linwu.ts";
import { TASK as gan } from "./gan.ts";

export const TASK_FILES_40: TaskScriptFile[] = [heihu, huoshen, xiaozhu, huoling, wangzi, gongzhu, linwu, gan];
