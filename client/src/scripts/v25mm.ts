// 内置任务脚本：2.5 精灵王任务里「玛蕾菲雅·一条龙」（拿到玛蕾菲雅之后、宠物转生之前：喂满、练到 79 级、十四处风景、改名满石79玛蕾菲雅）
// 只有这一套（2026-11-29 清单整理：一键喂满、打地 / 水 / 火 / 风灵石、灵石项链与喂食、练级与恢复记忆这几套已删，一条龙全包）。
// 考据依据、数字出处、设计理由写在 reports/marathon_tools/logs/impl_mm7_1128.md、impl_mm9_1129.md（每一条都带出处；
// 四种灵兽的遇敌区 / 遇敌组 / 敌人编号、十四处风景她说的关键字等原始资料以前也记在这里的表里，现在只在那两份报告里）。
// 脚本文字由下面几个函数拼出来（四个洞窟的打灵石块只差洞窟、楼层、灵兽名；十四个风景关口、八个练级点是表），所以这个档没有一大段一大段重复的脚本。
// 脚本文字里不要出现反引号和 ${（和别的脚本档一样）。
// 守门：这个档怎么整理都不能让脚本文字变一个字（一条龙是实机验过的，文字不变 = 行为不变）；要改脚本文字就要重新实机测。

/** 打灵石的四个洞窟：祖母取灵石的顺序（NPC 资料 event69_7）也是这个顺序：地、水、火、风 */
interface StoneCave {
  el: string;       // 地 / 水 / 火 / 风
  cave: string;     // 洞窟名
  floorName: string; // 洞里第一层在游戏里的叫法（/where 实测：琉璃的洞窟1楼、碧青 / 深红 / 玄黄的洞窟地下1楼）
  floor: number;    // 洞里第一层的楼层号
  x: number; y: number; // 快捷传送落点（整层都是遇敌区）
  lv: number;       // 守人 / 快捷传送的等级门槛
  beast: string;    // 战斗里的名字
  stone: string;    // 灵石名
  neck: string;     // 灵石项链名
  main: string;     // 加的成长项
  side: string;     // 另一项（还好 / 普通档会扣）
}

const CAVES: StoneCave[] = [
  { el: "地", cave: "琉璃洞窟", floorName: "1楼", floor: 21001, x: 5, y: 5, lv: 65, beast: "地灵兽", stone: "地灵石", neck: "地灵项链", main: "耐", side: "腕" },
  { el: "水", cave: "碧青洞窟", floorName: "地下1楼", floor: 21201, x: 61, y: 47, lv: 65, beast: "水灵兽", stone: "水灵石", neck: "水灵项链", main: "体", side: "敏" },
  { el: "火", cave: "深红洞窟", floorName: "地下1楼", floor: 30001, x: 26, y: 15, lv: 65, beast: "火灵兽", stone: "火灵石", neck: "火灵项链", main: "腕", side: "耐" },
  { el: "风", cave: "玄黄洞窟", floorName: "地下1楼", floor: 11201, x: 29, y: 75, lv: 70, beast: "风灵兽", stone: "风灵石", neck: "风灵项链", main: "敏", side: "体" },
];

/** 十四处回忆（npc/pettalk/ptalk01.arg 的 EVENTRUN，quickwarp.ts「玛蕾菲雅恢复记忆」同一份坐标）：等级到上限 → 楼层 → 成功时她说的话里的关键字 */
const MEMORY_SPOTS: { lv: number; to: number; floor: number; x: number; y: number; name: string }[] = [
  { lv: 10, to: 15, floor: 1000, x: 60, y: 97, name: "萨姆吉尔村" },
  { lv: 15, to: 20, floor: 1400, x: 75, y: 109, name: "卡坦村" },
  { lv: 20, to: 25, floor: 1200, x: 60, y: 47, name: "柯尔克村" },
  { lv: 25, to: 30, floor: 5542, x: 30, y: 16, name: "爱丽考古队驻地" },
  { lv: 30, to: 35, floor: 4000, x: 71, y: 58, name: "卡鲁它那村" },
  { lv: 35, to: 40, floor: 20301, x: 18, y: 10, name: "拉多拉的回廊" },
  { lv: 40, to: 45, floor: 3300, x: 69, y: 48, name: "乌鲁力村" },
  { lv: 45, to: 50, floor: 21201, x: 59, y: 56, name: "碧青洞窟地下1楼" },
  { lv: 50, to: 55, floor: 20105, x: 28, y: 34, name: "森林洞窟山顶" },
  { lv: 55, to: 60, floor: 6000, x: 40, y: 76, name: "奇努伊村" },
  { lv: 60, to: 65, floor: 31901, x: 37, y: 32, name: "吉鲁采石场1F" },
  { lv: 65, to: 70, floor: 30703, x: 14, y: 47, name: "岩石高原北洞窟" },
  { lv: 70, to: 75, floor: 31201, x: 23, y: 42, name: "没落的矿坑1F" },
  { lv: 75, to: 79, floor: 40, x: 6, y: 6, name: "奇努伊关卡" },
];

/**
 * 练级点（quickwarp.ts「分级练级」里现成的）：lo 是用这个点的玛蕾菲雅等级下限（到下一个点的 lo 就换点）。
 * 挑的原则：敌人比她低 5~15 级、宁可经验折一点也不让她挨打（本机经验 20 倍，打到 Lv40 以后一场就是好几万，折到一半也够；
 * 敌人比她低 5 级以内经验全拿，差 10 级拿 2/3，差 15 级拿 1/3——battle.KillExp）。第一次整链实跑时 61~65 级在 Lv55~57 的采石场被打倒过
 * （成长率一次掉 15），所以 53 级以上都往低挑。
 */
const GRIND_SPOTS: { id: string; lo: number; floor: number; x: number; y: number; name: string; foe: string }[] = [
  // 1~3 级从最弱的地方起步（2026-11-29 mm9 查实：满石玛蕾菲雅 1 级只有 37 点血、防 6，Lv4~6 的敌人一下最多掉 9~11 点；Lv1~3 的昆依、凯比特攻只有 8，一下最多掉 6 / 3 / 1 点）：
  //   新手区另一块（遇敌区 21，一场最多 2 只，只有普通攻击和防御）；4 级起防 15，Lv4~6 的敌人一下只掉 1 点
  { id: "z", lo: 1, floor: 100, x: 600, y: 420, name: "萨伊那斯新手区（弱的一块）", foe: "Lv1~3 昆依、凯比特" },
  { id: "a", lo: 4, floor: 100, x: 470, y: 340, name: "萨伊那斯新手区", foe: "Lv3~6 昆依、凯比特、龟" },
  { id: "b", lo: 10, floor: 11001, x: 23, y: 30, name: "柯奥山小洞窟1F", foe: "Lv10~13" },
  { id: "c", lo: 18, floor: 10001, x: 21, y: 21, name: "阿布洞窟B1", foe: "Lv20~22" },
  { id: "d", lo: 30, floor: 10006, x: 25, y: 50, name: "阿布洞窟B6", foe: "Lv28~30" },
  { id: "e", lo: 40, floor: 31401, x: 48, y: 30, name: "奇努伊海主人区", foe: "Lv38~40" },
  { id: "f", lo: 55, floor: 300, x: 134, y: 50, name: "吉鲁北玛摩那斯区", foe: "Lv48~50" },
  { id: "g", lo: 66, floor: 31901, x: 35, y: 35, name: "吉鲁采石场1F", foe: "Lv55~57 恩摩摩" },
  { id: "h", lo: 74, floor: 21013, x: 20, y: 21, name: "琉璃13F", foe: "Lv65~66" },
];

/** 宠物栏的五个格位；「喂满几只」最多记十只（总结、一条龙的 r1l.. 变量用） */
const SLOTS = [1, 2, 3, 4, 5];
const DONE_NUMS = Array.from({ length: 10 }, (_, i) => i + 1);

/**
 * 放玛蕾菲雅出来说话 / 收回宠物栏的两个子程序（去风景处对话用）。
 * 一条龙要在好几只里指定一只，所以按格位 ms 认人：放出来后 ms 那格是空的，
 * 收回时她会回到第一个空格，所以收回前先记下第一个空格 pfs，收回后 ms 改成 pfs。
 */
const MM_TALK = `; 放她出来说话：先补满血，再用项链溜出来、面向她说话，停在对话窗口打开
label mm_talk
chpet ms,1
delay 800
heal 100
; 说话时她和人物的血都要在 51% 以上，不然她说的是别的话（BOTH 那几段），上限不会提高；补不上血就停下说清楚，不白跑
check 战宠血%,<,60,mm_nohp
check 人物血%,<,60,mm_nohp
useitem =项链,ms
delay 1500
petvar lv,玛蕾菲雅#ms,等级
if lv,>,0,mm_out_fail
talk 宠:玛蕾菲雅
waitdlg *,0,6,mm_nodlg
return
label mm_nohp
stopeo
print 补不上血：玛蕾菲雅或你的血还不到六成（背包里的肉战后都吃掉了还不够，补血精灵的气也不够）。对她说话时血要在 51% 以上，不然她说的是别的话、上限不会提高。带好补血精灵、够用的补气的东西再重跑，原地重跑会接着做。
end
label mm_out_fail
print 没能把玛蕾菲雅放出来（还在宠物栏里）：项链只带得动 80 级以下的宠物；已经放出一只的要先收回；战斗中、骑乘中也放不出来。看看聊天栏再重跑。
end
label mm_nodlg
call mm_back
print 对着玛蕾菲雅说话没有出现对话（要面对她、离她一格）：原地重跑会再试。
end
; 关掉对话、把她收回宠物栏（右键点她 = pickup）
label mm_back
dlgauto YES,3,none
delay 500
petvar pfs,空位,栏位
pickup
delay 1200
petvar lv,玛蕾菲雅#pfs,等级
if lv,>,0,mm_back_ok
pickup
delay 1200
petvar lv,玛蕾菲雅#pfs,等级
if lv,>,0,mm_back_ok
print 没能把玛蕾菲雅收回宠物栏：右键点她收回（宠物栏要有空位），收好再重跑。
end
label mm_back_ok
let ms=pfs
return`;

/** 玛蕾菲雅血不到七成就先补（练级时用；只看出战宠，不认名字） */
const MM_HP_GUARD = `; 玛蕾菲雅血不到七成就先补（补到六成以上才接着打，补不上就停，不让她再挨打）；人物血少由 ASSA 战后补血 / 战斗里的智能补血管
label mm_hp_guard
check 战宠血%,>=,70,mhg_ret
stopeo
print 玛蕾菲雅血不到七成了：先补血，再接着打。
heal 95
delay 1000
check 战宠血%,>=,60,mhg_ret
print 补不上血（背包里的肉战后都吃掉了还不够，补血精灵的气也不够）：再打她会倒下，先停下来。带好补血精灵、够用的补气的东西再重跑，会接着练。
beep
end
label mhg_ret
return`;

// ---------------------------------------------------------------------------------------------------------------------
// 阶段一与补石共用的几大段：打灵石 → 回渔村镶项链 → 验品质 → 喂 / 丢 → 喂满改名（用户 2026-11-29）
// ---------------------------------------------------------------------------------------------------------------------

/** 打灵石的一趟（一个洞窟一块）：打到背包装满就回渔村，接着镶项链（落到主循环的 loop） */
function farmBlock(c: StoneCave, i: number): string {
  const k = `fm${i}`;
  return `; ---------- 打${c.stone}：${c.cave}${c.floorName}（楼层 ${c.floor}）原地遇敌打「${c.beast}」，背包快满就回渔村 ----------
label ${k}
check 人物等级,<,${c.lv},${k}_lowlv
ifitem 空位,<=,留格,bagfull
print 去${c.cave}${c.floorName}打${c.beast}，要${c.stone}：打到背包快满就回渔村（几分钟到十几分钟）。
let nf=0
lostreset
call set_fighter
qwarp ${c.floor},${c.x},${c.y}
waitmap ${c.floor},20,${k}_gate
delay 800
; 自动清包、丢非血肉开头就开好了（脚本开头一次），不在每一趟重新设一遍（丢非血肉每次打开都会马上丢一次肉）
set 赶路逃跑,0
set 宠物防御,1
; 练级阶段设的「敌人上限」「她残血防御」「她血线停遇敌」「人物防御」在打灵石时一律清掉（敌人上限练级时已经是 0，这里保险）：
; 打灵石就是组队一直打，不逃跑（以前练级设过「多了逃」，61 级补石遇到三四只灵兽就逃跑、解散分身队，用户 2026-11-29 实测）
set 敌人上限,0
set 宠物残血防御,0
set 宠物血线停遇敌,0
set 人物防御,0
if 分身,=,是|1,${k}_clone
call @boss_solo
set 只打,${c.beast}
goto ${k}_go
label ${k}_clone
call @boss_on
label ${k}_go
; 这一趟打到几颗算装满：背包里现有的 + 空着的格子 − 留格。到数了服务端在那一场收场时就关原地遇敌（set 够数停遇敌）：
; 脚本在战斗中不跑，两场之间只隔一两秒，等脚本自己数到要多打两三场（用户 2026-11-29 实测）
itemvar want,=${c.stone}
itemvar fs,空位
let want=want+fs
let want=want-留格
set 够数停遇敌,${c.stone},want
eo
label ${k}_tick
ifmap ${c.floor},${k}_in
goto lost
label ${k}_in
check 战败次数,>=,2,farm_dead
ifitem =项链,<,1,neck_lost
ifitem =${c.stone},>=,want,${k}_done
ifitem 空位,>,留格,${k}_room
; 背包看起来快满了：先停遇敌、等这一场打完，肉处理掉（吃掉或清掉）之后再数一次空位；
; 不等的话，刚掉进背包、还没来得及处理的肉会被当成满包，带着一堆肉、几颗灵石就回村（用户 2026-11-29 实测）
stopeo
let cw=0
label ${k}_capw
iffight ${k}_capd
delay 1500
iffight ${k}_capd
ifitem 空位,<=,留格,${k}_done
goto ${k}_eo
label ${k}_capd
; 等这一场打完：最多等 5 分钟，战斗一直不结束就停下说明，不无限等
inc cw
if cw,>,600,farm_long
delay 500
goto ${k}_capw
label ${k}_room
if 分身,!=,是|1,${k}_solo
check 队伍人数,>=,3,${k}_solo
; 分身队被打散了（逃跑会解散）：停下来重新叫齐，再接着打
stopeo
call @boss_on
label ${k}_solo
check 原地遇敌,=,1,${k}_eo
; 被停掉了（耐久力低于两成、出战宠倒下）：就地补血再重新开原地遇敌
heal 80
delay 800
check 人物血%,>=,35,${k}_eo
stopeo
print 补不上血（背包里的肉战后都吃掉了还不够，补血精灵的气也不够）：人物血太少，再打会倒下。带好补血精灵、够用的补气的东西再重跑，会接着做。
beep
end
label ${k}_eo
eo
delay 1500
inc nf
if nf,>,2200,farm_long
goto ${k}_tick
label ${k}_done
let dead_n=0
stopeo
set 够数停遇敌,0
set 赶路逃跑,1
; 分身队不收：回渔村镶项链、验品质的时候带着她们，下一趟接着打（以前每趟回村都收回、下一趟又叫一遍）；脚本结束、去练级时才收回
qwarp 2000,49,48
waitmap 2000,20,.err.
delay 600
ifitem =${c.stone},<,1,no_got
print ${c.stone}打到了：去找愿藏的祖母镶项链。
goto loop
label ${k}_lowlv
print 要 ${c.lv} 级以上才进得了${c.cave}（快捷传送和守人一样的资格）：练到 ${c.lv} 级再来。
end
label ${k}_gate
print 快捷传送没进得去${c.cave}：${c.lv} 级以上、做完成人礼才行；资格够的话看看聊天栏提示再重跑。
end`;
}

/**
 * 喂不喂：a = 本项离 50 还差几点，b = 对项（这种项链会扣的那一项）离 50 还差几点；q：1 很好 2 还好 4 普通 5 稍差 / 很差 / 认不出。
 *   很好（本项 +2）：a ≥ 1 就喂；
 *   还好（本项 +2、对项 −1）：a ≥ 3 喂；a = 2 时只有 b ≥ 1 才喂（对项本来就满的话丢掉，等「很好」）；a = 1 时只有 b 是奇数才喂；
 *   普通（本项 +1、对项 −1）：只有 a = 1 且 b 是奇数才喂；其余丢；稍差、很差：丢。
 * a = 1 且 b 是奇数：两项各差奇数点时，「很好」一次加 2 点会各浪费一点、还要多跑一个洞；这时用一条「还好」或「普通」把本项补满、对项变成差偶数点，后面一条「很好」就能收尾。
 *   这一步合计不增不减，是唯一不让合计增加的情形；喂完是「本项满、对项差偶数」，下一步被接受的项链一定让合计增加，所以一定收敛到四项全 50。
 * 要先有 mv（本项现在的数）、ov（对项现在的数）、q；feed / disc 是喂 / 丢跳去的标签，full 是「本项已经 50」跳去的标签。
 */
function feedRule(feed: string, disc: string, full: string): string {
  return `label judge
if q,>,4,${disc}
if mv,>=,50,${full}
let ga=50-mv
let gb=50-ov
let gh=gb/2
let gq=gh*2
let gm=gb-gq
if q,=,1,${feed}
if q,=,4,jd_norm
if ga,>=,3,${feed}
if ga,=,2,jd_a2
if gm,=,1,${feed}
goto ${disc}
label jd_a2
if gb,>=,1,${feed}
goto ${disc}
label jd_norm
if ga,>,1,${disc}
if gm,=,1,${feed}
goto ${disc}`;
}

/** 开跑时记下：有没有宠物在骑（had_ride）、哪一格的非玛蕾菲雅在出战（ob，没有是 0）；记在浏览器里（手动点停止不跑结尾，重跑时靠它才知道最后该换回谁） */
function petRecordBlock(): string {
  return `; 开跑时有没有宠物在骑、哪一格在出战（出战的玛蕾菲雅不算：那是上一次手动停掉时留下的）
${SLOTS.map((n) => `petvar rd,#${n},骑乘\nif rd,<,1,hr${n}\nlet had_ride=1\nlabel hr${n}\npetvar bt,#${n},出战\nif bt,<,1,hb${n}\npetvar x,玛蕾菲雅#${n},等级\nif x,>,0,hb${n}\nlet ob=${n}\nlabel hb${n}`).join("\n")}
; 手动点停止不会跑结尾（.end.）：上一次停下时她还在出战、骑乘状态也可能被脚本动过。这一次开跑时宠物栏里没有别的出战宠，就用上一次记下的；有，就以现在的为准、重新记下
if ob,>,0,ob_save
memoget fight_ob,m_ob
if m_ob,<,1,ob_done
memoget fight_ride,m_rd
let ob=m_ob
if m_rd,>=,0,ob_rd
goto ob_done
label ob_rd
let had_ride=m_rd
goto ob_done
label ob_save
memoset fight_ob,ob
memoset fight_ride,had_ride
label ob_done
; 外挂的「满级自动换宠」：每场战后会把满级的战宠换成「没到目标等级」的下一只（正好是 1 级的玛蕾菲雅），脚本在跑时关掉，结束恢复成原来的
; （原来开没开记在浏览器里：手动点停止不跑结尾，重跑时靠它才知道原来是开的；外挂自己也会在脚本停下时把它改回开跑前的值，两边不冲突）
memoget fight_rot,m_rot
if m_rot,>=,0,rot_have
let rot_was=0
check 自动换宠,=,0,rot_save
let rot_was=1
goto rot_save
label rot_have
let rot_was=m_rot
label rot_save
memoset fight_rot,rot_was
set 自动换宠,0`;
}

/** 结束时恢复宠物状态：开跑时没骑着的，让脚本骑上的宠物下来；所有出战的都休息；开跑前出战的那一只换回来（开跑前没有出战宠的就是没有） */
function petRestoreBlock(): string {
  return `if had_ride,>,0,end_fl
${SLOTS.map((n) => `petvar rd,#${n},骑乘\nif rd,<,1,dm${n}\nchpet ${n},0\ndelay 600\nlabel dm${n}`).join("\n")}
label end_fl
${SLOTS.map((n) => `petvar bt,#${n},出战\nif bt,<,1,eb${n}\nchpet ${n},0\ndelay 600\nlabel eb${n}`).join("\n")}
if ob,<,1,end_ob
chpet ob,1
delay 600
label end_ob
memoset fight_ob,0
memoset fight_ride,-1
memoset fight_rot,-1
if rot_was,<,1,rot_ret
set 自动换宠,1
label rot_ret`;
}

/**
 * 去愿藏的祖母 / 祖父那里说话前：已经在渔村（2000）、离他们够近（快捷传送的落点 49,48 就在两人中间，talk 自己会走过去）就直接说话，不传送；
 * 不在渔村、或离得远，才传送一次。以前每镶一条、每验一条都重新 /qwarp 一次，人明明就站在他们旁边（用户 2026-11-29 实跑提的）。
 */
function toVillageBlock(): string {
  return `label to_vil
ifmap 2000,tv_chk
goto tv_warp
label tv_chk
ifpos 49,48,5,tv_ret
label tv_warp
qwarp 2000,49,48
waitmap 2000,20,.err.
delay 600
label tv_ret
return`;
}

/** 每趟去打灵石前（一条龙的喂满阶段与补石节点都走这里）：宠物栏里所有的玛蕾菲雅休息；没有任何别的宠物在出战，就把「不是玛蕾菲雅、不是骑乘中、血大于 1」里等级最高的那只设成出战（打灵石时战斗里要有用户自己的战宠） */
function setFighterBlock(): string {
  const rest = SLOTS.map((n) => `petvar sfy,玛蕾菲雅#${n},出战\nif sfy,<,1,sfr${n}\nchpet ${n},0\ndelay 600\nlabel sfr${n}`).join("\n");
  const has = SLOTS.map((n) => `petvar sfx,#${n},出战\nif sfx,<,1,sfh${n}\npetvar sfy,玛蕾菲雅#${n},等级\nif sfy,>,0,sfh${n}\nreturn\nlabel sfh${n}`).join("\n");
  const pick = SLOTS.map((n) => `petvar sfx,#${n},等级\nif sfx,<,1,sfp${n}\npetvar sfy,玛蕾菲雅#${n},等级\nif sfy,>,0,sfp${n}\npetvar sfy,#${n},骑乘\nif sfy,>,0,sfp${n}\npetvar sfy,#${n},血\nif sfy,<,2,sfp${n}\nif sfx,<=,fbl,sfp${n}\nlet fbl=sfx\nlet fb=${n}\nlabel sfp${n}`).join("\n");
  return `label set_fighter
${rest}
${has}
let fb=0
let fbl=0
${pick}
if fb,<,1,sf_none
chpet fb,1
delay 600
return
label sf_none
print 宠物栏里没有能出战的战宠（不是玛蕾菲雅、不是骑乘中、血大于 1 的）：照样去打。
return`;
}

/** 喂满阶段的各种小表（地水火风的顺序、读数变量、销毁、跨只续喂、挑哪种、打灵石块……） */
interface FeedParts { stash: string; usable: string; pf: string; goFarm: string; farms: string; typeOf: string; typeBlocks: string; kills: string; handoffs: string; neckHandoff: string; backEarly: string; rec: string; recBlocks: string; rest: string }

function feedParts(): FeedParts {
  // 祖母取灵石的顺序（event69_7）：地、水、火、风。地 = 耐（v3）、水 = 体（v1）、火 = 腕（v2）、风 = 敏（v4）
  const statVar: Record<string, string> = { 地: "v3", 水: "v1", 火: "v2", 风: "v4" };
  const usable = CAVES.map((c, i) => `ifitem =${c.stone},<,1,us${i}
ifpet 成长点:玛蕾菲雅#ms.${c.main},<,50,make
label us${i}`).join("\n");
  // 到了 50 的那一项对应的灵石：先找宠物栏 / 寄放里有没有另一只同样缺这一项的玛蕾菲雅接着喂；真的没人需要了才销毁
  const stash = CAVES.map((c, i) => `ifitem =${c.stone},<,1,sd${i}
if ${statVar[c.el]},<,50,sd${i}
call hs${i}
if hs_ok,>,0,loop
print 这一项已经 50，也没有其他玛蕾菲雅需要${c.stone}：销毁。
call ks${i}
label sd${i}`).join("\n");
  // 销毁一种灵石（丢到地上；灵石是任务道具类，/trash 整叠销毁不收）：先数几颗记进 destroyed，身边八格被刚丢的东西占着时等一等再丢
  const kills = CAVES.map((c, i) => `label ks${i}
itemvar sk,=${c.stone}
inc destroyed,sk
let dtry=0
label ks${i}_1
doffitem ${c.stone}
delay 700
ifitem =${c.stone},<,1,ks${i}_r
inc dtry
if dtry,>,12,drop_fail
delay 4000
goto ks${i}_1
label ks${i}_r
return`).join("\n");
  // 跨只续喂某种灵石（hs0..hs3）：rf=0（阶段一）找可喂的未满 MM，rf=1（61/70 级批量补石）找未满的满石玛蕾菲雅，rf=2（倒下应急单只补石）不切人。
  // 先扫宠物栏（不花存取费），没有再扫寄放栏（宠物栏满时优先存回已全满的，否则存回该项已 50 的那只腾位置）。
  const handoffs = CAVES.map((c, i) => `label hs${i}
let hs_ok=0
if rf,>=,2,hs${i}_r
let hb=0
label hs${i}_b
inc hb
if hb,>,5,hs${i}_p
petvar hlv,玛蕾菲雅#hb,等级
if hlv,<,1,hs${i}_b
if hlv,>,73,hs${i}_b
petvar hsm,玛蕾菲雅#hb,合
if hsm,>=,200,hs${i}_b
if rf,=,1,hs${i}_bnm
if hlv,=,1,hs${i}_bs
if hlv,<,61,hs${i}_b
goto hs${i}_bs
label hs${i}_bnm
petvar hnm,满石玛蕾菲雅#hb,等级
if hnm,<,1,hs${i}_b
label hs${i}_bs
petvar hmv,玛蕾菲雅#hb,${c.main}
if hmv,>=,50,hs${i}_b
let ms=hb
let src=0
let hs_ok=1
print 背包里还有${c.stone}，先切到宠物栏第 {ms} 格的玛蕾菲雅继续喂（不浪费灵石）。
return
label hs${i}_p
if ppn,=,0,hs${i}_r
petpool 玛蕾菲雅
poolvar hpc,0,数量
let ppn=hpc
let hpi=0
label hs${i}_pl
inc hpi
if hpi,>,hpc,hs${i}_r
poolvar hlv,hpi,等级
if hlv,<,1,hs${i}_pl
if hlv,>,73,hs${i}_pl
poolvar hsm,hpi,合
if hsm,>=,200,hs${i}_pl
if rf,=,1,hs${i}_pnm
if hlv,=,1,hs${i}_ps
if hlv,<,61,hs${i}_pl
goto hs${i}_ps
label hs${i}_pnm
poolvar hnm,hpi,名:满石玛蕾菲雅
if hnm,<,1,hs${i}_pl
label hs${i}_ps
poolvar hmv,hpi,${c.main}
if hmv,>=,50,hs${i}_pl
poolvar hpidx,hpi,序号
petvar hpfs,空位,栏位
if hpfs,>=,1,hs${i}_ft
let hsb=0
label hs${i}_s1
inc hsb
if hsb,>,5,hs${i}_s2i
petvar hnm,满石玛蕾菲雅#hsb,等级
if hnm,<,1,hs${i}_s1
petvar hsm,玛蕾菲雅#hsb,合
if hsm,<,200,hs${i}_s1
goto hs${i}_st
label hs${i}_s2i
let hsb=0
label hs${i}_s2
inc hsb
if hsb,>,5,hs${i}_r
petvar hlv,玛蕾菲雅#hsb,等级
if hlv,<,1,hs${i}_s2
if hlv,>,73,hs${i}_s2
if rf,=,1,hs${i}_s2n
if hlv,=,1,hs${i}_s2v
if hlv,<,61,hs${i}_s2
goto hs${i}_s2v
label hs${i}_s2n
petvar hnm,满石玛蕾菲雅#hsb,等级
if hnm,<,1,hs${i}_s2
label hs${i}_s2v
petvar hmv,玛蕾菲雅#hsb,${c.main}
if hmv,<,50,hs${i}_s2
label hs${i}_st
chpet hsb,0
delay 600
petstore hsb
let ppn=-1
petvar hlv,玛蕾菲雅#hsb,等级
if hlv,>=,1,store_fail
goto hs${i}_p
label hs${i}_ft
petfetch hpidx
let ppn=-1
petvar hlv,玛蕾菲雅#hpfs,等级
if hlv,<,1,fetch_fail
let ms=hpfs
let src=1
let hs_ok=1
print 背包里还有${c.stone}，先从寄放取出另一只玛蕾菲雅（第 {ms} 格）继续喂（不浪费灵石）。
label hs${i}_r
return`).join("\n");
  // 当前这只不要的 1/2/3 等灵石项链（本项已满，或 48/49 且对项已满）：顺手看宠物栏里有没有别的玛蕾菲雅能吃，能吃就直接喂，不白丢
  const neckHandoff = `label hn_safe
let hs_ok=0
if rf,>=,2,hn_ret
if q,!=,2,hn_ret
let hn_s=1
goto hn_start
label hn_try
let hs_ok=0
if rf,>=,2,hn_ret
if q,>,4,hn_ret
let hn_s=0
label hn_start
let hb=0
label hn_b
inc hb
if hb,>,5,hn_ret
if hb,=,ms,hn_b
petvar hlv,玛蕾菲雅#hb,等级
if hlv,<,1,hn_b
if hlv,>,73,hn_b
petvar hsm,玛蕾菲雅#hb,合
if hsm,>=,200,hn_b
if rf,=,1,hn_bnm
if hlv,=,1,hn_st
if hlv,<,61,hn_b
goto hn_st
label hn_bnm
petvar hnm,满石玛蕾菲雅#hb,等级
if hnm,<,1,hn_b
label hn_st
${CAVES.map((_, i) => `if cur_el,=,${i},hn_e${i}`).join("\n")}
goto hn_b
${CAVES.map((c, i) => `label hn_e${i}
petvar hmv,玛蕾菲雅#hb,${c.main}
petvar hov,玛蕾菲雅#hb,${c.side}
goto hn_cmp`).join("\n")}
label hn_cmp
if hmv,>=,50,hn_b
if hn_s,>,0,hn_sc
if q,=,1,hn_use
let hgb=50-hov
let hgh=hgb/2
let hgq=hgh*2
let hgm=hgb-hgq
if q,=,4,hn_norm
if hmv,<=,47,hn_use
if hmv,=,48,hn_a2
if hgm,=,1,hn_use
goto hn_b
label hn_a2
if hov,<,50,hn_use
goto hn_b
label hn_sc
if hmv,>,48,hn_b
if hov,<,50,hn_use
goto hn_b
label hn_norm
if hmv,<,49,hn_b
if hgm,=,1,hn_use
goto hn_b
label hn_use
print 这条灵石项链当前这只用不上，顺手喂给宠物栏第 {hb} 格的玛蕾菲雅（不浪费）。
useitem 灵项链,hb
delay 500
ifitem 灵项链,<,1,hn_fed
delay 1000
ifitem 灵项链,>=,1,feed_fail
label hn_fed
inc fed
let hs_ok=1
label hn_ret
return`;
  // 背包里已没有可喂的灵石、准备去洞里打下一批前：若宠物栏前面格位有之前切走、还没喂满的玛蕾菲雅，切回去先把前面那只喂满（零存取费）
  const backEarly = `label pf_back
let hs_ok=0
if rf,>=,2,pfb_ret
let hb=0
label pfb_b
inc hb
if hb,>=,ms,pfb_ret
petvar hlv,玛蕾菲雅#hb,等级
if hlv,<,1,pfb_b
if hlv,>,73,pfb_b
petvar hsm,玛蕾菲雅#hb,合
if hsm,>=,200,pfb_b
if rf,=,1,pfb_nm
if hlv,=,1,pfb_go
if hlv,<,61,pfb_b
goto pfb_go
label pfb_nm
petvar hnm,满石玛蕾菲雅#hb,等级
if hnm,<,1,pfb_b
label pfb_go
let ms=hb
let src=0
let hs_ok=1
print 身上灵石喂完了，切回宠物栏第 {ms} 格继续完成她。
label pfb_ret
return`;
  const typeOf = CAVES.map((c) => `ifitem =${c.neck},>=,1,dc_${c.el}`).join("\n");
  const typeBlocks = CAVES.map((c, i) => `label dc_${c.el}
let cur_el=${i}
petvar mv,玛蕾菲雅#ms,${c.main}
petvar ov,玛蕾菲雅#ms,${c.side}
goto judge`).join("\n");
  // 挑要打哪一种：还没到 50 的几项里最低的；一样低的时候挑祖母顺序里靠后的（风 > 火 > 水 > 地）
  const pf = ["风", "火", "水", "地"].map((el, j) => `if ${statVar[el]},>=,50,pf${j}
if ${statVar[el]},>=,bv,pf${j}
let bv=${statVar[el]}
let best=${CAVES.findIndex((c) => c.el === el)}
label pf${j}`).join("\n");
  const goFarm = CAVES.map((_, i) => `if best,=,${i},fm${i}`).join("\n");
  const farms = CAVES.map((c, i) => farmBlock(c, i)).join("\n");
  const rec = DONE_NUMS.map((n) => `if done_n,=,${n},rec${n}`).join("\n");
  const recBlocks = DONE_NUMS.map((n) => `label rec${n}
let r${n}l=lv
let r${n}t=v1
let r${n}w=v2
let r${n}n=v3
let r${n}d=v4
return`).join("\n");
  const rest = SLOTS.map((n) => `petvar bt,玛蕾菲雅#${n},出战
if bt,<,1,rs${n}
chpet ${n},0
delay 600
label rs${n}`).join("\n");
  return { stash, usable, pf, goFarm, farms, typeOf, typeBlocks, kills, handoffs, neckHandoff, backEarly, rec, recBlocks, rest };
}

/** 阶段一的「宠物栏里的（按格位 1~5）」与「随身寄放里的」两段（取出来喂满、改名、放回寄放）：喂完了跳 all_done */
function barPoolBlock(): string {
  const bagFirst = CAVES.map((c, i) => `ifitem =${c.stone},<,1,s1b${i}
call hs${i}
if hs_ok,>,0,loop
label s1b${i}`).join("\n");
  return `; ================= 阶段一选下一只：若背包还有灵石优先喂同样缺该项的下一只；否则从宠物栏 1~5 再到寄放找 =================
label s1_next
let rf=0
${bagFirst}
; ================= 第一阶段：宠物栏里的（按格位 1~5） =================
let bn=0
label bar_next
inc bn
if bn,>,5,pool_phase
petvar lv,玛蕾菲雅#bn,等级
if lv,<,1,bar_next
petvar nm,满石#bn,等级
petvar sm,玛蕾菲雅#bn,合
let pre=0
if sm,<,200,bar_lv
; 四项全 50：已经改过名的不用动；还没改名的不管几级，改名存寄放
if nm,>,0,bar_next
let pre=1
goto bar_take
label bar_lv
call lv_ok
if q,<,1,bar_next
label bar_take
let ms=bn
let src=0
if pre,=,1,pre_full
print 开始喂：宠物栏第 {ms} 格的玛蕾菲雅（{lv} 级）。
goto loop

; ================= 第二阶段：随身寄放里的（取出来喂满，改名，放回寄放） =================
label pool_phase
label pool_next
petpool 玛蕾菲雅
poolvar pc,0,数量
let pi=0
label pool_scan
inc pi
if pi,>,pc,all_done
poolvar nm,pi,名:满石
poolvar lv,pi,等级
poolvar sm,pi,合
let pre=0
if sm,<,200,pool_lv
; 四项全 50：已经改过名的不用动；还没改名的不管几级，取出来改名再放回去
if nm,>,0,pool_scan
let pre=1
goto pool_take
label pool_lv
call lv_ok
if q,<,1,pool_scan
label pool_take
poolvar pidx,pi,序号
; 宠物栏要有空格（宠物栏里的玛蕾菲雅喂满后都存进寄放了，一般有空格）；满着又没有可存的就停下，不动别的宠物
petvar fs,空位,栏位
if fs,>=,1,pool_fetch
; 一条龙：喂满的不马上存回寄放（后面阶段二还要取出来练）；要从寄放取下一只、宠物栏又没有空格时，才把一只已经改了名的存进去腾位置
let sb=0
label pr_next
inc sb
if sb,>,5,pr_none
petvar sx,满石玛蕾菲雅#sb,等级
if sx,<,1,pr_next
chpet sb,0
delay 600
petstore sb
let ppn=-1
petvar sx,玛蕾菲雅#sb,等级
if sx,>=,1,store_fail
goto pool_next
label pr_none
if pre,<,1,bar_full
print 寄放里有一只本来就全满、还没改名的玛蕾菲雅（{lv} 级）：宠物栏满了取不出来，这次不改名。
goto pool_scan
label pool_fetch
petfetch pidx
petvar lv,玛蕾菲雅#fs,等级
if lv,<,1,fetch_fail
let ms=fs
let src=1
if pre,=,1,pre_full
print 开始喂：从寄放取出的玛蕾菲雅（{lv} 级），放在宠物栏第 {ms} 格，喂满后改名存回寄放。
goto loop`;
}

/** 主循环（读成长率 → 喂满没有 → 有没有项链 / 灵石 → 去打 → 镶 → 验 → 喂 / 丢）+ 喂满后改名存寄放 + 销毁灵石；dragon = 一条龙（mm_full 先看是不是补石，补石的喂满不改名不存，直接回去接着练） */
function coreBlock(p: FeedParts): string {
  return `; ================= 主循环：读成长率 → 喂满没有 → 有没有项链 / 灵石 → 要不要去打 =================
label loop
inc n
if n,>,6000,too_long
check 战败次数,>=,2,farm_dead
petvar lv,玛蕾菲雅#ms,等级
if lv,<,1,mm_gone
if lv,>,73,too_high
petvar v1,玛蕾菲雅#ms,体
petvar v2,玛蕾菲雅#ms,腕
petvar v3,玛蕾菲雅#ms,耐
petvar v4,玛蕾菲雅#ms,敏
if v1,<,50,not_full
if v2,<,50,not_full
if v3,<,50,not_full
if v4,<,50,not_full
goto mm_full
label not_full
; 成长率这一行只在变了的时候印（喂下去了才会变；丢掉的项链不印），喂满的那一次由「喂满了」那一行说，不重复
if v1,!=,pv1,pi_do
if v2,!=,pv2,pi_do
if v3,!=,pv3,pi_do
if v4,!=,pv4,pi_do
if ms,!=,pms,pi_do
goto pi_skip
label pi_do
petinfo 玛蕾菲雅#ms
let pv1=v1
let pv2=v2
let pv3=v3
let pv4=v4
let pms=ms
label pi_skip
; 背包里已经有灵石项链（上次中断留下的）：祖母不再镶，先验品质、再喂（祖父一次只会说一条的品质，所以只准留一条）
ifitem 灵项链,>=,2,multi_neck
ifitem 灵项链,>=,1,test_neck
; 到了 50 的那一项对应的灵石不能留在背包里：存进随身寄放，下一只需要时再取
${p.stash}
label chk_usable
${p.usable}
; 背包里没有用得上的灵石：去打
goto pick_farm

; ---------- 挑要打哪一种 ----------
label pick_farm
; 背包里的灵石都已经喂完了：如果刚才为了消耗剩余灵石临时切到后面的玛蕾菲雅，且前面格位还有没喂满的，先切回去把前面那只喂满
call pf_back
if hs_ok,>,0,loop
let bv=999
let best=0
dim want,0
${p.pf}
if bv,>=,999,pf_none
; 一趟一律打到背包装满才回村（用户 2026-11-29 定：「打满」；以前差 5 点以内时只打缺口的 2 倍加 2 颗就回）。装满是几颗（want）进洞后再算
${p.goFarm}
label pf_none
print 读不出玛蕾菲雅还差哪一项的成长率：看看她还在不在宠物栏里，再重跑。
end

${p.farms}

; ================= 找祖母镶项链 =================
label make
ifitem =项链,<,1,noneck
call to_vil
talk 愿藏的祖母
waitdlg *,0,6,.err.
dlgauto YES,6,.err.
; 项链进背包：先等 0.3 秒看，没有再多等一会儿（不再固定等 0.8 秒）
delay 300
ifitem 灵项链,>=,1,got_neck
delay 700
ifitem 灵项链,>=,1,got_neck
print 祖母没有把项链镶出来：看看她说了什么（「项链」不见了？）再重跑。
end
label got_neck
inc used
goto test_neck

; ================= 找祖父验品质 =================
label test_neck
call to_vil
talk 愿藏的祖父
waitdlg *,0,6,.err.
ifdlg 这是很好的宝石,g1
ifdlg 还好嘛,g2
ifdlg 普普通通,g3
ifdlg 质地很差,g5
ifdlg 质地有点差,g4
dlgauto YES,3,none
print 祖父的话里没认出品质（当成不值得喂，丢掉）。
let q=5
goto decide
label g1
dlgauto YES,3,none
print 祖父说：很好的宝石（本项 +2）。
let q=1
goto decide
label g2
dlgauto YES,3,none
print 祖父说：还好（本项 +2、另一项 −1）。
let q=2
goto decide
label g3
dlgauto YES,3,none
print 祖父说：普普通通（本项 +1、另一项 −1）。
let q=4
goto decide
label g4
dlgauto YES,3,none
print 祖父说：质地有点差（本项 −1）：丢掉。
let q=5
goto decide
label g5
dlgauto YES,3,none
print 祖父说：质地很差（本项 −2）：丢掉。
let q=5
goto decide

; ================= 喂不喂：看本项和对项各离 50 还差几点（规则见 v25mm.ts 的 feedRule） =================
label decide
${p.typeOf}
print 认不出这条灵石项链是哪一种：先停下来看看背包。
end
${p.typeBlocks}
${feedRule("feed", "discard", "discard_full")}
label discard_full
call hn_try
if hs_ok,>,0,loop
print 这条项链加的那一项已经是 50：喂了白喂，丢掉。
goto do_drop
label discard
call hn_try
if hs_ok,>,0,loop
goto do_drop
; 丢到地上（灵石项链是任务道具类的，/trash 整叠销毁不收；背包里同时只有一条，一次丢一个正好）：
; 身边八格都被刚丢的东西占着时（地上的东西 20 秒才消失）等一等再丢，等了好几次还丢不出去才停下
label do_drop
let dtry=0
label do_drop1
doffitem 灵项链
delay 300
ifitem 灵项链,<,1,dropped
delay 400
ifitem 灵项链,<,1,dropped
inc dtry
if dtry,>,6,drop_fail
print 周围的地面还被刚丢的东西占着：等几秒再丢。
delay 5000
goto do_drop1
label dropped
inc junk
goto loop
label drop_fail
print 东西丢不出去（周围的地面一直是满的）：换个空旷的地方再重跑，会先丢掉再接着做。
end

; ================= 喂给玛蕾菲雅 =================
label feed
; 情景 B 保护已满对项：本项 47 且对项已满 50 遇到二等「还好」时，若宠物栏里有另一只本项与对项都没满的玛蕾菲雅，优先喂给另一只，不破当前这只的 50（没人接盘才照常喂当前这只）
if q,!=,2,feed_go
if mv,!=,47,feed_go
if ov,<,50,feed_go
call hn_safe
if hs_ok,>,0,loop
label feed_go
petvar lv,玛蕾菲雅#ms,等级
if lv,>,73,too_high
useitem 灵项链,ms
; 喂进去了背包里的项链就没了：先等半秒看一眼，还在再多等一会儿（不再固定等 1.5 秒）
delay 500
ifitem 灵项链,<,1,fed_ok
delay 1000
ifitem 灵项链,>=,1,feed_fail
label fed_ok
inc fed
goto loop
label feed_fail
print 项链没喂进去（还在背包里）：看看聊天栏，玛蕾菲雅要在宠物栏里、不能溜在外面；重跑会接着做。
end
label multi_neck
print 背包里有不止一条灵石项链：祖父一次只会说一条的品质，脚本分不清。请只留一条，其余的先寄放起来（ESC 随身寄放），再重跑。
end

; ================= 这只喂满了：改名「满石玛蕾菲雅」（背包里剩下的灵石留着给下一只继续喂，全部喂完才清） =================
label mm_full
if rf,>,0,rf_full
inc done_n
call rec_do
print 第 {done_n} 只喂满了（{lv} 级）：体 {v1} 腕 {v2} 耐 {v3} 敏 {v4}。改名「满石玛蕾菲雅」（身上剩余灵石留给下一只用）。
goto kn_ok
; 本来就全满、还没改名的：不销毁背包里的灵石、不算喂满的只数，只改名存寄放
label pre_full
inc pre_n
print 第 {ms} 格的玛蕾菲雅（{lv} 级）四项本来就全是 50：改名「满石玛蕾菲雅」。
label kn_ok
chname ms,满石玛蕾菲雅
delay 1000
petvar nm,满石玛蕾菲雅#ms,等级
if nm,<,1,rename_fail
goto s1_next
label clean_stones
call ks0
call ks1
call ks2
call ks3
ifitem 灵项链,<,1,cs_ret
doffitem 灵项链
delay 700
label cs_ret
return
${p.kills}
${p.handoffs}
${p.neckHandoff}
${p.backEarly}
label rec_do
${p.rec}
return
${p.recBlocks}

; ---------- 判断这个等级喂不喂：1 级、61~73 级才喂（q = 1 喂，0 不喂） ----------
label lv_ok
let q=0
if lv,=,1,lv_yes
if lv,<,61,lv_ret
if lv,>,73,lv_ret
label lv_yes
let q=1
label lv_ret
return

${toVillageBlock()}

${setFighterBlock()}`;
}

/**
 * 清点：每只玛蕾菲雅喂不喂、参不参加（lsm = 0 开头：每只印一行；1 总结：只印跳过的）。
 * 已改名的接着往上练（满石79玛蕾菲雅已完成不动），2~60 级没改名的、74 级以上四项没满的不在范围里（跳过）。
 */
const SCAN_BLOCK = `; ---------- 清点：每只玛蕾菲雅喂不喂（lsm = 0 开头：全部印；1 总结：只印跳过的） ----------
label lst_scan
let sk_lo=0
let sk_hi=0
let sk_nm=0
let full0=0
let todo=0
let pl=0
let sn=0
label ls_bar
inc sn
if sn,>,5,ls_pool
petvar lv,玛蕾菲雅#sn,等级
if lv,<,1,ls_bar
petvar sm,玛蕾菲雅#sn,合
petvar named,满石#sn,等级
call ls_one
goto ls_bar
label ls_pool
petpool 玛蕾菲雅
poolvar pc,0,数量
let pl=1
let sn=0
label ls_pl
inc sn
if sn,>,pc,ls_end
poolvar lv,sn,等级
poolvar sm,sn,合
poolvar named,sn,名:满石
call ls_one
goto ls_pl
label ls_end
return
label ls_one
if sm,>=,200,ls_f
if lv,>,73,ls_hi
call lv_ok
if q,<,1,ls_lo
inc todo
if lsm,>,0,ls_ret
if named,>,0,ls_todo_n
if pl,=,0,ls_todo_b
print 　寄放里第 {sn} 只：{lv} 级，要喂。
goto ls_ret
label ls_todo_b
print 　宠物栏第 {sn} 格：{lv} 级，要喂。
goto ls_ret
label ls_todo_n
if pl,=,0,ls_todo_nb
print 　寄放里第 {sn} 只：{lv} 级，改过名但四项没满，要补。
goto ls_ret
label ls_todo_nb
print 　宠物栏第 {sn} 格：{lv} 级，改过名但四项没满，要补。
goto ls_ret
label ls_f
if named,>,0,ls_nm
goto ls_full
label ls_nm
inc sk_nm
if pl,=,0,ls_nm_b
poolvar d79,sn,名:满石79
goto ls_nm_c
label ls_nm_b
petvar d79,满石79#sn,等级
label ls_nm_c
if d79,>,0,ls_fin
inc np
if lsm,>,0,ls_ret
if pl,=,0,ls_nm_d
print 　寄放里第 {sn} 只：{lv} 级，已经改名「满石玛蕾菲雅」：接着按节点往上练（四项没满的到 61 级补石）。
goto ls_ret
label ls_nm_d
print 　宠物栏第 {sn} 格：{lv} 级，已经改名「满石玛蕾菲雅」：接着按节点往上练（四项没满的到 61 级补石）。
goto ls_ret
label ls_fin
inc fin
if lsm,>,0,ls_ret
if pl,=,0,ls_fin_d
print 　寄放里第 {sn} 只：{lv} 级，已经改名「满石79玛蕾菲雅」：已完成，不动。
goto ls_ret
label ls_fin_d
print 　宠物栏第 {sn} 格：{lv} 级，已经改名「满石79玛蕾菲雅」：已完成，不动。
goto ls_ret
label ls_full
inc full0
if lsm,>,0,ls_ret
if pl,=,0,ls_full_b
print 　寄放里第 {sn} 只：{lv} 级，四项本来就全是 50（还没改名）：不用喂，改名存寄放。
goto ls_ret
label ls_full_b
print 　宠物栏第 {sn} 格：{lv} 级，四项本来就全是 50（还没改名）：不用喂，改名存寄放。
goto ls_ret
label ls_lo
if named,>,0,ls_nm
inc sk_lo
if pl,=,0,ls_lo_b
print 　跳过：寄放里第 {sn} 只，{lv} 级（2~60 级、没改名：不在一条龙的范围里，不动）。
goto ls_ret
label ls_lo_b
print 　跳过：宠物栏第 {sn} 格，{lv} 级（2~60 级、没改名：不在一条龙的范围里，不动）。
goto ls_ret
label ls_hi
if named,>,0,ls_nm
inc sk_hi
if pl,=,0,ls_hi_b
print 　跳过：寄放里第 {sn} 只，{lv} 级（74 级以上、四项没满：灵石项链对她无效，补不回来，不动）。
goto ls_ret
label ls_hi_b
print 　跳过：宠物栏第 {sn} 格，{lv} 级（74 级以上、四项没满：灵石项链对她无效，补不回来，不动）。
label ls_ret
return`;

/** 停下的几种情况（各印原因；call summary 的 summary 在各自的脚本里定义） */
function stopsBlock(): string {
  return `label stash_fail
print 背包里的杂物没能全部存进随身寄放（道具寄放满了？石币不够寄放费？背包里还有 {stash_left} 格没存进去）：什么都没丢。把寄放整理一下、凑够石币再重跑。
end
label store_fail
print 没能把喂满的玛蕾菲雅放进寄放栏（骑乘中？寄放栏满了？石币不够寄放费？）：看聊天栏，处理好再重跑。
call summary
end
label rename_fail
print 没能给喂满的玛蕾菲雅改名（改名要求：名字最多 16 个字节，宠物是自己的）：看聊天栏，处理好再重跑；她已经喂满。
call summary
end
label fetch_fail
print 没能从寄放里取出玛蕾菲雅（宠物栏满了？）：看聊天栏，处理好再重跑。
call summary
end
label bar_full
print 宠物栏满了，请腾一格：寄放里还有要喂的玛蕾菲雅，宠物栏里五只都不是玛蕾菲雅、没有可以先存进寄放的。腾出一格再重跑（不会动你别的宠物）。
call summary
end
label no_got
print 一颗灵石都没打到（背包满了或打不动）：看看聊天栏再重跑。
end
label noneck
print 背包和寄放里都没有「项链」，愿藏的祖母也没给（玛蕾菲雅喜欢的那条，打灵石、祖母镶灵石都要用它）：去 24H 大厅「2.5任务行商」免费领一条再跑。
end
label bagfull
print 背包空位要多于「留格」（脚本开头的变量，默认 0）：背包已经满了，装不下灵石。把东西寄放（ESC 随身寄放）再跑。
end
label neck_lost
stopeo
print 「项链」不见了（被丢掉或交出去了）：再领一条（祖母或 2.5 任务行商，免费），重跑。
end
; 人物倒下被送回村（或离开了洞窟）：连续倒下的趟数不到两趟就补好血、收回分身，回到主循环再去打（火灵兽有一击必杀，偶尔倒一次不算事）；连续两趟都倒下（中间没有打完过一趟）、或一趟里倒下两次就停下
label lost
stopeo
check 战败次数,>=,2,farm_dead
; 连续两趟都倒下才停：一趟打完（装满回村）就清零，所以每趟只倒一次、中间打完过一趟的不会被停
inc dead_n
if dead_n,>=,2,farm_dead
print 人物倒下被送回村了（或离开了洞窟）：补好血再回去接着打（连续两趟都倒下就停下）。
call @clone_clr_ret
heal 80
delay 800
check 人物血%,>=,35,loop
print 补不上血（背包里的肉战后都吃掉了还不够，补血精灵的气也不够）：人物血太少，回去打会倒下。带好补血精灵、够用的补气的东西再重跑，会接着做。
beep
end
label farm_dead
stopeo
print 人物已经倒下两次了，这样打撑不住，先停下来。单人打不过的话把脚本开头的「分身」改回「是」叫分身队（火灵兽有一击必杀）；或者换好装备、练强一点再来。重跑会接着做。
beep
end
label farm_long
stopeo
print 在同一个洞窟打了一个多小时还没打够：先停下来看看（灵兽打不动、补血的东西不够）；重跑会接着做。
end
label too_long
stopeo
print 跑了很久还没做完（循环太多次）：先停下来看看聊天栏和背包；重跑会接着做。
end
label mm_gone
print 正在喂的那只玛蕾菲雅不在原来的格了（被交易、放生，或溜在外面）：溜在外面的先点她收回宠物栏，再重跑。
call summary
end
label too_high
print 玛蕾菲雅等级到了 74 级以上：灵石项链对她不再有效（用了也白白用掉），所以不喂了。
call summary
end`;
}

/** 一条龙的变量声明（阶段一、阶段二共用的那一批；一条龙自己多的几个在 dragonScript 里接着声明） */
function dimsBlock(): string {
  return `dim done_n,0
dim used,0
dim fed,0
dim junk,0
dim n,0
dim nf,0
dim cw,0
dim pv1,-1
dim pv2,-1
dim pv3,-1
dim pv4,-1
dim pms,-1
dim q,0
dim mv,0
dim v1,0
dim v2,0
dim v3,0
dim v4,0
dim bv,999
dim best,0
dim dtry,0
dim boss_n,0
dim ms,0
dim src,0
dim lv,0
dim sm,0
dim bn,0
dim sn,0
dim pl,0
dim lsm,0
dim todo,0
dim bt,0
dim fs,0
dim pc,0
dim pi,0
dim pidx,0
dim nm,0
dim named,0
dim sk_lo,0
dim sk_hi,0
dim sk_nm,0
dim full0,0
dim pre,0
dim pre_n,0
dim full_start,0
dim sv,0
dim destroyed,0
dim sk,0
dim had_ride,0
dim rd,0
dim stash_left,0
dim ov,0
dim ga,0
dim gb,0
dim gh,0
dim gq,0
dim gm,0
dim rot_was,0
dim m_rot,0
dim ob,0
dim m_ob,0
dim m_rd,0
dim x,0
dim sfx,0
dim sfy,0
dim fb,0
dim fbl,0
dim cur_el,0
dim hs_ok,0
dim hn_s,0
dim hb,0
dim hlv,0
dim hsm,0
dim hnm,0
dim hmv,0
dim hov,0
dim hpi,0
dim hpc,0
dim hpidx,0
dim hpfs,0
dim hsb,0
${DONE_NUMS.map((m) => `dim r${m}l,0\ndim r${m}t,0\ndim r${m}w,0\ndim r${m}n,0\ndim r${m}d,0`).join("\n")}`;
}

/**
 * 开跑前检查（用户 2026-11-29 审查：以前开头不查等级、寄放位子、石币，做到一半才停）：有事可做之后、动背包之前，一次查完，不够就一次说清楚、什么都不动。
 * 等级：四个灵石洞窟里门槛最高的（玄黄 70，其余 65；脚本和服务端 pseconomy_v2.go 的门槛一致）。
 * 寄放道具：开头要把背包里除了项链、灵石、灵石项链、「玛蕾菲雅喜欢的花」以外的存进去（一格一件，背包 15 格，按「15 减空位减保留的件数」估，叠起来的保留品多算几件、只会少估，不会误停；背包里的「玛蕾菲雅喜欢的花」开头就丢掉，不存）。
 * 寄放宠物：宠物栏里没改名「满石79玛蕾菲雅」的玛蕾菲雅，最后每只都要存进寄放栏。
 * 石币：开头存杂物每件 50，最后存玛蕾菲雅每只 50 + 人物等级 × 4（人物已经够 70 级，按 70 级算，是至少要付的；中途宠物栏满了存取还要另付）。
 * 要问服务端 /poolinfo（脚本的 poolinfo，同四大洞窟连做）：4 秒没回话就说一声、不往下做。
 */
function precheckBlock(): string {
  const maxLv = Math.max(...CAVES.map((c) => c.lv));
  const lvText = CAVES.map((c) => `${c.cave} ${c.lv} 级`).join("、");
  const keeps = [...CAVES.map((c) => `=${c.stone}`), "=项链", "灵项链", "=玛蕾菲雅喜欢的花"]; // 不会存进寄放的（花是丢掉）
  return `; ---------- 开跑前检查：人物等级、随身寄放放不放得下、石币够不够付寄放费；不够就一次说清楚，什么都不动 ----------
let ck_bad=0
check 人物等级,>=,${maxLv},ck_lv
print 等级不够：打灵石要进四个洞窟，要 ${maxLv} 级（${lvText}）。练到 ${maxLv} 级再来。
inc ck_bad,1
label ck_lv
itemvar ck_free,空位
let ck_st=15-ck_free
${keeps.map((k) => `itemvar ck_k,${k}\ndec ck_st,ck_k`).join("\n")}
if ck_st,>=,0,ck_st_ok
let ck_st=0
label ck_st_ok
let ck_mm=0
${SLOTS.map((n) => `petvar ck_x,玛蕾菲雅#${n},等级\nif ck_x,<,1,ckm${n}\npetvar ck_x,满石79#${n},等级\nif ck_x,>,0,ckm${n}\ninc ck_mm,1\nlabel ckm${n}`).join("\n")}
poolinfo
if pool_items,>=,0,ck_pg
print 没能问到随身寄放现在存了多少（服务端没回话）：稍后再运行。
inc ck_bad,1
goto ck_gold
label ck_pg
let ck_pf=pool_items_max-pool_items
if ck_pf,>=,ck_st,ck_pi_ok
print 随身寄放的道具放不下：道具寄放 {pool_items}/{pool_items_max} 件，只剩 {ck_pf} 个空位，开头要把背包里的杂物存进去，约 {ck_st} 件。先取回或丢掉一些再运行。
inc ck_bad,1
label ck_pi_ok
let ck_pp=pool_pets_max-pool_pets
if ck_pp,>=,ck_mm,ck_gold
print 随身寄放的宠物栏放不下：宠物寄放 {pool_pets}/{pool_pets_max} 只，只剩 {ck_pp} 个空位，宠物栏里的 {ck_mm} 只玛蕾菲雅最后都要存进去。先取回或放生一些再运行。
inc ck_bad,1
label ck_gold
let ck_fee=ck_st*50
let ck_t=ck_mm*${50 + maxLv * 4}
inc ck_fee,ck_t
check 石币,>=,ck_fee,ck_fee_ok
print 石币不够付寄放费：开头存杂物约 {ck_st} 件、每件 50，最后存 {ck_mm} 只玛蕾菲雅、每只 50 加人物等级的 4 倍（按 ${maxLv} 级算 ${50 + maxLv * 4}），至少要 {ck_fee} 石币；中途存取另算。
inc ck_bad,1
label ck_fee_ok
if ck_bad,<,1,ck_ok
print 上面有 {ck_bad} 项不够：这次什么都没有做。处理好后重跑，会接着做。
end
label ck_ok`;
}

/** 整理背包（只留项链、灵石、灵石项链，别的存进随身寄放；没有项链就去找）+ 宠物栏里所有的玛蕾菲雅先休息；标签 has_todo 是入口，neck_ok 是出口 */
function stashBlock(p: FeedParts): string {
  return `label has_todo
${precheckBlock()}
; 背包里本来就有「玛蕾菲雅喜欢的花」：丢掉（不存进寄放；只有 7.5 版的支线用得上，以后再去 65 级那一处还能拿）
call drop_flowers
; ---------- 整理背包：只留项链、灵石、灵石项链，别的存进随身寄放；没有项链就去找 ----------
stashbag =项链|=地灵石|=水灵石|=火灵石|=风灵石|灵项链
if stash_left,>,0,stash_fail
stashvar sv
if sv,>,0,sv_say
goto sv_done
label sv_say
print 背包里的杂物存进了随身寄放（共 {sv} 件）：喂完会取回来。
label sv_done
ifitem =项链,>=,1,neck_ok
itemfetch 项链,1
ifitem =项链,>=,1,neck_ok
print 背包和寄放里都没有「项链」：去渔村愿藏的祖母那里再领一条（免费）。
call to_vil
talk 愿藏的祖母
waitdlg *,0,6,.err.
dlgauto YES,6,.err.
delay 800
ifitem =项链,<,1,noneck
label neck_ok
; 打灵石、练级都要的两个开关，确认有事可做、背包里的东西存进寄放之后再开（每趟、每个节点不再重设）：自动清包、肉全吃掉（打普通怪掉的肉战后吃掉补血，吃不了的销毁）。
; 不能更早开：丢非血肉一打开就当场处理背包里的肉，上面那些检查没过就停下时，什么都不该动
set 自动清包,1
set 丢非血肉,1
; 玛蕾菲雅出战会在打灵石的战斗里倒下：宠物栏里所有的玛蕾菲雅先让她们休息（别的宠物不动）
${p.rest}`;
}

// ---------------------------------------------------------------------------------------------------------------------
// 一条龙：喂满 → 按节点练级、看风景 → 61 级补石 → 70 级复查 → 79 级 → 改名「满石79玛蕾菲雅」存寄放（用户 2026-11-29）
// ---------------------------------------------------------------------------------------------------------------------

/** 一条龙的节点：tl = 这一步全部练到几级；kind 1 = 练完去风景（sp = 这一处的等级上限关口）、2 = 补石（61 级）、3 = 复查（70 级风景之后、再往上练之前）、4 = 收尾（79 级） */
interface DragonNode { tl: number; kind: 1 | 2 | 3 | 4; sp: number; txt: string }

const DRAGON_NODES: DragonNode[] = (() => {
  const spot = (m: (typeof MEMORY_SPOTS)[number]): DragonNode =>
    ({ tl: m.lv, kind: 1, sp: m.lv, txt: `全部练到 ${m.lv} 级，再一只一只去${m.name}（上限 ${m.lv} 到 ${m.to}）` });
  const at = (lv: number) => MEMORY_SPOTS.find((m) => m.lv === lv)!;
  const nodes: DragonNode[] = MEMORY_SPOTS.filter((m) => m.lv <= 60).map(spot);
  nodes.push({ tl: 61, kind: 2, sp: 0, txt: "全部练到 61 级（20、40、60 级升级各随机扣 3 点，这时都扣完了），再一只一只补石：四项补回全 50" });
  nodes.push(spot(at(65)), spot(at(70)));
  nodes.push({ tl: 70, kind: 3, sp: 0, txt: "复查：一只一只看四项是不是全 50，不是就补满（再往上练一场就可能连升几级，74 级以上项链无效，这是最后的机会）" });
  nodes.push(spot(at(75)));
  nodes.push({ tl: 79, kind: 4, sp: 0, txt: "全部练到 79 级，一只一只改名「满石79玛蕾菲雅」、存进随身寄放" });
  return nodes;
})();

/**
 * 玛蕾菲雅·一条龙：点了跑到底。
 * 阶段一是喂满（barPoolBlock、coreBlock）；阶段二按节点一批一批推进；补石（61 级、复查、倒下后）走的也是同一套打灵石 → 镶 → 验 → 喂。
 * 她在宠物栏里的格位记在变量 ms 里（宠物栏里可能同时有好几只玛蕾菲雅，一律按格位指定，不按名字）。
 */
function dragonScript(): string {
  const p = feedParts();
  const nodes = DRAGON_NODES;
  const nodeSet = nodes.map((n, i) => `label ns${i + 1}
let tl=${n.tl}
let nkind=${n.kind}
let sp=${n.sp}
let ntxt=${n.txt}
return`).join("\n");
  const nodeDisp = nodes.map((_, i) => `if nd,=,${i + 1},ns${i + 1}`).join("\n");
  // 十四处风景：传送到那里（说话、收回、检查上限提高了没有是同一段）
  const spotDisp = MEMORY_SPOTS.map((m) => `if sp,=,${m.lv},spt${m.lv}`).join("\n");
  const spotBlocks = MEMORY_SPOTS.map((m) => `label spt${m.lv}
${m.lv === 65 ? "call bag_tidy\nifitem 空位,<,3,bagfull3\n" : ""}print 玛蕾菲雅 {lv} 级，上限 {lim}：去${m.name}，把她放出来跟她说话，上限 ${m.lv} 到 ${m.to}。
ifmap ${m.floor},spc${m.lv}
goto spw${m.lv}
label spc${m.lv}
ifpos ${m.x},${m.y},1,sp_there
label spw${m.lv}
qwarp ${m.floor},${m.x},${m.y}
waitmap ${m.floor},20,.err.
delay 800
goto sp_there`).join("\n");
  const bandPick = [...GRIND_SPOTS].reverse().map((g) => `if lv,>=,${g.lo},bp${g.id}`).join("\n");
  const bandBlocks = GRIND_SPOTS.map((g, i) => `label bp${g.id}
let band=${i + 1}
return`).join("\n");
  const bandDisp = GRIND_SPOTS.map((g, i) => `if band,=,${i + 1},bs${g.id}`).join("\n");
  const bandSet = GRIND_SPOTS.map((g) => `label bs${g.id}
let gfl=${g.floor}
let gx=${g.x}
let gy=${g.y}
let gnm=${g.name}
let gfoe=${g.foe}
return`).join("\n");
  return `; 玛蕾菲雅·一条龙：宠物栏与随身寄放里的玛蕾菲雅，一批一批推进到「79 级、四项全 50、十四处风景全看完、改名满石79玛蕾菲雅、存在随身寄放里」。点了跑到底，中间不用你动手。
; 顺序（用户 2026-11-29 定）：按节点一批一批，不是一只一只做完。一个节点所有的玛蕾菲雅都到齐了，才进下一个节点：
;   把所有的喂满之后，带一只出来练，练到去看风景的那一级就存回寄放，取第二只继续练；所有的都练到那一级之后，再一只一只取出来、去风景处对话恢复这一段记忆、存回；然后下一个节点。
; 参加的：1 级的；已经改名「满石玛蕾菲雅」的（任何等级，79 级以下）；61~73 级的。没改名的 2~60 级、74 级以上没满的跳过，开头和总结里各说一句。
;   已经改名「满石79玛蕾菲雅」的算已完成，不动。
; 阶段一：全部喂满。就是「玛蕾菲雅·一键喂满」那一套（四项全 50、改名「满石玛蕾菲雅」、存进随身寄放；整理背包、打灵石、镶项链、验品质、合计净增加才喂）。
; 阶段二：按节点推进。节点表（共 ${nodes.length} 个）：
${nodes.map((n, i) => `;   ${i + 1}. ${n.txt}`).join("\n")}
;   普通节点：每一只还没到这一级的轮流练到这一级；都到齐了，一只一只去风景处对话（她的等级上限加 5）；全部做完才进下一个节点。
;   存取（用户 2026-11-29 改）：做完一步不马上存回寄放。在宠物栏里的就留在宠物栏里（休息着不会挨打、不拿经验）；只有要从寄放取下一只、宠物栏又没有空格时，
;   才把一只这一步已经做完的存进去腾位置。只有一只、或宠物栏放得下全部时，从头到尾不存不取；最后收尾才全部存进寄放。
;   61 级补石：20 / 40 / 60 级升级时各随机扣 3 点（喂没喂都扣），所以到 61 级再把四项补回全 50。
;   复查：在 70 级的风景之后、再往上练之前。她升到 74 级以上，项链就没用了；再往上练一场的经验可能连升几级，所以这一次放在练之前。
; 怎么知道每一只做到哪里了（重跑时靠重新清点，不靠浏览器里的记录）：看她的等级、名字、四项读数，和她自己的「等级上限」（服务端传来的，她每看一处风景加 5：
;   10 → 15 → … → 75 → 79）。等级上限等于节点的等级、等级也到了，就是这一处风景还没看；上限比节点高，就是看过了。
; 她在战斗里倒下一次，成长率被扣（体 1~8、腕耐敏各 1~4），74 级以后补不回来，那只就不是满石了：
;   练级和打灵石一样叫分身队（补满血、骑上骑宠、叫满 5 人、集火打开）打（用户 2026-11-29：「正常的去组队练级就行了」；不逃跑，遇到几只打几只）。
;   经验的规则（8801 的 config.local.yaml：shareExp: false，宠物只有「自己打倒的敌人」才有经验）：她要出战、普通攻击同一个目标，和队伍合击——
;   合击的组成按出手顺序连续的同阵营单位、指令都是普通攻击且目标一致（battle.go），宠物可以进组，这一组打死的每一只，组里每个站位都算（CoopKillers → petKills 的 KilledBySlot），所以她有一份经验；
;   出战的宠物一直防御才是拿不到经验的。
;   防她倒下的几道关（面板上看得到的设定）：每场战后她的血低于六成就停遇敌补血、血低于五成在战斗里自动防御、血低于七成先补；
;   练级点也是那八个（敌人比她低 5~15 级）。每个练级阶段、每趟打灵石开头，「人物倒下次数」重新数。
;   她在 73 级以下倒下：马上就地补石（打灵石、镶、验、喂，补回四项全 50）再接着练；她在 74 级以上倒下：马上停下，说清楚是哪一只、扣成了多少。
; 你的战宠：宠物栏里别的宠物一只都不动；练级时她出战（换下你原来的出战宠），脚本结束时让她休息、把原来的出战宠换回来；骑乘状态和开跑前一样。
; 整理背包：开头把背包里除了项链、灵石、灵石项链以外的东西存进随身寄放（每件收 50 石币，寄放有件数上限），跑完取回（背包里原有的「玛蕾菲雅喜欢的花」开头直接丢掉，不存）；练级掉的战利品（任务道具类，自动清包丢不掉）占满背包时丢掉（开跑时原有的东西早就存进寄放了，丢的只是这次练级掉的）；寄放存取玛蕾菲雅一次收「50 + 人物等级 × 4」石币，整条龙一只要存十几次、取十几次（取回免费），要备够石币。
; 开头自己打开自动战斗、快速战斗、赶路逃跑（外挂的设定按浏览器存，换了浏览器登录默认是关的）；自动清包、肉全吃掉在检查都过了、背包整理好之后才开（上面那些检查没过就停下时不动背包里的肉）。
; 改过的 ASSA 开关：自动战斗、快速战斗、赶路逃跑、自动清包、丢非血肉（肉全吃掉）、自动换宠、宠物防御、敌人上限、只打、人物防御、宠物残血防御、宠物血线停遇敌，改的都是面板上的设定：
;   外挂在每一项第一次被脚本改的时候记下开跑前的值，脚本停下时（跑完、出错、手动停止都算）改回；开头的 @flags_save / @flags_restore 和 .end. 里的几行恢复是同一件事的老做法，留着不冲突。结束时分身队收回。
; 65 到 70 那一处她每只送三朵「玛蕾菲雅喜欢的花」（道具 19688，只有 7.5 版的一个支线 NPC 会收一朵，不是主线；以后要用再带一只玛蕾菲雅去那一处就能再拿三朵）：去之前背包要空 3 格（不够会先把杂物丢掉），每只看完马上把花丢掉（任务道具类，用 doffitem 丢在地上）。
; 74 级以上没满的、2~60 级没改名的不碰。
; 变量（可以改）：分身（是 / 否，打灵石叫分身，默认是）、留格（打灵石时背包至少留几格空位，默认 0）、练法（合力 = 人物也打，默认；宠打 = 人物防御）。练级和打灵石都叫分身队，不逃跑。
let 分身=是
let 留格=0
let 练法=合力
${dimsBlock()}
dim np,0
dim ppn,-1
dim sb,0
dim sx,0
dim fin,0
dim ob,0
dim rf,0
dim nd,0
dim tl,0
dim nkind,0
dim sp,0
dim sc,0
dim sf,0
dim lim,0
dim gc,0
dim tn,0
dim tries,0
dim band,0
dim curband,0
dim gfl,0
dim gx,0
dim gy,0
dim a0,0
dim a1,0
dim d,0
dim x,0
dim pfs,0
dim fell_n,0
dim refill_n,0
dim spot_n,0
dim fl,0
dim d79,0
dim fc,0
dim uf,0
dim m_ob,0
dim m_rd,0
${petRecordBlock()}
call @flags_save
label .log.
stopeo
call @trip_on
ifquest 成人礼,已完成,ok_ev
print 要先完成「成人礼」：洞口守人只放做完成人礼的人，愿藏的祖母也一样。
end
label ok_ev
; ---------- 清点：宠物栏、寄放里的玛蕾菲雅哪些参加、哪些跳过 ----------
let lsm=0
let np=0
let fin=0
call lst_scan
let full_start=full0
let fc=todo
inc fc,full0
inc fc,np
if fc,>,0,has_todo
print 一条龙：没有要做的玛蕾菲雅（已完成 {fin} 只，跳过 {sk_lo} 只 2~60 级的、{sk_hi} 只 74 级以上的，原因见上面清点的几行）。
call summary
end
${stashBlock(p)}

${barPoolBlock()}

${coreBlock(p)}

${SCAN_BLOCK}

; ================= 阶段一做完：清掉真正没人用的剩余灵石，接着阶段二 =================
label all_done
call clean_stones
print 阶段一做完了：喂满了 {done_n} 只，本来就满的 {full_start} 只，用了 {used} 颗灵石，销毁了 {destroyed} 颗。接着阶段二，按节点推进。
let rf=0
goto phase2

; ================= 补石（61 级 / 复查走 refill_one 跨只共用剩余灵石；倒下应急单只补石走 refill_solo 不切人） =================
label refill_solo
let rf=2
goto refill_enter
label refill_one
let rf=1
label refill_enter
call bag_tidy
lostreset
inc refill_n
chpet ms,0
delay 600
print 补石：宠物栏第 {ms} 格的玛蕾菲雅，补回四项全 50（挑最低的一项去打灵石、镶、验、喂）。
goto loop
label rf_full
print 补满了：体 {v1} 腕 {v2} 耐 {v3} 敏 {v4}。
if rf,=,1,rf_keep
call clean_stones
label rf_keep
let rf=0
return

; ================= 阶段二：按节点推进 =================
label phase2
; 背包里有花（上一次停在 65 级那一处、花还没丢；或者本来就带着）：先丢
call drop_flowers
let nd=0
label nd_next
inc nd
if nd,>,${nodes.length},p2_done
call nd_set
label nd_run
print ===== 节点 {nd}（共 ${nodes.length} 个）：{ntxt} =====
call bag_tidy
; ---- 1) 练级：所有还没到 {tl} 级的，一只一只取出来练到这一级、存回 ----
let sc=1
label nd_tr
call sc_find
if sf,<,1,nd_tr_done
call train_one
goto nd_tr
label nd_tr_done
if nkind,=,2,nd_rf
if nkind,=,3,nd_rf
if nkind,=,4,nd_fin
; ---- 2) 风景：所有等级上限还停在这一级的，一只一只取出来去说话、存回 ----
let sc=2
label nd_sp
call sc_find
if sf,<,1,nd_end
call spot_one
goto nd_sp
; ---- 3) 补石（61 级）/ 复查：四项没满的一只一只补满（背包剩余灵石自动续喂下一只，整批补完才清） ----
label nd_rf
let sc=3
label nd_rf1
let rf=1
let hs_ok=0
${CAVES.map((c, i) => `ifitem =${c.stone},<,1,rfb${i}
call hs${i}
if hs_ok,>,0,nd_rf_go
label rfb${i}`).join("\n")}
let rf=0
call sc_find
if sf,<,1,nd_rf_clean
label nd_rf_go
call refill_one
goto nd_rf1
label nd_rf_clean
call clean_stones
goto nd_end
; ---- 4) 收尾：79 级、四项全 50 的改名「满石79玛蕾菲雅」、存回 ----
label nd_fin
let sc=4
label nd_fin1
call sc_find
if sf,<,1,nd_end
call finish_one
call store_back
goto nd_fin1
label nd_end
print ===== 节点 {nd} 做完了：这一批所有的玛蕾菲雅都到齐，进下一个节点 =====
goto nd_next
${nodeSet}
label nd_set
${nodeDisp}
return

; ---------- 找下一只要处理的玛蕾菲雅（sc = 1 练级、2 风景、3 补石、4 收尾）：先宠物栏、再寄放；找到了就放在宠物栏里（寄放里的取出来），
;   ms = 宠物栏第几格，src = 0 本来在宠物栏 / 1 从寄放取的，sf = 1；没有了 sf = 0 ----------
label sc_find
inc gc
if gc,>,3000,too_long
let sf=0
let bn=0
label scb_next
inc bn
if bn,>,5,scp_start
petvar lv,满石玛蕾菲雅#bn,等级
if lv,<,1,scb_next
petvar sm,玛蕾菲雅#bn,合
petvar lim,玛蕾菲雅#bn,上限
call sc_pred
if q,<,1,scb_next
let ms=bn
let src=0
let sf=1
return
label scp_start
; 寄放里有几只玛蕾菲雅记在 ppn 里：知道是 0 就不再查（每查一次要等服务端回话，一个节点里要问好几次）；存、取之后重新查
if ppn,=,0,sc_ret
petpool 玛蕾菲雅
poolvar pc,0,数量
let ppn=pc
let pi=0
label scp_next
inc pi
if pi,>,pc,sc_ret
poolvar nm,pi,名:满石玛蕾菲雅
if nm,<,1,scp_next
poolvar lv,pi,等级
poolvar sm,pi,合
poolvar lim,pi,上限
call sc_pred
if q,<,1,scp_next
poolvar pidx,pi,序号
petvar pfs,空位,栏位
if pfs,>=,1,scp_fetch
; 宠物栏没有空格：这时才把宠物栏里一只满石玛蕾菲雅存进寄放腾一格（走到这里说明宠物栏里的这一步都做完了，存哪只都行）。
; 平时做完一步不存回：只有一只、或宠物栏放得下所有的玛蕾菲雅时，全程不存不取（用户 2026-11-29：存取很多时候没必要，白花时间和寄放费）
let sb=0
label scs_next
inc sb
if sb,>,5,sc_barfull
petvar sx,满石玛蕾菲雅#sb,等级
if sx,<,1,scs_next
chpet sb,0
delay 600
petstore sb
let ppn=-1
petvar sx,玛蕾菲雅#sb,等级
if sx,>=,1,store_fail
; 存进去之后寄放里的序号变了：重新找
goto scp_start
label scp_fetch
petfetch pidx
let ppn=-1
petvar lv,玛蕾菲雅#pfs,等级
if lv,<,1,fetch_fail
let ms=pfs
let src=1
let sf=1
label sc_ret
return
label sc_barfull
print 宠物栏满了，请腾一格：寄放里还有要处理的玛蕾菲雅，宠物栏里五格都满了、没有可以先存进寄放的玛蕾菲雅。腾出一格再重跑（不会动你别的宠物）。
call summary
end
; 谁要处理：sc 1 练级（等级不到 tl）；2 风景（等级上限停在 tl、等级到了）；3 补石（四项没满、74 级以下）；4 收尾（79 级、四项全 50、还没改成满石79的）
label sc_pred
let q=0
if sc,=,1,pr_t
if sc,=,2,pr_s
if sc,=,3,pr_r
if lv,<,79,pr_ret
if sm,<,200,pr_ret
let q=1
return
label pr_t
if lv,>=,tl,pr_ret
let q=1
return
label pr_s
if lim,>,tl,pr_ret
if lv,<,tl,pr_ret
let q=1
return
label pr_r
if sm,>=,200,pr_ret
if lv,>,73,pr_ret
let q=1
label pr_ret
return

; ---------- 整理背包：练级掉的战利品（超级姆依、超级海主人之类，任务道具类，自动清包丢不掉）会把背包占满：打灵石回不了村、65 级那处的三朵花也收不下。
;   开跑时背包里原有的东西开头就存进随身寄放了（跑完取回），所以这时背包里「项链、灵石、灵石项链」以外的（花是看完风景马上丢的），都是这次练级掉的战利品：
;   背包空位不到 8 格就把它们丢掉（存进寄放的话，寄放有件数上限，几个节点就满了）。灵石、灵石项链、项链不动 ----------
label bag_tidy
ifitem 空位,>=,8,bt_ret
dropbag =项链|=地灵石|=水灵石|=火灵石|=风灵石|灵项链
if stash_left,>,0,bt_fail
label bt_ret
return
label bt_fail
print 背包里还有 {stash_left} 件练级掉的战利品丢不出去（周围的地面一直是满的）：换个空旷的地方再重跑，会接着做。
call summary
end

; ---------- 存回寄放：先让她休息（出战的不能存）、再存；存不进去就停下说原因 ----------
label store_back
chpet ms,0
delay 600
petstore ms
let ppn=-1
petvar lv,玛蕾菲雅#ms,等级
if lv,>=,1,store_fail
return

; ---------- 练：ms 那一格的玛蕾菲雅，练到 tl 级 ----------
label train_one
petvar lv,玛蕾菲雅#ms,等级
petvar lim,玛蕾菲雅#ms,上限
if lim,<,tl,tr_cap
let tn=0
let curband=0
petvar a0,玛蕾菲雅#ms,合
lostreset
label tr_loop
petvar lv,玛蕾菲雅#ms,等级
if lv,<,1,g_nomm
; 先看她倒下过没有（成长率合计比上次掉了 4 以上），再看练到没有：最后一场战斗她倒了的话，不能就这样当成练好了存回去
petvar a1,玛蕾菲雅#ms,合
let d=a0-a1
if d,>=,4,tr_down
let a0=a1
if lv,>=,tl,tr_done
call band_pick
if band,=,curband,tr_tick
let curband=band
call grind_go
label tr_tick
ifmap gfl,tr_in
goto g_lost
label tr_in
check 战败次数,>=,2,g_fall
petvar x,玛蕾菲雅#ms,出战
if x,>,0,tr_bt
chpet ms,1
delay 800
label tr_bt
check 战宠血,<,2,tr_down
call mm_hp_guard
; 分身队被打散了（人物倒下等）：停下来重新叫齐，再接着打
check 队伍人数,>=,3,tr_pt
stopeo
call @boss_on
label tr_pt
check 原地遇敌,=,1,tr_eo
heal 80
delay 800
label tr_eo
eo
delay 3000
inc tn
if tn,>,2400,g_long
goto tr_loop
label tr_done
stopeo
; 关遇敌之后，进行中的那一场要等它打完；打完再看一次她倒下过没有（刚才最后一场她倒了，不能就这样存回去）
let cw=0
label tr_dw
iffight tr_dwait
delay 1500
iffight tr_dwait
petvar a1,玛蕾菲雅#ms,合
let d=a0-a1
if d,>=,4,tr_down
petvar lv,玛蕾菲雅#ms,等级
; 练级时关掉的赶路逃跑开回来（接下来去看风景、存取、回渔村，路上遇敌不打）
set 赶路逃跑,1
chpet ms,0
delay 600
print 玛蕾菲雅 {lv} 级，到 {tl} 级了。
return
label tr_dwait
inc cw
if cw,>,600,g_long
delay 500
goto tr_dw
label tr_cap
print 玛蕾菲雅 {lv} 级、等级上限只有 {lim}，练不到 {tl} 级：正常不会（上限要看过风景才会加）。看看她的状态，必要时重跑。
call summary
end

; 她倒下了（战斗后成长率合计掉了 4 以上、或战后血只剩 1）
label tr_down
stopeo
petvar lv,玛蕾菲雅#ms,等级
petvar v1,玛蕾菲雅#ms,体
petvar v2,玛蕾菲雅#ms,腕
petvar v3,玛蕾菲雅#ms,耐
petvar v4,玛蕾菲雅#ms,敏
petvar a1,玛蕾菲雅#ms,合
inc fell_n
print 玛蕾菲雅倒下了（{lv} 级，宠物栏第 {ms} 格）：成长率合计 {a0} 变成 {a1}（体 {v1} 腕 {v2} 耐 {v3} 敏 {v4}）。
if lv,>,73,down_late
print 她在 73 级以下倒下：现在就地补石，补回四项全 50，再接着练。
call refill_solo
goto train_one
label down_late
print 她在 74 级以上倒下，成长率被扣了，灵石项链对 74 级以上无效，补不回来，这一只已经不是满石了：脚本停下，不再往下练。
beep
call summary
end

; ---------- 选练级点（按她的等级，band 1~8）与各练级点的资料 ----------
label band_pick
${bandPick}
${bandBlocks}
label band_set
${bandDisp}
return
${bandSet}

; 到练级点：传送（已经站在这个练级点上就不传）、开关、她出战、头目战那一套准备（补满血、骑宠、叫满分身、集火）、开原地遇敌；
; 她出战、普通攻击，人物和分身队一起打（练法 = 合力），不逃跑，遇到几只打几只
label grind_go
call band_set
print 练级：玛蕾菲雅 {lv} 级，去{gnm}（敌人 {gfoe}）。她出战，和人物、分身队一起合击。
ifmap gfl,gr_chk
goto gr_warp
label gr_chk
ifpos gx,gy,1,gr_here
label gr_warp
qwarp gfl,gx,gy
waitmap gfl,20,.err.
delay 800
label gr_here
set 赶路逃跑,0
set 宠物防御,0
set 宠物残血防御,50
set 宠物血线停遇敌,60
set 敌人上限,0
set 只打,0
if 练法,=,宠打,gr_guard
set 人物防御,0
goto gr_go
label gr_guard
set 人物防御,1
label gr_go
; 她出战要「出手」才拿得到经验：面板上宠物的行动是防御或技能的话，她挨打不出手、一点经验都没有，打两个多小时才会被超时停下。开打前先看，不是就停下说清楚
check 宠物攻击,=,1,gr_pet_ok
print 面板上宠物的行动不是「普通攻击」或「智能判断」（战设页，首回合、之后每回合）：玛蕾菲雅出战只防御、不出手，拿不到经验，这样打是空转。改好后重跑，会接着练。
end
label gr_pet_ok
chpet ms,1
delay 800
call @boss_on
eo
return

${MM_HP_GUARD}

; ---------- 风景：ms 那一格的玛蕾菲雅，去说话、上限加 5 ----------
label spot_one
let tries=0
label sp_try
inc tries
if tries,>,4,sp_fail
petvar lv,玛蕾菲雅#ms,等级
petvar lim,玛蕾菲雅#ms,上限
${spotDisp}
print 没有这一处风景（正常不会）。
end
${spotBlocks}
label sp_there
call mm_talk
call mm_back
petvar lim,玛蕾菲雅#ms,上限
if lim,>,tl,sp_ok
print 她没说出那一处专属的话，上限还是 {lim}：补血后再试一次（对她说话时人和她的血都要在 51% 以上）。
goto sp_try
label sp_ok
inc spot_n
print 她想起来了：玛蕾菲雅 {lv} 级，等级上限 {tl} 提高到 {lim}。
if sp,=,65,drop_flowers
return
; 65 到 70 那一处她送三朵「玛蕾菲雅喜欢的花」：马上丢掉（任务道具类，doffitem 丢在地上；只有 7.5 版的支线用得上，以后再带一只玛蕾菲雅去那一处还能再拿三朵）。
; 身边八格被刚丢的东西占着时等一等再丢，等了好几次还丢不出去才停下
label drop_flowers
itemvar fl,=玛蕾菲雅喜欢的花
if fl,<,1,df_ret
let dtry=0
label df_1
doffitem 玛蕾菲雅喜欢的花
delay 700
ifitem =玛蕾菲雅喜欢的花,<,1,df_ok
inc dtry
if dtry,>,12,drop_fail
delay 4000
goto df_1
label df_ok
print 玛蕾菲雅喜欢的花 {fl} 朵丢掉了（主线用不上，以后再带玛蕾菲雅去这一处还能再拿）。
label df_ret
return
label sp_fail
print 试了好几次她都没说出那一处专属的话、上限也没提高：看看对话内容（她的等级要正好等于上限、人和她的血要在 51% 以上、楼层要对），原地重跑会再试。
call summary
end

${MM_TALK}

; ---------- 收尾：ms 那一格的玛蕾菲雅改名「满石79玛蕾菲雅」 ----------
label finish_one
chname ms,满石79玛蕾菲雅
delay 1000
petvar x,满石79#ms,等级
if x,<,1,rename_fail
petvar lv,玛蕾菲雅#ms,等级
petvar v1,玛蕾菲雅#ms,体
petvar v2,玛蕾菲雅#ms,腕
petvar v3,玛蕾菲雅#ms,耐
petvar v4,玛蕾菲雅#ms,敏
print 改名「满石79玛蕾菲雅」：{lv} 级，体 {v1} 腕 {v2} 耐 {v3} 敏 {v4}。
return

; ================= 全部做完：取回杂物、总结 =================
label p2_done
call summary
unstashbag
if stash_left,>,0,unstash_warn
goto p2_end
label unstash_warn
print 还有 {stash_left} 件杂物没能取回背包（背包满了？）：留在随身寄放里，自己取一下。
label p2_end
if uf,>,0,p2_part
print 一条龙：做完了。参加的玛蕾菲雅都是 79 级、四项全 50、十四处风景看完、改名「满石79玛蕾菲雅」、存在随身寄放里；倒下 {fell_n} 次，补石 {refill_n} 次。
beep
end
label p2_part
print 一条龙：节点都走完了，但还有 {uf} 只没有成为「满石79玛蕾菲雅」（四项没满、74 级以上补不回来了？看上面现状）；倒下 {fell_n} 次，补石 {refill_n} 次。
beep
end

; ---------- 现状：宠物栏、寄放里每一只玛蕾菲雅的等级、四项读数、名字、在哪 ----------
label summary
print 一条龙现状（玛蕾菲雅一只一只）：
let uf=0
let sn=0
label sm_bar
inc sn
if sn,>,5,sm_pool
petvar lv,玛蕾菲雅#sn,等级
if lv,<,1,sm_bar
petvar v1,玛蕾菲雅#sn,体
petvar v2,玛蕾菲雅#sn,腕
petvar v3,玛蕾菲雅#sn,耐
petvar v4,玛蕾菲雅#sn,敏
petvar lim,玛蕾菲雅#sn,上限
let nmt=没改名
petvar x,满石#sn,等级
if x,<,1,sm_bar1
let nmt=满石玛蕾菲雅
inc uf
petvar x,满石79#sn,等级
if x,<,1,sm_bar1
let nmt=满石79玛蕾菲雅
dec uf
label sm_bar1
print 　宠物栏第 {sn} 格：{lv} 级（等级上限 {lim}），体 {v1} 腕 {v2} 耐 {v3} 敏 {v4}，名字「{nmt}」。
goto sm_bar
label sm_pool
petpool 玛蕾菲雅
poolvar pc,0,数量
let pi=0
label sm_pl
inc pi
if pi,>,pc,sm_end
poolvar lv,pi,等级
poolvar v1,pi,体
poolvar v2,pi,腕
poolvar v3,pi,耐
poolvar v4,pi,敏
poolvar lim,pi,上限
let nmt=没改名
poolvar x,pi,名:满石
if x,<,1,sm_pl1
let nmt=满石玛蕾菲雅
inc uf
poolvar x,pi,名:满石79
if x,<,1,sm_pl1
let nmt=满石79玛蕾菲雅
dec uf
label sm_pl1
print 　寄放里第 {pi} 只：{lv} 级（等级上限 {lim}），体 {v1} 腕 {v2} 耐 {v3} 敏 {v4}，名字「{nmt}」。
goto sm_pl
label sm_end
return

; ================= 停下的几种情况 =================
${stopsBlock()}
label bagfull3
print 65 级这一处她会送三朵花，背包要空 3 格：整理（ESC 随身寄放）后原地重跑，会接着做。
end
label g_nomm
stopeo
print 正在处理的那一只玛蕾菲雅不在原来的格了（被交易、放生，或溜在外面）：溜在外面的先点她收回宠物栏，再重跑。
call summary
end
label g_fall
stopeo
print 人物已经倒下两次了，这个练级点这样打撑不住，先停下来（她在场上跟着挨打，很容易也倒下、被扣成长）。补好血、换好装备再重跑；还是不行就先把人物练强。
beep
call summary
end
label g_lost
stopeo
print 人物倒下被送回村了（或离开了练级点）：补给后重跑，会接着做。
call summary
end
label g_long
stopeo
print 在同一个练级点打了两个多小时：先停下来看看（敌人太强、没经验、补血的东西用完了）；重跑会接着练。
call summary
end
; 脚本结束（跑完、停下来说明、出错都算；手动按停止不算）：宠物栏里所有的玛蕾菲雅休息；开跑时没骑着的让打灵石前骑上的宠物下来；开跑前出战的那一只换回来；还有存在寄放里没取回的杂物就说一声；把脚本改过的 ASSA 开关恢复成开跑时的设定
label .end.
stopeo
; 脚本一直带着分身队（打灵石、练级都带），结束时收回
check 队伍人数,<=,1,end_nc
say /clone clear
delay 1200
label end_nc
${petRestoreBlock()}
stashvar sv
if sv,<,1,end_ok
print 提醒：还有 {sv} 件杂物存在随身寄放里没取回（停下时不取）：重跑、跑完会取回，也可以自己在 ESC 随身寄放取。
label end_ok
call @flags_restore
end
label .err.
stopeo
set 赶路逃跑,1
print [异常] 传送、换图、对话或放宠物超时：原地重跑会接着做。
end
`;
}

export const SCRIPTS_25MM: Record<string, string> = {
  "【2.5主线】玛蕾菲雅·一条龙 (喂满→按节点一批一批练级→十四处风景→61级补石→70级复查→79级→改名满石79存寄放)": dragonScript(),
};
