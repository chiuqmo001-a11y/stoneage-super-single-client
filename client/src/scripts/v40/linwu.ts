// 4.0 任务「贪婪的林务局长」的行动脚本（事件 115：弗斯温蒂、伐木工头布鲁斯壮、林务局长柯比罗尔）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
// 路径点（walkpos）由服务端地图资料 BFS 算出（不穿过传送格）；每一段前面的 label 是断点续跑的入口。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "贪婪的林务局长",
  // 原版接任务条件（npc/add80/eden3/lumberjack/windy）：90 级以上，做完成人礼、金飞、火城黑虎、风城小猪、风城王子（事件 4、81、112、113、114）
  pre: ["风城王子任务"],
  scripts: {
    "【4.0任务】贪婪的林务局长 (弗斯温蒂→南方伐木工头→命令书→伊甸园林务局长→悔过书→风魔法戒指3)": `; 【4.0任务】贪婪的林务局长（jobdaily 第 45 条，事件 115；原版事件档 npc/add80/eden3/lumberjack/*）
; 原版流程：玛丽娜丝渔村 (46,71) 风精灵弗斯温蒂 → 接任务（事件 115 进行中）
;   → 伊甸大陆南方 (334,182) 进伐木工头的房间（只放单人），和布鲁斯壮 (10,8) 对话开战（头目战：他带四个 100 级伐木工人），打赢后再和他对话领「伐木命令书」
;   → 伊甸园 (27,161) 或 (20,160) 进林务局（带命令书会进到局长要打架的那一间，只放单人），和局长柯比罗尔 (16,3) 对话开战（头目战：九个 100 级伐木工人），打赢后再和他对话，用命令书换「林务局长悔过书」
;   → 回渔村交弗斯温蒂，领「风魔法戒指3」（任务完成）。
; 前置：90 级以上；做完成人礼、金飞、火城黑虎、风城小猪、风城王子任务。
; 需要：背包空 2 格（命令书 / 悔过书、风魔法戒指3）；进伐木工头的房间、进林务局都只放单人，脚本进门前会先收掉分身，进门后再叫分身打头目。
; 路线：伊甸大陆南方没有快捷传送（设计红线），要从尼克斯水城 (41,10) 出城，穿过尼克斯城区一路往东，再在伊甸大陆南方走到 (334,182)，来回要走几分钟，路上遇敌直接逃跑。
; 会停在：等级 / 前置没到、背包满、头目连续输。重新运行会按任务进度（任务日志 + 身上的命令书 / 悔过书 + 所在楼层）接着做。
label .log.
stopeo
call @trip_on
ifquest 贪婪的林务局长,已完成,q_done
ifquest 贪婪的林务局长,进行中,q_doing
; ---------- 还没接 ----------
check 人物等级,<,90,low_lv
ifquest 风城王子任务,已完成,pre_ok
print 还不能做贪婪的林务局长：要先做完金飞、火城黑虎、风城小猪和风城王子任务（接任务要 90 级以上）。
end
label pre_ok
ifitem 空位,<,2,bagfull
call go_windy
talk 弗斯温蒂
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 600
ifquest 贪婪的林务局长,进行中,q_doing
print 弗斯温蒂没有交代任务：要 90 级以上、做完金飞、火城黑虎、风城小猪和风城王子任务；请看聊天栏的提示后重跑。
end

; ---------- 进行中：看身上的东西和所在楼层 ----------
label q_doing
ifitem 空位,<,1,bagfull
ifitem 林务局长悔过书,>=,1,s_windy_end
ifmap 7015,at_office_won
ifmap 7024,at_office
ifitem 伐木命令书,>=,1,s_office
ifmap 7453,at_foreman_won
ifmap 7454,at_foreman
; 没有命令书（刚接任务，或命令书弄丢了）：去找伐木工头

; ---------- 伊甸大陆南方：伐木工头布鲁斯壮的房间 ----------
label s_foreman
call go_south
ifmap 7453,at_foreman_won
label at_foreman
; 房间里只剩自己一个人：进来后再叫分身（进门时队伍会被拆开），并走到布鲁斯壮旁边
walkpos 9,8
call @boss_on
talk 布鲁斯壮
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
; 战斗时间不算在等待里：打赢直接送到工头的房间（7453），20 秒还在这间就是打输了
waitmap 7453,20,foreman_lose
call @boss_off
goto at_foreman_won
label foreman_lose
ifmap 7453,foreman_won
call @boss_retry
ifmap 7454,at_foreman
; 被打回记录点：回去重新进工头的房间再打
goto q_doing
label foreman_won
call @boss_off
label at_foreman_won
talk 布鲁斯壮
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 600
ifitem 伐木命令书,>=,1,s_office
print 布鲁斯壮没有给伐木命令书：看聊天栏的提示（背包满了？）后重跑。
end

; ---------- 伊甸园林务局：局长柯比罗尔 ----------
label s_office
ifmap 7015,at_office_won
ifmap 7024,at_office
call go_office
ifmap 7024,at_office
ifmap 7015,s_office_bad
print 没能进到林务局（队伍里不能有人，要单人进门）：收掉分身后重跑。
end
label at_office
walkpos 16,4
call @boss_on
talk 柯比罗尔
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
; 打赢送到 7015 (16,4)；20 秒还在 7024 就是打输了
waitmap 7015,20,office_lose
call @boss_off
goto at_office_won
label office_lose
ifmap 7015,office_won
call @boss_retry
ifmap 7024,at_office
; 被打回记录点：命令书还在身上，回去重新进林务局再打
goto q_doing
label office_won
call @boss_off
label at_office_won
ifitem 伐木命令书,>=,1,office_talk
; 在林务局却没有命令书：回去重拿
goto s_foreman
label office_talk
talk 柯比罗尔
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 600
ifitem 林务局长悔过书,>=,1,s_windy_end
print 局长没有给林务局长悔过书：看聊天栏的提示（背包满了？）后重跑。
end
label s_office_bad
print 进的是没有打架的林务局：身上要带着伐木命令书才会进局长那一间，请确认命令书还在后重跑。
end

; ---------- 回渔村交悔过书 ----------
label s_windy_end
call @clone_clr_ret
call go_windy
talk 弗斯温蒂
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 600
ifquest 贪婪的林务局长,已完成,q_done
ifitem 风魔法戒指3,>=,1,ring_have
print 弗斯温蒂没有收下悔过书：看聊天栏的提示（背包满了？）后重跑。
end
label ring_have
print 弗斯温蒂没有收下悔过书：身上已经有一枚风魔法戒指3 时她不会再给新的，先把旧的放进寄放处再重跑。
end

label q_done
print 贪婪的林务局长做完了：风魔法戒指3 在背包里（弄丢了可以回渔村找弗斯温蒂补领）。
beep
end
label low_lv
print 贪婪的林务局长要 90 级以上，先练级再来。
end
label bagfull
print 背包空位不够（要空 2 格：命令书 / 悔过书、风魔法戒指3）：整理后重跑。
end
label .err.
print 走路、对话或战斗没有按预期完成：补给后原地重跑，会按任务进度接着做。
end

; ================= 路线 =================
; ---- 玛丽娜丝渔村的弗斯温蒂 (46,71) ----
label go_windy
ifmap 2000,gw_walk
qwarp 2000,70,92
waitmap 2000,10,.err.
delay 600
; gw_walk：楼层 2000 从 (70,92) 走到 (47,72)，约 23 步，6 个路径点（入口按所在位置接着走）
label gw_walk
ifpos 47,72,7,gw_walk_5
ifpos 48,72,7,gw_walk_4
ifpos 49,72,7,gw_walk_3
ifpos 50,72,7,gw_walk_2
ifpos 51,73,7,gw_walk_1
goto gw_walk_0
label gw_walk_0
walkpos 56,78
label gw_walk_1
walkpos 51,73
label gw_walk_2
walkpos 50,72
label gw_walk_3
walkpos 49,72
label gw_walk_4
walkpos 48,72
label gw_walk_5
walkpos 47,72
return

; ---- 伊甸大陆南方 (334,182)：尼克斯水城 (41,10) → 尼克斯城区一路往东 (389,52) → 伊甸大陆南方 (9,51) → (334,182) 进房间 ----
label go_south
ifmap 7453,gs_ret
ifmap 7454,gs_ret
ifmap 703,gs_703
ifmap 702,gs_702
ifmap 7200,gs_7200
qwarp 7200,104,28
waitmap 7200,10,.err.
delay 600
label gs_7200
; gs_7200_w：楼层 7200 从 (104,28) 走到 (41,11)，约 86 步，15 个路径点（入口按所在位置接着走）
label gs_7200_w
ifpos 41,11,7,gs_7200_w_14
ifpos 41,12,7,gs_7200_w_13
ifpos 41,13,7,gs_7200_w_12
ifpos 40,27,7,gs_7200_w_11
ifpos 53,31,7,gs_7200_w_10
ifpos 56,32,7,gs_7200_w_9
ifpos 57,33,7,gs_7200_w_8
ifpos 58,33,7,gs_7200_w_7
ifpos 59,33,7,gs_7200_w_6
ifpos 60,33,7,gs_7200_w_5
ifpos 60,32,7,gs_7200_w_4
ifpos 61,32,7,gs_7200_w_3
ifpos 65,33,7,gs_7200_w_2
ifpos 79,35,7,gs_7200_w_1
goto gs_7200_w_0
label gs_7200_w_0
walkpos 93,34
label gs_7200_w_1
walkpos 79,35
label gs_7200_w_2
walkpos 65,33
label gs_7200_w_3
walkpos 61,32
label gs_7200_w_4
walkpos 60,32
label gs_7200_w_5
walkpos 60,33
label gs_7200_w_6
walkpos 59,33
label gs_7200_w_7
walkpos 58,33
label gs_7200_w_8
walkpos 57,33
label gs_7200_w_9
walkpos 56,32
label gs_7200_w_10
walkpos 53,31
label gs_7200_w_11
walkpos 40,27
label gs_7200_w_12
walkpos 41,13
label gs_7200_w_13
walkpos 41,12
label gs_7200_w_14
walkpos 41,11
chmap 41,10,25,.err.
waitmap 702,10,.err.
label gs_702
heal 60
; gs_702_w：楼层 702 从 (219,226) 走到 (388,52)，约 617 步，45 个路径点（入口按所在位置接着走）
label gs_702_w
ifpos 388,52,9,gs_702_w_44
ifpos 387,53,9,gs_702_w_43
ifpos 379,61,9,gs_702_w_42
ifpos 381,77,9,gs_702_w_41
ifpos 371,89,9,gs_702_w_40
ifpos 355,100,9,gs_702_w_39
ifpos 353,109,9,gs_702_w_38
ifpos 353,110,9,gs_702_w_37
ifpos 354,111,9,gs_702_w_36
ifpos 355,111,9,gs_702_w_35
ifpos 354,115,9,gs_702_w_34
ifpos 353,131,9,gs_702_w_33
ifpos 345,147,9,gs_702_w_32
ifpos 348,163,9,gs_702_w_31
ifpos 353,179,9,gs_702_w_30
ifpos 351,195,9,gs_702_w_29
ifpos 359,211,9,gs_702_w_28
ifpos 374,227,9,gs_702_w_27
ifpos 376,243,9,gs_702_w_26
ifpos 361,247,9,gs_702_w_25
ifpos 345,233,9,gs_702_w_24
ifpos 329,217,9,gs_702_w_23
ifpos 319,201,9,gs_702_w_22
ifpos 319,185,9,gs_702_w_21
ifpos 318,169,9,gs_702_w_20
ifpos 320,153,9,gs_702_w_19
ifpos 326,137,9,gs_702_w_18
ifpos 323,121,9,gs_702_w_17
ifpos 325,105,9,gs_702_w_16
ifpos 330,89,9,gs_702_w_15
ifpos 341,73,9,gs_702_w_14
ifpos 325,66,9,gs_702_w_13
ifpos 309,81,9,gs_702_w_12
ifpos 293,97,9,gs_702_w_11
ifpos 277,111,9,gs_702_w_10
ifpos 264,111,9,gs_702_w_9
ifpos 260,98,9,gs_702_w_8
ifpos 244,114,9,gs_702_w_7
ifpos 228,130,9,gs_702_w_6
ifpos 219,146,9,gs_702_w_5
ifpos 219,162,9,gs_702_w_4
ifpos 209,178,9,gs_702_w_3
ifpos 214,194,9,gs_702_w_2
ifpos 219,210,9,gs_702_w_1
goto gs_702_w_0
label gs_702_w_0
walkpos 219,225
label gs_702_w_1
walkpos 219,210
label gs_702_w_2
walkpos 214,194
label gs_702_w_3
walkpos 209,178
label gs_702_w_4
walkpos 219,162
label gs_702_w_5
walkpos 219,146
label gs_702_w_6
walkpos 228,130
label gs_702_w_7
walkpos 244,114
label gs_702_w_8
walkpos 260,98
label gs_702_w_9
walkpos 264,111
label gs_702_w_10
walkpos 277,111
label gs_702_w_11
walkpos 293,97
label gs_702_w_12
walkpos 309,81
label gs_702_w_13
walkpos 325,66
label gs_702_w_14
walkpos 341,73
label gs_702_w_15
walkpos 330,89
label gs_702_w_16
walkpos 325,105
label gs_702_w_17
walkpos 323,121
label gs_702_w_18
walkpos 326,137
label gs_702_w_19
walkpos 320,153
label gs_702_w_20
walkpos 318,169
label gs_702_w_21
walkpos 319,185
label gs_702_w_22
walkpos 319,201
label gs_702_w_23
walkpos 329,217
label gs_702_w_24
walkpos 345,233
label gs_702_w_25
walkpos 361,247
label gs_702_w_26
walkpos 376,243
label gs_702_w_27
walkpos 374,227
label gs_702_w_28
walkpos 359,211
label gs_702_w_29
walkpos 351,195
label gs_702_w_30
walkpos 353,179
label gs_702_w_31
walkpos 348,163
label gs_702_w_32
walkpos 345,147
label gs_702_w_33
walkpos 353,131
label gs_702_w_34
walkpos 354,115
label gs_702_w_35
walkpos 355,111
label gs_702_w_36
walkpos 354,111
label gs_702_w_37
walkpos 353,110
label gs_702_w_38
walkpos 353,109
label gs_702_w_39
walkpos 355,100
label gs_702_w_40
walkpos 371,89
label gs_702_w_41
walkpos 381,77
label gs_702_w_42
walkpos 379,61
label gs_702_w_43
walkpos 387,53
label gs_702_w_44
walkpos 388,52
chmap 389,52,25,.err.
waitmap 703,10,.err.
label gs_703
heal 60
; gs_703_w：楼层 703 从 (9,51) 走到 (333,181)，约 324 步，23 个路径点（入口按所在位置接着走）
label gs_703_w
ifpos 333,181,9,gs_703_w_22
ifpos 332,180,9,gs_703_w_21
ifpos 329,178,9,gs_703_w_20
ifpos 313,168,9,gs_703_w_19
ifpos 297,156,9,gs_703_w_18
ifpos 281,144,9,gs_703_w_17
ifpos 265,136,9,gs_703_w_16
ifpos 249,125,9,gs_703_w_15
ifpos 233,110,9,gs_703_w_14
ifpos 217,94,9,gs_703_w_13
ifpos 201,78,9,gs_703_w_12
ifpos 185,67,9,gs_703_w_11
ifpos 169,51,9,gs_703_w_10
ifpos 153,35,9,gs_703_w_9
ifpos 137,19,9,gs_703_w_8
ifpos 121,13,9,gs_703_w_7
ifpos 105,15,9,gs_703_w_6
ifpos 89,16,9,gs_703_w_5
ifpos 73,22,9,gs_703_w_4
ifpos 57,29,9,gs_703_w_3
ifpos 41,20,9,gs_703_w_2
ifpos 25,36,9,gs_703_w_1
goto gs_703_w_0
label gs_703_w_0
walkpos 10,51
label gs_703_w_1
walkpos 25,36
label gs_703_w_2
walkpos 41,20
label gs_703_w_3
walkpos 57,29
label gs_703_w_4
walkpos 73,22
label gs_703_w_5
walkpos 89,16
label gs_703_w_6
walkpos 105,15
label gs_703_w_7
walkpos 121,13
label gs_703_w_8
walkpos 137,19
label gs_703_w_9
walkpos 153,35
label gs_703_w_10
walkpos 169,51
label gs_703_w_11
walkpos 185,67
label gs_703_w_12
walkpos 201,78
label gs_703_w_13
walkpos 217,94
label gs_703_w_14
walkpos 233,110
label gs_703_w_15
walkpos 249,125
label gs_703_w_16
walkpos 265,136
label gs_703_w_17
walkpos 281,144
label gs_703_w_18
walkpos 297,156
label gs_703_w_19
walkpos 313,168
label gs_703_w_20
walkpos 329,178
label gs_703_w_21
walkpos 332,180
label gs_703_w_22
walkpos 333,181
; 进房间只放单人
call @clone_clr_ret
chmap 334,182,25,.err.
delay 800
label gs_ret
return

; ---- 伊甸园林务局：(27,161) 进门（带命令书进局长要打架的那一间），只放单人 ----
label go_office
ifmap 7000,go_walk
qwarp 7000,147,154
waitmap 7000,10,.err.
delay 600
; go_walk：楼层 7000 从 (147,154) 走到 (26,162)，约 124 步，10 个路径点（入口按所在位置接着走）
label go_walk
ifpos 26,162,7,go_walk_9
ifpos 25,163,7,go_walk_8
ifpos 35,161,7,go_walk_7
ifpos 49,147,7,go_walk_6
ifpos 63,139,7,go_walk_5
ifpos 77,127,7,go_walk_4
ifpos 91,114,7,go_walk_3
ifpos 105,125,7,go_walk_2
ifpos 119,136,7,go_walk_1
goto go_walk_0
label go_walk_0
walkpos 133,141
label go_walk_1
walkpos 119,136
label go_walk_2
walkpos 105,125
label go_walk_3
walkpos 91,114
label go_walk_4
walkpos 77,127
label go_walk_5
walkpos 63,139
label go_walk_6
walkpos 49,147
label go_walk_7
walkpos 35,161
label go_walk_8
walkpos 25,163
label go_walk_9
walkpos 26,162
call @clone_clr_ret
chmap 27,161,25,.err.
delay 800
return
`,
  },
};
