// 4.0 任务「火城黑虎任务」的行动脚本（事件 112 卡罗的回忆：葳娜、查拉、萨登、卡罗、试炼洞窟四层神圣头目、十二年前的蒙达村）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "火城黑虎任务",
  pre: ["成人礼","金飞任务"],
  scripts: {
    "【4.0任务】火城黑虎任务 (葳娜缎带→查拉→萨登→卡罗结晶→试炼洞窟四片咒语→合成→再战萨登→黑虎)": `; 【4.0任务】火城黑虎任务（jobdaily 第 42 条「火城黑虎任务」，事件 112「卡罗的回忆」；原版事件档 npc/eden3/karo/{weinan,weina,chara,sardon.arg,sardonf.arg,karo,karo2,karo3,weina12,weinah,warppoint*.arg}、battle/group1 1011~1014）
; 原版流程：人物 90 级以上、做完成人礼和金飞任务 → 蒙达山山洞通道（蒙达山 (36,74) 进洞）：从洞口 (6,23) 进去找白天的葳娜 (15,15) 拿「葳娜的缎带」→ 带缎带和守在洞口的黑豹查拉 (6,24) 说话，
;   进葳娜的房间，找变了样子的葳娜 (15,15)，她请你去救卡罗（事件 112 进行中，缎带交给她）→ 蒙达山的伊塔工作室 (86,36) 和萨登 (22,21) 开战，打两回合被送到卡罗的精神结界
;   → 卡罗 (15,16) 讲故事，给「精神结晶」→ 从他身后的门 (15,14) 去十二年前的蒙达村，找十二年前的葳娜 (39,46)，她带你进试炼洞窟 → 试炼洞窟一到四层各打一只神圣头目，掉「咒语片段」1~4
;   （后一层的头目要身上有前一段才出现）→ 回试炼洞窟第一层找葳娜 (40,44) 合成「神圣驱魔咒语」→ 用精神结晶回到蒙达山 → 再进伊塔工作室，和萨登再战 → 卡罗 (21,22) 给黑虎萨格鲁（事件 112 完成，任务完成）。
;   原版查拉白天不在洞口，本服传送员没做白天晚上，所以脚本不分昼夜。
; 前置：人物 90 级以上；做完成人礼、金飞任务。背包空 6 格（缎带 1、精神结晶 1、咒语片段 4；合成后换成 1 个咒语），宠物栏空 1 格放萨格鲁。不能组队（进伊塔工作室会被拆队，开头先收分身）。
; 头目战（最后和萨登的一场）：开打前补满人和宠物的血、骑上骑宠、叫分身凑满 5 人；打输被送回记录点，脚本解散分身、照同样顺序重来（连续 10 次没打过才放弃）。
;   原版是用「神圣驱魔咒语」对萨登使用把他吓跑；脚本不代用道具，直接和他打，打赢同样被送进恢复原样的工作室。不硬保证打赢：太强的话停下说明。
; 会停在：等级 / 前置没到、背包或宠物栏满、人物倒下两次、传送不过去、头目打不过。精神结晶、咒语片段、驱魔咒语下线就会消失，途中不要下线；丢了的话脚本会从头再走这一段。
; 试炼洞窟每层开刷前补满人宠的血、骑上骑宠（不叫分身）；进精神结界后战败次数重新数。
; 阶段判断：任务日志「火城黑虎任务」、背包里的缎带 / 结晶 / 片段 / 咒语和所在楼层；断点续跑从所在位置接着走。不改 ASSA 的开关。
label .log.
stopeo
call @trip_on
call @clone_clr_ret
set 只打,0
ifquest 火城黑虎任务,已完成,q_done
ifquest 火城黑虎任务,进行中,q_doing
; ---------- 还没接 ----------
check 人物等级,<,90,low_lv
ifquest 成人礼,已完成,pre1
print 还不能做火城黑虎任务：要先做完成人礼。
end
label pre1
ifquest 金飞任务,已完成,pre2
print 还不能做火城黑虎任务：要先做完金飞任务。
end
label pre2
ifitem 空位,<,6,bagfull
ifpet 空位,<,1,petfull
ifmap 60305,night
ifmap 60302,day
ifitem 葳娜的缎带,>=,1,to_chara
; ---------- 去蒙达山山洞通道里白天的葳娜拿缎带 ----------
call go_cave
label c1_in
ifpos 5,19,8,c10
label c1_go
label c10
walkpos 5,19
chmap 6,23,25,.err.
waitmap 60302,10,.err.
label day
talk 葳娜
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 葳娜的缎带,>=,1,got_ribbon
print 白天的葳娜没给缎带：人物要 90 级以上、做完成人礼和金飞任务，背包要有空位；看聊天栏提示后重跑。
end
label got_ribbon
chmap 1,16,25,.err.
waitmap 60303,10,.err.
delay 600
; ---------- 带着缎带和查拉说话，进葳娜的房间 ----------
label to_chara
call go_cave
label c2_in
ifpos 5,19,8,c20
label c2_go
label c20
walkpos 5,19
walkpos 5,24
talk 查拉
dlgauto YES,4,none
waitmap 60305,10,.err.
delay 600
label night
talk 葳娜
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifquest 火城黑虎任务,进行中,q_doing
print 葳娜没有说出请求：看聊天栏提示后重跑（人物要 90 级以上，缎带要在身上）。
end

; ---------- 进行中 ----------
label q_doing
ifitem 神圣驱魔咒语,>=,1,finale
ifitem 咒语片段1,<,1,p_need
ifitem 咒语片段2,<,1,p_need
ifitem 咒语片段3,<,1,p_need
ifitem 咒语片段4,<,1,p_need
goto merge
label p_need
ifmap 60308,p_cave
ifmap 60309,p_cave
ifmap 60310,p_cave
ifmap 60311,p_cave
ifmap 7351,in_village
ifmap 60307,in_spirit
ifmap 60306,w_in
; ---------- 去伊塔工作室，和萨登第一次开战（打两回合被送到卡罗的精神结界） ----------
label workshop
ifitem 空位,<,2,bagfull
call go_mount
chmap 86,36,25,.err.
waitmap 60306,10,.err.
delay 600
label w_in
label s1_in
ifpos 15,21,8,s10
label s1_go
label s10
walkpos 15,21
walkpos 21,21
; 第一场只要撑过两回合就会被送进精神结界，但萨登下手很重，一个人容易被打飞（回记录点）：同样做足头目战准备
label w_fight
call @boss_on
talk 萨登
; 战斗型 NPC 多半直接开战、不弹对话框：有对话框就点是，没有也不算错
dlgauto YES,3,none
waitmap 60307,40,w_fail
delay 600
goto in_spirit
label w_fail
ifmap 60307,in_spirit
call @boss_retry
ifmap 60306,w_fight
goto q_doing

; ---------- 卡罗的精神结界：领精神结晶，从他身后的门去十二年前 ----------
label in_spirit
; 战败次数从进结界重新数：第一场萨登输掉的不算进试炼洞窟的「倒下两次」
lostreset
call @boss_off
call @clone_clr_ret
ifitem 精神结晶,>=,1,sp_door
ifitem 空位,<,1,bagfull
talk 卡罗
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 精神结晶,>=,1,sp_door
print 卡罗没给精神结晶：背包满了的话整理后重跑，原地重跑会接着做。
end
label sp_door
label k1_in
label k1_go
chmap 15,14,25,.err.
waitmap 7351,10,.err.
delay 600
label in_village
label v1_in
ifpos 47,53,8,v13
ifpos 62,64,8,v12
ifpos 77,52,8,v11
ifpos 84,37,8,v10
label v1_go
label v10
walkpos 84,37
label v11
walkpos 77,52
label v12
walkpos 62,64
label v13
walkpos 47,53
walkpos 40,46
talk 葳娜
dlgauto YES,4,none
waitmap 60308,10,.err.
delay 600
goto p_cave

; ---------- 试炼洞窟：一到四层各打一只神圣头目拿片段 ----------
label p_cave
ifitem 咒语片段1,<,1,g1
ifitem 咒语片段2,<,1,g2
ifitem 咒语片段3,<,1,g3
ifitem 咒语片段4,<,1,g4
goto merge
label g1
ifmap 60308,p1_here
ifmap 60309,gx1_u1
ifmap 60310,gx1_u2
ifmap 60311,gx1_u3
goto workshop
label gx1_u3
call up3
label gx1_u2
call u2_in
label gx1_u1
call u1_in
goto g1
label g2
ifmap 60309,p2_here
ifmap 60308,gx2_d1
ifmap 60310,gx2_u2
ifmap 60311,gx2_u3
goto workshop
label gx2_u3
call up3
label gx2_u2
call u2_in
goto g2
label gx2_d1
call d1_in
goto g2
label g3
ifmap 60310,p3_here
ifmap 60308,gx3_d1
ifmap 60309,gx3_d2
ifmap 60311,gx3_u3
goto workshop
label gx3_u3
call up3
goto g3
label gx3_d1
call d1_in
label gx3_d2
call d2_in
goto g3
label g4
ifmap 60311,p4_here
ifmap 60308,gx4_d1
ifmap 60309,gx4_d2
ifmap 60310,gx4_d3
goto workshop
label gx4_d1
call d1_in
label gx4_d2
call d2_in
label gx4_d3
call d3_in
goto g4
label p1_here
ifitem 空位,<,1,bagfull
print 试炼洞窟第 1 层：打「神圣毛宝」拿「咒语片段1」（掉率不低）
; 原地打道具的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
set 赶路逃跑,0
set 只打,神圣毛宝
set 够数停遇敌,咒语片段1,1
let fn=0
label p1_loop
ifitem 咒语片段1,>=,1,p1_ok
ifmap 60308,p1_chk
goto lost
label p1_chk
check 战败次数,>=,2,dead
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开，保证真的开着
inc fn
if fn,<,10,p1_go2
let fn=0
stopeo
label p1_go2
eo
delay 3000
goto p1_loop
label p1_ok
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 拿到「咒语片段1」了。
delay 1200
goto p_cave
label p2_here
ifitem 空位,<,1,bagfull
print 试炼洞窟第 2 层：打「神圣戈登尔顿」拿「咒语片段2」（身上要有咒语片段1，这只才会出现）
; 原地打道具的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
set 赶路逃跑,0
set 只打,神圣戈登尔顿
set 够数停遇敌,咒语片段2,1
let fn=0
label p2_loop
ifitem 咒语片段2,>=,1,p2_ok
ifmap 60309,p2_chk
goto lost
label p2_chk
check 战败次数,>=,2,dead
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开，保证真的开着
inc fn
if fn,<,10,p2_go2
let fn=0
stopeo
label p2_go2
eo
delay 3000
goto p2_loop
label p2_ok
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 拿到「咒语片段2」了。
delay 1200
goto p_cave
label p3_here
ifitem 空位,<,1,bagfull
print 试炼洞窟第 3 层：打「神圣加耶布斯」拿「咒语片段3」（身上要有咒语片段2，这只才会出现）
; 原地打道具的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
set 赶路逃跑,0
set 只打,神圣加耶布斯
set 够数停遇敌,咒语片段3,1
let fn=0
label p3_loop
ifitem 咒语片段3,>=,1,p3_ok
ifmap 60310,p3_chk
goto lost
label p3_chk
check 战败次数,>=,2,dead
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开，保证真的开着
inc fn
if fn,<,10,p3_go2
let fn=0
stopeo
label p3_go2
eo
delay 3000
goto p3_loop
label p3_ok
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 拿到「咒语片段3」了。
delay 1200
goto p_cave
label p4_here
ifitem 空位,<,1,bagfull
print 试炼洞窟第 4 层：打「神圣斑尼迪克」拿「咒语片段4」（掉率最低，要多打一阵）
; 原地打道具的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
set 赶路逃跑,0
set 只打,神圣斑尼迪克
set 够数停遇敌,咒语片段4,1
let fn=0
label p4_loop
ifitem 咒语片段4,>=,1,p4_ok
ifmap 60311,p4_chk
goto lost
label p4_chk
check 战败次数,>=,2,dead
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开，保证真的开着
inc fn
if fn,<,10,p4_go2
let fn=0
stopeo
label p4_go2
eo
delay 3000
goto p4_loop
label p4_ok
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 拿到「咒语片段4」了。
delay 1200
goto p_cave

; ---------- 楼梯：往下一层（d）、往上一层（u、up3）；从所在位置接着走 ----------
label d1_in
ifpos 9,30,8,d11
ifpos 24,42,8,d10
label d1_go
label d10
walkpos 24,42
label d11
walkpos 9,30
chmap 0,23,25,.err.
waitmap 60309,10,.err.
heal 60
return
label d2_in
ifpos 23,12,7,d22
ifpos 10,27,8,d21
ifpos 25,26,8,d20
label d2_go
label d20
walkpos 25,26
label d21
walkpos 10,27
label d22
walkpos 23,12
chmap 28,7,25,.err.
waitmap 60310,10,.err.
heal 60
return
label d3_in
ifpos 29,19,8,d31
ifpos 33,34,8,d30
label d3_go
label d30
walkpos 33,34
label d31
walkpos 29,19
chmap 40,5,25,.err.
waitmap 60311,10,.err.
heal 60
return
; 第四层的传送点就是进来的这一格：先走开一格再踩回去才会上楼
label up3
walkpos 12,31
chmap 11,31,25,.err.
waitmap 60310,10,.err.
heal 60
return
label u2_in
ifpos 34,35,8,u21
ifpos 29,20,8,u20
label u2_go
label u20
walkpos 29,20
label u21
walkpos 34,35
chmap 25,49,25,.err.
waitmap 60309,10,.err.
heal 60
return
label u1_in
ifpos 36,13,7,u12
ifpos 21,25,5,u11
ifpos 13,22,8,u10
label u1_go
label u10
walkpos 13,22
label u11
walkpos 21,25
label u12
walkpos 36,13
chmap 40,16,25,.err.
waitmap 60308,10,.err.
heal 60
return

; ---------- 四片齐了：回第一层找葳娜合成神圣驱魔咒语 ----------
label merge
ifitem 空位,<,1,bagfull
ifmap 60311,mg3
ifmap 60310,mg2
ifmap 60309,mg1
ifmap 60308,mg0
goto workshop
label mg3
call up3
label mg2
call u2_in
label mg1
call u1_in
label mg0
label u0_in
ifpos 30,43,8,u01
ifpos 15,34,8,u00
label u0_go
label u00
walkpos 15,34
label u01
walkpos 30,43
walkpos 39,44
talk 葳娜
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 神圣驱魔咒语,>=,1,finale
print 葳娜没有合成咒语：四个咒语片段都要在身上，背包要空 1 格；看聊天栏提示后重跑。
end

; ---------- 神圣驱魔咒语到手：回现实（用精神结晶）再战萨登，卡罗给萨格鲁 ----------
label finale
ifpet 空位,<,1,petfull
ifmap 60312,f_in
ifmap 60343,f_win
ifmap 60308,f_crystal
ifmap 60309,f_crystal
ifmap 60310,f_crystal
ifmap 60311,f_crystal
ifmap 7351,f_crystal
ifmap 60307,f_crystal
goto f_out
label f_crystal
ifitem 精神结晶,>=,1,f_use
print 精神结晶不在身上了（下线会消失），洞里又没有别的出口：走不出去，请求协助。
end
label f_use
useitem 精神结晶
delay 3000
waitmap 7352,15,.err.
label f_out
call go_mount
chmap 86,36,25,.err.
waitmap 60312,10,.err.
delay 600
label f_in
call @boss_on
label f1_in
ifpos 15,21,8,f10
label f1_go
label f10
walkpos 15,21
walkpos 21,21
label f_fight
talk 萨登
; 战斗型 NPC 多半直接开战、不弹对话框：有对话框就点是，没有也不算错
dlgauto YES,3,none
; 战斗时间不算在等待里：打赢马上送到恢复原样的工作室，30 秒还在原地就是打输了
waitmap 60343,30,f_lose
call @boss_off
goto f_win
label f_lose
ifmap 60343,f_won
call @boss_retry
ifmap 60312,f_in
goto q_doing
label f_won
call @boss_off
label f_win
talk 卡罗
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifquest 火城黑虎任务,已完成,q_done
print 卡罗没有给萨格鲁：宠物栏要空 1 格；整理后原地重跑会接着做。
end

; ---------- 走到蒙达山 (7352)：已在山上、在洞里就直接返回；在路上哪一段就从哪一段接着走 ----------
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

; ---------- 去蒙达山山洞通道，到洞里第一层 (60303) ----------
label go_cave
ifmap 60303,gc_ret
ifmap 60302,gc_out
ifmap 60305,gc_out
call go_hill
label m5_in
ifpos 46,84,8,m51
ifpos 61,76,8,m50
label m5_go
label m50
walkpos 61,76
label m51
walkpos 46,84
chmap 36,74,25,.err.
waitmap 60303,10,.err.
label gc_ret
return
label gc_out
chmap 1,16,25,.err.
waitmap 60303,10,.err.
return

; ---------- 走到伊塔工作室门外 (85,36)（蒙达山上；在洞里就先出洞） ----------
label go_mount
ifmap 60303,gm_x
ifmap 60302,gm_out
ifmap 60305,gm_out
call go_hill
goto gm_here
label gm_out
chmap 1,16,25,.err.
waitmap 60303,10,.err.
label gm_x
label x1_in
ifpos 3,6,8,x11
ifpos 4,21,8,x10
label x1_go
label x10
walkpos 4,21
label x11
walkpos 3,6
chmap 4,4,25,.err.
waitmap 7352,10,.err.
label gm_here
ifpos 85,36,5,gm_ret
ifpos 71,61,10,wa_in
ifpos 36,74,10,wb_in
goto wb_in
label wa_in
ifpos 79,31,8,wa1
ifpos 64,46,8,wa0
label wa_go
label wa0
walkpos 64,46
label wa1
walkpos 79,31
walkpos 85,36
label gm_ret
return
label wb_in
ifpos 70,40,8,wb3
ifpos 62,55,8,wb2
ifpos 62,70,8,wb1
ifpos 51,75,8,wb0
label wb_go
label wb0
walkpos 51,75
label wb1
walkpos 62,70
label wb2
walkpos 62,55
label wb3
walkpos 70,40
walkpos 85,36
return

label q_done
print 火城黑虎任务做完了：黑虎萨格鲁在宠物栏里。下一步可做「风城小猪任务」（人物 90 级以上）或「水城顽皮公主」。
end
label low_lv
print 火城黑虎任务要人物 90 级以上，先练级再来。
end
label bagfull
print 背包空位不够（要空 6 格：缎带 1、精神结晶 1、咒语片段 4；合成后换成 1 个咒语）：整理后重跑，会接着做。
end
label petfull
print 宠物栏没有空位（最后卡罗要送一只黑虎萨格鲁）：先把宠物寄放（ESC 随身寄放），再重跑，会接着做。
end
label lost
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 人物被送出了试炼洞窟（倒下被送回村，或离开了这一层）：补给后重跑，会接着做；精神结晶若已消失，脚本会从头再走一遍卡罗的精神结界。
end
label dead
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 人物已经倒下两次了，试炼洞窟里的怪这样打不过：带上战宠、补好血、练强一点再来。重跑会接着做。
beep
end
label .err.
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 走路、对话、传送或战斗没有按预期完成（传不去蒙达村的话，请看聊天栏的提示）：补给后原地重跑，会按任务进度接着做。
end
`,
  },
};
