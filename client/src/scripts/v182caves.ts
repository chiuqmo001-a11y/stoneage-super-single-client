// 1.82 四大洞窟「连做」：琉璃 → 深红 → 玄黄 → 碧青一路做完，奖励最后存进随身寄放。
// 不重抄四套脚本：每个洞窟用引擎的 runscript 跑 v182.ts 里现成的那一套（跑完回到这里），这里只管开跑前检查、顺序、跳过做过的、收尾存奖励。
// 原来的四套脚本不动，单独跑照旧。

export const SCRIPTS_182_CAVES: Record<string, string> = {
  "【1.82四大】四大洞窟连做（琉璃→深红→玄黄→碧青，做过的跳过，奖励存进随身寄放）": `; 四大洞窟连做：琉璃洞窟 → 深红洞窟 → 玄黄洞窟 → 碧青的洞窟（碧青要前三个做完其中一个才接得到，所以排最后），做完把四样奖励存进随身寄放。
; 每个洞窟都是现成的那一套脚本（runscript 跑它，跑完回到这里）：每个开始前看任务日志，做完的说一句「已经做过，跳过」直接做下一个；
;   哪一个中途停下（打不过、超时、缺东西）这里不往下做，说明停在哪；重新运行会照任务日志从没做完的那个接着做，做完的不重做。
; 开跑前检查，有一项不过就一次说清缺什么、什么都不做：
;   1. 成人礼做完了（四个洞窟的前置，scriptmeta 的 TASK_META）。
;   2. 人物等级：没做过的洞窟里最高的那个——琉璃、深红、碧青 65 级，玄黄 70 级（四套脚本各自的检查）。
;   3. 道具栏空位：任务中途的道具和奖励最多同时占多少格，没做过的洞窟依次累计。奖励最后才存，所以会一直留在道具栏里：
;        琉璃  中途 2 格（拉鲁的项链 2699、雅哈奴的日记 2698），交给女神后收走，换 1 格奖励
;        深红  中途 1 格（不死鸟的羽毛 2706），交给伊拉后收走，换 1 格奖励
;        玄黄  中途 1 格（风的竖琴 2736），交给威尔后收走，换 1 格奖励
;        碧青  中途 2 格（深蓝色石头 2767、群青的水 2768），交给女神后收走，换 1 格奖励
;      四个都要做时逐个累计（已留在身上的奖励 + 这个洞窟中途的道具）：琉璃 0+2、深红 1+1、玄黄 2+1、碧青 3+2，最多同时占 5 格；
;      做过的洞窟不算（它的奖励若在道具栏里，已经算在现在的空位里了）。
;   4. 随身寄放：道具寄放放得下全部奖励（这次要做的每个洞窟 1 件，加上道具栏里已有的奖励），每件收 50 石币，石币要够。
;      四个任务都没有宠物奖励（gamedata 事件档只有 GetItem），所以不查宠物栏和宠物寄放。
; 四个奖励（照 gamedata/npc 的原版事件档，物品资料 gamedata/item/itemset6.txt）：
;   琉璃洞窟  大地的羁绊[地]    2701  女神蒂亚特（jaruga/event/ruri01）
;   深红洞窟  火的羽毛饰品[火]  2707  伊拉（giiru/event/sink/sink02）
;   玄黄洞窟  风的锁 [风]       2735  威尔（sainasu/event/genou_1）
;   碧青洞窟  水的戒指[水]      2770  女神艾妮基（jaruga/event/hekisei01）
;   都是饰品，直接放进道具栏、不会自动穿上；每个洞窟另外加人物魅力 1（不是道具）。
; 收尾：四个都完成后，把这四样存进随身寄放（itemstore：只存点名的，同名的整批存，不记进 unstashbag 的清单；身上穿着的不碰）。
; 去漆黑洞窟：16F、21F 的两个守门人和人物转生只看任务记录（ENDEV 39 / 40 / 42 / 46），不看身上的东西；
;   16F 考古家换精灵王之弓（漆黑洞窟任务，事件 53）要这四样在道具栏里（装备着不算），所以那之前要从随身寄放取出来。
let bad=0
print 四大洞窟连做：先检查，不够就停下说清楚，什么都不做。
; ---- 1. 成人礼 ----
ifquest 成人礼,已完成,adult_ok
print 还没完成「成人礼」：四个洞窟的守门人和任务人都要先完成成人礼。
inc bad,1
label adult_ok
; ---- 哪几个已经做过（1 = 做过）----
let d1=1
ifquest 琉璃洞窟,已完成,d1_ok
let d1=0
label d1_ok
let d2=1
ifquest 深红洞窟,已完成,d2_ok
let d2=0
label d2_ok
let d3=1
ifquest 玄黄洞窟,已完成,d3_ok
let d3=0
label d3_ok
let d4=1
ifquest 碧青的洞窟,已完成,d4_ok
let d4=0
label d4_ok
; ---- 2. 人物等级：没做过的洞窟里要求最高的 ----
let need_lv=0
if d1,=,1,lv_a
let need_lv=65
label lv_a
if d2,=,1,lv_b
let need_lv=65
label lv_b
if d4,=,1,lv_c
let need_lv=65
label lv_c
if d3,=,1,lv_d
let need_lv=70
label lv_d
; 玄黄：宠物栏里带着「布鲁顿」时威尔只说御风恐龙那一段、不派任务（原版事件档的条件顺序），连做会停在玄黄。没做过玄黄就先查
if d3,=,1,bld_ok
ifpet 布鲁顿,<,1,bld_ok
print 宠物栏里有「布鲁顿」：带着它，玄黄洞窟的威尔不会派任务。请先把它存进随身寄放（ESC）再运行。
inc bad,1
label bld_ok
check 人物等级,>=,need_lv,lv_ok
print 等级不够：没做过的洞窟里最高要 {need_lv} 级（琉璃、深红、碧青 65 级，玄黄 70 级）。
inc bad,1
label lv_ok
; ---- 3. 道具栏空位：need = 一路上最多同时占的格数，cum = 已经留在身上的奖励格数 ----
let need=0
let cum=0
if d1,=,1,bag_a2
let t=cum+2
if t,<=,need,bag_a1
let need=t
label bag_a1
inc cum,1
label bag_a2
if d2,=,1,bag_b2
let t=cum+1
if t,<=,need,bag_b1
let need=t
label bag_b1
inc cum,1
label bag_b2
if d3,=,1,bag_c2
let t=cum+1
if t,<=,need,bag_c1
let need=t
label bag_c1
inc cum,1
label bag_c2
if d4,=,1,bag_d2
let t=cum+2
if t,<=,need,bag_d1
let need=t
label bag_d1
inc cum,1
label bag_d2
itemvar free,空位
if free,>=,need,bag_ok
print 道具栏空位不够：这次一路上最多同时占 {need} 格，现在只有 {free} 格空着。请把不用的东西存进随身寄放（ESC）后再运行。
inc bad,1
label bag_ok
; ---- 4. 随身寄放与石币：要存的件数 = 这次要做的洞窟各 1 件 + 道具栏里已有的奖励 ----
itemvar h1,=大地的羁绊[地]
itemvar h2,=火的羽毛饰品[火]
itemvar h3,=风的锁 [风]
itemvar h4,=水的戒指[水]
let store_n=0
inc store_n,h1
inc store_n,h2
inc store_n,h3
inc store_n,h4
if d1,=,1,sn_a
inc store_n,1
label sn_a
if d2,=,1,sn_b
inc store_n,1
label sn_b
if d3,=,1,sn_c
inc store_n,1
label sn_c
if d4,=,1,sn_d
inc store_n,1
label sn_d
if store_n,=,0,pool_ok
poolinfo
if pool_items,>=,0,pool_got
print 没能问到随身寄放现在存了多少（服务端没回话），请稍后再运行。
inc bad,1
goto pool_ok
label pool_got
let pool_free=pool_items_max-pool_items
if pool_free,>=,store_n,pool_ok
print 随身寄放放不下：道具寄放 {pool_items}/{pool_items_max} 件，只剩 {pool_free} 个空位，奖励要存 {store_n} 件。请先取回或丢掉一些再运行。
inc bad,1
label pool_ok
let fee=store_n*50
check 石币,>=,fee,fee_ok
print 石币不够：存 {store_n} 件奖励，每件寄放费 50 石币，共 {fee}。
inc bad,1
label fee_ok
if bad,=,0,go
print 上面有 {bad} 项没过：这次什么都没有做。整理好后重新运行就行。
end

label go
print 检查都过了：做过的跳过，没做过的依次做。
; ---- 第 1 个：琉璃洞窟 ----
ifquest 琉璃洞窟,已完成,c1_skip
print ===== 琉璃洞窟 =====
runscript 琉璃洞窟·大地的羁绊
ifquest 琉璃洞窟,已完成,c1_ok
let who=琉璃洞窟
goto stopped
label c1_ok
let s1=这次做完的
goto c2
label c1_skip
print 琉璃洞窟已经做过，跳过。
let s1=已经做过，跳过
; ---- 第 2 个：深红洞窟 ----
label c2
ifquest 深红洞窟,已完成,c2_skip
print ===== 深红洞窟 =====
runscript 深红洞窟·火的羽毛饰品
ifquest 深红洞窟,已完成,c2_ok
let who=深红洞窟
goto stopped
label c2_ok
let s2=这次做完的
goto c3
label c2_skip
print 深红洞窟已经做过，跳过。
let s2=已经做过，跳过
; ---- 第 3 个：玄黄洞窟 ----
label c3
ifquest 玄黄洞窟,已完成,c3_skip
print ===== 玄黄洞窟 =====
runscript 玄黄洞窟·风之竖琴
ifquest 玄黄洞窟,已完成,c3_ok
let who=玄黄洞窟
goto stopped
label c3_ok
let s3=这次做完的
goto c4
label c3_skip
print 玄黄洞窟已经做过，跳过。
let s3=已经做过，跳过
; ---- 第 4 个：碧青的洞窟（要前三个做完其中一个） ----
label c4
ifquest 碧青的洞窟,已完成,c4_skip
print ===== 碧青的洞窟 =====
runscript 碧青的洞窟·水的戒指
ifquest 碧青的洞窟,已完成,c4_ok
let who=碧青的洞窟
goto stopped
label c4_ok
let s4=这次做完的
goto finish
label c4_skip
print 碧青的洞窟已经做过，跳过。
let s4=已经做过，跳过

; ---- 收尾：奖励存进随身寄放 ----
label finish
print 四个洞窟都完成了。把奖励存进随身寄放（每件 50 石币）……
itemvar p1,=大地的羁绊[地]
itemvar p2,=火的羽毛饰品[火]
itemvar p3,=风的锁 [风]
itemvar p4,=水的戒指[水]
itemstore =大地的羁绊[地]|=火的羽毛饰品[火]|=风的锁 [风]|=水的戒指[水]
delay 1500
itemvar q1,=大地的羁绊[地]
itemvar q2,=火的羽毛饰品[火]
itemvar q3,=风的锁 [风]
itemvar q4,=水的戒指[水]
let left=0
inc left,q1
inc left,q2
inc left,q3
inc left,q4
let r1=不在道具栏里（本来就在寄放里，或穿在身上，没有动）
if p1,<,1,r1_end
let r1=已存进随身寄放
if q1,<,1,r1_end
let r1=没存进去，还在道具栏里
label r1_end
let r2=不在道具栏里（本来就在寄放里，或穿在身上，没有动）
if p2,<,1,r2_end
let r2=已存进随身寄放
if q2,<,1,r2_end
let r2=没存进去，还在道具栏里
label r2_end
let r3=不在道具栏里（本来就在寄放里，或穿在身上，没有动）
if p3,<,1,r3_end
let r3=已存进随身寄放
if q3,<,1,r3_end
let r3=没存进去，还在道具栏里
label r3_end
let r4=不在道具栏里（本来就在寄放里，或穿在身上，没有动）
if p4,<,1,r4_end
let r4=已存进随身寄放
if q4,<,1,r4_end
let r4=没存进去，还在道具栏里
label r4_end
print ======== 四大洞窟连做：总结 ========
print 琉璃洞窟：{s1}
print 深红洞窟：{s2}
print 玄黄洞窟：{s3}
print 碧青的洞窟：{s4}
print 大地的羁绊[地]：{r1}（存之前道具栏里 {p1} 件）
print 火的羽毛饰品[火]：{r2}（存之前道具栏里 {p2} 件）
print 风的锁 [风]：{r3}（存之前道具栏里 {p3} 件）
print 水的戒指[水]：{r4}（存之前道具栏里 {p4} 件）
if left,<,1,no_left
print 有 {left} 件没存进去，还在道具栏里：多半是寄放满了或石币不够。腾出位置后重新运行，会只做存放。
label no_left
print 提醒：去漆黑洞窟 16 楼找考古家换精灵王之弓之前，要先从随身寄放（ESC）把这四样取回道具栏，考古家只认道具栏里的、装备着不算。进漆黑洞窟的两个守门人和人物转生看任务记录，不用取。
beep
end

label stopped
print 停在「{who}」：它没有做完（停下的原因在上面）。
print 做完的洞窟不会重做；排除问题后重新运行，会从没做完的那个接着做，奖励到四个都做完才存进随身寄放。
end
label .err.
print [异常] 连做脚本出了错，请看上面的提示；重新运行会照任务日志接着做。
end
`,
};
