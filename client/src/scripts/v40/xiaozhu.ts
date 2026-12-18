// 4.0 任务「风城小猪任务」的行动脚本（事件 113、121：欧弟、伊塔变身、小猪肯尔、小猪森林的比丝与莱多、练莱比到 60 级）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "风城小猪任务",
  pre: ["成人礼","金飞任务","火城黑虎任务"],
  scripts: {
    "【4.0任务】风城小猪任务 (欧弟→伊塔变身→肯尔→莱多的莱比→练到60级→交欧弟)": `; 【4.0任务】风城小猪任务（jobdaily 第 43 条「风城小猪任务」，事件 113、121；原版事件档 npc/eden3/pig/{oody,raido,bess,ken}、npc/eden3/karo/etar）
; 原版流程：人物 90 级以上、做完成人礼、金飞任务、火城黑虎任务 → 亚伊欧风城 (35,129) 进民房找小男孩欧弟 (18,11) 接任务（事件 113）
;   → 蒙达山伊塔工作室（先到蒙达村，再走蒙达山）找伊塔 (22,21) 把人变成小猪（骑着的宠物会自动下来；拿着弓、回力镖、投掷武器变不了身）
;   → 带着「不可思议的贝壳」（24H 大厅 1.82-2.0任务行商免费领）到伊甸大陆南方 (73,189) 找小猪肯尔，进小猪森林 → 比丝 (29,46) 说话（事件 121）→ 莱多 (30,46) 给 50 级的小猪莱比
;   → 把莱比练到 60 级 → 回风城民房把莱比交给欧弟，领乌力莱德（事件 113 完成，任务完成）。
; 前置：人物 90 级以上；做完成人礼、金飞任务、火城黑虎任务。背包空 2 格（贝壳 1，脱下的武器 1），宠物栏空 1 格放莱比（交出后换成乌力莱德）。不能组队。
; 变身：伊塔把人变成小猪后，一直是小猪样子，下线重登才变回来（不影响任务；做完后想马上变回去，回伊塔 (22,21) 再说一次话）。拿着弓、回力镖、投掷武器变不了身：脚本发现变身失败会把武器脱下放进背包，做完后请自己穿回。
;   「现在是不是小猪」脚本看不出来，用小纸条记着（变身后记下，去肯尔那里被拒绝就清掉再去伊塔一次）。
; 练莱比（50 → 60 级）：本机宠物只有自己打倒的敌人才有经验，所以让莱比出战、人物自己也打（人先打、莱比补刀）、不叫分身；练级点用「分级练级」里敌人 Lv48~50 的吉鲁北玛摩那斯区；
;   一场敌人超过 2 只就逃跑，莱比血低于 50% 自动防御、低于 60% 停下补血，补不上血就停。人物倒下两次就停下说明。莱比出战练级，交出去之后脚本会把你原来的出战宠换回来。
; 会停在：等级 / 前置没到、背包或宠物栏满、变身或肯尔那一步没成功（两次）、莱比倒下、人物倒下两次。
; 改过的 ASSA 开关：自动清包（整趟都关掉：脱下的武器放在背包里，开着会被清包当杂物销毁）、丢非血肉（肉全吃掉，任务道具不动）、赶路逃跑（开头记下，结束 .end. 时恢复）。
call @flags_save
set 自动清包,0
label .log.
stopeo
call @trip_on
call @clone_clr_ret
let kfail=0
dim ln,0
ifquest 风城小猪任务,已完成,q_done
ifquest 风城小猪任务,进行中,q_doing
; ---------- 还没接 ----------
check 人物等级,<,90,low_lv
ifquest 成人礼,已完成,pre1
print 还不能做风城小猪任务：要先做完成人礼。
end
label pre1
ifquest 金飞任务,已完成,pre2
print 还不能做风城小猪任务：要先做完金飞任务。
end
label pre2
ifquest 火城黑虎任务,已完成,pre3
print 还不能做风城小猪任务：要先做完火城黑虎任务（卡罗的回忆）。
end
label pre3
ifitem 空位,<,2,bagfull
ifpet 空位,<,1,petfull
call get_shell
call go_oody
ifquest 风城小猪任务,进行中,q_doing
print 欧弟没有派任务：人物要 90 级以上、做完成人礼、金飞任务和火城黑虎任务；看聊天栏提示后重跑。
end

; ---------- 进行中 ----------
label q_doing
ifpet 莱比@60+,>=,1,deliver
ifpet 莱比,>=,1,level
ifmap 7452,forest
ifitem 空位,<,1,bagfull
call get_shell
memoget pig,mp
if mp,>,0,to_ken
; ---------- 去伊塔工作室，让伊塔把人变成小猪 ----------
label to_etar
ifmap 60343,e_in
call go_hill
ifpos 85,36,5,e_door
ifpos 71,61,10,wa_in
goto wa_in
label wa_in
ifpos 79,31,8,wa1
ifpos 64,46,8,wa0
label wa_go
label wa0
walkpos 64,46
label wa1
walkpos 79,31
walkpos 85,36
label e_door
chmap 86,36,25,.err.
waitmap 60343,10,.err.
delay 600
label e_in
label e1_in
ifpos 15,21,8,e10
label e1_go
label e10
walkpos 15,21
walkpos 21,21
talk 伊塔
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 900
ifsay *远距离*,bow_off
memoset pig,1
goto to_ken
; 拿着弓、回力镖或投掷武器变不了身：把武器（装备栏第 3 格）脱下放进背包，再说一次
label bow_off
ifitem 空位,<,1,bagfull
unequip 2
delay 800
print 你拿的是远距离武器，变不了身：已经把武器脱下放进背包，做完任务后请自己穿回去。
talk 伊塔
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 900
memoset pig,1

; ---------- 去伊甸大陆南方找小猪肯尔，进小猪森林 ----------
label to_ken
ifmap 7452,forest
ifmap 703,k_703
ifmap 702,n1_in
qwarp 702,129,52
waitmap 702,10,.err.
delay 600
label n1_in
ifpos 377,65,8,n139
ifpos 381,80,8,n138
ifpos 367,90,8,n137
ifpos 352,105,8,n136
ifpos 353,120,8,n135
ifpos 351,135,8,n134
ifpos 347,150,8,n133
ifpos 347,165,8,n132
ifpos 353,180,8,n131
ifpos 351,195,8,n130
ifpos 357,210,8,n129
ifpos 371,225,8,n128
ifpos 376,240,8,n127
ifpos 363,247,8,n126
ifpos 348,235,8,n125
ifpos 333,220,8,n124
ifpos 320,205,8,n123
ifpos 319,190,8,n122
ifpos 318,175,8,n121
ifpos 321,160,8,n120
ifpos 324,145,8,n119
ifpos 323,130,8,n118
ifpos 324,115,8,n117
ifpos 327,100,8,n116
ifpos 334,85,8,n115
ifpos 336,73,8,n114
ifpos 321,68,8,n113
ifpos 306,83,8,n112
ifpos 291,98,8,n111
ifpos 276,111,8,n110
ifpos 264,109,8,n19
ifpos 259,94,8,n18
ifpos 244,79,8,n17
ifpos 229,64,8,n16
ifpos 219,56,8,n15
ifpos 204,41,8,n14
ifpos 189,40,8,n13
ifpos 174,30,8,n12
ifpos 159,32,8,n11
ifpos 144,46,8,n10
label n1_go
label n10
walkpos 144,46
label n11
walkpos 159,32
label n12
walkpos 174,30
label n13
walkpos 189,40
label n14
walkpos 204,41
label n15
walkpos 219,56
label n16
walkpos 229,64
label n17
walkpos 244,79
label n18
walkpos 259,94
label n19
walkpos 264,109
label n110
walkpos 276,111
label n111
walkpos 291,98
label n112
walkpos 306,83
label n113
walkpos 321,68
label n114
walkpos 336,73
label n115
walkpos 334,85
label n116
walkpos 327,100
label n117
walkpos 324,115
label n118
walkpos 323,130
label n119
walkpos 324,145
label n120
walkpos 321,160
label n121
walkpos 318,175
label n122
walkpos 319,190
label n123
walkpos 320,205
label n124
walkpos 333,220
label n125
walkpos 348,235
label n126
walkpos 363,247
label n127
walkpos 376,240
label n128
walkpos 371,225
label n129
walkpos 357,210
label n130
walkpos 351,195
label n131
walkpos 353,180
label n132
walkpos 347,165
label n133
walkpos 347,150
label n134
walkpos 351,135
label n135
walkpos 353,120
label n136
walkpos 352,105
label n137
walkpos 367,90
label n138
walkpos 381,80
label n139
walkpos 377,65
chmap 389,50,25,.err.
waitmap 703,10,.err.
label k_703
label n2_in
ifpos 67,184,8,n28
ifpos 53,169,8,n27
ifpos 38,154,8,n26
ifpos 35,139,8,n25
ifpos 36,124,8,n24
ifpos 33,109,8,n23
ifpos 20,94,8,n22
ifpos 20,79,8,n21
ifpos 10,64,8,n20
label n2_go
label n20
walkpos 10,64
label n21
walkpos 20,79
label n22
walkpos 20,94
label n23
walkpos 33,109
label n24
walkpos 36,124
label n25
walkpos 35,139
label n26
walkpos 38,154
label n27
walkpos 53,169
label n28
walkpos 67,184
walkpos 72,189
talk 肯尔
dlgauto YES,4,none
waitmap 7452,10,k_fail
delay 600
goto forest
; 肯尔没放行：多半不是小猪样子（下线变回原形了，或变身没成功），或身上没有不可思议的贝壳
label k_fail
inc kfail
if kfail,>,1,k_giveup
memoset pig,0
print 小猪肯尔没放行：重新去找伊塔变身一次。
goto q_doing
label k_giveup
memoset pig,0
print 小猪肯尔两次都没放行：要是小猪样子，身上还要带着「不可思议的贝壳」；拿着弓、回力镖、投掷武器变不了身，要先脱下。看聊天栏提示，整理好后重跑。
end

; ---------- 小猪森林：比丝同意、莱多交出莱比 ----------
label forest
ifpet 空位,<,1,petfull
label f1_in
ifpos 23,41,8,f10
label f1_go
label f10
walkpos 23,41
walkpos 29,47
talk 比丝
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 600
talk 莱多
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 600
ifpet 莱比,>=,1,level
print 莱多没有交出莱比：宠物栏要空 1 格；再和比丝、莱多各说一次话试试（原地重跑会接着做）。
end

; ---------- 练莱比到 60 级 ----------
label level
call @clone_clr_ret
ifpet 出战:莱比,>=,1,lv_ob
; 先记下原来出战的是哪一格，交完莱比后换回来
let ob=0
petvar bt,#1,出战
if bt,<,1,ob1
let ob=1
label ob1
petvar bt,#2,出战
if bt,<,1,ob2
let ob=2
label ob2
petvar bt,#3,出战
if bt,<,1,ob3
let ob=3
label ob3
petvar bt,#4,出战
if bt,<,1,ob4
let ob=4
label ob4
petvar bt,#5,出战
if bt,<,1,ob5
let ob=5
label ob5
memoset oldbt,ob
label lv_ob
ifmap 300,lv_in
qwarp 300,134,50
waitmap 300,8,.err.
delay 800
label lv_in
set 丢非血肉,1
set 赶路逃跑,0
set 宠物残血防御,50
set 宠物血线停遇敌,60
set 敌人上限,2
ifpet 出战:莱比,>=,1,lv_loop
chpet 莱比,1
delay 800
heal 100
label lv_loop
ifpet 莱比@60+,>=,1,lv_done
ifpet 莱比,<,1,lv_nopet
ifmap 300,lv_chk
goto lost
label lv_chk
check 战败次数,>=,2,fall
check 战宠血,<,2,pet_dead
check 战宠血%,>=,70,lv_hp
stopeo
print 莱比血不到七成了：先补血，再接着打。
heal 95
delay 1000
check 战宠血%,>=,60,lv_hp
print 补不上血（背包里的肉战后都吃掉了还不够，补血精灵的气也不够）：再打莱比会倒下，先停下来。带好补血精灵再重跑，会接着练。
beep
end
label lv_hp
heal 80
inc ln
if ln,<,10,lv_go2
let ln=0
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开
stopeo
label lv_go2
eo
delay 3000
goto lv_loop
label lv_done
stopeo
set 宠物残血防御,0
set 宠物血线停遇敌,0
set 敌人上限,0
set 赶路逃跑,1
chpet 莱比,0
delay 800
print 莱比 60 级了：回风城把他交给欧弟。

; ---------- 交莱比给欧弟 ----------
label deliver
ifpet 可交:莱比,<,1,not_giveable
call go_oody
ifquest 风城小猪任务,已完成,after_done
print 欧弟没有收下莱比：莱比要 60 级、放在宠物栏里不能设出战或骑乘，宠物栏要有空位放乌力莱德；整理后原地重跑会接着做。
end
label not_giveable
chpet 莱比,0
delay 800
ifpet 可交:莱比,<,1,not_giveable2
goto deliver
label not_giveable2
print 莱比不能交：他出战或骑乘着，脚本休息不了他，请自己把他设成休息再重跑。
end

label after_done
memoget oldbt,ob
if ob,<,1,q_done
chpet ob,1
memoset oldbt,0
goto q_done

; ---------- 24H 大厅领不可思议的贝壳（身上有就不去；贝壳一路都要带着） ----------
label get_shell
ifitem 不可思议的贝壳,>=,1,gs_ret
print 身上没有「不可思议的贝壳」：去 24H 大厅找「1.82-2.0任务行商」免费领一个。
call @hall_arrive
talk 1.82-2.0任务行商
delay 1200
buy 不可思议的贝壳,1
delay 1000
button 0
delay 500
ifitem 不可思议的贝壳,>=,1,gs_ret
print 任务行商没有给贝壳，请看聊天栏的提示（背包满了……）后再跑。
end
label gs_ret
return

; ---------- 走到蒙达山 (7352)：已在山上就直接返回；在路上哪一段就从哪一段接着走 ----------
label go_hill
ifmap 7352,gh_ret
ifmap 60301,m4_in
ifmap 60300,m3_in
ifmap 705,m2_in
ifmap 7350,m1_in
qwarp 7350,65,71
waitmap 7350,10,.err.
delay 600
label m1_in
ifpos 32,26,8,m12
ifpos 43,41,8,m11
ifpos 50,56,8,m10
label m1_go
label m10
walkpos 50,56
label m11
walkpos 43,41
label m12
walkpos 32,26
chmap 33,25,25,.err.
waitmap 705,10,.err.
label m2_in
ifpos 85,367,8,m212
ifpos 100,376,8,m211
ifpos 115,381,8,m210
ifpos 130,380,8,m29
ifpos 145,378,8,m28
ifpos 160,385,8,m27
ifpos 175,394,8,m26
ifpos 190,399,8,m25
ifpos 205,397,8,m24
ifpos 220,383,8,m23
ifpos 235,374,8,m22
ifpos 250,359,8,m21
ifpos 265,344,8,m20
label m2_go
label m20
walkpos 265,344
label m21
walkpos 250,359
label m22
walkpos 235,374
label m23
walkpos 220,383
label m24
walkpos 205,397
label m25
walkpos 190,399
label m26
walkpos 175,394
label m27
walkpos 160,385
label m28
walkpos 145,378
label m29
walkpos 130,380
label m210
walkpos 115,381
label m211
walkpos 100,376
label m212
walkpos 85,367
chmap 82,364,25,.err.
waitmap 60300,10,.err.
label m3_in
ifpos 54,12,8,m36
ifpos 39,13,8,m35
ifpos 24,7,8,m34
ifpos 9,5,8,m33
ifpos 8,20,8,m32
ifpos 23,22,7,m31
ifpos 22,30,8,m30
label m3_go
label m30
walkpos 22,30
label m31
walkpos 23,22
label m32
walkpos 8,20
label m33
walkpos 9,5
label m34
walkpos 24,7
label m35
walkpos 39,13
label m36
walkpos 54,12
chmap 55,13,25,.err.
waitmap 60301,10,.err.
label m4_in
ifpos 83,9,8,m46
ifpos 70,12,8,m45
ifpos 67,27,8,m44
ifpos 52,29,8,m43
ifpos 37,24,8,m42
ifpos 29,9,8,m41
ifpos 14,13,8,m40
label m4_go
label m40
walkpos 14,13
label m41
walkpos 29,9
label m42
walkpos 37,24
label m43
walkpos 52,29
label m44
walkpos 67,27
label m45
walkpos 70,12
label m46
walkpos 83,9
chmap 89,19,25,.err.
waitmap 7352,10,.err.
label gh_ret
return

; ---------- 回风城民房找欧弟 ----------
label go_oody
ifmap 7404,go_talk
ifmap 7400,pg_in
qwarp 7400,68,70
waitmap 7400,10,.err.
delay 600
label pg_in
ifpos 37,121,8,pg3
ifpos 40,106,8,pg2
ifpos 45,91,8,pg1
ifpos 59,85,8,pg0
label pg_go
label pg0
walkpos 59,85
label pg1
walkpos 45,91
label pg2
walkpos 40,106
label pg3
walkpos 37,121
chmap 35,129,25,.err.
waitmap 7404,10,.err.
label go_talk
talk 欧弟
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
return

label q_done
memoset pig,0
print 风城小猪任务做完了：乌力莱德在宠物栏里。你现在还是小猪样子，下线重登就变回来（想马上变回去，到蒙达山伊塔工作室找伊塔 (22,21) 说一次话）；拿过弓、回力镖的话，武器还在背包里，先穿回去（面板的自动清包开着的话，包里的武器会被当杂物清掉）。下一步可做「风城王子任务」。
end
label low_lv
print 风城小猪任务要人物 90 级以上，先练级再来。
end
label bagfull
print 背包空位不够（要空 2 格：不可思议的贝壳、脱下的武器）：整理后重跑，会接着做。
end
label petfull
print 宠物栏没有空位（要放莱比；交出莱比后还要放乌力莱德）：先把宠物寄放（ESC 随身寄放），再重跑，会接着做。
end
label lost
stopeo
set 宠物残血防御,0
set 宠物血线停遇敌,0
set 敌人上限,0
set 赶路逃跑,1
print 人物被送出了练级点（倒下被送回村，或离开了）：补给后重跑，会接着练莱比。
end
label fall
stopeo
set 宠物残血防御,0
set 宠物血线停遇敌,0
set 敌人上限,0
set 赶路逃跑,1
print 人物已经倒下两次了，练级点这样打撑不住（莱比在场上也容易倒下）：补好血、换好装备再重跑，会接着练。
beep
end
label pet_dead
stopeo
print 莱比倒下了（战斗后血只剩 1）：先把他补好血，带好补血精灵再重跑，脚本不会在他倒下后继续练。
beep
end
label lv_nopet
stopeo
print 宠物栏里没有莱比了（被寄放、交易或放生）：先领回宠物栏再重跑。
end
label .end.
call @flags_restore
end
label .err.
stopeo
set 宠物残血防御,0
set 宠物血线停遇敌,0
set 敌人上限,0
set 赶路逃跑,1
print 走路、对话、传送没有按预期完成（传不去风城、蒙达村的话，请看聊天栏的提示）：补给后原地重跑，会按任务进度接着做。
end
`,
  },
};
