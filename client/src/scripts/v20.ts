// 内置任务脚本：2.0 主线（萨姆吉尔、四圣石）的行动脚本。
// 由 assascript.ts 的 BUILTIN_SCRIPTS 拆出来（scripts/index.ts 合并）；脚本里的 call @名字 是共用片段（scripts/snippets.ts），引擎开跑时接上。

export const SCRIPTS_20: Record<string, string> = {
  "【2.0主线】萨姆吉尔任务 (接任务→五勾玉→龙王赠红暴→孙女换首饰)": `; 照原版数据 npc/poru/*（任务日志"萨姆吉尔任务"= 事件 63，jobdaily 第 29 条：NOWEV=63 进行中，ENDEV=63 已完成）：
;   萨村黑乌力(71,48)：带「不可思议的贝壳」且 Lv80 以上才送你到 50 年前的波拉岛(500)
;   → 避难洞窟(500 的 355,341 进去)「走失孙女的老爷爷」(12,18) 接任务
;   → 水坝南方洞窟(5501) 萨姆吉尔(43,5)：先交 耐久力回复药(回200)、气力回复药(回60) 换前两块「萨姆吉尔的勾玉」，
;     后三块直接跟他说话就给（单机：用户 2026-11-27 决定取消料理需求）；一定要按这个顺序，而且只有任务进行中、打龙王之前才换得到（NOWEV=63）
;   → 波拉山顶黑乌力(37,35) 送进龙穴门口 → 打「龙王的守卫」(Lv120 红暴＋9 只 Lv95~105 恐龙) → 龙穴龙王(17,12) 给 1 级巴朵兰恩（红暴），任务完成
;     再跟龙王说一次拿 2 个「龙王的守护」（四圣石任务要用）
;   → 萨村老爷爷的家(79,112 进去) 孙女(14,16)：5 块勾玉换「萨姆吉尔的首饰」和 5 个「英雄的祝福」（任务完成后才换得了）
; 两种药在避难洞窟的药剂师买（同名的有好几种，脚本按货架位置买回 200 和回 60 的）。
; 断点续跑（任务日志 + 背包 + 所在楼层都看，哪一段停下来都能原地重跑）：
;   没接 → 从黑乌力开始；已接 → 勾玉不满 5 块先回水坝换齐（缺药自己去买）再去打龙王，换不齐就停在打龙王之前（打完龙王就换不到了）；
;   龙王已打完 → 直接去换首饰；任务已完成但勾玉不满 5 块 → 换不到了，说明后正常结束；首饰已经拿到 → 提示全部完成。
; 勾玉没换齐（钱或背包不够）脚本就停在打龙王之前，免得勾玉再也拿不齐。
; 贝壳：身上没有「不可思议的贝壳」时，脚本去 24H 大厅（玛丽娜丝24H便利商店）找「1.82-2.0任务行商」免费领。
; 不要首饰、只想要红暴：把下面的 nogem 改成 1（不买药、不换勾玉）。
; 需要：Lv80、石币约 1200（两种回复药）、背包 5 格以上空位、宠物栏 1 格空位、不能组队、打得过龙王的守卫。
; 打龙王的守卫前脚本会先补满人物和宠物的血、骑上骑宠，再叫出 4 个分身凑满 5 人队、用默认的刷怪配置；没打过就解散分身队、照同样顺序重新准备再打（连续 10 次没打过才放弃）；
;   打赢后不自己解散分身：开「赶路逃跑」，下一场遇敌逃跑时服务端自动解散分身队（脚本正常结束时也会收回）。
call @flags_save
dim nogem,0
label .log.
stopeo
call @trip_on
; 两种回复药是要交给萨姆吉尔的：关掉 ASSA 战后自动吃肉/补血和丢肉，免得被吃掉或丢掉
set 自动吃肉,0
set 丢非血肉,0
print 提示：本任务要把回复药交给萨姆吉尔，已关掉 ASSA 的「自动吃肉」和「丢肉」，脚本结束时会恢复成原本的设定。
ifquest 萨姆吉尔任务,已完成,done63
; 黑乌力不带组队的人：上一个任务留下的分身先收掉（在龙穴门口 / 龙穴里的队伍是打龙王的守卫叫的，留着）
ifmap 5510,party_ok
ifmap 5511,party_ok
check 队伍人数,>,1,@clone_clr
label party_ok
ifquest 萨姆吉尔任务,进行中,in63

; ---------- 还没接：萨村黑乌力 → 50 年前波拉岛 → 避难洞窟老爷爷 ----------
check 人物等级,<,80,lowlv
ifpet 空位,<,1,petfull
call @get_shell
qwarp 1000,72,49
waitmap 1000,5,.err.
delay 600
talk 黑乌力
dlgauto YES,4,.err.
waitmap 500,6,.err.
walkpos 286,358
walkpos 298,351
walkpos 306,346
walkpos 317,334
walkpos 329,323
walkpos 341,328
walkpos 353,340
chmap 355,341,10,.err.
waitmap 5500,5,.err.
talk 走失孙女的老爷爷
dlgauto YES,4,.err.
delay 800
ifquest 萨姆吉尔任务,进行中,in63
goto .err.

; ---------- 进行中 ----------
label in63
ifitem 萨姆吉尔的勾玉,>=,5,gems_ok
if nogem,=,1,gems_ok
; 勾玉不满 5 块：不管人在哪一段，先回水坝换齐再打龙王（打完龙王就换不到了）
ifitem 萨姆吉尔的勾玉,>=,2,gem_go
ifitem 耐久力回复药,>=,1,gem_go
ifitem 气力回复药,>=,1,gem_go
ifstone <,1200,nomoney
ifitem 空位,<,2,bagfull
label gem_go
print 勾玉还没换齐：先到水坝南方洞窟找萨姆吉尔换（缺的回复药会去避难洞窟买）。
qwarp 5501,43,6
waitmap 5501,8,.err.
delay 600
call @gem_trade
ifitem 萨姆吉尔的勾玉,>=,5,to_gate
if nogem,=,1,to_gate
goto gem_stuck
label gems_ok
ifmap 5511,lair
ifmap 5510,gate

; ---------- 波拉山顶黑乌力 → 龙穴门口 → 打龙王的守卫 ----------
label to_gate
ifpet 空位,<,1,petfull
call @get_shell
if nogem,=,1,gate_go
ifitem 空位,<,5,bagfull
label gate_go
print 快捷传送只到水坝南方洞窟门口(5501)，从那里走上波拉山顶找黑乌力。
qwarp 5501,3,56
waitmap 5501,8,.err.
walkpos 13,53
walkpos 26,53
walkpos 17,40
walkpos 16,27
walkpos 29,14
walkpos 37,9
goto @poru_s01b
label poru_peak_talked
dlgauto YES,4,.err.
waitmap 5510,6,.err.
label gate
walkpos 19,37
walkpos 31,25
walkpos 43,20
walkpos 52,17
call @boss_on
talk 龙王的守卫
waitdlg *,0,5,.err.
dlgauto YES,4,.err.
; 战斗时间不算在等待里：打赢马上送进龙穴，20 秒还在门口就是打输了
waitmap 5511,20,guard_lose
call @boss_off
goto lair
label guard_lose
ifmap 5511,guard_won
call @boss_retry
ifmap 5510,gate
print 没有打赢龙王的守卫，被送回去了：补给后重新运行会接着走。
end
label guard_won
call @boss_off
goto lair

; ---------- 龙穴：龙王给巴朵兰恩（红暴），任务完成；再拿龙王的守护 ----------
label lair
ifquest 萨姆吉尔任务,已完成,lair_more
ifpet 空位,<,1,petfull
talk 龙王
dlgauto YES,8,.err.
delay 800
ifquest 萨姆吉尔任务,已完成,lair_more
goto .err.
label done63
; 任务刚完成就停在龙穴里（还没拿龙王的守护）：回龙穴那段补拿，再去换首饰；已经离开龙穴就直接换首饰
ifmap 5511,lair_more
goto after63
label lair_more
print 龙王把年幼的巴朵兰恩（红暴）交给你，萨姆吉尔任务完成。
; 龙王的守护占 2 格，留够 5 格给孙女换首饰才拿（四圣石任务要用它，龙穴再进来要重新爬山、再打一次守卫）
ifitem 龙王的守护,>=,1,after63
ifitem 空位,>=,7,lair_guard
; 空位不够多半是打守卫掉的肉（开头为了保住回复药关了丢肉）：回复药已经交完了，打开「丢非血肉」把肉丢掉再看（任务道具不丢；脚本结束时恢复原设定）
print 背包空位不到 7 格：回复药已经交给萨姆吉尔了，先把路上捡到的肉丢掉，空出位子拿「龙王的守护」。
set 丢非血肉,1
delay 1500
ifitem 空位,>=,7,lair_guard
print 丢完肉背包还是不到 7 格，这次先不拿「龙王的守护」（四圣石任务要用）：先去换首饰，之后要再爬上波拉山顶进龙穴找龙王拿。
goto after63
label lair_guard
talk 龙王
dlgauto YES,4,none
delay 600

; ---------- 已完成：找孙女换首饰（勾玉要在打龙王之前换齐，不满 5 块就换不了） ----------
label after63
ifitem 萨姆吉尔的首饰,>=,1,done
ifitem 萨姆吉尔的勾玉,<,5,no_gems
ifitem 空位,<,5,bagfull
qwarp 1000,79,110
waitmap 1000,5,.err.
delay 600
chmap 79,112,10,.err.
waitmap 1013,5,.err.
talk 老爷爷的孙女
dlgauto YES,6,.err.
delay 800
ifitem 萨姆吉尔的首饰,>=,1,done
goto .err.

label done
print 「萨姆吉尔任务」已全部完成：红暴（巴朵兰恩）和「萨姆吉尔的首饰」都拿到了。
print 下一步是「四圣石任务」：一路要同时带三张部队通行证和三颗圣石，背包先空出 6 格再去接。
beep
end
label no_gems
print 「萨姆吉尔任务」已完成，但背包里的萨姆吉尔勾玉不满 5 块（已装备的要先卸下），换不了首饰：勾玉只有打龙王之前才换得到，现在换不回来了，首饰这一步跳过。
print 如果你早就换过首饰（可能已装备或放在仓库），那就是全部做完了。
print 下一步是「四圣石任务」：一路要同时带三张部队通行证和三颗圣石，背包先空出 6 格再去接。
end
label gem_stuck
print 勾玉没有换齐，先停在打龙王之前（打完龙王就换不到了）：照上面的说明补好回复药 / 背包空位后重跑；只要红暴就把开头 nogem 改成 1。
end
label lowlv
print 黑乌力只带 80 级以上的人去波拉岛，练到 80 级再来。
end
label nomoney
print 买药要 1200 石币，带够钱再来。
end
label bagfull
print 背包空位不够（买药 2 格、龙王的守护 2 格、换首饰 5 格），整理后重跑。
end
label petfull
print 宠物栏要留 1 格空位给龙王送的巴朵兰恩，整理后重跑。
end
label in_party
print 黑乌力不带组队的人，请先离开队伍（含分身）再运行。
end
label .end.
call @flags_restore
end
label .err.
print [异常] 走路、对话或战斗没有按预期完成（不能组队、背包和宠物栏留空位），原地重跑会按任务进度接着做。
end
`,

  "【2.0主线】四圣石任务 (海底洞窟玛丽娜丝→泰坦／米兰达／爱丽儿三支部队→龙王的守护埋进时光→萨姆吉尔)": `; 任务日志「四圣石任务」（jobdaily 第 30 条：事件 64 进行中，ENDEV=64 才算已完成；中间经过事件 65、66/55、67/56、68/57）。
; 已完成萨姆吉尔任务，从海底洞窟的玛丽娜丝接任务。找两封公文，换泰坦通行证。
; 鲁乌、迪欧、爱丽儿队的加美领到即可交给各自队长，一路自动做完，中间不停：
;   交宠只会交刚领到的那一只（它们是这个任务专用的宠物；服务端另外保证出战中、骑乘中的不交），玩家自己的宠物不会被交出去。
; 只有真的要你处理时才停：背包 / 宠物栏空位不够、任务宠被设成出战或骑乘、打不过、缺前置。
; 把龙王的守护埋进泰坦驻地，拿钥匙后用现代波拉岛已有传送点，再进泰坦洞穴找考古家。
; 预留宠物栏和背包空位。赶路时普通遇敌直接逃跑。
call @trip_on
dim loops,0
dim tt,0
dim dc,0
dim docs_ready,0
dim mt,0
dim at,0
ifquest 四圣石任务,已完成,done
ifquest 萨姆吉尔任务,已完成,ok63
print 要先完成「萨姆吉尔任务」，玛丽娜丝才会派这个任务。
end
label ok63
check 队伍人数,>,1,in_party
ifquest 四圣石任务,进行中,going
; ---------- 还没接：海底洞窟找玛丽娜丝 ----------
; 一路会同时带着三张部队通行证和三颗圣石（实测最多多占 6 格），接任务前就先看够不够，免得做到一半（宠物已交出去）才卡住
ifitem 空位,<,6,bagstart
print 第一步：去海底洞窟找玛丽娜丝接任务。
call go5530
walkpos 31,7
talk 上
dlgauto YES,10,.err.
delay 800
ifquest 四圣石任务,进行中,going
print 玛丽娜丝没有派任务，请看对话内容。
end

label going
inc loops
if loops,>,12,.err.
ifmap 5541,future
ifmap 5540,future
ifmap 5543,future
ifmap 5542,future
ifitem 岳之圣石,<,1,titan
ifitem 涛之圣石,<,1,miranda
ifitem 岚之圣石,<,1,ariel
ifitem 炎之圣石,<,1,fire
; ---------- 四颗齐了：交给海底洞窟的萨姆吉尔 ----------
ifpet 空位,<,1,petfull
print 第五步：四颗圣石都到手了，交给海底洞窟的萨姆吉尔。
call go5530
walkpos 28,9
talk 上
dlgauto YES,8,.err.
delay 800
ifquest 四圣石任务,已完成,done
print 萨姆吉尔没有收下圣石，请看对话内容。
end

; ================= 泰坦部队：岳之圣石 =================
label titan
ifitem 泰坦部队的通行证,>=,1,titan_camp
label titan_ask
ifitem 给米兰达队长的公文,<,1,titan_at_river
ifitem 给爱丽儿队长的公文,<,1,titan_at_river
let docs_ready=1
label titan_at_river
print 找河边的泰坦队队员。
qwarp 500,437,408
waitmap 500,8,.err.
waitpos 437,408,5,.err.
talk 右上
dlgauto YES,6,.err.
delay 350
ifitem 泰坦部队的通行证,>=,1,titan_camp
if docs_ready,=,1,doc_trade_fail

label find_doc
inc dc
if dc,>,4,doc_fail
let doc_room=2
ifitem 给米兰达队长的公文,>=,1,doc_one
ifitem 给爱丽儿队长的公文,<,1,doc_room_check
label doc_one
let doc_room=1
label doc_room_check
ifitem 空位,<,doc_room,bagfull
print 沿波拉河寻找萨姆吉尔。
qwarp 500,306,317
waitpos 306,317,5,.err.
call doc_try
if docs_ready,=,1,titan_ask
qwarp 500,228,294
waitpos 228,294,5,.err.
call doc_try
if docs_ready,=,1,titan_ask
qwarp 500,218,298
waitpos 218,298,5,.err.
call doc_try
if docs_ready,=,1,titan_ask
qwarp 500,163,374
waitpos 163,374,5,.err.
call doc_try
if docs_ready,=,1,titan_ask
qwarp 500,184,374
waitpos 184,374,5,.err.
call doc_try
if docs_ready,=,1,titan_ask
qwarp 500,184,395
waitpos 184,395,5,.err.
call doc_try
if docs_ready,=,1,titan_ask
qwarp 500,156,374
waitpos 156,374,5,.err.
call doc_try
if docs_ready,=,1,titan_ask
goto find_doc

label doc_try
; 只有正上方是萨姆吉尔才对话，空站直接返回并传下一站。
ifnpc 萨姆吉尔,上,doc_talk
return
label doc_talk
talk 上
waitdlg *,0,2,doc_return
dlgauto YES,5,none
delay 350
ifitem 给米兰达队长的公文,<,1,doc_return
ifitem 给爱丽儿队长的公文,<,1,doc_return
let docs_ready=1
label doc_return
return
label doc_trade_fail
print 两封公文已齐，泰坦队员未完成交换。请查看对话和背包后续跑。
end

; 泰坦的部队驻地(5532)：泰坦队长(31,13) 左边 (30,13)
label titan_camp
call go5532
walkpos 20,16
label titan_talk
inc tt
if tt,>,6,.err.
walkpos 30,13
talk 右
waitdlg *,0,5,titan_check
; 按队长的话判断进度：派任务 / 叫你去找小队长 / 交换 / 等任务宠
ifdlg 我就是泰坦,titan_go_sub
ifdlg 小队长跟鲁乌,titan_go_sub
ifdlg 你把鲁乌带回来了,titan_give
dlgauto YES,4,none
delay 350
ifitem 岳之圣石,>=,1,going
goto titan_check
label titan_give
ifitem 空位,<,3,bagfull
ifitem 岳之圣石,>=,1,going
ifpet 可交:鲁乌,<,1,busy_luu
dlgauto YES,8,.err.
delay 800
ifitem 岳之圣石,>=,1,going
goto titan_check
label titan_go_sub
dlgauto YES,8,none
delay 600
; 小队长(28,8) 下面 (28,9)：给鲁乌（事件 66 完成，接着事件 55 进行中）
ifpet 空位,<,1,petfull
walkpos 29,9
walkpos 28,9
talk 上
dlgauto YES,6,none
delay 800
goto titan_talk
label titan_check
ifpet 鲁乌,<,1,no_luu
print 泰坦队长还没收下鲁乌。请查看当前对话后续跑。
end

; ================= 米兰达部队：涛之圣石 =================
label miranda
ifitem 米兰达部队的通行证,<,1,lost_pass
print 第三步：去米兰达部队（守门员看通行证）。
label miranda_talk
inc mt
if mt,>,6,.err.
call go5537
talk 上
waitdlg *,0,5,miranda_check
ifdlg 我就是米兰达,miranda_go_sub
ifdlg 正在收拾行李,miranda_go_sub
ifdlg 佩服你,miranda_give
dlgauto YES,4,none
goto miranda_check
label miranda_give
ifitem 空位,<,1,bagfull
ifitem 涛之圣石,>=,1,going
ifpet 可交:迪欧,<,1,busy_dio
dlgauto YES,8,.err.
delay 800
ifitem 涛之圣石,>=,1,going
goto miranda_check
label miranda_go_sub
dlgauto YES,8,none
delay 600
; 士兵房间(5538) 的小队长(7,9) 下面 (7,10)：给迪欧
ifpet 空位,<,1,petfull
walkpos 1,5
chmap 0,5,15,.err.
waitmap 5536,8,.err.
; (32,28~33) 是墙，(19,29)(24,29)(25,29) 是别的门：先往西北绕，再沿 y=31 走
walkpos 28,27
walkpos 28,31
walkpos 21,31
chmap 20,29,15,.err.
waitmap 5538,8,.err.
walkpos 7,10
talk 上
dlgauto YES,6,none
delay 800
goto miranda_talk
label miranda_check
ifpet 迪欧,<,1,no_dio
print 米兰达还没收下迪欧。请查看当前对话后续跑。
end

; ================= 爱丽儿部队：岚之圣石 =================
label ariel
ifitem 爱丽儿部队的通行证,<,1,lost_pass
print 第四步：去爱丽儿部队（守门员看通行证）。
label ariel_talk
inc at
if at,>,6,.err.
call go5535
talk 上
waitdlg *,0,5,ariel_check
ifdlg 我来说说我的计画,ariel_go_sub
ifdlg 赶快去找训练师,ariel_go_sub
ifdlg 让我看看,ariel_give
dlgauto YES,4,none
goto ariel_check
label ariel_give
ifitem 空位,<,1,bagfull
ifitem 岚之圣石,>=,1,going
ifpet 可交:爱丽儿队的加美,<,1,busy_gami
dlgauto YES,8,.err.
delay 800
ifitem 岚之圣石,>=,1,going
goto ariel_check
label ariel_go_sub
dlgauto YES,8,none
delay 600
; 驻地(5533) 的训练师(38,41) 上面 (38,40)：给加美
ifpet 空位,<,1,petfull
walkpos 5,10
chmap 5,11,15,.err.
waitmap 5533,8,.err.
; 落在 (19,33)，右边 (20,33) 也是回房间的门：先往右下一格
walkpos 20,34
walkpos 29,31
walkpos 38,40
talk 下
dlgauto YES,6,none
delay 800
goto ariel_talk
label ariel_check
ifpet 爱丽儿队的加美,<,1,no_gami
print 爱丽儿还没收下任务加美。请查看当前对话后续跑。
end

; ================= 炎之圣石 =================
label fire
ifitem 埋龙王守护的钥匙,>=,1,need_future
ifitem 龙王的守护,>=,1,fire_bury
print 没有「龙王的守护」：要到龙穴(5511) 找龙王要（萨姆吉尔任务做完、身上没有时他会给两个），脚本不代闯龙穴。
end
label fire_bury
print 把龙王的守护交给泰坦驻地的泰坦队队员埋起来。
call go5532
walkpos 25,18
walkpos 22,28
walkpos 29,32
; 埋东西的泰坦队队员(30,32) 在右边，旁边 (34,30)、(35,33) 是同名的普通队员
talk 右
dlgauto YES,6,.err.
delay 800
ifitem 埋龙王守护的钥匙,<,1,bury_fail
label need_future
print 带钥匙前往现代波拉岛，找泰坦洞穴的考古家。
label future
ifitem 炎之圣石,>=,1,future_back
ifitem 埋龙王守护的钥匙,<,1,future_nokey
ifmap 5541,f41
ifmap 5540,f40
ifmap 5542,f42
ifmap 5543,f43
qwarp 5542,30,16
waitmap 5542,8,.err.
label f42
walkwarp 30,11,15,.err.
waitmap 5540,8,.err.
goto f40
label f43
walkpos 29,14
walkwarp 30,13,15,.err.
waitmap 5540,8,.err.
; 现代波拉岛：爱丽驻地出口沿野外向东，接到泰坦洞穴路线；也可从米兰达方向续跑。
label f40
ifpos 220..401,420..435,f40_west
ifpos 402..419,420..435,f40_west_end
ifpos 449,393,6,f40_18
ifpos 437,405,6,f40_17
ifpos 425,417,6,f40_16
ifpos 409,441,6,f40_14
ifpos 409,453,6,f40_13
ifpos 410,465,6,f40_12
ifpos 410,477,6,f40_11
ifpos 410,489,6,f40_10
ifpos 410,501,6,f40_9
ifpos 410,513,6,f40_8
ifpos 410,525,6,f40_7
ifpos 410,537,6,f40_6
ifpos 410,549,6,f40_5
ifpos 410,561,6,f40_4
ifpos 410,573,6,f40_3
ifpos 410,585,6,f40_2
ifpos 410,597,6,f40_1
ifpos 410,609,6,f40_0
label f40_0
walkpos 410,609
label f40_1
walkpos 410,597
label f40_2
walkpos 410,585
label f40_3
walkpos 410,573
label f40_4
walkpos 410,561
label f40_5
walkpos 410,549
label f40_6
walkpos 410,537
label f40_7
walkpos 410,525
label f40_8
walkpos 410,513
label f40_9
walkpos 410,501
label f40_10
walkpos 410,489
label f40_11
walkpos 410,477
label f40_12
walkpos 410,465
label f40_13
walkpos 409,453
label f40_14
walkpos 409,441
label f40_15
walkpos 413,429
label f40_16
walkpos 425,417
label f40_17
walkpos 437,405
label f40_18
walkpos 449,393
label f40_19
chmap 451,391,15,.err.
waitmap 5541,8,.err.
goto f41
label f40_west
ifpos 405,427,5,f40_w17
ifpos 395,430,5,f40_w16
ifpos 385,430,5,f40_w15
ifpos 375,430,5,f40_w14
ifpos 365,430,5,f40_w13
ifpos 355,430,5,f40_w12
ifpos 345,430,5,f40_w11
ifpos 335,430,5,f40_w10
ifpos 325,430,5,f40_w9
ifpos 315,430,5,f40_w8
ifpos 305,430,5,f40_w7
ifpos 295,430,5,f40_w6
ifpos 285,430,5,f40_w5
ifpos 275,430,5,f40_w4
ifpos 265,430,5,f40_w3
ifpos 255,430,5,f40_w2
ifpos 245,430,5,f40_w1
ifpos 235,430,5,f40_w0
label f40_w0
walkwarp 235,430,15,.err.
label f40_w1
walkwarp 245,430,15,.err.
label f40_w2
walkwarp 255,430,15,.err.
label f40_w3
walkwarp 265,430,15,.err.
label f40_w4
walkwarp 275,430,15,.err.
label f40_w5
walkwarp 285,430,15,.err.
label f40_w6
walkwarp 295,430,15,.err.
label f40_w7
walkwarp 305,430,15,.err.
label f40_w8
walkwarp 315,430,15,.err.
label f40_w9
walkwarp 325,430,15,.err.
label f40_w10
walkwarp 335,430,15,.err.
label f40_w11
walkwarp 345,430,15,.err.
label f40_w12
walkwarp 355,430,15,.err.
label f40_w13
walkwarp 365,430,15,.err.
label f40_w14
walkwarp 375,430,15,.err.
label f40_w15
walkwarp 385,430,15,.err.
label f40_w16
walkwarp 395,430,15,.err.
label f40_w17
walkwarp 405,427,15,.err.
label f40_west_end
walkwarp 415,427,15,.err.
goto f40_16
; 泰坦洞穴(5541)：(0,22) → (44,8)，60 步
label f41
ifpos 44,8,3,f41_5
ifpos 41,18,3,f41_4
ifpos 40,28,3,f41_3
ifpos 30,32,6,f41_2
ifpos 20,28,3,f41_1
ifpos 10,22,6,f41_0
label f41_0
walkpos 10,22
label f41_1
walkpos 20,28
label f41_2
walkpos 30,32
label f41_3
walkpos 40,28
label f41_4
walkpos 41,18
label f41_5
walkpos 44,8
talk 上
dlgauto YES,6,.err.
delay 800
ifitem 炎之圣石,<,1,future_fail
label future_back
print 拿到炎之圣石，回五十年前的波拉岛。
qwarp 500,147,305
waitmap 500,8,.err.
delay 600
goto going
label future_nokey
print 身上没有「埋龙王守护的钥匙」：先在五十年前把龙王的守护交给泰坦驻地的队员埋起来。
end

; ---------- 走法 ----------
; 海底洞窟(5530)：500 的 (147,304) 进去，落在 (23,59)
label go5530
ifmap 5530,g30_in
qwarp 500,147,305
waitmap 500,8,.err.
delay 600
chmap 147,304,15,.err.
waitmap 5530,8,.err.
label g30_in
ifpos 26..40,0..12,g30_ok
ifpos 29,9,6,g30_4
ifpos 19,19,5,g30_3
ifpos 18,29,2,g30_2
ifpos 23,39,2,g30_1
walkpos 26,49
label g30_1
walkpos 23,39
label g30_2
walkpos 18,29
label g30_3
walkpos 19,19
label g30_4
walkpos 29,9
label g30_5
label g30_ok
return
; 泰坦的部队驻地(5532)：守门员(450,391) 看通行证放进去，落在 (0,22)
label go5532
ifmap 5532,g32_ok
ifitem 泰坦部队的通行证,<,1,titan_ask
qwarp 500,449,391
waitmap 500,8,.err.
delay 600
talk 右
dlgauto YES,6,.err.
waitmap 5532,8,.err.
walkpos 10,14
label g32_ok
return
; 米兰达房间(5537)：守门员(410,622) 放进驻地(5536) (30,13)，再到 (41,25) 进房间，站到米兰达队长(4,5) 下面 (4,6)
label go5537
ifmap 5537,g37_in
ifmap 5536,g37_36
ifmap 5538,g37_38
qwarp 500,409,622
waitmap 500,8,.err.
delay 600
talk 右
dlgauto YES,6,.err.
waitmap 5536,8,.err.
goto g37_36
label g37_38
walkpos 5,13
chmap 5,14,15,.err.
waitmap 5536,8,.err.
; 落在 (20,29)，旁边 (19,29)(24,29)(25,29) 都是门：先往下一格再沿 y=31 往东
walkpos 21,31
walkpos 28,31
walkpos 28,27
chmap 41,25,15,.err.
waitmap 5537,8,.err.
goto g37_in
label g37_36
walkpos 37,21
chmap 41,25,15,.err.
waitmap 5537,8,.err.
label g37_in
walkpos 4,6
return
; 爱丽儿房间(5535)：守门员(225,430) 放进驻地(5533) (30,11)，再到 (20,33) 进房间，站到爱丽儿队长(4,7) 下面 (4,8)
label go5535
ifmap 5535,g35_in
ifmap 5533,g35_33
qwarp 500,224,430
waitmap 500,8,.err.
delay 600
talk 右
dlgauto YES,6,.err.
waitmap 5533,8,.err.
label g35_33
walkpos 34,21
walkpos 24,31
chmap 20,33,15,.err.
waitmap 5535,8,.err.
label g35_in
walkpos 4,8
return

label lost_pass
print 通行证不见了：回泰坦驻地找泰坦队长补发。
call go5532
walkpos 20,16
walkpos 30,13
talk 右
dlgauto YES,6,.err.
delay 800
goto going
label doc_fail
print 河岸七个地方都没找到萨姆吉尔（他每给一封公文就换地方），请稍后再跑。
end
label no_luu
print 身上没有鲁乌：泰坦驻地的小队长只给一次（宠物栏要留 1 格），放生了就做不下去了。
end
label no_dio
print 身上没有迪欧：米兰达士兵房间的小队长只给一次（宠物栏要留 1 格），放生了就做不下去了。
end
label busy_luu
dlgauto NO,3,none
delay 600
print 鲁乌正在出战或骑乘中，不能交给泰坦队长：先把它改成休息（或下骑），再重跑。
end
label busy_dio
dlgauto NO,3,none
delay 600
print 迪欧正在出战或骑乘中，不能交给米兰达队长：先把它改成休息（或下骑），再重跑。
end
label busy_gami
dlgauto NO,3,none
delay 600
print 爱丽儿队的加美正在出战或骑乘中，不能交给爱丽儿队长：先把它改成休息（或下骑），再重跑。
end
label no_gami
print 身上没有加美：爱丽儿驻地的训练师只给一次（宠物栏要留 1 格），放生了就做不下去了。
end
label bury_fail
print 泰坦队队员没有收下龙王的守护，请看对话内容。
end
label future_fail
print 考古家没有打开盒子，请看对话内容（背包要留空位）。
end
label done
print 「四圣石任务」已完成，萨姆吉尔给了金格萨贝鲁。
beep
end
label in_party
print 各部队的守门员不放团队进去，请先离开队伍再跑。
end
label bagstart
print 背包至少要空 6 格（三张部队通行证、三颗圣石会同时放在身上），请整理后再跑。
end
label bagfull
print 背包空位不足（公文、通行证或圣石），请整理后再跑。
end
label petfull
print 宠物栏要留 1 格空位（小队长、训练师给的宠物，萨姆吉尔的谢礼），整理后再跑。
end
label .err.
print [异常] 走路、对话没有按预期完成，原地重跑会按任务进度接着做。
end
`,
};
