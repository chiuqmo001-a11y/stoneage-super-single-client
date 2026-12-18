// 内置任务脚本：1.82 红利 / 支线 / 四大洞窟任务的行动脚本。
// 由 assascript.ts 的 BUILTIN_SCRIPTS 拆出来（scripts/index.ts 合并）；脚本里的 call @名字 是共用片段（scripts/snippets.ts），引擎开跑时接上。

export const SCRIPTS_182: Record<string, string> = {
  "【1.82红利】弥生与日美子的友谊 (渔村↔萨村全自动)": `; 1.82 红利任务「弥生与日美子的友谊」（jobdaily 第 2 条：NOWEV=2 进行中，ENDEV=2 已完成），原版 npc/sainasu/event/event02_1（弥生）、event02_2（日美子）：
; 谁派任务看【记录点】（出生村或登记过的记录点）：
;   萨姆吉尔、卡鲁它那 → 日美子（萨村 57,124）给「仙尼亚的花」→ 送去渔村给弥生 → 弥生收下花，回送「不可思议的贝壳」当谢礼（贝壳留在身上）；
;   玛丽娜丝、加加     → 弥生（渔村 55,92）给「不可思议的贝壳」→ 送去萨村给日美子 → 日美子收下贝壳，回送「仙尼亚的花」（贝壳交掉了）。
; 「萨姆吉尔任务」黑乌力要看「不可思议的贝壳」，所以两个都能派时先找日美子（走花的路线，做完贝壳留在身上）。
; 走贝壳路线的（只有渔村 / 加加记录点）做完身上没有贝壳是原版本来就这样；萨姆吉尔的脚本会自己去 24H 大厅找「1.82-2.0任务行商」免费领。
; 续跑：先看任务日志，做完了直接结束；进行中就看手上是贝壳还是花去交（贝壳别的任务也会给，所以先看任务日志再看道具）。
ifquest 弥生与日美子,已完成,done
ifquest 弥生与日美子,进行中,in_progress
ifitem 空位,<,1,bagfull
; 还没接：先找日美子（做完贝壳留在身上）；她不派（记录点不在萨村 / 卡鲁它那）再找渔村的弥生
qwarp 1000,58,124
waitmap 1000,5,.err.
talk 日美子
dlgauto YES,4,ask_yayoi
delay 600
ifquest 弥生与日美子,进行中,in_progress
label ask_yayoi
qwarp 2000,56,92
waitmap 2000,5,.err.
talk 弥生
dlgauto YES,4,.err.
delay 600
ifquest 弥生与日美子,进行中,yayoi_route
print 弥生和日美子都没有派任务（记录点或等级不符），请确认记录点后再跑。
end
label yayoi_route
print 记录点在渔村 / 加加，是弥生派的：这颗贝壳要交给日美子（原版就是这样）。萨姆吉尔任务要的贝壳，之后去 24H 大厅找「1.82-2.0任务行商」免费领。
label in_progress
ifitem 仙尼亚的花,>=,1,give_flower
ifitem 不可思议的贝壳,>=,1,give_shell
print 任务进行中，但身上没有贝壳也没有花（可能弄丢了），请回去找派任务的人重新领取。
end
label give_shell
print 带着贝壳去萨姆吉尔找日美子……
qwarp 1000,58,124
waitmap 1000,5,.err.
talk 日美子
dlgauto YES,4,.err.
goto check_done
label give_flower
print 带着花去渔村找弥生……
qwarp 2000,56,92
waitmap 2000,5,.err.
talk 弥生
dlgauto YES,4,.err.
label check_done
delay 800
ifquest 弥生与日美子,已完成,done
goto .err.
label done
ifitem 不可思议的贝壳,>=,1,done_shell
print 「弥生与日美子的友谊」已完成。
beep
end
label done_shell
print 「弥生与日美子的友谊」已完成，身上有「不可思议的贝壳」，萨姆吉尔任务（黑乌力）要看，别丢了。
beep
end
label bagfull
print 背包要留 1 格空位放信物，整理后重跑。
end
label .err.
print [异常] 对话或传送超时（背包要留 1 格空位），原地重跑会照任务进度接着做。
end
`,

  "【1.82红利】塔姆塔姆村药草 (哈罗山顶取药)": `; 任务日志「塔姆塔姆村药草」（jobdaily 第 1 条：NOWEV=1 进行中，ENDEV=1 已完成），原版流程（npc/jaruga/event/event.create、event01_1、event01_2）：
;   1. 塔姆塔姆的民家(3110) 村庄小姑娘(16,15)：父亲病倒，请你去哈罗山顶拿药草 → 按“是”接下
;   2. 加鲁卡(200) 452,162 进森林洞窟，1F→2F→3F→4F→森林洞窟山顶(20105)，咍罗山的医生(16,20) 给「哈罗的香草」
;   3. 带香草回民家交给小姑娘 → 得「老爷爷的护身符」，任务完成
; 续跑：先看任务日志；进行中就看身上有没有香草，没有就去山顶拿（在洞里就从所在楼层接着走）。
; 进行中空手跟小姑娘说话会跳出“要放弃吗”，按“是”会放弃任务；脚本不会空手去找她，万一碰到也会按“否”。
call @trip_on
ifquest 塔姆塔姆村药草,已完成,done
ifquest 塔姆塔姆村药草,进行中,in_progress
; ---- 还没接：去民家找小姑娘 ----
call go_house
talk 村庄小姑娘
waitdlg *,0,4,.err.
ifdlg 不是件容易的事,keep_quest
dlgauto YES,5,.err.
delay 600
ifquest 塔姆塔姆村药草,进行中,in_progress
print 小姑娘没有派任务，请确认后再跑。
end

label in_progress
ifitem 哈罗的香草,>=,1,give_herb
; ---- 没有香草：去森林洞窟山顶找医生（已在洞里就从所在楼层接着走）----
ifmap 20105,f5
ifmap 20104,f4
ifmap 20103,f3
ifmap 20102,f2
ifmap 20101,f1
print 去加鲁卡的森林洞窟（哈罗山）找山顶的医生拿药草……
qwarp 200,452,161
waitmap 200,5,.err.
chmap 452,162,10,.err.
waitmap 20101,5,.err.

; 森林洞窟１楼：入口(29,69) → 往２楼的楼梯(37,6)
label f1
ifpos 31,12,5,f1w6
ifpos 25,22,5,f1w5
ifpos 25,30,5,f1w4
ifpos 15,39,5,f1w3
ifpos 18,49,5,f1w2
walkpos 22,59
label f1w2
walkpos 18,49
label f1w3
walkpos 15,39
label f1w4
walkpos 25,30
label f1w5
walkpos 25,22
label f1w6
walkpos 31,12
chmap 37,6,15,.err.
waitmap 20102,5,.err.

; 森林洞窟２楼：(34,58) → 往３楼的楼梯(20,8)
label f2
ifpos 16,12,5,f2w5
ifpos 18,22,5,f2w4
ifpos 23,32,5,f2w3
ifpos 26,42,5,f2w2
walkpos 25,52
label f2w2
walkpos 26,42
label f2w3
walkpos 23,32
label f2w4
walkpos 18,22
label f2w5
walkpos 16,12
chmap 20,8,15,.err.
waitmap 20103,5,.err.

; 森林洞窟３楼：(20,7) → 往４楼的楼梯(14,32)
label f3
ifpos 22,36,5,f3w3
ifpos 24,26,5,f3w2
walkpos 24,16
label f3w2
walkpos 24,26
label f3w3
walkpos 22,36
chmap 14,32,15,.err.
waitmap 20104,5,.err.

; 森林洞窟４楼：(32,23) → 往山顶的楼梯(23,19)
label f4
walkpos 25,18
chmap 23,19,15,.err.
waitmap 20105,5,.err.

; 森林洞窟山顶：(25,33) → 咍罗山的医生(16,20)
label f5
walkpos 17,26
talk 罗山的医生
waitdlg *,0,4,.err.
dlgauto YES,6,.err.
delay 600
ifitem 哈罗的香草,>=,1,give_herb
print 医生没有给药草（背包要留 1 格空位），请整理背包后重跑。
end

; ---- 有香草：回民家交给小姑娘 ----
label give_herb
print 带着哈罗的香草回塔姆塔姆村交给小姑娘……
call go_house
talk 村庄小姑娘
waitdlg *,0,4,.err.
ifdlg 不是件容易的事,keep_quest
dlgauto YES,5,.err.
delay 800
ifquest 塔姆塔姆村药草,已完成,done
goto .err.

; 去塔姆塔姆的民家(3110)
label go_house
ifmap 3110,go_house_ok
qwarp 3100,44,56
waitmap 3100,5,.err.
chmap 44,55,10,.err.
waitmap 3110,5,.err.
label go_house_ok
return

; 万一跳出“要放弃吗”：按“否”保住任务
label keep_quest
button NO
delay 400
dlgauto YES,3,none
print 任务还在进行中，没有放弃。请先去哈罗山顶拿药草再跑本脚本。
end

label done
print 「塔姆塔姆村药草」已完成。
beep
end
label .err.
print [异常] 走路、换图或对话超时（背包要留 1 格空位），原地重跑会照任务进度接着做。
end
`,

  "【1.82红利】塔姆塔姆医院麻痹解药 (呼拔拔骨头×10全自动)": `; 原版流程（npc/sainasu/event/nevent02.create、nevent02_2、nevent02_3、nevent02_4）。这条没有任务日志旗标（EventNo:-1），只能看道具判断进度：
;   1. 多多村(3200) 吉萨拉奇(85,53)：对他说出村里最有价值的东西「果实鸡尾酒」→ 得「克萨拉奇的竖琴」
;   2. 带着竖琴到加鲁卡(200) 多多与乌鲁力之间的悬崖（遇敌区 602~695,616~722），才会遇到「逃走的呼拔拔」，打倒掉「逃走呼拔拔的骨」
;   3. 骨头凑满 10 根，交给塔姆塔姆的医院(3105) 塔姆塔姆(14,15) → 做成「麻痹解药」
;   4. 把麻痹解药交给同一间医院的小孩的父亲(12,18) → 得谢礼「阿萨Lv3鸣子」
; 续跑：身上有麻痹解药就去交父亲；骨头满 10 根就去交药剂师；有竖琴就去悬崖打骨头；都没有就去多多村拿竖琴。
ifitem 麻痹解药,>=,1,give_father
ifitem 逃走呼拔拔的骨,>=,10,give_bones
ifitem 克萨拉奇的竖琴,>=,1,hunt
; ---- 1. 去多多村向吉萨拉奇说暗语拿竖琴 ----
print 去多多村找吉萨拉奇，说出暗语「果实鸡尾酒」拿竖琴……
qwarp 3200,84,54
waitmap 3200,5,.err.
talk 吉萨拉奇
dlgauto YES,4,none
delay 300
; 面对着他说出暗语（原版 KeyWord：果实鸡尾酒）
say 果实鸡尾酒
waitdlg *,0,4,.err.
dlgauto YES,5,.err.
delay 600
ifitem 克萨拉奇的竖琴,>=,1,hunt
print 没拿到竖琴（背包要留 1 格空位），请整理后重跑。
end

; ---- 2. 带着竖琴去悬崖打逃走的呼拔拔，骨头凑满 10 根 ----
label hunt
print 带着竖琴到加鲁卡悬崖遇敌，打「逃走的呼拔拔」凑 10 根骨头（会开自动战斗）……
qwarp 200,648,669
waitmap 200,5,.err.
call @trip_on
set 赶路逃跑,0
eo
label hunt_loop
ifitem 逃走呼拔拔的骨,>=,10,hunt_done
ifitem 空位,<,1,hunt_full
ifitem 克萨拉奇的竖琴,<,1,lost_harp
ifmap 200,hunt_wait
stopeo
set 赶路逃跑,1
print 离开了悬崖（可能战败回村），请回复后重跑本脚本。
end
label hunt_wait
; 被服务端停掉（例如血量低于两成）就重新打开原地遇敌
set 赶路逃跑,0
eo
delay 2000
goto hunt_loop
label hunt_full
stopeo
set 赶路逃跑,1
print 背包满了：骨头不会叠在一起，10 根要占 10 格。请丢掉用不到的东西再重跑（身上的骨头会算进去）。
end
label hunt_done
stopeo
set 赶路逃跑,1

; ---- 3. 10 根骨头交给塔姆塔姆 ----
label give_bones
print 骨头已满 10 根，去塔姆塔姆的医院交给药剂师塔姆塔姆……
call go_hosp
talk 塔姆塔姆
waitdlg *,0,4,.err.
dlgauto YES,5,.err.
delay 600
ifitem 麻痹解药,>=,1,give_father
print 塔姆塔姆没有给药（背包要留 1 格空位），请整理后重跑。
end

; ---- 4. 麻痹解药交给小孩的父亲 ----
label give_father
print 把麻痹解药交给医院里的小孩的父亲……
call go_hosp
talk 小孩的父亲
waitdlg *,0,4,.err.
dlgauto YES,5,.err.
delay 600
ifitem 麻痹解药,<,1,done
goto .err.

; 去塔姆塔姆的医院(3105)
label go_hosp
ifmap 3105,go_hosp_ok
qwarp 3100,60,72
waitmap 3100,5,.err.
chmap 61,72,10,.err.
waitmap 3105,5,.err.
label go_hosp_ok
return

label lost_harp
stopeo
set 赶路逃跑,1
print 身上没有竖琴了，遇不到逃走的呼拔拔；重跑本脚本会回多多村重新拿竖琴。
end
label done
print 麻痹解药已交给小孩的父亲，拿到谢礼「阿萨Lv3鸣子」。
beep
end
label .err.
print [异常] 走路、换图或对话超时（背包要留 1 格空位），原地重跑会照身上的道具接着做。
end
`,

  "【1.82红利】卡坦双任务 (亚姆亚姆斧头 / 卡坦的愿望)": `; 一、亚姆亚姆的斧头（jobdaily 第 3、5 条：旗标 3、5），原版流程（npc/sainasu/event/event03.create、event03_1、event03_2）：
;   1. 卡坦村(1400) 亚姆亚姆(69,89) 托你把「亚姆亚姆的斧头」送给住在霍特尔的孙子 → 斧头(一) 进行中
;   2. 霍特尔村(1300) 马提(18,42) 收下斧头 → 斧头(一) 完成；再跟马提说话，他托你把「马提的信」带回去 → 斧头(二) 进行中
;   3. 回卡坦把信交给亚姆亚姆 → 得改良过的「亚姆亚姆的斧头」（攻+35，掉了不会消失）→ 斧头(二) 完成
;   送去的那把斧头一离手就会消失，路上别丢、别交易。
; 二、卡坦的愿望（jobdaily 第 20 条：旗标 35），原版流程（npc/seimu/event/event02_n.create、event02_1）：
;   卡坦在萨伊那斯(100) 沙漠 x230~525、y180~200 之间随机一处，接下后要交 4 只恐龙：
;   先交加格+邦恩吉 → 得「火难的戒指」；再带戒指交克邦凯斯+加克拉 → 得卡坦的「金色恐龙」，任务完成（数据 GetPet:93 是敌人编号 93「修宝」，实测拿到的是 1 级修宝）。
;   单机：用户 2026-11-27 决定恐龙抓到即可交、不看等级（原版要刚好 25 级，已改成 PET>0-编号），脚本抓到就去交，不用练：
;     抓：加格、加克拉在海底通路地下１楼(10201，Lv18~22)；邦恩吉、克邦凯斯在加鲁卡(200) 西南(100,730 一带，Lv16~18)。
;         用武器的猛毒精灵磨血再抓（ASSA「猛毒抓宠」，人物太强一下就打死）；一场只抓一只（「抓一只」），免得塞满宠物栏。
;   出战中、骑乘中的那只绝不交：脚本只算「可交」的（不是出战、不是骑乘），就算你的出战宠 / 骑宠本身就是加格之类，也会另外抓一只来交；
;   服务端也只交非出战、非骑乘的那只（同种有几只时交等级最低的）。
;   宠物栏：第一批要空 2 格（加格、邦恩吉），第二批要空 2 格（克邦凯斯、加克拉），交完第二批还要 1 格收谢礼宠物
;   （交出两只就空出来了）。不够就先用 ESC 随身寄放把用不到的宠物寄放，再重跑。
; 续跑：照任务日志判断做到哪一步；进行中时空手去找派任务的人会跳出“要放弃吗”，脚本遇到一律按“否”。
; 【设定·交宠】卡坦的愿望要交出 4 只恐龙，交了就没了。默认「问我」：去找卡坦交恐龙前先停下来，等你确认（不想交的先寄放），点「续跑」才去。
;   不想每次确认，把下面 let 交宠=问我 的「问我」改成「直接交」。
let 交宠=问我
; 记下抓宠相关的 ASSA 开关，抓完、脚本结束时恢复
call @flags_save
call @trip_on
ifquest 斧头(二),已完成,wish
ifquest 斧头(二),进行中,axe2_doing
ifquest 斧头(一),已完成,axe2_take
ifquest 斧头(一),进行中,axe1_doing
; ---- 斧头(一) 还没接：去卡坦找亚姆亚姆 ----
print 去卡坦村找亚姆亚姆接「亚姆亚姆的斧头」……
call go_katan
talk 亚姆亚姆
waitdlg *,0,4,.err.
ifdlg 还是不行吗,keep_quest
dlgauto YES,5,.err.
delay 600
ifquest 斧头(一),进行中,axe1_doing
print 亚姆亚姆没有派任务（背包要留 1 格空位），请确认后再跑。
end

; ---- 斧头(一) 进行中：把斧头送到霍特尔给马提 ----
label axe1_doing
ifitem 亚姆亚姆的斧头,>=,1,axe1_give
print 身上没有亚姆亚姆的斧头（这把斧头一离手就消失）。请自己去卡坦找亚姆亚姆，跳出“还是不行吗？”时按“是”放弃，再跟他说话重接，然后重跑本脚本。
end
label axe1_give
print 把斧头送到霍特尔村交给马提……
call go_hotel
talk 马提
waitdlg *,0,4,.err.
dlgauto YES,5,.err.
delay 600
ifquest 斧头(一),已完成,axe2_take
goto .err.

; ---- 斧头(一) 完成、斧头(二) 还没接：再跟马提说话，拿马提的信 ----
label axe2_take
print 跟马提接「马提的信」……
call go_hotel
talk 马提
waitdlg *,0,4,.err.
ifdlg 不太可能帮我,keep_quest
dlgauto YES,5,.err.
delay 600
ifquest 斧头(二),进行中,axe2_doing
print 马提没有给信（背包要留 1 格空位），请确认后再跑。
end

; ---- 斧头(二) 进行中：把信带回卡坦给亚姆亚姆 ----
label axe2_doing
ifitem 马提的信,>=,1,axe2_give
print 身上没有马提的信。请自己去霍特尔找马提，跳出“要放弃吗”时按“是”放弃，再跟他说话重接，然后重跑本脚本。
end
label axe2_give
print 把马提的信带回卡坦交给亚姆亚姆……
call go_katan
talk 亚姆亚姆
waitdlg *,0,4,.err.
dlgauto YES,5,.err.
delay 600
ifquest 斧头(二),已完成,axe_ok
goto .err.
label axe_ok
print 「亚姆亚姆的斧头」(一)(二) 都完成了，拿到改良过的亚姆亚姆的斧头。
beep

; ================= 卡坦的愿望 =================
label wish
ifquest 卡坦的愿望,已完成,wish_done
ifquest 卡坦的愿望,进行中,wish_doing
print 去萨伊那斯沙漠找卡坦接「卡坦的愿望」……
call find_katan
ifdlg 无法继续我的请求,wish_keep
dlgauto YES,6,.err.
delay 600
ifquest 卡坦的愿望,进行中,wish_doing
print 卡坦没有派任务，请确认后再跑。
end

label wish_doing
ifitem 火难的戒指,>=,1,wish_stage2
; 第一批：加格、邦恩吉各一只（抓到即可，不看等级）
let 批=1
call need_jg
call need_bj
if 交宠,=,直接交|1,wish_chk
pause 要把加格、邦恩吉各一只交给卡坦换火难的戒指（交了就没了；出战中、骑乘中的不会交，不想交的先寄放）
goto wish_chk
label wish_stage2
; 第二批：克邦凯斯、加克拉各一只（火难的戒指别丢）
let 批=2
call need_kb
call need_jk
if 交宠,=,直接交|1,wish_chk
pause 要把克邦凯斯、加克拉各一只和火难的戒指交给卡坦换金色恐龙（修宝）（交了就没了；出战中、骑乘中的不会交，不想交的先寄放）
; 交之前再确认一次：要交的那只不是出战中、骑乘中的（暂停时可能动过宠物）；不是就回去再抓一只
label wish_chk
if 批,=,2,wish_chk2
ifpet 可交:加格,<,1,wish_doing
ifpet 可交:邦恩吉,<,1,wish_doing
goto wish_give
label wish_chk2
ifpet 可交:克邦凯斯,<,1,wish_stage2
ifpet 可交:加克拉,<,1,wish_stage2
label wish_give
print 带着恐龙去找卡坦交付……
call find_katan
ifdlg 无法继续我的请求,wish_keep
dlgauto YES,6,.err.
delay 800
ifquest 卡坦的愿望,已完成,wish_done
; 刚交完第一批、拿到戒指：接着做第二批
if 批,=,1,wish_after1
goto wish_fail
label wish_after1
ifitem 火难的戒指,>=,1,wish_stage2
label wish_fail
print 卡坦没有收下恐龙（出战中、骑乘中的不交；第一批要留 1 格道具栏放戒指，第二批要留 1 格宠物栏收谢礼宠物），请看对话内容后再跑。
end

; ---- 各准备一只（抓到即可，不看等级）：只算不是出战、不是骑乘的那只；没有就去抓 ----
label need_jg
ifpet 可交:加格,>=,1,need_ok
ifpet 空位,<,1,petfull
call need_poison
print 去海底通路地下１楼抓加格……
lockpet 加格
qwarp 10201,24,34
waitmap 10201,5,.err.
call catch_on
label jg_cl
ifpet 可交:加格,>=,1,jg_cd
call catch_wait
goto jg_cl
label jg_cd
call catch_off
goto need_jg

label need_bj
ifpet 可交:邦恩吉,>=,1,need_ok
ifpet 空位,<,1,petfull
call need_poison
print 去加鲁卡西南抓邦恩吉……
lockpet 邦恩吉
qwarp 200,100,730
waitmap 200,5,.err.
call catch_on
label bj_cl
ifpet 可交:邦恩吉,>=,1,bj_cd
call catch_wait
goto bj_cl
label bj_cd
call catch_off
goto need_bj

label need_kb
ifpet 可交:克邦凯斯,>=,1,need_ok
ifpet 空位,<,1,petfull
call need_poison
print 去加鲁卡西南抓克邦凯斯……
lockpet 克邦凯斯
qwarp 200,100,730
waitmap 200,5,.err.
call catch_on
label kb_cl
ifpet 可交:克邦凯斯,>=,1,kb_cd
call catch_wait
goto kb_cl
label kb_cd
call catch_off
goto need_kb

label need_jk
ifpet 可交:加克拉,>=,1,need_ok
ifpet 空位,<,1,petfull
call need_poison
print 去海底通路地下１楼抓加克拉……
lockpet 加克拉
qwarp 10201,24,34
waitmap 10201,5,.err.
call catch_on
label jk_cl
ifpet 可交:加克拉,>=,1,jk_cd
call catch_wait
goto jk_cl
label jk_cd
call catch_off
goto need_jk

label need_ok
return

; ---- 抓野外 16~22 级的恐龙要先用猛毒磨血（人物一下就打死、满血抓率是 0）：身上要装着带「猛毒的精灵」的武器 ----
; 新手猛毒枪自带猛毒的精灵 Lv4（0 气）；没有的话去卡坦村武器店(1401) 买「贝诺美斯Lv2棍棒」（猛毒的精灵 Lv2，1160 石币）装上
label need_poison
ifitem 精灵:猛毒,>=,1,np_ok
ifitem 新手猛毒枪,>=,1,np_eq1
ifitem 贝诺美斯*,>=,1,np_eq2
check 石币,<,1160,np_money
ifitem 空位,<,1,np_bag
print 身上没有猛毒精灵：去卡坦村武器店买贝诺美斯Lv2棍棒（猛毒的精灵 Lv2，1160 石币）……
qwarp 1400,81,84
waitmap 1400,5,.err.
chmap 81,83,10,.err.
waitmap 1401,5,.err.
; 店员隔着柜台：要站在他正下方同一排(19,19) 才说得上话
walkpos 19,19
delay 300
talk 卡坦的武器店
delay 1000
button 买
delay 800
buy 贝诺美斯Lv2棍棒,1
delay 800
button 离开
delay 500
button 离开
delay 500
ifitem 贝诺美斯*,>=,1,np_eq2
print 没买到贝诺美斯Lv2棍棒（看看店里对话），请自己买一把带猛毒精灵的武器装上再重跑。
end
label np_eq1
equip 新手猛毒枪
delay 800
goto np_chk
label np_eq2
equip 贝诺美斯*
delay 800
label np_chk
ifitem 精灵:猛毒,>=,1,np_ok
print 带猛毒精灵的武器装不上（等级不够？），请自己装好再重跑。
end
label np_money
print 身上没有猛毒精灵、石币也不到 1160，买不起卡坦村武器店的贝诺美斯Lv2棍棒。请先准备石币再重跑。
end
label np_bag
print 身上没有猛毒精灵，要去买武器但道具栏满了，请空出 1 格再重跑。
end
label np_ok
return

; ---- 抓宠：原地遇敌，只抓指定的那种（不限 1 级），先用猛毒磨血再抓；别的一律逃跑 ----
label catch_on
set 赶路逃跑,0
set 抓非1级宠,1
set 猛毒抓宠,1
; 一场只抓一只：一场常有两三只同种，全抓会塞满宠物栏
set 抓一只,1
set 自动抓宠,1
delay 500
eo
return
label catch_wait
check 原地遇敌,=,0,cw_re
delay 300
return
label cw_re
heal 70
delay 1500
eo
delay 1000
return
label catch_off
stopeo
set 自动抓宠,0
set 抓一只,0
lockpet
set 赶路逃跑,1
; 「抓非1级宠」「猛毒抓宠」恢复成开跑时的设定
call @flags_restore
return

label petfull
print 宠物栏满了，抓不了要交的恐龙。请先用 ESC 随身寄放把用不到的宠物寄放（要交的、出战宠、骑宠留着），再重跑。
end

; 卡坦在 100 号图 x230~525、y180~200 随机一处：沿 y=190 每隔约 28 格快速传送一次找他（视野半径 16 格，两头交替往中间找）
label find_katan
let fk_n=0
label fk_next
inc fk_n
let fk_x=244
if fk_n,=,1,fk_go
let fk_x=522
if fk_n,=,2,fk_go
let fk_x=272
if fk_n,=,3,fk_go
let fk_x=496
if fk_n,=,4,fk_go
let fk_x=300
if fk_n,=,5,fk_go
let fk_x=468
if fk_n,=,6,fk_go
let fk_x=328
if fk_n,=,7,fk_go
let fk_x=440
if fk_n,=,8,fk_go
let fk_x=356
if fk_n,=,9,fk_go
let fk_x=412
if fk_n,=,10,fk_go
let fk_x=384
if fk_n,=,11,fk_go
goto fk_none
label fk_go
qwarp 100,fk_x,190
waitmap 100,5,.err.
delay 900
talk 卡坦
waitdlg *,0,3,fk_next
return
label fk_none
print 沿沙漠找了一遍没找到卡坦（或没跳出对话），请到萨伊那斯 x230~525、y180~200 一带自己找找看。
end

label go_katan
ifmap 1400,go_katan_ok
qwarp 1400,71,89
waitmap 1400,5,.err.
label go_katan_ok
return
label go_hotel
ifmap 1300,go_hotel_ok
qwarp 1300,20,42
waitmap 1300,5,.err.
label go_hotel_ok
return

; 跳出“要放弃吗”：按“否”保住任务
label keep_quest
button NO
delay 400
dlgauto YES,3,none
print 任务还在进行中，没有放弃。请照任务日志检查身上的道具后再跑。
end
label wish_keep
button NO
delay 400
dlgauto YES,3,none
print 卡坦问要不要放弃（身上没有他要的恐龙），已按“否”保住任务。请重跑本脚本，会照进度去抓、去练。
end

label wish_done
print 「卡坦的愿望」已完成。
beep
end
; 脚本结束（跑完、打输放弃、出错结束都算；手动按停止不算）：把脚本改过的 ASSA 开关恢复成开跑时的设定
label .end.
call @flags_restore
end
label .err.
print [异常] 传送或对话超时（背包要留 1 格空位），原地重跑会照任务进度接着做。
end
`,

  "【1.82红利】哥亚山小猪传情任务(一)(二) (年青人→商人贝壳→乌力斯凯送信→花店→乌力美→回信)": `; 任务日志「哥亚山小猪传情任务(一)」（jobdaily 第 6 条：NOWEV=6 进行中，ENDEV=6 已完成）和「哥亚山小猪传情任务(二)」（第 7 条：事件 7、8，ENDEV=8 已完成）。
; (一)(二) 是一条连续的链：(二) 要带着 (一) 拿到的「不可思议的贝壳」才接得到，所以合成一个脚本，(一) 做完接着做 (二)。
; 原版流程（gamedata/npc/jaruga/event/event06n.create、event06_1/2，event07n.create、event07_1~10）：
;   (一) 1. 哥亚山洞窟１楼(20401) 年青人(12,13)：想要能和宠物说话的神奇贝壳 → 按“是”接下（事件 6）
;        2. 卡鲁它那村(4000) 玛丽娜丝的商人(71,97) 免费给「不可思议的贝壳」×2
;        3. 回年青人：带 2 个贝壳交 1 个，送「特洛昆」（敌人编号 44）；只带 1 个就交出唯一的那个，送「呼拔拔」（47）。只能拿其中一只。
;           拿哪只看下面的【设定·宠物】；(一) 做完商人会再送 1 个贝壳，所以选呼拔拔也做得了 (二)。宠物栏要有空位。
;   (二) 4. 同在１楼的乌力斯凯(14,10)（要带贝壳）：请你把信送给住在山顶的乌力美，最好附上鲜花（事件 7）→「乌力斯凯的信」
;        5. ４楼乌力花店(44,13)：带着信、贝壳 →「月光花」
;        6. 山顶(20406) 乌力美(36,34)：收下信和花（ENDEV=7）；再跟她说一次，接下回信（事件 8）→「乌力美的信」
;        7. 回１楼交给乌力斯凯 →「红玉的手环」，任务完成（ENDEV=8）。
; 续跑：先看任务日志，再按身上的贝壳、信、花判断做到哪一步；在洞里就从所在楼层、所在路段接着走。
; 进行中却没带该带的东西去找派任务的人，会跳出“要放弃吗”，脚本一律按“否”。
; 【设定·宠物】年青人的谢礼只能二选一。默认「问我」：带着贝壳走到年青人面前就停下来，你自己决定交几个贝壳、跟他说话。
;   想让脚本直接选，把下面 let 宠物=问我 的「问我」改成：1 特洛昆（交 2 个贝壳里的 1 个）或 2 呼拔拔（只带 1 个贝壳去交）。
let 宠物=问我
call @trip_on
dim tf,0
dim drops,0
ifquest 哥亚山小猪传情任务(二),已完成,done
ifquest 哥亚山小猪传情任务(一),已完成,part2
ifquest 哥亚山小猪传情任务(一),进行中,p1_prog
; ---- (一) 还没接：去１楼找年青人 ----
ifpet 空位,<,1,petfull
ifitem 空位,<,3,bagfull
print 第一步：去哥亚山洞窟１楼找年青人接任务。
call to_ym
talk 年青人
dlgauto YES,6,.err.
delay 600
ifquest 哥亚山小猪传情任务(一),进行中,p1_prog
print 年青人没有派任务，请看对话内容后再跑。
end

label p1_prog
; 选呼拔拔：身上有 1 个贝壳就直接去交（2 个以上先丢到剩 1 个；贝壳是商人免费送的）
if 宠物,=,2|呼拔拔,p1_one
ifitem 不可思议的贝壳,>=,2,p1_give
; 不到 2 个贝壳：去卡鲁它那村找商人要（没有给 2 个，有 1 个再给 1 个）
ifitem 空位,<,2,bagfull
print 第二步：去卡鲁它那村找玛丽娜丝的商人拿贝壳。
call go_merchant
talk 玛丽娜丝的商人
dlgauto YES,6,.err.
delay 600
ifitem 不可思议的贝壳,>=,2,p1_give
print 商人没有给贝壳（背包要留 2 格空位），请看对话内容后再跑。
end
label p1_give
ifpet 空位,<,1,petfull
if 宠物,=,1|特洛昆,p1_give2
if 宠物,!=,问我,p1_pet_unknown
; 不替你选：带着贝壳到年青人面前停下来
call to_ym
label p1_ask
print 年青人的谢礼二选一：交 2 个贝壳里的 1 个 → 特洛昆（手上留 1 个贝壳）；只带 1 个贝壳去交 → 呼拔拔（之后商人会再送 1 个）。
waituser 请自己决定：想要呼拔拔就先丢到只剩 1 个贝壳；再跟年青人说话交贝壳
delay 800
ifquest 哥亚山小猪传情任务(一),已完成,part2
delay 1500
ifquest 哥亚山小猪传情任务(一),已完成,part2
goto p1_ask
label p1_pet_unknown
print 开头的宠物设定看不懂（可以填 1 特洛昆 或 2 呼拔拔），改成停下来让你自己选。
call to_ym
goto p1_ask
label p1_give2
print 第三步：带 2 个贝壳回１楼交给年青人（交 1 个换特洛昆，留 1 个做下一段）。
call to_ym
talk 年青人
dlgauto YES,6,.err.
delay 800
ifquest 哥亚山小猪传情任务(一),已完成,part2
print 年青人没有收下贝壳（宠物栏要有空位），请看对话内容后再跑。
end
; 呼拔拔：只带 1 个贝壳交给年青人
label p1_one
ifpet 空位,<,1,petfull
ifitem 不可思议的贝壳,>=,1,p1_one_has
goto p1_get_shell
label p1_one_has
ifitem 不可思议的贝壳,<,2,p1_one_go
inc drops
if drops,>,5,.err.
print 要换呼拔拔只能带 1 个贝壳：多的先丢掉（(一) 做完商人会再送 1 个）。
doffitem 不可思议的贝壳,1
delay 800
goto p1_one_has
label p1_one_go
print 第三步：带 1 个贝壳回１楼交给年青人（换呼拔拔）。
call to_ym
talk 年青人
dlgauto YES,6,.err.
delay 800
ifquest 哥亚山小猪传情任务(一),已完成,part2
print 年青人没有收下贝壳（宠物栏要有空位），请看对话内容后再跑。
end
label p1_get_shell
ifitem 空位,<,2,bagfull
print 第二步：去卡鲁它那村找玛丽娜丝的商人拿贝壳。
call go_merchant
talk 玛丽娜丝的商人
dlgauto YES,6,.err.
delay 600
ifitem 不可思议的贝壳,>=,1,p1_one_has
print 商人没有给贝壳（背包要留 2 格空位），请看对话内容后再跑。
end

; ================= (二) =================
label part2
ifquest 哥亚山小猪传情任务(二),进行中,p2_prog
ifitem 不可思议的贝壳,<,1,p2_shell
ifitem 空位,<,2,bagfull
print 「哥亚山小猪传情任务(一)」已完成。接着做 (二)：找１楼的乌力斯凯接送信的任务。
call to_sk
talk 乌力斯凯
dlgauto YES,6,.err.
delay 600
ifquest 哥亚山小猪传情任务(二),进行中,p2_prog
print 乌力斯凯没有派任务（要带着不可思议的贝壳），请看对话内容后再跑。
end

label p2_prog
ifitem 不可思议的贝壳,<,1,p2_shell
ifitem 乌力美的信,>=,1,p2_return
ifitem 乌力斯凯的信,>=,1,p2_letter
; 身上没有信：多半是乌力美已经收下信、还没拿回信 → 去山顶找她
print 身上没有信，去山顶找乌力美拿回信。
goto p2_mei
label p2_letter
ifitem 月光花,>=,1,p2_mei
ifitem 空位,<,1,bagfull
print 到４楼乌力花店买月光花（送信要附上鲜花）。
call to_flower
talk 乌力花店
dlgauto YES,6,.err.
delay 600
ifitem 月光花,>=,1,p2_mei
print 花店没有给月光花（背包要留 1 格空位），请看对话内容后再跑。
end
label p2_mei
ifitem 空位,<,1,bagfull
print 上山顶把信和花交给乌力美，再拿她的回信。
call to_mei
talk 乌力美
dlgauto YES,6,.err.
delay 800
ifitem 乌力美的信,>=,1,p2_return
talk 乌力美
dlgauto YES,6,.err.
delay 800
ifitem 乌力美的信,>=,1,p2_return
print 乌力美没有给回信。如果乌力斯凯的信弄丢了，要去１楼找乌力斯凯放弃任务再重接（这一段原版没有补发）。
end
label p2_return
; 乌力斯凯先收回信再给手环，不用空位（服务端 exItemRoom 算的是净增）
print 带乌力美的回信回１楼交给乌力斯凯。
call to_sk
talk 乌力斯凯
dlgauto YES,6,.err.
delay 800
ifquest 哥亚山小猪传情任务(二),已完成,done
print 乌力斯凯没有收下回信，请看对话内容后再跑。
end

; 没有贝壳：(一) 做完后，卡鲁它那村的商人会再送 1 个
label p2_shell
ifitem 空位,<,1,bagfull
print 身上没有不可思议的贝壳，去卡鲁它那村找商人再要一个。
call go_merchant
talk 玛丽娜丝的商人
dlgauto YES,6,.err.
delay 600
ifitem 不可思议的贝壳,>=,1,part2
print 商人没有给贝壳，请看对话内容后再跑。
end

; ================= 移动 =================
; 卡鲁它那村(4000) 玛丽娜丝的商人(71,97) 前面
label go_merchant
qwarp 4000,71,98
waitmap 4000,8,.err.
delay 500
return

; 到１楼年青人(12,13) 前面的 (12,14)；乌力斯凯(14,10) 也在旁边
label to_ym
label to_sk
let tf=20401
call nav
call f1_ym
return
label to_flower
let tf=20404
call nav
call f4_fl
return
label to_mei
let tf=20406
call nav
call f6_mei
return

; nav：走到哥亚山洞窟第 tf 层，在洞里就从所在楼层接着走
label nav
ifmap tf,nav_ok
ifmap 20401,n1
ifmap 20402,n2
ifmap 20403,n3
ifmap 20404,n4
ifmap 20405,n5
ifmap 20406,n6
; 在洞外：加鲁卡(200) (98,425) 是哥亚山洞窟的入口
qwarp 200,98,426
waitmap 200,8,.err.
chmap 98,425,15,.err.
waitmap 20401,8,.err.
goto nav
label n1
call f1_up
chmap 42,10,20,.err.
goto nav
label n2
if tf,>,20402,n2u
call f2_down
chmap 42,10,20,.err.
goto nav
label n2u
call f2_up
chmap 12,7,20,.err.
goto nav
label n3
if tf,>,20403,n3u
call f3_down
chmap 14,5,20,.err.
goto nav
label n3u
call f3_up
chmap 46,31,20,.err.
goto nav
label n4
if tf,>,20404,n4u
call f4_down
chmap 6,35,20,.err.
goto nav
label n4u
call f4_up
chmap 20,7,20,.err.
goto nav
label n5
if tf,>,20405,n5u
call f5_down
chmap 12,29,20,.err.
goto nav
label n5u
call f5_up
chmap 38,9,20,.err.
goto nav
label n6
call f6_down
chmap 23,34,20,.err.
goto nav
label nav_ok
return
; ---- 各楼层路线（路点由地图数据 BFS 算出，每段约 10 步；从离自己最近的路点接着走）----
; 哥亚山洞窟１楼：入口(29,49) … 年青人前(12,14) … 往２楼(42,10)
label f1_ym
ifpos 12,14,1,f1_ym_end
ifpos 22,16,6,f1_ym_6
ifpos 9,18,6,f1_ym_4
ifpos 32,15,6,f1_ym_7
ifpos 9,28,6,f1_ym_3
ifpos 42,10,6,f1_ym_8
ifpos 12,38,6,f1_ym_2
ifpos 21,45,6,f1_ym_1
ifpos 29,49,6,f1_ym_0
print 不在预定路线上（离路点太远），试着直接走向 (12,14)……
walkpos 12,14
goto f1_ym_end
label f1_ym_0
walkpos 21,45
label f1_ym_1
walkpos 12,38
label f1_ym_2
walkpos 9,28
label f1_ym_3
walkpos 9,18
label f1_ym_4
walkpos 12,14
goto f1_ym_end
label f1_ym_8
walkpos 32,15
label f1_ym_7
walkpos 22,16
label f1_ym_6
walkpos 12,14
goto f1_ym_end
label f1_ym_end
return
label f1_up
ifpos 32,15,1,f1_up_end
ifpos 42,10,6,f1_up_8
ifpos 22,16,6,f1_up_6
ifpos 12,14,6,f1_up_5
ifpos 9,18,6,f1_up_4
ifpos 9,28,6,f1_up_3
ifpos 12,38,6,f1_up_2
ifpos 21,45,6,f1_up_1
ifpos 29,49,6,f1_up_0
print 不在预定路线上（离路点太远），试着直接走向 (32,15)……
walkpos 32,15
goto f1_up_end
label f1_up_0
walkpos 21,45
label f1_up_1
walkpos 12,38
label f1_up_2
walkpos 9,28
label f1_up_3
walkpos 9,18
label f1_up_4
walkpos 12,14
label f1_up_5
walkpos 22,16
label f1_up_6
walkpos 32,15
goto f1_up_end
label f1_up_8
walkpos 32,15
goto f1_up_end
label f1_up_end
return
; ２楼：往１楼(42,10) … 往３楼(12,7)
label f2_up
ifpos 15,10,1,f2_up_end
ifpos 12,7,6,f2_up_4
ifpos 22,20,6,f2_up_2
ifpos 32,20,6,f2_up_1
ifpos 42,10,6,f2_up_0
print 不在预定路线上（离路点太远），试着直接走向 (15,10)……
walkpos 15,10
goto f2_up_end
label f2_up_0
walkpos 32,20
label f2_up_1
walkpos 22,20
label f2_up_2
walkpos 15,10
goto f2_up_end
label f2_up_4
walkpos 15,10
goto f2_up_end
label f2_up_end
return
label f2_down
ifpos 32,20,1,f2_down_end
ifpos 22,20,6,f2_down_2
ifpos 42,10,6,f2_down_0
ifpos 15,10,6,f2_down_3
ifpos 12,7,6,f2_down_4
print 不在预定路线上（离路点太远），试着直接走向 (32,20)……
walkpos 32,20
goto f2_down_end
label f2_down_0
walkpos 32,20
goto f2_down_end
label f2_down_4
walkpos 15,10
label f2_down_3
walkpos 22,20
label f2_down_2
walkpos 32,20
goto f2_down_end
label f2_down_end
return
; ３楼：往２楼(14,5) … 往４楼(46,31)
label f3_up
ifpos 40,28,1,f3_up_end
ifpos 46,31,6,f3_up_4
ifpos 30,24,6,f3_up_2
ifpos 20,14,6,f3_up_1
ifpos 14,5,6,f3_up_0
print 不在预定路线上（离路点太远），试着直接走向 (40,28)……
walkpos 40,28
goto f3_up_end
label f3_up_0
walkpos 20,14
label f3_up_1
walkpos 30,24
label f3_up_2
walkpos 40,28
goto f3_up_end
label f3_up_4
walkpos 40,28
goto f3_up_end
label f3_up_end
return
label f3_down
ifpos 20,14,1,f3_down_end
ifpos 30,24,6,f3_down_2
ifpos 14,5,6,f3_down_0
ifpos 40,28,6,f3_down_3
ifpos 46,31,6,f3_down_4
print 不在预定路线上（离路点太远），试着直接走向 (20,14)……
walkpos 20,14
goto f3_down_end
label f3_down_0
walkpos 20,14
goto f3_down_end
label f3_down_4
walkpos 40,28
label f3_down_3
walkpos 30,24
label f3_down_2
walkpos 20,14
goto f3_down_end
label f3_down_end
return
; ４楼：往３楼(6,35) … 乌力花店前(44,14) … 往５楼(20,7)
label f4_fl
ifpos 44,14,1,f4_fl_end
ifpos 34,18,6,f4_fl_7
ifpos 40,18,6,f4_fl_5
ifpos 24,11,6,f4_fl_8
ifpos 38,28,6,f4_fl_4
ifpos 20,7,6,f4_fl_9
ifpos 34,38,6,f4_fl_3
ifpos 25,40,6,f4_fl_2
ifpos 15,43,6,f4_fl_1
ifpos 6,35,6,f4_fl_0
print 不在预定路线上（离路点太远），试着直接走向 (44,14)……
walkpos 44,14
goto f4_fl_end
label f4_fl_0
walkpos 15,43
label f4_fl_1
walkpos 25,40
label f4_fl_2
walkpos 34,38
label f4_fl_3
walkpos 38,28
label f4_fl_4
walkpos 40,18
label f4_fl_5
walkpos 44,14
goto f4_fl_end
label f4_fl_9
walkpos 24,11
label f4_fl_8
walkpos 34,18
label f4_fl_7
walkpos 44,14
goto f4_fl_end
label f4_fl_end
return
label f4_up
ifpos 24,11,1,f4_up_end
ifpos 20,7,6,f4_up_9
ifpos 34,18,6,f4_up_7
ifpos 44,14,6,f4_up_6
ifpos 40,18,6,f4_up_5
ifpos 38,28,6,f4_up_4
ifpos 34,38,6,f4_up_3
ifpos 25,40,6,f4_up_2
ifpos 15,43,6,f4_up_1
ifpos 6,35,6,f4_up_0
print 不在预定路线上（离路点太远），试着直接走向 (24,11)……
walkpos 24,11
goto f4_up_end
label f4_up_0
walkpos 15,43
label f4_up_1
walkpos 25,40
label f4_up_2
walkpos 34,38
label f4_up_3
walkpos 38,28
label f4_up_4
walkpos 40,18
label f4_up_5
walkpos 44,14
label f4_up_6
walkpos 34,18
label f4_up_7
walkpos 24,11
goto f4_up_end
label f4_up_9
walkpos 24,11
goto f4_up_end
label f4_up_end
return
label f4_down
ifpos 15,43,1,f4_down_end
ifpos 25,40,6,f4_down_2
ifpos 6,35,6,f4_down_0
ifpos 34,38,6,f4_down_3
ifpos 38,28,6,f4_down_4
ifpos 40,18,6,f4_down_5
ifpos 44,14,6,f4_down_6
ifpos 34,18,6,f4_down_7
ifpos 24,11,6,f4_down_8
ifpos 20,7,6,f4_down_9
print 不在预定路线上（离路点太远），试着直接走向 (15,43)……
walkpos 15,43
goto f4_down_end
label f4_down_0
walkpos 15,43
goto f4_down_end
label f4_down_9
walkpos 24,11
label f4_down_8
walkpos 34,18
label f4_down_7
walkpos 44,14
label f4_down_6
walkpos 40,18
label f4_down_5
walkpos 38,28
label f4_down_4
walkpos 34,38
label f4_down_3
walkpos 25,40
label f4_down_2
walkpos 15,43
goto f4_down_end
label f4_down_end
return
; ５楼：往４楼(12,29) … 往山顶(38,9)
label f5_up
ifpos 36,14,1,f5_up_end
ifpos 38,9,6,f5_up_5
ifpos 30,24,6,f5_up_3
ifpos 30,34,6,f5_up_2
ifpos 21,36,6,f5_up_1
ifpos 12,29,6,f5_up_0
print 不在预定路线上（离路点太远），试着直接走向 (36,14)……
walkpos 36,14
goto f5_up_end
label f5_up_0
walkpos 21,36
label f5_up_1
walkpos 30,34
label f5_up_2
walkpos 30,24
label f5_up_3
walkpos 36,14
goto f5_up_end
label f5_up_5
walkpos 36,14
goto f5_up_end
label f5_up_end
return
label f5_down
ifpos 21,36,1,f5_down_end
ifpos 30,34,6,f5_down_2
ifpos 12,29,6,f5_down_0
ifpos 30,24,6,f5_down_3
ifpos 36,14,6,f5_down_4
ifpos 38,9,6,f5_down_5
print 不在预定路线上（离路点太远），试着直接走向 (21,36)……
walkpos 21,36
goto f5_down_end
label f5_down_0
walkpos 21,36
goto f5_down_end
label f5_down_5
walkpos 36,14
label f5_down_4
walkpos 30,24
label f5_down_3
walkpos 30,34
label f5_down_2
walkpos 21,36
goto f5_down_end
label f5_down_end
return
; 山顶：往５楼(23,34) … 乌力美前(35,34)
label f6_mei
ifpos 35,34,1,f6_mei_end
ifpos 31,31,6,f6_mei_1
ifpos 23,34,6,f6_mei_0
print 不在预定路线上（离路点太远），试着直接走向 (35,34)……
walkpos 35,34
goto f6_mei_end
label f6_mei_0
walkpos 31,31
label f6_mei_1
walkpos 35,34
goto f6_mei_end
label f6_mei_end
return
label f6_down
ifpos 31,31,1,f6_down_end
ifpos 35,34,6,f6_down_2
ifpos 23,34,6,f6_down_0
print 不在预定路线上（离路点太远），试着直接走向 (31,31)……
walkpos 31,31
goto f6_down_end
label f6_down_0
walkpos 31,31
goto f6_down_end
label f6_down_2
walkpos 31,31
goto f6_down_end
label f6_down_end
return

label petfull
print 宠物栏满了：年青人会送一只宠物，请先空出 1 个宠物栏再跑。
end
label bagfull
print 背包空位不够（至少留 3 格：贝壳 2 个、信、花），请整理后再跑。
end
label done
print 「哥亚山小猪传情任务(一)」「哥亚山小猪传情任务(二)」都已完成。
beep
end
label .err.
print [异常] 走路、换图或对话超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82红利】梦德洞窟 (柯尔克村姑→霍特尔/卡坦接委托→盗贼基地梦德族长→交还保护石)": `; 任务日志「梦德洞窟」（jobdaily 第 8 条：NOWEV=9/10/11 进行中，ENDEV=11 已完成）。
; 原版流程（npc/sainasu/event/event09-12.create、event09、event10、event11、event12）：
;   1. 柯尔克村(1200) 村姑(97,75)：Lv30 以上、完成成人礼，接下事件 9
;   2. 霍特尔村(1300) 村姑(65,65)、卡坦村(1400) 卡坦的年轻人(71,76)：各接下事件 10、11（先后都行）
;   3. 萨伊那斯(100) (443,127) 的盗贼面前说暗号「在卡坦有梦德」进盗贼的基地，B7 打倒挡路的悟（或唐），
;      梦德（族长）(11107 的 24,6) 交出「霍特尔的保护石」「卡坦的保护石」
;   4. 先把卡坦的保护石还给卡坦的年轻人（得谢礼，事件 11 完成 = 任务日志「已完成」），
;      再把霍特尔的保护石还给霍特尔的村姑（得「勾玉」），最后回柯尔克找村姑领「黄色大首饰」。
;      霍特尔的村姑只有卡坦那边先完成后才肯收，所以一定先去卡坦。
; 续跑：先看任务日志；进行中就看身上的保护石，在盗贼基地里就从所在楼层接着走。
; 已接下的委托再找同一个人会问“要放弃吗”，dlgauto 一律按“否”。
; 需要：Lv30 以上、完成成人礼、背包 2 格空位、单人（盗贼的基地不放团队）、打得过悟（Lv60 上下的盗贼一队）。
call @trip_on
let tried=0
ifquest 梦德洞窟,已完成,done_chk
check 人物等级,<,30,lowlv
ifquest 成人礼,已完成,adult_ok
goto no_adult
label adult_ok
check 队伍人数,>,1,in_party
ifquest 梦德洞窟,进行中,in_progress
; ---- 还没接：柯尔克村找村姑 ----
print 第一步：去柯尔克村找村姑接任务。
call go_kuruku
talk 村姑
dlgauto YES,6,.err.
delay 800
ifquest 梦德洞窟,进行中,ask_two
print 村姑没有派任务，请确认等级 30 以上、已完成成人礼。
end

label in_progress
ifitem 卡坦的保护石,>=,1,give_katan
ifitem 霍特尔的保护石,>=,1,give_hotel
ifmap 11101,in_base
ifmap 11102,in_base
ifmap 11103,in_base
ifmap 11104,in_base
ifmap 11105,in_base
ifmap 11106,in_base
ifmap 11107,in_base
; ---- 霍特尔、卡坦接委托（已经接过的会问要不要放弃，按“否”）----
label ask_two
print 第二步：去霍特尔村、卡坦村接下取回保护石的委托。
qwarp 1300,64,65
waitmap 1300,8,.err.
delay 600
talk 村姑
dlgauto YES,6,none
delay 600
qwarp 1400,70,76
waitmap 1400,8,.err.
delay 600
talk 卡坦的年轻人
dlgauto YES,6,none
delay 600
; ---- 进盗贼的基地 ----
label to_base
ifitem 空位,<,2,bagfull
print 第三步：到萨伊那斯 (443,127) 的盗贼面前说暗号，进盗贼的基地找梦德族长。
qwarp 100,441,127
waitmap 100,8,.err.
delay 600
talk 盗贼
delay 600
say 在卡坦有梦德
waitmap 11101,8,.err.
heal 60
label in_base
; 盗贼的基地：走到最底层、打倒挡路的悟（或唐），回来时站在族长面前（共用片段）
call @thief_base
ifitem 空位,<,2,bagfull
talk 族长
dlgauto YES,6,.err.
delay 800
ifitem 卡坦的保护石,>=,1,give_katan
if tried,>,0,no_stone
let tried=1
print 族长没有交出保护石，可能还有委托没接到，回霍特尔、卡坦再问一次。
goto ask_two
label no_stone
print 族长还是没交出保护石，请看对话内容确认三个委托都接下了。
end

; ---- 先还卡坦的保护石（事件 11 完成）----
label give_katan
print 第四步：把卡坦的保护石还给卡坦的年轻人。
qwarp 1400,70,76
waitmap 1400,8,.err.
delay 600
talk 卡坦的年轻人
dlgauto YES,6,.err.
delay 800
ifitem 卡坦的保护石,>=,1,katan_fail
ifitem 霍特尔的保护石,<,1,reward

; ---- 再还霍特尔的保护石 ----
label give_hotel
print 第五步：把霍特尔的保护石还给霍特尔的村姑。
qwarp 1300,64,65
waitmap 1300,8,.err.
delay 600
talk 村姑
dlgauto YES,6,.err.
delay 800
ifitem 霍特尔的保护石,>=,1,hotel_fail

; ---- 回柯尔克领谢礼 ----
label reward
ifitem 空位,<,1,bagfull1
print 第六步：回柯尔克村找村姑领谢礼。
call go_kuruku
talk 村姑
dlgauto YES,6,none
delay 800
ifitem 黄色大首饰,>=,1,done_q
print 柯尔克的村姑没有给谢礼，请看对话内容（要先把两块保护石都还掉）。
end
label done_q
ifquest 梦德洞窟,已完成,done
goto .err.

; 已完成：保护石还没还完、或柯尔克的谢礼还没领时接着做
label done_chk
ifitem 霍特尔的保护石,>=,1,give_hotel
ifitem 黄色大首饰,<,1,reward
label done
; 打挡路盗贼叫出的分身队一路跟到最后（领谢礼不会再遇敌，不会自动解散）：收掉，免得下一条单人任务卡在「请先离开队伍」
check 队伍人数,>,1,done_clear
goto done_msg
label done_clear
say /clone clear
delay 1200
label done_msg
print 「梦德洞窟」已完成（卡坦的谢礼、霍特尔的勾玉、柯尔克的黄色大首饰都领过了）。
beep
end

; 柯尔克村(1200) 村姑(97,75) 旁边
label go_kuruku
qwarp 1200,96,75
waitmap 1200,8,.err.
delay 600
return


label katan_fail
print 卡坦的年轻人没有收下保护石，请看对话内容（背包满了也收不下）。
end
label hotel_fail
print 霍特尔的村姑没有收下保护石：要先把卡坦的保护石还给卡坦的年轻人。
end
label lowlv
print 等级不够：柯尔克的村姑只把这件事托给 30 级以上的人。
end
label no_adult
print 还没完成「成人礼」：这三个村子的人都要先完成成人礼才肯托付。
end
label in_party
print 盗贼的基地不放团队进去，请先离开队伍再跑。
end
label bagfull
print 背包至少要空出 2 格放两块保护石，请整理后再跑。
end
label bagfull1
print 背包要空出 1 格放柯尔克村姑的谢礼，请整理后再跑。
end
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82红利】老人萨顿的请求 (柯奥村萨顿→盗贼的洞窟打三个盗贼→取回三件传家宝)": `; 任务日志「老人萨顿的请求」（jobdaily 第 9 条：NOWEV=13 进行中，ENDEV=13 已完成）。
; 原版流程（gamedata/npc/sainasu/event/event13n.create、event13_1；npc/100/sb_nusu.create、sb_nusu1~3.arg；battle/enemy1.txt 513~515）：
;   1. 柯奥村(1100) (82,112) 进柯奥的民家(1112)，老人萨顿(16,15)：传家的三件神器被盗贼偷走（等级 16 以上）→ 按“是”接下，给「盗贼们的足迹」
;   2. 萨伊那斯(100) (132,421) 进盗贼的洞窟。三个盗贼都是战斗 NPC，要带着足迹才肯打（askbattlemsg 问是否开打）：
;        地下１楼 怪力的小阵(23,51)：Lv36~38 + 宠物，打赢掉「萨顿家的衣服」
;        地下３楼 铁壁的小守(6,63)：Lv36~38 + 宠物，打赢掉「萨顿家的斧头」。他挡在往４楼的单行通道上，要往下走就得打倒他
;        地下５楼 疾风的咪雅(44,41)：Lv38~40 + 宠物，打赢掉「萨顿家的头盔」
;      （掉落机率 100%，直接进背包，背包满了就拿不到；打赢后盗贼消失 300 秒）
;   3. 带三件宝物回去交给萨顿 →「萨顿家的秘药」，任务完成（足迹一起收走）。
; 续跑：先看任务日志；进行中就看三件宝物缺哪件，去对应楼层打那个盗贼；在洞里就从所在楼层接着走。
; 打头目（守护兽、挡路的头目）前依序补满人物和宠物的血 → 骑上骑宠 → 叫出 4 个分身凑满 5 人队 → 刷怪配置；没打过就解散分身队、照同样顺序重来（连续 10 次没打过才放弃）；
;   打赢后不自己解散分身：开「赶路逃跑」，下一场遇敌逃跑时服务端自动解散分身队（脚本正常结束时也会收回）。
; 注意：进行中而且带着足迹时别空手找萨顿，他会问要不要放弃（脚本不会这样做，万一碰到也按“否”）；
;       柯奥村(1100) (86,99) 的“关怀老人的年轻人”会把做完的这个任务清掉，别跟他说话。
call @trip_on
dim tf,0
ifquest 老人萨顿的请求,已完成,done
check 人物等级,<,16,lowlv
ifquest 老人萨顿的请求,进行中,prog
ifitem 空位,<,4,bagfull
print 第一步：去柯奥村找老人萨顿接任务。
call go_saton
talk 老人萨顿
dlgauto YES,6,.err.
delay 600
ifquest 老人萨顿的请求,进行中,prog
print 萨顿没有派任务，请看对话内容后再跑。
end

label prog
ifitem 盗贼们的足迹,<,1,need_fp
label pick
ifitem 萨顿家的衣服,<,1,get1
ifitem 萨顿家的斧头,<,1,get3
ifitem 萨顿家的头盔,<,1,get5
goto give

; 足迹不见了：萨顿会再给一个（进行中、身上没有足迹时）
label need_fp
ifitem 空位,<,1,bagfull
print 身上没有盗贼们的足迹（盗贼只跟带着足迹的人打），回去找萨顿再要一个。
call go_saton
talk 老人萨顿
dlgauto YES,6,.err.
delay 600
ifitem 盗贼们的足迹,>=,1,pick
print 萨顿没有给足迹，请看对话内容后再跑。
end

; ---- 地下１楼：怪力的小阵 ----
label get1
ifitem 空位,<,1,bagfull
print 去盗贼的洞窟地下１楼打怪力的小阵，拿回萨顿家的衣服。
let tf=10701
call nav
call c1_thief
label t1_fight
; 盗贼不在（打赢后消失 5 分钟）就别叫分身：不然 talk 打不起来、iflost 当成没打过，会原地反复叫出 / 解散分身队 10 次
ifnpc 怪力的小阵,t1_go
goto lost_cave
label t1_go
call @boss_on
talk 怪力的小阵
dlgauto YES,6,none
delay 2500
ifitem 萨顿家的衣服,>=,1,t_won
iflost t1_lose,nofight
call @boss_off
goto lost
; ---- 地下３楼：铁壁的小守 ----
label get3
ifitem 空位,<,1,bagfull
print 去盗贼的洞窟地下３楼打铁壁的小守，拿回萨顿家的斧头。
let tf=10703
call nav
call c3_thief
label t3_fight
; 盗贼不在（打赢后消失 5 分钟）就别叫分身：不然 talk 打不起来、iflost 当成没打过，会原地反复叫出 / 解散分身队 10 次
ifnpc 铁壁的小守,t3_go
goto lost_cave
label t3_go
call @boss_on
talk 铁壁的小守
dlgauto YES,6,none
delay 2500
ifitem 萨顿家的斧头,>=,1,t_won
iflost t3_lose,nofight
call @boss_off
goto lost
; ---- 地下５楼：疾风的咪雅 ----
label get5
ifitem 空位,<,1,bagfull
print 去盗贼的洞窟地下５楼打疾风的咪雅，拿回萨顿家的头盔。
let tf=10705
call nav
call c5_thief
label t5_fight
; 盗贼不在（打赢后消失 5 分钟）就别叫分身：不然 talk 打不起来、iflost 当成没打过，会原地反复叫出 / 解散分身队 10 次
ifnpc 疾风的咪雅,t5_go
goto lost_cave
label t5_go
call @boss_on
talk 疾风的咪雅
dlgauto YES,6,none
delay 2500
ifitem 萨顿家的头盔,>=,1,t_won
iflost t5_lose,nofight
call @boss_off
goto lost

; ---- 三件都到手：回柯奥村交给萨顿 ----
label give
; 萨顿先收走三件宝物和足迹再给秘药，背包满也没关系
print 三件传家宝都拿回来了，回柯奥村交给老人萨顿。
call go_saton
talk 老人萨顿
dlgauto YES,6,.err.
delay 800
ifquest 老人萨顿的请求,已完成,done
print 萨顿没有收下，请看对话内容后再跑。
end

label lost
ifmap 10701,lost_cave
ifmap 10702,lost_cave
ifmap 10703,lost_cave
ifmap 10704,lost_cave
ifmap 10705,lost_cave
print 被盗贼打倒了，回到了记录点。请补血、练强一点（或带强一点的宠物）再重跑。
end
label nofight
; 跟盗贼说了话却没打起来：多半是身上没有足迹（任务已完成或足迹丢了）。别原地反复叫分身重打
print 盗贼没有跟你开打（要带着「盗贼们的足迹」才肯打；打赢后盗贼会消失 5 分钟）。请确认后重跑。
end
label lost_cave
print 没有拿到宝物：盗贼不在（打赢后要 5 分钟才会再出现）、背包满了，或没打赢。请等几分钟、确认背包后重跑。
end

; ================= 移动 =================
; 柯奥村(1100) (82,112) 进柯奥的民家(1112)
label go_saton
ifmap 1112,gs_in
qwarp 1100,81,112
waitmap 1100,8,.err.
chmap 82,112,15,.err.
waitmap 1112,8,.err.
label gs_in
walkpos 13,14
return

; nav：走到盗贼的洞窟第 tf 层（只往下走；已经比目标深就出洞重进）
label nav
ifmap tf,nav_ok
ifmap 10701,n1
ifmap 10702,n2
ifmap 10703,n3
ifmap 10704,n4
ifmap 10705,n5
label nav_enter
; 萨伊那斯(100) (132,421) 是盗贼的洞窟入口
qwarp 100,132,422
waitmap 100,8,.err.
chmap 132,421,15,.err.
waitmap 10701,8,.err.
heal 60
goto nav
label n1
call c1_down
chmap 12,4,20,.err.
heal 60
goto nav
label n2
if tf,<,10702,nav_enter
call c2_down
chmap 37,2,20,.err.
heal 60
goto nav
label n3
if tf,<,10703,nav_enter
; 小守站在通往４楼的单行通道(6,63)上：他还在就得先打倒他（打赢后消失 5 分钟）才过得去
call c3_thief
label nav3_fight
ifnpc 铁壁的小守,nav3_go
goto nav3_pass
label nav3_go
call @boss_on
talk 铁壁的小守
dlgauto YES,6,none
delay 2500
iflost nav3_lose,nofight
call @boss_off
label nav3_pass
call c3_down
chmap 6,52,20,.err.
heal 60
goto nav
label n4
if tf,<,10704,nav_enter
call c4_down
chmap 19,45,20,.err.
heal 60
goto nav
label n5
goto nav_enter
label nav_ok
return
; ---- 各楼层路线（路点由地图数据 BFS 算出；从离自己最近的路点接着走）----
; 地下１楼：入口(76,67) … 小阵前(23,52) … 往２楼(12,4)
label c1_thief
ifpos 23,52,1,c1_thief_end
ifpos 13,54,6,c1_thief_11
ifpos 20,50,6,c1_thief_9
ifpos 5,58,6,c1_thief_12
ifpos 10,51,6,c1_thief_8
ifpos 13,68,6,c1_thief_13
ifpos 6,61,6,c1_thief_7
ifpos 23,71,6,c1_thief_14
ifpos 16,71,6,c1_thief_6
ifpos 33,67,6,c1_thief_15
ifpos 26,71,6,c1_thief_5
ifpos 38,58,6,c1_thief_16
ifpos 36,73,6,c1_thief_4
ifpos 44,48,6,c1_thief_17
ifpos 46,73,6,c1_thief_3
ifpos 45,38,6,c1_thief_18
ifpos 56,69,6,c1_thief_2
ifpos 38,32,6,c1_thief_19
ifpos 66,73,6,c1_thief_1
ifpos 28,31,6,c1_thief_20
ifpos 76,67,6,c1_thief_0
ifpos 18,25,6,c1_thief_21
ifpos 12,15,6,c1_thief_22
ifpos 11,5,6,c1_thief_23
ifpos 12,4,6,c1_thief_24
print 不在预定路线上（离路点太远），试着直接走向 (23,52)……
walkpos 23,52
goto c1_thief_end
label c1_thief_0
walkpos 66,73
label c1_thief_1
walkpos 56,69
label c1_thief_2
walkpos 46,73
label c1_thief_3
walkpos 36,73
label c1_thief_4
walkpos 26,71
label c1_thief_5
walkpos 16,71
label c1_thief_6
walkpos 6,61
label c1_thief_7
walkpos 10,51
label c1_thief_8
walkpos 20,50
label c1_thief_9
walkpos 23,52
goto c1_thief_end
label c1_thief_24
walkpos 11,5
label c1_thief_23
walkpos 12,15
label c1_thief_22
walkpos 18,25
label c1_thief_21
walkpos 28,31
label c1_thief_20
walkpos 38,32
label c1_thief_19
walkpos 45,38
label c1_thief_18
walkpos 44,48
label c1_thief_17
walkpos 38,58
label c1_thief_16
walkpos 33,67
label c1_thief_15
walkpos 23,71
label c1_thief_14
walkpos 13,68
label c1_thief_13
walkpos 5,58
label c1_thief_12
walkpos 13,54
label c1_thief_11
walkpos 23,52
goto c1_thief_end
label c1_thief_end
return
label c1_down
ifpos 11,5,1,c1_down_end
ifpos 12,4,6,c1_down_24
ifpos 12,15,6,c1_down_22
ifpos 18,25,6,c1_down_21
ifpos 28,31,6,c1_down_20
ifpos 38,32,6,c1_down_19
ifpos 45,38,6,c1_down_18
ifpos 44,48,6,c1_down_17
ifpos 38,58,6,c1_down_16
ifpos 33,67,6,c1_down_15
ifpos 23,71,6,c1_down_14
ifpos 13,68,6,c1_down_13
ifpos 5,58,6,c1_down_12
ifpos 13,54,6,c1_down_11
ifpos 23,52,6,c1_down_10
ifpos 20,50,6,c1_down_9
ifpos 10,51,6,c1_down_8
ifpos 6,61,6,c1_down_7
ifpos 16,71,6,c1_down_6
ifpos 26,71,6,c1_down_5
ifpos 36,73,6,c1_down_4
ifpos 46,73,6,c1_down_3
ifpos 56,69,6,c1_down_2
ifpos 66,73,6,c1_down_1
ifpos 76,67,6,c1_down_0
print 不在预定路线上（离路点太远），试着直接走向 (11,5)……
walkpos 11,5
goto c1_down_end
label c1_down_0
walkpos 66,73
label c1_down_1
walkpos 56,69
label c1_down_2
walkpos 46,73
label c1_down_3
walkpos 36,73
label c1_down_4
walkpos 26,71
label c1_down_5
walkpos 16,71
label c1_down_6
walkpos 6,61
label c1_down_7
walkpos 10,51
label c1_down_8
walkpos 20,50
label c1_down_9
walkpos 23,52
label c1_down_10
walkpos 13,54
label c1_down_11
walkpos 5,58
label c1_down_12
walkpos 13,68
label c1_down_13
walkpos 23,71
label c1_down_14
walkpos 33,67
label c1_down_15
walkpos 38,58
label c1_down_16
walkpos 44,48
label c1_down_17
walkpos 45,38
label c1_down_18
walkpos 38,32
label c1_down_19
walkpos 28,31
label c1_down_20
walkpos 18,25
label c1_down_21
walkpos 12,15
label c1_down_22
walkpos 11,5
goto c1_down_end
label c1_down_24
walkpos 11,5
goto c1_down_end
label c1_down_end
return
; 地下２楼：(22,3) … 往３楼(37,2)
label c2_down
ifpos 41,6,1,c2_down_end
ifpos 37,2,6,c2_down_9
ifpos 42,16,6,c2_down_7
ifpos 42,26,6,c2_down_6
ifpos 35,32,6,c2_down_5
ifpos 25,29,6,c2_down_4
ifpos 15,24,6,c2_down_3
ifpos 9,19,6,c2_down_2
ifpos 16,13,6,c2_down_1
ifpos 22,3,6,c2_down_0
print 不在预定路线上（离路点太远），试着直接走向 (41,6)……
walkpos 41,6
goto c2_down_end
label c2_down_0
walkpos 16,13
label c2_down_1
walkpos 9,19
label c2_down_2
walkpos 15,24
label c2_down_3
walkpos 25,29
label c2_down_4
walkpos 35,32
label c2_down_5
walkpos 42,26
label c2_down_6
walkpos 42,16
label c2_down_7
walkpos 41,6
goto c2_down_end
label c2_down_9
walkpos 41,6
goto c2_down_end
label c2_down_end
return
; 地下３楼：(64,3) … 小守下方(6,64) …（小守挡路）… 往４楼(6,52)
label c3_thief
ifpos 6,64,1,c3_thief_end
ifpos 6,62,6,c3_thief_13
ifpos 10,75,6,c3_thief_11
ifpos 8,56,6,c3_thief_14
ifpos 20,75,6,c3_thief_10
ifpos 6,52,6,c3_thief_15
ifpos 23,65,6,c3_thief_9
ifpos 27,55,6,c3_thief_8
ifpos 33,46,6,c3_thief_7
ifpos 43,45,6,c3_thief_6
ifpos 53,42,6,c3_thief_5
ifpos 63,41,6,c3_thief_4
ifpos 73,33,6,c3_thief_3
ifpos 73,23,6,c3_thief_2
ifpos 70,13,6,c3_thief_1
ifpos 64,3,6,c3_thief_0
print 不在预定路线上（离路点太远），试着直接走向 (6,64)……
walkpos 6,64
goto c3_thief_end
label c3_thief_0
walkpos 70,13
label c3_thief_1
walkpos 73,23
label c3_thief_2
walkpos 73,33
label c3_thief_3
walkpos 63,41
label c3_thief_4
walkpos 53,42
label c3_thief_5
walkpos 43,45
label c3_thief_6
walkpos 33,46
label c3_thief_7
walkpos 27,55
label c3_thief_8
walkpos 23,65
label c3_thief_9
walkpos 20,75
label c3_thief_10
walkpos 10,75
label c3_thief_11
walkpos 6,64
goto c3_thief_end
label c3_thief_15
walkpos 8,56
label c3_thief_14
walkpos 6,62
label c3_thief_13
walkpos 6,64
goto c3_thief_end
label c3_thief_end
return
label c3_down
ifpos 8,56,1,c3_down_end
ifpos 6,52,6,c3_down_15
ifpos 6,62,6,c3_down_13
ifpos 6,64,6,c3_down_12
ifpos 10,75,6,c3_down_11
ifpos 20,75,6,c3_down_10
ifpos 23,65,6,c3_down_9
ifpos 27,55,6,c3_down_8
ifpos 33,46,6,c3_down_7
ifpos 43,45,6,c3_down_6
ifpos 53,42,6,c3_down_5
ifpos 63,41,6,c3_down_4
ifpos 73,33,6,c3_down_3
ifpos 73,23,6,c3_down_2
ifpos 70,13,6,c3_down_1
ifpos 64,3,6,c3_down_0
print 不在预定路线上（离路点太远），试着直接走向 (8,56)……
walkpos 8,56
goto c3_down_end
label c3_down_0
walkpos 70,13
label c3_down_1
walkpos 73,23
label c3_down_2
walkpos 73,33
label c3_down_3
walkpos 63,41
label c3_down_4
walkpos 53,42
label c3_down_5
walkpos 43,45
label c3_down_6
walkpos 33,46
label c3_down_7
walkpos 27,55
label c3_down_8
walkpos 23,65
label c3_down_9
walkpos 20,75
label c3_down_10
walkpos 10,75
label c3_down_11
walkpos 6,64
label c3_down_12
walkpos 6,62
label c3_down_13
walkpos 8,56
goto c3_down_end
label c3_down_15
walkpos 8,56
goto c3_down_end
label c3_down_end
return
; 地下４楼：(4,26) … 往５楼(19,45)
label c4_down
ifpos 11,36,1,c4_down_end
ifpos 19,45,6,c4_down_2
ifpos 4,26,6,c4_down_0
print 不在预定路线上（离路点太远），试着直接走向 (11,36)……
walkpos 11,36
goto c4_down_end
label c4_down_0
walkpos 11,36
goto c4_down_end
label c4_down_2
walkpos 11,36
goto c4_down_end
label c4_down_end
return
; 地下５楼：(53,74) … 咪雅前(44,42)
label c5_thief
ifpos 44,42,1,c5_thief_end
ifpos 44,36,6,c5_thief_5
ifpos 44,46,6,c5_thief_3
ifpos 41,30,6,c5_thief_6
ifpos 44,56,6,c5_thief_2
ifpos 39,28,6,c5_thief_7
ifpos 44,66,6,c5_thief_1
ifpos 53,74,6,c5_thief_0
print 不在预定路线上（离路点太远），试着直接走向 (44,42)……
walkpos 44,42
goto c5_thief_end
label c5_thief_0
walkpos 44,66
label c5_thief_1
walkpos 44,56
label c5_thief_2
walkpos 44,46
label c5_thief_3
walkpos 44,42
goto c5_thief_end
label c5_thief_7
walkpos 41,30
label c5_thief_6
walkpos 44,36
label c5_thief_5
walkpos 44,42
goto c5_thief_end
label c5_thief_end
return

label lowlv
print 等级不够：萨顿只托付给 16 级以上的人。
end
label bagfull
print 背包空位不够（三件宝物、足迹各占 1 格，战斗也会掉东西），请至少留 4 格再跑。
end
label done
print 「老人萨顿的请求」已完成。
beep
end
; ---- 打输盗贼：补血、重建 5 人分身队再打 ----
label t_won
call @boss_off
goto pick
label t1_lose
call @boss_retry
ifmap 10701,t1_fight
goto lost
label t3_lose
call @boss_retry
ifmap 10703,t3_fight
goto lost
label t5_lose
call @boss_retry
ifmap 10705,t5_fight
goto lost
label nav3_lose
call @boss_retry
ifmap 10703,nav3_fight
goto lost
label .err.
print [异常] 走路、换图或对话超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82红利】恐龙博士(一)(二) (柯奥山小洞窟)": `; 实际是「恐龙博士」任务（jobdaily 第 10、11 条：旗标 15、16），跟「梦德洞窟」任务无关；路线是柯奥山的小洞窟 1F~5F → 博士的研究所(11006)。
; 原版流程（npc/sainasu/event/event15.create、event15_1、event15_2）：
;   恐龙博士(一)：人物 10 级以上找恐龙博士哈鲁(11006 的 11,11) 接下 → 交一只「鲁尼帖斯」→ 随机得一样谢礼道具
;   恐龙博士(二)：(一) 完成、人物 16 级以上再找哈鲁接下 → 交一只「贝鲁卡」→ 得宠物「布克布克」（event15_1 的 GetPet:95）
;   单机：用户 2026-11-27 决定鲁尼帖斯、贝鲁卡抓到即可交、不看等级（原版要 15 级以上、30 级以上，已改成 PET>0-编号），不用练。
; 脚本全包：跑洞窟、接任务；身上没有可交的就自己去抓（鲁尼帖斯在萨伊那斯东边，贝鲁卡在加鲁卡），抓到就去交。
;   出战中、骑乘中的那只绝不交：脚本只算「可交」的（不是出战、不是骑乘），就算你的出战宠 / 骑宠本身就是贝鲁卡，也会另外抓一只来交；
;   服务端也只交非出战、非骑乘的那只（有几只时交等级最低的），不想交的先寄放。
; 抓宠：野外的满血几乎抓不到（捕获率扣「血²/最大血」），等级高的人物一下就打死。所以抓之前先确认装备着「猛毒」精灵（新手猛毒枪就有），
;   没有就去柯奥村的武器店(1101) 买「贝诺美斯Lv1投掷斧头」（110 石币，没有等级限制）装上；
;   再开 ASSA「猛毒抓宠」：先放猛毒每回合磨血（毒不会把它毒死），血到四分之一以下或中毒中就抓；没有目标的遇敌直接逃跑。
;   抓完会把自动抓宠、锁定宠名关掉，「允许抓非 1 级宠」「控血抓宠」「猛毒抓宠」恢复成原来的设定。
; 需要：宠物栏 (一)、(二) 各留 1 格（贝鲁卡交出后空出的那格放谢礼宠物）；石币 110 以上（要买毒精灵时）；打得过 Lv18 左右的怪。
; 进行中却没带合格的宠物去找博士，会跳出“怎么样都没办法吗？”，按“是”会放弃任务；脚本遇到一律按“否”。
; 【设定·交宠】交出去的宠物就没了。默认「问我」：走到博士面前先停下来，等你确认要交的那只在宠物栏（不想交的先寄放），点「续跑」才交。
;   不想每次确认，把下面 let 交宠=问我 的「问我」改成「直接交」。
let 交宠=问我
; 记下抓宠相关的 ASSA 开关，抓完、脚本结束时恢复
call @flags_save
dim t,0
dim resume,0
dim back_fl,0
call @trip_on
ifquest 恐龙博士(二),已完成,done
ifquest 恐龙博士(二),进行中,q2_doing
ifquest 恐龙博士(一),已完成,q2_take
ifquest 恐龙博士(一),进行中,q1_doing
; ---- (一) 还没接 ----
check 人物等级,<,10,low10
call go_doctor
call talk_doctor
delay 600
ifquest 恐龙博士(一),进行中,q1_doing
goto .err.

label q1_doing
ifpet 可交:鲁尼帖斯,<,1,catch1
print 带着鲁尼帖斯去找恐龙博士哈鲁……
call go_doctor
if 交宠,=,直接交|1,q1_give
pause 要把一只鲁尼帖斯交给博士（交了就没了；出战中、骑乘中的不会交，身上有几只时交等级最低的，不想交的先寄放）
; 交之前再确认一次：要交的那只不是出战中、骑乘中的（暂停时可能动过宠物）
ifpet 可交:鲁尼帖斯,<,1,catch1
label q1_give
call talk_doctor
delay 800
ifquest 恐龙博士(一),已完成,q2_take
goto need1

; ---- (一) 完成，接 (二) ----
label q2_take
check 人物等级,<,16,low16
call go_doctor
call talk_doctor
delay 600
ifquest 恐龙博士(二),进行中,q2_doing
goto .err.

label q2_doing
ifpet 可交:贝鲁卡,<,1,catch2
print 带着贝鲁卡去找恐龙博士哈鲁……
call go_doctor
if 交宠,=,直接交|1,q2_give
pause 要把一只贝鲁卡交给博士换布克布克（交了就没了；出战中、骑乘中的不会交，身上有几只时交等级最低的，不想交的先寄放）
ifpet 可交:贝鲁卡,<,1,catch2
label q2_give
call talk_doctor
delay 800
ifquest 恐龙博士(二),已完成,done
goto need2

; ---- 跟博士说话：要放弃吗 → 按“否”，其余一路按“是/确定” ----
label talk_doctor
talk 恐龙博士哈鲁
waitdlg *,0,4,.err.
ifdlg 没办法吗,talk_keep
ifdlg 都不行吗,talk_keep
dlgauto YES,6,.err.
return
label talk_keep
button NO
delay 400
dlgauto YES,3,none
return

; ---- 跑柯奥山的小洞窟到博士的研究所(11006)；在洞里就从所在楼层接着走 ----
label go_doctor
ifmap 11006,f6
ifmap 11005,f5
ifmap 11004,f4
ifmap 11003,f3
ifmap 11002,f2
ifmap 11001,f1
print 去柯奥山的小洞窟找恐龙博士哈鲁……
qwarp 11001,2,43
waitmap 11001,5,.err.
; １楼：入口(1,43) → 往２楼(44,5)
label f1
ifpos 34,5,5,f1w6
ifpos 24,7,5,f1w5
ifpos 14,9,5,f1w4
ifpos 5,14,5,f1w3
ifpos 3,24,5,f1w2
walkpos 4,34
label f1w2
walkpos 3,24
label f1w3
walkpos 5,14
label f1w4
walkpos 14,9
label f1w5
walkpos 24,7
label f1w6
walkpos 34,5
chmap 44,5,15,.err.
waitmap 11002,5,.err.
; ２楼：(46,42) → 往３楼(7,6)
label f2
ifpos 4,13,5,f2w7
ifpos 12,23,5,f2w6
ifpos 21,21,5,f2w5
ifpos 31,11,5,f2w4
ifpos 41,12,5,f2w3
ifpos 43,22,5,f2w2
walkpos 44,32
label f2w2
walkpos 43,22
label f2w3
walkpos 41,12
label f2w4
walkpos 31,11
label f2w5
walkpos 21,21
label f2w6
walkpos 12,23
label f2w7
walkpos 4,13
chmap 7,6,15,.err.
waitmap 11003,5,.err.
; ３楼：(42,3) → 往４楼(6,5)
label f3
ifpos 7,16,5,f3w4
ifpos 17,20,5,f3w3
ifpos 22,11,5,f3w2
walkpos 32,3
label f3w2
walkpos 22,11
label f3w3
walkpos 17,20
label f3w4
walkpos 7,16
chmap 6,5,15,.err.
waitmap 11004,5,.err.
; ４楼：(7,5) → 往５楼(45,3)
label f4
ifpos 43,9,5,f4w8
ifpos 44,19,5,f4w7
ifpos 39,29,5,f4w6
ifpos 39,39,5,f4w5
ifpos 29,39,5,f4w4
ifpos 19,35,5,f4w3
ifpos 15,25,5,f4w2
walkpos 14,15
label f4w2
walkpos 15,25
label f4w3
walkpos 19,35
label f4w4
walkpos 29,39
label f4w5
walkpos 39,39
label f4w6
walkpos 39,29
label f4w7
walkpos 44,19
label f4w8
walkpos 43,9
chmap 45,3,15,.err.
waitmap 11005,5,.err.
; ５楼：(45,30) → 往博士的研究所(7,27)
label f5
ifpos 15,26,5,f5w3
ifpos 25,30,5,f5w2
walkpos 35,32
label f5w2
walkpos 25,30
label f5w3
walkpos 15,26
chmap 7,27,15,.err.
waitmap 11006,5,.err.
; 博士的研究所：(43,3) → 博士(11,11) 附近
label f6
ifpos 17,12,6,f6_ok
ifpos 26,22,5,f6w3
ifpos 36,19,5,f6w2
walkpos 43,13
label f6w2
walkpos 36,19
label f6w3
walkpos 26,22
walkpos 17,12
label f6_ok
return

; ================= 抓宠（抓到即可，不看等级） =================
; 鲁尼帖斯：萨伊那斯(100) 东边 x434~547、y115~176 有 15~18 级的
label catch1
ifpet 空位,<,1,petfull1
call poison
print 去萨伊那斯东边抓鲁尼帖斯（先放猛毒磨血再抓）……
qwarp 100,490,145
waitmap 100,8,.err.
lockpet 鲁尼帖斯
call catch_on
label c1_w
ifpet 可交:鲁尼帖斯,>=,1,c1_ok
ifpet 空位,<,1,c1_full
inc t
if t,>,900,catch_slow
check 原地遇敌,=,0,c1_re
check 人物气,<,20,c1_re
delay 1000
goto c1_w
label c1_re
call catch_resume
goto c1_w
label c1_full
call catch_off
goto petfull1
label c1_ok
call catch_off
print 抓到鲁尼帖斯了，回去交给博士。
goto q1_doing

; 贝鲁卡：加鲁卡(200) x419~485、y619~644 有 16~18 级的
label catch2
ifpet 空位,<,1,petfull2
call poison
print 去加鲁卡抓贝鲁卡（先放猛毒磨血再抓）……
qwarp 200,450,630
waitmap 200,8,.err.
lockpet 贝鲁卡
call catch_on
label c2_w
ifpet 可交:贝鲁卡,>=,1,c2_ok
ifpet 空位,<,1,c2_full
inc t
if t,>,900,catch_slow
check 原地遇敌,=,0,c2_re
check 人物气,<,20,c2_re
delay 1000
goto c2_w
label c2_re
call catch_resume
goto c2_w
label c2_full
call catch_off
goto petfull2
label c2_ok
call catch_off
print 抓到贝鲁卡了，回去交给博士。
goto q2_doing

; ---- 确认装备着猛毒精灵；没有就从背包装上，背包也没有就去柯奥村武器店买 ----
label poison
ifitem 精灵:猛毒,>=,1,poison_ok
ifitem 新手猛毒枪,>=,1,poison_spear
ifitem 贝诺美斯*,>=,1,poison_ben
ifstone <,110,poison_money
ifitem 空位,<,1,poison_bag
print 身上没有猛毒精灵：去柯奥村的武器店买「贝诺美斯Lv1投掷斧头」（110 石币）……
qwarp 1100,52,73
waitmap 1100,8,.err.
chmap 52,72,15,.err.
waitmap 1101,8,.err.
walkpos 16,15
talk 柯奥的武器店
delay 1000
button 买
delay 800
buy 贝诺美斯Lv1投掷斧头,1
delay 800
button 离开
delay 500
button 离开
delay 500
ifitem 贝诺美斯Lv1投掷斧头,<,1,poison_fail
label poison_ben
equip 贝诺美斯
delay 800
goto poison_chk
label poison_spear
equip 新手猛毒枪
delay 800
label poison_chk
ifitem 精灵:猛毒,>=,1,poison_ok
label poison_fail
print 没能买到或装上猛毒精灵的武器，请自己装好有「猛毒的精灵」的武器再重跑。
end
label poison_money
print 买猛毒精灵的武器要 110 石币，石币不够。
end
label poison_bag
print 背包满了，买不了猛毒精灵的武器：请空出 1 格再重跑。
end
label poison_ok
return

; ---- 打开抓宠：记下原来的设定，抓完恢复 ----
label catch_on
heal 80
set 抓非1级宠,1
set 控血抓宠,1
set 猛毒抓宠,1
set 抓一只,1
set 自动抓宠,1
set 赶路逃跑,0
let t=0
eo
return
; 原地遇敌被 ASSA 的安全设置停了（人物血少、出战宠倒下）或气不够放猛毒：回渔村护士补满再回来接着抓
label catch_resume
inc resume
if resume,>,5,catch_paused
stopeo
delay 1500
let back_fl=0
ifmap 100,cr_100
let back_fl=200
label cr_100
qwarp 2000,62,58
waitmap 2000,8,.err.
delay 600
say /ps_nurseheal
delay 1000
if back_fl,=,200,cr_200
qwarp 100,490,145
waitmap 100,8,.err.
goto cr_eo
label cr_200
qwarp 200,450,630
waitmap 200,8,.err.
label cr_eo
eo
return
label catch_off
stopeo
set 自动抓宠,0
lockpet
set 抓一只,0
set 赶路逃跑,1
; 「抓非1级宠」「控血抓宠」「猛毒抓宠」恢复成开跑时的设定
call @flags_restore
return
label catch_paused
call catch_off
print 原地遇敌一直被 ASSA 的安全设置停掉（人物血少、出战宠倒下）：补给后重跑本脚本会接着抓。
end
label catch_slow
call catch_off
print 抓了 15 分钟还没抓到：请确认装备着猛毒精灵、打得过这一带的怪，再重跑。
end
label petfull1
print 宠物栏满了：要留 1 格放抓来的鲁尼帖斯（ESC 随身寄放可以寄放非战宠），整理后重跑。
end
label petfull2
print 宠物栏满了：要留 1 格放抓来的贝鲁卡（交出后空出的那格放谢礼宠物；ESC 随身寄放可以寄放非战宠），整理后重跑。
end
label need1
print 博士没有收下鲁尼帖斯：请确认带着鲁尼帖斯（不是出战中、骑乘中的那只），看对话内容后再重跑。
end
label need2
print 博士没有收下贝鲁卡：请确认带着贝鲁卡（不是出战中、骑乘中的那只），看对话内容后再重跑。
end
label low10
print 恐龙博士(一) 要人物 10 级以上才接得到，先练级再来。
end
label low16
print 恐龙博士(一) 已完成；恐龙博士(二) 要人物 16 级以上才接得到，先练级再来。
end
label done
print 「恐龙博士」(一)(二) 都已完成。
beep
end
; 脚本结束（跑完、打输放弃、出错结束都算；手动按停止不算）：把脚本改过的 ASSA 开关恢复成开跑时的设定
label .end.
call @flags_restore
end
label .err.
print [异常] 走路、换图或对话超时，原地重跑会照任务进度和所在楼层接着做。
end
`,

  "【1.82红利】龙穴之谜全自动 (龙的巢穴1F→7F)": `; 任务日志「龙穴之谜」（jobdaily 第 12 条：NOWEV=17 进行中，ENDEV=17 已完成）。地点是加鲁卡的「龙的巢穴」(20801~20807)，不是拉多拉的大洞窟。
; 原版流程（npc/jaruga/event/event17.create、event17_1~4，genout/wpm_20807_11_37，battle/group1.txt 404~406）：
;   1. 加鲁卡(200) 433,742 进龙的巢穴１楼，守护者(13,63) 交给你「龙的魅力之笛」→ 任务进行中
;   2. 身上带着笛子，４楼才会遇到疾速之龙、５楼刚气之龙、６楼钢格之龙（都是 45~47 级），各掉一颗龙的玉（八成机率）
;   3. 三颗玉都有了，７楼关卡守卫(11,37) 才放行（不能组队进去）；把三颗玉和笛子交给任一条龙换奖励，任务完成：
;      疾速龙 → 龙之衣、刚气龙 → 龙之枪、钢格龙 → 龙之铠（只能选一条龙，选了就拿不到另外两样）
; 续跑：照任务日志和身上的玉判断，在洞里就从所在楼层接着走；缺哪颗玉就在那一层原地遇敌打到掉为止（会开自动战斗）。
; 龙有 45 级以上，建议人物和宠物都够强再来；背包要留空位。
; 【设定·奖励】默认「问我」：走到７楼就停下来，你自己挑一条龙交玉，交完、对话框关掉后脚本接着收尾。
;   想让脚本直接选，把下面 let 奖励=问我 的「问我」改成：1 疾速龙（龙之衣）、2 刚气龙（龙之枪）、3 钢格龙（龙之铠），写龙名或奖励名也行。
let 奖励=问我
; 一路会遇敌：自动战斗＋快速战斗，赶路时普通遇敌直接逃跑（打龙的玉那几段会先关掉赶路逃跑）
call @trip_on
ifquest 龙穴之谜,已完成,done
ifquest 龙穴之谜,进行中,doing
; ---- 还没接：到１楼找守护者 ----
check 人物等级,<,40,weak_warn
goto take
label weak_warn
print 提醒：龙的巢穴里的龙有 45 级以上，人物等级偏低，打不过就先练级。
label take
call go_f1
call guard_talk
delay 600
ifquest 龙穴之谜,进行中,doing
print 守护者没有派任务（背包要留 1 格空位），请确认后再跑。
end

label doing
ifitem 龙的魅力之笛,<,1,need_flute
ifmap 20807,f7
ifmap 20806,f6
ifmap 20805,f5
ifmap 20804,f4
ifmap 20803,f3
ifmap 20802,f2
ifmap 20801,f1
call go_f1
goto f1

; 笛子掉了：回１楼找守护者重新拿（他会直接再给一支）
label need_flute
call go_f1
call guard_talk
delay 600
ifitem 龙的魅力之笛,>=,1,doing
goto .err.

; ================= １楼：入口(33,69) → 往２楼(12,4) =================
label f1
ifpos 7,9,5,f1w10
ifpos 12,19,5,f1w9
ifpos 14,29,5,f1w8
ifpos 24,37,5,f1w7
ifpos 34,30,5,f1w6
ifpos 44,26,5,f1w5
ifpos 47,36,5,f1w4
ifpos 47,46,5,f1w3
ifpos 47,55,5,f1w2
; 在守护者附近就先绕回入口那条路
ifpos 13,63,8,f1_from_guard
goto f1w1
label f1_from_guard
walkpos 14,52
walkpos 24,53
walkpos 34,60
label f1w1
walkpos 37,60
label f1w2
walkpos 47,55
label f1w3
walkpos 47,46
label f1w4
walkpos 47,36
label f1w5
walkpos 44,26
label f1w6
walkpos 34,30
label f1w7
walkpos 24,37
label f1w8
walkpos 14,29
label f1w9
walkpos 12,19
label f1w10
walkpos 7,9
chmap 12,4,15,.err.
waitmap 20802,5,.err.
heal 60

; ================= ２楼：(10,3) → 往３楼(5,40) =================
label f2
ifpos 7,44,5,f2w7
ifpos 17,46,5,f2w6
ifpos 27,43,5,f2w5
ifpos 34,36,5,f2w4
ifpos 27,26,5,f2w3
ifpos 17,20,5,f2w2
walkpos 10,13
label f2w2
walkpos 17,20
label f2w3
walkpos 27,26
label f2w4
walkpos 34,36
label f2w5
walkpos 27,43
label f2w6
walkpos 17,46
label f2w7
walkpos 7,44
chmap 5,40,15,.err.
waitmap 20803,5,.err.
heal 60

; ================= ３楼：(21,7) → 往４楼(37,4) =================
label f3
ifpos 36,5,5,f3w7
ifpos 39,15,5,f3w6
ifpos 40,24,5,f3w5
ifpos 30,22,5,f3w4
ifpos 20,16,5,f3w3
ifpos 10,15,5,f3w2
walkpos 11,6
label f3w2
walkpos 10,15
label f3w3
walkpos 20,16
label f3w4
walkpos 30,22
label f3w5
walkpos 40,24
label f3w6
walkpos 39,15
label f3w7
walkpos 36,5
chmap 37,4,15,.err.
waitmap 20804,5,.err.
heal 60

; ================= ４楼：打疾速之龙拿「疾速的龙的玉」，再往５楼(11,37) =================
label f4
ifitem 疾速的龙的玉,>=,1,f4_go
ifpos 33,4,2,f4_step
goto f4_farm
label f4_step
walkpos 32,14
label f4_farm
print ４楼原地遇敌，打到「疾速的龙的玉」为止……
; 原地打道具的「准头目」：开刷前补满人物和宠物的血、骑上骑宠，不叫分身（那几层多半不能组队）
call @boss_solo
call @trip_on
set 赶路逃跑,0
eo
label f4_loop
ifitem 疾速的龙的玉,>=,1,f4_got
ifitem 龙的魅力之笛,<,1,lost_flute
ifmap 20804,f4_wait
goto left_floor
label f4_wait
; 被服务端停掉（例如血量低于两成）就重新打开原地遇敌
set 赶路逃跑,0
eo
delay 2000
goto f4_loop
label f4_got
stopeo
set 赶路逃跑,1
label f4_go
ifpos 13,36,5,f4w5
ifpos 23,38,5,f4w4
ifpos 30,34,5,f4w3
ifpos 31,24,5,f4w2
walkpos 32,14
label f4w2
walkpos 31,24
label f4w3
walkpos 30,34
label f4w4
walkpos 23,38
label f4w5
walkpos 13,36
chmap 11,37,15,.err.
waitmap 20805,5,.err.
heal 60

; ================= ５楼：打刚气之龙拿「刚气的龙的玉」，再往６楼(44,21) =================
label f5
ifitem 刚气的龙的玉,>=,1,f5_go
ifpos 36,3,2,f5_step
goto f5_farm
label f5_step
walkpos 33,13
label f5_farm
print ５楼原地遇敌，打到「刚气的龙的玉」为止……
; 原地打道具的「准头目」：开刷前补满人物和宠物的血、骑上骑宠，不叫分身（那几层多半不能组队）
call @boss_solo
set 自动战斗,1
set 赶路逃跑,0
eo
label f5_loop
ifitem 刚气的龙的玉,>=,1,f5_got
ifitem 龙的魅力之笛,<,1,lost_flute
ifmap 20805,f5_wait
goto left_floor
label f5_wait
; 被服务端停掉（例如血量低于两成）就重新打开原地遇敌
set 赶路逃跑,0
eo
delay 2000
goto f5_loop
label f5_got
stopeo
set 赶路逃跑,1
label f5_go
ifpos 43,24,5,f5w11
ifpos 45,34,5,f5w10
ifpos 36,42,5,f5w9
ifpos 26,45,5,f5w8
ifpos 16,46,5,f5w7
ifpos 6,45,5,f5w6
ifpos 3,35,5,f5w5
ifpos 8,26,5,f5w4
ifpos 18,26,5,f5w3
ifpos 28,21,5,f5w2
walkpos 33,13
label f5w2
walkpos 28,21
label f5w3
walkpos 18,26
label f5w4
walkpos 8,26
label f5w5
walkpos 3,35
label f5w6
walkpos 6,45
label f5w7
walkpos 16,46
label f5w8
walkpos 26,45
label f5w9
walkpos 36,42
label f5w10
walkpos 45,34
label f5w11
walkpos 43,24
chmap 44,21,15,.err.
waitmap 20806,5,.err.
heal 60

; ================= ６楼：打钢格之龙拿「钢格的龙的玉」，再往７楼(46,12) =================
label f6
ifitem 钢格的龙的玉,>=,1,f6_go
ifpos 46,32,2,f6_step
goto f6_farm
label f6_step
walkpos 36,30
label f6_farm
print ６楼原地遇敌，打到「钢格的龙的玉」为止……
; 原地打道具的「准头目」：开刷前补满人物和宠物的血、骑上骑宠，不叫分身（那几层多半不能组队）
call @boss_solo
set 自动战斗,1
set 赶路逃跑,0
eo
label f6_loop
ifitem 钢格的龙的玉,>=,1,f6_got
ifitem 龙的魅力之笛,<,1,lost_flute
ifmap 20806,f6_wait
goto left_floor
label f6_wait
; 被服务端停掉（例如血量低于两成）就重新打开原地遇敌
set 赶路逃跑,0
eo
delay 2000
goto f6_loop
label f6_got
stopeo
set 赶路逃跑,1
label f6_go
; 前面几层的玉要是不齐（例如中途掉了），先回去补，免得到了７楼守卫不让过
ifitem 疾速的龙的玉,<,1,miss_orb
ifitem 刚气的龙的玉,<,1,miss_orb
ifpos 36,11,5,f6w10
ifpos 26,12,5,f6w9
ifpos 16,3,5,f6w8
ifpos 6,6,5,f6w7
ifpos 3,16,5,f6w6
ifpos 6,26,5,f6w5
ifpos 6,36,5,f6w4
ifpos 16,33,5,f6w3
ifpos 26,32,5,f6w2
walkpos 36,30
label f6w2
walkpos 26,32
label f6w3
walkpos 16,33
label f6w4
walkpos 6,36
label f6w5
walkpos 6,26
label f6w6
walkpos 3,16
label f6w7
walkpos 6,6
label f6w8
walkpos 16,3
label f6w9
walkpos 26,12
label f6w10
walkpos 36,11
chmap 46,12,15,.err.
waitmap 20807,5,.err.
heal 60

; ================= ７楼：关卡守卫放行 → 找龙交玉 =================
label f7
ifitem 疾速的龙的玉,<,1,miss_orb
ifitem 刚气的龙的玉,<,1,miss_orb
ifitem 钢格的龙的玉,<,1,miss_orb
; 关卡外面是入口旁的小空地（x1~10、y36~43），在里面就直接去找龙
ifpos 1..10,36..43,f7_out
goto f7_in
label f7_out
check 队伍人数,>,1,party_warn
talk 守卫
dlgauto YES,5,.err.
waitpos 13,35,6,.err.
label f7_in
walkpos 23,26
walkpos 33,18
; 疾速龙(7,8)=龙之衣、刚气龙(23,6)=龙之枪、钢格龙(41,14)=龙之铠，只能选一条
if 奖励,=,1|疾速龙|疾速|龙之衣,dragon1
if 奖励,=,2|刚气龙|刚气|龙之枪,dragon2
if 奖励,=,3|钢格龙|钢格|龙之铠,dragon3
if 奖励,!=,问我,dragon_unknown
label dragon_ask
print ７楼三条龙：西边疾速龙(7,8) 给龙之衣、中间刚气龙(23,6) 给龙之枪、东边钢格龙(41,14) 给龙之铠，只能选一条。
waituser 请自己走到想选的那条龙旁边说话、交出三颗龙的玉和笛子
delay 800
ifquest 龙穴之谜,已完成,done
delay 1500
ifquest 龙穴之谜,已完成,done
goto dragon_ask
label dragon_unknown
print 开头的奖励设定看不懂，改成停下来让你自己选（可以填 1~3 或龙名、奖励名）。
goto dragon_ask
label dragon1
; 疾速龙在西边小间，从 (33,18) 看不到它（附近 NPC 名单只有画面内的），先沿 (20,21)→(10,21)→(9,12) 走过去再说话
walkpos 20,21
walkpos 10,21
walkpos 9,12
talk 疾速龙
goto dragon_give
label dragon2
talk 刚气龙
goto dragon_give
label dragon3
talk 钢格龙
label dragon_give
waitdlg *,0,4,.err.
dlgauto YES,5,.err.
delay 800
ifquest 龙穴之谜,已完成,done
goto .err.

; ---- 到龙的巢穴１楼 ----
label go_f1
ifmap 20801,go_f1_ok
qwarp 200,432,742
waitmap 200,5,.err.
chmap 433,742,10,.err.
waitmap 20801,5,.err.
heal 60
label go_f1_ok
return

; ---- 跟守护者说话（接任务 / 补笛子）----
label guard_talk
ifpos 13,63,6,guard_near
walkpos 30,59
walkpos 20,50
walkpos 12,56
label guard_near
talk 守护者
waitdlg *,0,4,.err.
ifdlg 丧失信心,guard_keep
dlgauto YES,5,.err.
return
label guard_keep
button NO
delay 400
dlgauto YES,3,none
return

label miss_orb
stopeo
set 赶路逃跑,1
print 三颗龙的玉还没凑齐（疾速在４楼、刚气在５楼、钢格在６楼）。请回到缺的那一层后重跑本脚本，会在那一层原地遇敌补打。
end
label party_warn
print ７楼关卡守卫不让组队通过，请先离队（分身也要解散）再重跑。
end
label lost_flute
stopeo
set 赶路逃跑,1
print 身上没有龙的魅力之笛，龙不会出现。重跑本脚本会回１楼找守护者补一支。
end
label left_floor
stopeo
set 赶路逃跑,1
print 离开了打龙的楼层（可能战败回村），请回复后重跑本脚本。
end
label done
print 「龙穴之谜」已完成。
beep
end
label .err.
print [异常] 走路、换图或对话超时（背包要留空位），原地重跑会照任务进度和所在楼层接着做。
end
`,

  "【1.82红利】伐木任务 (乌鲁力村樵夫巴尔→阿鲁姆山洞窟哈恩造斧→回交巴尔)": `; 任务日志「伐木任务」（jobdaily 第 13 条：事件 18、19，ENDEV=18 已完成）。
; 流程（gamedata/npc/jaruga/event/20501ev.create、20501ev1/3）：
;   1. 乌鲁力村(3300) 樵夫巴尔(60,75)：斧头断了（等级 15 以上）→ 按“是”接下（事件 18），给「斧头制作依赖书」
;   2. 加鲁卡(200) (396,821) 进阿鲁姆山的洞窟。这是“螺旋洞窟”：每层分成两半，入口这半一路通到地下７楼，
;      再从地下７楼另一半一路往上，地下１楼(8,53) 才通到哈恩的锻冶场(20508)。
;      造斧专家哈恩(12,11)：看了依赖书按“是”，直接收走依赖书、给「哈恩的斧头」（事件 19 完成）
;   3. 锻冶场出洞（快捷传送），回乌鲁力村交给巴尔 →「巴尔的推荐书」「折断的斧头」，任务完成（ENDEV=18）。
;      （推荐书拿去加加的木材商人赛尚打工收集木材，那是另一段不记任务日志的打工，本脚本不做。）
; 单机：用户 2026-11-27 决定取消装水那一趟——原版哈恩先给空壶，要到地下７楼找看守用水的科巴尔特装满水、
;   再走回锻冶场才换斧头；现在洞窟只走一趟（往下到７楼，再从另一半往上到锻冶场）。
; 续跑：先看任务日志，再看身上有斧头还是依赖书；在洞里就从所在楼层、所在的那一半接着走。
;   旧存档身上还有「哈恩的壶」（空的满的都一样）：照样带依赖书去找哈恩，他会连壶一起收回、给斧头。
; 注意：进行中带着依赖书别去找巴尔，他会问要不要放弃（脚本不会这样做，万一碰到也按“否”）；
;       乌鲁力村(46,55) 喜欢八卦的年轻人会把做完的这个任务清掉，别跟他说话。
call @trip_on
dim comp,0
ifquest 伐木任务,已完成,done
check 人物等级,<,15,lowlv
ifquest 伐木任务,进行中,prog
ifitem 空位,<,2,bagfull
print 第一步：去乌鲁力村找樵夫巴尔接任务。
call go_bal
talk 樵夫巴尔
dlgauto YES,6,.err.
delay 600
ifquest 伐木任务,进行中,prog
print 巴尔没有派任务，请看对话内容后再跑。
end

label prog
ifitem 哈恩的斧头,>=,1,to_bal
ifitem 斧头制作依赖书,>=,1,to_hahn
; 没有依赖书（旧存档只剩壶也一样）：巴尔会补发依赖书（进行中、身上没有依赖书时）
ifitem 空位,<,1,bagfull
print 身上没有斧头制作依赖书，回乌鲁力村找巴尔再要一张。
call go_bal
talk 樵夫巴尔
dlgauto YES,6,.err.
delay 600
ifitem 斧头制作依赖书,>=,1,to_hahn
print 巴尔没有补发依赖书，请看对话内容后再跑。
end

; ---- 带依赖书找哈恩，直接拿斧头 ----
label to_hahn
ifitem 空位,<,1,bagfull
print 第二步：穿过阿鲁姆山的螺旋洞窟（下到７楼再从另一边上来）去锻冶场，把依赖书交给造斧专家哈恩换斧头。
call nav
call talk_hahn
ifitem 哈恩的斧头,>=,1,to_bal
print 哈恩没有给斧头（背包要留 1 格空位），请看对话内容后再跑。
end

; ---- 带斧头回乌鲁力村交给巴尔 ----
label to_bal
; 巴尔收走斧头、给推荐书和折断的斧头：净增 1 格
ifitem 空位,<,1,bagfull
print 第三步：带哈恩的斧头回乌鲁力村交给樵夫巴尔。
call go_bal
talk 樵夫巴尔
dlgauto YES,6,.err.
delay 800
ifquest 伐木任务,已完成,done
print 巴尔没有收下斧头（背包要留 1 格空位），请看对话内容后再跑。
end

; ================= 移动 =================
label go_bal
qwarp 3300,59,75
waitmap 3300,8,.err.
delay 500
return

label talk_hahn
walkpos 12,12
talk 造斧专家哈恩
dlgauto YES,6,.err.
delay 800
return

; nav：去哈恩的锻冶场。在洞里就从所在楼层、所在那一半接着走
label nav
ifmap 20508,nv_s
ifmap 20507,nv_7
ifmap 20501,nv_1
ifmap 20502,nv_2
ifmap 20503,nv_3
ifmap 20504,nv_4
ifmap 20505,nv_5
ifmap 20506,nv_6
; 在洞外：加鲁卡(200) (396,821) 是阿鲁姆山的洞窟入口
qwarp 200,396,822
waitmap 200,8,.err.
chmap 396,821,15,.err.
waitmap 20501,8,.err.
goto nav
label nv_s
return
label nv_7
call w7_b
chmap 56,5,20,.err.
goto nav
label lostpos
print 认不出在这一层的哪一半（离预定路线太远）。请走回楼梯口附近再重跑。
end
label nv_1
call det_odd
if comp,=,1,nv_1_1
if comp,=,2,nv_1_2
goto lostpos
label nv_1_1
call c1_to_27_22
chmap 27,22,20,.err.
goto nav
label nv_1_2
call c2_to_8_53
chmap 8,53,20,.err.
goto nav
label nv_2
call det_even
if comp,=,1,nv_2_1
if comp,=,2,nv_2_2
goto lostpos
label nv_2_1
call d1_to_8_53
chmap 8,53,20,.err.
goto nav
label nv_2_2
call d2_to_37_34
chmap 37,34,20,.err.
goto nav
label nv_3
call det_odd
if comp,=,1,nv_3_1
if comp,=,2,nv_3_2
goto lostpos
label nv_3_1
call c1_to_56_5
chmap 56,5,20,.err.
goto nav
label nv_3_2
call c2_to_37_34
chmap 37,34,20,.err.
goto nav
label nv_4
call det_even
if comp,=,1,nv_4_1
if comp,=,2,nv_4_2
goto lostpos
label nv_4_1
call d1_to_27_22
chmap 27,22,20,.err.
goto nav
label nv_4_2
call d2_to_56_5
chmap 56,5,20,.err.
goto nav
label nv_5
call det_odd
if comp,=,1,nv_5_1
if comp,=,2,nv_5_2
goto lostpos
label nv_5_1
call c1_to_27_22
chmap 27,22,20,.err.
goto nav
label nv_5_2
call c2_to_8_53
chmap 8,53,20,.err.
goto nav
label nv_6
call det_even
if comp,=,1,nv_6_1
if comp,=,2,nv_6_2
goto lostpos
label nv_6_1
call d1_to_8_53
chmap 8,53,20,.err.
goto nav
label nv_6_2
call d2_to_37_34
chmap 37,34,20,.err.
goto nav
; ---- 分辨在这一层的哪一半 ----
label det_odd
let comp=0
ifpos 56,5,2,det_odd_1
ifpos 53,7,2,det_odd_1
ifpos 50,7,2,det_odd_1
ifpos 47,7,2,det_odd_1
ifpos 44,7,2,det_odd_1
ifpos 41,7,2,det_odd_1
ifpos 38,7,2,det_odd_1
ifpos 35,7,2,det_odd_1
ifpos 32,7,2,det_odd_1
ifpos 29,7,2,det_odd_1
ifpos 26,7,2,det_odd_1
ifpos 23,7,2,det_odd_1
ifpos 20,7,2,det_odd_1
ifpos 17,7,2,det_odd_1
ifpos 14,7,2,det_odd_1
ifpos 11,8,2,det_odd_1
ifpos 8,9,2,det_odd_1
ifpos 8,12,2,det_odd_1
ifpos 8,15,2,det_odd_1
ifpos 8,18,2,det_odd_1
ifpos 8,21,2,det_odd_1
ifpos 8,24,2,det_odd_1
ifpos 8,27,2,det_odd_1
ifpos 8,30,2,det_odd_1
ifpos 8,33,2,det_odd_1
ifpos 8,36,2,det_odd_1
ifpos 9,39,2,det_odd_1
ifpos 10,42,2,det_odd_1
ifpos 13,42,2,det_odd_1
ifpos 16,42,2,det_odd_1
ifpos 19,42,2,det_odd_1
ifpos 22,42,2,det_odd_1
ifpos 25,42,2,det_odd_1
ifpos 28,42,2,det_odd_1
ifpos 31,42,2,det_odd_1
ifpos 34,42,2,det_odd_1
ifpos 37,42,2,det_odd_1
ifpos 40,42,2,det_odd_1
ifpos 43,42,2,det_odd_1
ifpos 44,39,2,det_odd_1
ifpos 44,36,2,det_odd_1
ifpos 44,33,2,det_odd_1
ifpos 44,30,2,det_odd_1
ifpos 42,27,2,det_odd_1
ifpos 39,26,2,det_odd_1
ifpos 36,26,2,det_odd_1
ifpos 33,26,2,det_odd_1
ifpos 30,25,2,det_odd_1
ifpos 27,22,2,det_odd_1
ifpos 8,53,2,det_odd_2
ifpos 11,53,2,det_odd_2
ifpos 14,53,2,det_odd_2
ifpos 17,53,2,det_odd_2
ifpos 20,53,2,det_odd_2
ifpos 23,53,2,det_odd_2
ifpos 26,53,2,det_odd_2
ifpos 29,53,2,det_odd_2
ifpos 32,53,2,det_odd_2
ifpos 35,53,2,det_odd_2
ifpos 38,53,2,det_odd_2
ifpos 41,53,2,det_odd_2
ifpos 44,53,2,det_odd_2
ifpos 47,53,2,det_odd_2
ifpos 50,52,2,det_odd_2
ifpos 52,50,2,det_odd_2
ifpos 53,47,2,det_odd_2
ifpos 53,44,2,det_odd_2
ifpos 53,41,2,det_odd_2
ifpos 53,38,2,det_odd_2
ifpos 53,35,2,det_odd_2
ifpos 53,32,2,det_odd_2
ifpos 53,29,2,det_odd_2
ifpos 53,26,2,det_odd_2
ifpos 53,23,2,det_odd_2
ifpos 53,20,2,det_odd_2
ifpos 53,17,2,det_odd_2
ifpos 51,15,2,det_odd_2
ifpos 48,15,2,det_odd_2
ifpos 45,15,2,det_odd_2
ifpos 42,15,2,det_odd_2
ifpos 39,15,2,det_odd_2
ifpos 36,15,2,det_odd_2
ifpos 33,15,2,det_odd_2
ifpos 30,15,2,det_odd_2
ifpos 27,15,2,det_odd_2
ifpos 24,15,2,det_odd_2
ifpos 21,16,2,det_odd_2
ifpos 19,18,2,det_odd_2
ifpos 19,21,2,det_odd_2
ifpos 19,24,2,det_odd_2
ifpos 19,27,2,det_odd_2
ifpos 20,30,2,det_odd_2
ifpos 22,32,2,det_odd_2
ifpos 25,32,2,det_odd_2
ifpos 28,32,2,det_odd_2
ifpos 31,32,2,det_odd_2
ifpos 34,32,2,det_odd_2
ifpos 37,34,2,det_odd_2
return
label det_odd_1
let comp=1
return
label det_odd_2
let comp=2
return
label det_even
let comp=0
ifpos 27,22,2,det_even_1
ifpos 28,25,2,det_even_1
ifpos 28,28,2,det_even_1
ifpos 28,31,2,det_even_1
ifpos 28,34,2,det_even_1
ifpos 28,37,2,det_even_1
ifpos 28,40,2,det_even_1
ifpos 30,42,2,det_even_1
ifpos 33,42,2,det_even_1
ifpos 36,42,2,det_even_1
ifpos 39,42,2,det_even_1
ifpos 42,42,2,det_even_1
ifpos 44,40,2,det_even_1
ifpos 44,37,2,det_even_1
ifpos 44,34,2,det_even_1
ifpos 44,31,2,det_even_1
ifpos 44,28,2,det_even_1
ifpos 44,25,2,det_even_1
ifpos 44,22,2,det_even_1
ifpos 44,19,2,det_even_1
ifpos 44,16,2,det_even_1
ifpos 44,13,2,det_even_1
ifpos 44,10,2,det_even_1
ifpos 42,7,2,det_even_1
ifpos 39,7,2,det_even_1
ifpos 36,7,2,det_even_1
ifpos 33,7,2,det_even_1
ifpos 30,7,2,det_even_1
ifpos 27,7,2,det_even_1
ifpos 24,7,2,det_even_1
ifpos 21,7,2,det_even_1
ifpos 18,7,2,det_even_1
ifpos 15,7,2,det_even_1
ifpos 12,7,2,det_even_1
ifpos 9,8,2,det_even_1
ifpos 8,11,2,det_even_1
ifpos 8,14,2,det_even_1
ifpos 8,17,2,det_even_1
ifpos 8,20,2,det_even_1
ifpos 8,23,2,det_even_1
ifpos 8,26,2,det_even_1
ifpos 8,29,2,det_even_1
ifpos 8,32,2,det_even_1
ifpos 8,35,2,det_even_1
ifpos 8,38,2,det_even_1
ifpos 8,41,2,det_even_1
ifpos 8,44,2,det_even_1
ifpos 8,47,2,det_even_1
ifpos 8,50,2,det_even_1
ifpos 8,53,2,det_even_1
ifpos 56,5,2,det_even_2
ifpos 56,8,2,det_even_2
ifpos 56,11,2,det_even_2
ifpos 56,14,2,det_even_2
ifpos 56,17,2,det_even_2
ifpos 56,20,2,det_even_2
ifpos 56,23,2,det_even_2
ifpos 56,26,2,det_even_2
ifpos 56,29,2,det_even_2
ifpos 56,32,2,det_even_2
ifpos 56,35,2,det_even_2
ifpos 56,38,2,det_even_2
ifpos 56,41,2,det_even_2
ifpos 56,44,2,det_even_2
ifpos 56,47,2,det_even_2
ifpos 54,50,2,det_even_2
ifpos 51,53,2,det_even_2
ifpos 48,54,2,det_even_2
ifpos 45,54,2,det_even_2
ifpos 42,54,2,det_even_2
ifpos 39,54,2,det_even_2
ifpos 36,54,2,det_even_2
ifpos 33,54,2,det_even_2
ifpos 30,54,2,det_even_2
ifpos 27,54,2,det_even_2
ifpos 24,54,2,det_even_2
ifpos 21,53,2,det_even_2
ifpos 18,50,2,det_even_2
ifpos 18,47,2,det_even_2
ifpos 18,44,2,det_even_2
ifpos 18,41,2,det_even_2
ifpos 18,38,2,det_even_2
ifpos 18,35,2,det_even_2
ifpos 18,32,2,det_even_2
ifpos 18,29,2,det_even_2
ifpos 18,26,2,det_even_2
ifpos 18,23,2,det_even_2
ifpos 18,20,2,det_even_2
ifpos 19,17,2,det_even_2
ifpos 22,14,2,det_even_2
ifpos 25,13,2,det_even_2
ifpos 28,13,2,det_even_2
ifpos 31,13,2,det_even_2
ifpos 34,16,2,det_even_2
ifpos 37,19,2,det_even_2
ifpos 37,22,2,det_even_2
ifpos 37,25,2,det_even_2
ifpos 37,28,2,det_even_2
ifpos 37,31,2,det_even_2
ifpos 37,34,2,det_even_2
return
label det_even_1
let comp=1
return
label det_even_2
let comp=2
return
; ---- 各半边的路线（路点由地图数据 BFS 算出，每段约 11 步；两端是楼梯，只拿来判断位置）----
label c1_to_27_22
ifpos 28,23,1,c1_to_27_22_end
ifpos 27,22,6,c1_to_27_22_14
ifpos 39,26,6,c1_to_27_22_12
ifpos 44,35,6,c1_to_27_22_11
ifpos 39,42,6,c1_to_27_22_10
ifpos 28,42,6,c1_to_27_22_9
ifpos 17,42,6,c1_to_27_22_8
ifpos 8,38,6,c1_to_27_22_7
ifpos 8,27,6,c1_to_27_22_6
ifpos 8,16,6,c1_to_27_22_5
ifpos 12,7,6,c1_to_27_22_4
ifpos 23,7,6,c1_to_27_22_3
ifpos 34,7,6,c1_to_27_22_2
ifpos 45,7,6,c1_to_27_22_1
ifpos 56,5,6,c1_to_27_22_0
print 不在预定路线上（离路点太远），试着直接走向 (28,23)……
walkpos 28,23
goto c1_to_27_22_end
label c1_to_27_22_0
walkpos 45,7
label c1_to_27_22_1
walkpos 34,7
label c1_to_27_22_2
walkpos 23,7
label c1_to_27_22_3
walkpos 12,7
label c1_to_27_22_4
walkpos 8,16
label c1_to_27_22_5
walkpos 8,27
label c1_to_27_22_6
walkpos 8,38
label c1_to_27_22_7
walkpos 17,42
label c1_to_27_22_8
walkpos 28,42
label c1_to_27_22_9
walkpos 39,42
label c1_to_27_22_10
walkpos 44,35
label c1_to_27_22_11
walkpos 39,26
label c1_to_27_22_12
walkpos 28,23
goto c1_to_27_22_end
label c1_to_27_22_14
walkpos 28,23
goto c1_to_27_22_end
label c1_to_27_22_end
return
label c1_to_56_5
ifpos 45,7,1,c1_to_56_5_end
ifpos 34,7,6,c1_to_56_5_2
ifpos 56,5,6,c1_to_56_5_0
ifpos 23,7,6,c1_to_56_5_3
ifpos 12,7,6,c1_to_56_5_4
ifpos 8,16,6,c1_to_56_5_5
ifpos 8,27,6,c1_to_56_5_6
ifpos 8,38,6,c1_to_56_5_7
ifpos 17,42,6,c1_to_56_5_8
ifpos 28,42,6,c1_to_56_5_9
ifpos 39,42,6,c1_to_56_5_10
ifpos 44,35,6,c1_to_56_5_11
ifpos 39,26,6,c1_to_56_5_12
ifpos 28,23,6,c1_to_56_5_13
ifpos 27,22,6,c1_to_56_5_14
print 不在预定路线上（离路点太远），试着直接走向 (45,7)……
walkpos 45,7
goto c1_to_56_5_end
label c1_to_56_5_0
walkpos 45,7
goto c1_to_56_5_end
label c1_to_56_5_14
walkpos 28,23
label c1_to_56_5_13
walkpos 39,26
label c1_to_56_5_12
walkpos 44,35
label c1_to_56_5_11
walkpos 39,42
label c1_to_56_5_10
walkpos 28,42
label c1_to_56_5_9
walkpos 17,42
label c1_to_56_5_8
walkpos 8,38
label c1_to_56_5_7
walkpos 8,27
label c1_to_56_5_6
walkpos 8,16
label c1_to_56_5_5
walkpos 12,7
label c1_to_56_5_4
walkpos 23,7
label c1_to_56_5_3
walkpos 34,7
label c1_to_56_5_2
walkpos 45,7
goto c1_to_56_5_end
label c1_to_56_5_end
return
label c2_to_37_34
ifpos 36,33,1,c2_to_37_34_end
ifpos 37,34,6,c2_to_37_34_14
ifpos 25,32,6,c2_to_37_34_12
ifpos 19,25,6,c2_to_37_34_11
ifpos 22,16,6,c2_to_37_34_10
ifpos 33,15,6,c2_to_37_34_9
ifpos 44,15,6,c2_to_37_34_8
ifpos 53,18,6,c2_to_37_34_7
ifpos 53,29,6,c2_to_37_34_6
ifpos 53,40,6,c2_to_37_34_5
ifpos 52,51,6,c2_to_37_34_4
ifpos 41,53,6,c2_to_37_34_3
ifpos 30,53,6,c2_to_37_34_2
ifpos 19,53,6,c2_to_37_34_1
ifpos 8,53,6,c2_to_37_34_0
print 不在预定路线上（离路点太远），试着直接走向 (36,33)……
walkpos 36,33
goto c2_to_37_34_end
label c2_to_37_34_0
walkpos 19,53
label c2_to_37_34_1
walkpos 30,53
label c2_to_37_34_2
walkpos 41,53
label c2_to_37_34_3
walkpos 52,51
label c2_to_37_34_4
walkpos 53,40
label c2_to_37_34_5
walkpos 53,29
label c2_to_37_34_6
walkpos 53,18
label c2_to_37_34_7
walkpos 44,15
label c2_to_37_34_8
walkpos 33,15
label c2_to_37_34_9
walkpos 22,16
label c2_to_37_34_10
walkpos 19,25
label c2_to_37_34_11
walkpos 25,32
label c2_to_37_34_12
walkpos 36,33
goto c2_to_37_34_end
label c2_to_37_34_14
walkpos 36,33
goto c2_to_37_34_end
label c2_to_37_34_end
return
label c2_to_8_53
ifpos 19,53,1,c2_to_8_53_end
ifpos 30,53,6,c2_to_8_53_2
ifpos 8,53,6,c2_to_8_53_0
ifpos 41,53,6,c2_to_8_53_3
ifpos 52,51,6,c2_to_8_53_4
ifpos 53,40,6,c2_to_8_53_5
ifpos 53,29,6,c2_to_8_53_6
ifpos 53,18,6,c2_to_8_53_7
ifpos 44,15,6,c2_to_8_53_8
ifpos 33,15,6,c2_to_8_53_9
ifpos 22,16,6,c2_to_8_53_10
ifpos 19,25,6,c2_to_8_53_11
ifpos 25,32,6,c2_to_8_53_12
ifpos 36,33,6,c2_to_8_53_13
ifpos 37,34,6,c2_to_8_53_14
print 不在预定路线上（离路点太远），试着直接走向 (19,53)……
walkpos 19,53
goto c2_to_8_53_end
label c2_to_8_53_0
walkpos 19,53
goto c2_to_8_53_end
label c2_to_8_53_14
walkpos 36,33
label c2_to_8_53_13
walkpos 25,32
label c2_to_8_53_12
walkpos 19,25
label c2_to_8_53_11
walkpos 22,16
label c2_to_8_53_10
walkpos 33,15
label c2_to_8_53_9
walkpos 44,15
label c2_to_8_53_8
walkpos 53,18
label c2_to_8_53_7
walkpos 53,29
label c2_to_8_53_6
walkpos 53,40
label c2_to_8_53_5
walkpos 52,51
label c2_to_8_53_4
walkpos 41,53
label c2_to_8_53_3
walkpos 30,53
label c2_to_8_53_2
walkpos 19,53
goto c2_to_8_53_end
label c2_to_8_53_end
return
label d1_to_8_53
ifpos 8,49,1,d1_to_8_53_end
ifpos 8,53,6,d1_to_8_53_14
ifpos 8,38,6,d1_to_8_53_12
ifpos 8,27,6,d1_to_8_53_11
ifpos 8,16,6,d1_to_8_53_10
ifpos 12,7,6,d1_to_8_53_9
ifpos 23,7,6,d1_to_8_53_8
ifpos 34,7,6,d1_to_8_53_7
ifpos 44,10,6,d1_to_8_53_6
ifpos 44,21,6,d1_to_8_53_5
ifpos 44,32,6,d1_to_8_53_4
ifpos 42,42,6,d1_to_8_53_3
ifpos 31,42,6,d1_to_8_53_2
ifpos 28,33,6,d1_to_8_53_1
ifpos 27,22,6,d1_to_8_53_0
print 不在预定路线上（离路点太远），试着直接走向 (8,49)……
walkpos 8,49
goto d1_to_8_53_end
label d1_to_8_53_0
walkpos 28,33
label d1_to_8_53_1
walkpos 31,42
label d1_to_8_53_2
walkpos 42,42
label d1_to_8_53_3
walkpos 44,32
label d1_to_8_53_4
walkpos 44,21
label d1_to_8_53_5
walkpos 44,10
label d1_to_8_53_6
walkpos 34,7
label d1_to_8_53_7
walkpos 23,7
label d1_to_8_53_8
walkpos 12,7
label d1_to_8_53_9
walkpos 8,16
label d1_to_8_53_10
walkpos 8,27
label d1_to_8_53_11
walkpos 8,38
label d1_to_8_53_12
walkpos 8,49
goto d1_to_8_53_end
label d1_to_8_53_14
walkpos 8,49
goto d1_to_8_53_end
label d1_to_8_53_end
return
label d1_to_27_22
ifpos 28,33,1,d1_to_27_22_end
ifpos 31,42,6,d1_to_27_22_2
ifpos 27,22,6,d1_to_27_22_0
ifpos 42,42,6,d1_to_27_22_3
ifpos 44,32,6,d1_to_27_22_4
ifpos 44,21,6,d1_to_27_22_5
ifpos 44,10,6,d1_to_27_22_6
ifpos 34,7,6,d1_to_27_22_7
ifpos 23,7,6,d1_to_27_22_8
ifpos 12,7,6,d1_to_27_22_9
ifpos 8,16,6,d1_to_27_22_10
ifpos 8,27,6,d1_to_27_22_11
ifpos 8,38,6,d1_to_27_22_12
ifpos 8,49,6,d1_to_27_22_13
ifpos 8,53,6,d1_to_27_22_14
print 不在预定路线上（离路点太远），试着直接走向 (28,33)……
walkpos 28,33
goto d1_to_27_22_end
label d1_to_27_22_0
walkpos 28,33
goto d1_to_27_22_end
label d1_to_27_22_14
walkpos 8,49
label d1_to_27_22_13
walkpos 8,38
label d1_to_27_22_12
walkpos 8,27
label d1_to_27_22_11
walkpos 8,16
label d1_to_27_22_10
walkpos 12,7
label d1_to_27_22_9
walkpos 23,7
label d1_to_27_22_8
walkpos 34,7
label d1_to_27_22_7
walkpos 44,10
label d1_to_27_22_6
walkpos 44,21
label d1_to_27_22_5
walkpos 44,32
label d1_to_27_22_4
walkpos 42,42
label d1_to_27_22_3
walkpos 31,42
label d1_to_27_22_2
walkpos 28,33
goto d1_to_27_22_end
label d1_to_27_22_end
return
label d2_to_37_34
ifpos 37,30,1,d2_to_37_34_end
ifpos 37,34,6,d2_to_37_34_14
ifpos 37,19,6,d2_to_37_34_12
ifpos 26,13,6,d2_to_37_34_11
ifpos 18,21,6,d2_to_37_34_10
ifpos 18,32,6,d2_to_37_34_9
ifpos 18,43,6,d2_to_37_34_8
ifpos 22,54,6,d2_to_37_34_7
ifpos 33,54,6,d2_to_37_34_6
ifpos 44,54,6,d2_to_37_34_5
ifpos 55,49,6,d2_to_37_34_4
ifpos 56,38,6,d2_to_37_34_3
ifpos 56,27,6,d2_to_37_34_2
ifpos 56,16,6,d2_to_37_34_1
ifpos 56,5,6,d2_to_37_34_0
print 不在预定路线上（离路点太远），试着直接走向 (37,30)……
walkpos 37,30
goto d2_to_37_34_end
label d2_to_37_34_0
walkpos 56,16
label d2_to_37_34_1
walkpos 56,27
label d2_to_37_34_2
walkpos 56,38
label d2_to_37_34_3
walkpos 55,49
label d2_to_37_34_4
walkpos 44,54
label d2_to_37_34_5
walkpos 33,54
label d2_to_37_34_6
walkpos 22,54
label d2_to_37_34_7
walkpos 18,43
label d2_to_37_34_8
walkpos 18,32
label d2_to_37_34_9
walkpos 18,21
label d2_to_37_34_10
walkpos 26,13
label d2_to_37_34_11
walkpos 37,19
label d2_to_37_34_12
walkpos 37,30
goto d2_to_37_34_end
label d2_to_37_34_14
walkpos 37,30
goto d2_to_37_34_end
label d2_to_37_34_end
return
label d2_to_56_5
ifpos 56,16,1,d2_to_56_5_end
ifpos 56,27,6,d2_to_56_5_2
ifpos 56,5,6,d2_to_56_5_0
ifpos 56,38,6,d2_to_56_5_3
ifpos 55,49,6,d2_to_56_5_4
ifpos 44,54,6,d2_to_56_5_5
ifpos 33,54,6,d2_to_56_5_6
ifpos 22,54,6,d2_to_56_5_7
ifpos 18,43,6,d2_to_56_5_8
ifpos 18,32,6,d2_to_56_5_9
ifpos 18,21,6,d2_to_56_5_10
ifpos 26,13,6,d2_to_56_5_11
ifpos 37,19,6,d2_to_56_5_12
ifpos 37,30,6,d2_to_56_5_13
ifpos 37,34,6,d2_to_56_5_14
print 不在预定路线上（离路点太远），试着直接走向 (56,16)……
walkpos 56,16
goto d2_to_56_5_end
label d2_to_56_5_0
walkpos 56,16
goto d2_to_56_5_end
label d2_to_56_5_14
walkpos 37,30
label d2_to_56_5_13
walkpos 37,19
label d2_to_56_5_12
walkpos 26,13
label d2_to_56_5_11
walkpos 18,21
label d2_to_56_5_10
walkpos 18,32
label d2_to_56_5_9
walkpos 18,43
label d2_to_56_5_8
walkpos 22,54
label d2_to_56_5_7
walkpos 33,54
label d2_to_56_5_6
walkpos 44,54
label d2_to_56_5_5
walkpos 55,49
label d2_to_56_5_4
walkpos 56,38
label d2_to_56_5_3
walkpos 56,27
label d2_to_56_5_2
walkpos 56,16
goto d2_to_56_5_end
label d2_to_56_5_end
return
; ---- 地下７楼：(8,53) … (56,5) ----
label w7_b
ifpos 51,4,1,w7_b_end
ifpos 56,5,6,w7_b_27
ifpos 40,4,6,w7_b_25
ifpos 29,4,6,w7_b_24
ifpos 18,4,6,w7_b_23
ifpos 8,10,6,w7_b_22
ifpos 8,21,6,w7_b_21
ifpos 8,32,6,w7_b_20
ifpos 11,43,6,w7_b_19
ifpos 22,45,6,w7_b_18
ifpos 33,45,6,w7_b_17
ifpos 44,41,6,w7_b_16
ifpos 46,30,6,w7_b_15
ifpos 36,22,6,w7_b_14
ifpos 31,29,6,w7_b_13
ifpos 24,32,6,w7_b_12
ifpos 19,25,6,w7_b_11
ifpos 22,16,6,w7_b_10
ifpos 33,15,6,w7_b_9
ifpos 44,15,6,w7_b_8
ifpos 53,18,6,w7_b_7
ifpos 53,29,6,w7_b_6
ifpos 53,40,6,w7_b_5
ifpos 52,51,6,w7_b_4
ifpos 41,53,6,w7_b_3
ifpos 30,53,6,w7_b_2
ifpos 19,53,6,w7_b_1
ifpos 8,53,6,w7_b_0
print 不在预定路线上（离路点太远），试着直接走向 (51,4)……
walkpos 51,4
goto w7_b_end
label w7_b_0
walkpos 19,53
label w7_b_1
walkpos 30,53
label w7_b_2
walkpos 41,53
label w7_b_3
walkpos 52,51
label w7_b_4
walkpos 53,40
label w7_b_5
walkpos 53,29
label w7_b_6
walkpos 53,18
label w7_b_7
walkpos 44,15
label w7_b_8
walkpos 33,15
label w7_b_9
walkpos 22,16
label w7_b_10
walkpos 19,25
label w7_b_11
walkpos 24,32
label w7_b_12
walkpos 31,29
label w7_b_13
walkpos 36,22
label w7_b_14
walkpos 46,30
label w7_b_15
walkpos 44,41
label w7_b_16
walkpos 33,45
label w7_b_17
walkpos 22,45
label w7_b_18
walkpos 11,43
label w7_b_19
walkpos 8,32
label w7_b_20
walkpos 8,21
label w7_b_21
walkpos 8,10
label w7_b_22
walkpos 18,4
label w7_b_23
walkpos 29,4
label w7_b_24
walkpos 40,4
label w7_b_25
walkpos 51,4
goto w7_b_end
label w7_b_27
walkpos 51,4
goto w7_b_end
label w7_b_end
return

label lowlv
print 等级不够：巴尔只托付给 15 级以上的人。
end
label bagfull
print 背包空位不够（依赖书、斧头各占 1 格，交差时巴尔给 2 样东西），请至少留 2 格再跑。
end
label done
print 「伐木任务」已完成。
beep
end
label .err.
print [异常] 走路、换图或对话超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82红利】强恩一族 (奇喀喀凯伊→吉德→吉德的儿子→强恩一族的洞窟7楼强恩→沙拉→强恩→送信给吉德)": `; 任务日志「强恩一族」（jobdaily 第 14 条：NOWEV=20/21/22 进行中，ENDEV=22 已完成）。
; 原版流程（npc/jaruga/event/event20.create、event20_1~6，洞窟 genout/20600npc.create、wpm_20604/20605/20606、200/sb_jan*）：
;   1. 奇喀喀村(3400) 吉德的朋友凯伊(59,66)：给「开在奇喀喀的花」
;   2. 奇喀喀的村长家(3406) 吉德(27,14)：带着花接下委托（事件 20，花被收走）
;   3. 同一间屋子 吉德的儿子(28,17)：给「母亲的发饰」
;   4. 加鲁卡(200) (285,926) 进强恩一族的洞窟。4、5、6 楼的山贼守卫要说暗号：
;      「红色月亮的光芒」「蓝色山脉即力量」「白色之风即速度」；7 楼玛裘菈三人组挡路，打赢送到里面 (36,31)
;   5. 7 楼强恩(68,5)：带着发饰说话，事件 20 完成；楼梯(75,13) 上去沙拉的房间，沙拉(9,3) 收下发饰（事件 21）
;   6. 回去找强恩：给山贼装备一件（随机），事件 22 完成 = 任务日志「已完成」
;   7. 再找沙拉拿「给双亲的信」，回奇喀喀交给吉德，得「卡娜的木笛」（事件 21 完成）
; 续跑：先看任务日志与身上的花、发饰、信；在洞窟里就从所在楼层接着走。
; 注意：带着花时千万别再找凯伊（她会问“你不想帮我吗”，按“是”会把花收回去），脚本带着花时直接去找吉德。
; 需要：背包 2 格空位、打得过 7 楼的玛裘菈三人组（Lv50 上下）。
; 打头目（守护兽、挡路的头目）前依序补满人物和宠物的血 → 骑上骑宠 → 叫出 4 个分身凑满 5 人队 → 刷怪配置；没打过就解散分身队、照同样顺序重来（连续 10 次没打过才放弃）；
;   打赢后不自己解散分身：开「赶路逃跑」，下一场遇敌逃跑时服务端自动解散分身队（脚本正常结束时也会收回）。
call @trip_on
dim loops,0
ifquest 强恩一族,已完成,done_chk
ifquest 强恩一族,进行中,in_progress
ifitem 空位,<,2,bagfull
ifitem 开在奇喀喀的花,>=,1,to_jide
; ---- 还没接：凯伊给花 ----
print 第一步：去奇喀喀村找吉德的朋友凯伊。
qwarp 3400,59,67
waitmap 3400,8,.err.
delay 600
talk 吉德的朋友
dlgauto YES,6,.err.
delay 800
ifitem 开在奇喀喀的花,<,1,no_flower
; ---- 带着花找吉德接委托 ----
label to_jide
print 第二步：带着花去村长家找吉德接委托。
call go_house
walkpos 28,15
talk 左上
dlgauto YES,6,.err.
delay 800
ifquest 强恩一族,进行中,get_hair
print 吉德没有接下委托，请看对话内容。
end

label in_progress
ifitem 给双亲的信,>=,1,give_letter
; 在洞窟里就从所在楼层接着走
ifmap 20601,cave
ifmap 20602,cave
ifmap 20603,cave
ifmap 20604,cave
ifmap 20605,cave
ifmap 20606,cave
ifmap 20607,cave
ifmap 20608,cave
ifitem 母亲的发饰,>=,1,to_cave
; ---- 发饰：找吉德的儿子拿（已经交给沙拉的话他只会闲聊）----
label get_hair
ifitem 空位,<,1,bagfull
print 第三步：找吉德的儿子拿母亲的发饰。
call go_house
walkpos 28,16
talk 下
dlgauto YES,6,none
delay 800

; ---- 去强恩一族的洞窟 ----
label to_cave
print 第四步：去加鲁卡 (285,926) 进强恩一族的洞窟（4~6 楼说暗号，7 楼打玛裘菈三人组）。
qwarp 200,285,927
waitmap 200,8,.err.
delay 600
chmap 285,926,15,.err.
waitmap 20601,8,.err.
heal 60
label cave
ifmap 20608,f8
ifmap 20607,f7
ifmap 20606,f6
ifmap 20605,f5
ifmap 20604,f4
ifmap 20603,f3
ifmap 20602,f2
ifmap 20601,f1
goto .err.

; 强恩一族的洞窟１楼(20601)：(9,59) → (49,4)，82 步
label f1
ifpos 47,6,6,f1_7
ifpos 43,16,6,f1_6
ifpos 40,26,6,f1_5
ifpos 30,25,6,f1_4
ifpos 20,19,6,f1_3
ifpos 10,29,6,f1_2
ifpos 6,39,6,f1_1
label f1_0
walkpos 6,49
label f1_1
walkpos 6,39
label f1_2
walkpos 10,29
label f1_3
walkpos 20,19
label f1_4
walkpos 30,25
label f1_5
walkpos 40,26
label f1_6
walkpos 43,16
label f1_7
walkpos 47,6
chmap 49,4,15,.err.
waitmap 20602,8,.err.
heal 60
; 强恩一族的洞窟２楼(20602)：(64,3) → (22,39)，84 步
label f2
ifpos 18,38,6,f2_7
ifpos 11,32,6,f2_6
ifpos 9,22,6,f2_5
ifpos 14,14,6,f2_4
ifpos 24,12,6,f2_3
ifpos 34,11,6,f2_2
ifpos 44,6,6,f2_1
label f2_0
walkpos 54,6
label f2_1
walkpos 44,6
label f2_2
walkpos 34,11
label f2_3
walkpos 24,12
label f2_4
walkpos 14,14
label f2_5
walkpos 9,22
label f2_6
walkpos 11,32
label f2_7
walkpos 18,38
chmap 22,39,15,.err.
waitmap 20603,8,.err.
heal 60
; 强恩一族的洞窟３楼(20603)：(9,4) → (44,11)，110 步
label f3
ifpos 39,21,6,f3_9
ifpos 39,31,6,f3_8
ifpos 39,41,6,f3_7
ifpos 41,51,6,f3_6
ifpos 33,55,6,f3_5
ifpos 27,48,6,f3_4
ifpos 17,41,6,f3_3
ifpos 9,34,6,f3_2
ifpos 10,24,6,f3_1
label f3_0
walkpos 13,14
label f3_1
walkpos 10,24
label f3_2
walkpos 9,34
label f3_3
walkpos 17,41
label f3_4
walkpos 27,48
label f3_5
walkpos 33,55
label f3_6
walkpos 41,51
label f3_7
walkpos 39,41
label f3_8
walkpos 39,31
label f3_9
walkpos 39,21
chmap 44,11,15,.err.
waitmap 20604,8,.err.
heal 60
; 强恩一族的洞窟４楼(20604)：(55,15) → 山贼守卫(11,53) 面前 (11,54)，说暗号
label f4
ifpos 6,47,6,f4_5
ifpos 16,42,6,f4_4
ifpos 26,32,6,f4_3
ifpos 30,22,6,f4_2
ifpos 37,15,6,f4_1
label f4_0
walkpos 47,9
label f4_1
walkpos 37,15
label f4_2
walkpos 30,22
label f4_3
walkpos 26,32
label f4_4
walkpos 16,42
label f4_5
walkpos 6,47
walkpos 11,54
talk 上
delay 600
say 红色月亮的光芒
waitmap 20605,8,.err.
heal 60
; 强恩一族的洞窟５楼(20605)：(4,71) → 山贼守卫(51,4) 面前 (51,5)，说暗号
label f5
ifpos 47,9,6,f5_11
ifpos 37,10,6,f5_10
ifpos 31,17,6,f5_9
ifpos 40,25,6,f5_8
ifpos 47,33,6,f5_7
ifpos 47,43,6,f5_6
ifpos 47,53,6,f5_5
ifpos 47,63,6,f5_4
ifpos 44,71,6,f5_3
ifpos 34,73,6,f5_2
ifpos 24,71,6,f5_1
label f5_0
walkpos 14,68
label f5_1
walkpos 24,71
label f5_2
walkpos 34,73
label f5_3
walkpos 44,71
label f5_4
walkpos 47,63
label f5_5
walkpos 47,53
label f5_6
walkpos 47,43
label f5_7
walkpos 47,33
label f5_8
walkpos 40,25
label f5_9
walkpos 31,17
label f5_10
walkpos 37,10
label f5_11
walkpos 47,9
walkpos 51,5
talk 上
delay 600
say 蓝色山脉即力量
waitmap 20606,8,.err.
heal 60
; 强恩一族的洞窟６楼(20606)：(64,3) → 山贼守卫(9,23) 面前 (9,24)，说暗号
label f6
ifpos 9,21,4,f6_6
ifpos 14,14,6,f6_5
ifpos 22,21,6,f6_4
ifpos 30,28,6,f6_3
ifpos 40,25,6,f6_2
ifpos 50,22,6,f6_1
label f6_0
walkpos 60,13
label f6_1
walkpos 50,22
label f6_2
walkpos 40,25
label f6_3
walkpos 30,28
label f6_4
walkpos 22,21
label f6_5
walkpos 14,14
label f6_6
walkpos 9,21
walkpos 9,24
talk 上
delay 600
say 白色之风即速度
waitmap 20607,8,.err.
; 强恩一族的洞窟７楼(20607)：西半边 (7,5) 进来，玛裘菈三人组(29,30~32) 挡在中间；东半边 x≥31
label f7
ifpos 31..79,0..59,f7e
ifpos 23,27,6,f7_2
ifpos 20,19,6,f7_1
label f7_0
walkpos 10,13
label f7_1
walkpos 20,19
label f7_2
walkpos 23,27
walkpos 28,31
call @boss_on
talk 右
dlgauto YES,6,.err.
waitpos 31..79,0..59,20,mq_lose
call @boss_off
; 东半边：(36,31) → 强恩(68,5) 旁边 (69,5)，51 步
label f7e
ifpos 69,5,1,f7e_5
ifpos 70,4,6,f7e_4
ifpos 67,14,6,f7e_3
ifpos 66,24,6,f7e_2
ifpos 56,27,6,f7e_1
label f7e_0
walkpos 46,26
label f7e_1
walkpos 56,27
label f7e_2
walkpos 66,24
label f7e_3
walkpos 67,14
label f7e_4
walkpos 70,4
label f7e_5
walkpos 69,5
; ---- 强恩(68,5)：站在他右边 (69,5) 按方向说话（按名字会找成旁边的「强恩的妻子」）----
; 带着发饰说话（事件 20），听过沙拉的话后再说（事件 22，给装备）
label qiangen
talk 左
dlgauto YES,6,none
delay 800
ifquest 强恩一族,已完成,to_sala
ifitem 母亲的发饰,>=,1,to_sala
print 身上没有母亲的发饰，强恩也没有给谢礼：请先回奇喀喀找吉德的儿子拿发饰。
end
label to_sala
chmap 75,13,15,.err.
waitmap 20608,8,.err.
heal 60
; 沙拉的房间(20608)：(0,7) → 沙拉(9,3) 面前 (9,4)
label f8
walkpos 9,4
ifquest 强恩一族,已完成,sala_letter
; 交出发饰（事件 21），再回去找强恩
talk 上
dlgauto YES,6,none
delay 800
chmap 0,7,15,.err.
waitmap 20607,8,.err.
heal 60
walkpos 69,5
; 发饰还在身上：沙拉不收是因为还没先跟强恩说过话，回去找强恩后再上来
ifitem 母亲的发饰,>=,1,qiangen_again
talk 左
dlgauto YES,6,none
delay 800
ifquest 强恩一族,已完成,back_sala
print 强恩没有给谢礼，请看对话内容。
end
label qiangen_again
inc loops
if loops,>,2,sala_fail
goto qiangen
label back_sala
chmap 75,13,15,.err.
waitmap 20608,8,.err.
heal 60
walkpos 9,4
; ---- 已完成：向沙拉拿给双亲的信 ----
label sala_letter
ifitem 给双亲的信,>=,1,give_letter
ifitem 空位,<,1,bagfull1
talk 上
dlgauto YES,6,none
delay 800
ifitem 给双亲的信,>=,1,give_letter
print 沙拉没有给信（可能早就送过了）。「强恩一族」已完成。
beep
end

; ---- 把信交给吉德 ----
label give_letter
print 第七步：回奇喀喀把沙拉的信交给吉德。
call go_house
walkpos 28,15
talk 左上
dlgauto YES,6,none
delay 800
ifitem 给双亲的信,>=,1,letter_fail
ifquest 强恩一族,已完成,done
goto .err.

; 已完成：信还在身上就去交
label done_chk
ifitem 给双亲的信,>=,1,give_letter
; 还在洞窟 7 楼或沙拉的房间：顺便向沙拉拿信
ifmap 20608,f8
ifmap 20607,f7
label done
print 「强恩一族」已完成（强恩给了山贼装备，吉德给了卡娜的木笛）。
beep
end

; 奇喀喀的村长家(3406)：门口 (10,15)
label go_house
ifmap 3406,go_house_ok
qwarp 3400,54,63
waitmap 3400,8,.err.
delay 600
chmap 54,62,15,.err.
waitmap 3406,8,.err.
label go_house_ok
return

label no_flower
print 凯伊没有给花（背包要留空位），请看对话内容。
end
label sala_fail
print 沙拉没有收下发饰：要先跟强恩说过话（事件 20）才行，请看对话内容。
end
label letter_fail
print 吉德没有收下信，请看对话内容。
end
label bagfull
print 背包至少要空出 2 格（花、发饰、信、谢礼），请整理后再跑。
end
label bagfull1
print 背包要空出 1 格放沙拉的信，请整理后再跑。
end
; ---- 打输玛裘菈三人组：补血、重建 5 人分身队再打 ----
label mq_lose
ifpos 31..79,0..59,mq_won
call @boss_retry
ifmap 20607,f7
print 没打过玛裘菈三人组，被送回去了：补给后重跑。
end
label mq_won
call @boss_off
goto f7e
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82支线】小猪爱情故事 (雪鲁→矿坑美鲁→帕鲁的信→邦恩达鲁回信→帕鲁送美鲁娜矿石)": `; 任务日志「小猪爱情故事」（jobdaily 第 15 条：事件 23~26。做完 23 或 24 其中一个、再做完 25 或 26 其中一个就算完成）。
; 原版流程（gamedata/npc/giiru/event/garunaev1.create、garunaev1~6）：美鲁娜族的乌力“美鲁”和加都洛族的乌力斯坦“加洛”私奔，
; 两族互相怀疑。两边各有一条做法，本脚本走美鲁娜族这边（事件 23 → 25）：
;   1. 吉鲁(300) (448,405) 进美鲁娜的洞窟，２楼(33,25) 进族长的房间(31103)。附近的雪鲁(16,8)：族里的美鲁不见了（等级 31 以上）
;      → 按“是”接下（事件 23），给能和美鲁说话的「不可思议的贝壳」
;   2. 没落的矿坑５楼(31205) 美鲁(12,11)：带着贝壳跟她说话，她说是自己要跟加洛在一起 → 事件 23 完成
;   3. 回族长的房间，族长帕鲁(18,10)：决定向加都洛族长表白 → 按“是”接下（事件 25），给「帕鲁的信」
;   4. 吉鲁(300) (383,432) 进加都洛的洞窟，２楼(26,3) 进族长的房间(31003)。族长邦恩达鲁(13,5)：收信，回「邦恩达鲁的回信」
;   5. 回去交给帕鲁 →「美鲁娜矿石」，任务完成（事件 25 完成）。
;   （另一条：加都洛族的左恩巴(16,8) 接事件 24 → 加洛(12,12) → 邦恩达鲁的信(事件 26) → 帕鲁回信 → 邦恩达鲁给加都洛矿石。
;     脚本遇到这条线做到一半的人，也会照身上的信接着送。）
; 前半段（美鲁/加洛）做完后，先找哪位族长就走哪一边（garunaev1、garunaev4：事件 25、26 互斥）：
;   先找帕鲁接信 → 最后拿「美鲁娜矿石」；先找邦恩达鲁接信 → 最后拿「加都洛矿石」。另一种做完后要花 3000 石向矿石贩卖者买。
; 【设定·矿石】默认「问我」：走到这一步就停下来，你自己去找想走那一边的族长接信，接到信后脚本接着送。
;   想让脚本直接选，把下面 let 矿石=问我 的「问我」改成 1 美鲁娜 或 2 加都洛。
; 续跑：先看任务日志，再看身上是哪一封信；身上没有信时（带贝壳）先问美鲁/加洛，再照设定问族长，用他们的回应推进（没信时这几步都不会触发放弃）。
; 注意：雪鲁、左恩巴的“贝壳弄丢了再给一个”那段排在 REQUEST 后面，进行中永远轮不到（会先问要不要放弃），贝壳丢了只能放弃重接。
call @trip_on
let 矿石=问我
ifquest 小猪爱情故事,已完成,done
check 人物等级,<,31,lowlv
ifquest 小猪爱情故事,进行中,prog
ifitem 空位,<,2,bagfull
print 第一步：去美鲁娜族长的房间找附近的雪鲁接任务。
call go_paru
talk 附近的雪鲁
dlgauto YES,6,.err.
delay 600
ifquest 小猪爱情故事,进行中,to_mei
print 雪鲁没有派任务，请看对话内容后再跑。
end

label prog
ifitem 邦恩达鲁的回信,>=,1,give_paru
ifitem 帕鲁的信,>=,1,to_bon
ifitem 帕鲁的回信,>=,1,give_bon
ifitem 邦恩达鲁的信,>=,1,to_paru_b
; ---- 身上没有信：带着贝壳先去问美鲁/加洛（前半段做过了只会寒暄），再照设定找族长 ----
ifitem 空位,<,1,bagfull
ifitem 不可思议的贝壳,<,1,pick_chief
label to_mei
print 第二步：带贝壳去没落的矿坑５楼找美鲁问话。
call go_mei
talk 美鲁
dlgauto YES,6,none
delay 600
talk 加洛
dlgauto YES,6,none
delay 600
ifitem 空位,<,1,bagfull
; ---- 先找哪位族长就走哪一边（事件 25 / 26 互斥，矿石不同）----
label pick_chief
if 矿石,=,1|美鲁娜|美鲁娜矿石|帕鲁,chief_paru
if 矿石,=,2|加都洛|加都洛矿石|邦恩达鲁,chief_bon
if 矿石,!=,问我,ore_unknown
label ore_ask
print 接下来先找哪位族长就走哪一边：帕鲁（美鲁娜族长的房间）→ 美鲁娜矿石；邦恩达鲁（加都洛族长的房间）→ 加都洛矿石。另一种之后要花 3000 石买。
print 如果之前已经接过其中一封信又弄丢了，找原来那位族长会再写一封。
waituser 请自己去找想走那一边的族长说话接信（或停掉脚本、把开头的 矿石 改成 1 或 2 再跑）
delay 800
ifquest 小猪爱情故事,已完成,done
ifitem 帕鲁的信,>=,1,to_bon
ifitem 邦恩达鲁的信,>=,1,to_paru_b
ifitem 邦恩达鲁的回信,>=,1,give_paru
ifitem 帕鲁的回信,>=,1,give_bon
goto ore_ask
label ore_unknown
print 开头的矿石设定看不懂（可以填 1 美鲁娜 或 2 加都洛），改成停下来让你自己选。
goto ore_ask

; 美鲁娜这边：先问帕鲁（前半段做完、或帕鲁的信弄丢了，他都会给信）；他不给（走的是另一边）再问邦恩达鲁补信
label chief_paru
print 第三步：回美鲁娜族长的房间把美鲁的心意告诉族长帕鲁。
call go_paru
talk 族长帕鲁
dlgauto YES,6,none
delay 800
ifquest 小猪爱情故事,已完成,done
ifitem 帕鲁的信,>=,1,to_bon
print 帕鲁没有给信，去问加都洛族长邦恩达鲁。
call go_bon
talk 族长邦恩达鲁
dlgauto YES,6,none
delay 800
ifquest 小猪爱情故事,已完成,done
ifitem 邦恩达鲁的信,>=,1,to_paru_b
ifitem 帕鲁的信,>=,1,to_bon
goto no_progress

; 加都洛这边：先问邦恩达鲁；他不给（走的是另一边）再问帕鲁补信
label chief_bon
print 第三步：去加都洛族长的房间把加洛的事告诉族长邦恩达鲁。
call go_bon
talk 族长邦恩达鲁
dlgauto YES,6,none
delay 800
ifquest 小猪爱情故事,已完成,done
ifitem 邦恩达鲁的信,>=,1,to_paru_b
print 邦恩达鲁没有给信，去问美鲁娜族长帕鲁。
call go_paru
talk 族长帕鲁
dlgauto YES,6,none
delay 800
ifquest 小猪爱情故事,已完成,done
ifitem 帕鲁的信,>=,1,to_bon
ifitem 邦恩达鲁的信,>=,1,to_paru_b
goto no_progress

label no_progress
print 看不出进度：美鲁/加洛、帕鲁、邦恩达鲁都没有给信。多半是接了任务却把贝壳弄丢了，请看下一行。
label shell_lost
print 原版接任务的人（雪鲁/左恩巴）在任务进行中不会补贝壳（会先问要不要放弃）：请自己去找他按“是”放弃，再重跑本脚本重接。
end

; ---- 美鲁娜族这条线 ----
label to_bon
ifitem 空位,<,1,bagfull
print 第四步：把帕鲁的信送到加都洛族长邦恩达鲁手上。
call go_bon
talk 族长邦恩达鲁
dlgauto YES,6,.err.
delay 800
ifitem 邦恩达鲁的回信,>=,1,give_paru
print 邦恩达鲁没有给回信（背包要留 1 格空位），请看对话内容后再跑。
end
label give_paru
; 帕鲁先收回信再给矿石，不用空位
print 第五步：带邦恩达鲁的回信回去交给帕鲁。
call go_paru
talk 族长帕鲁
dlgauto YES,6,.err.
delay 800
ifquest 小猪爱情故事,已完成,done
print 帕鲁没有收下回信，请看对话内容后再跑。
end

; ---- 加都洛族那条线（做到一半时接着送）----
label to_paru_b
ifitem 空位,<,1,bagfull
print 把邦恩达鲁的信送到美鲁娜族长帕鲁手上。
call go_paru
talk 族长帕鲁
dlgauto YES,6,.err.
delay 800
ifitem 帕鲁的回信,>=,1,give_bon
print 帕鲁没有给回信，请看对话内容后再跑。
end
label give_bon
; 邦恩达鲁先收回信再给矿石，不用空位
print 带帕鲁的回信回去交给邦恩达鲁。
call go_bon
talk 族长邦恩达鲁
dlgauto YES,6,.err.
delay 800
ifquest 小猪爱情故事,已完成,done
print 邦恩达鲁没有收下回信，请看对话内容后再跑。
end

; ================= 移动 =================
; 美鲁娜族长的房间(31103)，站在雪鲁(16,8)、帕鲁(18,10) 中间
label go_paru
ifmap 31103,gp3
ifmap 31102,gp2
ifmap 31101,gp1
qwarp 300,448,406
waitmap 300,8,.err.
chmap 448,405,15,.err.
waitmap 31101,8,.err.
label gp1
call m1_up
chmap 5,3,20,.err.
waitmap 31102,8,.err.
label gp2
call m2_up
chmap 33,25,20,.err.
waitmap 31103,8,.err.
label gp3
call m3_in
return

; 加都洛族长的房间(31003)，邦恩达鲁(13,5) 前面
label go_bon
ifmap 31003,gb3
ifmap 31002,gb2
ifmap 31001,gb1
qwarp 300,383,433
waitmap 300,8,.err.
chmap 383,432,15,.err.
waitmap 31001,8,.err.
label gb1
call g1_up
chmap 7,4,20,.err.
waitmap 31002,8,.err.
label gb2
call g2_up
chmap 26,3,20,.err.
waitmap 31003,8,.err.
label gb3
call g3_in
return

; 没落的矿坑５楼(31205) 美鲁(12,11)、加洛(12,12) 旁边；４楼(31204) 可以快捷传送
label go_mei
ifmap 31205,gm5
qwarp 31204,55,30
waitmap 31204,8,.err.
chmap 55,29,15,.err.
waitmap 31205,8,.err.
label gm5
walkpos 10,10
walkpos 11,11
return
; ---- 各楼层路线（路点由地图数据 BFS 算出；从离自己最近的路点接着走）----
label m1_up
ifpos 9,8,1,m1_up_end
ifpos 5,3,6,m1_up_4
ifpos 15,18,6,m1_up_2
ifpos 10,25,6,m1_up_1
ifpos 0,27,6,m1_up_0
print 不在预定路线上（离路点太远），试着直接走向 (9,8)……
walkpos 9,8
goto m1_up_end
label m1_up_0
walkpos 10,25
label m1_up_1
walkpos 15,18
label m1_up_2
walkpos 9,8
goto m1_up_end
label m1_up_4
walkpos 9,8
goto m1_up_end
label m1_up_end
return
label m2_up
ifpos 30,22,1,m2_up_end
ifpos 33,25,6,m2_up_4
ifpos 27,12,6,m2_up_2
ifpos 18,6,6,m2_up_1
ifpos 8,4,6,m2_up_0
print 不在预定路线上（离路点太远），试着直接走向 (30,22)……
walkpos 30,22
goto m2_up_end
label m2_up_0
walkpos 18,6
label m2_up_1
walkpos 27,12
label m2_up_2
walkpos 30,22
goto m2_up_end
label m2_up_4
walkpos 30,22
goto m2_up_end
label m2_up_end
return
label m3_in
ifpos 17,9,1,m3_in_end
ifpos 10,7,6,m3_in_1
ifpos 0,12,6,m3_in_0
print 不在预定路线上（离路点太远），试着直接走向 (17,9)……
walkpos 17,9
goto m3_in_end
label m3_in_0
walkpos 10,7
label m3_in_1
walkpos 17,9
goto m3_in_end
label m3_in_end
return
label g1_up
ifpos 6,12,1,g1_up_end
ifpos 7,4,6,g1_up_5
ifpos 9,22,6,g1_up_3
ifpos 11,32,6,g1_up_2
ifpos 21,40,6,g1_up_1
ifpos 24,49,6,g1_up_0
print 不在预定路线上（离路点太远），试着直接走向 (6,12)……
walkpos 6,12
goto g1_up_end
label g1_up_0
walkpos 21,40
label g1_up_1
walkpos 11,32
label g1_up_2
walkpos 9,22
label g1_up_3
walkpos 6,12
goto g1_up_end
label g1_up_5
walkpos 6,12
goto g1_up_end
label g1_up_end
return
label g2_up
ifpos 25,5,1,g2_up_end
ifpos 26,3,6,g2_up_4
ifpos 24,15,6,g2_up_2
ifpos 14,13,6,g2_up_1
ifpos 8,5,6,g2_up_0
print 不在预定路线上（离路点太远），试着直接走向 (25,5)……
walkpos 25,5
goto g2_up_end
label g2_up_0
walkpos 14,13
label g2_up_1
walkpos 24,15
label g2_up_2
walkpos 25,5
goto g2_up_end
label g2_up_4
walkpos 25,5
goto g2_up_end
label g2_up_end
return
label g3_in
ifpos 13,6,1,g3_in_end
ifpos 13,14,6,g3_in_1
ifpos 13,24,6,g3_in_0
print 不在预定路线上（离路点太远），试着直接走向 (13,6)……
walkpos 13,6
goto g3_in_end
label g3_in_0
walkpos 13,14
label g3_in_1
walkpos 13,6
goto g3_in_end
label g3_in_end
return

label lowlv
print 等级不够：雪鲁只托付给 31 级以上的人。
end
label bagfull
print 背包空位不够（贝壳、信各占 1 格，最后还会给矿石），请至少留 2 格再跑。
end
label done
print 「小猪爱情故事」已完成。
beep
end
label .err.
print [异常] 走路、换图或对话超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82支线】打矿 (阿斯玛鲁矿山5楼帖尼姆接任务→巴巴洛借许可证→1楼打原石取矿石→换参加许可证→打矿工巴卡斯→交采掘权利书)": `; 任务日志「打矿」（jobdaily 第 16 条：NOWEV=27 进行中，ENDEV=27 已完成）。
; 原版流程（npc/giiru/event/giruev2.create、giruev2_1、giruev2_2，300/sb_bac.*，battle 的遇敌组 508 与敌人 1043、1004）：
;   1. 吉鲁岛(300) (483,196) 进阿斯玛鲁矿山，走到 5 楼(31805)。帖尼姆(19,21)：Lv30 以上，接下代打比赛的委托（事件 27）
;   2. 巴巴洛(33,23)：借「巴巴洛的许可证」，要你拿阿斯玛鲁矿石来证明是矿夫
;   3. 带着巴巴洛的许可证在矿山 1~3 楼才会遇到「阿斯玛鲁原石」一伙，打倒「阿斯马尔原石」掉「阿斯玛鲁矿石」
;   4. 矿石交给巴巴洛，换「参加许可证」（许可证一并收回）
;   5. 带着参加许可证跟矿工巴卡斯(26,23) 比赛，打赢得「采掘权利书」（参加许可证被收走）
;   6. 采掘权利书交给帖尼姆，得「最上层入场许可证」，任务完成
; 续跑：先看任务日志，再看身上的许可证、矿石、权利书，在矿山里就从所在楼层接着走。
; 进行中空手找帖尼姆会问“你不想代替我们出赛了吗？”，dlgauto 一律按“否”。
; 需要：Lv30 以上、背包 2 格空位（打矿石时掉落多，最好多留几格）、打得过矿工巴卡斯（Lv59~61）。
; 一路会遇敌：开自动战斗，免得停在战斗指令画面；赶路时逃跑，打矿石时才打
call @trip_on
dim tries,0
ifquest 打矿,已完成,done
check 人物等级,<,30,lowlv
ifitem 空位,<,2,bagfull
ifitem 采掘权利书,>=,1,go5f
ifitem 参加许可证,>=,1,go5f
ifitem 阿斯玛鲁矿石,>=,1,go5f
ifquest 打矿,进行中,in_progress
print 第一步：去阿斯玛鲁矿山 5 楼找帖尼姆接任务。
goto go5f
label in_progress
ifitem 巴巴洛的许可证,>=,1,farm

; ---- 走到 5 楼，按身上的东西决定找谁 ----
label go5f
call mine
label at5f
inc tries
if tries,>,8,.err.
ifitem 采掘权利书,>=,1,tenim
ifitem 参加许可证,>=,1,bacchus
ifitem 阿斯玛鲁矿石,>=,1,babaro
ifitem 巴巴洛的许可证,>=,1,farm
ifquest 打矿,进行中,babaro

; 帖尼姆(19,21)：接任务 / 交采掘权利书
label tenim
call to_tenim
talk 上
dlgauto YES,6,none
delay 800
ifquest 打矿,已完成,done
ifquest 打矿,进行中,babaro
print 帖尼姆没有派任务，请确认等级 30 以上。
end

; 巴巴洛(33,23)：借许可证 / 矿石换参加许可证
label babaro
call to_babaro
talk 上
dlgauto YES,6,none
delay 800
ifitem 参加许可证,>=,1,bacchus
ifitem 巴巴洛的许可证,>=,1,farm
print 巴巴洛没有给许可证，请看对话内容。
end

; 矿工巴卡斯(26,23)：带着参加许可证比赛，打赢掉采掘权利书
label bacchus
print 第五步：带着参加许可证跟矿工巴卡斯比赛。
call to_tenim
walkpos 25,23
label bac_fight
call @boss_on
talk 右
dlgauto YES,6,.err.
; 比赛开打后脚本会等战斗结束（战斗时间会顺延等待）
delay 2000
delay 1500
ifitem 采掘权利书,>=,1,bac_won
; 打赢会收走参加许可证：还在身上就是打输了
ifitem 参加许可证,>=,1,bac_lose
call @boss_off
print 打赢了却没有拿到采掘权利书（背包满了会掉不进来），请整理背包后重跑。
end

; ---- 带着巴巴洛的许可证到 1 楼打阿斯马尔原石 ----
label farm
ifitem 阿斯玛鲁矿石,>=,1,go5f
print 第三步：带着巴巴洛的许可证在矿山 1 楼遇敌，打「阿斯马尔原石」拿矿石。
ifmap 31801,farm_go
ifmap 31802,farm_here
ifmap 31803,farm_here
ifmap 31805,farm_exit
call enter_mine
goto farm_go
label farm_exit
call to_babaro
walkpos 29,13
walkpos 39,12
chmap 45,13,15,.err.
waitmap 300,8,.err.
call enter_mine
label farm_go
walkpos 36,38
label farm_here
set 赶路逃跑,0
eo
label farm_loop
ifitem 阿斯玛鲁矿石,>=,1,farm_done
ifitem 空位,<,1,farm_full
ifitem 巴巴洛的许可证,<,1,farm_lost
ifmap 31801,farm_wait
ifmap 31802,farm_wait
ifmap 31803,farm_wait
stopeo
set 赶路逃跑,1
print 离开了矿山（可能战败回村），请回复后重跑本脚本。
end
label farm_wait
eo
delay 2000
goto farm_loop
label farm_full
stopeo
set 赶路逃跑,1
print 背包满了，矿石掉不进来：请丢掉用不到的东西再重跑。
end
label farm_lost
stopeo
set 赶路逃跑,1
print 身上没有巴巴洛的许可证了，遇不到原石；重跑会回 5 楼找巴巴洛再借。
end
label farm_done
stopeo
set 赶路逃跑,1
print 第四步：拿到阿斯玛鲁矿石，回 5 楼交给巴巴洛。
goto go5f

; ---- 矿山：从所在楼层走到 5 楼 ----
label mine
ifmap 31805,mine_ok
ifmap 31804,m4
ifmap 31803,m3
ifmap 31802,m2
ifmap 31801,m1
call enter_mine
; 阿斯玛鲁矿山１楼(31801)：(37,48) → (6,25)，76 步
label m1
ifpos 6,31,3,m1_6
ifpos 8,41,6,m1_5
ifpos 18,34,3,m1_4
ifpos 19,24,6,m1_3
ifpos 28,22,6,m1_2
ifpos 36,28,6,m1_1
label m1_0
walkpos 36,38
label m1_1
walkpos 36,28
label m1_2
walkpos 28,22
label m1_3
walkpos 19,24
label m1_4
walkpos 18,34
label m1_5
walkpos 8,41
label m1_6
walkpos 6,31
chmap 6,25,15,.err.
waitmap 31802,8,.err.
heal 60
; 阿斯玛鲁矿山2楼(31802)：(7,6) → (30,39)，44 步
label m2
ifpos 34,38,2,m2_3
ifpos 35,28,6,m2_2
ifpos 26,21,6,m2_1
label m2_0
walkpos 16,11
label m2_1
walkpos 26,21
label m2_2
walkpos 35,28
label m2_3
walkpos 34,38
chmap 30,39,15,.err.
waitmap 31803,8,.err.
heal 60
; 阿斯玛鲁矿山3楼(31803)：(28,45) → (13,16)，80 步
label m3
ifpos 21,10,6,m3_6
ifpos 31,4,6,m3_5
ifpos 41,7,5,m3_4
ifpos 43,15,4,m3_3
ifpos 43,25,6,m3_2
ifpos 43,35,6,m3_1
label m3_0
walkpos 38,41
label m3_1
walkpos 43,35
label m3_2
walkpos 43,25
label m3_3
walkpos 43,15
label m3_4
walkpos 41,7
label m3_5
walkpos 31,4
label m3_6
walkpos 21,10
chmap 13,16,15,.err.
waitmap 31804,8,.err.
heal 60
; 阿斯玛鲁矿山4楼(31804)：(7,3) → (29,35)，132 步
label m4
ifpos 27,35,6,m4_12
ifpos 17,35,6,m4_11
ifpos 7,35,6,m4_10
ifpos 10,28,6,m4_9
ifpos 15,21,6,m4_8
ifpos 6,17,6,m4_7
ifpos 12,12,6,m4_6
ifpos 22,12,6,m4_5
ifpos 32,12,6,m4_4
ifpos 42,10,6,m4_3
ifpos 37,3,6,m4_2
ifpos 27,3,6,m4_1
label m4_0
walkpos 17,3
label m4_1
walkpos 27,3
label m4_2
walkpos 37,3
label m4_3
walkpos 42,10
label m4_4
walkpos 32,12
label m4_5
walkpos 22,12
label m4_6
walkpos 12,12
label m4_7
walkpos 6,17
label m4_8
walkpos 15,21
label m4_9
walkpos 10,28
label m4_10
walkpos 7,35
label m4_11
walkpos 17,35
label m4_12
walkpos 27,35
chmap 29,35,15,.err.
waitmap 31805,8,.err.
heal 60
label mine_ok
return

; 从吉鲁岛 (483,196) 进矿山 1 楼
label enter_mine
qwarp 300,484,196
waitmap 300,8,.err.
delay 600
chmap 483,196,15,.err.
waitmap 31801,8,.err.
heal 60
return

; 5 楼里走到帖尼姆面前 (19,22)：绕开矿工巴卡斯(26,23)，免得踩上去开打
label to_tenim
ifpos 17..21,20..24,to_tenim_ok
ifpos 22..49,30..49,to_tenim_s
ifpos 28..49,0..29,to_tenim_e
goto to_tenim_m
label to_tenim_s
walkpos 40,30
label to_tenim_e
walkpos 33,24
label to_tenim_m
walkpos 23,26
walkpos 19,22
label to_tenim_ok
return

; 5 楼里走到巴巴洛面前 (33,24)
label to_babaro
ifpos 31..35,22..26,to_babaro_ok
ifpos 22..49,30..49,to_babaro_s
ifpos 0..25,0..49,to_babaro_w
walkpos 33,24
goto to_babaro_ok
label to_babaro_s
walkpos 40,30
walkpos 33,24
goto to_babaro_ok
label to_babaro_w
walkpos 23,26
walkpos 33,24
label to_babaro_ok
return

label done
print 「打矿」已完成，身上有「最上层入场许可证」（帖尼姆那里也可以花 1000 石币补买）。
beep
end
label lowlv
print 等级不够：帖尼姆只把比赛托给 30 级以上的人。
end
label bagfull
print 背包至少要空出 2 格（许可证、矿石、权利书，打原石还会掉别的东西），请整理后再跑。
end
; ---- 打输巴卡斯：补血、重建 5 人分身队再比 ----
label bac_won
call @boss_off
goto tenim
label bac_lose
call @boss_retry
ifmap 31805,bac_fight
print 没打过矿工巴卡斯，被送回去了：补给后重跑。
end
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82支线】五兄弟之谜全自动 (吉诺接任务→五层答题→奇洛斯→打布鲁德→领兄弟信物与分身)": `; 照原版数据 npc/giiru/event/ev28*、npc/genout/wpm_31705_25_8、npc/300/sb_5b*.arg：
;   B1 吉诺(29,44) 接任务（Lv31 以上）→ B1~B5 各找"答对"的那座雕像拿答案用纸：
;   B1 青(8,5)、B2 424KG(43,43)、B3 火风(27,43)、B4 地(40,22)、B5 火(17,40)
;   → B5 奇洛斯(25,21) 收 5 张答案换「智慧的结晶」，再跟他说一次接下最后的问题
;   → B5 浦鲁德(25,8) 送上 B6 → 最强的是风火：打布鲁德(15,63) → 走通道到石门(15,60) 进大厅
;   → 大厅五兄弟任选一位交出智慧的结晶，拿他的信物和分身宠物，任务完成。
; 雕像都叫"表示选择的图像"，答错的会把对的答案换成错的，所以一律站到正确雕像旁边按方向说话。
; 需要：Lv31 以上、背包 5 格空位、宠物栏 1 格空位、不能组队（浦鲁德不让组队通过）、打得过 Lv67 的布鲁德。
; 【设定·奖励】五兄弟只能选一位（ev28_ed1~5），选了就拿不到别人的。默认「问我」：走到大厅就停下来，你自己去跟想选的那位说话，
;   交完结晶、对话框关掉后脚本会接着把你送回地面。想让脚本直接选，把下面 let 奖励=问我 的「问我」改成编号或名字：
;   1 利诺恩：利诺恩的首饰＋利则诺顿（地 10，绿人龙）    2 吉诺：奇诺的手环＋邦奇诺（火 10）
;   3 奇洛斯：奇洛斯的戒指＋扬奇洛斯（火 7 水 3）         4 浦洛斯：浦洛斯的笛＋邦浦洛斯（火 5 风 5）
;   5 浦鲁德：布鲁德的竖琴＋布鲁顿（风 8 火 2，黄人龙）
let 奖励=问我
call @trip_on
dim restarts,0
dim tries,0
ifquest 五兄弟之谜,已完成,done
ifquest 五兄弟之谜,进行中,going
; ---------- 还没接：B1 找吉诺 ----------
check 人物等级,<,31,lowlv
ifitem 空位,<,5,bagfull
ifpet 空位,<,1,petfull
qwarp 31701,29,46
waitmap 31701,5,.err.
delay 600
talk 吉诺
dlgauto YES,4,.err.
delay 800
ifquest 五兄弟之谜,进行中,f1
goto .err.

; ---------- 进行中：按所在楼层续跑 ----------
label going
ifmap 31706,f6
ifmap 31705,r5
ifmap 31704,r4
ifmap 31703,r3
ifmap 31702,r2
goto restart
label r5
ifpos 18..32,5..30,f5_top
ifpos 7,65,3,f5
goto restart
label r4
ifpos 5,5,3,f4
goto restart
label r3
ifpos 45,41,3,f3
goto restart
label r2
ifpos 20,2,3,f2
; 不在楼梯口就从 B1 重新走一遍（雕像重复说话不会出错）
label restart
inc restarts
if restarts,>,2,.err.
qwarp 31701,29,46
waitmap 31701,5,.err.
delay 600

; ---------- B1：正确答案"青"(8,5) ----------
label f1
walkpos 41,38
walkpos 43,27
walkpos 39,15
walkpos 27,12
walkpos 15,7
walkpos 8,4
talk 下
dlgauto YES,4,none
delay 600
chmap 11,4,10,.err.
waitmap 31702,5,.err.
heal 60
; ---------- B2：正确答案"424KG"(43,43) ----------
label f2
walkpos 15,14
walkpos 22,26
walkpos 31,38
walkpos 43,44
talk 上
dlgauto YES,4,none
delay 600
chmap 37,41,10,.err.
waitmap 31703,5,.err.
heal 60
; ---------- B3：正确答案"火风"(27,43) ----------
label f3
walkpos 33,36
walkpos 27,42
talk 下
dlgauto YES,4,none
delay 600
walkpos 15,30
walkpos 10,18
walkpos 8,6
chmap 10,4,10,.err.
waitmap 31704,5,.err.
heal 60
; ---------- B4：正确答案"地"(40,22) ----------
label f4
walkpos 17,15
walkpos 18,27
walkpos 30,27
walkpos 40,23
talk 上
dlgauto YES,4,none
delay 600
walkpos 28,30
walkpos 21,42
walkpos 33,45
chmap 37,45,10,.err.
waitmap 31705,5,.err.
heal 60
; ---------- B5：正确答案"火"(17,40) ----------
label f5
walkpos 10,57
walkpos 4,48
walkpos 14,40
walkpos 16,40
talk 右
dlgauto YES,4,none
delay 600
walkpos 23,34

; ---------- B5 上半：奇洛斯换结晶、接最后的问题，浦鲁德送上 B6 ----------
label f5_top
ifitem 智慧的结晶,>=,1,try_warp
ifitem 问题1的答案用纸,<,1,chk_none
ifitem 问题2的答案用纸,<,1,chk_none
ifitem 问题3的答案用纸,<,1,chk_none
ifitem 问题4的答案用纸,<,1,chk_none
ifitem 问题5的答案用纸,<,1,chk_none
goto kiro
label chk_none
; 缺几张时去找奇洛斯会把答案全部收走，先回 B1 补齐
ifitem 问题*的答案用纸,>,0,restart
label kiro
inc tries
if tries,>,6,.err.
talk 奇洛斯
waitdlg *,0,5,.err.
ifdlg 放弃,kiro_keep
ifdlg 资格,kiro_noqual
dlgauto YES,6,.err.
delay 800
label try_warp
inc tries
if tries,>,6,.err.
talk 浦鲁德
waitdlg *,0,5,.err.
ifdlg 外力,inparty
ifdlg 尚未持有,need31
dlgauto YES,4,.err.
waitmap 31706,6,.err.
heal 60
goto f6
label need31
dlgauto YES,3,none
goto kiro
label kiro_keep
; 已接下最后的问题，"要放弃吗"一定按否
button 否
delay 500
dlgauto YES,3,none
goto try_warp
label kiro_noqual
dlgauto YES,3,none
goto restart

; ---------- B6：打布鲁德(风火最强) → 通道 → 石门进大厅 ----------
label f6
ifpos 4..46,2..9,hall
ifpos 13..16,15..59,corridor
walkpos 25,66
walkpos 15,64
label brd_fight
call @boss_solo
talk 布鲁德
waitdlg *,0,5,.err.
dlgauto YES,4,.err.
; 战斗时间不算在等待里：打赢马上送到通道 (15,16)，20 秒还在原地就是打输了（打输不传送，原地补血再打）
waitpos 13..16,15..22,20,brd_lose
call @boss_off
label corridor
walkpos 14,28
walkpos 14,40
walkpos 14,52
walkpos 15,59
; 石门把人传到同一层的大厅，楼层不变，所以等超时后看位置
chmap 15,60,4,hall_chk
label hall_chk
ifpos 4..46,2..9,hall
goto .err.

; ---------- 大厅：交出智慧的结晶 ----------
label hall
ifitem 智慧的结晶,<,1,restart
ifpet 空位,<,1,petfull
; 五兄弟站在大厅北边 (20..32,4)，石门送到的 (14,5) 看不到最右边的浦鲁德：先走到中间
walkpos 26,6
if 奖励,=,1|利诺恩|利诺恩的首饰|首饰|利则诺顿|绿人龙,pick1
if 奖励,=,2|吉诺|奇诺|奇诺的手环|手环|邦奇诺,pick2
if 奖励,=,3|奇洛斯|奇洛斯的戒指|戒指|扬奇洛斯,pick3
if 奖励,=,4|浦洛斯|浦洛斯的笛|笛|邦浦洛斯,pick4
if 奖励,=,5|浦鲁德|布鲁德的竖琴|竖琴|布鲁顿|黄人龙,pick5
if 奖励,!=,问我,pick_unknown
; 不替你选：停下来等你自己挑一位兄弟说话
label ask_pick
print 五兄弟就站在大厅北边（左起 奇洛斯、利诺恩、浦洛斯、吉诺、浦鲁德）。每人给的信物和分身不同，只能选一位。
waituser 请自己跟想选的那位兄弟说话、交出智慧的结晶（选谁就拿谁的信物和分身）
delay 800
ifquest 五兄弟之谜,已完成,leave
delay 1500
ifquest 五兄弟之谜,已完成,leave
goto ask_pick
label pick_unknown
print 开头的奖励设定看不懂，改成停下来让你自己选（可以填 1~5 或兄弟名、宠物名）。
goto ask_pick
label pick5
ifitem 空位,<,1,bagfull
talk 浦鲁德
goto give
label pick1
talk 利诺恩
goto give
label pick2
talk 吉诺
goto give
label pick3
talk 奇洛斯
goto give
label pick4
talk 浦洛斯
label give
dlgauto YES,6,.err.
delay 800
ifquest 五兄弟之谜,已完成,leave
goto .err.
label leave
; 踩大厅的石板(43,6)回到地面
chmap 43,6,15,done
waitmap 300,5,done

label done
print 「五兄弟之谜」已完成。
beep
end
label lowlv
print 吉诺只把任务交给 31 级以上的人，练到 31 级再来。
end
label bagfull
print 背包要留 5 格空位放答案用纸，整理后重跑。
end
label petfull
print 宠物栏要留 1 格空位给兄弟的分身，整理后重跑。
end
label inparty
dlgauto YES,3,none
print 浦鲁德不让组队通过，先解散队伍（包括分身）再重跑。
end
; ---- 打输布鲁德：还在 B6 就原地补满血、骑上骑宠再打（最多 10 次）----
label brd_lose
ifpos 13..16,15..22,corridor
ifpos 4..46,2..9,hall
call @boss_retry
ifmap 31706,brd_fight
print 没打过布鲁德，已经不在 B6：补给后重跑。
end
label .err.
print [异常] 走路、对话或战斗没有按预期完成（背包 5 格、宠物栏 1 格、不能组队），原地重跑会按任务进度接着做。
end
`,

  "【1.82支线】黄金羚羊之谜 (采石场管理人→8楼精灵之石→库伊借心性之镜→6楼打精灵的使者→真知之间→精灵之木→库伊领摩娜西普)": `; 任务日志「黄金羚羊之谜」（jobdaily 第 18 条：事件 29/30/54 进行中，ENDEV=54 已完成）。
; 原版流程（npc/giiru/event/event30.create、event30_1/2/6/7、king/event69_1，genout/wpm_31903_39_4、wpm_31910_*，battle 遇敌组 522、敌人 1060）：
;   1. 吉鲁采石场(31901) 东北的采石场事务所(31902)，采石所管理人(9,7)：完成成人礼后接下调查（事件 30），给「采石场的钥匙」
;   2. 2 楼看门者(39,4) 看到钥匙才开门；一路上到 8 楼(31909)，精灵之石(10,8) 要你去找「真实之眼」（事件 54）
;   3. （达那、福尔德的长老只给提示，可以不找）库伊爷的家(30600) 库伊老爷爷(15,10) 借「心性之镜」（事件 30 完成）
;   4. 带着心性之镜在采石场 6 楼(31907) 遇敌才会碰到「精灵的使者」，打倒掉「真实之眼」
;   5. 8 楼精灵之石听完（事件 29），旁边哈恩的使者(11,3) 送到真知之间(31910)，
;      十三个精灵的使者里只有 (8,9) 那个送到精灵之间（其他的会收走真实之眼、把人丢回下面的楼层）
;   6. 精灵之间(31911) 精灵之木(10,6) 讲完故事给「守护精灵的衣服」（事件 29 完成），出口(10,2) 回到事务所
;   7. 把心性之镜还给库伊老爷爷，得宠物「摩娜西普」（事件 54 完成 = 任务日志「已完成」）
; 续跑：先看任务日志，再看身上的真实之眼、心性之镜、钥匙，在采石场里从所在楼层接着走。
; 有心性之镜时先问库伊（精灵之木那步做完了他就给宠物），还没给才去 6 楼打真实之眼。
; 需要：完成成人礼、背包 3 格空位、宠物栏 1 格空位、单人（看门者、使者不放团队）、打得过 6 楼的怪（Lv55~65）。
; 一路会遇敌：开自动战斗，免得停在战斗指令画面；赶路时逃跑，打真实之眼时才打
call @trip_on
dim tries,0
ifquest 黄金羚羊之谜,已完成,done
ifquest 成人礼,已完成,adult_ok
print 还没完成「成人礼」：采石所管理人要先完成成人礼才肯托付。
end
label adult_ok
check 队伍人数,>,1,in_party
ifmap 31911,r11
ifmap 31910,r10
ifitem 真实之眼,>=,1,go8f
ifitem 心性之镜,>=,1,ask_kui
ifquest 黄金羚羊之谜,进行中,in_progress
; ---- 还没接：采石所管理人 ----
ifitem 空位,<,3,bagfull
print 第一步：去吉鲁采石场的事务所找采石所管理人接任务。
call office
talk 上
dlgauto YES,8,.err.
delay 800
ifquest 黄金羚羊之谜,进行中,go8f
print 管理人没有派任务，请看对话内容。
end

; ---- 进行中、身上没有镜子：先问库伊借镜子（还没见过精灵之石的话他不会借）----
label in_progress
ifitem 空位,<,2,bagfull
call kui
talk 上
dlgauto YES,8,none
delay 800
ifitem 心性之镜,>=,1,farm
; 还没见过 8 楼的精灵之石：上 8 楼
goto go8f

; ---- 有镜子：先问库伊（精灵之木那步做完就会给宠物）----
label ask_kui
ifpet 空位,<,1,petfull
call kui
talk 上
dlgauto YES,8,none
delay 800
ifquest 黄金羚羊之谜,已完成,done
; 还没给：去 6 楼打真实之眼
label farm
ifitem 真实之眼,>=,1,go8f
ifitem 空位,<,2,bagfull
print 第四步：带着心性之镜到采石场 6 楼遇敌，打倒「精灵的使者」拿真实之眼。
call to6f
; 原地打道具的「准头目」：开刷前补满人物和宠物的血、骑上骑宠，不叫分身（那几层多半不能组队）
call @boss_solo
set 赶路逃跑,0
eo
label farm_loop
ifitem 真实之眼,>=,1,farm_done
ifitem 空位,<,1,farm_full
ifitem 心性之镜,<,1,farm_lost
ifmap 31907,farm_wait
stopeo
set 赶路逃跑,1
print 离开了采石场 6 楼（可能战败回村），请回复后重跑本脚本。
end
label farm_wait
eo
delay 2000
goto farm_loop
label farm_full
stopeo
set 赶路逃跑,1
print 背包满了，真实之眼掉不进来：请丢掉用不到的东西再重跑。
end
label farm_lost
stopeo
set 赶路逃跑,1
print 身上没有心性之镜了，遇不到精灵的使者；重跑会去找库伊老爷爷再借。
end
label farm_done
stopeo
set 赶路逃跑,1

; ---- 上 8 楼找精灵之石 ----
label go8f
inc tries
if tries,>,3,.err.
print 上采石场 8 楼找精灵之石。
call to6f
call f6_up
; 吉鲁采石场8楼(31909)：(16,25) → 精灵之石(10,8) 正下方两格 (10,10)
label r09
ifpos 10..12,2..5,r09_top
ifpos 10,10,1,q9_2
ifpos 8,12,3,q9_1
label q9_0
walkpos 8,20
label q9_1
walkpos 8,12
label q9_2
walkpos 10,10
talk 精灵之石
dlgauto YES,8,none
delay 800
ifitem 真实之眼,<,1,need_mirror
; 有真实之眼：哈恩的使者(11,3) 送去真知之间
walkpos 11,4
label r09_top
ifitem 真实之眼,<,1,need_mirror
talk 上
dlgauto YES,6,.err.
waitmap 31910,8,.err.
heal 60
; 真知之间(31910)：只有 (8,9) 的精灵的使者送到精灵之间
label r10
walkpos 8,10
talk 上
dlgauto YES,6,.err.
waitmap 31911,8,.err.
heal 60
; 精灵之间(31911)：精灵之木(10,6) 斜下两格 (8,8)
label r11
ifitem 空位,<,1,bagfull
walkpos 8,8
talk 精灵之木
dlgauto YES,10,.err.
delay 800
ifitem 守护精灵的衣服,<,1,tree_fail
walkpos 10,3
chmap 10,2,15,.err.
waitmap 31902,8,.err.
heal 60
; ---- 把心性之镜还给库伊，领宠物 ----
label give_back
print 第七步：把心性之镜还给库伊老爷爷。
ifpet 空位,<,1,petfull
call kui
talk 上
dlgauto YES,8,.err.
delay 800
ifquest 黄金羚羊之谜,已完成,done
print 库伊老爷爷没有给宠物，请看对话内容（宠物栏要留 1 格）。
end

; 8 楼精灵之石只叫你去找真实之眼：去借镜子
label need_mirror
ifitem 心性之镜,>=,1,farm
print 第三步：去库伊爷的家借心性之镜。
call kui
talk 上
dlgauto YES,8,none
delay 800
ifitem 心性之镜,>=,1,farm
print 库伊老爷爷没有借镜子，请看对话内容。
end

; ---- 库伊爷的家(30600)：库伊老爷爷(15,10) 面前 (15,11) ----
label kui
ifmap 30600,kui_in
qwarp 300,266,296
waitmap 300,8,.err.
delay 600
chmap 266,294,15,.err.
waitmap 30600,8,.err.
label kui_in
walkpos 15,11
return

; ---- 采石场事务所(31902)：采石所管理人(9,7) 面前 (9,8) ----
label office
ifmap 31902,office_in
ifmap 31901,office_1f
call enter
label office_1f
; 吉鲁采石场１楼(31901)：(1,43) → 事务所门口(71,6)，94 步
ifpos 67,10,2,q1_8
ifpos 64,20,2,q1_7
ifpos 54,21,1,q1_6
ifpos 44,21,1,q1_5
ifpos 34,20,1,q1_4
ifpos 24,19,1,q1_3
ifpos 14,19,3,q1_2
ifpos 9,29,6,q1_1
label q1_0
walkpos 9,39
label q1_1
walkpos 9,29
label q1_2
walkpos 14,19
label q1_3
walkpos 24,19
label q1_4
walkpos 34,20
label q1_5
walkpos 44,21
label q1_6
walkpos 54,21
label q1_7
walkpos 64,20
label q1_8
walkpos 67,10
chmap 71,6,15,.err.
waitmap 31902,8,.err.
heal 60
label office_in
walkpos 9,8
return

; 从采石场入口进 1 楼
label enter
qwarp 31901,1,43
waitmap 31901,8,.err.
delay 600
return

; ---- 从所在地方走到 6 楼(31907)；没有钥匙先去事务所拿 ----
label to6f
ifmap 31907,to6f_ok
ifmap 31906,r06
ifmap 31905,r05
ifmap 31904,r04
ifmap 31903,r03
ifmap 31908,to6f_down
ifmap 31909,to6f_down
ifitem 采石场的钥匙,>=,1,to6f_key
ifitem 空位,<,1,bagfull
print 身上没有采石场的钥匙，先去事务所找管理人拿。
call office
talk 上
dlgauto YES,8,none
delay 800
ifitem 采石场的钥匙,<,1,no_key
chmap 0,4,15,.err.
waitmap 31901,8,.err.
heal 60
goto r01b
label to6f_key
ifmap 31902,to6f_office
ifmap 31901,r01
call enter
goto r01
label to6f_office
chmap 0,4,15,.err.
waitmap 31901,8,.err.
heal 60
goto r01b
; 8 楼、7 楼往下走回 6 楼太远：直接从 6 楼往上的路续跑
label to6f_down
return
; 吉鲁采石场１楼(31901)：在事务所门口附近就走东边那条路
label r01
ifpos 60..79,0..20,r01b
ifpos 30,60,3,q1d_13
ifpos 40,63,5,q1d_12
ifpos 48,73,6,q1d_11
ifpos 58,73,6,q1d_10
ifpos 68,63,6,q1d_9
ifpos 60,53,6,q1d_8
ifpos 50,43,2,q1d_7
ifpos 40,43,2,q1d_6
ifpos 38,33,2,q1d_5
ifpos 34,23,4,q1d_4
ifpos 24,19,1,q1d_3
ifpos 14,19,3,q1d_2
ifpos 9,29,6,q1d_1
label q1d_0
walkpos 9,39
label q1d_1
walkpos 9,29
label q1d_2
walkpos 14,19
label q1d_3
walkpos 24,19
label q1d_4
walkpos 34,23
label q1d_5
walkpos 38,33
label q1d_6
walkpos 40,43
label q1d_7
walkpos 50,43
label q1d_8
walkpos 60,53
label q1d_9
walkpos 68,63
label q1d_10
walkpos 58,73
label q1d_11
walkpos 48,73
label q1d_12
walkpos 40,63
label q1d_13
walkpos 30,60
chmap 29,59,15,.err.
waitmap 31903,8,.err.
heal 60
goto r03
; 吉鲁采石场１楼(31901)：事务所门口(71,6) → (29,59)，98 步
label r01b
ifpos 37,62,6,q1b_8
ifpos 45,70,6,q1b_7
ifpos 55,75,6,q1b_6
ifpos 65,66,6,q1b_5
ifpos 75,56,6,q1b_4
ifpos 72,46,4,q1b_3
ifpos 67,36,5,q1b_2
ifpos 67,26,6,q1b_1
label q1b_0
walkpos 66,16
label q1b_1
walkpos 67,26
label q1b_2
walkpos 67,36
label q1b_3
walkpos 72,46
label q1b_4
walkpos 75,56
label q1b_5
walkpos 65,66
label q1b_6
walkpos 55,75
label q1b_7
walkpos 45,70
label q1b_8
walkpos 37,62
chmap 29,59,15,.err.
waitmap 31903,8,.err.
heal 60
; 吉鲁采石场２楼(31903)：(15,66) → 看门者(39,4) 面前 (39,5)，给他看钥匙开门
label r03
ifpos 39,5,3,q3_8
ifpos 42,15,4,q3_7
ifpos 42,25,6,q3_6
ifpos 33,32,3,q3_5
ifpos 29,42,6,q3_4
ifpos 19,43,6,q3_3
ifpos 9,52,2,q3_2
ifpos 7,62,6,q3_1
label q3_0
walkpos 10,72
label q3_1
walkpos 7,62
label q3_2
walkpos 9,52
label q3_3
walkpos 19,43
label q3_4
walkpos 29,42
label q3_5
walkpos 33,32
label q3_6
walkpos 42,25
label q3_7
walkpos 42,15
label q3_8
walkpos 39,5
ifitem 采石场的钥匙,<,1,no_key
talk 上
dlgauto YES,6,.err.
waitmap 31904,8,.err.
heal 60
; 吉鲁采石场３楼(31904)：(7,3) → (5,47)，110 步
label r04
ifpos 8,57,6,q4_9
ifpos 18,61,6,q4_8
ifpos 28,58,6,q4_7
ifpos 38,59,6,q4_6
ifpos 48,53,6,q4_5
ifpos 46,43,6,q4_4
ifpos 36,33,6,q4_3
ifpos 29,23,6,q4_2
ifpos 23,13,6,q4_1
label q4_0
walkpos 17,4
label q4_1
walkpos 23,13
label q4_2
walkpos 29,23
label q4_3
walkpos 36,33
label q4_4
walkpos 46,43
label q4_5
walkpos 48,53
label q4_6
walkpos 38,59
label q4_7
walkpos 28,58
label q4_8
walkpos 18,61
label q4_9
walkpos 8,57
chmap 5,47,15,.err.
waitmap 31905,8,.err.
heal 60
; 吉鲁采石场4楼(31905)：(18,55) → (56,30)，104 步
label r05
ifpos 55,26,6,q5_9
ifpos 54,16,6,q5_8
ifpos 44,6,6,q5_7
ifpos 34,3,6,q5_6
ifpos 25,12,6,q5_5
ifpos 29,21,6,q5_4
ifpos 21,24,5,q5_3
ifpos 11,31,6,q5_2
ifpos 8,41,6,q5_1
label q5_0
walkpos 8,51
label q5_1
walkpos 8,41
label q5_2
walkpos 11,31
label q5_3
walkpos 21,24
label q5_4
walkpos 29,21
label q5_5
walkpos 25,12
label q5_6
walkpos 34,3
label q5_7
walkpos 44,6
label q5_8
walkpos 54,16
label q5_9
walkpos 55,26
chmap 56,30,15,.err.
waitmap 31906,8,.err.
heal 60
; 吉鲁采石场5楼(31906)：(8,6) → (43,51)，57 步
label r06
ifpos 42,44,6,q6_4
ifpos 32,34,6,q6_3
ifpos 29,25,6,q6_2
ifpos 24,15,6,q6_1
label q6_0
walkpos 14,12
label q6_1
walkpos 24,15
label q6_2
walkpos 29,25
label q6_3
walkpos 32,34
label q6_4
walkpos 42,44
chmap 43,51,15,.err.
waitmap 31907,8,.err.
heal 60
label to6f_ok
return

; ---- 6 楼往上到 8 楼（已在 7、8 楼就接着走）----
label f6_up
ifmap 31909,f6_up_ok
ifmap 31908,r08
; 吉鲁采石场6楼(31907)：(14,43) → (54,44)，73 步
ifpos 51,43,6,q7_6
ifpos 42,35,6,q7_5
ifpos 32,36,5,q7_4
ifpos 25,30,6,q7_3
ifpos 17,21,6,q7_2
ifpos 7,23,6,q7_1
label q7_0
walkpos 8,33
label q7_1
walkpos 7,23
label q7_2
walkpos 17,21
label q7_3
walkpos 25,30
label q7_4
walkpos 32,36
label q7_5
walkpos 42,35
label q7_6
walkpos 51,43
chmap 54,44,15,.err.
waitmap 31908,8,.err.
heal 60
; 吉鲁采石场7楼(31908)：(6,47) → (52,4)，70 步
label r08
ifpos 53,14,6,q8_5
ifpos 44,16,6,q8_4
ifpos 34,20,6,q8_3
ifpos 24,27,6,q8_2
ifpos 14,27,6,q8_1
label q8_0
walkpos 6,37
label q8_1
walkpos 14,27
label q8_2
walkpos 24,27
label q8_3
walkpos 34,20
label q8_4
walkpos 44,16
label q8_5
walkpos 53,14
chmap 52,4,15,.err.
waitmap 31909,8,.err.
heal 60
label f6_up_ok
return

label done
print 「黄金羚羊之谜」已完成，库伊老爷爷给了宠物「摩娜西普」，身上还有精灵之木给的「守护精灵的衣服」。
beep
end
label tree_fail
print 精灵之木没有给东西，请看对话内容（背包要留 1 格空位）。
end
label no_key
print 管理人没有给采石场的钥匙，请看对话内容。
end
label in_party
print 看门者、哈恩的使者都不放团队通过，请先离开队伍再跑。
end
label bagfull
print 背包至少要空出 3 格（钥匙、心性之镜、真实之眼、衣服），请整理后再跑。
end
label petfull
print 宠物栏要留 1 格空位给库伊老爷爷的谢礼宠物，请整理后再跑。
end
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82支线】梦幻洞窟 (奇努伊村老人→梦幻洞窟传送迷宫→打恐龙→作梦仙人，来回三趟)": `; 任务日志「梦幻洞窟」（jobdaily 第 19 条：事件 32、33、34 任一进行中或做完一部分都算进行中，ENDEV=34 才算已完成）。
; 原版流程（gamedata/npc/seimu/event/event01.create、event01_1、event01_2，npc/400/sb_mugen.create，npc/genout/mugendungeon.create）：
;   1. 奇努伊村(6000) 村中的老人(73,54) 托你把「先见之光」送给梦幻洞窟的作梦仙人（要先完成成人礼）。
;   2. 梦幻的洞窟(41) 是同一层的传送迷宫，入口(11,8)；仙人(34,25) 前面有两只恐龙（奇卡洛斯/卡卡金宝 33~34,41）挡路，要打倒才过得去。
;   3. 仙人收下先见之光回礼：第一趟「空想的竖琴」(事件 32)、第二趟「空想的帽子」(33)、第三趟「空想的衣服」(34)，第三趟做完才算已完成。
; 续跑：先看任务日志；身上有先见之光就去洞窟，没有就回村找老人（进行中却弄丢了先见之光时，老人会问要不要放弃，
;   原版说"不见了可以再回来找我"，脚本按"是"放弃这一趟、再重新接一次，之前做完的几趟不受影响）。
; 迷宫里按所在的区块决定下一个要踩的传送点，踩错或被传歪也能接着走。
; 打头目（守护兽、挡路的头目）前依序补满人物和宠物的血 → 骑上骑宠 → 叫出 4 个分身凑满 5 人队 → 刷怪配置；没打过就解散分身队、照同样顺序重来（连续 10 次没打过才放弃）；
;   打赢后不自己解散分身：开「赶路逃跑」，下一场遇敌逃跑时服务端自动解散分身队（脚本正常结束时也会收回）。
call @trip_on
dim mz_n,0
dim trip,0
ifquest 梦幻洞窟,已完成,done
ifquest 成人礼,已完成,adult_ok
print 还没完成「成人礼」：村中的老人只把先见之光交给成人。
end
label adult_ok
label route
inc trip
if trip,>,4,.err.
ifitem 先见之光,>=,1,to_cave
ifmap 41,cave_noitem
; ---------- 没有先见之光：回奇努伊村找老人 ----------
label elder
ifitem 空位,<,1,bagfull
qwarp 6000,73,55
waitmap 6000,5,.err.
delay 600
talk 村中的老人
waitdlg *,0,5,.err.
ifdlg 勉强,lost_light
dlgauto YES,6,.err.
delay 800
ifitem 先见之光,>=,1,to_cave
ifquest 梦幻洞窟,已完成,done
print 老人没有给先见之光，请看对话内容。
end
label lost_light
; 进行中但先见之光不见了：放弃这一趟再重接（原版的补发方式）
print 先见之光不见了：按老人的说法放弃这一趟，再重新接一次。
button YES
delay 800
dlgauto YES,3,none
delay 500
talk 村中的老人
waitdlg *,0,5,.err.
ifdlg 勉强,.err.
dlgauto YES,6,.err.
delay 800
ifitem 先见之光,>=,1,to_cave
goto .err.
label cave_noitem
print 在洞窟里但身上没有先见之光，先回村找老人。
goto elder

; ---------- 有先见之光：进梦幻的洞窟 ----------
label to_cave
ifmap 41,in_cave
print 带着先见之光去梦幻的洞窟找作梦仙人……
qwarp 41,11,9
waitmap 41,5,.err.
delay 600
label in_cave
let mz_n=0
label mz
heal 60
ifmap 41,mz_go
goto route
label mz_go
ifpos 61..63,38..40,mz_17
ifpos 6..8,53..55,mz_20
ifpos 29..31,53..56,mz_23
ifpos 54..56,53..55,mz_26
ifpos 44..47,53..55,mz_25
ifpos 44..47,8..11,mz_3
ifpos 44..47,14..17,mz_7
ifpos 38..40,59..62,mz_31
ifpos 38..41,14..17,mz_6
ifpos 13..15,28..32,mz_11
ifpos 38..41,53..55,mz_24
ifpos 60..63,43..47,mz_19
ifpos 38..42,8..11,mz_2
ifpos 44..47,59..62,mz_32
ifpos 11..15,53..57,mz_21
ifpos 22..26,53..56,mz_22
ifpos 54..57,13..17,mz_5
ifpos 54..57,58..62,mz_29
ifpos 60..63,53..62,mz_27
ifpos 5..15,38..41,mz_15
ifpos 5..15,58..62,mz_28
ifpos 54..58,38..47,mz_16
ifpos 22..31,59..62,mz_30
ifpos 6..15,43..47,mz_18
ifpos 5..15,23..32,mz_8
ifpos 54..63,8..17,mz_4
ifpos 5..15,8..17,mz_0
ifpos 54..63,23..33,mz_10
ifpos 21..31,8..17,mz_1
ifpos 22..47,23..47,mz_9
goto mz_lost
label mz_17
walkpos 61,39
inc mz_n
if mz_n,>,40,mz_lost
chmap 61,40,1,mz
goto mz
label mz_20
walkpos 8,54
inc mz_n
if mz_n,>,40,mz_lost
chmap 8,55,1,mz
goto mz
label mz_23
walkpos 29,54
inc mz_n
if mz_n,>,40,mz_lost
chmap 29,55,1,mz
goto mz
label mz_26
walkpos 56,54
inc mz_n
if mz_n,>,40,mz_lost
chmap 56,55,1,mz
goto mz
label mz_25
walkpos 45,54
inc mz_n
if mz_n,>,40,mz_lost
chmap 45,55,1,mz
goto mz
label mz_3
walkpos 45,9
inc mz_n
if mz_n,>,40,mz_lost
chmap 45,10,1,mz
goto mz
label mz_7
walkpos 45,15
inc mz_n
if mz_n,>,40,mz_lost
chmap 45,14,1,mz
goto mz
label mz_31
walkpos 40,60
inc mz_n
if mz_n,>,40,mz_lost
chmap 40,59,1,mz
goto mz
label mz_6
walkpos 40,15
inc mz_n
if mz_n,>,40,mz_lost
chmap 40,14,1,mz
goto mz
label mz_11
walkpos 13,30
inc mz_n
if mz_n,>,40,mz_lost
chmap 13,29,1,mz
goto mz
label mz_24
walkpos 40,54
inc mz_n
if mz_n,>,40,mz_lost
chmap 40,55,1,mz
goto mz
label mz_19
walkpos 61,45
inc mz_n
if mz_n,>,40,mz_lost
chmap 61,44,1,mz
goto mz
label mz_2
walkpos 40,9
inc mz_n
if mz_n,>,40,mz_lost
chmap 40,10,1,mz
goto mz
label mz_32
walkpos 45,60
inc mz_n
if mz_n,>,40,mz_lost
chmap 45,59,1,mz
goto mz
label mz_21
walkpos 13,54
inc mz_n
if mz_n,>,40,mz_lost
chmap 13,55,1,mz
goto mz
label mz_22
walkpos 24,54
inc mz_n
if mz_n,>,40,mz_lost
chmap 24,55,1,mz
goto mz
label mz_5
walkpos 56,13
inc mz_n
if mz_n,>,40,mz_lost
chmap 56,14,1,mz
goto mz
label mz_29
walkpos 56,58
inc mz_n
if mz_n,>,40,mz_lost
chmap 56,59,1,mz
goto mz
label mz_27
walkpos 61,54
inc mz_n
if mz_n,>,40,mz_lost
chmap 61,55,1,mz
goto mz
label mz_15
walkpos 8,39
inc mz_n
if mz_n,>,40,mz_lost
chmap 8,40,1,mz
goto mz
label mz_28
walkpos 8,58
inc mz_n
if mz_n,>,40,mz_lost
chmap 8,59,1,mz
goto mz
label mz_16
walkpos 56,39
inc mz_n
if mz_n,>,40,mz_lost
chmap 56,40,1,mz
goto mz
label mz_30
walkpos 24,60
inc mz_n
if mz_n,>,40,mz_lost
chmap 24,59,1,mz
goto mz
label mz_18
walkpos 8,45
inc mz_n
if mz_n,>,40,mz_lost
chmap 8,44,1,mz
goto mz
label mz_8
walkpos 8,30
inc mz_n
if mz_n,>,40,mz_lost
chmap 8,29,1,mz
goto mz
label mz_4
walkpos 56,9
inc mz_n
if mz_n,>,40,mz_lost
chmap 56,10,1,mz
goto mz
label mz_0
walkpos 8,13
inc mz_n
if mz_n,>,40,mz_lost
chmap 8,14,1,mz
goto mz
label mz_10
walkpos 56,24
inc mz_n
if mz_n,>,40,mz_lost
chmap 56,25,1,mz
goto mz
label mz_1
walkpos 24,13
inc mz_n
if mz_n,>,40,mz_lost
chmap 24,14,1,mz
goto mz
label mz_9
goto mz_goal

; ---------- 到了恐龙那一块：北边是仙人，南边要先打恐龙 ----------
label mz_goal
ifpos 22..47,23..39,sage
walkpos 33,43
walkpos 33,42
call @boss_on
talk 卡卡金宝
waitdlg *,0,5,fight_other
dlgauto YES,4,.err.
waitpos 32..35,38..39,20,dino_lose
call @boss_off
goto sage
label fight_other
; 卡卡金宝刚被打倒还没出来时，改打旁边的奇卡洛斯
walkpos 34,42
call @boss_on
talk 奇卡洛斯
waitdlg *,0,5,.err.
dlgauto YES,4,.err.
waitpos 32..35,38..39,20,dino_lose
call @boss_off
label sage
walkpos 33,33
walkpos 33,27
walkpos 33,25
ifitem 空位,<,1,bagfull
talk 梦见的仙人
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 800
ifitem 先见之光,>=,1,sage_fail
ifquest 梦幻洞窟,已完成,done
print 仙人收下了先见之光，回村找老人接下一趟。
let trip=0
goto elder
label sage_fail
print 仙人没有收下先见之光（背包要留 1 格空位放回礼），请看对话内容。
end

label mz_lost
print [异常] 在迷宫里走了太多步还没到恐龙那里，原地重跑会按所在位置接着走。
end
label done
print 「梦幻洞窟」已完成（三趟都送到了：空想的竖琴、帽子、衣服）。
beep
end
label bagfull
print 背包至少要空出 1 格才能收先见之光和仙人的回礼，请整理后再跑。
end
; ---- 打输恐龙：补血、重建 5 人分身队，照所在位置再走过去打 ----
label dino_lose
ifpos 32..35,38..39,dino_won
call @boss_retry
goto mz
label dino_won
call @boss_off
goto sage
label .err.
print [异常] 走路、对话或战斗超时（被恐龙打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82支线】信差马祖 (霍特尔马祖接信→水田之家房子主人→地下迷宫三层→卡伊特→回霍特尔领谢礼)": `; 任务日志「信差马祖」（jobdaily 第 21 条：事件 37、38 进行中，ENDEV=38 已完成）。
; 原版流程（npc/extra/event/marju.create、marju、marju01，迷宫 genout/meiro.create、wpm_120_19_15）：
;   1. 霍特尔村(1300) 马祖(70,51)：Lv50 以上，接下送信打工（事件 37），给「邮寄物」
;   2. 萨伊那斯(100) (549,638) 进靠近水田的家(120)，房子主人(19,15)（Lv50 以上、单人）送到地下迷宫(122)
;   3. 迷宫三层：122 (6,5) → (289,168) → 118 (232,12) → (13,8) → 119 (96,4) → 卡伊特(97,88)，共约 3200 步
;   4. 卡伊特收下邮寄物，给「切绳石」（事件 37 完成；切绳石可以打开迷宫里的宝袋，用一次就没了，不在本脚本内）
;   5. 119 的 (103,93) 出口到岬之家(121)，回霍特尔找马祖领谢礼（马祖的斧头/矛/棍棒随机一件，事件 38 完成 = 已完成）
; 续跑：先看任务日志，再看身上的邮寄物；在迷宫里就从所在楼层、所在路段接着走。
; 进行中再找马祖会问“这封信、很像无法送到吗？”（按是会放弃），dlgauto 一律按“否”。
; 需要：Lv50 以上、背包 1 格空位、单人；迷宫一路遇敌很多，赶路时自动逃跑。
call @trip_on
ifquest 信差马祖,已完成,done
check 人物等级,<,50,lowlv
check 队伍人数,>,1,in_party
ifmap 119,m119
ifmap 118,m118
ifmap 122,m122
ifmap 120,m120
ifmap 121,m121
ifquest 信差马祖,进行中,in_progress
; ---- 还没接：霍特尔找马祖 ----
ifitem 空位,<,1,bagfull
print 第一步：去霍特尔村找马祖接下送信的打工。
call marju
dlgauto YES,6,.err.
delay 800
ifquest 信差马祖,进行中,go_maze
print 马祖没有派任务，请看对话内容。
end

label in_progress
ifitem 邮寄物,>=,1,go_maze
; 没有邮寄物：信已经送到了就去领谢礼（还没送到却把信弄丢了，马祖会问要不要放弃，脚本按“否”）
goto reward

; ---- 进迷宫 ----
label go_maze
print 第二步：去萨伊那斯 (549,638) 靠近水田的家，请房子主人送进地下迷宫。
qwarp 100,548,638
waitmap 100,8,.err.
delay 600
chmap 549,638,15,.err.
waitmap 120,8,.err.
heal 60
label m120
walkpos 19,16
talk 上
dlgauto YES,6,.err.
waitmap 122,8,.err.
heal 60
label m122
print 第三步：穿过地下迷宫三层去找卡伊特（路很长）。
; 迷宫(122)：(6,5) → (289,168)，1066 步
label z22
ifpos 280,164,5,z22_87
ifpos 276,154,5,z22_86
ifpos 282,148,5,z22_85
ifpos 286,158,4,z22_84
ifpos 289,146,2,z22_83
ifpos 280,139,5,z22_82
ifpos 270,144,5,z22_81
ifpos 258,146,5,z22_80
ifpos 246,148,5,z22_79
ifpos 240,146,5,z22_78
ifpos 248,140,5,z22_77
ifpos 260,140,5,z22_76
ifpos 270,133,5,z22_75
ifpos 282,133,5,z22_74
ifpos 284,127,4,z22_73
ifpos 272,127,5,z22_72
ifpos 260,127,5,z22_71
ifpos 252,129,5,z22_70
ifpos 258,121,5,z22_69
ifpos 270,121,5,z22_68
ifpos 282,121,5,z22_67
ifpos 289,113,2,z22_66
ifpos 289,101,2,z22_65
ifpos 289,89,2,z22_64
ifpos 285,78,4,z22_63
ifpos 273,78,5,z22_62
ifpos 265,73,5,z22_61
ifpos 277,72,5,z22_60
ifpos 289,69,2,z22_59
ifpos 289,57,2,z22_58
ifpos 289,45,2,z22_57
ifpos 277,42,5,z22_56
ifpos 273,36,5,z22_55
ifpos 285,36,4,z22_54
ifpos 289,25,2,z22_53
ifpos 289,13,2,z22_52
ifpos 281,5,6,z22_51
ifpos 276,15,5,z22_50
ifpos 271,23,6,z22_49
ifpos 270,11,5,z22_48
ifpos 261,5,6,z22_47
ifpos 249,5,6,z22_46
ifpos 253,12,5,z22_45
ifpos 264,15,5,z22_44
ifpos 253,18,5,z22_43
ifpos 241,17,4,z22_42
ifpos 237,5,6,z22_41
ifpos 225,5,6,z22_40
ifpos 213,5,6,z22_39
ifpos 204,11,5,z22_38
ifpos 204,23,5,z22_37
ifpos 198,21,5,z22_36
ifpos 198,9,4,z22_35
ifpos 187,5,6,z22_34
ifpos 175,5,6,z22_33
ifpos 163,5,6,z22_32
ifpos 156,13,5,z22_31
ifpos 162,23,5,z22_30
ifpos 162,35,5,z22_29
ifpos 161,47,4,z22_28
ifpos 149,48,5,z22_27
ifpos 138,51,5,z22_26
ifpos 130,57,5,z22_25
ifpos 120,53,5,z22_24
ifpos 114,53,5,z22_23
ifpos 113,65,5,z22_22
ifpos 108,57,5,z22_21
ifpos 103,48,5,z22_20
ifpos 91,48,5,z22_19
ifpos 84,41,5,z22_18
ifpos 77,41,4,z22_17
ifpos 65,42,5,z22_16
ifpos 53,42,5,z22_15
ifpos 43,48,5,z22_14
ifpos 31,47,6,z22_13
ifpos 39,42,5,z22_12
ifpos 41,36,5,z22_11
ifpos 29,36,5,z22_10
ifpos 25,30,5,z22_9
ifpos 36,27,5,z22_8
ifpos 25,24,5,z22_7
ifpos 29,18,5,z22_6
ifpos 33,12,5,z22_5
ifpos 21,12,5,z22_4
ifpos 16,21,5,z22_3
ifpos 16,33,5,z22_2
ifpos 10,27,5,z22_1
ifpos 10,15,5,z22_0
label z22_0
walkpos 10,15
label z22_1
walkpos 10,27
label z22_2
walkpos 16,33
label z22_3
walkpos 16,21
label z22_4
walkpos 21,12
label z22_5
walkpos 33,12
label z22_6
walkpos 29,18
label z22_7
walkpos 25,24
label z22_8
walkpos 36,27
label z22_9
walkpos 25,30
label z22_10
walkpos 29,36
label z22_11
walkpos 41,36
label z22_12
walkpos 39,42
label z22_13
walkpos 31,47
label z22_14
walkpos 43,48
label z22_15
walkpos 53,42
label z22_16
walkpos 65,42
label z22_17
walkpos 77,41
label z22_18
walkpos 84,41
label z22_19
walkpos 91,48
label z22_20
walkpos 103,48
label z22_21
walkpos 108,57
label z22_22
walkpos 113,65
label z22_23
walkpos 114,53
label z22_24
walkpos 120,53
label z22_25
walkpos 130,57
label z22_26
walkpos 138,51
label z22_27
walkpos 149,48
label z22_28
walkpos 161,47
label z22_29
walkpos 162,35
label z22_30
walkpos 162,23
label z22_31
walkpos 156,13
label z22_32
walkpos 163,5
label z22_33
walkpos 175,5
label z22_34
walkpos 187,5
label z22_35
walkpos 198,9
label z22_36
walkpos 198,21
label z22_37
walkpos 204,23
label z22_38
walkpos 204,11
label z22_39
walkpos 213,5
label z22_40
walkpos 225,5
label z22_41
walkpos 237,5
label z22_42
walkpos 241,17
label z22_43
walkpos 253,18
label z22_44
walkpos 264,15
label z22_45
walkpos 253,12
label z22_46
walkpos 249,5
label z22_47
walkpos 261,5
label z22_48
walkpos 270,11
label z22_49
walkpos 271,23
label z22_50
walkpos 276,15
label z22_51
walkpos 281,5
label z22_52
walkpos 289,13
label z22_53
walkpos 289,25
label z22_54
walkpos 285,36
label z22_55
walkpos 273,36
label z22_56
walkpos 277,42
label z22_57
walkpos 289,45
label z22_58
walkpos 289,57
label z22_59
walkpos 289,69
label z22_60
walkpos 277,72
label z22_61
walkpos 265,73
label z22_62
walkpos 273,78
label z22_63
walkpos 285,78
label z22_64
walkpos 289,89
label z22_65
walkpos 289,101
label z22_66
walkpos 289,113
label z22_67
walkpos 282,121
label z22_68
walkpos 270,121
label z22_69
walkpos 258,121
label z22_70
walkpos 252,129
label z22_71
walkpos 260,127
label z22_72
walkpos 272,127
label z22_73
walkpos 284,127
label z22_74
walkpos 282,133
label z22_75
walkpos 270,133
label z22_76
walkpos 260,140
label z22_77
walkpos 248,140
label z22_78
walkpos 240,146
label z22_79
walkpos 246,148
label z22_80
walkpos 258,146
label z22_81
walkpos 270,144
label z22_82
walkpos 280,139
label z22_83
walkpos 289,146
label z22_84
walkpos 286,158
label z22_85
walkpos 282,148
label z22_86
walkpos 276,154
label z22_87
walkpos 280,164
label z22_88
chmap 289,168,15,.err.
waitmap 118,8,.err.
heal 60
label m118
; 迷宫(118)：(232,12) → (13,8)，1384 步
label z18
ifpos 17,9,5,z18_114
ifpos 29,9,5,z18_113
ifpos 39,13,5,z18_112
ifpos 45,13,5,z18_111
ifpos 55,9,5,z18_110
ifpos 67,9,6,z18_109
ifpos 61,15,5,z18_108
ifpos 51,19,5,z18_107
ifpos 51,31,5,z18_106
ifpos 57,37,5,z18_105
ifpos 57,25,5,z18_104
ifpos 67,21,5,z18_103
ifpos 69,33,5,z18_102
ifpos 77,39,5,z18_101
ifpos 75,45,5,z18_100
ifpos 65,51,5,z18_99
ifpos 53,51,5,z18_98
ifpos 47,57,5,z18_97
ifpos 59,57,5,z18_96
ifpos 71,57,5,z18_95
ifpos 81,51,5,z18_94
ifpos 87,59,5,z18_93
ifpos 87,71,5,z18_92
ifpos 81,69,5,z18_91
ifpos 73,63,5,z18_90
ifpos 61,63,5,z18_89
ifpos 51,69,5,z18_88
ifpos 39,69,5,z18_87
ifpos 37,75,5,z18_86
ifpos 49,75,5,z18_85
ifpos 55,81,5,z18_84
ifpos 45,85,5,z18_83
ifpos 45,97,5,z18_82
ifpos 45,109,5,z18_81
ifpos 57,111,5,z18_80
ifpos 59,117,5,z18_79
ifpos 47,117,5,z18_78
ifpos 37,123,5,z18_77
ifpos 27,127,5,z18_76
ifpos 27,139,5,z18_75
ifpos 33,145,5,z18_74
ifpos 33,133,5,z18_73
ifpos 43,129,5,z18_72
ifpos 53,123,5,z18_71
ifpos 63,127,6,z18_70
ifpos 69,121,5,z18_69
ifpos 75,111,5,z18_68
ifpos 67,105,5,z18_67
ifpos 69,99,5,z18_66
ifpos 75,91,5,z18_65
ifpos 81,93,5,z18_64
ifpos 83,105,5,z18_63
ifpos 87,95,5,z18_62
ifpos 93,101,5,z18_61
ifpos 103,105,5,z18_60
ifpos 111,112,5,z18_59
ifpos 102,117,5,z18_58
ifpos 90,117,5,z18_57
ifpos 94,123,5,z18_56
ifpos 106,123,5,z18_55
ifpos 114,132,6,z18_54
ifpos 120,128,5,z18_53
ifpos 117,116,5,z18_52
ifpos 117,104,5,z18_51
ifpos 108,99,5,z18_50
ifpos 100,94,6,z18_49
ifpos 112,93,5,z18_48
ifpos 123,96,5,z18_47
ifpos 123,108,5,z18_46
ifpos 128,120,5,z18_45
ifpos 130,110,4,z18_44
ifpos 129,98,5,z18_43
ifpos 129,86,5,z18_42
ifpos 132,75,5,z18_41
ifpos 135,86,5,z18_40
ifpos 135,98,5,z18_39
ifpos 142,105,5,z18_38
ifpos 153,102,5,z18_37
ifpos 142,98,4,z18_36
ifpos 141,86,5,z18_35
ifpos 144,75,5,z18_34
ifpos 148,86,6,z18_33
ifpos 160,87,5,z18_32
ifpos 165,96,5,z18_31
ifpos 171,92,5,z18_30
ifpos 177,92,5,z18_29
ifpos 177,104,5,z18_28
ifpos 183,114,5,z18_27
ifpos 183,126,5,z18_26
ifpos 188,134,6,z18_25
ifpos 192,123,5,z18_24
ifpos 196,134,6,z18_23
ifpos 201,126,5,z18_22
ifpos 196,116,4,z18_21
ifpos 192,105,5,z18_20
ifpos 183,100,5,z18_19
ifpos 183,88,5,z18_18
ifpos 184,76,4,z18_17
ifpos 195,72,5,z18_16
ifpos 195,60,5,z18_15
ifpos 201,64,5,z18_14
ifpos 204,75,5,z18_13
ifpos 207,64,5,z18_12
ifpos 213,60,5,z18_11
ifpos 213,72,5,z18_10
ifpos 218,80,6,z18_9
ifpos 219,68,5,z18_8
ifpos 225,68,5,z18_7
ifpos 225,80,5,z18_6
ifpos 232,84,6,z18_5
ifpos 232,72,6,z18_4
ifpos 232,60,6,z18_3
ifpos 232,48,6,z18_2
ifpos 232,36,6,z18_1
ifpos 232,24,6,z18_0
label z18_0
walkpos 232,24
label z18_1
walkpos 232,36
label z18_2
walkpos 232,48
label z18_3
walkpos 232,60
label z18_4
walkpos 232,72
label z18_5
walkpos 232,84
label z18_6
walkpos 225,80
label z18_7
walkpos 225,68
label z18_8
walkpos 219,68
label z18_9
walkpos 218,80
label z18_10
walkpos 213,72
label z18_11
walkpos 213,60
label z18_12
walkpos 207,64
label z18_13
walkpos 204,75
label z18_14
walkpos 201,64
label z18_15
walkpos 195,60
label z18_16
walkpos 195,72
label z18_17
walkpos 184,76
label z18_18
walkpos 183,88
label z18_19
walkpos 183,100
label z18_20
walkpos 192,105
label z18_21
walkpos 196,116
label z18_22
walkpos 201,126
label z18_23
walkpos 196,134
label z18_24
walkpos 192,123
label z18_25
walkpos 188,134
label z18_26
walkpos 183,126
label z18_27
walkpos 183,114
label z18_28
walkpos 177,104
label z18_29
walkpos 177,92
label z18_30
walkpos 171,92
label z18_31
walkpos 165,96
label z18_32
walkpos 160,87
label z18_33
walkpos 148,86
label z18_34
walkpos 144,75
label z18_35
walkpos 141,86
label z18_36
walkpos 142,98
label z18_37
walkpos 153,102
label z18_38
walkpos 142,105
label z18_39
walkpos 135,98
label z18_40
walkpos 135,86
label z18_41
walkpos 132,75
label z18_42
walkpos 129,86
label z18_43
walkpos 129,98
label z18_44
walkpos 130,110
label z18_45
walkpos 128,120
label z18_46
walkpos 123,108
label z18_47
walkpos 123,96
label z18_48
walkpos 112,93
label z18_49
walkpos 100,94
label z18_50
walkpos 108,99
label z18_51
walkpos 117,104
label z18_52
walkpos 117,116
label z18_53
walkpos 120,128
label z18_54
walkpos 114,132
label z18_55
walkpos 106,123
label z18_56
walkpos 94,123
label z18_57
walkpos 90,117
label z18_58
walkpos 102,117
label z18_59
walkpos 111,112
label z18_60
walkpos 103,105
label z18_61
walkpos 93,101
label z18_62
walkpos 87,95
label z18_63
walkpos 83,105
label z18_64
walkpos 81,93
label z18_65
walkpos 75,91
label z18_66
walkpos 69,99
label z18_67
walkpos 67,105
label z18_68
walkpos 75,111
label z18_69
walkpos 69,121
label z18_70
walkpos 63,127
label z18_71
walkpos 53,123
label z18_72
walkpos 43,129
label z18_73
walkpos 33,133
label z18_74
walkpos 33,145
label z18_75
walkpos 27,139
label z18_76
walkpos 27,127
label z18_77
walkpos 37,123
label z18_78
walkpos 47,117
label z18_79
walkpos 59,117
label z18_80
walkpos 57,111
label z18_81
walkpos 45,109
label z18_82
walkpos 45,97
label z18_83
walkpos 45,85
label z18_84
walkpos 55,81
label z18_85
walkpos 49,75
label z18_86
walkpos 37,75
label z18_87
walkpos 39,69
label z18_88
walkpos 51,69
label z18_89
walkpos 61,63
label z18_90
walkpos 73,63
label z18_91
walkpos 81,69
label z18_92
walkpos 87,71
label z18_93
walkpos 87,59
label z18_94
walkpos 81,51
label z18_95
walkpos 71,57
label z18_96
walkpos 59,57
label z18_97
walkpos 47,57
label z18_98
walkpos 53,51
label z18_99
walkpos 65,51
label z18_100
walkpos 75,45
label z18_101
walkpos 77,39
label z18_102
walkpos 69,33
label z18_103
walkpos 67,21
label z18_104
walkpos 57,25
label z18_105
walkpos 57,37
label z18_106
walkpos 51,31
label z18_107
walkpos 51,19
label z18_108
walkpos 61,15
label z18_109
walkpos 67,9
label z18_110
walkpos 55,9
label z18_111
walkpos 45,13
label z18_112
walkpos 39,13
label z18_113
walkpos 29,9
label z18_114
walkpos 17,9
label z18_115
chmap 13,8,15,.err.
waitmap 119,8,.err.
heal 60
label m119
; 迷宫(119)：(96,4) → (97,89)，754 步
label z19
ifpos 97,89,6,z19_62
ifpos 87,84,6,z19_61
ifpos 91,73,5,z19_60
ifpos 103,79,3,z19_59
ifpos 109,70,4,z19_58
ifpos 98,62,5,z19_57
ifpos 86,62,5,z19_56
ifpos 74,70,3,z19_55
ifpos 66,82,3,z19_54
ifpos 69,94,3,z19_53
ifpos 77,106,3,z19_52
ifpos 85,118,4,z19_51
ifpos 97,123,5,z19_50
ifpos 109,123,4,z19_49
ifpos 121,111,4,z19_48
ifpos 131,99,2,z19_47
ifpos 135,87,4,z19_46
ifpos 129,75,4,z19_45
ifpos 122,63,2,z19_44
ifpos 124,51,4,z19_43
ifpos 114,41,5,z19_42
ifpos 102,41,5,z19_41
ifpos 90,41,5,z19_40
ifpos 78,41,4,z19_39
ifpos 67,53,3,z19_38
ifpos 60,65,4,z19_37
ifpos 53,77,3,z19_36
ifpos 56,89,5,z19_35
ifpos 63,101,4,z19_34
ifpos 62,113,6,z19_33
ifpos 68,125,4,z19_32
ifpos 77,137,6,z19_31
ifpos 84,144,5,z19_30
ifpos 96,144,5,z19_29
ifpos 108,144,5,z19_28
ifpos 120,147,6,z19_27
ifpos 119,158,6,z19_26
ifpos 107,158,5,z19_25
ifpos 95,158,5,z19_24
ifpos 83,158,5,z19_23
ifpos 71,158,5,z19_22
ifpos 61,164,5,z19_21
ifpos 73,166,6,z19_20
ifpos 85,166,6,z19_19
ifpos 97,166,6,z19_18
ifpos 109,166,6,z19_17
ifpos 121,166,6,z19_16
ifpos 133,163,6,z19_15
ifpos 145,151,4,z19_14
ifpos 157,139,4,z19_13
ifpos 166,127,4,z19_12
ifpos 166,115,6,z19_11
ifpos 172,103,3,z19_10
ifpos 175,91,4,z19_9
ifpos 168,79,5,z19_8
ifpos 161,67,5,z19_7
ifpos 155,55,5,z19_6
ifpos 154,43,6,z19_5
ifpos 154,31,6,z19_4
ifpos 143,19,4,z19_3
ifpos 131,9,6,z19_2
ifpos 119,9,6,z19_1
ifpos 107,9,6,z19_0
label z19_0
walkpos 107,9
label z19_1
walkpos 119,9
label z19_2
walkpos 131,9
label z19_3
walkpos 143,19
label z19_4
walkpos 154,31
label z19_5
walkpos 154,43
label z19_6
walkpos 155,55
label z19_7
walkpos 161,67
label z19_8
walkpos 168,79
label z19_9
walkpos 175,91
label z19_10
walkpos 172,103
label z19_11
walkpos 166,115
label z19_12
walkpos 166,127
label z19_13
walkpos 157,139
label z19_14
walkpos 145,151
label z19_15
walkpos 133,163
label z19_16
walkpos 121,166
label z19_17
walkpos 109,166
label z19_18
walkpos 97,166
label z19_19
walkpos 85,166
label z19_20
walkpos 73,166
label z19_21
walkpos 61,164
label z19_22
walkpos 71,158
label z19_23
walkpos 83,158
label z19_24
walkpos 95,158
label z19_25
walkpos 107,158
label z19_26
walkpos 119,158
label z19_27
walkpos 120,147
label z19_28
walkpos 108,144
label z19_29
walkpos 96,144
label z19_30
walkpos 84,144
label z19_31
walkpos 77,137
label z19_32
walkpos 68,125
label z19_33
walkpos 62,113
label z19_34
walkpos 63,101
label z19_35
walkpos 56,89
label z19_36
walkpos 53,77
label z19_37
walkpos 60,65
label z19_38
walkpos 67,53
label z19_39
walkpos 78,41
label z19_40
walkpos 90,41
label z19_41
walkpos 102,41
label z19_42
walkpos 114,41
label z19_43
walkpos 124,51
label z19_44
walkpos 122,63
label z19_45
walkpos 129,75
label z19_46
walkpos 135,87
label z19_47
walkpos 131,99
label z19_48
walkpos 121,111
label z19_49
walkpos 109,123
label z19_50
walkpos 97,123
label z19_51
walkpos 85,118
label z19_52
walkpos 77,106
label z19_53
walkpos 69,94
label z19_54
walkpos 66,82
label z19_55
walkpos 74,70
label z19_56
walkpos 86,62
label z19_57
walkpos 98,62
label z19_58
walkpos 109,70
label z19_59
walkpos 103,79
label z19_60
walkpos 91,73
label z19_61
walkpos 87,84
label z19_62
walkpos 97,89
label m119_kite
; ---- 卡伊特(97,88)：交邮寄物 ----
talk 上
dlgauto YES,6,.err.
delay 800
ifitem 邮寄物,>=,1,kite_fail
label m119_exit
walkpos 103,92
chmap 103,93,15,.err.
waitmap 121,8,.err.
label m121
chmap 10,16,15,.err.
waitmap 100,8,.err.

; ---- 回霍特尔找马祖领谢礼 ----
label reward
ifitem 空位,<,1,bagfull
print 第四步：回霍特尔村找马祖领谢礼。
call marju
dlgauto YES,6,none
delay 800
ifquest 信差马祖,已完成,done
ifitem 邮寄物,>=,1,go_maze
print 马祖没有给谢礼：信还没送到卡伊特手上，而且邮寄物不见了。请自己找马祖按“是”放弃，再重新接一次。
end

; 霍特尔村(1300) 马祖(70,51) 旁边 (69,51)
label marju
qwarp 1300,69,51
waitmap 1300,8,.err.
delay 600
talk 马祖
return

label done
print 「信差马祖」已完成（马祖给了他珍藏的武器）。
beep
end
label kite_fail
print 卡伊特没有收下邮寄物，请看对话内容（背包要留 1 格放切绳石）。
end
label lowlv
print 等级不够：马祖与迷宫的房子主人都要 50 级以上。
end
label in_party
print 迷宫的房子主人不放团队进去，请先离开队伍再跑。
end
label bagfull
print 背包要空出 1 格，请整理后再跑。
end
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度和所在路段接着做。
end
`,

  "【1.82四大】琉璃洞窟·大地的羁绊（拉鲁→伊布→女神蒂亚特）": `; 任务日志「琉璃洞窟(一)」（jobdaily 第 22 条：NOWEV=39 进行中，ENDEV=39 已完成），奖励「大地的羁绊[地]」(2701)，是漆黑洞窟和转生要的四件信物之一。
; 原版流程（gamedata/npc/jaruga/event/ruri01~04、ruri.create）：
;   1. 加鲁卡 (229,988) 进森林的独栋房屋，拉鲁请你帮忙（事件 39），给「拉鲁的项链」。
;   2. 加鲁卡 (158,1005) 的伊布听了之后交出「雅哈奴的日记」（给完他会换地方，脚本会去他可能在的地方找）。
;   3. 进琉璃洞窟（加鲁卡 359,671 守人：Lv65 以上、做完成人礼、单人）。3 楼「大地的审判」只放任务进行中的人过去；
;      9 楼、14 楼的大地的守护兽要打倒，14 楼打赢后送到 15 楼。11 楼只有 (5,32) 通 12 楼，其他门通到假的 12 楼。
;   4. 15 楼女神蒂亚特收下日记和项链，给「大地的羁绊」，任务完成。
; 续跑：先看任务日志；进行中就看项链、日记齐不齐，缺哪样补哪样；在洞窟里就从所在楼层接着走。
; 注意：进行中而项链还在身上时别找拉鲁，他会问你要不要放弃。
; 打头目（守护兽、挡路的头目）前依序补满人物和宠物的血 → 骑上骑宠 → 叫出 4 个分身凑满 5 人队 → 刷怪配置；没打过就解散分身队、照同样顺序重来（连续 10 次没打过才放弃）；
;   打赢后不自己解散分身：开「赶路逃跑」，下一场遇敌逃跑时服务端自动解散分身队（脚本正常结束时也会收回）。
call @trip_on
ifquest 琉璃洞窟,已完成,done
check 人物等级,<,65,lowlv
ifquest 成人礼,已完成,adult_ok
goto no_adult
label adult_ok
check 队伍人数,>,1,@clone_clr
label party_ok
ifquest 琉璃洞窟,进行中,in_progress
ifitem 空位,<,2,bagfull
print 第一步：去加鲁卡森林的独栋房屋找拉鲁接任务。
label laru
qwarp 200,229,986
waitmap 200,8,.err.
chmap 229,988,90,.err.
talk 拉鲁
dlgauto YES,6,.err.
delay 800
ifquest 琉璃洞窟,进行中,in_progress
print 拉鲁没有派任务，请确认已完成成人礼。
end
label in_progress
ifitem 拉鲁的项链,<,1,need_necklace
ifitem 雅哈奴的日记,<,1,need_diary
goto to_cave
label need_necklace
print 项链不见了，回去找拉鲁再要一条。
goto laru
label need_diary
print 第二步：去加鲁卡找伊布拿日记。
; 伊布给过日记后会换地方：下面 8 个地点轮流快速传送过去找
let ib_n=0
label ib_next
inc ib_n
let ib_x=160
let ib_y=1005
if ib_n,=,1,ib_go
let ib_x=215
let ib_y=1019
if ib_n,=,2,ib_go
let ib_x=198
let ib_y=1003
if ib_n,=,3,ib_go
let ib_x=186
let ib_y=1034
if ib_n,=,4,ib_go
let ib_x=173
let ib_y=1010
if ib_n,=,5,ib_go
let ib_x=99
let ib_y=1087
if ib_n,=,6,ib_go
let ib_x=115
let ib_y=1013
if ib_n,=,7,ib_go
let ib_x=218
let ib_y=955
if ib_n,=,8,ib_go
print 找不到伊布（他给过日记后会换地方），请在加鲁卡南边找到他再重跑。
end
label ib_go
qwarp 200,ib_x,ib_y
waitmap 200,8,.err.
delay 800
ifitem 空位,<,1,bagfull
talk 伊布
dlgauto YES,5,none
delay 600
ifitem 雅哈奴的日记,>=,1,to_cave
goto ib_next
label to_cave
print 第三步：下琉璃洞窟到 15 楼找女神蒂亚特（3 楼过审判，9 楼、14 楼打守护兽）。
label cave
ifmap 21015,r15
ifmap 21016,r16
ifmap 21014,r14
ifmap 21013,r13
ifmap 21012,r12
ifmap 21011,r11
ifmap 21010,r10
ifmap 21009,r09
ifmap 21008,r08
ifmap 21007,r07
ifmap 21006,r06
ifmap 21005,r05
ifmap 21004,r04
ifmap 21003,r03
ifmap 21002,r02
ifmap 21001,r01
qwarp 21001,5,5
waitmap 21001,8,.err.
goto cave
label r01
walkpos 46,77
walkpos 10,63
chmap 8,61,90,.err.
heal 60
goto cave
label r02
walkpos 34,39
walkpos 31,18
chmap 40,25,90,.err.
heal 60
goto cave
label r03
; 3 楼：大地的审判 (34,10) 只放任务进行中（或带着大地之羽）的人到 (34,7)
ifpos 33..35,6..8,r03n
walkpos 57,35
walkpos 34,13
talk 大地的审判
dlgauto YES,6,.err.
waitpos 34,7,8,.err.
label r03n
chmap 34,6,90,.err.
heal 60
goto cave
label r04
chmap 61,64,90,.err.
heal 60
goto cave
label r05
walkpos 49,7
chmap 24,4,90,.err.
heal 60
goto cave
label r06
chmap 60,59,90,.err.
heal 60
goto cave
label r07
walkpos 16,43
chmap 5,36,90,.err.
heal 60
goto cave
label r08
walkpos 45,53
walkpos 34,12
chmap 34,29,90,.err.
heal 60
goto cave
label r09
; 9 楼：从西边的通道走到大地的守护兽 (43,48) 面前打倒它，送到 (45,48)，旁边就是去 10 楼的 (47,47)
ifpos 44..48,42..51,r09n
walkpos 28,40
walkpos 41,47
walkpos 42,48
call @boss_on
talk 右
dlgauto YES,6,.err.
waitpos 45,48,20,ruri9_lose
call @boss_off
label r09n
chmap 47,47,90,.err.
heal 60
goto cave
label r10
chmap 6,4,90,.err.
heal 60
goto cave
label r11
; 11 楼：只有 (5,32) 通真的 12 楼，其他门都通到假的 12 楼(21016)
chmap 5,32,90,.err.
heal 60
goto cave
label r12
chmap 28,3,90,.err.
heal 60
goto cave
label r13
chmap 17,3,90,.err.
heal 60
goto cave
label r16
; 误入假的 12 楼：落点 (13,21) 本身就是回 11 楼的门，先走开一步再踩回去
walkpos 13,22
chmap 13,21,90,.err.
heal 60
goto cave
label r14
; 14 楼：打倒大地的守护兽后送到 15 楼
walkpos 14,15
call @boss_on
talk 上
dlgauto YES,6,.err.
waitmap 21015,20,ruri14_lose
call @boss_off
goto cave
label r15
talk 女神蒂亚特
dlgauto YES,6,.err.
delay 800
ifquest 琉璃洞窟,已完成,done
print 女神没有收下日记和项链，请看对话内容（两样都要带着）。
end
label done
print 「琉璃洞窟」已完成，身上有「大地的羁绊」。
beep
end

label lowlv
print 等级不够：这个洞窟的守门人只放 65 级以上的人进去。
end
label no_adult
print 还没完成「成人礼」：四大洞窟的守门人和任务人都要先完成成人礼。
end
label in_party
print 原版规定洞窟只能一个人进去（守门人不放团队），请先离开队伍再跑。
end
label bagfull
print 背包至少要空出 2 格才能收任务道具，请整理后再跑。
end
; ---- 打输守护兽：补血、重建 5 人分身队，照所在楼层再打 ----
label ruri9_lose
ifpos 45,48,1,ruri_won
call @boss_retry
goto cave
label ruri14_lose
ifmap 21015,ruri_won
call @boss_retry
goto cave
label ruri_won
call @boss_off
goto cave
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82四大】深红洞窟·火的羽毛饰品（真红→拉多拉山不死鸟→伊拉）": `; 任务日志「深红洞窟」（jobdaily 第 23 条：NOWEV=40 进行中，ENDEV=40 已完成），奖励「火的羽毛饰品[火]」(2707)，是漆黑洞窟和转生要的四件信物之一。
; 原版流程（gamedata/npc/giiru/event/sink/sink01、sink02、sink07、sink.create）：
;   1. 达那村长老房间 (5106) 的真红派任务（事件 40，要做完成人礼）：去拿不死鸟的羽毛给伊拉。
;   2. 加鲁卡 (421,577) 进拉多拉的回廊，拉特拉的守门人 (200,39) 只放任务进行中的人过去，
;      一路走到拉多拉山山顶 (20309)，打倒堵在洞口的奇宝，不死鸟给「不死鸟的羽毛」（给完他会换地方）。
;   3. 进深红洞窟（巴那姆洞窟 B2 守人：Lv65、成人礼、单人），7 楼打火的守护兽送到 8 楼，
;      8 楼 (50,54) 下到 9 楼(30016)，再打一只火的守护兽，送到它北边，伊拉在 (26,30)。
;   4. 伊拉收下羽毛，给「火的羽毛饰品」，任务完成。（巴那姆壶、多洛加喝水是另外的奖励，与任务无关。）
; 续跑：先看任务日志；进行中就看身上有没有不死鸟的羽毛；在回廊、山顶或洞窟里就从所在楼层接着走。
; 注意：进行中时别找真红，她会问你还要不要接受精灵仪式（按是会放弃）。
; 打头目（守护兽、挡路的头目）前依序补满人物和宠物的血 → 骑上骑宠 → 叫出 4 个分身凑满 5 人队 → 刷怪配置；没打过就解散分身队、照同样顺序重来（连续 10 次没打过才放弃）；
;   打赢后不自己解散分身：开「赶路逃跑」，下一场遇敌逃跑时服务端自动解散分身队（脚本正常结束时也会收回）。
call @trip_on
ifquest 深红洞窟,已完成,done
check 人物等级,<,65,lowlv
ifquest 成人礼,已完成,adult_ok
goto no_adult
label adult_ok
check 队伍人数,>,1,@clone_clr
label party_ok
ifquest 深红洞窟,进行中,in_progress
ifitem 空位,<,2,bagfull
print 第一步：去达那村长老房间找真红接任务。
qwarp 5100,25,31
waitmap 5100,8,.err.
chmap 22,31,90,.err.
walkpos 24,19
talk 真红
dlgauto YES,6,.err.
delay 800
ifquest 深红洞窟,进行中,in_progress
print 真红没有派任务，请确认已完成成人礼。
end
label in_progress
ifitem 不死鸟的羽毛,>=,1,to_ira

; ---- 拉多拉山找不死鸟 ----
label ladora
ifmap 20309,l09
ifmap 20307,l07
ifmap 20306,l06
ifmap 20302,l02
ifmap 20301,l01
print 第二步：去拉多拉山山顶找不死鸟拿羽毛。
qwarp 200,421,575
waitmap 200,8,.err.
chmap 421,577,90,.err.
heal 60
goto ladora
label l01
; 回廊：拉特拉的守门人 (200,39) 放任务进行中的人到 (200,41)
ifpos 195..215,40..46,l01n
walkpos 146,102
walkpos 187,28
walkpos 200,36
talk 守门人
dlgauto YES,6,.err.
waitpos 200,41,8,.err.
label l01n
chmap 254,30,90,.err.
heal 60
goto ladora
label l02
walkpos 21,91
chmap 38,87,90,.err.
heal 60
goto ladora
label l06
walkpos 54,66
walkpos 43,41
chmap 34,59,90,.err.
heal 60
goto ladora
label l07
walkpos 21,91
walkpos 81,77
walkpos 25,22
walkpos 40,9
chmap 8,31,90,.err.
heal 60
goto ladora
label l09
ifpos 51..79,51..83,phx_search
ifpos 8..36,15..32,phx_search
ifpos 16..19,13..15,phx_search
ifpos 53..56,49..51,phx_search
; 山顶：不死鸟所在的小洞口被奇宝 (43,48) 堵着，原版要打倒它才过得去（打赢后它消失 5 分钟）
ifpos 43..50,43..47,l09b
walkpos 43,49
label kibo_fight
call @boss_on
talk 上
dlgauto YES,6,none
delay 1500
; 没打起来（奇宝刚被打倒、5 分钟内不在）就当打赢直接走过去，免得原地反复解散 / 叫分身
iflost kibo_lose,kibo_won
label kibo_won
call @boss_off
ifmap 20309,l09b
goto .err.
label l09b
walkpos 46,46
ifitem 空位,<,1,bagfull
; 46,45 的不死鸟在正北边一格（别用名字找：他搬到别的落点时看得到却走不到，会原地一直走）
talk 上
dlgauto YES,6,none
delay 800
ifitem 不死鸟的羽毛,>=,1,to_ira
goto phx_search
; ---- 不死鸟换了地方：原版 sink01 给完羽毛会 NpcWarp 到山顶四个落点之一（18,13／55,49／32,28／46,45），每个落点前都有一只奇宝挡着 ----
;      山顶分成几块，各从不同的楼上来：55,49 从 20308 上来（打 54,52 的奇宝）；32,28、18,13 从 20304 上来（18,13 要打 17,16 的奇宝）
label phx_search
print 不死鸟不在 46,45（给过羽毛后会换到山顶别处）：照原版的落点去 55,49、32,28、18,13 找……
ifpos 51..79,51..83,phx_e
ifpos 8..36,15..32,phx_w
ifpos 16..19,13..15,phx_w2
ifpos 53..56,49..51,phx_e2
walkpos 40,59
walkpos 41,70
chmap 43,70,90,.err.
heal 60
walkpos 7,19
walkpos 13,7
walkpos 25,6
walkpos 37,7
walkpos 49,11
walkpos 46,22
walkpos 34,21
walkpos 22,26
walkpos 19,36
walkpos 31,31
walkpos 43,32
walkpos 55,38
walkpos 55,50
walkpos 56,62
walkpos 62,70
walkpos 74,71
walkpos 86,81
walkpos 81,93
walkpos 69,91
walkpos 57,91
walkpos 45,94
walkpos 33,94
walkpos 21,92
walkpos 9,93
walkpos 11,81
walkpos 23,78
walkpos 35,76
chmap 44,75,90,.err.
heal 60
walkpos 42,53
walkpos 42,41
walkpos 35,32
walkpos 23,38
walkpos 17,29
chmap 15,17,90,.err.
heal 60
walkpos 32,79
walkpos 20,82
walkpos 11,73
walkpos 18,61
walkpos 26,49
walkpos 38,42
walkpos 50,33
walkpos 58,45
walkpos 57,57
walkpos 57,69
walkpos 69,74
walkpos 79,64
walkpos 73,58
chmap 66,47,90,.err.
heal 60
label phx_e
walkpos 55,54
walkpos 54,53
call phx_kibo
label phx_e2
walkpos 55,50
call phx_talk
ifitem 不死鸟的羽毛,>=,1,to_ira
print 55,49 也没有，去西边的 32,28、18,13 找……
walkpos 54,53
walkpos 55,54
chmap 62,63,90,.err.
heal 60
walkpos 73,53
walkpos 81,64
walkpos 69,76
walkpos 57,69
walkpos 56,57
walkpos 56,45
walkpos 50,36
walkpos 38,45
walkpos 26,52
walkpos 20,61
walkpos 12,73
walkpos 20,77
walkpos 32,77
chmap 44,75,90,.err.
heal 60
walkpos 18,29
walkpos 23,36
walkpos 35,29
walkpos 47,32
walkpos 59,42
walkpos 56,54
walkpos 56,66
walkpos 66,74
walkpos 76,67
walkpos 78,55
walkpos 78,43
walkpos 88,33
walkpos 92,23
walkpos 87,13
walkpos 75,14
chmap 65,5,90,.err.
heal 60
walkpos 26,93
walkpos 14,94
walkpos 6,86
walkpos 18,77
walkpos 30,77
walkpos 36,67
walkpos 42,55
walkpos 42,43
walkpos 53,36
walkpos 55,48
walkpos 56,60
walkpos 60,69
walkpos 72,73
walkpos 84,79
walkpos 83,91
walkpos 71,93
chmap 64,87,90,.err.
heal 60
walkpos 76,12
walkpos 88,12
walkpos 92,24
walkpos 87,36
walkpos 79,44
walkpos 79,56
walkpos 77,68
walkpos 65,76
walkpos 56,65
walkpos 55,53
walkpos 58,41
walkpos 46,38
walkpos 34,47
walkpos 22,53
walkpos 18,65
walkpos 10,63
walkpos 7,51
chmap 8,43,90,.err.
heal 60
walkpos 32,79
walkpos 20,82
walkpos 8,84
walkpos 12,92
walkpos 24,90
walkpos 36,87
walkpos 48,88
walkpos 60,89
walkpos 72,92
walkpos 84,90
walkpos 86,78
walkpos 79,66
walkpos 78,54
walkpos 78,42
walkpos 89,33
walkpos 92,22
walkpos 86,12
walkpos 74,14
chmap 65,5,90,.err.
heal 60
label phx_w
walkpos 32,29
call phx_talk
ifitem 不死鸟的羽毛,>=,1,to_ira
walkpos 20,27
walkpos 17,17
call phx_kibo
label phx_w2
walkpos 18,14
call phx_talk
ifitem 不死鸟的羽毛,>=,1,to_ira
print 山顶四个落点都没找到不死鸟，请在山顶找到他再重跑。
end
label phx_kibo
; 落点前的奇宝在北边一格：打倒它才过得去（打赢后消失 5 分钟；已经被打倒、不在就直接走过去）
call @boss_on
talk 上
dlgauto YES,6,none
delay 1500
; 打输：解散分身队、补满血、重叫分身再打；没打起来（奇宝已被打倒、不在）就当打赢走过去
iflost phx_kibo_lose,phx_kibo_won
label phx_kibo_won
call @boss_off
return
label phx_kibo_lose
call @boss_retry
ifmap 20309,phx_kibo
print 没打过奇宝，被送回去了：补给后重跑。
end
label phx_talk
; 只跟正北边一格的不死鸟说话：用名字找的话，看得到却走不过去（被奇宝挡着）的不死鸟会让脚本原地一直走
talk 上
dlgauto YES,6,none
delay 800
return

label to_ira
print 第三步：下深红洞窟找伊拉（7 楼、9 楼各打一场火的守护兽）。
label cave
ifmap 30016,h16
ifmap 30008,h08
ifmap 30007,h07
ifmap 30006,h06
ifmap 30005,h05
ifmap 30004,h04
ifmap 30003,h03
ifmap 30002,h02
ifmap 30001,h01
qwarp 30001,26,15
waitmap 30001,8,.err.
goto cave
label h01
walkpos 14,41
chmap 19,43,90,.err.
heal 60
goto cave
label h02
chmap 9,42,90,.err.
heal 60
goto cave
label h03
chmap 22,40,90,.err.
heal 60
goto cave
label h04
chmap 9,3,90,.err.
heal 60
goto cave
label h05
walkpos 23,43
walkpos 11,53
chmap 55,52,90,.err.
heal 60
goto cave
label h06
walkpos 3,13
walkpos 33,19
chmap 15,19,90,.err.
heal 60
goto cave
label h07
; 7 楼：打倒火的守护兽，直接送到 8 楼 (79,77)
walkpos 16,10
call @boss_on
talk 下
dlgauto YES,6,.err.
waitmap 30008,20,sink7_lose
call @boss_off
goto cave
label h08
walkpos 29,31
walkpos 70,47
chmap 50,54,90,.err.
heal 60
goto cave
label h16
; 9 楼(30016)：打倒火的守护兽，送到它北边 (26,63)，再去找伊拉
ifpos 16..35,20..64,h16n
walkpos 25,67
call @boss_on
talk 右上
dlgauto YES,6,.err.
waitpos 26,63,20,sink9_lose
call @boss_off
label h16n
walkpos 26,40
talk 伊拉
dlgauto YES,6,.err.
delay 800
ifquest 深红洞窟,已完成,done
print 伊拉没有收下羽毛，请看对话内容。
end
label done
print 「深红洞窟」已完成，身上有「火的羽毛饰品」。
beep
end

label lowlv
print 等级不够：这个洞窟的守门人只放 65 级以上的人进去。
end
label no_adult
print 还没完成「成人礼」：四大洞窟的守门人和任务人都要先完成成人礼。
end
label in_party
print 原版规定洞窟只能一个人进去（守门人不放团队），请先离开队伍再跑。
end
label bagfull
print 背包至少要空出 2 格才能收任务道具，请整理后再跑。
end
; ---- 打输头目：补血、重建 5 人分身队再打 ----
label kibo_lose
call @boss_retry
ifmap 20309,kibo_fight
print 没打过奇宝，被送回去了：补给后重跑。
end
label sink7_lose
ifmap 30008,sink_won
call @boss_retry
goto cave
label sink9_lose
ifpos 26,63,1,sink_won
call @boss_retry
goto cave
label sink_won
call @boss_off
goto cave
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,

  "【1.82四大】玄黄洞窟·风之竖琴（威尔→姆哈萨→梦德族长→威尔）": `; 任务日志「玄黄洞窟(一)」（jobdaily 第 24 条：NOWEV=41 或 42 进行中，ENDEV=42 已完成），奖励「风的锁 [风]」(2735)，是漆黑洞窟和转生要的四件信物之一。
; 原版流程（gamedata/npc/sainasu/event/genou_1、genou_3、event12）：
;   1. 下玄黄洞窟（萨伊那斯 278,325 守人：Lv70 以上、做完成人礼、单人）到 15 楼找威尔接任务（事件 41）。
;      8 楼要打倒一只「风的守护兽」才过得去（打赢后它消失 3 分钟），14 楼的「风的守护兽」打赢后直接送到 15 楼。
;   2. 萨伊那斯 (346,356) 的姆哈萨被三个盗贼围住，打倒中间的宝卡才走得到他身边；他告诉你胖特族的事（事件 42）。
;   3. 到 (443,127) 的盗贼面前说暗号「在卡坦有梦德」进盗贼的基地，B7 的悟、唐挡路，打倒一个后去找梦德（族长）拿「风的竖琴」。
;   4. 带着竖琴再下一次洞窟，交给 15 楼的威尔，得到「风的锁」，任务完成。
; 续跑：先看任务日志；进行中就看身上有没有竖琴；在洞窟或盗贼基地里就从所在楼层接着走。
; 注意：进行中而没有竖琴时千万别找威尔，他会问你要不要放弃。
; 打头目（守护兽、挡路的头目）前依序补满人物和宠物的血 → 骑上骑宠 → 叫出 4 个分身凑满 5 人队 → 刷怪配置；没打过就解散分身队、照同样顺序重来（连续 10 次没打过才放弃）；
;   打赢后不自己解散分身：开「赶路逃跑」，下一场遇敌逃跑时服务端自动解散分身队（脚本正常结束时也会收回）。
call @trip_on
ifquest 玄黄洞窟,已完成,done
check 人物等级,<,70,lowlv
ifquest 成人礼,已完成,adult_ok
goto no_adult
label adult_ok
check 队伍人数,>,1,@clone_clr
label party_ok
let tried=0
ifquest 玄黄洞窟,进行中,in_progress
ifitem 空位,<,2,bagfull
print 第一步：下玄黄洞窟到 15 楼找威尔接任务（8 楼、14 楼各打一场守护兽）。
call cave
talk 威尔
dlgauto YES,6,.err.
delay 800
ifquest 玄黄洞窟,进行中,in_progress
print 威尔没有派任务，请确认已完成成人礼。
end
label in_progress
ifitem 风的竖琴,>=,1,give_harp
ifmap 11101,in_base
ifmap 11102,in_base
ifmap 11103,in_base
ifmap 11104,in_base
ifmap 11105,in_base
ifmap 11106,in_base
ifmap 11107,in_base
label muhasa
print 第二步：去萨伊那斯救姆哈萨（先打倒挡路的盗贼宝卡）。
qwarp 100,341,356
waitmap 100,8,.err.
walkpos 343,356
label boka_fight
call @boss_on
talk 右
dlgauto YES,6,none
delay 1500
; 没打起来（宝卡刚被打倒、还没回来）就当打赢，直接去找姆哈萨
iflost boka_lose,boka_won
label boka_won
call @boss_off
ifmap 100,muhasa_talk
goto .err.
label muhasa_talk
ifitem 空位,<,1,bagfull
talk 姆哈萨
dlgauto YES,6,.err.
delay 600
print 第三步：到盗贼面前说暗号，进盗贼的基地。
qwarp 100,441,127
waitmap 100,8,.err.
; 暗语传送员不让组队的人进去（"请解散团队"）：打宝卡留下的分身队在村里遇不到敌人、不会自动解散，这里先收回
check 队伍人数,>,1,thief_clr
label thief_talk
talk 盗贼
delay 600
say 在卡坦有梦德
waitmap 11101,8,.err.
heal 60
label in_base
; 盗贼的基地：走到最底层、打倒挡路的悟（或唐），回来时站在族长面前（共用片段）
call @thief_base
ifitem 空位,<,1,bagfull
talk 族长
dlgauto YES,6,.err.
delay 800
ifitem 风的竖琴,>=,1,give_harp
if tried,>,0,no_harp
let tried=1
print 族长没给竖琴，可能还没找过姆哈萨，先去找他再回来。
goto muhasa
label no_harp
print 梦德族长还是没给「风的竖琴」，请看对话内容确认任务进度。
end
label give_harp
print 第四步：带着风的竖琴再下洞窟，交给 15 楼的威尔。
call cave
talk 威尔
dlgauto YES,6,.err.
delay 800
ifquest 玄黄洞窟,已完成,done
print 威尔没有收下竖琴，请看对话内容。
end
label done
print 「玄黄洞窟」已完成，身上有「风的锁」。
beep
end

; ---- 下洞窟：从所在楼层接着走，到 15 楼返回 ----
label cave
ifmap 11215,cave_ret
ifmap 11214,x14
ifmap 11213,x13
ifmap 11212,x12
ifmap 11211,x11
ifmap 11210,x10
ifmap 11209,x09
ifmap 11208,x08
ifmap 11207,x07
ifmap 11206,x06
ifmap 11205,x05
ifmap 11204,x04
ifmap 11203,x03
ifmap 11202,x02
ifmap 11201,x01
qwarp 11201,29,75
waitmap 11201,8,.err.
goto cave
label x01
chmap 54,33,90,.err.
heal 60
goto cave
label x02
walkpos 26,74
chmap 40,75,90,.err.
heal 60
goto cave
label x03
chmap 60,51,90,.err.
heal 60
goto cave
label x04
walkpos 32,8
walkpos 3,16
chmap 5,22,90,.err.
heal 60
goto cave
label x05
walkpos 20,66
chmap 30,55,90,.err.
heal 60
goto cave
label x06
ifpos 3..6,31..37,x06n
goto x06s
label x06n
walkpos 4,37
walkpos 4,40
label x06s
walkpos 51,36
chmap 57,43,90,.err.
heal 60
goto cave
label x07
walkpos 36,36
chmap 7,13,90,.err.
heal 60
goto cave
label x08
; 8 楼：西南角去 9 楼的路被风的守护兽挡住，要打倒它（打赢后消失 3 分钟）
ifpos 13..24,37..44,x08go
ifpos 25..27,41..44,x08go
walkpos 8,22
walkpos 26,39
label x08_fight
call @boss_on
talk 下
dlgauto YES,6,none
delay 1500
; 没打起来（守护兽刚被打倒、3 分钟内不在）就当打赢直接走过去，免得原地反复解散 / 叫分身
iflost x08_lose,x08_won
label x08_won
call @boss_off
ifmap 11208,x08go
goto .err.
label x08go
chmap 14,38,90,.err.
heal 60
goto cave
label x09
chmap 7,10,90,.err.
heal 60
goto cave
label x10
chmap 32,39,90,.err.
heal 60
goto cave
label x11
walkpos 4,13
chmap 4,14,90,.err.
heal 60
goto cave
label x12
walkpos 14,46
chmap 26,36,90,.err.
heal 60
goto cave
label x13
walkpos 39,36
chmap 45,26,90,.err.
heal 60
goto cave
label x14
; 14 楼：打倒风的守护兽后直接送到 15 楼
walkpos 8,38
walkpos 40,36
call @boss_on
talk 右
dlgauto YES,6,.err.
waitmap 11215,20,x14_lose
call @boss_off
goto cave
label cave_ret
return


label lowlv
print 等级不够：这个洞窟的守门人只放 70 级以上的人进去。
end
label no_adult
print 还没完成「成人礼」：四大洞窟的守门人和任务人都要先完成成人礼。
end
label in_party
print 原版规定洞窟只能一个人进去（守门人不放团队），请先离开队伍再跑。
end
label bagfull
print 背包至少要空出 2 格才能收任务道具，请整理后再跑。
end
; ---- 打输头目：补血、重建 5 人分身队再打 ----
label x08_lose
call @boss_retry
ifmap 11208,x08_fight
goto cave
label x14_lose
ifmap 11215,x_won
call @boss_retry
goto cave
label x_won
call @boss_off
goto cave
label boka_lose
call @boss_retry
ifmap 100,boka_fight
print 没打过宝卡，被送回去了：补给后重跑。
end
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
label thief_clr
say /clone clear
delay 1500
check 队伍人数,>,1,in_party
goto thief_talk
`,

  "【1.82支线】猜谜三兄弟 (卡鲁它那道场买入场券C→猜谜塔2~11楼答题猜拳→12楼领金布伊(1级就能交)→猜谜大师100题→领左迪洛斯)": `; 任务日志「猜谜三兄弟」（jobdaily 第 25 条：NOWEV/ENDEV=44 或 NOWEV=47 进行中，ENDEV=47 已完成）。
; 原版流程（gamedata/npc/quiz/quiz.create、equiz_01~04、uketuke2，npc/genout/quizman.create、quz_84*、jan_84*、wpm_851_29_20、wpm_850_28_13、quz_812_28_14，question.txt）：
;   1. 70 级以上走卡鲁它那道场(4020)：入场卷贩售人收 等级×40 石币给「入场卷 C」，受理A(851 的 29,20) 收券送到 2 楼(840)。
;   2. 2~11 楼(840~849)：答题的弟子要「猜谜的参加票」、猜拳的弟子(842、844、847)要「猜拳的参加券」，两种券都是在该楼原地遇敌打弟子掉的。
;      答对（849 要 10 题全对）或猜拳赢了就送到楼梯那一边；答错、猜输会掉回下面一层。
;   3. 12 楼(850)：魁司给「猜谜专家的会员证」(事件 44)，交给伊那多换稀有宠物「金布伊」(Lv1)。
;   4. 原版要把金布伊练到刚好 77 级；单机（用户 2026-11-27 决定）改成 1 级就能交：领到金布伊后马上再找伊那多拿会员证(事件 47)，男孩子(28,13) 送到猜谜大师认定场(812)。
;   5. 猜谜大师(28,14) 收会员证出 100 题，全对给「谜之箱子」；交给大师的弟子(32,24) 换「左迪洛斯」，任务完成。
; 脚本内建 question.txt 全部题目的答案：选择题按正确答案所在的位置选，写答案的直接输入。猜拳是随机的，输了会掉回下一层，再打券再猜。
; 金布伊不用练级（gamedata/npc/quiz/equiz_02 的条件改成 PET>0-12）：一趟爬塔就接着做 4、5 步，不用重买票重爬。
; 需要：70 级以上、等级×40 石币、背包 3 格、宠物栏 2 格、不能组队。打券时会打开 ASSA「自动清包」（任务道具不会丢），脚本结束时恢复成原本的设定（手动按停止的话不会恢复）。
; 一路会遇敌：开自动战斗；赶路时普通遇敌直接逃跑，打券的时候才关掉
call @trip_on
call @flags_save
dim n,0
dim qn,0
dim loops,0
dim tk,1
ifquest 猜谜三兄弟,已完成,done
check 人物等级,<,70,lowlv
label top
inc loops
if loops,>,80,.err.
ifmap 812,f812
ifmap 850,f850
ifmap 849,tower
ifmap 848,tower
ifmap 847,tower
ifmap 846,tower
ifmap 845,tower
ifmap 844,tower
ifmap 843,tower
ifmap 842,tower
ifmap 841,tower
ifmap 840,tower
ifmap 851,f851
; ---------- 在塔外：先确认要不要爬塔 ----------
ifquest 猜谜三兄弟,进行中,going
goto enter
label going
ifitem 谜之箱子,>=,1,enter
ifitem 猜谜专家的会员证,>=,1,enter
ifpet 金布伊,<,1,no_pet
print 带着金布伊回 12 楼找伊那多（1 级就能交）。
label enter
ifitem 空位,<,3,bagfull
ifpet 空位,<,1,petfull
ifmap 4020,f4020
qwarp 4000,81,107
waitmap 4000,5,.err.
delay 600
chmap 82,107,10,.err.
waitmap 4020,5,.err.
label f4020
ifitem 入场卷 C,>=,1,f4020_in
ifstone <,4000,nostone
; 两个卖票的人隔着柜台(18,11)(18,13)，站在柜台前面对着其中一个说话
walkpos 16,11
turn 右
delay 300
talk 入场卷贩售人
waitdlg *,0,3,f4020_b
goto f4020_buy
label f4020_b
walkpos 16,13
turn 右
delay 300
talk 入场卷贩售人
waitdlg *,0,4,.err.
label f4020_buy
dlgauto YES,6,.err.
delay 800
ifitem 入场卷 C,<,1,noticket
label f4020_in
chmap 12,9,10,.err.
waitmap 851,5,.err.
label f851
; 受理A 后面的小房间(27~32,12~16) 是从 2 楼楼梯走下来的地方：直接走楼梯回 2 楼（不用再收入场券）
ifpos 26..32,12..16,f851_up
ifitem 入场卷 C,<,1,f851_out
; 落地点 (28~30,29) 本身都是回道场的传送格：先往北走开
walkpos 29,26
walkpos 29,22
walkpos 29,21
talk 受理A
waitdlg *,0,5,.err.
dlgauto YES,5,.err.
waitmap 840,8,.err.
goto top
label f851_up
chmap 29,13,10,.err.
waitmap 840,8,.err.
goto top
label f851_out
; 1 楼没有入场券：回道场买
chmap 29,29,10,.err.
waitmap 4020,5,.err.
goto f4020

; ---------- 2~11 楼：在楼梯那一边就上楼，否则走到出题人前面，打券、答题或猜拳 ----------
; 从下面上来的落地点（双数层 (14~15,26)、单数层 (32~33,26)）本身就是回下一层的传送格：
; 客户端寻路不避开传送格，直接走远会踩回去，所以先往安全的方向走开一格再走
label tower
ifmap 840,t_even
ifmap 842,t_even
ifmap 844,t_even
ifmap 846,t_even
ifmap 848,t_even
; 单数层(841、843…849)：出题人(18,19)，站 (18,20)；过关后在 (18,15)，楼梯 (18,13)
ifpos 15..21,12..17,t_odd_up
ifpos 31..34,25..27,t_odd_off
goto t_odd_go
label t_odd_off
walkpos 30,28
label t_odd_go
walkpos 18,20
ifmap 847,t_jan_odd
let tk=1
call get_ticket
walkpos 18,20
goto t_quiz
label t_odd_up
chmap 18,13,10,.err.
goto top
label t_jan_odd
let tk=2
call get_ticket
walkpos 18,20
goto t_jan
; 双数层(840、842…848)：出题人(29,19)，站 (29,20)；过关后在 (29,15)，楼梯 (29,13)
label t_even
ifpos 26..32,12..17,t_even_up
ifpos 13..16,25..27,t_even_off
goto t_even_go
label t_even_off
walkpos 15,25
walkpos 16,24
label t_even_go
walkpos 29,20
ifmap 842,t_jan_even
ifmap 844,t_jan_even
let tk=1
call get_ticket
walkpos 29,20
goto t_quiz
label t_even_up
chmap 29,13,10,.err.
goto top
label t_jan_even
let tk=2
call get_ticket
walkpos 29,20
goto t_jan

; 答题：开始窗口按“是”，接着每一题按题库作答（2 楼答对会给“道具交换卷”，背包要有空位，不然不放行）
label t_quiz
ifitem 空位,>=,1,t_quiz_go
; 背包被多打的参加券塞满了：先丢掉猜拳的参加券（猜拳层要用时再打）
doffitem 猜拳的参加券
delay 800
ifitem 空位,<,1,bagfull
label t_quiz_go
talk 上
waitdlg *,0,5,.err.
button YES
delay 600
let qn=0
call quiz
delay 1500
goto top

; 猜拳：出石头（对方随机）；平手会再来一次；结果窗口按“确定”。赢了送到楼梯那边，输了掉回下一层
label t_jan
talk 上
waitdlg *,0,5,.err.
button YES
delay 600
label t_jan2
waitdlg *,0,5,t_jan_end
ifdlg 剪刀石头布,t_jan_go
ifdlg 平手再来,t_jan_go
ifdlg VS,t_jan_res
button OK
goto t_jan_end
label t_jan_go
button 3
delay 800
goto t_jan2
label t_jan_res
button OK
label t_jan_end
delay 1500
goto top

; 打参加券：tk=1 猜谜的参加票，tk=2 猜拳的参加券
label get_ticket
if tk,=,2,gt_jan
ifitem 猜谜的参加票,>=,1,gt_ret
goto gt_farm
label gt_jan
ifitem 猜拳的参加券,>=,1,gt_ret
label gt_farm
print 在这一层原地遇敌打弟子，拿参加券……
let n=0
set 自动清包,1
set 赶路逃跑,0
eo
label gt_loop
if tk,=,2,gt_l2
ifitem 猜谜的参加票,>=,1,gt_got
goto gt_tick
label gt_l2
ifitem 猜拳的参加券,>=,1,gt_got
label gt_tick
ifitem 空位,<,1,gt_full
eo
delay 300
inc n
if n,>,4000,.err.
goto gt_loop
label gt_got
stopeo
set 赶路逃跑,1
delay 1500
label gt_ret
return
label gt_full
stopeo
set 赶路逃跑,1
print 背包满了，参加券掉不进来：请整理背包（或打开 ASSA 自动清包）后重跑。
end


; ---------- 12 楼(850) ----------
label f850
ifpos 27..30,26..28,f850_off
goto f850_go0
label f850_off
walkpos 28,25
label f850_go0
; 塔里用剩的参加券到这里就没用了，丢掉腾出位子（会员证、谜之箱子要用）
doffitem 猜谜的参加票
doffitem 猜拳的参加券
delay 500
ifitem 谜之箱子,>=,1,f850_boy
ifitem 猜谜专家的会员证,>=,1,f850_card
ifquest 猜谜三兄弟,进行中,f850_ina
; 还没接：魁司给会员证
ifitem 空位,<,1,bagfull
walkpos 28,19
walkpos 29,17
talk 魁司
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 800
ifitem 猜谜专家的会员证,<,1,.err.
label f850_card
; 有会员证：先试男孩子（事件 47 阶段会放行），不放行就交给伊那多换金布伊
walkpos 28,19
walkpos 28,15
walkpos 28,14
talk 男孩子
waitdlg *,0,5,f850_ina0
ifdlg 资格好像已经齐全,f850_go
dlgauto YES,3,none
delay 500
label f850_ina0
ifpet 空位,<,1,petfull
walkpos 28,15
walkpos 28,17
talk 伊那多
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 800
ifitem 猜谜专家的会员证,>=,1,.err.
ifpet 金布伊,<,1,.err.
; 金布伊 1 级就能交：领到后马上再问伊那多要会员证，接着去认定场
delay 600
talk 伊那多
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 800
ifitem 猜谜专家的会员证,>=,1,f850_card
goto need77
label f850_go
dlgauto YES,4,.err.
waitmap 812,8,.err.
goto f812
label f850_boy
walkpos 28,19
walkpos 28,15
walkpos 28,14
talk 男孩子
waitdlg *,0,5,.err.
dlgauto YES,4,.err.
waitmap 812,8,.err.
goto f812
; 进行中、身上没有会员证：带着金布伊问伊那多，她会再给会员证
label f850_ina
ifpet 金布伊,<,1,no_pet
walkpos 28,19
walkpos 28,17
talk 伊那多
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 800
ifitem 猜谜专家的会员证,>=,1,f850_card
goto need77

; ---------- 猜谜大师认定场(812) ----------
label f812
ifitem 谜之箱子,>=,1,f812_box
ifitem 猜谜专家的会员证,<,1,f812_out
print 挑战猜谜大师的 100 题……
walkpos 28,16
walkpos 28,15
talk 猜谜大师
waitdlg *,0,5,.err.
button YES
delay 600
let qn=0
call quiz
delay 1500
ifitem 谜之箱子,>=,1,f812_box
ifmap 812,f812_out
print 100 题没有全对（会员证被收走了），重跑会再向伊那多要一张重新挑战。
goto top
label f812_box
ifpet 空位,<,1,petfull
walkpos 30,22
walkpos 31,24
talk 大师的弟子
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 800
ifquest 猜谜三兄弟,已完成,done
print 大师的弟子没有收下谜之箱子，请看对话内容。
end
label f812_out
print 在认定场但身上没有会员证或箱子：从卡鲁它那道场重新进塔。
qwarp 4000,81,107
waitmap 4000,5,.err.
goto top

; ---------- 答题（猜谜窗口一题一题来，答完窗口不再出现就结束） ----------
; ---------- 答题（猜谜窗口一题一题来，答完窗口不再出现就结束） ----------
; 题库照 gamedata/question.txt 生成（server/internal/data/quiz.go 的读法）：每题用一段只出现在这题题目里的字认题；
; 选择题看正确答案排在第几个（“１． 答案”），正确答案是别的选项开头时先排除那个选项；写答案的题直接输入答案，
; 后面加“。”免得纯数字被当成按钮编号（服务端只看输入里有没有包含答案）。
label quiz
inc qn
if qn,>,110,qz_ret
waitdlg quiz,0,8,qz_ret
ifdlg 石器时代的世,qz1
ifdlg 这个世界钱的,qz2
ifdlg 聊天室中的大,qz3
ifdlg 愿藏的宠物的,qz4
ifdlg 近藏的宠物的,qz5
ifdlg 在萨姆吉尔里,qz6
ifdlg 马伦所饲养的,qz7
ifdlg 石器时代新手,qz9
ifdlg 在画面上可以,qz10
ifdlg 通过海底通道,qz11
ifdlg 成人的仪式结,qz12
ifdlg 乌力斯坦的颜,qz13
ifdlg 加工用的道具,qz14
ifdlg 在沙姆岛（地,qz15
ifdlg 全身发红、看,qz16
ifdlg 虽然攻击力上,qz17
ifdlg 毛象公车的大,qz18
ifdlg 一遇到跑过来,qz19
ifdlg 怎样才能坐长,qz20
ifdlg 等级由1变到,qz21
ifdlg 要帮宠物回复,qz23
ifdlg 在玛丽娜丝的,qz24
ifdlg 只能帮自己回,qz25
ifdlg 在达那村的道,qz26
ifdlg 能帮团队全员,qz27
ifdlg 玩家人物中头,qz28
ifdlg 在萨伊那斯的,qz29
ifdlg 卡鲁它那的附,qz30
ifdlg 乌力斯坦最初,qz31
ifdlg 加加的储存点,qz32
ifdlg 长毛象公车在,qz33
ifdlg 柯尔克村宠物,qz34
ifdlg 柯尔克的石屋,qz35
ifdlg 石龟属性是？,qz36
ifdlg 到卡坦村看医,qz37
ifdlg 恐龙接龙‘？,qz38
ifdlg 经营长毛象公,qz39
ifdlg 吃回复气力的,qz40
ifdlg 在玛丽娜丝卖,qz41
ifdlg 塔姆塔姆村里,qz42
ifdlg 玛丽娜丝村庄,qz43
ifdlg 能跟乌力斯凯,qz44
ifdlg 在萨姆吉尔村,qz45
ifdlg 可以恢复我们,qz46
ifdlg 宠物的技巧之,qz48
ifdlg 这个世上用钱,qz49
ifdlg 哥亚山的乌力,qz50
ifdlg 道具“仙尼亚,qz51
ifdlg 在公式比武中,qz52
ifdlg 加鲁卡巡回全,qz53
ifdlg 组成团队最大,qz54
ifdlg 长毛象公车出,qz55
ifdlg 查罕三兄弟中,qz56
ifdlg 在卡鲁它那牧,qz57
ifdlg 小斧头跟小棍,qz58
ifdlg 乌西摩尼叶的,qz59
ifdlg 玩家角色或是,qz60
ifdlg 战斗中用弓箭,qz61
ifdlg 玛丽娜丝的村,qz62
ifdlg 这个游戏的英,qz63
ifdlg 宠物接龙‘？,qz64
ifdlg 日美子和弥生,qz65
ifdlg ‘○○○○的,qz66
ifdlg 玩家互相比试,qz67
ifdlg 萨姆吉尔村长,qz68
ifdlg 卡坦的储存点,qz69
ifdlg ‘坏心眼的愿,qz70
ifdlg 肚子是橘色的,qz71
ifdlg 凯比特的身体,qz72
ifdlg 在加鲁卡岛最,qz73
ifdlg 卡鲁它那的素,qz74
ifdlg ‘逃走呼拔拔,qz75
ifdlg 在卡鲁它那村,qz76
ifdlg 加鲁卡岛最南,qz77
ifdlg 卡鲁它那的长,qz78
ifdlg 摩浦叶是在哪,qz79
ifdlg 气力回复40,qz80
ifdlg 萨姆吉尔的学,qz81
ifdlg 恐龙博士的助,qz82
ifdlg 在柯尔克村的,qz83
ifdlg 玩家在石器里,qz84
ifdlg 玩家身上最多,qz85
ifdlg 长毛象客运加,qz86
ifdlg 鲁它那的村子,qz87
ifdlg 鲁它那牧场屋,qz88
ifdlg 在加加的村子,qz89
ifdlg 盗贼的洞窟地,qz90
ifdlg 阿布的独栋房,qz91
ifdlg 阿布的洞窟前,qz92
ifdlg 那一个不是霍,qz93
ifdlg 请回答卡坦的,qz94
ifdlg 柯尔克的青年,qz95
ifdlg 向我们推销茶,qz96
ifdlg 柯奥的防具店,qz97
ifdlg 多多的便利武,qz98
ifdlg 料理‘肉粽’,qz99
ifdlg 清澈的鳞是鳞,qz100
ifdlg 以下属性没有,qz101
ifdlg 以下有地属性,qz102
ifdlg 卡比特、凯比,qz103
ifdlg 请选出下列名,qz104
ifdlg 要做‘危险的,qz105
ifdlg 晒干的海星跟,qz106
ifdlg 要做成渔村风,qz107
ifdlg 用多多的美味,qz108
ifdlg 请回答用新鲜,qz109
ifdlg 来的料理是。,qz110
ifdlg 请回答料理‘,qz111
ifdlg ‘苹果酱汁牛,qz112
ifdlg 料理‘烤焦的,qz113
ifdlg 些没有‘气2,qz114
ifdlg 些没有‘气5,qz115
ifdlg 回答料理‘豪,qz116
ifdlg 料理‘螃蟹味,qz117
ifdlg 下面哪一个没,qz118
ifdlg 说明文为‘跟,qz119
ifdlg 大的海星和水,qz120
ifdlg 以下没有‘酒,qz121
ifdlg 下列哪一个是,qz122
ifdlg 料理‘海星的,qz123
ifdlg 红玉的手环的,qz124
ifdlg ‘充满原始风,qz125
ifdlg 说明文为‘里,qz126
ifdlg 做三明治的时,qz127
ifdlg 下列那一种料,qz128
ifdlg 料理‘跳跃青,qz129
ifdlg 下列哪种料理,qz130
ifdlg 回答卡鲁它那,qz131
ifdlg 卡鲁它那的情,qz132
ifdlg 以下有火属性,qz133
ifdlg 加加的蔬菜店,qz134
ifdlg 格尔顿跟格尔,qz135
ifdlg 的便利商店里,qz136
ifdlg 在加加的便利,qz137
ifdlg 能使玩家在被,qz138
ifdlg 请正确回答能,qz139
ifdlg 请写出可以一,qz140
ifdlg 下面3个精灵,qz141
ifdlg 加加的道具屋,qz142
ifdlg 美容师给玩家,qz143
ifdlg 对着奇喀喀村,qz144
ifdlg 塔姆塔姆的医,qz145
ifdlg 用最棒的食材,qz146
ifdlg 下面哪种料理,qz147
ifdlg 下列哪个无法,qz148
ifdlg 捉迷藏少年里,qz149
ifdlg 到卡鲁它那上,qz150
goto qz_guess
label qz1
ifdlg １． 尼斯,qz_p1
ifdlg ２． 尼斯,qz_p2
ifdlg ３． 尼斯,qz_p3
goto qz_guess
label qz2
ifdlg １． 石头,qz_p1
ifdlg ２． 石头,qz_p2
ifdlg ３． 石头,qz_p3
goto qz_guess
label qz3
ifdlg １． 长毛象大厅,qz_p1
ifdlg ２． 长毛象大厅,qz_p2
ifdlg ３． 长毛象大厅,qz_p3
goto qz_guess
label qz4
ifdlg １． 呼拔吉,qz_p1
ifdlg ２． 呼拔吉,qz_p2
ifdlg ３． 呼拔吉,qz_p3
goto qz_guess
label qz5
ifdlg １． 小卡,qz_p1
ifdlg ２． 小卡,qz_p2
goto qz_guess
label qz6
ifdlg １． 萨姆吉尔,qz_p1
ifdlg ２． 萨姆吉尔,qz_p2
goto qz_guess
label qz7
ifdlg １． 加特力奴,qz_p1
ifdlg ２． 加特力奴,qz_p2
ifdlg ３． 加特力奴,qz_p3
goto qz_guess
label qz9
ifdlg １． 250台币,qz_p1
ifdlg ２． 250台币,qz_p2
ifdlg ３． 250台币,qz_p3
goto qz_guess
label qz10
button 卡鲁它那。
goto qz_next
label qz11
ifdlg １． 通行证,qz_p1
ifdlg ２． 通行证,qz_p2
ifdlg ３． 通行证,qz_p3
goto qz_guess
label qz12
ifdlg １． 仪之兜,qz_p1
ifdlg ２． 仪之兜,qz_p2
ifdlg ３． 仪之兜,qz_p3
goto qz_guess
label qz13
ifdlg １． 黑色跟白色,qz_p1
ifdlg ２． 黑色跟白色,qz_p2
ifdlg ３． 黑色跟白色,qz_p3
goto qz_guess
label qz14
ifdlg １． 石1,qz_p1
ifdlg ２． 石1,qz_p2
ifdlg ３． 石1,qz_p3
goto qz_guess
label qz15
button 布拉奇多斯。
goto qz_next
label qz16
button 贝洛宝利。
goto qz_next
label qz17
ifdlg １． 斧头,qz_p1
ifdlg ２． 斧头,qz_p2
ifdlg ３． 斧头,qz_p3
goto qz_guess
label qz18
ifdlg １． 玛恩摩,qz_p1
ifdlg ２． 玛恩摩,qz_p2
ifdlg ３． 玛恩摩,qz_p3
goto qz_guess
label qz19
ifdlg １． 不会怎样,qz_p1
ifdlg ２． 不会怎样,qz_p2
ifdlg ３． 不会怎样,qz_p3
goto qz_guess
label qz20
ifdlg １． 加入团队,qz_p1
ifdlg ２． 加入团队,qz_p2
ifdlg ３． 加入团队,qz_p3
goto qz_guess
label qz21
ifdlg １． ２,qz_p1
ifdlg ２． ２,qz_p2
ifdlg ３． ２,qz_p3
goto qz_guess
label qz23
ifdlg １． 不用钱,qz_p1
ifdlg ２． 不用钱,qz_p2
ifdlg ３． 不用钱,qz_p3
goto qz_guess
label qz24
ifdlg １． 注射器,qz_p1
ifdlg ２． 注射器,qz_p2
goto qz_guess
label qz25
ifdlg １． 治愈的精灵,qz_p1
ifdlg ２． 治愈的精灵,qz_p2
ifdlg ３． 治愈的精灵,qz_p3
goto qz_guess
label qz26
ifdlg １． 黑骨首饰,qz_p1
ifdlg ２． 黑骨首饰,qz_p2
ifdlg ３． 黑骨首饰,qz_p3
goto qz_guess
label qz27
ifdlg １． 恩惠的精灵,qz_p1
ifdlg ２． 恩惠的精灵,qz_p2
ifdlg ３． 恩惠的精灵,qz_p3
goto qz_guess
label qz28
ifdlg １． 4,qz_p1
ifdlg ２． 4,qz_p2
ifdlg ３． 4,qz_p3
goto qz_guess
label qz29
button 坏心眼的愿藏。
goto qz_next
label qz30
ifdlg １． 多利诺布斯,qz_p1
ifdlg ２． 多利诺布斯,qz_p2
ifdlg ３． 多利诺布斯,qz_p3
goto qz_guess
label qz31
ifdlg １． 攻击,qz_p1
ifdlg ２． 攻击,qz_p2
ifdlg ３． 攻击,qz_p3
goto qz_guess
label qz32
ifdlg １． 乌宝宝的肉,qz_p1
ifdlg ２． 乌宝宝的肉,qz_p2
ifdlg ３． 乌宝宝的肉,qz_p3
goto qz_guess
label qz33
ifdlg １． 3分,qz_p1
ifdlg ２． 3分,qz_p2
ifdlg ３． 3分,qz_p3
goto qz_guess
label qz34
button 小特洛昆。
goto qz_next
label qz35
ifdlg １． 13,qz_p1
ifdlg ２． 13,qz_p2
ifdlg ３． 13,qz_p3
goto qz_guess
label qz36
ifdlg １． 地９　风１,qz_p1
ifdlg ２． 地９　风１,qz_p2
ifdlg ３． 地９　风１,qz_p3
goto qz_guess
label qz37
ifdlg １． 中暑,qz_p1
ifdlg ２． 中暑,qz_p2
ifdlg ３． 中暑,qz_p3
goto qz_guess
label qz38
button 卡比特。
goto qz_next
label qz39
ifdlg １． 长毛象客运,qz_p1
ifdlg ２． 长毛象客运,qz_p2
ifdlg ３． 长毛象客运,qz_p3
goto qz_guess
label qz40
ifdlg １． 点头,qz_p1
ifdlg ２． 点头,qz_p2
ifdlg ３． 点头,qz_p3
goto qz_guess
label qz41
button 150。
goto qz_next
label qz42
ifdlg １． 老伯,qz_p1
ifdlg ２． 老伯,qz_p2
ifdlg ３． 老伯,qz_p3
goto qz_guess
label qz43
ifdlg １． 乌力次郎,qz_p1
ifdlg ２． 乌力次郎,qz_p2
ifdlg ３． 乌力次郎,qz_p3
goto qz_guess
label qz44
ifdlg １． 不可思议的贝壳,qz_p1
ifdlg ２． 不可思议的贝壳,qz_p2
ifdlg ３． 不可思议的贝壳,qz_p3
goto qz_guess
label qz45
ifdlg １． 乌力乌力,qz_p1
ifdlg ２． 乌力乌力,qz_p2
ifdlg ３． 乌力乌力,qz_p3
goto qz_guess
label qz46
ifdlg １． 美容师,qz_p1
ifdlg ２． 美容师,qz_p2
ifdlg ３． 美容师,qz_p3
goto qz_guess
label qz48
ifdlg １． 忠犬,qz_p1
ifdlg ２． 忠犬,qz_p2
ifdlg ３． 忠犬,qz_p3
goto qz_guess
label qz49
ifdlg １． 吉鲁岛,qz_p1
ifdlg ２． 吉鲁岛,qz_p2
ifdlg ３． 吉鲁岛,qz_p3
goto qz_guess
label qz50
ifdlg １． 乌力美,qz_p1
ifdlg ２． 乌力美,qz_p2
goto qz_guess
label qz51
ifdlg １． 在萨姆吉尔花圃上摘的花,qz_p1
ifdlg ２． 在萨姆吉尔花圃上摘的花,qz_p2
ifdlg ３． 在萨姆吉尔花圃上摘的花,qz_p3
goto qz_guess
label qz52
ifdlg １． 贝鲁卡级,qz_p1
ifdlg ２． 贝鲁卡级,qz_p2
ifdlg ３． 贝鲁卡级,qz_p3
goto qz_guess
label qz53
ifdlg １． 乌鲁力,qz_p1
ifdlg ２． 乌鲁力,qz_p2
goto qz_guess
label qz54
ifdlg １． 5人,qz_p1
ifdlg ２． 5人,qz_p2
goto qz_guess
label qz55
ifdlg １． 叭叭叭～～～,qz_p1
ifdlg ２． 叭叭叭～～～,qz_p2
ifdlg ３． 叭叭叭～～～,qz_p3
goto qz_guess
label qz56
ifdlg １． 查罕鲁德,qz_p1
ifdlg ２． 查罕鲁德,qz_p2
ifdlg ３． 查罕鲁德,qz_p3
goto qz_guess
label qz57
ifdlg １． 皮跟骨,qz_p1
ifdlg ２． 皮跟骨,qz_p2
ifdlg ３． 皮跟骨,qz_p3
goto qz_guess
label qz58
ifdlg １． 小斧头,qz_p1
ifdlg ２． 小斧头,qz_p2
goto qz_guess
label qz59
ifdlg １． 热带性,qz_p1
ifdlg ２． 热带性,qz_p2
ifdlg ３． 热带性,qz_p3
goto qz_guess
label qz60
ifdlg １． 3个,qz_p1
ifdlg ２． 3个,qz_p2
ifdlg ３． 3个,qz_p3
goto qz_guess
label qz61
ifdlg １． 回合结束之前还会存在,qz_p1
ifdlg ２． 回合结束之前还会存在,qz_p2
ifdlg ３． 回合结束之前还会存在,qz_p3
goto qz_guess
label qz62
button 加亚鸭。
goto qz_next
label qz63
ifdlg １． STONEAGE,qz_p1
ifdlg ２． STONEAGE,qz_p2
ifdlg ３． STONEAGE,qz_p3
goto qz_guess
label qz64
button 恩摩摩。
goto qz_next
label qz65
ifdlg １． 弥生,qz_p1
ifdlg ２． 弥生,qz_p2
goto qz_guess
label qz66
ifdlg １． 山贼志愿,qz_p1
ifdlg ２． 山贼志愿,qz_p2
goto qz_guess
label qz67
ifdlg １． 决斗,qz_p1
ifdlg ２． 决斗,qz_p2
goto qz_guess
label qz68
button 鲍尔。
goto qz_next
label qz69
ifdlg １． 特洛昆,qz_p1
ifdlg ２． 特洛昆,qz_p2
goto qz_guess
label qz70
ifdlg １． 右手,qz_p1
ifdlg ２． 右手,qz_p2
goto qz_guess
label qz71
ifdlg １． 加克拉,qz_p1
ifdlg ２． 加克拉,qz_p2
ifdlg ３． 加克拉,qz_p3
goto qz_guess
label qz72
ifdlg １． 黄色,qz_p1
ifdlg ２． 黄色,qz_p2
goto qz_guess
label qz73
ifdlg １． 塔姆塔姆,qz_p1
ifdlg ２． 塔姆塔姆,qz_p2
ifdlg ３． 塔姆塔姆,qz_p3
goto qz_guess
label qz74
ifdlg １． 26STONE,qz_p1
ifdlg ２． 26STONE,qz_p2
goto qz_guess
label qz75
button 吉萨拉奇。
goto qz_next
label qz76
ifdlg １． 7岁,qz_p1
ifdlg ２． 7岁,qz_p2
goto qz_guess
label qz77
ifdlg １． 奇喀喀,qz_p1
ifdlg ２． 奇喀喀,qz_p2
ifdlg ３． 奇喀喀,qz_p3
goto qz_guess
label qz78
button 阿民。
goto qz_next
label qz79
ifdlg １． 平原,qz_p1
ifdlg ２． 平原,qz_p2
ifdlg ３． 平原,qz_p3
goto qz_guess
label qz80
ifdlg １． 黄色,qz_p1
ifdlg ２． 黄色,qz_p2
ifdlg ３． 黄色,qz_p3
goto qz_guess
label qz81
ifdlg １． 骨头,qz_p1
ifdlg ２． 骨头,qz_p2
goto qz_guess
label qz82
button 吉鲁。
goto qz_next
label qz83
ifdlg １． 红色大首饰,qz_p1
ifdlg ２． 红色大首饰,qz_p2
ifdlg ３． 红色大首饰,qz_p3
goto qz_guess
label qz84
ifdlg １． 睡觉,qz_p1
ifdlg ２． 睡觉,qz_p2
ifdlg ３． 睡觉,qz_p3
goto qz_guess
label qz85
ifdlg １． 10000000,qz85_s1
ifdlg １． 1000000,qz_p1
label qz85_s1
ifdlg ２． 10000000,qz85_s2
ifdlg ２． 1000000,qz_p2
label qz85_s2
ifdlg ３． 10000000,qz85_s3
ifdlg ３． 1000000,qz_p3
label qz85_s3
goto qz_guess
label qz86
button 卡鲁那。
goto qz_next
label qz87
button 钓竿专家。
goto qz_next
label qz88
ifdlg １． 10,qz_p1
ifdlg ２． 10,qz_p2
ifdlg ３． 10,qz_p3
goto qz_guess
label qz89
button 提欧Lv1铠2。
goto qz_next
label qz90
button 铁壁的小守。
goto qz_next
label qz91
ifdlg １． 10枚,qz_p1
ifdlg ２． 10枚,qz_p2
ifdlg ３． 10枚,qz_p3
goto qz_guess
label qz92
button 火鸡。
goto qz_next
label qz93
ifdlg １． 萝卜,qz_p1
ifdlg ２． 萝卜,qz_p2
ifdlg ３． 萝卜,qz_p3
goto qz_guess
label qz94
button 东78:南97。
goto qz_next
label qz95
button 回力标。
goto qz_next
label qz96
button 柯尔克。
goto qz_next
label qz97
button 10850。
goto qz_next
label qz98
button 34170。
goto qz_next
label qz99
ifdlg １． 包肉的粽子,qz_p1
ifdlg ２． 包肉的粽子,qz_p2
goto qz_guess
label qz100
ifdlg １． 鳞的成分4,qz_p1
ifdlg ２． 鳞的成分4,qz_p2
ifdlg ３． 鳞的成分4,qz_p3
goto qz_guess
label qz101
ifdlg １． 绿龟,qz_p1
ifdlg ２． 绿龟,qz_p2
ifdlg ３． 绿龟,qz_p3
goto qz_guess
label qz102
ifdlg １． 克雷尔,qz_p1
ifdlg ２． 克雷尔,qz_p2
ifdlg ３． 克雷尔,qz_p3
goto qz_guess
label qz103
button 26。
goto qz_next
label qz104
ifdlg １． 绿玉首饰,qz_p1
ifdlg ２． 绿玉首饰,qz_p2
ifdlg ３． 绿玉首饰,qz_p3
goto qz_guess
label qz105
ifdlg １． 卷贝,qz_p1
ifdlg ２． 卷贝,qz_p2
goto qz_guess
label qz106
button 海星火焰。
goto qz_next
label qz107
ifdlg １． 卡鲁它那产的盐,qz_p1
ifdlg ２． 卡鲁它那产的盐,qz_p2
ifdlg ３． 卡鲁它那产的盐,qz_p3
goto qz_guess
label qz108
button 美食汤。
goto qz_next
label qz109
button 拿很新鲜的花枝来烤。
goto qz_next
label qz110
button 新鲜的烤花枝。
goto qz_next
label qz111
button 炖很久的牛肉炖煮。
goto qz_next
label qz112
ifdlg １． 都是苹果的牛排,qz_p1
ifdlg ２． 都是苹果的牛排,qz_p2
ifdlg ３． 都是苹果的牛排,qz_p3
goto qz_guess
label qz113
ifdlg １． 石化3回合前后,qz_p1
ifdlg ２． 石化3回合前后,qz_p2
ifdlg ３． 石化3回合前后,qz_p3
goto qz_guess
label qz114
ifdlg １． 生包心菜,qz_p1
ifdlg ２． 生包心菜,qz_p2
ifdlg ３． 生包心菜,qz_p3
goto qz_guess
label qz115
ifdlg １． 绿色沙拉,qz_p1
ifdlg ２． 绿色沙拉,qz_p2
ifdlg ３． 绿色沙拉,qz_p3
goto qz_guess
label qz116
button 究极生鱼片。
goto qz_next
label qz117
ifdlg １． 气70回复(1体),qz_p1
ifdlg ２． 气70回复(1体),qz_p2
goto qz_guess
label qz118
ifdlg １． 橘子糖,qz_p1
ifdlg ２． 橘子糖,qz_p2
ifdlg ３． 橘子糖,qz_p3
goto qz_guess
label qz119
button 铁人关东煮。
goto qz_next
label qz120
button 海星梨。
goto qz_next
label qz121
ifdlg １． 甜的水果酒,qz_p1
ifdlg ２． 甜的水果酒,qz_p2
ifdlg ３． 甜的水果酒,qz_p3
goto qz_guess
label qz122
ifdlg １． 橡树实,qz_p1
ifdlg ２． 橡树实,qz_p2
ifdlg ３． 橡树实,qz_p3
goto qz_guess
label qz123
ifdlg １． 5回合左右酒醉,qz_p1
ifdlg ２． 5回合左右酒醉,qz_p2
ifdlg ３． 5回合左右酒醉,qz_p3
goto qz_guess
label qz124
ifdlg １． 攻+2防+2敏-2魅+1,qz_p1
ifdlg ２． 攻+2防+2敏-2魅+1,qz_p2
ifdlg ３． 攻+2防+2敏-2魅+1,qz_p3
goto qz_guess
label qz125
button 原始粽子。
goto qz_next
label qz126
ifdlg １． 青蛙手卷,qz_p1
ifdlg ２． 青蛙手卷,qz_p2
ifdlg ３． 青蛙手卷,qz_p3
goto qz_guess
label qz127
ifdlg １． 橡树果,qz_p1
ifdlg ２． 橡树果,qz_p2
ifdlg ３． 橡树果,qz_p3
goto qz_guess
label qz128
ifdlg １． 新鲜好吃的牛肉,qz_p1
ifdlg ２． 新鲜好吃的牛肉,qz_p2
ifdlg ３． 新鲜好吃的牛肉,qz_p3
goto qz_guess
label qz129
ifdlg １． 青蛙+油,qz_p1
ifdlg ２． 青蛙+油,qz_p2
ifdlg ３． 青蛙+油,qz_p3
goto qz_guess
label qz130
ifdlg １． 石烤地瓜,qz_p1
ifdlg ２． 石烤地瓜,qz_p2
ifdlg ３． 石烤地瓜,qz_p3
goto qz_guess
label qz131
button 东17:南20。
goto qz_next
label qz132
ifdlg １． 17,qz_p1
ifdlg ２． 17,qz_p2
ifdlg ３． 17,qz_p3
goto qz_guess
label qz133
ifdlg １． 布伊比,qz_p1
ifdlg ２． 布伊比,qz_p2
ifdlg ３． 布伊比,qz_p3
goto qz_guess
label qz134
ifdlg １． 萨姆吉尔产的柿子,qz_p1
ifdlg ２． 萨姆吉尔产的柿子,qz_p2
ifdlg ３． 萨姆吉尔产的柿子,qz_p3
goto qz_guess
label qz135
button 上。
goto qz_next
label qz136
ifdlg １． 料理的说明,qz_p1
ifdlg ２． 料理的说明,qz_p2
ifdlg ３． 料理的说明,qz_p3
goto qz_guess
label qz137
button 32。
goto qz_next
label qz138
button 镜的精灵。
goto qz_next
label qz139
button 调和的精灵。
goto qz_next
label qz140
button 恩惠的精灵。
goto qz_next
label qz141
ifdlg １． 守护的精灵,qz_p1
ifdlg ２． 守护的精灵,qz_p2
ifdlg ３． 守护的精灵,qz_p3
goto qz_guess
label qz142
ifdlg １． 阿昆尼斯Lv3鸣子,qz_p1
ifdlg ２． 阿昆尼斯Lv3鸣子,qz_p2
goto qz_guess
label qz143
button 魅力。
goto qz_next
label qz144
ifdlg １． 弟弟,qz_p1
ifdlg ２． 弟弟,qz_p2
goto qz_guess
label qz145
ifdlg １． 萨姆吉尔,qz_p1
ifdlg ２． 萨姆吉尔,qz_p2
ifdlg ３． 萨姆吉尔,qz_p3
goto qz_guess
label qz146
button 特选纳豆。
goto qz_next
label qz147
ifdlg １． 青蛙手卷,qz_p1
ifdlg ２． 青蛙手卷,qz_p2
ifdlg ３． 青蛙手卷,qz_p3
goto qz_guess
label qz148
ifdlg １． 热肉汤,qz_p1
ifdlg ２． 热肉汤,qz_p2
ifdlg ３． 热肉汤,qz_p3
goto qz_guess
label qz149
ifdlg １． 右,qz_p1
ifdlg ２． 右,qz_p2
goto qz_guess
label qz150
button 5。
goto qz_next
label qz_p1
button 1
goto qz_next
label qz_p2
button 2
goto qz_next
label qz_p3
button 3
goto qz_next
label qz_guess
print [脚本] 这一题不在题库里，先选第 1 个。
button 1
label qz_next
delay 700
goto quiz
label qz_ret
return

label need77
print 伊那多没给会员证：确认身上带着她给的金布伊（放生了就做不下去），背包要有空位，再跑本脚本。
end
label no_pet
print 身上没有金布伊：要带着伊那多给的金布伊才拿得到会员证；如果放生了，就做不下去了。
end
label done
print 「猜谜三兄弟」已完成，得到左迪洛斯。
beep
end
label lowlv
print 卡鲁它那道场只收 70 级以上的人（70 级以下走玛丽娜丝道场，本脚本没写）。
end
label nostone
print 入场卷 C 要 等级×40 石币，钱不够。
end
label noticket
print 没买到入场卷 C，请看对话内容。
end
label bagfull
print 背包至少要空出 3 格（参加券、会员证、箱子），请整理后再跑。
end
label petfull
print 宠物栏要留 1 格空位（金布伊、左迪洛斯），整理后再跑。
end
; 脚本结束（跑完、打输放弃、出错结束都算；手动按停止不算）：把脚本改过的 ASSA 开关恢复成开跑时的设定
label .end.
call @flags_restore
end
label .err.
print [异常] 走路、对话或战斗没有按预期完成，原地重跑会按所在楼层和任务进度接着做。
end
`,

  "【1.82支线】四宝玉之谜 (村子的学者给结晶石→四大岛原地遇敌打四颗宝珠→交回学者)": `; 任务日志「四宝玉之谜」（jobdaily 第 26 条：NOWEV=45 进行中，ENDEV=45 已完成），奖励「月光的手镯」。
; 原版流程（gamedata/npc/extra/event/hougyoku、hougyoku.create，battle/group1.txt 711~714、encount.txt 56/116/316/383）：
;   1. 村子的学者（起初在奇努伊村 6000 的 58,44）托你找四颗宝玉，给「结晶石」（要 60 级以上）。
;   2. 带着结晶石才会遇到宝珠怪（身上已有那颗就不再出现）：
;      地的宝珠：萨伊那斯(100) 621~645,341~412 的「宝珠地」；水的宝珠：加鲁卡(200) 91~250,564~671 的「宝珠水」；
;      火的宝珠：吉鲁(300) 85~233,37~195 的「宝珠火」；风的宝玉：奇努伊岛(400) 0~149,0~148 的「宝珠风」（出现率最低）。
;   3. 四颗加结晶石交给学者，得「月光的手镯」。学者交完后会换地方（4000 的 53,101、2000 的 44,39、5105 的 14,3、6000 的 58,44），脚本四处都会找。
; 续跑：先看任务日志；进行中就看身上缺哪颗，缺几颗打几颗；结晶石丢了就向学者放弃再重接（宝珠不会被收走）。
; 打宝珠的时候会打开 ASSA「自动清包」和「丢非血肉」（任务道具不会丢），免得背包被战利品塞满；打完、脚本结束时恢复成原本的设定（手动按停止的话不会恢复）。
; 一路会遇敌：开自动战斗；赶路时普通遇敌直接逃跑，打宝珠的地方才关掉
call @trip_on
dim n,0
dim tries,0
; 记下原本的「自动清包」「丢非血肉」设定，离开打宝珠的地方和脚本结束（.end.）时恢复
; （打宝珠时掉的肉不丢的话，背包很快就塞满、宝珠掉不进来；自动清包只在「丢非血肉」打开时丢肉）
call @flags_save
ifquest 四宝玉之谜,已完成,done
check 人物等级,<,60,lowlv
ifquest 四宝玉之谜,进行中,going
; ---------- 还没接：找学者 ----------
ifitem 空位,<,5,bagfull
call find_scholar
dlgauto YES,6,.err.
delay 800
ifquest 四宝玉之谜,进行中,going
print 学者没有派任务，请看对话内容。
end

label going
ifitem 结晶石,<,1,lost_crystal
ifitem 地的宝珠,<,1,farm_earth
ifitem 水的宝珠,<,1,farm_water
ifitem 火的宝珠,<,1,farm_fire
ifitem 风的宝玉,<,1,farm_wind
; ---------- 四颗齐了：交给学者 ----------
print 四颗宝玉都到手了，回去交给村子的学者……
stopeo
set 赶路逃跑,1
call @flags_restore
ifitem 空位,<,1,bagfull1
call find_scholar
dlgauto YES,6,.err.
delay 800
ifquest 四宝玉之谜,已完成,done
print 学者没有收下宝玉，请看对话内容。
end

; ---------- 结晶石丢了：放弃再重接 ----------
label lost_crystal
inc tries
if tries,>,2,.err.
print 结晶石不见了：向学者放弃这次委托再重新接一次（已经拿到的宝珠不会被收走）。
call find_scholar
ifdlg 无法找寻,give_up
dlgauto YES,4,none
goto going
label give_up
button YES
delay 800
dlgauto YES,3,none
delay 500
call find_scholar
dlgauto YES,6,.err.
delay 800
goto going

; ---------- 打宝珠：站在遇敌区原地遇敌，打到为止 ----------
label farm_earth
print 去萨伊那斯岛东边原地遇敌打「宝珠地」，打到地的宝珠为止……
qwarp 100,634,378
waitmap 100,5,.err.
delay 600
call farm_on
label fe_loop
ifitem 地的宝珠,>=,1,farm_done
call farm_tick
ifmap 100,fe_loop
goto going
label farm_water
print 去加鲁卡岛西南原地遇敌打「宝珠水」，打到水的宝珠为止……
qwarp 200,178,616
waitmap 200,5,.err.
delay 600
call farm_on
label fw_loop
ifitem 水的宝珠,>=,1,farm_done
call farm_tick
ifmap 200,fw_loop
goto going
label farm_fire
print 去吉鲁岛北边原地遇敌打「宝珠火」，打到火的宝珠为止……
qwarp 300,192,141
waitmap 300,5,.err.
delay 600
call farm_on
label ff_loop
ifitem 火的宝珠,>=,1,farm_done
call farm_tick
ifmap 300,ff_loop
goto going
label farm_wind
print 去奇努伊岛原地遇敌打「宝珠风」，打到风的宝玉为止（这只很少出现，要多打一阵）……
qwarp 400,75,75
waitmap 400,5,.err.
delay 600
call farm_on
label fwi_loop
ifitem 风的宝玉,>=,1,farm_done
call farm_tick
ifmap 400,fwi_loop
goto going
label farm_done
stopeo
set 赶路逃跑,1
call @flags_restore
let n=0
goto going

label farm_on
; 原地打道具的「准头目」：开刷前补满人物和宠物的血、骑上骑宠，不叫分身（那几层多半不能组队）
call @boss_solo
set 自动清包,1
set 丢非血肉,1
set 赶路逃跑,0
eo
return
label farm_tick
ifitem 结晶石,<,1,farm_lost
ifitem 空位,<,1,farm_full
; 被服务端停掉（耐久力低于两成会自动停）：先就地补血（补血精灵，没有就吃肉）再重新打开原地遇敌。
; 不补的话血一直停在两成以下，原地遇敌开了又被停，脚本会空转到超时（ASSA 的战后补血关着、肉被丢掉时就会这样）
check 原地遇敌,=,1,farm_eo
heal 90
delay 800
label farm_eo
set 赶路逃跑,0
eo
delay 3000
inc n
if n,>,2400,farm_long
return
label farm_lost
stopeo
set 赶路逃跑,1
call @flags_restore
goto lost_crystal
label farm_full
stopeo
set 赶路逃跑,1
print 背包满了，宝珠掉不进来：请整理背包（或打开 ASSA 自动清包）后重跑。
end
label farm_long
stopeo
set 赶路逃跑,1
print 打了两个小时还没掉，先停下来；原地重跑会接着打。
end

; ---------- 找学者：四个地方挨个看，找到时对话窗口开着 ----------
label find_scholar
qwarp 6000,58,45
waitmap 6000,5,.err.
delay 800
talk 村子的学者
waitdlg *,0,4,fs2
return
label fs2
qwarp 2000,44,40
waitmap 2000,5,.err.
delay 800
talk 村子的学者
waitdlg *,0,4,fs3
return
label fs3
qwarp 4000,53,102
waitmap 4000,5,.err.
delay 800
talk 村子的学者
waitdlg *,0,4,fs4
return
label fs4
qwarp 5100,42,32
waitmap 5100,5,.err.
delay 600
chmap 43,31,10,.err.
waitmap 5105,5,.err.
walkpos 11,17
walkpos 14,8
walkpos 14,4
talk 村子的学者
waitdlg *,0,4,fs_none
return
label fs_none
print 四个地方都没找到村子的学者，请确认他在哪里再重跑。
end

label done
print 「四宝玉之谜」已完成，身上有「月光的手镯」。
beep
end
label lowlv
print 村子的学者只托付 60 级以上的人，练到 60 级再来。
end
label bagfull
print 背包至少要空出 5 格（结晶石和四颗宝玉），请整理后再跑。
end
label bagfull1
print 背包要留 1 格放月光的手镯，请整理后再跑。
end
; 脚本结束（跑完、打输放弃、出错结束都算；手动按停止不算）：把脚本改过的 ASSA 开关恢复成开跑时的设定
label .end.
call @flags_restore
end
label .err.
print [异常] 走路、换图或对话超时，原地重跑会照任务进度接着做。
end
`,

  "【1.82四大】碧青的洞窟·水的戒指（水的使者→石头和湖水→女神艾妮基）": `; 任务日志「碧青的洞窟」（jobdaily 第 27 条：NOWEV=46 进行中，ENDEV=46 已完成），奖励「水的戒指[水]」(2770)，是漆黑洞窟和转生要的四件信物之一。
; 原版流程（gamedata/npc/jaruga/event/hekisei、hekisei01~04、hekisei.create）：
;   1. 奇喀喀村 (63,72) 的水的使者派任务（事件 46）：要 Lv65、做完成人礼，而且琉璃、深红、玄黄至少做完一个。
;   2. 「深蓝色石头」是石之岛地下 3 楼 (30305) 的怪「深蓝色石头」掉的（60% 掉率），脚本在那里原地遇敌打到为止。
;   3. 「群青的水」找吉鲁的海底通道 (31302) 的菲伊要。
;   4. 进碧青洞窟（加鲁卡 73,696 看门人：Lv65、成人礼、单人），8 楼、14 楼打水的守护兽，14 楼打赢后送到 15 楼；
;      15 楼女神艾妮基直接收下深蓝色石头和群青的水，给「水的戒指」，任务完成。
; 单机：用户 2026-11-27 决定取消水苍洞窟来回——原版要从 15 楼北边进水苍的洞窟往上走到 8 楼，请贤者把石头和水
;   合成「碧青水晶」，再原路回 15 楼交给女神；现在女神直接收石头和水（gamedata hekisei01），贤者只会叫你去找女神。
; 续跑：先看任务日志；进行中就看身上有什么：石头或水缺哪样补哪样，齐了就下洞找女神；在洞窟里就从所在楼层接着走。
;   旧存档身上已经有「碧青水晶」的直接拿去交给女神。
; 注意：进行中时别找奇喀喀的水的使者，他会问你要不要放弃。
; 打头目（8 楼、14 楼守护兽）前依序：补满人和宠物的血 → 骑上骑宠 → 叫出 4 个分身凑满 5 人队 → 刷怪配置（preset grind、focus on）；
;   没打过就解散分身队、照同样顺序重来（连续 10 次没打过才放弃）；打赢后不自己解散分身：开「赶路逃跑」，下一场遇敌逃跑时服务端自动解散分身队（脚本正常结束时也会收回）。
call @trip_on
ifquest 碧青的洞窟,已完成,done
check 人物等级,<,65,lowlv
ifquest 成人礼,已完成,adult_ok
goto no_adult
label adult_ok
check 队伍人数,>,1,@clone_clr
label party_ok
ifquest 碧青的洞窟,进行中,in_progress
ifitem 空位,<,2,bagfull
ifquest 琉璃洞窟,已完成,can_accept
ifquest 深红洞窟,已完成,can_accept
ifquest 玄黄洞窟,已完成,can_accept
print 水的使者只派给受过大地、火或风加护的人：请先做完琉璃、深红、玄黄其中一个洞窟。
end
label can_accept
print 第一步：去奇喀喀村找水的使者接任务。
qwarp 3400,61,72
waitmap 3400,8,.err.
talk 水的使者
dlgauto YES,6,.err.
delay 800
ifquest 碧青的洞窟,进行中,in_progress
print 水的使者没有派任务，请看对话内容。
end
label in_progress
ifitem 碧青水晶,>=,1,deliver
ifitem 深蓝色石头,<,1,get_stone
ifitem 群青的水,<,1,get_water
goto deliver

label get_stone
dim stone_n,0
ifmap 30305,stone_farm
print 第二步：去石之岛地下 3 楼打「深蓝色石头」拿石头。
qwarp 30301,27,22
waitmap 30301,8,.err.
chmap 40,3,90,.err.
chmap 16,3,90,.err.
chmap 47,19,90,.err.
chmap 37,11,90,.err.
heal 60
label stone_farm
walkpos 48,54
label stone_loop
ifitem 深蓝色石头,>=,1,stone_ok
ifmap 30305,stone_eo
stopeo
set 赶路逃跑,1
goto .err.
label stone_eo
check 战败次数,>=,2,stone_dead
ifitem 空位,<,1,stone_full
set 赶路逃跑,0
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着，eo 就什么都不做、永远等下去（2026-11-29 连做实机卡了十多分钟）。
; 所以每隔十轮（没在战斗的三十秒左右）先关一次再开，保证真的开着；正常连着打的时候很少走到这里
inc stone_n
if stone_n,<,10,stone_go
let stone_n=0
stopeo
label stone_go
eo
delay 3000
goto stone_loop
label stone_full
stopeo
set 赶路逃跑,1
print 背包满了：深蓝色石头掉了也装不进去，再打下去是白打。整理背包（存进随身寄放、丢掉不要的）后重跑，会接着做。
beep
end
label stone_dead
stopeo
set 赶路逃跑,1
print 人物已经倒下两次了，深蓝色石头这里打不过：带上战宠、叫上分身或练强一点再来。重跑会接着做。
beep
end
label stone_ok
stopeo
set 赶路逃跑,1
delay 1500
goto in_progress

label get_water
print 第三步：去吉鲁的海底通道找菲伊要群青的水。
qwarp 31302,27,33
waitmap 31302,8,.err.
ifitem 空位,<,1,bagfull
talk 菲伊
dlgauto YES,6,.err.
delay 800
ifitem 群青的水,>=,1,in_progress
print 菲伊没有给水，请看对话内容。
end

; ---- 带着石头和水（旧存档：碧青水晶）到 15 楼交给女神 ----
label deliver
ifmap 21215,k_goddess
print 第四步：下碧青洞窟到 15 楼（8 楼、14 楼打水的守护兽），把石头和水交给女神艾妮基。
call cave
goto deliver
label k_goddess
walkpos 25,36
talk 女神艾妮基
dlgauto YES,6,.err.
delay 800
ifquest 碧青的洞窟,已完成,done
print 女神没有收下石头和水（背包要留 1 格空位），请看对话内容。
end
label done
print 「碧青的洞窟」已完成，身上有「水的戒指」。
beep
end

; ---- 下碧青洞窟：从所在楼层接着走，到 15 楼返回 ----
label cave
ifmap 21215,cave_ret
ifmap 21214,q14
ifmap 21213,q13
ifmap 21212,q12
ifmap 21211,q11
ifmap 21210,q10
ifmap 21209,q09
ifmap 21208,q08
ifmap 21207,q07
ifmap 21206,q06
ifmap 21205,q05
ifmap 21204,q04
ifmap 21203,q03
ifmap 21202,q02
ifmap 21201,q01
qwarp 21201,61,47
waitmap 21201,8,.err.
goto cave
label q01
walkpos 21,66
chmap 49,88,90,.err.
heal 60
goto cave
label q02
walkpos 56,100
walkpos 36,40
chmap 42,56,90,.err.
heal 60
goto cave
label q03
walkpos 90,81
chmap 44,105,90,.err.
heal 60
goto cave
label q04
chmap 24,7,90,.err.
heal 60
goto cave
label q05
walkpos 40,12
chmap 37,9,90,.err.
heal 60
goto cave
label q06
walkpos 16,38
chmap 16,22,90,.err.
heal 60
goto cave
label q07
chmap 29,27,90,.err.
heal 60
goto cave
label q08
; 8 楼：打倒水的守护兽，送到 (26,16) 再往 9 楼
ifpos 18..29,4..20,q08n
walkpos 31,17
call @boss_on
talk 左上
dlgauto YES,6,.err.
waitpos 26,16,20,q08_lose
call @boss_off
label q08n
walkpos 19,8
chmap 48,6,90,.err.
heal 60
goto cave
label q09
chmap 18,18,90,.err.
heal 60
goto cave
label q10
chmap 27,7,90,.err.
heal 60
goto cave
label q11
walkpos 37,27
chmap 14,19,90,.err.
heal 60
goto cave
label q12
chmap 8,5,90,.err.
heal 60
goto cave
label q13
chmap 51,45,90,.err.
heal 60
goto cave
label q14
; 14 楼：从南边绕到水的守护兽 (30,40) 下面打倒它，送到 15 楼；它北边 (30,33..39) 的门会把人送走，别靠近
walkpos 30,42
walkpos 30,41
call @boss_on
talk 上
dlgauto YES,6,.err.
waitmap 21215,20,q14_lose
call @boss_off
goto cave
label cave_ret
return

label lowlv
print 等级不够：这个洞窟的守门人只放 65 级以上的人进去。
end
label no_adult
print 还没完成「成人礼」：四大洞窟的守门人和任务人都要先完成成人礼。
end
label in_party
print 原版规定洞窟只能一个人进去（守门人不放团队），请先离开队伍再跑。
end
label bagfull
print 背包至少要空出 2 格才能收任务道具，请整理后再跑。
end
; ---- 打输守护兽：补血、重建 5 人分身队，照所在楼层再打 ----
label q08_lose
ifpos 26,16,1,q_won
call @boss_retry
goto cave
label q14_lose
ifmap 21215,q_won
call @boss_retry
goto cave
label q_won
call @boss_off
goto cave
label .err.
print [异常] 走路、对话或战斗超时（被打倒会回记录点），原地重跑会照任务进度接着做。
end
`,
};
