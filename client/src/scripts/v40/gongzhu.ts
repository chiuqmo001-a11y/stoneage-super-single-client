// 4.0 任务「水城顽皮公主」的行动脚本（事件 124、116：女王娜丽斯、奶妈多莉、公主伊蕾丝、蒙达山伊塔工作室的吉德、水精灵阿葵丽雅）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
// 路径点（walkpos）由服务端地图资料 BFS 算出（不穿过传送格）；每一段前面的 label 是断点续跑的入口。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "水城顽皮公主",
  // 原版接任务条件（npc/eden3/princess/naris）：90 级以上，做完成人礼、金飞、火城黑虎（事件 4、81、112）
  pre: ["火城黑虎任务"],
  scripts: {
    "【4.0任务】水城顽皮公主 (女王→奶妈领伊蕾丝→练到50级→蒙达山吉德→水灵神殿阿葵丽雅)": `; 【4.0任务】水城顽皮公主（jobdaily 第 46 条，事件 124、116；原版事件档 npc/eden3/princess/*、npc/eden3/karo/kidd）
; 原版流程：尼克斯水城 (100,22) 进尼克斯王宫 → 女王娜丽斯 (45,18) 请你找吉德王子（事件 124 进行中）
;   → 王宫东边的奶妈多莉 (24,5) 第一次说话（事件 116 进行中），再说一次，领 1 级「伊蕾丝」（公主，宠物）
;   → 把伊蕾丝练到 50 级（原版靠自己带她练）→ 蒙达山伊塔工作室（山上 (86,36) 进门，只放单人）找吉德 (23,23)，交出 50 级以上的伊蕾丝（事件 116 完成，任务完成）
;   → 尼克斯水城 (78,19) 进水灵神殿，踩 (15,13) 进水精灵洞窟，找水精灵阿葵丽雅 (13,11) 领「水魔法戒指3」（弄丢了可以再来领）。
; 前置：90 级以上；做完成人礼、金飞任务、火城黑虎任务（吉德在伊塔工作室，要做完黑虎才进得去）。
; 需要：宠物栏空 1 格（伊蕾丝）、背包空 1 格（水魔法戒指3）；进伊塔工作室只放单人。
; 练级：脚本先收起分身队（伊蕾丝要自己打倒敌人才有经验），让伊蕾丝出战（原来出战的宠物先记下，交出伊蕾丝后换回来），照她的等级换 ESC 快捷传送的练级点原地遇敌（萨伊那斯新手区 → 柯奥山小洞窟 → 阿布洞窟 B1 / B6 → 奇努伊海主人区 → 吉鲁北玛摩那斯区），练到 50 级；
;   被打回记录点就回练级点接着练；人物倒下两次就停下。练级这一段会开「丢非血肉」「自动清包」免得背包被掉落塞满（自动清包会销毁没有保留词的东西），练到 50 级就关掉，结束时恢复原来的设定。要让伊蕾丝一直活着，身上要有补血精灵（新手滋润铠）或带肉。
; 交宠：伊蕾丝是任务宠，只交这一只，交出去就没有了（出战、骑乘中的不会交，脚本会让她休息）。身上本来就有一只 50 级以上的伊蕾丝（不是这次脚本练的）时，会先停下问你。
;   不想每次确认，把下面 let 交宠=问我 的「问我」改成「直接交」。
; 阿葵丽雅的路线要路过蒙达山以外的地方：山路很长（蒙达村 → 伊甸大陆东方 → 地下通路 → 海底通道 → 蒙达山），路上遇敌直接逃跑。
; 会停在：等级 / 前置没到、宠物栏 / 背包满、伊蕾丝不见了、人物连倒两次。重新运行会按任务进度（任务日志 + 伊蕾丝的等级 + 所在楼层）接着做。
let 交宠=问我
call @flags_save
dim lv_n,0
dim area,0
dim amap,0
dim leveled,0
dim nurse_n,0
label .log.
stopeo
call @trip_on
ifquest 水城顽皮公主,已完成,q_done
ifquest 水城顽皮公主,进行中,q_doing
; ---------- 还没接 ----------
check 人物等级,<,90,low_lv
ifquest 火城黑虎任务,已完成,pre_ok
print 还不能做水城顽皮公主：要先做完金飞和火城黑虎任务（接任务要 90 级以上）。
end
label pre_ok
ifpet 空位,<,1,petfull
ifitem 空位,<,1,bagfull
call go_queen
call go_naris
talk 娜丽斯
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 600
ifquest 水城顽皮公主,进行中,q_doing
print 女王没有交代任务：要 90 级以上、做完金飞和火城黑虎任务；请看聊天栏的提示后重跑。
end

; ---------- 进行中：看公主在不在身上、几级 ----------
label q_doing
ifpet 伊蕾丝@50+,>=,1,s_hand
ifpet 伊蕾丝,>=,1,s_level
; 身上没有公主：回王宫找奶妈（第一次说话、再说一次才给）
ifpet 空位,<,1,petfull
call go_queen
call go_nurse
let nurse_n=0
label nurse_loop
inc nurse_n
if nurse_n,>,3,nurse_fail
talk 多莉
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 800
ifpet 伊蕾丝,>=,1,s_level
goto nurse_loop
label nurse_fail
print 多莉没有把公主交给你：宠物栏要留空位；如果公主已经被放生或交出去了，就拿不回来了。
end

; ---------- 把伊蕾丝练到 50 级 ----------
label s_level
call @clone_clr_ret
ifpet 出战:伊蕾丝,>=,1,lv_ob
; 先记下原来出战的是哪一格，交完伊蕾丝后换回来
let gob=0
petvar bt,#1,出战
if bt,<,1,gob1
let gob=1
label gob1
petvar bt,#2,出战
if bt,<,1,gob2
let gob=2
label gob2
petvar bt,#3,出战
if bt,<,1,gob3
let gob=3
label gob3
petvar bt,#4,出战
if bt,<,1,gob4
let gob=4
label gob4
petvar bt,#5,出战
if bt,<,1,gob5
let gob=5
label gob5
memoset oldbt_gz,gob
label lv_ob
set 赶路逃跑,0
set 自动清包,1
set 丢非血肉,1
label lv_loop
check 战败次数,>=,2,lv_dead
ifpet 伊蕾丝,<,1,lost_pet
ifpet 伊蕾丝@50+,>=,1,lv_done
iffight lv_wait
; 被打回记录点（或离开了练级点）：回去接着练；再倒下一次就由上面的「倒下两次」停下
if area,=,0,lv_sel
ifmap amap,lv_sel
print 人物被送出了练级点：回练级点接着练。
let area=0
label lv_sel
ifpet 伊蕾丝@48+,>=,1,lv_a6
ifpet 伊蕾丝@38+,>=,1,lv_a5
ifpet 伊蕾丝@28+,>=,1,lv_a4
ifpet 伊蕾丝@20+,>=,1,lv_a3
ifpet 伊蕾丝@10+,>=,1,lv_a2
if area,=,1,lv_fight
stopeo
qwarp 100,470,340
waitmap 100,10,.err.
let area=1
let amap=100
goto lv_fight
label lv_a2
if area,=,2,lv_fight
stopeo
qwarp 11001,23,30
waitmap 11001,10,.err.
let area=2
let amap=11001
goto lv_fight
label lv_a3
if area,=,3,lv_fight
stopeo
qwarp 10001,21,21
waitmap 10001,10,.err.
let area=3
let amap=10001
goto lv_fight
label lv_a4
if area,=,4,lv_fight
stopeo
qwarp 10006,25,50
waitmap 10006,10,.err.
let area=4
let amap=10006
goto lv_fight
label lv_a5
if area,=,5,lv_fight
stopeo
qwarp 31401,48,30
waitmap 31401,10,.err.
let area=5
let amap=31401
goto lv_fight
label lv_a6
if area,=,6,lv_fight
stopeo
qwarp 300,134,50
waitmap 300,10,.err.
let area=6
let amap=300
label lv_fight
ifpet 出战:伊蕾丝,>=,1,lv_has
chpet 伊蕾丝
label lv_has
; 人宠补到 70%：公主倒下了就没有经验
heal 70
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，脚本还以为开着：每隔十轮先关一次再开，保证真的开着
inc lv_n
if lv_n,<,10,lv_go
let lv_n=0
stopeo
label lv_go
eo
delay 3000
goto lv_loop
label lv_wait
delay 2000
goto lv_loop
label lv_done
stopeo
let leveled=1
set 赶路逃跑,1
print 伊蕾丝练到 50 级了：去蒙达山找吉德。
label s_hand

; ---------- 50 级的伊蕾丝：交给蒙达山伊塔工作室的吉德（只放单人）----------
set 赶路逃跑,1
set 自动清包,0
ifpet 可交:伊蕾丝,>=,1,hand_chk
; 伊蕾丝在出战 / 骑乘：先让她休息
chpet 伊蕾丝,0
delay 800
label hand_chk
if leveled,=,1,hand_go
if 交宠,=,直接交|1,hand_go
pause 要把 50 级的伊蕾丝（公主）交给吉德（交了就没有了；出战、骑乘中的不会交，不想交的先寄放）：确认就点续跑，不要就停止脚本。
ifpet 伊蕾丝@50+,<,1,.err.
label hand_go
call @clone_clr_ret
call go_monda
talk 吉德
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 800
ifquest 水城顽皮公主,已完成,q_ring
print 吉德没有收下伊蕾丝：要 50 级以上，并且不在出战 / 骑乘；看聊天栏的提示后重跑。
end

; ---------- 交完了：去水灵神殿领水魔法戒指3 ----------
label q_ring
; 伊蕾丝交走了：把练级前出战的那只换回来
memoget oldbt_gz,gob
if gob,<,1,q_ring1
chpet gob,1
delay 800
memoset oldbt_gz,0
label q_ring1
ifitem 水魔法戒指3,>=,1,q_ok
ifitem 空位,<,1,bagfull
call go_aqua
talk 阿葵丽雅
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 800
ifitem 水魔法戒指3,>=,1,q_ok
print 阿葵丽雅没有给水魔法戒指3：看聊天栏的提示（背包满了？）后重跑。
end

label q_done
goto q_ring
label q_ok
print 水城顽皮公主做完了：伊蕾丝留在吉德身边，水魔法戒指3 在背包里。
beep
end
label lost_pet
stopeo
print 身上没有伊蕾丝了（放生、交出或弄丢）：任务还没完成就不会再给，只能原地重跑看看，或请先到寄放处找找。
end
label lv_dead
stopeo
set 赶路逃跑,1
print 人物已经倒下两次了，练级区打不过：带上补血精灵、练强一点再来。重跑会接着练。
beep
end
label low_lv
print 水城顽皮公主要 90 级以上，先练级再来。
end
label petfull
print 宠物栏没有空位（要空 1 格放伊蕾丝）：用 ESC 随身寄放整理后重跑。
end
label bagfull
print 背包空位不够（要空 1 格放水魔法戒指3）：整理后重跑。
end
; 脚本结束（跑完、打输放弃、出错结束都算；手动按停止不算）：把脚本改过的 ASSA 开关恢复成开跑时的设定
label .end.
call @flags_restore
end
label .err.
print 走路、对话或战斗没有按预期完成：补给后原地重跑，会按任务进度接着做。
end

; ================= 路线 =================
; ---- 尼克斯王宫：水城 (100,22) 进门，奶妈和女王都在里面 ----
label go_queen
ifmap 7215,gq_ret
ifmap 7200,gq_walk
qwarp 7200,104,28
waitmap 7200,10,.err.
delay 600
; gq_walk：楼层 7200 从 (104,28) 走到 (100,23)，约 6 步，2 个路径点（入口按所在位置接着走）
label gq_walk
ifpos 100,23,7,gq_walk_1
goto gq_walk_0
label gq_walk_0
walkpos 100,24
label gq_walk_1
walkpos 100,23
chmap 100,22,25,.err.
waitmap 7215,10,.err.
delay 400
label gq_ret
return
label go_naris
; gn_walk：楼层 7215 从 (24,47) 走到 (44,17)，约 40 步，3 个路径点（入口按所在位置接着走）
label gn_walk
ifpos 44,17,7,gn_walk_2
ifpos 33,19,7,gn_walk_1
goto gn_walk_0
label gn_walk_0
walkpos 22,33
label gn_walk_1
walkpos 33,19
label gn_walk_2
walkpos 44,17
return
label go_nurse
; gd_walk：楼层 7215 从 (24,47) 走到 (23,6)，约 41 步，3 个路径点（入口按所在位置接着走）
label gd_walk
ifpos 23,6,7,gd_walk_2
ifpos 18,19,7,gd_walk_1
goto gd_walk_0
label gd_walk_0
walkpos 17,33
label gd_walk_1
walkpos 18,19
label gd_walk_2
walkpos 23,6
return

; ---- 蒙达山伊塔工作室：蒙达村 (33,25) → 伊甸大陆东方 (82,364) → 地下通路 (55,13) → 海底通道 (89,19) → 蒙达山 (86,36) 进门 ----
label go_monda
ifmap 60343,gm_in
ifmap 7352,gm_7352
ifmap 60301,gm_60301
ifmap 60300,gm_60300
ifmap 705,gm_705
ifmap 7350,gm_7350
qwarp 7350,65,71
waitmap 7350,10,.err.
delay 600
label gm_7350
; gm_7350_w：楼层 7350 从 (65,71) 走到 (33,26)，约 46 步，6 个路径点（入口按所在位置接着走）
label gm_7350_w
ifpos 33,26,7,gm_7350_w_5
ifpos 32,27,7,gm_7350_w_4
ifpos 33,30,7,gm_7350_w_3
ifpos 43,44,7,gm_7350_w_2
ifpos 53,58,7,gm_7350_w_1
goto gm_7350_w_0
label gm_7350_w_0
walkpos 61,68
label gm_7350_w_1
walkpos 53,58
label gm_7350_w_2
walkpos 43,44
label gm_7350_w_3
walkpos 33,30
label gm_7350_w_4
walkpos 32,27
label gm_7350_w_5
walkpos 33,26
chmap 33,25,25,.err.
waitmap 705,10,.err.
label gm_705
heal 60
; gm_705_w：楼层 705 从 (280,338) 走到 (83,364)，约 197 步，16 个路径点（入口按所在位置接着走）
label gm_705_w
ifpos 83,364,7,gm_705_w_15
ifpos 84,364,7,gm_705_w_14
ifpos 98,357,7,gm_705_w_13
ifpos 112,343,7,gm_705_w_12
ifpos 126,329,7,gm_705_w_11
ifpos 140,316,7,gm_705_w_10
ifpos 154,316,7,gm_705_w_9
ifpos 168,316,7,gm_705_w_8
ifpos 182,304,7,gm_705_w_7
ifpos 196,290,7,gm_705_w_6
ifpos 210,276,7,gm_705_w_5
ifpos 224,282,7,gm_705_w_4
ifpos 238,296,7,gm_705_w_3
ifpos 252,310,7,gm_705_w_2
ifpos 266,324,7,gm_705_w_1
goto gm_705_w_0
label gm_705_w_0
walkpos 279,337
label gm_705_w_1
walkpos 266,324
label gm_705_w_2
walkpos 252,310
label gm_705_w_3
walkpos 238,296
label gm_705_w_4
walkpos 224,282
label gm_705_w_5
walkpos 210,276
label gm_705_w_6
walkpos 196,290
label gm_705_w_7
walkpos 182,304
label gm_705_w_8
walkpos 168,316
label gm_705_w_9
walkpos 154,316
label gm_705_w_10
walkpos 140,316
label gm_705_w_11
walkpos 126,329
label gm_705_w_12
walkpos 112,343
label gm_705_w_13
walkpos 98,357
label gm_705_w_14
walkpos 84,364
label gm_705_w_15
walkpos 83,364
chmap 82,364,25,.err.
waitmap 60300,10,.err.
label gm_60300
; gm_60300_w：楼层 60300 从 (7,29) 走到 (54,12)，约 111 步，11 个路径点（入口按所在位置接着走）
label gm_60300_w
ifpos 54,12,7,gm_60300_w_10
ifpos 53,13,7,gm_60300_w_9
ifpos 41,13,7,gm_60300_w_8
ifpos 28,10,7,gm_60300_w_7
ifpos 14,4,7,gm_60300_w_6
ifpos 5,13,7,gm_60300_w_5
ifpos 14,20,7,gm_60300_w_4
ifpos 28,22,7,gm_60300_w_3
ifpos 21,30,7,gm_60300_w_2
ifpos 9,29,7,gm_60300_w_1
goto gm_60300_w_0
label gm_60300_w_0
walkpos 8,29
label gm_60300_w_1
walkpos 9,29
label gm_60300_w_2
walkpos 21,30
label gm_60300_w_3
walkpos 28,22
label gm_60300_w_4
walkpos 14,20
label gm_60300_w_5
walkpos 5,13
label gm_60300_w_6
walkpos 14,4
label gm_60300_w_7
walkpos 28,10
label gm_60300_w_8
walkpos 41,13
label gm_60300_w_9
walkpos 53,13
label gm_60300_w_10
walkpos 54,12
chmap 55,13,25,.err.
waitmap 60301,10,.err.
label gm_60301
; gm_60301_w：楼层 60301 从 (0,4) 走到 (88,19)，约 130 步，13 个路径点（入口按所在位置接着走）
label gm_60301_w
ifpos 88,19,7,gm_60301_w_12
ifpos 87,19,7,gm_60301_w_11
ifpos 84,18,7,gm_60301_w_10
ifpos 81,4,7,gm_60301_w_9
ifpos 70,13,7,gm_60301_w_8
ifpos 68,27,7,gm_60301_w_7
ifpos 54,29,7,gm_60301_w_6
ifpos 40,27,7,gm_60301_w_5
ifpos 34,15,7,gm_60301_w_4
ifpos 23,11,7,gm_60301_w_3
ifpos 10,12,7,gm_60301_w_2
ifpos 2,5,7,gm_60301_w_1
goto gm_60301_w_0
label gm_60301_w_0
walkpos 1,4
label gm_60301_w_1
walkpos 2,5
label gm_60301_w_2
walkpos 10,12
label gm_60301_w_3
walkpos 23,11
label gm_60301_w_4
walkpos 34,15
label gm_60301_w_5
walkpos 40,27
label gm_60301_w_6
walkpos 54,29
label gm_60301_w_7
walkpos 68,27
label gm_60301_w_8
walkpos 70,13
label gm_60301_w_9
walkpos 81,4
label gm_60301_w_10
walkpos 84,18
label gm_60301_w_11
walkpos 87,19
label gm_60301_w_12
walkpos 88,19
chmap 89,19,25,.err.
waitmap 7352,10,.err.
label gm_7352
; gm_7352_w：楼层 7352 从 (71,61) 走到 (85,35)，约 37 步，6 个路径点（入口按所在位置接着走）
label gm_7352_w
ifpos 85,35,7,gm_7352_w_5
ifpos 84,34,7,gm_7352_w_4
ifpos 76,33,7,gm_7352_w_3
ifpos 62,47,7,gm_7352_w_2
ifpos 69,59,7,gm_7352_w_1
goto gm_7352_w_0
label gm_7352_w_0
walkpos 70,60
label gm_7352_w_1
walkpos 69,59
label gm_7352_w_2
walkpos 62,47
label gm_7352_w_3
walkpos 76,33
label gm_7352_w_4
walkpos 84,34
label gm_7352_w_5
walkpos 85,35
call @clone_clr_ret
chmap 86,36,25,.err.
waitmap 60343,10,.err.
delay 600
label gm_in
walkpos 22,23
return

; ---- 尼克斯水灵神殿：水城 (78,19) 进门 → 神殿里踩 (15,13) → 水精灵洞窟找阿葵丽雅 ----
label go_aqua
ifmap 60215,ga_60215
ifmap 7217,ga_7217
ifmap 7200,ga_7200
qwarp 7200,104,28
waitmap 7200,10,.err.
delay 600
label ga_7200
; ga_7200_w：楼层 7200 从 (104,28) 走到 (78,20)，约 28 步，5 个路径点（入口按所在位置接着走）
label ga_7200_w
ifpos 78,20,7,ga_7200_w_4
ifpos 79,20,7,ga_7200_w_3
ifpos 80,20,7,ga_7200_w_2
ifpos 81,19,7,ga_7200_w_1
goto ga_7200_w_0
label ga_7200_w_0
walkpos 90,23
label ga_7200_w_1
walkpos 81,19
label ga_7200_w_2
walkpos 80,20
label ga_7200_w_3
walkpos 79,20
label ga_7200_w_4
walkpos 78,20
chmap 78,19,25,.err.
waitmap 7217,10,.err.
label ga_7217
; ga_7217_w：楼层 7217 从 (15,29) 走到 (14,13)，约 18 步，5 个路径点（入口按所在位置接着走）
label ga_7217_w
ifpos 14,13,7,ga_7217_w_4
ifpos 13,12,7,ga_7217_w_3
ifpos 10,15,7,ga_7217_w_2
ifpos 14,27,7,ga_7217_w_1
goto ga_7217_w_0
label ga_7217_w_0
walkpos 15,28
label ga_7217_w_1
walkpos 14,27
label ga_7217_w_2
walkpos 10,15
label ga_7217_w_3
walkpos 13,12
label ga_7217_w_4
walkpos 14,13
chmap 15,13,25,.err.
waitmap 60215,10,.err.
delay 600
label ga_60215
; ga_60215_w：楼层 60215 从 (29,28) 走到 (12,12)，约 21 步，4 个路径点（入口按所在位置接着走）
label ga_60215_w
ifpos 12,12,7,ga_60215_w_3
ifpos 17,17,7,ga_60215_w_2
ifpos 27,27,7,ga_60215_w_1
goto ga_60215_w_0
label ga_60215_w_0
walkpos 28,28
label ga_60215_w_1
walkpos 27,27
label ga_60215_w_2
walkpos 17,17
label ga_60215_w_3
walkpos 12,12
return
`,
  },
};
