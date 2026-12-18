// 3.0 任务「小小战士大大志向」的行动脚本（地城古瓜，料理铁人的修业；jobdaily 第 39 条，事件 98~105）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";
import { SCRIPTS_182 } from "../v182.ts";

// 猜谜塔（卡鲁它那）2~11 楼的题库：不另抄一份，直接取【1.82支线】猜谜三兄弟脚本里的 quiz 子程序（label quiz … label qz_ret / return，一百多题的答案），
// 题库以后改了这里自动跟着变。取不到（那套脚本改了写法）时换成会停下说明的空壳，client/test/gugua.test.ts 会挡住这种情况。
const QUIZ_END = "\nlabel qz_ret\nreturn\n";
const QUIZ_BLOCK = (() => {
  const src = Object.entries(SCRIPTS_182).find(([k]) => k.startsWith("【1.82支线】猜谜三兄弟"))?.[1] ?? "";
  const a = src.indexOf("\nlabel quiz\n");
  const b = src.indexOf(QUIZ_END);
  if (a < 0 || b < a) return `label quiz\nprint 找不到猜谜题库（猜谜三兄弟脚本的写法改过了），这一段做不下去。\nend${QUIZ_END}`;
  return src.slice(a + 1, b + QUIZ_END.length);
})();

export const TASK: TaskScriptFile = {
  id: "小小战士大大志向",
  // 原版接任务要：人物 101 级以上、金飞（事件 81）、精灵王（72）、神秘老人（84）都做完（fight-kuga 的 REQUEST 98）
  pre: ["金飞任务", "精灵王·封印迷宫与天空之岛", "神秘老人任务"],
  scripts: {
    "【3.0任务】小小战士大大志向 (古瓜素材→汉斯→伊吉欧→百人道场→猜谜塔→雅修→席思→英嘉→战士铠或战士枪)": `; 【3.0任务】小小战士大大志向（任务日志「小小战士大大志向」，jobdaily 第 39 条，事件 98~105；原版事件档 npc/add80/eden2/fight/{fight-kuga,fight-hans,fight-carf,fight-eigior,fight-muruei,fight-seiban,fight-engua}，席思 sin.arg，加加百人道场 npc/doujyou；
; 欧司马（加加道场 3008）与雅修（渔村大厅）是单机照 17173 攻略补的 NPC，姆罗伊从 830 搬到卡鲁它那猜谜塔 12 楼 850，见 fight40.create）。
; 原版流程：101 级以上、做完金飞 / 精灵王 / 神秘老人 → 塔耳塔战士团餐厅（地城 7100 → 25,15 → 7105 → 26,26 → 7129 → 32,29）的古瓜 (14,6) 接任务（98）
;   → 渔村 24H 大厅鱼店买毛蟹、深海鱼、新鲜的贝，米店买新米、香味浓厚的香草，交给古瓜 → 副团长汉斯 (34,16) 给 1 级古瓜（103）
;   → 伊甸园 (155,147) 伊吉欧第一次比武（99，只有对话）→ 加加村 (112,80) 百人道场，柜台 (18,12) 付 等级×5 石币，连打一百位弟子，打赢第 100 位送到师傅的房间 3008，厨师欧司马 (28,26) 收走 1 级古瓜
;   → 卡鲁它那猜谜塔（道场 (82,107) 进，入场卷 C 要 等级×40 石币）2~11 楼拿参加票、答题或猜拳上楼，12 楼 (23,14) 姆罗伊给 100 级古瓜（100）
;   → 渔村大厅厨师雅修 (25,45) 花 10 万石币买尼斯特产 → 伊吉欧第二次比武（101）→ 伊甸园 (21,63) 进地下通道，到贫民窟的席巴恩 (33,5)，进洞打席思 (9,7)（带九个不良少年）
;   → 英嘉 (12,11) 给千年枪铠（101 完成）→ 交给汉斯或卡尔夫（古瓜留下，102）→ 回英嘉的房间领地魔法戒指3（104）→ 汉斯给战士铠或卡尔夫给战士枪（105，二选一，任务完成）。
; 前置：人物 101 级以上；做完金飞任务、精灵王任务、神秘老人任务。
; 要的东西：石币一共约 11 万（尼斯特产 10 万、道场柜台 等级×5、入场卷 C 等级×40、素材不到 1000）；背包买素材时要空 5 格，爬猜谜塔要空 3 格；宠物栏空 1 格（1 级古瓜、100 级古瓜轮流占一格）。
;   古瓜要放在宠物栏里休息，不能设成出战或骑乘（脚本发现了就停下提示）。道场、猜谜塔、席巴恩都只放单人进，脚本会收掉分身。
; 打头目：席思（带九个不良少年，会一击必杀）照头目战的做法——补满人和宠物的血、骑上骑宠、叫分身凑满 5 人（preset grind、focus on）；打输被送回记录点，脚本解散分身，回席巴恩重进（连续 10 次没打过才放弃）。
;   百人道场只能单人打（人加宠物），每打五位补一次血；打输了会原地复活，补血后接着打同一位（累计输 9 场才放弃）；退场出来要重新付费从第一位打起，重来 3 次没打完就停下；血太少又补不上也会停下。
; 阶段判断（断点续跑）：任务日志「小小战士大大志向」的状态 + 所在楼层 + 背包里的千年枪铠 / 地魔法戒指3 / 尼斯特产 / 素材 + 宠物栏里的古瓜（等级 100 以上是 100 级古瓜，否则是 1 级古瓜）。
;   日志分不出的那几段（刚接任务、素材交了没有、古瓜交给欧司马没有）：先看寄放栏里有没有古瓜，再到战士团餐厅的门口试走：进 7131 = 素材已交（再找汉斯，没有古瓜就是已交给欧司马，去爬猜谜塔）；
;   进 7130 就和古瓜说话：他说还缺素材就去买，否则是 102 以后，去席巴恩那里试：放行就进英嘉的房间，由英嘉的话判断。汉斯的奖励要二选一，脚本在没确定任务还没到 104 之前，绝不和汉斯、卡尔夫说话。
; 买素材：鱼店 (27,17)、米店 (27,34) 是原版的超商店员（不在大厅重排的范围），要站在店员正前方隔两格（(25,17)、(25,34)）才开店，所以到大厅后先走到那里再说话；买之前看石币和背包空位。
; 没做的：古瓜在 102 之后会拿「尼斯特产」换五样料理（npc 档的 GetItem，属于任务外的额外回礼），脚本不去领；要领的话做完后自己拿着特产（下线就没了）找餐厅的古瓜。
; 战士铠 / 战士枪二选一是有得失的选择，脚本不替你选：开头的「奖励」默认问我（停下来让你自己找汉斯或卡尔夫），写成 战士铠 / 战士枪 就直接去领那一个。
; 会停在：等级 / 前置没到、背包或宠物栏满、石币不够、古瓜是出战或骑乘、古瓜在寄放栏、道场输得太多或重来 3 次没打完、血太少补不上、席思连续 10 次没打过、卡住的 NPC 不理人。重新运行会按进度接着做。
; 改过的 ASSA 开关：爬猜谜塔打参加券时开自动清包、关赶路逃跑，参加券到手就改回；结束时恢复成原本的设定。
call @flags_save
let turns=0
let dj_try=0
let dj_loops=0
let dj_lostn=0
let kb_probe=0
let hs_probe=0
let 奖励=问我
label .log.
stopeo
call @trip_on
label top
inc turns
if turns,>,60,.err.
ifquest 小小战士大大志向,已完成,q_done
ifquest 小小战士大大志向,进行中,q_doing
goto q_new

; ================= 还没接：前置检查，到战士团餐厅找古瓜 =================
label q_new
check 人物等级,<,101,low_lv
ifquest 金飞任务,已完成,pre1
print 还不能做小小战士大大志向：要先做完金飞任务。
end
label pre1
ifquest 精灵王任务,已完成,pre2
print 还不能做小小战士大大志向：要先做完精灵王任务。
end
label pre2
ifquest 神秘老人任务,已完成,pre3
print 还不能做小小战士大大志向：要先做完神秘老人任务。
end
label pre3
ifpet 空位,<,1,petfull
print 提醒：这条任务一路上要花约 11 万石币（尼斯特产 10 万，道场和入场卷按等级收）。
call go_rest
ifmap 7131,.err.
talk 古瓜
waitdlg *,0,6,.err.
dlgauto YES,15,.err.
delay 1500
ifquest 小小战士大大志向,进行中,shop
print 古瓜没有交代任务：人物要 101 级以上，并做完金飞、精灵王、神秘老人三个任务；看聊天栏提示后重新运行。
end

; ================= 进行中：先看所在楼层，再看身上的东西和古瓜 =================
label q_doing
check 人物等级,<,101,low_lv
ifmap 3021,dj_run
ifmap 3022,dj_out
ifmap 3020,dj_hall
ifmap 3008,os_here
ifmap 7135,sis_here
ifmap 7133,eg_here
ifmap 850,tw_850
ifitem 千年枪铠,>=,1,arm_go
ifitem 地魔法戒指3,>=,1,rw_go
ifpet 古瓜@100+,>=,1,g_fam
ifpet 古瓜,>=,1,b_fam
; ---- 身上没有古瓜：在猜谜塔里就接着爬；有素材就是还在买 / 交素材；都没有就到餐厅门口试走，看是哪一段 ----
ifmap 840,tw_start
ifmap 841,tw_start
ifmap 842,tw_start
ifmap 843,tw_start
ifmap 844,tw_start
ifmap 845,tw_start
ifmap 846,tw_start
ifmap 847,tw_start
ifmap 848,tw_start
ifmap 849,tw_start
ifmap 851,tw_start
ifmap 4020,tw_start
ifitem 毛蟹,>=,1,shop
ifitem 深海鱼,>=,1,shop
ifitem 新鲜的贝,>=,1,shop
ifitem 新米,>=,1,shop
ifitem 香味浓厚的香草,>=,1,shop

; ---------- 看不出进度：先看寄放栏，再到餐厅门口试走 ----------
label hard
petpool 古瓜
poolvar hb_n,0,数量
if hb_n,>,0,gua_stored
print 看不出做到哪一步，到战士团餐厅试一下……
call go_rest
ifmap 7131,hd_131
talk 古瓜
waitdlg *,0,5,hd_far
ifdlg 我还缺,hd_st1
goto hd_far
label hd_st1
dlgauto YES,4,none
goto shop
label hd_far
dlgauto YES,4,none
print 素材早就交了，铠甲和戒指的事去席巴恩那里试：放行就进英嘉的房间。
goto kb_run
label hd_131
let hs_probe=1
goto hs_go

; ================= 素材：渔村 24H 大厅，鱼店买毛蟹、深海鱼、新鲜的贝，米店买新米、香味浓厚的香草 =================
label shop
let sh_need=0
ifitem 毛蟹,>=,1,sh_n1
inc sh_need
label sh_n1
ifitem 深海鱼,>=,1,sh_n2
inc sh_need
label sh_n2
ifitem 新鲜的贝,>=,1,sh_n3
inc sh_need
label sh_n3
ifitem 新米,>=,1,sh_n4
inc sh_need
label sh_n4
ifitem 香味浓厚的香草,>=,1,sh_n5
inc sh_need
label sh_n5
if sh_need,=,0,dv_go
itemvar sh_free,空位
if sh_free,>=,sh_need,sh_ok
print 背包空位不够：还要买 {sh_need} 样素材，现在只空着 {sh_free} 格。整理后重新运行，会接着做。
end
label sh_ok
ifstone <,1500,nostone15
print 去渔村 24H 大厅买古瓜要的素材（还差 {sh_need} 样）。
call @hall_arrive
ifitem 毛蟹,<,1,sh_fish
ifitem 深海鱼,<,1,sh_fish
ifitem 新鲜的贝,<,1,sh_fish
goto sh_rice
label sh_fish
; 鱼店 (27,17) 在大厅北面，到达点看不到它；店员要站在它前面隔两格（正对着）才开店：先走到 (22,27) 再走到 (25,17)
walkpos 22,27
walkpos 25,17
talk 超商的鱼店
delay 1000
button 买
delay 800
ifitem 毛蟹,>=,1,sh_a1
buy 毛蟹,1
delay 800
label sh_a1
ifitem 深海鱼,>=,1,sh_a2
buy 深海鱼,1
delay 800
label sh_a2
ifitem 新鲜的贝,>=,1,sh_a3
buy 新鲜的贝,1
delay 800
label sh_a3
button 离开
delay 500
button 离开
delay 500
label sh_rice
ifitem 新米,<,1,sh_rice_go
ifitem 香味浓厚的香草,<,1,sh_rice_go
goto sh_chk
label sh_rice_go
; 米店 (27,34) 同样要站在它前面 (25,34)
walkpos 22,27
walkpos 25,31
walkpos 25,34
talk 玛丽娜丝的米店
delay 1000
button 买
delay 800
ifitem 新米,>=,1,sh_b1
buy 新米,1
delay 800
label sh_b1
ifitem 香味浓厚的香草,>=,1,sh_b2
buy 香味浓厚的香草,1
delay 800
label sh_b2
button 离开
delay 500
button 离开
delay 500
label sh_chk
ifitem 毛蟹,<,1,sh_miss
ifitem 深海鱼,<,1,sh_miss
ifitem 新鲜的贝,<,1,sh_miss
ifitem 新米,<,1,sh_miss
ifitem 香味浓厚的香草,<,1,sh_miss
goto dv_go
label sh_miss
print 素材没有买齐：看聊天栏提示（石币不够、背包满了、店里改了货……）后重新运行，会接着买。
end

; ================= 素材交给古瓜（回战士团餐厅） =================
label dv_go
call go_rest
ifmap 7131,hs_go
talk 古瓜
waitdlg *,0,6,.err.
dlgauto YES,10,.err.
delay 1000
ifitem 新米,>=,1,dv_fail
ifitem 毛蟹,>=,1,dv_fail
goto hs_go
label dv_fail
print 古瓜没有收下素材：看对话内容后重新运行（素材要五样都带齐）。
end

; ================= 汉斯给 1 级古瓜（要在 103 之前、104 之后绝不碰：这里只在确认没到 104 的时候来） =================
label hs_go
ifpet 空位,<,1,petfull
call go_7129
call to_mid
talk 汉斯
waitdlg *,0,6,hs_none
dlgauto YES,10,.err.
delay 1000
ifpet 古瓜,>=,1,hs_ok
label hs_none
if hs_probe,=,1,hs_probe_end
print 汉斯没有交出古瓜：素材要先交给古瓜，看聊天栏提示后重新运行。
end
label hs_probe_end
let hs_probe=0
print 汉斯那里没有古瓜可领，古瓜已经交给欧司马：去猜谜塔找姆罗伊。
goto tw_start
label hs_ok
let hs_probe=0
print 领到 1 级古瓜了。
goto top

; ================= 身上有 1 级古瓜：伊吉欧第一次比武，再去加加百人道场 =================
label b_fam
ifpet 可交:古瓜,<,1,gua_busy
print 带着 1 级古瓜去伊甸园找伊吉欧比武。
call go_eden
talk 伊吉欧
waitdlg *,0,6,.err.
dlgauto YES,10,.err.
delay 800
; 再说一次，确认伊吉欧认下了这场比武（第二次他会叫你回去多练练）
talk 伊吉欧
waitdlg 回去多练练,0,6,ig1_fail
dlgauto YES,4,none
goto dojo
label ig1_fail
print 伊吉欧没有认这场比武：人物要 101 级以上、古瓜要在宠物栏里；看对话内容后重新运行。
end

; ================= 加加百人道场：付费进去，连打一百位弟子，打赢第 100 位送到师傅的房间 =================
label dojo
inc dj_try
if dj_try,>,3,dj_giveup
ifpet 可交:古瓜,<,1,gua_busy
ifstone <,1000,nostone1k
call @clone_clr_ret
heal 60
check 人物血%,<,40,dj_weak
print 去加加村百人道场：付费进去，单人连打一百位弟子。
ifmap 3020,dj_counter
qwarp 3000,96,99
waitmap 3000,8,.err.
delay 600
walkpos 105,88
chmap 112,80,25,.err.
waitmap 3020,8,.err.
delay 600
label dj_counter
walkpos 16,12
turn 右
delay 300
talk 道场的柜台
waitdlg *,0,6,.err.
dlgauto YES,6,.err.
waitmap 3021,10,.err.
delay 800
label dj_run
let dj_n=0
let dj_idle=0
label dj_loop
inc dj_loops
if dj_loops,>,600,.err.
ifmap 3008,os_here
ifmap 3021,dj_fight
goto top
label dj_fight
inc dj_n
if dj_n,<,5,dj_go
let dj_n=0
heal 60
label dj_go
check 人物血%,<,30,dj_weak
talk 弟子
iflost dj_lost,dj_idle1
let dj_idle=0
goto dj_loop
label dj_idle1
inc dj_idle
if dj_idle,>,4,dj_stuck
delay 1500
goto dj_loop
label dj_lost
inc dj_lostn
if dj_lostn,>,8,dj_giveup
print 在道场里打输了一场：补血后接着打这一位。
heal 80
check 人物血%,<,40,dj_weak
goto dj_loop
label dj_weak
print 人物血太少又补不上（补血精灵没有气、也没有肉）：补满血后重新运行，会接着打。
end
label dj_stuck
print 道场里找不到下一位弟子或打不起来：看看人物的位置和聊天栏，重新运行会接着打。
end
label dj_hall
ifpet 古瓜@100+,>=,1,g_fam
ifpet 古瓜,>=,1,dojo
goto tw_start
label dj_out
print 在道场的医务室：从道场退出来了，要重新付费、从第一位打起。
goto dojo
label dj_giveup
print 百人道场没有打完（输得太多，或退场重来了 3 次）：先把人物和宠物练强、多带补血的东西，再重新运行。
end

; ================= 师傅的房间：厨师欧司马收走 1 级古瓜 =================
label os_here
ifpet 古瓜@100+,>=,1,g_fam
ifpet 古瓜,>=,1,os_do
goto tw_start
label os_do
ifpet 可交:古瓜,<,1,gua_busy
talk 欧司马
waitdlg *,0,6,.err.
dlgauto YES,10,.err.
delay 1000
ifpet 古瓜,>=,1,os_fail
print 古瓜交给欧司马去特训了。接着去猜谜三兄弟的家（卡鲁它那猜谜塔）12 楼找姆罗伊。
goto tw_start
label os_fail
print 欧司马没有收下古瓜：要 101 级以上、古瓜要在宠物栏里休息；看对话内容后重新运行。
end

; ================= 卡鲁它那猜谜塔：2~11 楼拿参加票（券）、答题或猜拳，12 楼找姆罗伊 =================
label tw_start
ifitem 空位,<,3,bagfull3
ifpet 空位,<,1,petfull
call @clone_clr_ret
let tw_loops=0
label tw_top
inc tw_loops
if tw_loops,>,120,.err.
ifmap 850,tw_850
ifmap 849,tw_tower
ifmap 848,tw_tower
ifmap 847,tw_tower
ifmap 846,tw_tower
ifmap 845,tw_tower
ifmap 844,tw_tower
ifmap 843,tw_tower
ifmap 842,tw_tower
ifmap 841,tw_tower
ifmap 840,tw_tower
ifmap 851,tw_f851
ifmap 4020,tw_f4020
qwarp 4000,81,107
waitmap 4000,8,.err.
delay 600
chmap 82,107,10,.err.
waitmap 4020,5,.err.
label tw_f4020
ifitem 入场卷 C,>=,1,tw_in
ifstone <,6500,nostone65
; 两个卖票的人隔着柜台：站在柜台前面对着其中一个说话
walkpos 16,11
turn 右
delay 300
talk 入场卷贩售人
waitdlg *,0,3,tw_b
goto tw_buy
label tw_b
walkpos 16,13
turn 右
delay 300
talk 入场卷贩售人
waitdlg *,0,4,.err.
label tw_buy
dlgauto YES,6,.err.
delay 800
ifitem 入场卷 C,<,1,noticket
label tw_in
chmap 12,9,10,.err.
waitmap 851,5,.err.
label tw_f851
; 受理A 后面的小房间是从 2 楼楼梯走下来的地方：直接走楼梯回 2 楼（不用再收入场券）
ifpos 26..32,12..16,tw_f851_up
ifitem 入场卷 C,<,1,tw_f851_out
; 落地点本身是回道场的传送格：先往北走开
walkpos 29,26
walkpos 29,22
walkpos 29,21
talk 受理A
waitdlg *,0,5,.err.
dlgauto YES,5,.err.
waitmap 840,8,.err.
goto tw_top
label tw_f851_up
chmap 29,13,10,.err.
waitmap 840,8,.err.
goto tw_top
label tw_f851_out
chmap 29,29,10,.err.
waitmap 4020,5,.err.
goto tw_f4020

; 2~11 楼：在楼梯那一边就上楼，否则走到出题人前面，打券、答题或猜拳。
; 从下面上来的落地点本身就是回下一层的传送格：先往安全的方向走开一格再走
label tw_tower
ifmap 840,tt_even
ifmap 842,tt_even
ifmap 844,tt_even
ifmap 846,tt_even
ifmap 848,tt_even
; 单数层：出题人 (18,19)，站 (18,20)；过关后在 (18,15)，楼梯 (18,13)
ifpos 15..21,12..17,tt_odd_up
ifpos 31..34,25..27,tt_odd_off
goto tt_odd_go
label tt_odd_off
walkpos 30,28
label tt_odd_go
walkpos 18,20
ifmap 847,tt_jan_odd
let tk_k=1
call tk_get
walkpos 18,20
goto tt_quiz
label tt_odd_up
chmap 18,13,10,.err.
goto tw_top
label tt_jan_odd
let tk_k=2
call tk_get
walkpos 18,20
goto tt_jan
; 双数层：出题人 (29,19)，站 (29,20)；过关后在 (29,15)，楼梯 (29,13)
label tt_even
ifpos 26..32,12..17,tt_even_up
ifpos 13..16,25..27,tt_even_off
goto tt_even_go
label tt_even_off
walkpos 15,25
walkpos 16,24
label tt_even_go
walkpos 29,20
ifmap 842,tt_jan_even
ifmap 844,tt_jan_even
let tk_k=1
call tk_get
walkpos 29,20
goto tt_quiz
label tt_even_up
chmap 29,13,10,.err.
goto tw_top
label tt_jan_even
let tk_k=2
call tk_get
walkpos 29,20
goto tt_jan

; 答题（2 楼答对会给道具交换卷，背包要有空位，不然不放行）
label tt_quiz
ifitem 空位,>=,1,tt_quiz_go
; 背包被多打的参加券塞满了：先丢掉猜拳的参加券（猜拳层要用时再打）
doffitem 猜拳的参加券
delay 800
ifitem 空位,<,1,bagfull3
label tt_quiz_go
talk 上
waitdlg *,0,5,.err.
button YES
delay 600
let qn=0
call quiz
delay 1500
goto tw_top

; 猜拳：出石头（对方随机）；平手再来，结果窗口按「确定」。赢了送到楼梯那边，输了掉回下一层
label tt_jan
talk 上
waitdlg *,0,5,.err.
button YES
delay 600
label tt_jan2
waitdlg *,0,5,tt_jan_end
ifdlg 剪刀石头布,tt_jan_go
ifdlg 平手再来,tt_jan_go
ifdlg VS,tt_jan_res
button OK
goto tt_jan_end
label tt_jan_go
button 3
delay 800
goto tt_jan2
label tt_jan_res
button OK
label tt_jan_end
delay 1500
goto tw_top

; 打参加券：tk_k=1 猜谜的参加票，tk_k=2 猜拳的参加券（在这一层原地遇敌打弟子，打到为止）
label tk_get
if tk_k,=,2,tk_jan
ifitem 猜谜的参加票,>=,1,tk_ret
goto tk_farm
label tk_jan
ifitem 猜拳的参加券,>=,1,tk_ret
label tk_farm
print 在这一层原地遇敌打弟子，拿参加券……
heal 60
let tk_n=0
set 自动清包,1
set 赶路逃跑,0
eo
label tk_loop
if tk_k,=,2,tk_l2
ifitem 猜谜的参加票,>=,1,tk_got
goto tk_tick
label tk_l2
ifitem 猜拳的参加券,>=,1,tk_got
label tk_tick
ifitem 空位,<,1,tk_full
eo
delay 300
inc tk_n
if tk_n,>,4000,.err.
goto tk_loop
label tk_got
stopeo
; 参加券到手就把自动清包改回去：后面的路上还有战斗（地下通道），别让它清掉背包里别的东西
set 自动清包,0
set 赶路逃跑,1
delay 1500
label tk_ret
return
label tk_full
stopeo
set 自动清包,0
set 赶路逃跑,1
print 背包满了，参加券掉不进来：请整理背包（或打开 ASSA 自动清包）后重新运行。
end

; 12 楼：姆罗伊给 100 级古瓜
label tw_850
ifpet 古瓜@100+,>=,1,mr_ok
ifpos 27..30,26..28,tw_850_off
goto tw_850_go
label tw_850_off
walkpos 28,25
label tw_850_go
; 塔里用剩的参加券到这里就没用了，丢掉腾出位子
doffitem 猜谜的参加票
doffitem 猜拳的参加券
delay 500
ifpet 空位,<,1,petfull
talk 姆罗伊
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 1000
ifpet 古瓜@100+,>=,1,mr_ok
print 姆罗伊没有交出古瓜：要 101 级以上、宠物栏要空 1 格，并且古瓜已交给欧司马；看对话内容后重新运行。
end
label mr_ok
print 领到 100 级古瓜了。接着去渔村大厅找厨师雅修买尼斯特产。
goto yx

; ================= 有 100 级古瓜、还没拿到千年枪铠：特产、伊吉欧、席巴恩 =================
label g_fam
ifpet 可交:古瓜,<,1,gua_busy
ifitem 尼斯特产,>=,1,g_ig
; 没有特产：可能还没买，也可能是下线丢了、而且已经比武过。先问伊吉欧，再到席巴恩那里试
print 身上没有尼斯特产，先看看比武和进洞做到哪了。
call go_eden
talk 伊吉欧
; 伊吉欧在这个阶段可能只在聊天栏说一句（没有窗口）：照样去席巴恩那里试
waitdlg *,0,6,g_nowin
ifdlg 拜托你啦,g_kb
dlgauto YES,4,none
label g_nowin
let kb_probe=1
goto kb_run
label g_kb
dlgauto YES,4,none
goto kb_run
; 席巴恩不放行：还没比武，就是还没买特产
label g_buy
let kb_probe=0
goto yx

; 厨师雅修：10 万石币买尼斯特产（下线会消失，丢了可以再买）
label yx
ifitem 尼斯特产,>=,1,g_ig
ifitem 空位,<,1,bagfull1
ifstone <,100000,nostone100k
call @hall_arrive
talk 雅修
waitdlg *,0,6,.err.
dlgauto YES,8,.err.
delay 1000
ifitem 尼斯特产,>=,1,g_ig
print 雅修没有卖特产：石币要 10 万以上、背包要有空位；看聊天栏提示后重新运行。
end

; 带特产和古瓜找伊吉欧第二次比武，再去席巴恩
label g_ig
ifpet 可交:古瓜,<,1,gua_busy
print 带着尼斯特产和 100 级古瓜去找伊吉欧第二次比武。
call go_eden
talk 伊吉欧
waitdlg *,0,6,g_ig_go
dlgauto YES,12,.err.
delay 800
label g_ig_go
let kb_probe=0
goto kb_run

; ================= 伊甸园地下通道 → 贫民窟 → 席巴恩 =================
label kb_run
call @clone_clr_ret
call go_kb
talk 席巴恩
waitdlg *,0,4,kb_rej
dlgauto YES,5,none
delay 2500
ifmap 7135,sis_here
ifmap 7133,eg_here
label kb_rej
if kb_probe,=,1,g_buy
print 席巴恩没有放行：要带着古瓜，并且伊吉欧第二次比武认输之后才能进（人物要 101 级以上）；看聊天栏提示后重新运行。
end

; ---------- 贫民洞窟：席思（头目战） ----------
label sis_here
let kb_probe=0
label sis_boss
call @boss_on
talk 席思
; 有「想见英嘉就要先通过我这关」的确认窗就点是，没有也不算错
dlgauto YES,3,none
; 战斗时间不算在等待里：打赢马上送进英嘉的房间，40 秒还在洞里就是打输了
waitmap 7133,40,sis_fail
call @boss_off
goto eg_here
label sis_fail
ifmap 7133,sis_won
call @boss_retry
ifmap 7135,sis_boss
print 没有打赢席思，被送回记录点了：回席巴恩重新进洞再打。
goto top
label sis_won
call @boss_off
goto eg_here

; ---------- 英嘉的房间：按英嘉的话判断是 101（给千年枪铠）、102（给戒指）还是 104 以后 ----------
label eg_here
let kb_probe=0
call @boss_off
talk 英嘉
waitdlg *,0,6,.err.
ifdlg 好好善用,eg_104
dlgauto YES,10,.err.
delay 1200
ifitem 千年枪铠,>=,1,arm_go
ifitem 地魔法戒指3,>=,1,rw_go
print 英嘉没有给东西：看对话内容和聊天栏提示（背包满了？）后重新运行。
end
label eg_104
dlgauto YES,4,none
goto rw_go

; ================= 千年枪铠交给汉斯（102：古瓜留在战士团），再回英嘉那里领戒指 =================
label arm_go
ifpet 古瓜@100+,<,1,gua_lost
ifpet 可交:古瓜,<,1,gua_busy
print 带着千年枪铠和 100 级古瓜回战士团交给汉斯。
call go_7129
call to_mid
talk 汉斯
waitdlg *,0,6,.err.
dlgauto YES,12,.err.
delay 1200
ifitem 千年枪铠,>=,1,arm_fail
print 汉斯收下千年枪铠，古瓜留在战士团了。回英嘉的房间领戒指。
goto kb_run
label arm_fail
print 汉斯没有收下千年枪铠：古瓜要在宠物栏里休息、人物要 101 级以上；看对话内容后重新运行。
end

; ================= 最后的奖励：汉斯给战士铠或卡尔夫给战士枪（二选一） =================
label rw_go
print 地魔法戒指3 到手了，回战士团领最后的奖励。
call go_7129
call to_mid
if 奖励,=,战士铠|铠|汉斯,rw_hans
if 奖励,=,战士枪|枪|卡尔夫,rw_carf
walkpos 34,18
waituser 二选一：和汉斯 (34,16) 对话领战士铠，或和卡尔夫 (35,21) 对话领战士枪。选好、对话框关掉后脚本会自己收尾。
goto rw_chk
label rw_hans
talk 汉斯
waitdlg *,0,6,.err.
dlgauto YES,10,.err.
goto rw_chk
label rw_carf
talk 卡尔夫
waitdlg *,0,6,.err.
dlgauto YES,10,.err.
label rw_chk
delay 2000
ifquest 小小战士大大志向,已完成,q_done
print 还没领到战士铠或战士枪：背包满了的话整理后重新运行，会接着领。
end

label q_done
print 小小战士大大志向已经完成了。
end

; ================= 走路用的子程序 =================
; 到战士团大厅 7129：地城 → 25,15 进 7105 → 26,26 进 7129（人在餐厅里就从门口出来）
label go_7129
ifmap 7129,g7_ret
ifmap 7130,g7_rest
ifmap 7131,g7_rest
ifmap 7105,g7_105
qwarp 7100,15,14
waitmap 7100,8,.err.
delay 600
chmap 25,15,25,.err.
waitmap 7105,10,.err.
delay 600
label g7_105
walkpos 13,28
chmap 26,26,25,.err.
waitmap 7129,10,.err.
delay 600
label g7_ret
return
label g7_rest
walkpos 10,6
chmap 10,3,25,.err.
waitmap 7129,10,.err.
delay 600
return
; 刚进 7129 的门口一带：沿路点走到汉斯、卡尔夫那一带
label to_mid
ifpos 0..8,14..24,tm_go
return
label tm_go
walkpos 14,17
walkpos 28,17
return
; 进战士团餐厅：从 7129 的 (32,29) 走进去。有素材交了的人进 7131，没有的进 7130
label go_rest
call go_7129
call to_mid
chmap 32,29,25,.err.
delay 800
return
; 伊甸园：传到 (147,154)（伊吉欧 (155,147) 就在旁边）
label go_eden
qwarp 7000,147,154
waitmap 7000,8,.err.
delay 600
return
; 到贫民窟里席巴恩 (33,5) 面前：伊甸园 (21,63) → 地下通道 → (6,3) → 贫民窟
label go_kb
ifmap 7134,kbw
ifmap 60040,kbt
call go_eden
walkpos 133,161
walkpos 119,164
walkpos 105,157
walkpos 91,146
walkpos 77,132
walkpos 63,119
walkpos 51,106
walkpos 49,92
walkpos 35,80
walkpos 24,66
chmap 21,63,25,.err.
waitmap 60040,10,.err.
delay 600
label kbt
walkpos 5,12
chmap 6,3,25,.err.
waitmap 7134,10,.err.
delay 600
label kbw
ifpos 33,6,4,kb_end
ifpos 29,6,5,kb_w4
ifpos 17,15,5,kb_w3
ifpos 21,29,5,kb_w2
walkpos 21,29
label kb_w2
walkpos 17,15
label kb_w3
walkpos 29,6
label kb_w4
walkpos 33,6
label kb_end
return

; ================= 提示用的出口 =================
label gua_busy
print 古瓜现在是出战或骑乘中：交宠、比武、进洞都要他在宠物栏里休息，请先在宠物栏改成休息再重新运行。
end
label gua_stored
print 宠物店（随身寄放）里寄放着古瓜：先取回宠物栏，再重新运行。
end
label gua_lost
print 身上没有 100 级古瓜：他可能在宠物店寄放着，先取回宠物栏再重新运行。
end
label low_lv
print 小小战士大大志向要人物 101 级以上，先练级再来。
end
label petfull
print 宠物栏没有空位（要空 1 格放古瓜）：把多余的宠物放进宠物店寄放后重新运行。
end
label bagfull1
print 背包没有空位：整理后重新运行，会接着做。
end
label bagfull3
print 背包空位不够（爬猜谜塔要空 3 格：入场卷、参加券、道具交换卷）：整理后重新运行，会接着做。
end
label nostone15
print 石币不够：买古瓜的素材要 1500 以上。
end
label nostone1k
print 石币不够：百人道场的柜台按等级×5 收费，要 1000 以上。
end
label nostone65
print 石币不够：入场卷 C 按等级×40 收费，要 6500 以上。
end
label nostone100k
print 石币不够：雅修的尼斯特产要 10 万石币。
end
label noticket
print 没买到入场卷 C：看对话内容和聊天栏提示后重新运行。
end
; 脚本结束（跑完、打输放弃、出错结束都算；手动按停止不算）：把脚本改过的 ASSA 开关恢复成开跑时的设定
label .end.
call @flags_restore
end
label .err.
print 走路、对话、传送或战斗没有按预期完成（传不去伊甸、地城的话，请看聊天栏的提示）：补给后原地重新运行，会按任务进度接着做。
end

; ---------- 猜谜塔的题库（取自【1.82支线】猜谜三兄弟）----------
${QUIZ_BLOCK}`,
  },
};
