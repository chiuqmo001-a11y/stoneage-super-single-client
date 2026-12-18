// 3.0 任务「金飞任务」的行动脚本（事件 81：霍特雷敦、PC团老大、飞龙总教练布鲁斯）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
// 路径点（walkpos）由服务端地图资料 BFS 算出（不穿过传送格）；每一段前面的 label 是断点续跑的入口。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "金飞任务",
  scripts: {
    "【3.0任务】金飞任务 (推荐函→霍特雷敦→抓飞龙→金刚阵→PC团老大→布鲁斯)": `; 【3.0任务】金飞任务（jobdaily 第 32 条「金飞任务」，事件 81；原版事件档 npc/add80/eden1/init/eden81_*）
; 原版流程：24H 大厅 3.0任务行商用 10 声望买「打工少年的推荐函」→ 波拉岛 (501,649) 霍特雷敦助手放行 → 训练师的住所里霍特雷敦 (30,24) 收推荐函，给「捕捉飞龙证明书」
;   → 抓帖拉格恩 / 洛卡伦恩 / 加宝格恩 / 朵拉比斯其中一只（等级不限）→ 交给霍特雷敦，接下任务（他的布兰恩002 被 PC团盗贼抢走了）
;   → 从波拉岛 (599,469) 进水坝遗迹（5570→5575 六层）→ 波拉山谷 5576 的「PC团盗贼金刚阵」（三列盗贼，一次只能一个人进，打赢随机传送，
;     只有第三列赢了才有机会被送进 5582）→ 5582 里的 PC团老大 (58,19)（头目战，打赢送到 5580）→ 再和他对话拿「PC团老大悔过书」
;   → 回霍特雷敦 (30,24) 换「飞龙研究报告」（任务完成）→ 伊甸园 (112,62) 进伊甸训练所，飞龙总教练布鲁斯 (14,4) 收报告与悔过书，给 20 万石币和亚伊欧骑乘证明。
; 前置：声望 10 以上（推荐函 10 声望）。
; 需要：背包空位 3 格（证明书 + 悔过书 + 报告 + 骑乘证明不会同时占满）、宠物栏空 1 格（抓飞龙）、人物 35 级以上并有 15520 石币（身上没有抓宠棍棒才要）；打得过 Lv60–82 的 PC团盗贼与飞龙；金刚阵一次只能一个人进，脚本会先收掉分身。
; 抓飞龙（Lv80–82，满血抓不到）：开跑检查身上有没有「贝诺美斯Lv4棍棒」（攻 +27、猛毒的精灵 Lv4 单体不耗气，装备要 35 级），没有就先去 24H 大厅初级军需官买（15520 石币）；
;   抓之前下骑、骑宠改成出战宠并防御、换上棍棒、捉宠方案用「磨血加放毒」，开 ASSA 抓宠相关开关（抓非1级宠、猛毒抓宠、自动抓宠、抓一只、锁定宠名）；抓完把武器、出战宠、骑乘和这些设定全部换回。
; 交飞龙：交出去就没了；脚本刚抓到的那只直接交，身上本来就有的飞龙默认先停下来问你（出战中、骑乘中的不会交，不想交的先寄放）；
;   不想每次确认，把下面 let 交宠=问我 的「问我」改成「直接交」。
; 会停在：前置不够（没买到推荐函等）、背包 / 宠物栏满、头目连续输、抓飞龙太久抓不到。重新运行会按任务进度接着做。
let 交宠=问我
call @flags_save
dim t,0
dim caught,0
dim fights,0
dim resume,0
label .log.
stopeo
call @trip_on
ifquest 金飞任务,已完成,q_done
ifquest 金飞任务,进行中,q_doing
; ---------- 还没接 ----------
; 要抓飞龙（宠物栏里没有可交的）就先备好抓宠棍棒：没有会去初级军需官买，买好接着往下跑
ifpet 可交:帖拉格恩,>=,1,s_ck
ifpet 可交:洛卡伦恩,>=,1,s_ck
ifpet 可交:加宝格恩,>=,1,s_ck
ifpet 可交:朵拉比斯,>=,1,s_ck
call @stick_check
label s_ck
ifitem 捕捉飞龙证明书,>=,1,s_cert
ifitem 打工少年的推荐函,>=,1,s_letter
ifitem 空位,<,3,bagfull
call @hall_arrive
talk 3.0任务行商
delay 1200
buy 打工少年的推荐函,1
delay 1000
button 0
delay 600
ifitem 打工少年的推荐函,>=,1,s_letter
print 没买到打工少年的推荐函：要 10 声望；请看聊天栏的提示（声望不够、背包满）后重跑。
end

; ---------- 有推荐函：去波拉岛找霍特雷敦助手进训练师的住所，换捕捉飞龙证明书 ----------
label s_letter
call go_helper
call talk_hot
ifitem 捕捉飞龙证明书,>=,1,s_cert
goto .err.

; ---------- 有证明书：要有飞龙才能接任务 ----------
label s_cert
ifpet 可交:帖拉格恩,>=,1,s_give
ifpet 可交:洛卡伦恩,>=,1,s_give
ifpet 可交:加宝格恩,>=,1,s_give
ifpet 可交:朵拉比斯,>=,1,s_give
goto s_catch

label s_give
call go_helper
if caught,=,1,s_give_do
if 交宠,=,直接交|1,s_give_do
pause 要把一只飞龙（帖拉格恩 / 洛卡伦恩 / 加宝格恩 / 朵拉比斯）交给霍特雷敦接任务（交了就没了；出战中、骑乘中的不会交，不想交的先寄放）
; 暂停时可能动过宠物：再确认一次可交的飞龙还在
ifpet 可交:帖拉格恩,>=,1,s_give_do
ifpet 可交:洛卡伦恩,>=,1,s_give_do
ifpet 可交:加宝格恩,>=,1,s_give_do
ifpet 可交:朵拉比斯,>=,1,s_give_do
goto s_catch
label s_give_do
call talk_hot
ifquest 金飞任务,进行中,q_doing
print 没能把飞龙交给霍特雷敦：请看聊天栏提示（飞龙是出战或骑乘中的？）后重跑。
end

; ---------- 抓飞龙：吉鲁岛门的洞窟地下 1 楼 (22,39)-(39,55) 有 Lv80–82 的帖拉格恩、加宝格恩 ----------
label s_catch
ifpet 空位,<,1,petfull
check 队伍人数,<,2,pc_ok1
call @clone_clr_ret
label pc_ok1
print 去吉鲁岛门的洞窟抓飞龙（到了先下骑、换抓宠棍棒，放毒磨血再抓；抓到帖拉格恩或加宝格恩就行）……
ifmap 30701,c_in30701
qwarp 300,134,50
waitmap 300,8,.err.
delay 600
label c1_in
ifpos 118,169,6,c18
ifpos 115,156,6,c17
ifpos 128,143,6,c16
ifpos 141,131,6,c15
ifpos 155,118,6,c14
ifpos 169,104,6,c13
ifpos 173,90,6,c12
ifpos 161,76,6,c11
ifpos 148,62,6,c10
ifpos 134,50,4,c10
goto c10
label c10
walkpos 148,62
label c11
walkpos 161,76
label c12
walkpos 173,90
label c13
walkpos 169,104
label c14
walkpos 155,118
label c15
walkpos 141,131
label c16
walkpos 128,143
label c17
walkpos 115,156
label c18
walkpos 118,169
chmap 122,170,15,.err.
waitmap 30701,8,.err.
label c_in30701
heal 60
label c2_in
ifpos 30,47,6,c23
ifpos 30,35,6,c22
ifpos 18,25,6,c21
ifpos 13,18,6,c20
ifpos 14,6,4,c20
goto c20
label c20
walkpos 13,18
label c21
walkpos 18,25
label c22
walkpos 30,35
label c23
walkpos 30,47
; 下骑、骑宠出战防御、换棍棒、捉宠方案 1（重复进来也没事）；抓完在 c_off 换回
call @cap_prep
lockpet 帖拉格恩,加宝格恩
set 抓非1级宠,1
set 猛毒抓宠,1
set 抓一只,1
set 自动抓宠,1
set 赶路逃跑,0
heal 80
let t=0
eo
label c_wait
ifpet 可交:帖拉格恩,>=,1,c_ok
ifpet 可交:加宝格恩,>=,1,c_ok
ifpet 空位,<,1,c_full
inc t
if t,>,1800,c_slow
check 原地遇敌,=,0,c_re
delay 1000
goto c_wait
; 原地遇敌被 ASSA 的安全设置停了（人物血少、出战宠倒下）：补血后接着抓，补不起来就停下
label c_re
inc resume
if resume,>,8,c_paused
stopeo
heal 80
delay 1500
eo
goto c_wait
label c_full
call c_off
goto petfull
label c_slow
call c_off
print 抓了很久还没抓到帖拉格恩或加宝格恩：看看人物 / 宠物状态、棍棒的毒有没有放上后重跑，会接着抓。
end
label c_paused
call c_off
print 原地遇敌一直被 ASSA 的安全设置停掉（人物血少、出战宠倒下）：补给后重跑会接着抓。
end
label c_ok
call c_off
let caught=1
print 抓到飞龙了，送去给霍特雷敦。
goto s_give
label c_off
stopeo
set 自动抓宠,0
lockpet
set 抓一只,0
set 赶路逃跑,1
call @flags_restore
; 武器、出战宠、骑乘、宠物防御、捉宠那几项换回抓之前的样子（交飞龙前出战、骑乘的不能是它，换回来再走）
call @cap_done
return

; ---------- 进行中（飞龙已交，布兰恩002 被抢走了） ----------
label q_doing
ifitem PC团老大悔过书,>=,1,q_turnin
ifmap 5580,f5580
ifmap 5582,f5582
ifmap 5576,f5576
ifmap 5575,f5575
ifmap 5574,f5574
ifmap 5573,f5573
ifmap 5572,f5572
ifmap 5571,f5571
ifmap 5570,f5570
ifitem 空位,<,2,bagfull
; 还在训练师的住所里：从 (13,24) 出去
ifmap 5577,q_exit
ifmap 5578,q_exit
ifmap 5540,q_5540
label q_far
call @clone_clr_ret
call go_helper
label q_exit
chmap 13,24,15,.err.
waitmap 5540,10,.err.
goto b0
label q_5540
goto b_in
label b_in
ifpos 589,459,6,b13
ifpos 573,458,6,b12
ifpos 557,464,6,b11
ifpos 541,472,6,b10
ifpos 525,487,6,b9
ifpos 509,503,6,b8
ifpos 494,519,6,b7
ifpos 494,535,6,b6
ifpos 494,551,6,b5
ifpos 494,567,6,b4
ifpos 494,583,6,b3
ifpos 494,599,6,b2
ifpos 500,615,6,b1
ifpos 500,631,6,b0
ifpos 500,647,4,b0
goto q_far
label b0
walkpos 500,631
label b1
walkpos 500,615
label b2
walkpos 494,599
label b3
walkpos 494,583
label b4
walkpos 494,567
label b5
walkpos 494,551
label b6
walkpos 494,535
label b7
walkpos 494,519
label b8
walkpos 509,503
label b9
walkpos 525,487
label b10
walkpos 541,472
label b11
walkpos 557,464
label b12
walkpos 573,458
label b13
walkpos 589,459
label q_dam_go
chmap 599,469,25,.err.
waitmap 5570,10,.err.
heal 60
; ---- 5570 ----
label f5570
label d5570_in
ifpos 49,8,6,d557012
ifpos 51,22,6,d557011
ifpos 52,36,6,d557010
ifpos 53,50,6,d55709
ifpos 43,50,6,d55708
ifpos 36,40,6,d55707
ifpos 29,31,6,d55706
ifpos 40,22,6,d55705
ifpos 26,16,6,d55704
ifpos 18,30,6,d55703
ifpos 20,44,6,d55702
ifpos 27,52,6,d55701
ifpos 14,54,6,d55700
ifpos 0,55,4,d55700
goto d55700
label d55700
walkpos 14,54
label d55701
walkpos 27,52
label d55702
walkpos 20,44
label d55703
walkpos 18,30
label d55704
walkpos 26,16
label d55705
walkpos 40,22
label d55706
walkpos 29,31
label d55707
walkpos 36,40
label d55708
walkpos 43,50
label d55709
walkpos 53,50
label d557010
walkpos 52,36
label d557011
walkpos 51,22
label d557012
walkpos 49,8
chmap 56,5,25,.err.
waitmap 5571,8,.err.
heal 60
; ---- 5571 ----
label f5571
label d5571_in
ifpos 51,32,6,d55719
ifpos 54,19,6,d55718
ifpos 54,5,6,d55717
ifpos 40,4,6,d55716
ifpos 30,8,6,d55715
ifpos 27,22,6,d55714
ifpos 25,36,6,d55713
ifpos 27,43,6,d55712
ifpos 13,44,6,d55711
ifpos 16,55,6,d55710
ifpos 30,53,4,d55710
goto d55710
label d55710
walkpos 16,55
label d55711
walkpos 13,44
label d55712
walkpos 27,43
label d55713
walkpos 25,36
label d55714
walkpos 27,22
label d55715
walkpos 30,8
label d55716
walkpos 40,4
label d55717
walkpos 54,5
label d55718
walkpos 54,19
label d55719
walkpos 51,32
chmap 54,42,25,.err.
waitmap 5572,8,.err.
heal 60
; ---- 5572 ----
label f5572
label d5572_in
ifpos 36,18,6,d557215
ifpos 42,11,6,d557214
ifpos 44,23,6,d557213
ifpos 31,28,6,d557212
ifpos 33,40,6,d557211
ifpos 47,36,6,d557210
ifpos 44,45,6,d55729
ifpos 39,56,6,d55728
ifpos 46,70,6,d55727
ifpos 35,73,6,d55726
ifpos 30,62,6,d55725
ifpos 28,49,6,d55724
ifpos 14,52,6,d55723
ifpos 16,66,6,d55722
ifpos 18,79,6,d55721
ifpos 24,87,6,d55720
ifpos 16,84,4,d55720
goto d55720
label d55720
walkpos 24,87
label d55721
walkpos 18,79
label d55722
walkpos 16,66
label d55723
walkpos 14,52
label d55724
walkpos 28,49
label d55725
walkpos 30,62
label d55726
walkpos 35,73
label d55727
walkpos 46,70
label d55728
walkpos 39,56
label d55729
walkpos 44,45
label d557210
walkpos 47,36
label d557211
walkpos 33,40
label d557212
walkpos 31,28
label d557213
walkpos 44,23
label d557214
walkpos 42,11
label d557215
walkpos 36,18
chmap 27,15,25,.err.
waitmap 5573,8,.err.
heal 60
; ---- 5573 ----
label f5573
label d5573_in
ifpos 9,10,6,d557312
ifpos 9,24,6,d557311
ifpos 9,38,6,d557310
ifpos 10,51,6,d55739
ifpos 10,65,6,d55738
ifpos 9,79,6,d55737
ifpos 9,93,6,d55736
ifpos 7,107,6,d55735
ifpos 7,121,6,d55734
ifpos 7,135,6,d55733
ifpos 7,149,6,d55732
ifpos 10,163,6,d55731
ifpos 11,177,6,d55730
ifpos 14,191,4,d55730
goto d55730
label d55730
walkpos 11,177
label d55731
walkpos 10,163
label d55732
walkpos 7,149
label d55733
walkpos 7,135
label d55734
walkpos 7,121
label d55735
walkpos 7,107
label d55736
walkpos 9,93
label d55737
walkpos 9,79
label d55738
walkpos 10,65
label d55739
walkpos 10,51
label d557310
walkpos 9,38
label d557311
walkpos 9,24
label d557312
walkpos 9,10
chmap 11,6,25,.err.
waitmap 5574,8,.err.
heal 60
; ---- 5574 ----
label f5574
label d5574_in
ifpos 12,11,6,d557416
ifpos 22,16,6,d557415
ifpos 34,11,6,d557414
ifpos 42,21,6,d557413
ifpos 31,29,6,d557412
ifpos 34,40,6,d557411
ifpos 48,37,6,d557410
ifpos 43,45,6,d55749
ifpos 29,51,6,d55748
ifpos 16,50,6,d55747
ifpos 17,64,6,d55746
ifpos 16,78,6,d55745
ifpos 24,72,6,d55744
ifpos 28,62,6,d55743
ifpos 29,76,6,d55742
ifpos 37,87,6,d55741
ifpos 47,81,6,d55740
ifpos 44,89,4,d55740
goto d55740
label d55740
walkpos 47,81
label d55741
walkpos 37,87
label d55742
walkpos 29,76
label d55743
walkpos 28,62
label d55744
walkpos 24,72
label d55745
walkpos 16,78
label d55746
walkpos 17,64
label d55747
walkpos 16,50
label d55748
walkpos 29,51
label d55749
walkpos 43,45
label d557410
walkpos 48,37
label d557411
walkpos 34,40
label d557412
walkpos 31,29
label d557413
walkpos 42,21
label d557414
walkpos 34,11
label d557415
walkpos 22,16
label d557416
walkpos 12,11
chmap 16,19,25,.err.
waitmap 5575,8,.err.
heal 60
; ---- 5575 ----
label f5575
label d5575_in
ifpos 8,6,6,d557510
ifpos 18,13,6,d55759
ifpos 23,27,6,d55758
ifpos 37,29,6,d55757
ifpos 38,15,6,d55756
ifpos 45,8,6,d55755
ifpos 52,19,6,d55754
ifpos 51,33,6,d55753
ifpos 53,47,6,d55752
ifpos 41,50,6,d55751
ifpos 27,53,6,d55750
ifpos 13,54,4,d55750
goto d55750
label d55750
walkpos 27,53
label d55751
walkpos 41,50
label d55752
walkpos 53,47
label d55753
walkpos 51,33
label d55754
walkpos 52,19
label d55755
walkpos 45,8
label d55756
walkpos 38,15
label d55757
walkpos 37,29
label d55758
walkpos 23,27
label d55759
walkpos 18,13
label d557510
walkpos 8,6
chmap 6,4,25,.err.
waitmap 5576,8,.err.
heal 60

; ---------- 波拉山谷 5576：PC团盗贼金刚阵（一次只能一个人进：先收掉分身） ----------
label f5576
check 队伍人数,<,2,pc_ok2
call @clone_clr_ret
label pc_ok2
label f5576_go
; 已经站在金刚阵里（x 24–33、y 84–91）：被盗贼的队列围着，走不回入口那一侧，直接接着打
ifpos 24..34,83..92,fz_loop
label d5576_in
ifpos 24,86,6,d55761
ifpos 23,74,6,d55760
ifpos 18,60,4,d55760
goto d55760
label d55760
walkpos 23,74
label d55761
walkpos 24,86
heal 60
; 三列盗贼：第一层 x=25、第二层 x=29、第三层 x=33（每场打完随机传到某一列前面）；站哪一列就和那一列的盗贼打
label fz_loop
inc fights
if fights,>,600,fz_slow
heal 60
ifmap 5582,f5582
ifmap 5580,f5580
ifmap 5576,fz_here
goto .err.
label fz_here
ifpos 24..25,84..91,fz_hit
ifpos 28..29,84..91,fz_hit
ifpos 32..33,84..91,fz_hit
walkpos 24,86
label fz_hit
talk PC团盗贼
delay 600
dlgauto YES,5,none
delay 1500
label fz_wait
iffight fz_wait2
goto fz_loop
label fz_wait2
delay 1000
goto fz_wait
label fz_slow
print 在金刚阵打了很多场还没被送进老大那里（要连闯到第三列并赢一场才有机会）：补给后重跑会接着打。
end

; ---------- 5582：PC团老大（头目战，打赢送到 5580） ----------
label f5582
label e_in
ifpos 58,20,7,e7
ifpos 64,26,7,e6
ifpos 73,40,7,e5
ifpos 73,54,7,e4
ifpos 73,68,7,e3
ifpos 70,80,7,e2
ifpos 56,76,7,e1
ifpos 42,73,7,e0
ifpos 33,87,4,e0
goto e0
label e0
walkpos 42,73
label e1
walkpos 56,76
label e2
walkpos 70,80
label e3
walkpos 73,68
label e4
walkpos 73,54
label e5
walkpos 73,40
label e6
walkpos 64,26
label e7
walkpos 58,20
label e_boss
call @boss_on
talk PC团老大
waitdlg *,0,5,.err.
dlgauto YES,4,.err.
; 战斗时间不算在等待里：打赢马上送到 5580，20 秒还在原地就是打输了
waitmap 5580,20,e_lose
call @boss_off
goto f5580
label e_lose
ifmap 5580,e_won
call @boss_retry
goto e_boss
label e_won
call @boss_off
goto f5580

; ---------- 5580：再和老大说话，拿悔过书 ----------
label f5580
talk PC团老大
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 600
ifitem PC团老大悔过书,>=,1,q_turnin
print 没拿到 PC团老大悔过书：看聊天栏提示（背包满了？）后重跑。
end

; ---------- 拿悔过书回霍特雷敦换飞龙研究报告 ----------
label q_turnin
check 队伍人数,<,2,pc_ok3
call @clone_clr_ret
label pc_ok3
call go_helper
call talk_hot
ifitem 飞龙研究报告,>=,1,s_bruce
goto .err.

; ---------- 报告给伊甸园的飞龙总教练布鲁斯，领 20 万石币 ----------
label q_done
ifitem 飞龙研究报告,>=,1,s_bruce
print 金飞任务已经完成（研究报告也交给总教练了）：现在可以去做动物园、盐矿、水怪、水城爱情故事了。
end
label s_bruce
ifitem 空位,<,1,bagfull
ifmap 7016,s_bruce_in
ifmap 7000,s_bruce_walk
qwarp 7000,147,154
waitmap 7000,10,.err.
delay 600
label s_bruce_walk
label g_in
ifpos 113,70,6,g5
ifpos 122,84,6,g4
ifpos 134,98,6,g3
ifpos 138,112,6,g2
ifpos 145,126,6,g1
ifpos 147,140,6,g0
ifpos 147,154,4,g0
goto g0
label g0
walkpos 147,140
label g1
walkpos 145,126
label g2
walkpos 138,112
label g3
walkpos 134,98
label g4
walkpos 122,84
label g5
walkpos 113,70
chmap 112,62,15,.err.
waitmap 7016,8,.err.
label s_bruce_in
talk 飞龙总教练布鲁斯
waitdlg *,0,5,.err.
dlgauto OK,6,.err.
delay 800
ifitem 飞龙研究报告,>=,1,bruce_fail
print 金飞任务全部完成：飞龙总教练布鲁斯收下研究报告，给了 20 万石币和亚伊欧骑乘证明；现在可以去做动物园、盐矿、水怪、水城爱情故事了。
end

; ---------- 去霍特雷敦助手那里（波拉岛 (501,649)）进训练师的住所；已经在住所里就直接过去 ----------
label go_helper
ifmap 5577,gh_in
ifmap 5578,gh_in
check 队伍人数,<,2,pc_ok4
call @clone_clr_ret
label pc_ok4
label go_helper_walk
ifmap 5540,gh_chk
label gh_start
print 去波拉岛霍特雷敦助手那里（爱丽考古队驻地 → 往东南走到 (501,649)）……
qwarp 5542,30,16
waitmap 5542,10,.err.
delay 600
chmap 30,11,15,.err.
waitmap 5540,10,.err.
label gh_chk
label a_in
ifpos 501,649,6,a17
ifpos 497,645,6,a16
ifpos 481,629,6,a15
ifpos 465,616,6,a14
ifpos 449,600,6,a13
ifpos 433,584,6,a12
ifpos 417,568,6,a11
ifpos 401,552,6,a10
ifpos 385,536,6,a9
ifpos 369,520,6,a8
ifpos 353,504,6,a7
ifpos 337,488,6,a6
ifpos 321,473,6,a5
ifpos 305,457,6,a4
ifpos 289,441,6,a3
ifpos 273,425,6,a2
ifpos 257,409,6,a1
ifpos 241,414,6,a0
ifpos 225,430,4,a0
goto gh_start
label a0
walkpos 241,414
label a1
walkpos 257,409
label a2
walkpos 273,425
label a3
walkpos 289,441
label a4
walkpos 305,457
label a5
walkpos 321,473
label a6
walkpos 337,488
label a7
walkpos 353,504
label a8
walkpos 369,520
label a9
walkpos 385,536
label a10
walkpos 401,552
label a11
walkpos 417,568
label a12
walkpos 433,584
label a13
walkpos 449,600
label a14
walkpos 465,616
label a15
walkpos 481,629
label a16
walkpos 497,645
label a17
walkpos 501,649
talk 霍特雷敦助手
waitdlg *,0,5,.err.
dlgauto OK,6,.err.
delay 800
ifmap 5577,gh_in
ifmap 5578,gh_in
print 霍特雷敦助手没让进训练师的住所：身上要有推荐函 / 证明书 / 悔过书之一，带着队伍也不放行。
end
label gh_in
return

; ---------- 在训练师的住所里找霍特雷敦（30,24）对话 ----------
label talk_hot
walkpos 29,24
talk 霍特雷敦
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
return

; ---------- 提示 ----------
label bruce_fail
print 总教练没收下研究报告：多半是石币快满了放不下 20 万奖励（石币上限随转生次数涨）或背包满了：先花掉或存一点石币、空出背包后重跑。
end
label bagfull
print 背包空位不够（金飞任务一路最多同时多占 3 格）：整理后原地重跑会接着做。
end
label petfull
print 宠物栏没有空位（抓飞龙要 1 格）：先把宠物寄放到仓库后重跑，会接着做。
end
label .end.
call @flags_restore
end
label .err.
stopeo
call @cap_done
print 走路、对话或战斗没有按预期完成：补给后原地重跑，会按任务进度接着做。
end
`,
  },
};
