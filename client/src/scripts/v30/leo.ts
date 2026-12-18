// 3.0 任务「捉迷藏的里奥」的行动脚本（单机补的官方 3.0 任务，jobdaily_h5 第 76 条；没有任务旗标，靠身上的娃娃判断进度）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "捉迷藏的里奥",
  scripts: {
    "【3.0任务】捉迷藏的里奥 (15 个躲藏点依序找，找满 10 次领奖)": `; 【3.0任务】捉迷藏的里奥（jobdaily_h5 第 76 条「捉迷藏的里奥」，单机补的官方 3.0 任务；NPC 资料 npc/add80/eden1/leo/leo_talk，考据见 reports/考据_里奥_2026-11-27.md）
; 原版流程：北岛 15 个躲藏点（全服共用，每被找到一次他就躲去下一个点，走完 15 点回第 1 点）；每次找到他（点他对话）娃娃加一格：没娃娃时给「里奥的愿藏娃娃」1/10，之后 2/10…9/10，
;   第 10 次对话收走娃娃，给一件随机素材（灵木的叶、强的绳、魔术笔(油性)、上等的黏土、出水草、追灯草、硬的壳、最坚实的绳其一）加一只随机 1 级宠物（石龟、卡拉宝斯、鲁尼帖斯、姆伊、卡克尔其一）。可以重复做。
;   15 点顺序：1 卡坦村外左方 (215,92)；2 小猪岛入口前的树旁 (581,333)；3 萨姆吉尔村内 (126,64)；4 梦德洞窟附近 (454,121)；5 过了萨村庄园后的右方 (656,629)；6 再往北的树林空地 (658,597)；
;   7 霍尔特村的左方 (536,118)；8 玛丽娜丝渔村右方的出口 (117,640)；9 小猪岛入口前的树旁 (562,358)；10 柯尔克村里 (35,62)；11 玄黄的小岛 (350,345)；12 阿布洞前 (154,384)；13 愿藏桥下 (416,475)；14 岬之家后面 (651,687)；15 阿布洞口前 (167,399)。
; 前置：无。没有任务旗标，进度只有身上的娃娃（九种娃娃同名「里奥的愿藏娃娃」，名字分不出 1/10～9/10），所以脚本不数第几次，
;   而是一路找下去：找到他就对话，对话后看娃娃还在不在——还在就继续找下一点；娃娃没了（第 10 次收走）就是领奖了，脚本结束；重跑再来一轮。
; 他现在躲哪一点脚本不知道（全服共用、每次不同）：从第 1 点开始依序跑去看（每一点都从 ESC 快捷传送点出发走过去，一个点最多 1~2 分钟），看到他就对话，之后他会躲去下一点，
;   所以接下来直接去下一点；一圈 15 点都没看到就停下提示。
; 需要：背包空 1 格（娃娃 / 素材），宠物栏空 1 格（第 10 次领 1 级宠物；宠物栏满了他不收娃娃也不换位置，所以每次对话前都先检查）。路上遇敌直接逃跑，每个点出发前补血。
call @trip_on
dim idx,1
dim miss,0
dim had,0
label .log.
stopeo
ifitem 空位,<,1,bagfull
ifpet 空位,<,1,petfull
label spot_go
if idx,=,1,sp1
if idx,=,2,sp2
if idx,=,3,sp3
if idx,=,4,sp4
if idx,=,5,sp5
if idx,=,6,sp6
if idx,=,7,sp7
if idx,=,8,sp8
if idx,=,9,sp9
if idx,=,10,sp10
if idx,=,11,sp11
if idx,=,12,sp12
if idx,=,13,sp13
if idx,=,14,sp14
if idx,=,15,sp15
goto .err.

; ---- 第 1 点：卡坦村外左方（100 的 (215,92)）----
label sp1
heal 60
qwarp 1400,76,106
waitmap 1400,10,.err.
delay 500
walkpos 72,114
walkpos 72,115
chmap 71,116,25,.err.
waitmap 100,10,.err.
walkpos 243,169
walkpos 235,153
walkpos 236,137
walkpos 236,121
walkpos 228,105
walkpos 216,93
delay 600
goto at_spot
; ---- 第 2 点：小猪岛入口前的树旁（100 的 (581,333)）----
label sp2
heal 60
qwarp 1300,29,25
waitmap 1300,10,.err.
delay 500
walkpos 40,41
walkpos 27,57
walkpos 25,59
walkpos 24,60
chmap 23,60,25,.err.
waitmap 100,10,.err.
walkpos 612,205
walkpos 628,221
walkpos 644,237
walkpos 635,253
walkpos 619,269
walkpos 613,285
walkpos 612,301
walkpos 596,317
walkpos 583,333
walkpos 582,334
delay 600
goto at_spot
; ---- 第 3 点：萨姆吉尔村内酒保上方（1000 的 (126,64)）----
label sp3
heal 60
qwarp 1000,94,101
waitmap 1000,10,.err.
delay 500
walkpos 99,89
walkpos 101,73
walkpos 117,70
walkpos 126,65
delay 600
goto at_spot
; ---- 第 4 点：梦德洞窟附近、梦德守门者上方（100 的 (454,121)）----
label sp4
heal 60
qwarp 1300,29,25
waitmap 1300,10,.err.
delay 500
walkpos 40,41
walkpos 27,57
walkpos 25,59
walkpos 24,60
chmap 23,60,25,.err.
waitmap 100,10,.err.
walkpos 605,205
walkpos 589,221
walkpos 573,237
walkpos 557,236
walkpos 541,220
walkpos 525,204
walkpos 509,188
walkpos 493,172
walkpos 477,156
walkpos 461,140
walkpos 455,124
walkpos 455,122
delay 600
goto at_spot
; ---- 第 5 点：过了萨村庄园后的右方（100 的 (656,629)）----
label sp5
heal 60
qwarp 100,606,563
waitmap 100,10,.err.
delay 500
walkpos 597,574
walkpos 612,586
walkpos 628,602
walkpos 644,618
walkpos 657,630
delay 600
goto at_spot
; ---- 第 6 点：再往北一点的树林空地（100 的 (658,597)）----
label sp6
heal 60
qwarp 100,606,563
waitmap 100,10,.err.
delay 500
walkpos 597,574
walkpos 612,585
walkpos 628,585
walkpos 644,583
walkpos 659,598
delay 600
goto at_spot
; ---- 第 7 点：霍尔特村的左方（100 的 (536,118)）----
label sp7
heal 60
qwarp 1300,29,25
waitmap 1300,10,.err.
delay 500
walkpos 40,41
walkpos 27,57
walkpos 25,59
walkpos 24,60
chmap 23,60,25,.err.
waitmap 100,10,.err.
walkpos 605,197
walkpos 589,181
walkpos 573,165
walkpos 557,149
walkpos 541,133
walkpos 537,119
delay 600
goto at_spot
; ---- 第 8 点：玛丽娜丝渔村右方的出口（100 的 (117,640)）----
label sp8
heal 60
qwarp 100,73,587
waitmap 100,10,.err.
delay 500
walkpos 89,603
walkpos 105,619
walkpos 121,635
walkpos 118,641
delay 600
goto at_spot
; ---- 第 9 点：小猪岛入口前的树旁（南）（100 的 (562,358)）----
label sp9
heal 60
qwarp 1300,29,25
waitmap 1300,10,.err.
delay 500
walkpos 40,41
walkpos 27,57
walkpos 25,59
walkpos 24,60
chmap 23,60,25,.err.
waitmap 100,10,.err.
walkpos 612,205
walkpos 628,221
walkpos 644,237
walkpos 635,253
walkpos 619,269
walkpos 613,285
walkpos 613,301
walkpos 599,317
walkpos 586,333
walkpos 573,349
walkpos 563,359
delay 600
goto at_spot
; ---- 第 10 点：柯尔克村里（1200 的 (35,62)）----
label sp10
heal 60
qwarp 1200,63,48
waitmap 1200,10,.err.
delay 500
walkpos 61,48
walkpos 60,49
walkpos 44,61
walkpos 36,63
delay 600
goto at_spot
; ---- 第 11 点：玄黄的那个小岛（100 的 (350,345)）----
label sp11
heal 60
qwarp 100,278,326
waitmap 100,10,.err.
delay 500
walkpos 284,342
walkpos 300,333
walkpos 316,320
walkpos 332,334
walkpos 348,343
walkpos 350,343
delay 600
goto at_spot
; ---- 第 12 点：阿布洞前（100 的 (154,384)）----
label sp12
heal 60
qwarp 10001,21,21
waitmap 10001,10,.err.
delay 500
walkpos 37,5
chmap 40,3,25,.err.
waitmap 100,10,.err.
walkpos 190,366
walkpos 174,380
walkpos 158,388
walkpos 155,385
delay 600
goto at_spot
; ---- 第 13 点：愿藏桥往下走不远处（100 的 (416,475)）----
label sp13
heal 60
qwarp 100,470,340
waitmap 100,10,.err.
delay 500
walkpos 486,356
walkpos 502,372
walkpos 494,388
walkpos 478,404
walkpos 462,420
walkpos 446,436
walkpos 436,452
walkpos 422,468
walkpos 417,476
delay 600
goto at_spot
; ---- 第 14 点：岬之家的后面（100 的 (651,687)）----
label sp14
heal 60
qwarp 100,606,563
waitmap 100,10,.err.
delay 500
walkpos 597,574
walkpos 612,590
walkpos 628,606
walkpos 643,622
walkpos 641,638
walkpos 653,654
walkpos 658,670
walkpos 653,686
walkpos 652,688
delay 600
goto at_spot
; ---- 第 15 点：阿布洞口前不远处（100 的 (167,399)）----
label sp15
heal 60
qwarp 10001,21,21
waitmap 10001,10,.err.
delay 500
walkpos 37,5
chmap 40,3,25,.err.
waitmap 100,10,.err.
walkpos 191,366
walkpos 186,382
walkpos 170,398
walkpos 168,400
delay 600
goto at_spot

; ---------- 到了某一点：看到里奥就对话，没看到就去下一点 ----------
label at_spot
ifnpc 里奥,found
inc miss
if miss,>,15,not_found
inc idx
if idx,>,15,idx_wrap
goto spot_go
label idx_wrap
let idx=1
goto spot_go
label found
let miss=0
let had=0
ifitem 里奥的愿藏娃娃,<,1,hd0
let had=1
label hd0
ifitem 空位,<,1,bagfull
ifpet 空位,<,1,petfull
talk 里奥
waitdlg *,0,6,.err.
dlgauto OK,6,.err.
delay 1200
ifnpc 里奥,stuck
ifitem 里奥的愿藏娃娃,>=,1,moved
if had,=,1,prize
print 对话后没有拿到娃娃也没有领奖：看聊天栏提示后重跑。
end
label moved
inc idx
if idx,>,15,idx_wrap2
goto spot_go
label idx_wrap2
let idx=1
goto spot_go
label prize
print 找满 10 次了：里奥收走了娃娃，给了一件随机素材和一只随机 1 级宠物（看背包和宠物栏）；想再来一轮就重新运行。
end
label stuck
print 里奥还站在原地没有躲走：多半是背包或宠物栏满了（他不收娃娃也不换位置）：整理好后重跑。
end
label not_found
print 15 个躲藏点都跑过了没看到里奥：补给后再试一圈。
end
label bagfull
print 背包没有空位（娃娃要 1 格）：整理后重跑。
end
label petfull
print 宠物栏没有空位（第 10 次要领 1 级宠物，宠物栏满了里奥不收娃娃也不换位置）：把宠物寄放到仓库后重跑。
end
label .err.
print 走路、对话没有按预期完成：补给后原地重跑，会接着找。
end
`,
  },
};
