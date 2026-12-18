// 4.0 任务「讦谯龙任务」的行动脚本（官方 4.0「蜥蜴任务」，jobdaily_h5 第 77 条：霍奇斯、庄董、艾蜜、雷诛、讦谯龙）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
// 路径点（walkpos）由服务端地图资料 BFS 算出（不穿过传送格）；每一段前面的 label 是断点续跑的入口。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "讦谯龙任务",
  // 原版没有任务旗标：只要求做完成人礼（水井传送点 LV>29&ENDEV=4）
  pre: ["成人礼"],
  scripts: {
    "【4.0任务】讦谯龙任务 (手电筒→庄董→三站艾蜜→抓艾蜜→抓雷诛→小象区信→付2万→抓讦谯龙→改点酒)": `; 【4.0任务】讦谯龙任务（官方 4.0「蜥蜴任务」；jobdaily_h5 第 77 条；原版事件档 npc/eden3/gan/{hoggies,wuwan}）
; 原版没有任务旗标，整条线靠身上的道具和宠物推进，所以没有「已完成」、可以重复做；脚本也是按身上有什么判断做到哪一步（见 dispatch）：
;   加加村 (94,60) 霍奇斯 → 手电筒 → 加加村水井 (99,62) 进地下通道，往东 (28,5) 进水井地下洞窟，庄董 (31,49) 换「加加村旅游指南」
;   → 加加便利商店里原地遇敌（带指南出艾蜜 Lv79，打倒不是抓，会逃跑）掉「乌鲁力村旅游指南」→ 乌鲁力肉店里同样，掉「柯奥海底隧道通行指南」
;   → 海底通路地下 2 楼同样，掉「玛丽娜丝庄园旅游指南」→ 玛丽娜丝庄园里带指南遇到可抓的艾蜜，抓到（收走庄园指南）→ 回庄董交艾蜜，换「布伊比的牙」
;   → 五兄弟的山寨地下 4 楼带牙遇到雷诛（约三成遇敌）抓到 → 回庄董交雷诛，换「借据」
;   → 小象区（吉鲁北玛摩那斯区往南）带借据遇到不可抓的讦谯龙（Lv79，打倒，会逃跑），掉「讦谯龙写的信」→ 回庄董付 2 万石币，换「收据」
;   → 小象区带收据遇到可抓的讦谯龙，抓到（收走收据）→ 回庄董交讦谯龙，领一瓶随机改点酒（威士忌 / 白兰地 / 高梁酒 / 伏特加）。
; 前置：做完成人礼；人物 76 级以上（抓人宠至少 74 级）。
; 需要：石币 2 万（付庄董；钱在 ESC 随身银行里的先领出来）；背包空 6 格（指南、牙、借据、信、收据、酒会同时占格）；宠物栏空 1 格（抓艾蜜 / 雷诛 / 讦谯龙，一次一只）；
;   抓宠棍棒「贝诺美斯Lv4棍棒」（攻 +27、猛毒的精灵 Lv4 单体不耗气，装备要 35 级）：身上没有就先去 24H 大厅初级军需官买（15520 石币），开跑时检查；
;   所以石币除了付庄董的 2 万，没有棍棒时还要 15520。
; 抓宠：抓之前下骑、骑宠改成出战宠并防御、换上棍棒，开 ASSA 的捉宠方案「磨血加放毒」（先普攻压血 → 放毒磨血 → 够低了才丢捕捉），抓完全部换回；它们都会逃跑，逃了再遇一次；抓的时候不带分身（脚本会先收掉）。
; 刷道具 / 抓宠都是原地遇敌：人物倒下两次就停下说明；服务端在人物战败后会悄悄关掉原地遇敌，脚本每隔一阵先关再开保证真的开着。
; 交宠：只交刚抓到的艾蜜 / 雷诛 / 讦谯龙（出战、骑乘中的庄董不收，脚本会先让它休息）；这三只是任务宠，不是自己的宠物。
; 每一轮刷东西 / 抓宠开头补满人宠的血、骑上骑宠（不叫分身）。
; 改过的 ASSA 开关（抓非1级宠、猛毒抓宠、自动清包等）在结束时恢复。
; 会停在：等级 / 石币不够、背包 / 宠物栏满、买不到抓宠棍棒、人物连倒两次、一次交不对（看提示）。重新运行会按身上的道具和宠物接着做。
call @flags_save
dim steps,0
dim goal,0
dim eo_n,0
dim got,0
label .log.
stopeo
call @trip_on
check 人物等级,<,76,low_lv
; 还要抓宠（身上没有讦谯龙，就是还没到最后交宠）：先备好抓宠棍棒，没有会去初级军需官买，买好接着往下跑
ifpet 讦谯龙,>=,1,gan_ck
call @stick_check
label gan_ck

; ================= 按身上的东西判断做到哪一步（越靠后的越先判断）=================
label dispatch
inc steps
if steps,>,40,stuck
ifpet 讦谯龙,>=,1,d_gan
ifitem 收据,>=,1,s_catch_gan
ifitem 讦谯龙写的信,>=,1,have_letter
ifitem 借据,>=,1,s_kill_gan
ifpet 雷诛,>=,1,d_lei
ifitem 布伊比的牙,>=,1,s_catch_lei
ifpet 艾蜜,>=,1,d_emi
ifitem 玛丽娜丝庄园旅游指南,>=,1,s_catch_emi
ifitem 柯奥海底隧道通行指南,>=,1,s_kill3
ifitem 乌鲁力村旅游指南,>=,1,s_kill2
ifitem 加加村旅游指南,>=,1,s_kill1
ifitem 手电筒,>=,1,d_boss0
; 什么都没有：从霍奇斯开始
ifitem 空位,<,6,bagfull
call go_hoggies
talk 霍奇斯
waitdlg *,0,5,.err.
dlgauto YES,10,.err.
delay 600
ifitem 手电筒,>=,1,d_boss0
print 霍奇斯没有给手电筒：要做完成人礼；背包要有空位。请看聊天栏的提示后重跑。
end

; ---------- 有信：有借据就去付钱，没借据先处理 ----------
label have_letter
ifitem 借据,>=,1,d_pay
pause 身上有「讦谯龙写的信」却没有借据：庄董对你只会回「借据不见了吗」，什么宠物都不收。要把这封信丢掉、再从霍奇斯重来一遍吗？确认就点续跑，不要就停止脚本。
doffitem 讦谯龙写的信,9
delay 800
goto dispatch

; ================= 庄董那边：换指南、收艾蜜、收雷诛、收钱、收讦谯龙 =================
label d_boss0
; 手电筒换加加村旅游指南
ifitem 空位,<,6,bagfull
call go_boss
call talk_boss
ifitem 加加村旅游指南,>=,1,dispatch
print 庄董没有换给你加加村旅游指南：看聊天栏的提示（背包满了？）后重跑。
end

label d_emi
ifitem 空位,<,2,bagfull
chpet 艾蜜,0
delay 600
call go_boss
call talk_boss
ifitem 布伊比的牙,>=,1,dispatch
; 手电筒还在身上时，庄董要多对话一次才轮到交宠
call talk_boss
ifitem 布伊比的牙,>=,1,dispatch
print 庄董没有收艾蜜：宠物栏里不能让艾蜜出战或骑乘；宠物栏里同时有雷诛的话，庄董会先收雷诛。看提示后重跑。
end

label d_lei
ifitem 空位,<,2,bagfull
chpet 雷诛,0
delay 600
call go_boss
call talk_boss
ifitem 借据,>=,1,dispatch
call talk_boss
ifitem 借据,>=,1,dispatch
print 庄董没有收雷诛：宠物栏里不能让雷诛出战或骑乘。看提示后重跑。
end

label d_pay
; 付 2 万换收据（庄董只收一封信和借据；钱不够时他把话听完才提示，什么都不收）
ifstone <,20000,no_gold
ifitem 空位,<,2,bagfull
call go_boss
call talk_boss
ifitem 收据,>=,1,pay_ok
print 庄董没有给收据：要有 2 万石币（钱在随身银行里的先领出来），背包要有空位。看提示后重跑。
end
label pay_ok
; 多打倒一只讦谯龙就多一封信，付完钱剩下的信要丢掉，不然庄董之后对你只回「借据不见了吗」
ifitem 讦谯龙写的信,>=,1,pay_drop
goto dispatch
label pay_drop
doffitem 讦谯龙写的信,9
delay 800
goto dispatch

label d_gan
; 剩下的信会挡住庄董收讦谯龙
ifitem 讦谯龙写的信,>=,1,gan_drop
label gan_go
ifitem 空位,<,1,bagfull
chpet 讦谯龙,0
delay 600
call go_boss
call talk_boss
ifpet 讦谯龙,<,1,q_ok
call talk_boss
ifpet 讦谯龙,<,1,q_ok
print 庄董没有收讦谯龙：宠物栏里不能让讦谯龙出战或骑乘；身上留着加加村旅游指南 / 借据 / 艾蜜 / 雷诛的话也要先处理。看提示后重跑。
end
label gan_drop
doffitem 讦谯龙写的信,9
delay 800
goto gan_go

; 和庄董说话（多页对话自动点完）
label talk_boss
talk 庄董
waitdlg *,0,5,.err.
dlgauto YES,14,.err.
delay 800
return

; ================= 三站打艾蜜拿下一站的指南（打倒，不抓）=================
label s_kill1
call kill_mode
call go_conv
let goal=1
call eo_farm
call trim1
goto dispatch

label s_kill2
call kill_mode
call go_meat
let goal=2
call eo_farm
call trim2
goto dispatch

label s_kill3
call kill_mode
call go_sea
let goal=3
call eo_farm
call trim3
goto dispatch

; ================= 抓艾蜜（玛丽娜丝庄园）=================
label s_catch_emi
ifpet 空位,<,1,petfull
call @clone_clr_ret
call go_manor
lockpet 艾蜜
call catch_on
let goal=4
call eo_farm
call catch_off
goto dispatch

; ================= 抓雷诛（五兄弟的山寨地下 4 楼）=================
label s_catch_lei
ifpet 空位,<,1,petfull
call @clone_clr_ret
call go_fort
lockpet 雷诛
call catch_on
let goal=5
call eo_farm
call catch_off
goto dispatch

; ================= 小象区：打讦谯龙拿信（不可抓，打倒）=================
label s_kill_gan
call kill_mode
call go_elephant
let goal=6
call eo_farm
call trim6
goto dispatch

; ================= 小象区：抓讦谯龙 =================
label s_catch_gan
ifpet 空位,<,1,petfull
call @clone_clr_ret
call go_elephant
lockpet 讦谯龙
call catch_on
let goal=7
call eo_farm
call catch_off
goto dispatch

; ================= 原地遇敌刷东西 / 抓宠，直到 goal 达成 =================
label eo_farm
let eo_n=0
; 原地打道具 / 抓宠的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
label ef_loop
call chk_goal
if got,=,1,ef_done
check 战败次数,>=,2,ef_dead
ifitem 空位,<,1,ef_bag
iffight ef_wait
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，脚本还以为开着：每隔三十几轮先关一次再开，保证真的开着
inc eo_n
if eo_n,<,40,ef_go
let eo_n=0
stopeo
label ef_go
eo
delay 900
goto ef_loop
label ef_wait
delay 700
goto ef_loop
label ef_done
stopeo
set 赶路逃跑,1
return
label ef_bag
stopeo
set 赶路逃跑,1
lockpet
call @cap_done
print 背包满了，掉落的指南 / 信放不下：整理背包（多余的指南可以丢掉）后重跑，会接着做。
end
label ef_dead
stopeo
set 赶路逃跑,1
lockpet
call @cap_done
print 人物已经倒下两次了，这里打不过：带上战宠、练强一点、补给后再来。重跑会接着做。
beep
end

; goal：1 乌鲁力村旅游指南 2 柯奥海底隧道通行指南 3 玛丽娜丝庄园旅游指南 4 艾蜜（宠物）5 雷诛（宠物）6 讦谯龙写的信 7 讦谯龙（宠物）
label chk_goal
let got=0
if goal,=,1,cg1
if goal,=,2,cg2
if goal,=,3,cg3
if goal,=,4,cg4
if goal,=,5,cg5
if goal,=,6,cg6
ifpet 可交:讦谯龙,>=,1,cg_yes
return
label cg1
ifitem 乌鲁力村旅游指南,>=,1,cg_yes
return
label cg2
ifitem 柯奥海底隧道通行指南,>=,1,cg_yes
return
label cg3
ifitem 玛丽娜丝庄园旅游指南,>=,1,cg_yes
return
label cg4
ifpet 可交:艾蜜,>=,1,cg_yes
return
label cg5
ifpet 可交:雷诛,>=,1,cg_yes
return
label cg6
ifitem 讦谯龙写的信,>=,1,cg_yes
return
label cg_yes
let got=1
return

; 刷道具时战斗很快，会多掉几份：只留一份，免得塞满背包、也免得下一轮开头被旧的指南带偏
label trim1
ifitem 乌鲁力村旅游指南,>=,2,trim1_do
return
label trim1_do
doffitem 乌鲁力村旅游指南,1
delay 400
goto trim1
label trim2
ifitem 柯奥海底隧道通行指南,>=,2,trim2_do
return
label trim2_do
doffitem 柯奥海底隧道通行指南,1
delay 400
goto trim2
label trim3
ifitem 玛丽娜丝庄园旅游指南,>=,2,trim3_do
return
label trim3_do
doffitem 玛丽娜丝庄园旅游指南,1
delay 400
goto trim3
label trim6
ifitem 讦谯龙写的信,>=,2,trim6_do
return
label trim6_do
doffitem 讦谯龙写的信,1
delay 400
goto trim6

label kill_mode
set 抓非1级宠,0
set 猛毒抓宠,0
set 自动抓宠,0
set 抓一只,0
lockpet
set 赶路逃跑,0
return
label catch_on
; 到了抓宠的地方：下骑、骑宠出战防御、换棍棒、捉宠方案 1；抓完在 catch_off 换回（eo_farm 开头的 @boss_solo 在这期间不骑）
call @cap_prep
set 抓非1级宠,1
set 猛毒抓宠,1
set 抓一只,1
set 自动抓宠,1
set 赶路逃跑,0
return
label catch_off
stopeo
set 自动抓宠,0
lockpet
set 抓一只,0
set 赶路逃跑,1
call @cap_done
return

; ================= 结束与出错 =================
label q_ok
stopeo
print 讦谯龙任务做完了：庄董收下了讦谯龙，随机一瓶改点酒在背包里（可以重复做）。
beep
end
label stuck
print 脚本连着试了很多次都没有进展：看看庄董的回话、身上留着的旧指南 / 借据 / 信，整理后重跑。
end
label low_lv
print 讦谯龙任务建议 76 级以上（抓艾蜜、雷诛、讦谯龙至少 74 级），先练级再来。
end
label no_gold
print 石币不够 2 万（付庄董替讦谯龙还钱）：钱存在 ESC 随身银行里的先领出来，凑够后重跑。
end
label petfull
print 宠物栏没有空位（抓宠要空 1 格）：用 ESC 随身寄放整理后重跑。
end
label bagfull
print 背包空位不够（指南、牙、借据、信、收据、酒会同时占格，要空 6 格）：整理后重跑。
end
; 脚本结束（跑完、打输放弃、出错结束都算；手动按停止不算）：把脚本改过的 ASSA 开关恢复成开跑时的设定
label .end.
call @flags_restore
end
label .err.
call @cap_done
print 走路、对话或战斗没有按预期完成：补给后原地重跑，会按身上的东西接着做。
end

; ================= 路线 =================
; ---- 加加村 (94,60) 的霍奇斯 ----
label go_hoggies
ifmap 3000,gh_walk
qwarp 3000,96,99
waitmap 3000,10,.err.
delay 600
; gh_walk：楼层 3000 从 (96,99) 走到 (93,61)，约 40 步，4 个路径点（入口按所在位置接着走）
label gh_walk
ifpos 93,61,7,gh_walk_3
ifpos 92,62,7,gh_walk_2
ifpos 86,73,7,gh_walk_1
goto gh_walk_0
label gh_walk_0
walkpos 82,87
label gh_walk_1
walkpos 86,73
label gh_walk_2
walkpos 92,62
label gh_walk_3
walkpos 93,61
return

; ---- 水井地下洞窟的庄董：加加村水井 (99,62) → 水井地下通道往东 (28,5) → 水井地下洞窟 (31,49)；水井要身上有手电筒 / 信 / 艾蜜、雷诛、讦谯龙才让进 ----
label go_boss
ifmap 3016,gb_3016
ifmap 3015,gb_3015
ifmap 3000,gb_3000
qwarp 3000,96,99
waitmap 3000,10,.err.
delay 600
label gb_3000
; gb_3000_w：楼层 3000 从 (96,99) 走到 (98,62)，约 40 步，4 个路径点（入口按所在位置接着走）
label gb_3000_w
ifpos 98,62,7,gb_3000_w_3
ifpos 97,62,7,gb_3000_w_2
ifpos 86,73,7,gb_3000_w_1
goto gb_3000_w_0
label gb_3000_w_0
walkpos 82,87
label gb_3000_w_1
walkpos 86,73
label gb_3000_w_2
walkpos 97,62
label gb_3000_w_3
walkpos 98,62
chmap 99,62,25,.err.
waitmap 3015,10,.err.
delay 500
label gb_3015
; gb_3015_w：楼层 3015 从 (1,5) 走到 (27,5)，约 26 步，4 个路径点（入口按所在位置接着走）
label gb_3015_w
ifpos 27,5,7,gb_3015_w_3
ifpos 26,5,7,gb_3015_w_2
ifpos 15,4,7,gb_3015_w_1
goto gb_3015_w_0
label gb_3015_w_0
walkpos 2,5
label gb_3015_w_1
walkpos 15,4
label gb_3015_w_2
walkpos 26,5
label gb_3015_w_3
walkpos 27,5
chmap 28,5,25,.err.
waitmap 3016,10,.err.
delay 500
label gb_3016
; gb_3016_w：楼层 3016 从 (1,50) 走到 (30,48)，约 29 步，4 个路径点（入口按所在位置接着走）
label gb_3016_w
ifpos 30,48,7,gb_3016_w_3
ifpos 29,47,7,gb_3016_w_2
ifpos 15,42,7,gb_3016_w_1
goto gb_3016_w_0
label gb_3016_w_0
walkpos 2,50
label gb_3016_w_1
walkpos 15,42
label gb_3016_w_2
walkpos 29,47
label gb_3016_w_3
walkpos 30,48
return

; ---- 加加便利商店 (107,110) ----
label go_conv
ifmap 3009,gv_ret
ifmap 3000,gv_walk
qwarp 3000,96,99
waitmap 3000,10,.err.
delay 600
; gv_walk：楼层 3000 从 (96,99) 走到 (106,110)，约 11 步，2 个路径点（入口按所在位置接着走）
label gv_walk
ifpos 106,110,7,gv_walk_1
goto gv_walk_0
label gv_walk_0
walkpos 105,109
label gv_walk_1
walkpos 106,110
chmap 107,110,25,.err.
waitmap 3009,10,.err.
delay 500
label gv_ret
return

; ---- 乌鲁力的肉店：乌鲁力村 (48,64) 进门 ----
label go_meat
ifmap 3304,gm_ret
ifmap 3300,gm_walk
qwarp 3300,69,51
waitmap 3300,10,.err.
delay 600
; gm_walk：楼层 3300 从 (69,51) 走到 (48,63)，约 22 步，8 个路径点（入口按所在位置接着走）
label gm_walk
ifpos 48,63,7,gm_walk_7
ifpos 48,62,7,gm_walk_6
ifpos 49,61,7,gm_walk_5
ifpos 50,61,7,gm_walk_4
ifpos 51,61,7,gm_walk_3
ifpos 52,61,7,gm_walk_2
ifpos 53,60,7,gm_walk_1
goto gm_walk_0
label gm_walk_0
walkpos 55,58
label gm_walk_1
walkpos 53,60
label gm_walk_2
walkpos 52,61
label gm_walk_3
walkpos 51,61
label gm_walk_4
walkpos 50,61
label gm_walk_5
walkpos 49,61
label gm_walk_6
walkpos 48,62
label gm_walk_7
walkpos 48,63
chmap 48,64,25,.err.
waitmap 3304,10,.err.
delay 500
label gm_ret
return

; ---- 海底通路地下 2 楼：地下 1 楼 (6,4) 起走到 (18,48) 下楼 ----
label go_sea
ifmap 10202,gs_ret
ifmap 10201,gs_1f
qwarp 10201,6,4
waitmap 10201,10,.err.
delay 600
label gs_1f
heal 60
; gs_1f_w：楼层 10201 从 (6,5) 走到 (19,48)，约 47 步，6 个路径点（入口按所在位置接着走）
label gs_1f_w
ifpos 19,48,7,gs_1f_w_5
ifpos 20,48,7,gs_1f_w_4
ifpos 23,44,7,gs_1f_w_3
ifpos 19,30,7,gs_1f_w_2
ifpos 18,16,7,gs_1f_w_1
goto gs_1f_w_0
label gs_1f_w_0
walkpos 6,6
label gs_1f_w_1
walkpos 18,16
label gs_1f_w_2
walkpos 19,30
label gs_1f_w_3
walkpos 23,44
label gs_1f_w_4
walkpos 20,48
label gs_1f_w_5
walkpos 19,48
chmap 18,48,25,.err.
waitmap 10202,10,.err.
delay 500
label gs_ret
return

; ---- 玛丽娜丝庄园：北岛 (72,587) 进门 ----
label go_manor
ifmap 2030,gp_ret
qwarp 100,73,587
waitmap 100,10,.err.
delay 600
chmap 72,587,25,.err.
waitmap 2030,10,.err.
delay 500
label gp_ret
return

; ---- 五兄弟的山寨地下 4 楼：1 楼 (11,4) → 2 楼 (37,41) → 3 楼 (10,4) → 4 楼 ----
label go_fort
ifmap 31704,gf_ret
ifmap 31703,gf_3f
ifmap 31702,gf_2f
ifmap 31701,gf_1f
qwarp 31701,29,49
waitmap 31701,10,.err.
delay 600
label gf_1f
heal 60
; gf_1f_w：楼层 31701 从 (29,47) 走到 (12,4)，约 67 步，6 个路径点（入口按所在位置接着走）
label gf_1f_w
ifpos 12,4,7,gf_1f_w_5
ifpos 13,5,7,gf_1f_w_4
ifpos 22,11,7,gf_1f_w_3
ifpos 36,11,7,gf_1f_w_2
ifpos 43,25,7,gf_1f_w_1
goto gf_1f_w_0
label gf_1f_w_0
walkpos 42,38
label gf_1f_w_1
walkpos 43,25
label gf_1f_w_2
walkpos 36,11
label gf_1f_w_3
walkpos 22,11
label gf_1f_w_4
walkpos 13,5
label gf_1f_w_5
walkpos 12,4
chmap 11,4,25,.err.
waitmap 31702,10,.err.
label gf_2f
heal 60
; gf_2f_w：楼层 31702 从 (20,3) 走到 (36,41)，约 41 步，5 个路径点（入口按所在位置接着走）
label gf_2f_w
ifpos 36,41,7,gf_2f_w_4
ifpos 35,41,7,gf_2f_w_3
ifpos 27,31,7,gf_2f_w_2
ifpos 15,17,7,gf_2f_w_1
goto gf_2f_w_0
label gf_2f_w_0
walkpos 19,4
label gf_2f_w_1
walkpos 15,17
label gf_2f_w_2
walkpos 27,31
label gf_2f_w_3
walkpos 35,41
label gf_2f_w_4
walkpos 36,41
chmap 37,41,25,.err.
waitmap 31703,10,.err.
label gf_3f
heal 60
; gf_3f_w：楼层 31703 从 (45,40) 走到 (9,5)，约 48 步，8 个路径点（入口按所在位置接着走）
label gf_3f_w
ifpos 9,5,7,gf_3f_w_7
ifpos 8,6,7,gf_3f_w_6
ifpos 6,11,7,gf_3f_w_5
ifpos 18,25,7,gf_3f_w_4
ifpos 32,36,7,gf_3f_w_3
ifpos 43,41,7,gf_3f_w_2
ifpos 44,41,7,gf_3f_w_1
goto gf_3f_w_0
label gf_3f_w_0
walkpos 44,40
label gf_3f_w_1
walkpos 44,41
label gf_3f_w_2
walkpos 43,41
label gf_3f_w_3
walkpos 32,36
label gf_3f_w_4
walkpos 18,25
label gf_3f_w_5
walkpos 6,11
label gf_3f_w_6
walkpos 8,6
label gf_3f_w_7
walkpos 9,5
chmap 10,4,25,.err.
waitmap 31704,10,.err.
heal 60
label gf_ret
return

; ---- 小象区：吉鲁北玛摩那斯区 (134,50) 往南走出吉鲁北遇敌区，就是小象区遇敌区 ----
label go_elephant
ifmap 300,ge_in
qwarp 300,134,50
waitmap 300,10,.err.
delay 600
label ge_in
; ge_walk：楼层 300 从 (134,50) 走到 (154,78)，约 30 步，3 个路径点（入口按所在位置接着走）
label ge_walk
ifpos 154,78,7,ge_walk_2
ifpos 154,76,7,ge_walk_1
goto ge_walk_0
label ge_walk_0
walkpos 147,62
label ge_walk_1
walkpos 154,76
label ge_walk_2
walkpos 154,78
return
`,
  },
};
