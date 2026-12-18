// 4.0 任务「风城王子任务」的行动脚本（事件 114：布得耳斯、布列克、比吉斯、裘恩斯、比凯、福列克斯）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
// 路径点（walkpos）由服务端地图资料 BFS 算出（不穿过传送格）；每一段前面的 label 是断点续跑的入口。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "风城王子任务",
  // 原版接任务条件（npc/eden3/prince/buders）：90 级以上，做完成人礼、金飞、火城黑虎、风城小猪（事件 4、81、112、113）
  pre: ["风城小猪任务"],
  scripts: {
    "【4.0任务】风城王子任务 (布得耳斯→布列克→比吉斯→裘恩斯→比凯→打福列克斯→亚伊欧之铠)": `; 【4.0任务】风城王子任务（jobdaily 第 44 条，事件 114；原版事件档 npc/eden3/prince/*）
; 原版流程：亚伊欧风城 (86,134) 守卫队长送进王宫 → 老臣布得耳斯 (27,10) 给「找王子的委托书」（事件 114 进行中）
;   → 尼克斯水城 (76,68) 布列克换「布列克的信」→ 塔耳塔旅馆 (西南区 28,12 进门) 比吉斯 (24,14) 换「比吉斯的信」
;   → 弗烈顿火城武器店 (火城 47,38 进门) 裘恩斯 (16,14) 换「裘恩斯的信」→ 伊甸园 (122,135) 守卫比凯收信，送进王子的房间
;   → 房间里和福列克斯 (7,2) 对话开战（头目战，打赢被送到有王子的王宫）→ 在王宫里再和福列克斯 (24,8) 对话，领「亚伊欧之铠」（任务完成）。
; 前置：90 级以上；做完成人礼、金飞任务、火城黑虎任务、风城小猪任务。
; 需要：背包空 2 格（信、铠）；不能组队（守卫队长、比凯都只放单人，脚本会先收掉分身，进房间后再叫分身打头目）。
; 会停在：等级 / 前置没到、背包满、头目连续输。重新运行会按任务进度（任务日志 + 身上的信 + 所在楼层）接着做。
; 注意：打赢福列克斯后被送到有王子的王宫，要当场找他领铠；如果先离开王宫，守卫队长就只会送去没有王子的王宫，
;   要从布列克起把三封信重换一遍、再打一次（脚本也会这样接着做）。
label .log.
stopeo
call @trip_on
ifquest 风城王子任务,已完成,q_done
ifquest 风城王子任务,进行中,q_doing
; ---------- 还没接 ----------
check 人物等级,<,90,low_lv
ifquest 风城小猪任务,已完成,pre_ok
print 还不能做风城王子任务：要先做完金飞、火城黑虎和风城小猪任务（接任务要 90 级以上）。
end
label pre_ok
ifitem 空位,<,2,bagfull
ifmap 7401,s_buders
call @clone_clr_ret
call go_guard
talk 守卫队长
dlgauto YES,6,none
waitmap 7401,8,.err.
delay 600
label s_buders
call go_buders
talk 布得耳斯
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 600
ifquest 风城王子任务,进行中,q_doing
print 布得耳斯没有交代任务：要 90 级以上、做完金飞、火城黑虎和风城小猪任务；请看聊天栏的提示后重跑。
end

; ---------- 进行中：看所在楼层和身上的信 ----------
label q_doing
ifmap 7411,at_king
ifmap 7020,at_room
ifitem 空位,<,1,bagfull
ifitem 裘恩斯的信,>=,1,s_bekai
ifitem 比吉斯的信,>=,1,s_jones
ifitem 布列克的信,>=,1,s_begis
; 没有信（刚接任务，或者打赢后先离开了王宫）：从布列克重新换起
goto s_black

label s_black
call go_black
talk 布列克
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 布列克的信,>=,1,s_begis
print 布列克没有给信：看聊天栏的提示（背包满了？）后重跑。
end

label s_begis
call go_begis
talk 比吉斯
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 比吉斯的信,>=,1,s_jones
print 比吉斯没有给信：看聊天栏的提示（背包满了？）后重跑。
end

label s_jones
call go_jones
talk 裘恩斯
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 裘恩斯的信,>=,1,s_bekai
print 裘恩斯没有给信：看聊天栏的提示（背包满了？）后重跑。
end

; ---------- 伊甸园守卫比凯收信，送进王子的房间（不能组队）----------
label s_bekai
call @clone_clr_ret
call go_bekai
talk 比凯
dlgauto YES,6,none
waitmap 7020,8,.err.
delay 600

; ---------- 王子的房间：头目战（福列克斯，一场）----------
label at_room
call @boss_on
talk 福列克斯
waitdlg *,0,5,.err.
dlgauto YES,4,.err.
; 战斗时间不算在等待里：打赢马上送到有王子的王宫，20 秒还在房间里就是打输了
waitmap 7411,20,room_lose
call @boss_off
goto at_king
label room_lose
ifmap 7411,room_won
call @boss_retry
ifmap 7020,at_room
; 被打回记录点：信已经交出去了，从布列克起重新换信，再来一次
goto q_doing
label room_won
call @boss_off

; ---------- 有王子的王宫：当场找福列克斯领铠 ----------
label at_king
talk 福列克斯
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifquest 风城王子任务,已完成,q_done
print 福列克斯没有给亚伊欧之铠：看聊天栏的提示（背包满了？）后重跑；如果已经离开了王宫，会从布列克起重新换信。
end

label q_done
print 风城王子任务做完了：福列克斯回国继位，亚伊欧之铠在背包里。
beep
end
label low_lv
print 风城王子任务要 90 级以上，先练级再来。
end
label bagfull
print 背包空位不够（要空 2 格：信、亚伊欧之铠）：整理后重跑。
end
label .err.
print 走路、对话或战斗没有按预期完成：补给后原地重跑，会按任务进度接着做。
end

; ================= 路线 =================
; ---- 去亚伊欧风城守卫队长（ESC 快捷传送「亚伊欧风城」）----
label go_guard
ifmap 7401,gg_ret
ifmap 7400,gg_walk
qwarp 7400,68,70
waitmap 7400,10,.err.
delay 600
; gg_walk：楼层 7400 从 (68,70) 走到 (85,134)，约 112 步，8 个路径点（入口按所在位置接着走）
label gg_walk
ifpos 85,134,7,gg_walk_7
ifpos 71,126,7,gg_walk_6
ifpos 57,128,7,gg_walk_5
ifpos 43,128,7,gg_walk_4
ifpos 39,114,7,gg_walk_3
ifpos 41,100,7,gg_walk_2
ifpos 47,87,7,gg_walk_1
goto gg_walk_0
label gg_walk_0
walkpos 60,84
label gg_walk_1
walkpos 47,87
label gg_walk_2
walkpos 41,100
label gg_walk_3
walkpos 39,114
label gg_walk_4
walkpos 43,128
label gg_walk_5
walkpos 57,128
label gg_walk_6
walkpos 71,126
label gg_walk_7
walkpos 85,134
return
label gg_ret
return

; ---- 王宫里走到布得耳斯旁边 ----
label go_buders
ifmap 7401,gb_walk
print 不在王宫里，原地重跑会重新找守卫队长。
end
; gb_walk：楼层 7401 从 (25,47) 走到 (26,11)，约 36 步，3 个路径点（入口按所在位置接着走）
label gb_walk
ifpos 26,11,7,gb_walk_2
ifpos 20,19,7,gb_walk_1
goto gb_walk_0
label gb_walk_0
walkpos 20,33
label gb_walk_1
walkpos 20,19
label gb_walk_2
walkpos 26,11
return

; ---- 尼克斯水城的布列克 ----
label go_black
ifmap 7200,gk_walk
qwarp 7200,104,28
waitmap 7200,10,.err.
delay 600
; gk_walk：楼层 7200 从 (104,28) 走到 (75,69)，约 72 步，6 个路径点（入口按所在位置接着走）
label gk_walk
ifpos 75,69,7,gk_walk_5
ifpos 73,69,7,gk_walk_4
ifpos 64,58,7,gk_walk_3
ifpos 74,53,7,gk_walk_2
ifpos 80,41,7,gk_walk_1
goto gk_walk_0
label gk_walk_0
walkpos 93,34
label gk_walk_1
walkpos 80,41
label gk_walk_2
walkpos 74,53
label gk_walk_3
walkpos 64,58
label gk_walk_4
walkpos 73,69
label gk_walk_5
walkpos 75,69
return

; ---- 塔耳塔旅馆的比吉斯：塔耳塔 (0,14) → 西南区 (28,12) → 旅馆 ----
label go_begis
ifmap 7119,gs_ret
ifmap 7111,gs_sw
ifmap 7100,gs_town
qwarp 7100,15,14
waitmap 7100,10,.err.
delay 600
label gs_town
; gs_town_w：楼层 7100 从 (15,14) 走到 (1,14)，约 14 步，1 个路径点（入口按所在位置接着走）
label gs_town_w
goto gs_town_w_0
label gs_town_w_0
walkpos 1,14
chmap 0,14,25,.err.
waitmap 7111,10,.err.
heal 60
label gs_sw
; gs_sw_w：楼层 7111 从 (38,20) 走到 (27,13)，约 16 步，2 个路径点（入口按所在位置接着走）
label gs_sw_w
ifpos 27,13,7,gs_sw_w_1
goto gs_sw_w_0
label gs_sw_w_0
walkpos 26,15
label gs_sw_w_1
walkpos 27,13
chmap 28,12,25,.err.
waitmap 7119,10,.err.
label gs_ret
return

; ---- 弗烈顿火城武器店的裘恩斯：火城 (47,38) 进门 ----
label go_jones
ifmap 7304,gj_ret
ifmap 7300,gj_walk
qwarp 7300,39,48
waitmap 7300,10,.err.
delay 600
; gj_walk：楼层 7300 从 (39,48) 走到 (46,39)，约 11 步，1 个路径点（入口按所在位置接着走）
label gj_walk
goto gj_walk_0
label gj_walk_0
walkpos 46,39
chmap 47,38,25,.err.
waitmap 7304,10,.err.
label gj_ret
return

; ---- 伊甸园的比凯 ----
label go_bekai
ifmap 7000,gp_walk
qwarp 7000,147,154
waitmap 7000,10,.err.
delay 600
; gp_walk：楼层 7000 从 (147,154) 走到 (123,135)，约 24 步，2 个路径点（入口按所在位置接着走）
label gp_walk
ifpos 123,135,7,gp_walk_1
goto gp_walk_0
label gp_walk_0
walkpos 133,141
label gp_walk_1
walkpos 123,135
return
`,
  },
};
