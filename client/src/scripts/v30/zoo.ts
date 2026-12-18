// 3.0 任务「动物园任务」的行动脚本（事件 82 动物园 + 事件 83 救拉斯基：沙利斯园长、饲料筒、里拉拉、园丁伯特、席格）。
// 面板清单里只列「动物园任务连做」一套（用户 2026-11-29 定）：它用 runscript 依次跑下面三套，三套都还在脚本库里、流程没动（scriptmeta 的 combo 把它们从清单里藏起来）。
// 分三套（同一个任务的三个阶段，都能断点续跑，按任务进度接着做）：
//   一、(沙利斯园长接任务→1级雷尔胖→1级波波顿)　二、(救拉斯基：铲子白萝卜→里拉拉啦啦→项圈黑服黑旗→席格)　三、(三只回园长交差→里拉拉铠)
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
// 路径点（walkpos）由服务端地图资料 BFS 算出（不穿过传送格）；每一段前面的 label 是断点续跑的入口；里拉拉的 22 个换位点逐点找（zoo2/event83_1a 的 NpcWarp 表）。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "动物园任务",
  pre: ["金飞任务"],
  scripts: {
    "【3.0任务】动物园任务连做 (园长接任务→抓动物→救拉斯基→交差领铠)": `; 【3.0任务】动物园任务连做：下面三套脚本一路做完（面板上只列这一套，三套各自还在脚本库里，由这里调用）。
;   第一段 (沙利斯园长接任务→1级雷尔胖→1级波波顿)　第二段 (救拉斯基：铲子白萝卜→里拉拉啦啦→项圈黑服黑旗→席格)　第三段 (三只回园长交差→里拉拉铠)
; 三套各自的流程一点没动（runscript 跑它们，跑完回到这里）；这里只管开跑前检查、判断做到哪、依次接着做、收尾说一遍。
; 做到哪看任务日志「动物园任务」、身上的宠物和道具（和三套自己的判断一样）：
;   第一段：任务进行中、1 级雷尔胖和 1 级波波顿都在宠物栏 = 做过了，跳过。
;   第二段：身上有拉斯基时还会去里拉拉那里确认一次（里拉拉看过拉斯基才算数，没看过就交差，里拉拉铠就领不到了）；确认完才往下做第三段。
;   第三段：交差（交宠物前会停下来问你，点「续跑」才交）+ 领里拉拉铠。任务日志已完成：铠已经领过就只印一句做完了；最后那颗白萝卜还在、铠还没领就只做领铠。
; 开跑前检查（这次还要做的那几段加起来要的东西，有一项不过就一次说清缺什么、什么都不做）：
;   1. 还没接任务：要先完成「金飞任务」（第一段的前置）。
;   2. 宠物栏空位：还没有的 1 级雷尔胖、1 级波波顿、拉斯基各占 1 格（没接任务时第一段要空 3 格）。
;   3. 道具栏空位：饲料 1~2 格；救拉斯基从头做要空 4 格，身上没有不可思议的贝壳再多 1 格（去 24H 大厅领）；最后的白萝卜一直留着，领里拉拉铠还要 1 格；三段不同时占满，取最大的那个。
;   4. 石币：买柯奥产的红萝卜要 3000（第二段还没走到换白萝卜那一步才查）。
;   5. 宠物栏里已有的 1 级雷尔胖、波波顿、拉斯基不能是出战或骑乘中的（交差时不会交）；有不是动物园养的拉斯基要先寄放（里拉拉看到会收走）。
; 会停在哪：哪一段半路停下（缺东西、抓不到、刷怪太久、打输、你停止）这里不往下做，说明停在哪；重新运行会照任务进度接着做，做过的不重做。
let z_bad=0
let z_who=无
let z2ok=0
let z_s1=没做
let z_s2=没做
let z_s3=没做
print 动物园任务连做：先检查，缺什么一次说清楚，不够就停下，什么都不做。
ifquest 动物园任务,已完成,z_fin
; ---- 1. 没接任务：先要金飞任务 ----
let z_new=0
ifquest 动物园任务,进行中,z_c1
let z_new=1
ifquest 金飞任务,已完成,z_c1
print 还没完成「金飞任务」：要先做完金飞任务，才接得到动物园任务。
inc z_bad,1
label z_c1
; ---- 2. 宠物栏空位 ----
let z_pet=3
if z_new,=,1,z_pet_ok
let z_pet=0
ifpet 雷尔胖@1,>=,1,z_pa
inc z_pet,1
label z_pa
ifpet 波波顿@1,>=,1,z_pb
inc z_pet,1
label z_pb
ifpet 拉斯基,>=,1,z_pc
inc z_pet,1
label z_pc
label z_pet_ok
ifpet 空位,>=,z_pet,z_pet_end
print 宠物栏空位不够：还要放 {z_pet} 只（1 级雷尔胖、1 级波波顿、拉斯基里还没有的）。请把多余的宠物放进宠物店寄放后再运行。
inc z_bad,1
label z_pet_end
; ---- 宠物不能是出战 / 骑乘中的；拉斯基要是席格给的那只 ----
ifpet 雷尔胖@1,<,1,z_k1
ifpet 可交:雷尔胖,>=,1,z_k1
print 「雷尔胖」是出战或骑乘中：交差时不会交。请先在宠物栏改成休息再运行。
inc z_bad,1
label z_k1
ifpet 波波顿@1,<,1,z_k2
ifpet 可交:波波顿,>=,1,z_k2
print 「波波顿」是出战或骑乘中：交差时不会交。请先在宠物栏改成休息再运行。
inc z_bad,1
label z_k2
ifpet 拉斯基,<,1,z_k3
ifpet 可交:拉斯基,>=,1,z_k3
print 「拉斯基」是出战或骑乘中：交差时不会交。请先在宠物栏改成休息再运行。
inc z_bad,1
label z_k3
ifpet 拉斯基,<,1,z_k4
ifpet 动物园养的拉斯基,>=,1,z_k4
print 宠物栏里的拉斯基不是动物园养的那只（席格给的才是）：里拉拉看到会收走它。请先把它放进宠物店寄放再运行。
inc z_bad,1
label z_k4
; ---- 3. 道具栏空位：三段各自的峰值，取最大的 ----
itemvar z_free,空位
let z_shell=0
ifitem 不可思议的贝壳,>=,1,z_sh1
let z_shell=1
label z_sh1
let z_rad=0
ifitem 白萝卜,>=,1,z_rd1
let z_rad=1
label z_rd1
; 第一段：没接任务时饲料要 2 格；接了、动物还没抓全，拿饲料要 1 格
let z_b1=0
if z_new,=,0,z_b1a
let z_b1=2
goto z_b1e
label z_b1a
ifpet 雷尔胖@1,<,1,z_b1b
ifpet 波波顿@1,>=,1,z_b1e
label z_b1b
let z_b1=1
label z_b1e
; 第二段：身上有拉斯基只差贝壳；没有白萝卜时（铲子、白萝卜、红萝卜、项圈 / 黑服 / 旗）要 4 格，已经借了铲子要 1 格；有白萝卜只差贝壳
let z_b2=z_shell
ifpet 拉斯基,>=,1,z_b2e
ifitem 白萝卜,>=,1,z_b2e
let z_b2=z_shell+4
ifitem 伯特的铲子,<,1,z_b2e
let z_b2=z_shell+1
label z_b2e
; 第三段：贝壳和最后那颗白萝卜都留在身上，再加里拉拉铠 1 格
let z_b3=z_shell+z_rad
inc z_b3,1
let z_bag=z_b1
if z_b2,<=,z_bag,z_m1
let z_bag=z_b2
label z_m1
if z_b3,<=,z_bag,z_m2
let z_bag=z_b3
label z_m2
if z_free,>=,z_bag,z_bag_ok
print 道具栏空位不够：这次一路上最多同时占 {z_bag} 格，现在只有 {z_free} 格空着。请把不用的东西存进随身寄放（ESC）后再运行。
inc z_bad,1
label z_bag_ok
; ---- 4. 石币：买柯奥产的红萝卜 3000（第二段还没走到换上等白萝卜的才查）----
ifpet 拉斯基,>=,1,z_g_ok
ifitem 上等白萝卜,>=,1,z_g_ok
ifitem 柯奥产的红萝卜,>=,1,z_g_ok
ifitem 项圈,>=,1,z_g_ok
ifitem 黑色的服,>=,1,z_g_ok
ifitem 黑色的旗,>=,1,z_g_ok
ifitem 白萝卜,<,1,z_g_chk
ifitem 伯特的铲子,<,1,z_g_ok
label z_g_chk
check 石币,>=,3000,z_g_ok
print 石币不够：买柯奥产的红萝卜要 3000 以上。
inc z_bad,1
label z_g_ok
if z_bad,=,0,z_go
print 上面有 {z_bad} 项没过：这次什么都没有做。整理好后重新运行就行。
end

; ---------- 检查都过了：按进度依次做 ----------
label z_go
print 检查都过了：做过的跳过，没做过的依次做。
label .log.
ifquest 动物园任务,已完成,z_g3
; ----- 第一段 -----
ifquest 动物园任务,进行中,z_g1c
goto z_g1
label z_g1c
ifpet 雷尔胖@1,<,1,z_g1
ifpet 波波顿@1,<,1,z_g1
print 第一段（接任务、1 级雷尔胖、1 级波波顿）已经做过，跳过。
let z_s1=已经做过，跳过
goto z_g2
label z_g1
print ===== 第一段：接任务、抓 1 级雷尔胖和 1 级波波顿 =====
runscript 沙利斯园长接任务→1级雷尔胖
ifquest 动物园任务,进行中,z_g1d
let z_who=第一段（接任务、抓 1 级雷尔胖和波波顿）
goto z_stop
label z_g1d
ifpet 雷尔胖@1,<,1,z_g1x
ifpet 波波顿@1,>=,1,z_g1ok
label z_g1x
let z_who=第一段（接任务、抓 1 级雷尔胖和波波顿）
goto z_stop
label z_g1ok
let z_s1=这次做完的
; ----- 第二段 -----
label z_g2
print ===== 第二段：救拉斯基 =====
let z2ok=0
runscript 救拉斯基：铲子白萝卜
if z2ok,=,1,z_g2ok
let z_who=第二段（救拉斯基、让里拉拉看到它）
goto z_stop
label z_g2ok
let z_s2=这次做完的
; ----- 第三段 -----
label z_g3
print ===== 第三段：三只回园长交差、领里拉拉铠 =====
runscript 三只回园长交差→里拉拉铠
ifquest 动物园任务,已完成,z_g3ok
let z_who=第三段（交差）
goto z_stop
label z_g3ok
ifitem 里拉拉铠,>=,1,z_g3ar
ifitem 白萝卜,<,1,z_g3ar
let z_who=领里拉拉铠
goto z_stop
label z_g3ar
let z_s3=这次做完的
print ======== 动物园任务连做：总结 ========
print 第一段（接任务、1 级雷尔胖、1 级波波顿）：{z_s1}
print 第二段（救拉斯基）：{z_s2}
print 第三段（交差）：{z_s3}
ifitem 里拉拉铠,>=,1,z_ar
print 里拉拉铠：不在背包里（已经穿在身上，或这次没领到：看上面第三段的提示）。
goto z_end
label z_ar
print 里拉拉铠：在背包里。
label z_end
print 动物园任务做完了。接着可以去做神秘老人任务（伊甸园 (105,96)）、盐矿、水怪、水城爱情故事。
beep
end

; ---------- 任务日志已完成 ----------
label z_fin
ifitem 里拉拉铠,>=,1,z_fin_ok
ifitem 白萝卜,<,1,z_fin_ok
print 动物园任务已经完成，里拉拉铠还没领：只做最后一步。
itemvar z_free,空位
let z_need=1
ifitem 不可思议的贝壳,>=,1,z_fn
inc z_need,1
label z_fn
if z_free,>=,z_need,z_fin_go
print 道具栏空位不够：领里拉拉铠要 {z_need} 格（铠 1 格，身上没有不可思议的贝壳再加 1 格），现在只有 {z_free} 格空着。请存进随身寄放（ESC）后再运行。
end
label z_fin_go
let z_s1=已经做过，跳过
let z_s2=已经做过，跳过
goto z_g3
label z_fin_ok
print 动物园任务已经做完了，不用再跑。
end

label z_stop
print 停在「{z_who}」：它没有做完（停下的原因在上面）。
print 做完的段不会重做；排除问题后重新运行，会从没做完的那段接着做。
end
label .err.
print [异常] 连做脚本出了错，请看上面的提示；重新运行会照任务进度接着做。
end
`,

    "【3.0任务】动物园任务 (沙利斯园长接任务→1级雷尔胖→1级波波顿)": `; 【3.0任务】动物园任务·第一套（jobdaily 第 33 条「动物园任务」，事件 82；原版事件档 npc/add80/eden1/zoo1/{manager82_01,barrel82_*}）
; 原版流程：伊甸园 (31,95) 进伊甸动物园，沙利斯园长 (30,9) 委托找回三只跑掉的动物（拉斯基、1 级雷尔胖、1 级波波顿）→ 三只带回来交差，领布伊胖（宠物）。
; 这一套做：接任务 + 抓到 1 级雷尔胖 + 抓到 1 级波波顿。救拉斯基那一长段是第二套，三只回来交差是第三套。
;   雷尔胖：动物园饲料筒 (43,7) 拿「草食性饲料一号」带在身上，到伊甸园东北山崖 (119..132,57..82) 原地遇敌，会遇到 Lv1 的雷尔胖（组 921，要带着这份饲料才遇得到）；
;   波波顿：饲料筒 (44,8) 拿「肉食性饲料二号」，到伊甸园东南水边 (162..184,170..183)，那里的波波顿 Lv1–70 随机，只要 Lv1 的（组 942，要带着这份饲料；带着别的饲料会遇到别的动物，所以抓完雷尔胖先把饲料丢掉）。
; 抓宠：ASSA 的抓宠方案（抓非1级宠关、猛毒抓宠 = 磨血加放毒，Lv1 的宠血很少，没有毒精灵就直接抓），每场只抓一只，不是 Lv1 的自动逃跑；结束时恢复你原来的开关设定。
; 前置：金飞任务完成（pre）。需要：宠物栏空 3 格（雷尔胖 + 波波顿 + 后面的拉斯基；抓的时候每只前再看一次有没有空位）、背包空 2 格（饲料）、不带分身队进动物园（脚本开头先收掉分身，免得带着队伍出岔子）。
; 会停在：没做金飞、宠物栏 / 背包满、抓宠太久（半小时）没抓到、原地遇敌被 ASSA 的安全设置连续停掉、人物倒下被送回村。重新运行会按已有的宠物 / 饲料接着做。
; 改过的 ASSA 开关：抓非1级宠、猛毒抓宠、自动清包、丢非血肉（开头记下，结束时恢复）；赶路逃跑抓宠时关、抓完开。
; 到伊甸园用快捷传送 qwarp 7000,31,96（动物园门口，伊甸园整层放行），再走进动物园。
call @flags_save
dim t,0
dim resume,0
dim boss_n,0
label .log.
stopeo
call @trip_on
set 自动清包,0
set 丢非血肉,0
ifquest 动物园任务,已完成,q_done
ifquest 动物园任务,进行中,q_doing
ifquest 金飞任务,已完成,s_new
print 要先做完金飞任务，再来接动物园任务。
end

; ---------- 还没接：去园长那里接 ----------
label s_new
ifpet 空位,<,3,petfull3
ifitem 空位,<,2,bagfull
call @clone_clr_ret
call to_zoo
call z_boss
talk 沙利斯园长
waitdlg *,0,6,.err.
call dlg_run
ifquest 动物园任务,进行中,q_doing
print 沙利斯园长没有把任务交给你：看看聊天栏 / 对话内容（前置没做完？）后重跑。
end

; ---------- 进行中：缺哪只动物就去抓哪只 ----------
label q_doing
ifpet 雷尔胖@1,>=,1,s_bo
; ----- 1 级雷尔胖 -----
ifpet 空位,<,1,petfull
ifitem 草食性饲料一号,>=,1,lei_feed
print 去动物园饲料筒拿草食性饲料一号……
ifitem 空位,<,1,bagfull
call @clone_clr_ret
call to_zoo
call z_b1
talk 饲料筒
waitdlg *,0,6,.err.
call dlg_run
ifitem 草食性饲料一号,>=,1,lei_feed
print 没拿到草食性饲料一号（背包满了？饲料筒要在任务进行中才给）。
end
label lei_feed
; 带着别的饲料会遇到别的动物：只留草食性饲料一号
doffitem 肉食性饲料
doffitem 杂食性饲料
doffitem 草食性饲料二号
print 去伊甸园东北山崖抓 1 级雷尔胖（要带着草食性饲料一号才遇得到）……
call to_cliff
lockpet 雷尔胖
call c_on
let t=0
let resume=0
eo
label lei_w
ifpet 雷尔胖@1,>=,1,lei_ok
iffight lei_b
goto lei_c
label lei_b
let resume=0
label lei_c
ifpet 空位,<,1,lei_full
check 地图,!=,7000,lost
inc t
if t,>,1800,c_slow
check 原地遇敌,=,0,lei_re
delay 1000
goto lei_w
label lei_re
inc resume
if resume,>,8,c_paused
stopeo
heal 80
delay 1500
eo
goto lei_w
label lei_full
call c_off
goto petfull
label lei_ok
call c_off
doffitem 草食性饲料一号
print 抓到 1 级雷尔胖了。
; ----- 1 级波波顿 -----
label s_bo
ifpet 波波顿@1,>=,1,s_both
ifpet 空位,<,1,petfull
ifitem 肉食性饲料二号,>=,1,bo_feed
print 去动物园饲料筒拿肉食性饲料二号……
ifitem 空位,<,1,bagfull
call @clone_clr_ret
call to_zoo
call z_b4
talk 饲料筒
waitdlg *,0,6,.err.
call dlg_run
ifitem 肉食性饲料二号,>=,1,bo_feed
print 没拿到肉食性饲料二号（背包满了？）。
end
label bo_feed
; 水边带着草食性饲料会多出别的动物，波波顿更难遇到：只留肉食性饲料二号
doffitem 草食性饲料
doffitem 杂食性饲料
doffitem 肉食性饲料一号
print 去伊甸园东南水边抓 1 级波波顿（那里的波波顿 Lv1–70 随机，只要 Lv1 的，多遇几次）……
call to_water
lockpet 波波顿
call c_on
let t=0
let resume=0
eo
label bo_w
ifpet 波波顿@1,>=,1,bo_ok
iffight bo_b
goto bo_c
label bo_b
let resume=0
label bo_c
ifpet 空位,<,1,bo_full
check 地图,!=,7000,lost
inc t
if t,>,1800,c_slow
check 原地遇敌,=,0,bo_re
delay 1000
goto bo_w
label bo_re
inc resume
if resume,>,8,c_paused
stopeo
heal 80
delay 1500
eo
goto bo_w
label bo_full
call c_off
goto petfull
label bo_ok
call c_off
doffitem 肉食性饲料二号
print 抓到 1 级波波顿了。
label s_both
print 1 级雷尔胖和 1 级波波顿都在身上了：接着跑「动物园任务 (救拉斯基…)」那一套；三只都找齐后跑「(三只回园长交差…)」。
end
label q_done
print 动物园任务已经完成了，不用再跑。
end

; ---------- 提示 ----------
label petfull3
print 宠物栏要空 3 格（雷尔胖、波波顿，再加后面救出来的拉斯基）：把宠物放进宠物店寄放 / 放生后原地重跑，会接着做。
end
label petfull
print 宠物栏没有空位了，放不下抓到的动物：把多余的宠物寄放后原地重跑，会接着做。
end
label bagfull
print 背包没有空位（饲料要占格）：整理后原地重跑，会接着做。
end
label lost
call c_off
print 人物倒下被送回村了（或离开了抓宠的地方）：补给后重新运行，会接着抓。
end
label c_slow
call c_off
print 抓了半小时还没抓到：看看人物 / 宠物状态、是不是带着别的饲料（只能带这一种）后重跑，会接着抓。
end
label c_paused
call c_off
print 原地遇敌一直被 ASSA 的安全设置停掉（人物血少、出战宠倒下）：补给后重跑会接着抓。
end

; ---------- 抓宠开关 ----------
label c_on
set 抓非1级宠,0
set 猛毒抓宠,1
set 抓一只,1
set 自动抓宠,1
set 赶路逃跑,0
heal 80
return
label c_off
stopeo
set 自动抓宠,0
lockpet
set 抓一只,0
set 赶路逃跑,1
call @flags_restore
set 自动清包,0
set 丢非血肉,0
return

; ---------- 对话：一页一页翻到关掉（遇到一模一样的两页，dlgauto 会以为没翻动而停手，所以停了就再来） ----------
label dlg_run
let dr=0
label dr_loop
inc dr
if dr,>,6,dr_end
dlgauto YES,6,none
delay 300
ifdlg ??,dr_loop
label dr_end
delay 300
return

; ---------- 进动物园（7001）：快捷传送到门口再走进去 ----------
label to_zoo
ifmap 7001,tz_ret
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
chmap 31,95,30,.err.
waitmap 7001,8,.err.
label tz_ret
return

; ---------- 动物园里的路（7001，从门口进来的 (21,58) 起） ----------
label z_boss
ifmap 7001,z_boss_on
goto z_boss_start
label z_boss_on
ifpos 30,11,6,z_boss_p3
ifpos 23,16,6,z_boss_p2
ifpos 22,30,6,z_boss_p1
ifpos 21,44,6,z_boss_p0
label z_boss_start
label z_boss_p0
walkpos 21,44
label z_boss_p1
walkpos 22,30
label z_boss_p2
walkpos 23,16
label z_boss_p3
walkpos 30,11
label z_boss_end
return
label z_b1
ifmap 7001,z_b1_on
goto z_b1_start
label z_b1_on
ifpos 42,7,6,z_b1_p4
ifpos 37,7,6,z_b1_p3
ifpos 23,16,6,z_b1_p2
ifpos 22,30,6,z_b1_p1
ifpos 21,44,6,z_b1_p0
label z_b1_start
label z_b1_p0
walkpos 21,44
label z_b1_p1
walkpos 22,30
label z_b1_p2
walkpos 23,16
label z_b1_p3
walkpos 37,7
label z_b1_p4
walkpos 42,7
label z_b1_end
return
label z_b4
ifmap 7001,z_b4_on
goto z_b4_start
label z_b4_on
ifpos 45,8,6,z_b4_p4
ifpos 37,7,6,z_b4_p3
ifpos 23,16,6,z_b4_p2
ifpos 22,30,6,z_b4_p1
ifpos 21,44,6,z_b4_p0
label z_b4_start
label z_b4_p0
walkpos 21,44
label z_b4_p1
walkpos 22,30
label z_b4_p2
walkpos 23,16
label z_b4_p3
walkpos 37,7
label z_b4_p4
walkpos 45,8
label z_b4_end
return

; ---------- 伊甸园里的路 ----------
label to_cliff
ifmap 7000,to_cliff_on
goto to_cliff_far
label to_cliff_on
ifpos 120,60,6,to_cliff_p8
ifpos 112,56,6,to_cliff_p7
ifpos 98,54,6,to_cliff_p6
ifpos 84,49,6,to_cliff_p5
ifpos 70,60,6,to_cliff_p4
ifpos 56,74,6,to_cliff_p3
ifpos 42,88,6,to_cliff_p2
ifpos 33,96,6,to_cliff_p1
ifpos 32,96,6,to_cliff_p0
label to_cliff_far
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
label to_cliff_p0
walkpos 32,96
label to_cliff_p1
walkpos 33,96
label to_cliff_p2
walkpos 42,88
label to_cliff_p3
walkpos 56,74
label to_cliff_p4
walkpos 70,60
label to_cliff_p5
walkpos 84,49
label to_cliff_p6
walkpos 98,54
label to_cliff_p7
walkpos 112,56
label to_cliff_p8
walkpos 120,60
return

label to_water
ifmap 7000,to_water_on
goto to_water_far
label to_water_on
ifpos 165,172,6,to_water_p11
ifpos 155,163,6,to_water_p10
ifpos 141,163,6,to_water_p9
ifpos 127,153,6,to_water_p8
ifpos 113,142,6,to_water_p7
ifpos 99,138,6,to_water_p6
ifpos 85,137,6,to_water_p5
ifpos 75,127,6,to_water_p4
ifpos 61,113,6,to_water_p3
ifpos 47,104,6,to_water_p2
ifpos 33,96,6,to_water_p1
ifpos 32,96,6,to_water_p0
label to_water_far
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
label to_water_p0
walkpos 32,96
label to_water_p1
walkpos 33,96
label to_water_p2
walkpos 47,104
label to_water_p3
walkpos 61,113
label to_water_p4
walkpos 75,127
label to_water_p5
walkpos 85,137
label to_water_p6
walkpos 99,138
label to_water_p7
walkpos 113,142
label to_water_p8
walkpos 127,153
label to_water_p9
walkpos 141,163
label to_water_p10
walkpos 155,163
label to_water_p11
walkpos 165,172
return

label .end.
call @flags_restore
end
label .err.
stopeo
print 走路、对话或抓宠没有按预期完成：补给后原地重跑，会按任务进度接着做。
end
`,

    "【3.0任务】动物园任务 (救拉斯基：铲子白萝卜→里拉拉啦啦→项圈黑服黑旗→席格)": `; 【3.0任务】动物园任务·第二套「救拉斯基」（事件 83；原版事件档 npc/add80/eden1/zoo2/{event83_1a 里拉拉, event83_2a 园丁, event83_3~9 萝卜, event83_17 少年, event83_18/19 席格}）
; 原版流程：动物园任务进行中、身上带着「不可思议的贝壳」，伊甸园的白兔「里拉拉」（点它：接下委托）→ 园丁伯特 (171,72) 说「铲子」借铲子 → 用铲子在菜园 (175..179,73..75) 的白萝卜上挖，
;   挖到好的才行（挖到的白萝卜好坏随机，要园丁看了说「还不算太差」才算好）→ 24H 大厅旁的柯奥村特产品贩卖员买「柯奥产的红萝卜」→ 好白萝卜加红萝卜找园丁说「啦啦」换「上等白萝卜」
;   → 带着它找里拉拉说「啦啦」，一共 7 次，它每说一次就换一个地方（伊甸园 15 个点 + 7 间屋子）；第 7 次之后它要看到格尔希洛的「项圈」（伊甸园西南林务处 (18..32,150..164) 打凶悍的格尔希洛B 掉落）
;   → 说「啦啦」→ 再说「啦啦」→ 要「黑色的服」（伊甸园 (98..118,140..149) 打不良少年C 掉落）→ 说「啦啦」→ 要拉斯基：伊甸园 (21,63) 进伊甸地下通道，少年 (21,10) 送到第二层，
;   2~4 层遇敌打不良少年A 拿「黑色的旗」，第五层 (8,7) 席格头目战（9 个手下），打赢送到 60045，再和席格说话领到拉斯基 → 带拉斯基找里拉拉说「啦啦」（第一次没有拉斯基它不理）。
; 注意（里拉拉的脾气）：不能「点」它——点了它会换位置；身上带着铲子、挖到的白萝卜、红萝卜时找它，会连白萝卜（连同进度）一起踩烂，所以脚本找它之前先把铲子、红萝卜丢掉；
;   第一次接委托才点它，之后都是站在它旁边面向它「说话」（聊天栏打「啦啦」）。进度记在背包里那颗「白萝卜」的编号上，名字都一样，脚本靠里拉拉第一句话的内容认出现在到哪一步。
; 这一套做完：身上有拉斯基（宠物）加最后一颗白萝卜；回动物园交差是第三套。
; 前置：动物园任务进行中（第一套已接任务，最好 1 级雷尔胖和 1 级波波顿也已抓好）。
; 需要：背包空 4 格（铲子、白萝卜、红萝卜、项圈 / 黑服 / 旗轮流占）、宠物栏空 1 格（拉斯基）、不能组队（少年只放单人；打席格头目才叫分身）、石币 3000 以上（红萝卜）。
; 刷怪要不要叫分身：默认叫分身凑 5 人再刷（用户 2026-11-28 定：这几种怪都很强，单人刷一件要 2 到 20 分钟）；想单人刷就把下面的 let 刷怪分身=是 改成「否」。分身在要单人走的地方之前与脚本结束时自动收掉。
; 要刷的东西（有上限与提示）：项圈、黑色的服、黑色的旗都是怪物掉的（千分之五十 / 五十 / 一百），原地遇敌打到掉为止，各最多约 40 分钟；这几种怪都很强（Lv70–90，一场最多五只），
;   默认叫分身一起打；打不赢就先练强再来。
; 席格头目战：补满血 → 骑上骑宠 → 叫分身凑 5 人 → 开打；打输解散分身重来；打赢不自己解散。
; 会停在：没带贝壳又领不到、背包 / 宠物栏满、钱不够、刷怪太久、人物倒下被送回村、头目连输。重新运行会按背包里的东西、宠物、所在楼层接着做。
; 改过的 ASSA 开关：自动清包、丢非血肉（任务道具不能被清掉；开头记下，结束时恢复）；赶路逃跑刷怪时关、走路时开。
call @flags_save
dim t,0
dim resume,0
dim boss_n,0
dim lr_n,0
dim gd_n,0
dim gd_t,0
dim dr,0
dim steps,0
dim digs,0
dim sh,0
let 刷怪分身=是
let lmode=2
let gmode=0
label .log.
stopeo
call @trip_on
set 自动清包,0
set 丢非血肉,0
ifquest 动物园任务,已完成,q_done
ifquest 动物园任务,进行中,q_doing
print 动物园任务还没接：先跑第一套「(沙利斯园长接任务→1级雷尔胖→1级波波顿)」。
end

label q_doing
; ---- 人在伊甸地下通道里：接着走 ----
ifmap 60045,p45
ifmap 60044,p44
ifmap 60043,p43
ifmap 60042,p42
ifmap 60041,p41
ifmap 60040,p40
; ---- 按身上的东西看现在到哪一步 ----
ifpet 拉斯基,>=,1,lala_loop
ifitem 黑色的旗,>=,1,passage
ifitem 黑色的服,>=,1,lala_loop
ifitem 项圈,>=,1,lala_loop
ifitem 上等白萝卜,>=,1,lala_loop
ifitem 白萝卜,<,1,s0
ifitem 伯特的铲子,>=,1,s_verify
goto lala_loop

; ========== 还没拿到白萝卜：借铲子、挖白萝卜、买红萝卜、换上等白萝卜 ==========
label s0
call @get_shell
ifitem 空位,<,4,bagfull
ifitem 伯特的铲子,>=,1,s_dig
let sh=0
label s_sh
let gmode=0
call gd_find
say 铲子
waitdlg *,0,5,s_noreq
call dlg_run
ifitem 伯特的铲子,>=,1,s_dig
print 园丁没有借铲子给你：看看聊天栏 / 对话内容（背包满了？）后重跑。
end
label s_noreq
; 园丁不理「铲子」：救拉斯基的委托（事件 83）还没接，先去点里拉拉（只有这一次点它），再回来
inc sh
if sh,>,2,s_nosh
print 先去找里拉拉接下救拉斯基的委托……
call req83
goto s_sh
label s_nosh
print 园丁一直不回应「铲子」：看看动物园任务是不是进行中、身上有没有不可思议的贝壳后重跑。
end

; ---------- 挖白萝卜（站 (176,74) 对着 (176,73) 那株：五分之一是好的）；挖到一颗就拿去给园丁看，不好的丢掉重挖 ----------
label s_dig
call to_garden
let digs=0
label s_dig_loop
inc digs
if digs,>,80,dig_many
walkpos 176,74
talk 白萝卜
waitdlg *,0,6,.err.
call dlg_run
ifitem 白萝卜,>=,1,s_verify
ifitem 空位,<,1,bagfull
goto s_dig_loop
label dig_many
print 挖了 80 次还是没挖到好白萝卜：看看铲子还在不在、背包满不满后重跑。
end

; ---------- 拿给园丁看：「还不算太差」是好的，「笑死我了」是不好的（丢掉重挖）；他说「最好的白萝卜都拿给你了」是身上其实已经有他给的白萝卜 ----------
label s_verify
let gmode=1
call gd_find
waitdlg *,0,6,.err.
ifdlg 还不算太差,s_good
ifdlg 笑死我了,s_bad
ifdlg 最好的白萝卜都拿给你了,s_stage
call dlg_run
print 园丁对这颗白萝卜说了没见过的话：请自己看看，重跑会再来一次。
end
label s_stage
call dlg_run
goto lala_loop
label s_bad
call dlg_run
doffitem 白萝卜
delay 600
goto s_dig_loop
label s_good
call dlg_run
; ---------- 买柯奥产的红萝卜（柯奥村特产品贩卖员，原版在 24H 大厅也有，这里去柯奥村买）----------
ifitem 柯奥产的红萝卜,>=,1,s_exch
ifstone <,3000,nomoney
print 好白萝卜到手了：去柯奥村买一个「柯奥产的红萝卜」……
qwarp 1100,50,93
waitmap 1100,8,.err.
delay 500
call koa_walk
talk 特产品贩卖员
delay 1000
button 买
delay 800
buy 柯奥产的红萝卜,1
delay 800
button 离开
delay 500
button 离开
delay 500
ifitem 柯奥产的红萝卜,>=,1,s_exch
print 没买到柯奥产的红萝卜（石币不够？背包满了？）：看看聊天栏后重跑。
end
; ---------- 好白萝卜 + 红萝卜拿给园丁说「啦啦」换上等白萝卜 ----------
label s_exch
let gmode=0
call gd_find
say 啦啦
waitdlg *,0,6,.err.
call dlg_run
ifitem 上等白萝卜,>=,1,s_ex_ok
print 园丁没有换给你上等白萝卜（白萝卜不是好的？）：丢掉重挖。
doffitem 白萝卜
goto s_dig
label s_ex_ok
print 拿到园丁的上等白萝卜了：把铲子留在园子里，去找里拉拉。
doffitem 伯特的铲子
delay 500

; ========== 里拉拉：说「啦啦」，它每说一次就换地方 ==========
label lala_loop
call @get_shell
; 带着铲子、红萝卜、挖到的白萝卜找它，它会连进度一起踩烂：先丢掉铲子和红萝卜
doffitem 伯特的铲子
doffitem 红萝卜
let steps=0
label lala_next
inc steps
if steps,>,60,toomany
let lmode=2
call lr_find
say 啦啦
waitdlg *,0,8,.err.
ifdlg （嗅,L_adv
ifdlg 喂喂喂,L_adv
ifdlg 你又来,L_adv
ifdlg 你这个人类也太顽固了吧,L_adv
ifdlg 你家乡那边的人,L_adv
ifdlg 你不是想要赶快找到拉拉吗,L_need_collar
ifdlg 不正是那群凶恶的格尔希洛的项圈吗,L_adv
ifdlg 你还是执意要找到拉拉吗,L_adv
ifdlg 拉拉呢,L_need_cloth
ifdlg 你手上的这件衣服是,L_adv
ifdlg 你还没找到拉拉吗,L_need_pet
ifdlg 拉拉啊拉拉,L_done
ifdlg 把拉拉卖到哪里去了,L_done
ifdlg 从什么地方找来这只拉斯基,L_wild
ifdlg 又是你,L_none
call dlg_run
print 里拉拉说了没见过的话：看看对话内容后重跑。
end
label L_adv
call dlg_run
print 里拉拉这一段说完了，它又换地方了，接着找……
delay 600
goto lala_next
label L_none
call dlg_run
print 里拉拉不理你：身上没有它要的东西（白萝卜被踩烂了？）。拿着上等白萝卜才能往下走：重跑会从头判断。
end
label L_wild
call dlg_run
print 带了野生的拉斯基给里拉拉看（它会收走重来）：那不是动物园的拉斯基，要席格给的才行。
end
label L_done
call dlg_run
let z2ok=1
print 里拉拉看到拉斯基了：拉斯基这一步做完了（身上有拉斯基加最后一颗白萝卜）。接着回动物园找沙利斯园长交差（第三套）。
end

; ========== 要项圈：伊甸园西南林务处 (18..32,150..164) 打凶悍的格尔希洛B（Lv80–90，要带着手上的白萝卜才遇得到）==========
label L_need_collar
call dlg_run
label farm_collar
print 里拉拉要看到格尔希洛的项圈才肯继续：去伊甸园西南林务处一带打凶悍的格尔希洛，打到掉项圈为止（千分之五十）……
call @clone_clr_ret
call to_collar
call f_prep
call f_on
let t=0
let resume=0
eo
label fc_w
ifitem 项圈,>=,1,fc_ok
iffight fc_b
goto fc_c
label fc_b
let resume=0
label fc_c
check 地图,!=,7000,lost
if 刷怪分身,!=,是|1,fc_pt
check 队伍人数,>=,3,fc_pt
; 分身队被打散了（本体逃跑过、倒下过）：奖励要「本场打赢、人物还活着」才发，单人打很久不掉；停下来重新叫齐（头目战那一套准备）再接着刷
stopeo
call @boss_on
eo
label fc_pt
inc t
if t,>,2400,f_slow
check 原地遇敌,=,0,fc_re
delay 1000
goto fc_w
label fc_re
inc resume
if resume,>,200,f_paused
stopeo
heal 80
delay 1500
eo
goto fc_w
label fc_ok
call f_off
call @clone_clr_ret
print 拿到项圈了，回去找里拉拉。
goto lala_next

; ========== 要黑色的服：伊甸园 (98..118,140..149) 打不良少年C（Lv70–80，要带着手上的白萝卜）==========
label L_need_cloth
call dlg_run
label farm_cloth
print 里拉拉要看到黑色的服才肯继续：去伊甸园 (98..118,140..149) 打不良少年C，打到掉黑色的服为止（千分之五十）……
call @clone_clr_ret
call to_cloth
call f_prep
call f_on
let t=0
let resume=0
eo
label fh_w
ifitem 黑色的服,>=,1,fh_ok
iffight fh_b
goto fh_c
label fh_b
let resume=0
label fh_c
check 地图,!=,7000,lost
if 刷怪分身,!=,是|1,fh_pt
check 队伍人数,>=,3,fh_pt
; 分身队被打散了（本体逃跑过、倒下过）：奖励要「本场打赢、人物还活着」才发，单人打很久不掉；停下来重新叫齐（头目战那一套准备）再接着刷
stopeo
call @boss_on
eo
label fh_pt
inc t
if t,>,2400,f_slow
check 原地遇敌,=,0,fh_re
delay 1000
goto fh_w
label fh_re
inc resume
if resume,>,200,f_paused
stopeo
heal 80
delay 1500
eo
goto fh_w
label fh_ok
call f_off
call @clone_clr_ret
print 拿到黑色的服了，回去找里拉拉。
goto lala_next

; ========== 要拉斯基：伊甸地下通道（少年送到第二层 → 打不良少年A 拿黑色的旗 → 第五层席格头目战 → 60045 席格给拉斯基）==========
label L_need_pet
call dlg_run
print 里拉拉要看到拉斯基才肯说下去：去伊甸地下通道（伊甸园 (21,63) 进）救拉斯基……
label passage
ifpet 空位,<,1,petfull
call @clone_clr_ret
ifmap 60045,p45
ifmap 60044,p44
ifmap 60043,p43
ifmap 60042,p42
ifmap 60041,p41
ifmap 60040,p40
call to_passage
label p40
; 少年只放单人
call @clone_clr_ret
ifpet 空位,<,1,petfull
call p40_go
talk 少年
waitdlg *,0,6,.err.
call dlg_run
waitmap 60041,8,p40_no
label p41
call p41_go
waitmap 60042,10,.err.
delay 500
label p42
ifitem 黑色的旗,>=,1,p42_down
call p42_stand
call farm_flag
label p42_down
call p42_go
waitmap 60043,10,.err.
delay 500
label p43
ifitem 黑色的旗,>=,1,p43_down
call farm_flag
label p43_down
call p43_go
waitmap 60044,10,.err.
delay 500
label p44
ifitem 黑色的旗,>=,1,p44_ok
; 没有旗，席格不跟你打：退回 60043 刷
call p44_back
waitmap 60043,10,.err.
goto p43
label p44_ok
call p44_go
label boss_fight
call @boss_on
talk 席格
waitdlg *,0,6,.err.
dlgauto YES,6,none
; 战斗时间不算在等待里：打赢马上送到 60045，25 秒还在原地就是打输了
waitmap 60045,25,boss_lose
call @boss_off
goto p45
label boss_lose
ifmap 60045,boss_won
call @boss_retry
ifmap 60044,boss_fight
print 没有打赢席格，被送回去了：补给后重新运行会接着走（旗被收走的话要重新刷）。
end
label boss_won
call @boss_off
label p45
ifpet 空位,<,1,petfull
talk 席格
waitdlg *,0,6,.err.
call dlg_run
ifpet 拉斯基,>=,1,p45_got
print 席格没有把拉斯基交给你（宠物栏满了？）：看看聊天栏后重跑。
end
label p45_got
print 拿到拉斯基了：用快捷传送离开地下通道（60045 的出口格 (0,6) 在资料里被接回 60043 (35,34)，要绕回上面三层才出得去），回去找里拉拉。
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
goto lala_loop
label p40_no
print 少年没有送你下去（要先带着最后一颗白萝卜、里拉拉要你救拉斯基这一步才行）：重跑会重新判断。
end

; ---------- 刷黑色的旗：2~4 层的怪（不良少年A 掉，千分之一百）----------
label farm_flag
print 原地遇敌打不良少年A，打到掉黑色的旗为止（千分之一百）……
call f_prep
call f_on
let t=0
let resume=0
eo
label ff_w
ifitem 黑色的旗,>=,1,ff_ok
iffight ff_b
goto ff_c
label ff_b
let resume=0
label ff_c
ifmap 60041,ff_fl
ifmap 60042,ff_fl
ifmap 60043,ff_fl
goto lost
label ff_fl
if 刷怪分身,!=,是|1,ff_pt
check 队伍人数,>=,3,ff_pt
; 分身队被打散了（本体逃跑过、倒下过）：奖励要「本场打赢、人物还活着」才发，单人打很久不掉；停下来重新叫齐（头目战那一套准备）再接着刷
stopeo
call @boss_on
eo
label ff_pt
inc t
if t,>,2400,f_slow
check 原地遇敌,=,0,ff_re
delay 1000
goto ff_w
label ff_re
inc resume
if resume,>,200,f_paused
stopeo
heal 80
delay 1500
eo
goto ff_w
label ff_ok
call f_off
print 拿到黑色的旗了。
return

; ---------- 刷怪前准备：默认叫分身凑 5 人再刷（这几种怪太强、一场最多十只，单人打很慢）；把开头的 let 刷怪分身=是 改成「否」就只补满血、骑上骑宠单人刷 ----------
label f_prep
if 刷怪分身,=,是|1,f_prep_clone
call @boss_solo
return
label f_prep_clone
call @boss_on
return

; ---------- 刷怪开关 ----------
label f_on
set 赶路逃跑,0
; 刷怪不抓宠：面板上的「自动抓宠」开着的话，遇到没有 1 级的怪就逃跑，本体一逃跑分身队就散了（脚本结束时外挂改回原来的）
set 自动抓宠,0
heal 80
return
label f_off
stopeo
set 赶路逃跑,1
return

label lost
call f_off
print 人物倒下被送回村了（或离开了刷怪的地方）：补给后重新运行，会接着刷。
end
label f_slow
call f_off
print 刷了 40 分钟还没掉到：怪太强打不赢的话先练强再来（或把人物、宠物的装备换好）；重跑会接着刷。
end
label f_paused
call f_off
print 原地遇敌一直被 ASSA 的安全设置停掉（人物血少、出战宠倒下）：补给后重跑会接着刷。
end

; ---------- 提示 ----------
label q_done
print 动物园任务已经完成了，不用再救拉斯基；如果还没领里拉拉铠，跑第三套「(三只回园长交差→里拉拉铠)」。
end
label petfull
print 宠物栏没有空位，放不下拉斯基：把宠物寄放后原地重跑，会接着做。
end
label bagfull
print 背包空位不够（要空 4 格：铲子、白萝卜、红萝卜、项圈 / 黑服 / 旗）：整理后原地重跑，会接着做。
end
label nomoney
print 石币不够买红萝卜（要 3000 以上）：补一点石币后重跑。
end
label toomany
print 找里拉拉说了 60 次话还没走到头：看看对话内容后重跑。
end

; ---------- 对话：一页一页翻到关掉（遇到一模一样的两页，dlgauto 会以为没翻动而停手，所以停了就再来） ----------
label dlg_run
let dr=0
label dr_loop
inc dr
if dr,>,6,dr_end
dlgauto YES,6,none
delay 300
ifdlg ??,dr_loop
label dr_end
delay 300
return

; ---------- 第一次接委托：找到里拉拉点它（lmode=1）----------
label req83
let lmode=1
call lr_find
talk 里拉拉
waitdlg *,0,6,.err.
call dlg_run
let lmode=2
return


; ---------- 伊甸园里的路（7000） ----------

label to_garden
ifmap 7000,to_garden_on
goto to_garden_far
label to_garden_on
ifpos 176,76,6,to_garden_p13
ifpos 172,85,6,to_garden_p12
ifpos 162,99,6,to_garden_p11
ifpos 159,110,6,to_garden_p10
ifpos 145,110,6,to_garden_p9
ifpos 131,105,6,to_garden_p8
ifpos 117,98,6,to_garden_p7
ifpos 103,99,6,to_garden_p6
ifpos 89,103,6,to_garden_p5
ifpos 75,100,6,to_garden_p4
ifpos 61,109,6,to_garden_p3
ifpos 47,104,6,to_garden_p2
ifpos 33,96,6,to_garden_p1
ifpos 32,96,6,to_garden_p0
label to_garden_far
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
label to_garden_p0
walkpos 32,96
label to_garden_p1
walkpos 33,96
label to_garden_p2
walkpos 47,104
label to_garden_p3
walkpos 61,109
label to_garden_p4
walkpos 75,100
label to_garden_p5
walkpos 89,103
label to_garden_p6
walkpos 103,99
label to_garden_p7
walkpos 117,98
label to_garden_p8
walkpos 131,105
label to_garden_p9
walkpos 145,110
label to_garden_p10
walkpos 159,110
label to_garden_p11
walkpos 162,99
label to_garden_p12
walkpos 172,85
label to_garden_p13
walkpos 176,76
return

label to_collar
ifmap 7000,to_collar_on
goto to_collar_far
label to_collar_on
ifpos 24,151,6,to_collar_p4
ifpos 30,145,6,to_collar_p3
ifpos 42,131,6,to_collar_p2
ifpos 36,117,6,to_collar_p1
ifpos 34,110,6,to_collar_p0
label to_collar_far
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
label to_collar_p0
walkpos 34,110
label to_collar_p1
walkpos 36,117
label to_collar_p2
walkpos 42,131
label to_collar_p3
walkpos 30,145
label to_collar_p4
walkpos 24,151
return

label to_cloth
ifmap 7000,to_cloth_on
goto to_cloth_far
label to_cloth_on
ifpos 108,145,6,to_cloth_p7
ifpos 99,138,6,to_cloth_p6
ifpos 85,137,6,to_cloth_p5
ifpos 75,127,6,to_cloth_p4
ifpos 61,113,6,to_cloth_p3
ifpos 47,104,6,to_cloth_p2
ifpos 33,96,6,to_cloth_p1
ifpos 32,96,6,to_cloth_p0
label to_cloth_far
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
label to_cloth_p0
walkpos 32,96
label to_cloth_p1
walkpos 33,96
label to_cloth_p2
walkpos 47,104
label to_cloth_p3
walkpos 61,113
label to_cloth_p4
walkpos 75,127
label to_cloth_p5
walkpos 85,137
label to_cloth_p6
walkpos 99,138
label to_cloth_p7
walkpos 108,145
return

label to_passage
ifmap 7000,to_passage_on
goto to_passage_far
label to_passage_on
ifpos 22,77,6,to_passage_p1
ifpos 22,91,6,to_passage_p0
label to_passage_far
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
label to_passage_p0
walkpos 22,91
label to_passage_p1
walkpos 22,77
chmap 21,63,25,.err.
waitmap 60040,10,.err.
return

; ---------- 柯奥村（买红萝卜）----------

label koa_walk
ifmap 1100,koa_walk_on
goto koa_walk_start
label koa_walk_on
ifpos 59,50,6,koa_walk_p3
ifpos 56,53,6,koa_walk_p2
ifpos 48,67,6,koa_walk_p1
ifpos 48,81,6,koa_walk_p0
label koa_walk_start
label koa_walk_p0
walkpos 48,81
label koa_walk_p1
walkpos 48,67
label koa_walk_p2
walkpos 56,53
label koa_walk_p3
walkpos 59,50
label koa_walk_end
return

; ---------- 伊甸地下通道 ----------

label p40_go
ifmap 60040,p40_go_on
goto p40_go_start
label p40_go_on
ifpos 20,12,6,p40_go_p1
ifpos 16,18,6,p40_go_p0
label p40_go_start
label p40_go_p0
walkpos 16,18
label p40_go_p1
walkpos 20,12
label p40_go_end
return

label p41_go
ifmap 60041,p41_go_on
goto p41_go_start
label p41_go_on
ifpos 44,34,6,p41_go_p2
ifpos 31,24,6,p41_go_p1
ifpos 17,21,6,p41_go_p0
label p41_go_start
label p41_go_p0
walkpos 17,21
label p41_go_p1
walkpos 31,24
label p41_go_p2
walkpos 44,34
label p41_go_end
chmap 48,34,25,.err.
return

label p42_stand
ifmap 60042,p42_stand_on
goto p42_stand_start
label p42_stand_on
ifpos 6,17,6,p42_stand_p1
ifpos 1,17,6,p42_stand_p0
label p42_stand_start
label p42_stand_p0
walkpos 1,17
label p42_stand_p1
walkpos 6,17
label p42_stand_end
return

label p42_go
ifmap 60042,p42_go_on
goto p42_go_start
label p42_go_on
ifpos 26,37,6,p42_go_p1
ifpos 20,23,6,p42_go_p0
label p42_go_start
label p42_go_p0
walkpos 20,23
label p42_go_p1
walkpos 26,37
label p42_go_end
chmap 32,49,25,.err.
return

label p43_go
ifmap 60043,p43_go_on
goto p43_go_start
label p43_go_on
ifpos 28,27,6,p43_go_p2
ifpos 28,15,6,p43_go_p1
ifpos 17,4,6,p43_go_p0
label p43_go_start
label p43_go_p0
walkpos 17,4
label p43_go_p1
walkpos 28,15
label p43_go_p2
walkpos 28,27
label p43_go_end
chmap 35,34,25,.err.
return

label p44_go
ifmap 60044,p44_go_on
goto p44_go_start
label p44_go_on
ifpos 8,8,6,p44_go_p1
ifpos 1,6,6,p44_go_p0
label p44_go_start
label p44_go_p0
walkpos 1,6
label p44_go_p1
walkpos 8,8
label p44_go_end
return

label p44_back
walkpos 1,6
chmap 0,6,25,.err.
return

; ===== 找园丁（子程序）：call gd_find；gmode=1 点到它就回来（对话框留着，让调用的人看第一页）；gmode=0 关掉对话框再转向它（接着可以说话）=====
label gd_find
let gd_n=0
ifmap 7000,gd_on
goto gd_far
label gd_on
ifnpc 园丁,gd_vis
label gd_far
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
walkpos 32,96
walkpos 33,96
walkpos 47,104
walkpos 61,109
walkpos 75,100
walkpos 89,103
walkpos 103,99
walkpos 117,98
walkpos 131,105
walkpos 145,110
walkpos 159,110
walkpos 162,99
walkpos 172,85
walkpos 173,75
label gd_c0
ifnpc 园丁,gd_vis
inc gd_n
if gd_n,>,10,gd_none
walkpos 184,80
walkpos 186,68
walkpos 186,60
label gd_c1
ifnpc 园丁,gd_vis
inc gd_n
if gd_n,>,10,gd_none
walkpos 186,74
walkpos 186,88
walkpos 186,102
walkpos 186,108
walkpos 184,110
label gd_c2
ifnpc 园丁,gd_vis
inc gd_n
if gd_n,>,10,gd_none
walkpos 173,124
walkpos 169,130
walkpos 168,131
walkpos 157,144
walkpos 146,146
label gd_c3
ifnpc 园丁,gd_vis
inc gd_n
if gd_n,>,10,gd_none
walkpos 145,132
walkpos 144,118
walkpos 136,104
walkpos 136,100
walkpos 136,99
walkpos 136,98
walkpos 136,97
walkpos 136,96
walkpos 134,93
label gd_c4
ifnpc 园丁,gd_vis
inc gd_n
if gd_n,>,10,gd_none
walkpos 136,95
walkpos 136,96
walkpos 136,97
walkpos 136,98
walkpos 136,99
walkpos 139,110
walkpos 153,110
walkpos 162,105
walkpos 166,91
walkpos 176,77
walkpos 173,75
goto gd_c0
label gd_vis
let gd_t=0
label gd_again
talk 园丁
delay 900
if gmode,=,1,gd_ret
ifdlg ??,gd_close
goto gd_turn
label gd_close
call dlg_run
label gd_turn
ifnpc 园丁,A,gd_fA
ifnpc 园丁,B,gd_fB
ifnpc 园丁,C,gd_fC
ifnpc 园丁,D,gd_fD
ifnpc 园丁,E,gd_fE
ifnpc 园丁,F,gd_fF
ifnpc 园丁,G,gd_fG
ifnpc 园丁,H,gd_fH
inc gd_t
if gd_t,>,3,gd_noadj
goto gd_again
label gd_noadj
print 走到园丁身边了却没站到紧邻的一格（被别的东西挡住了？）：请站到他旁边重跑。
end
label gd_fA
turn A
goto gd_ret
label gd_fB
turn B
goto gd_ret
label gd_fC
turn C
goto gd_ret
label gd_fD
turn D
goto gd_ret
label gd_fE
turn E
goto gd_ret
label gd_fF
turn F
goto gd_ret
label gd_fG
turn G
goto gd_ret
label gd_fH
turn H
goto gd_ret
label gd_ret
delay 300
return
label gd_none
print 绕了伊甸园五个地方都没看到园丁（家在 (171,72) 的菜园）：请自己找到他再重跑。
end

; ===== 找里拉拉（子程序）：call lr_find；lmode=1 点它（talk）、lmode=2 说「啦啦」；回来时站在它旁边并面向它 =====
; 它每说一次就 NpcWarp 到 22 个点之一（7000 的 15 个户外点 + 7 间屋子），从最近的点往后逐点看，最多找两圈
label lr_find
let lr_n=0
ifmap 7018,lr_i1
ifmap 7016,lr_i6
ifmap 7017,lr_i11
ifmap 7010,lr_i13
ifmap 7011,lr_i15
ifmap 7013,lr_i19
ifmap 7012,lr_i22
ifmap 7000,lr_on
goto lr_far
label lr_on
ifpos 35,98,4,lr_c0
ifpos 44,61,4,lr_c2
ifpos 81,66,4,lr_c3
ifpos 83,38,4,lr_c4
ifpos 109,51,4,lr_c5
ifpos 107,98,4,lr_c7
ifpos 132,96,4,lr_c8
ifpos 171,102,4,lr_c9
ifpos 179,120,4,lr_c10
ifpos 166,162,4,lr_c12
ifpos 147,142,4,lr_c14
ifpos 122,138,4,lr_c16
ifpos 132,181,4,lr_c17
ifpos 102,181,4,lr_c18
ifpos 58,140,4,lr_c20
ifpos 21,116,4,lr_c21
label lr_far
; 不在任何一个点附近：先传到伊甸园动物园门口，从第一个点开始找
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
walkpos 35,98
goto lr_c0
; ---- 第 0 站：('o', (35, 97)) ----
label lr_p0
inc lr_n
if lr_n,>,46,lr_none
walkpos 39,116
walkpos 40,115
walkpos 40,103
walkpos 35,98
label lr_c0
ifnpc 里拉拉,E,lr_hit
; ---- 第 1 站：('r', '7018') ----
label lr_p1
inc lr_n
if lr_n,>,46,lr_none
walkpos 40,86
walkpos 38,76
walkpos 37,75
chmap 36,74,25,.err.
waitmap 7018,10,.err.
label lr_i1
walkpos 7,13
walkpos 2,3
label lr_c1
ifnpc 里拉拉,E,lr_hit
walkpos 9,12
walkpos 8,13
chmap 7,14,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 2 站：('o', (44, 60)) ----
label lr_p2
inc lr_n
if lr_n,>,46,lr_none
walkpos 37,75
walkpos 38,74
walkpos 41,64
walkpos 44,61
label lr_c2
ifnpc 里拉拉,E,lr_hit
; ---- 第 3 站：('sp',) ----
label lr_p3
inc lr_n
if lr_n,>,46,lr_none
walkpos 58,60
walkpos 60,60
walkpos 61,61
walkpos 62,61
walkpos 63,60
walkpos 77,62
walkpos 81,66
label lr_c3
if lmode,=,2,lr_s3
ifnpc 里拉拉,lr_hitsp
label lr_s3
; ---- 第 4 站：('o', (83, 37)) ----
label lr_p4
inc lr_n
if lr_n,>,46,lr_none
walkpos 82,52
walkpos 83,38
label lr_c4
ifnpc 里拉拉,E,lr_hit
; ---- 第 5 站：('o', (109, 50)) ----
label lr_p5
inc lr_n
if lr_n,>,46,lr_none
walkpos 96,51
walkpos 109,56
walkpos 109,51
label lr_c5
ifnpc 里拉拉,E,lr_hit
; ---- 第 6 站：('r', '7016') ----
label lr_p6
inc lr_n
if lr_n,>,46,lr_none
walkpos 112,61
chmap 112,62,25,.err.
waitmap 7016,10,.err.
label lr_i6
walkpos 1,9
walkpos 8,12
label lr_c6
ifnpc 里拉拉,E,lr_hit
walkpos 2,11
walkpos 1,10
chmap 0,9,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 7 站：('o', (107, 97)) ----
label lr_p7
inc lr_n
if lr_n,>,46,lr_none
walkpos 111,63
walkpos 112,64
walkpos 118,78
walkpos 106,92
walkpos 107,98
label lr_c7
ifnpc 里拉拉,E,lr_hit
; ---- 第 8 站：('o', (132, 95)) ----
label lr_p8
inc lr_n
if lr_n,>,46,lr_none
walkpos 121,88
walkpos 132,96
label lr_c8
ifnpc 里拉拉,E,lr_hit
; ---- 第 9 站：('o', (171, 101)) ----
label lr_p9
inc lr_n
if lr_n,>,46,lr_none
walkpos 135,99
walkpos 139,110
walkpos 153,110
walkpos 167,106
walkpos 171,102
label lr_c9
ifnpc 里拉拉,E,lr_hit
; ---- 第 10 站：('o', (179, 119)) ----
label lr_p10
inc lr_n
if lr_n,>,46,lr_none
walkpos 183,116
walkpos 179,120
label lr_c10
ifnpc 里拉拉,E,lr_hit
; ---- 第 11 站：('r', '7017') ----
label lr_p11
inc lr_n
if lr_n,>,46,lr_none
walkpos 169,131
chmap 169,132,25,.err.
waitmap 7017,10,.err.
label lr_i11
walkpos 1,7
walkpos 13,3
label lr_c11
ifnpc 里拉拉,E,lr_hit
walkpos 2,9
walkpos 1,8
chmap 0,7,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 12 站：('o', (166, 161)) ----
label lr_p12
inc lr_n
if lr_n,>,46,lr_none
walkpos 168,133
walkpos 169,134
walkpos 167,148
walkpos 165,161
walkpos 166,162
label lr_c12
ifnpc 里拉拉,E,lr_hit
; ---- 第 13 站：('r', '7010') ----
label lr_p13
inc lr_n
if lr_n,>,46,lr_none
walkpos 161,149
walkpos 156,144
walkpos 155,143
chmap 154,142,25,.err.
waitmap 7010,10,.err.
label lr_i13
walkpos 8,16
walkpos 14,3
label lr_c13
ifnpc 里拉拉,E,lr_hit
walkpos 10,15
walkpos 9,16
chmap 8,17,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 14 站：('o', (147, 141)) ----
label lr_p14
inc lr_n
if lr_n,>,46,lr_none
walkpos 153,143
walkpos 147,142
label lr_c14
ifnpc 里拉拉,E,lr_hit
; ---- 第 15 站：('r', '7011') ----
label lr_p15
inc lr_n
if lr_n,>,46,lr_none
walkpos 142,144
walkpos 141,143
chmap 140,142,25,.err.
waitmap 7011,10,.err.
label lr_i15
walkpos 4,13
walkpos 3,13
walkpos 0,13
label lr_c15
ifnpc 里拉拉,E,lr_hit
walkpos 3,12
walkpos 4,13
chmap 4,14,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 16 站：('o', (122, 137)) ----
label lr_p16
inc lr_n
if lr_n,>,46,lr_none
walkpos 139,143
walkpos 125,141
walkpos 122,138
label lr_c16
ifnpc 里拉拉,E,lr_hit
; ---- 第 17 站：('o', (132, 180)) ----
label lr_p17
inc lr_n
if lr_n,>,46,lr_none
walkpos 133,152
walkpos 140,166
walkpos 133,180
walkpos 132,181
label lr_c17
ifnpc 里拉拉,E,lr_hit
; ---- 第 18 站：('o', (102, 180)) ----
label lr_p18
inc lr_n
if lr_n,>,46,lr_none
walkpos 118,186
walkpos 104,183
walkpos 102,181
label lr_c18
ifnpc 里拉拉,E,lr_hit
; ---- 第 19 站：('r', '7013') ----
label lr_p19
inc lr_n
if lr_n,>,46,lr_none
walkpos 88,175
walkpos 74,166
walkpos 60,158
walkpos 46,156
walkpos 45,164
walkpos 46,164
walkpos 47,165
walkpos 48,165
walkpos 49,164
walkpos 53,165
chmap 54,165,25,.err.
waitmap 7013,10,.err.
label lr_i19
walkpos 13,18
walkpos 7,5
walkpos 7,4
label lr_c19
ifnpc 里拉拉,E,lr_hit
walkpos 15,17
walkpos 14,18
chmap 13,19,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 20 站：('o', (58, 139)) ----
label lr_p20
inc lr_n
if lr_n,>,46,lr_none
walkpos 53,166
walkpos 45,166
walkpos 46,152
walkpos 58,140
label lr_c20
ifnpc 里拉拉,E,lr_hit
; ---- 第 21 站：('o', (21, 115)) ----
label lr_p21
inc lr_n
if lr_n,>,46,lr_none
walkpos 44,139
walkpos 30,125
walkpos 21,116
label lr_c21
ifnpc 里拉拉,E,lr_hit
; ---- 第 22 站：('r', '7012') ----
label lr_p22
inc lr_n
if lr_n,>,46,lr_none
walkpos 35,115
walkpos 37,115
chmap 38,115,25,.err.
waitmap 7012,10,.err.
label lr_i22
walkpos 13,23
walkpos 10,10
label lr_c22
ifnpc 里拉拉,E,lr_hit
walkpos 15,22
walkpos 14,23
chmap 13,24,25,.err.
waitmap 7000,10,.err.
delay 400
goto lr_p0
label lr_hit
turn E
delay 300
return
label lr_hitsp
return
label lr_none
print 绕了两圈伊甸园（22 个点）都没看到里拉拉：看一眼任务一览（ESC）里的提示，它写着里拉拉现在的位置。若写的是「肉店 屋里 (0,1)」：那是原版资料的笔误（事件档 event83_1a 的 NpcWarp 把 7011.0.12 写成 7011.0.1），它被送进了墙里，谁都走不到它旁边，只能请开发者处理；别的位置就站到它旁边重跑。
end


label .end.
call @flags_restore
end
label .err.
stopeo
print 走路、对话、刷怪或头目战没有按预期完成：补给后原地重跑，会按任务进度接着做。
end
`,

    "【3.0任务】动物园任务 (三只回园长交差→里拉拉铠)": `; 【3.0任务】动物园任务·第三套「交差」（事件 82 结；原版事件档 npc/add80/eden1/zoo1/manager82_01，里拉拉 zoo2/event83_1a）
; 原版流程：身上有 1 级雷尔胖、1 级波波顿、拉斯基（救回来的，宠物名「动物园养的拉斯基」）→ 带回动物园交给沙利斯园长 (30,9)，三只收走，给「布伊胖」（宠物）→ 任务完成；
;   拿着不可思议的贝壳和最后一颗白萝卜（救拉斯基时里拉拉给的）再去找里拉拉说「啦啦」，它给「里拉拉铠」（防+40 敏+10）。
; 交宠物是不可逆的：交出去就没了。按规范只交「刚抓到 / 刚救出来」且不是出战、不是骑乘的那三只；脚本交之前会先停下来问你（点「续跑」才交；不想交的先放进宠物店寄放）。
;   不想每次确认，把下面 let 交宠=问我 的「问我」改成「直接交」。
; 前置：第一、二套做完，三只动物都在身上；背包空 1 格（里拉拉铠）；宠物栏交完会空出来，领布伊胖放得下（交之前先看一下，有宠物栏满的就停下提示）。
; 里拉拉铠要找里拉拉：它每次说话换地方（22 个点），脚本逐点找，找到后站在它旁边面向它「说话」（不能点它）；找之前把铲子、红萝卜丢掉（会被它踩烂）。没带贝壳会去 24H 大厅领。
; 会停在：三只不齐或有出战 / 骑乘中的、背包 / 宠物栏满、园长没收。重新运行会按任务进度接着做（任务做完了就只剩里拉拉铠）。
let 交宠=问我
call @flags_save
dim lr_n,0
dim dr,0
dim boss_n,0
let lmode=2
label .log.
stopeo
call @trip_on
ifquest 动物园任务,已完成,t_done
ifquest 动物园任务,进行中,t_doing
print 动物园任务还没接（或前置金飞没做）：先跑第一、二套。
end

; ---------- 进行中：三只都在才交 ----------
label t_doing
ifpet 雷尔胖@1,<,1,t_miss
ifpet 波波顿@1,<,1,t_miss
ifpet 拉斯基,<,1,t_miss
ifpet 可交:雷尔胖,<,1,t_busy
ifpet 可交:波波顿,<,1,t_busy
ifpet 可交:拉斯基,<,1,t_busy
; 带着野生的拉斯基会被收走重来：身上只留动物园养的那只（名字「动物园养的拉斯基」）
ifpet 动物园养的拉斯基,<,1,t_wild
; 领布伊胖用的宠物栏：交出三只会腾出三格，一般放得下
if 交宠,=,直接交|1,t_go
pause 要把 1 级雷尔胖、1 级波波顿、动物园养的拉斯基交给沙利斯园长，换一只布伊胖（交了就没了；出战中、骑乘中的不会交，不想交的先寄放；确认就点续跑，不要就停止脚本）
; 暂停时可能动过宠物：再确认一次三只都还在
ifpet 可交:雷尔胖,<,1,t_busy
ifpet 可交:波波顿,<,1,t_busy
ifpet 可交:拉斯基,<,1,t_busy
label t_go
call to_zoo
call z_boss
talk 沙利斯园长
waitdlg *,0,6,.err.
call dlg_run
ifquest 动物园任务,已完成,t_done
print 沙利斯园长没有收下三只动物：看看聊天栏 / 对话内容（出战或骑乘中的不会收；宠物栏满放不下布伊胖）后重跑。
end
label t_miss
print 三只动物不齐：要 1 级雷尔胖、1 级波波顿（第一套）和动物园养的拉斯基（第二套）都在宠物栏里（不是出战 / 骑乘中）才能交差。
end
label t_busy
print 要交的小动物里有设成出战或骑乘的：先把它们改成休息（宠物栏里点它），或把别的宠物换成出战，再重跑。
end
label t_wild
print 身上的拉斯基不是动物园养的那只（野生的会被里拉拉收走）：要救拉斯基第二套里席格给的那只才行。
end

; ---------- 做完了：领里拉拉铠 ----------
label t_done
ifitem 里拉拉铠,>=,1,t_all
ifitem 白萝卜,<,1,t_noradish
print 任务做完了：拿最后一颗白萝卜去找里拉拉说「啦啦」领里拉拉铠……
ifitem 空位,<,1,bagfull
call @get_shell
; 带着铲子、红萝卜找它会被踩烂：先丢掉
doffitem 伯特的铲子
doffitem 红萝卜
let lmode=2
call lr_find
say 啦啦
waitdlg *,0,8,.err.
call dlg_run
ifitem 里拉拉铠,>=,1,t_all
print 里拉拉没有给里拉拉铠：看看对话内容（贝壳、白萝卜都要带着；铠已经穿在身上也算领过了）后重跑。
end
label t_noradish
print 动物园任务已完成。身上没有最后一颗白萝卜和里拉拉铠：铠已经领过（或穿在身上了），或白萝卜被里拉拉踩烂了（那就没法再领）。
end
label t_all
print 动物园任务完成了，里拉拉铠也领到了（在背包里）。接着可以去做神秘老人任务（伊甸园 (105,96)）、盐矿、水怪、水城爱情故事。
end
label bagfull
print 背包没有空位，放不下里拉拉铠：整理后原地重跑，会接着做。
end

; ---------- 对话：一页一页翻到关掉 ----------
label dlg_run
let dr=0
label dr_loop
inc dr
if dr,>,6,dr_end
dlgauto YES,6,none
delay 300
ifdlg ??,dr_loop
label dr_end
delay 300
return

; ---------- 进动物园（7001）：快捷传送到门口再走进去 ----------
label to_zoo
ifmap 7001,tz_ret
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
chmap 31,95,30,.err.
waitmap 7001,8,.err.
label tz_ret
return

; ---------- 动物园里的路（7001） ----------
label z_boss
ifmap 7001,z_boss_on
goto z_boss_start
label z_boss_on
ifpos 30,11,6,z_boss_p3
ifpos 23,16,6,z_boss_p2
ifpos 22,30,6,z_boss_p1
ifpos 21,44,6,z_boss_p0
label z_boss_start
label z_boss_p0
walkpos 21,44
label z_boss_p1
walkpos 22,30
label z_boss_p2
walkpos 23,16
label z_boss_p3
walkpos 30,11
label z_boss_end
return

; ===== 找里拉拉（子程序）：call lr_find；lmode=1 点它（talk）、lmode=2 说「啦啦」；回来时站在它旁边并面向它 =====
; 它每说一次就 NpcWarp 到 22 个点之一（7000 的 15 个户外点 + 7 间屋子），从最近的点往后逐点看，最多找两圈
label lr_find
let lr_n=0
ifmap 7018,lr_i1
ifmap 7016,lr_i6
ifmap 7017,lr_i11
ifmap 7010,lr_i13
ifmap 7011,lr_i15
ifmap 7013,lr_i19
ifmap 7012,lr_i22
ifmap 7000,lr_on
goto lr_far
label lr_on
ifpos 35,98,4,lr_c0
ifpos 44,61,4,lr_c2
ifpos 81,66,4,lr_c3
ifpos 83,38,4,lr_c4
ifpos 109,51,4,lr_c5
ifpos 107,98,4,lr_c7
ifpos 132,96,4,lr_c8
ifpos 171,102,4,lr_c9
ifpos 179,120,4,lr_c10
ifpos 166,162,4,lr_c12
ifpos 147,142,4,lr_c14
ifpos 122,138,4,lr_c16
ifpos 132,181,4,lr_c17
ifpos 102,181,4,lr_c18
ifpos 58,140,4,lr_c20
ifpos 21,116,4,lr_c21
label lr_far
; 不在任何一个点附近：先传到伊甸园动物园门口，从第一个点开始找
qwarp 7000,31,96
waitmap 7000,8,.err.
delay 500
walkpos 35,98
goto lr_c0
; ---- 第 0 站：('o', (35, 97)) ----
label lr_p0
inc lr_n
if lr_n,>,46,lr_none
walkpos 39,116
walkpos 40,115
walkpos 40,103
walkpos 35,98
label lr_c0
ifnpc 里拉拉,E,lr_hit
; ---- 第 1 站：('r', '7018') ----
label lr_p1
inc lr_n
if lr_n,>,46,lr_none
walkpos 40,86
walkpos 38,76
walkpos 37,75
chmap 36,74,25,.err.
waitmap 7018,10,.err.
label lr_i1
walkpos 7,13
walkpos 2,3
label lr_c1
ifnpc 里拉拉,E,lr_hit
walkpos 9,12
walkpos 8,13
chmap 7,14,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 2 站：('o', (44, 60)) ----
label lr_p2
inc lr_n
if lr_n,>,46,lr_none
walkpos 37,75
walkpos 38,74
walkpos 41,64
walkpos 44,61
label lr_c2
ifnpc 里拉拉,E,lr_hit
; ---- 第 3 站：('sp',) ----
label lr_p3
inc lr_n
if lr_n,>,46,lr_none
walkpos 58,60
walkpos 60,60
walkpos 61,61
walkpos 62,61
walkpos 63,60
walkpos 77,62
walkpos 81,66
label lr_c3
if lmode,=,2,lr_s3
ifnpc 里拉拉,lr_hitsp
label lr_s3
; ---- 第 4 站：('o', (83, 37)) ----
label lr_p4
inc lr_n
if lr_n,>,46,lr_none
walkpos 82,52
walkpos 83,38
label lr_c4
ifnpc 里拉拉,E,lr_hit
; ---- 第 5 站：('o', (109, 50)) ----
label lr_p5
inc lr_n
if lr_n,>,46,lr_none
walkpos 96,51
walkpos 109,56
walkpos 109,51
label lr_c5
ifnpc 里拉拉,E,lr_hit
; ---- 第 6 站：('r', '7016') ----
label lr_p6
inc lr_n
if lr_n,>,46,lr_none
walkpos 112,61
chmap 112,62,25,.err.
waitmap 7016,10,.err.
label lr_i6
walkpos 1,9
walkpos 8,12
label lr_c6
ifnpc 里拉拉,E,lr_hit
walkpos 2,11
walkpos 1,10
chmap 0,9,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 7 站：('o', (107, 97)) ----
label lr_p7
inc lr_n
if lr_n,>,46,lr_none
walkpos 111,63
walkpos 112,64
walkpos 118,78
walkpos 106,92
walkpos 107,98
label lr_c7
ifnpc 里拉拉,E,lr_hit
; ---- 第 8 站：('o', (132, 95)) ----
label lr_p8
inc lr_n
if lr_n,>,46,lr_none
walkpos 121,88
walkpos 132,96
label lr_c8
ifnpc 里拉拉,E,lr_hit
; ---- 第 9 站：('o', (171, 101)) ----
label lr_p9
inc lr_n
if lr_n,>,46,lr_none
walkpos 135,99
walkpos 139,110
walkpos 153,110
walkpos 167,106
walkpos 171,102
label lr_c9
ifnpc 里拉拉,E,lr_hit
; ---- 第 10 站：('o', (179, 119)) ----
label lr_p10
inc lr_n
if lr_n,>,46,lr_none
walkpos 183,116
walkpos 179,120
label lr_c10
ifnpc 里拉拉,E,lr_hit
; ---- 第 11 站：('r', '7017') ----
label lr_p11
inc lr_n
if lr_n,>,46,lr_none
walkpos 169,131
chmap 169,132,25,.err.
waitmap 7017,10,.err.
label lr_i11
walkpos 1,7
walkpos 13,3
label lr_c11
ifnpc 里拉拉,E,lr_hit
walkpos 2,9
walkpos 1,8
chmap 0,7,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 12 站：('o', (166, 161)) ----
label lr_p12
inc lr_n
if lr_n,>,46,lr_none
walkpos 168,133
walkpos 169,134
walkpos 167,148
walkpos 165,161
walkpos 166,162
label lr_c12
ifnpc 里拉拉,E,lr_hit
; ---- 第 13 站：('r', '7010') ----
label lr_p13
inc lr_n
if lr_n,>,46,lr_none
walkpos 161,149
walkpos 156,144
walkpos 155,143
chmap 154,142,25,.err.
waitmap 7010,10,.err.
label lr_i13
walkpos 8,16
walkpos 14,3
label lr_c13
ifnpc 里拉拉,E,lr_hit
walkpos 10,15
walkpos 9,16
chmap 8,17,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 14 站：('o', (147, 141)) ----
label lr_p14
inc lr_n
if lr_n,>,46,lr_none
walkpos 153,143
walkpos 147,142
label lr_c14
ifnpc 里拉拉,E,lr_hit
; ---- 第 15 站：('r', '7011') ----
label lr_p15
inc lr_n
if lr_n,>,46,lr_none
walkpos 142,144
walkpos 141,143
chmap 140,142,25,.err.
waitmap 7011,10,.err.
label lr_i15
walkpos 4,13
walkpos 3,13
walkpos 0,13
label lr_c15
ifnpc 里拉拉,E,lr_hit
walkpos 3,12
walkpos 4,13
chmap 4,14,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 16 站：('o', (122, 137)) ----
label lr_p16
inc lr_n
if lr_n,>,46,lr_none
walkpos 139,143
walkpos 125,141
walkpos 122,138
label lr_c16
ifnpc 里拉拉,E,lr_hit
; ---- 第 17 站：('o', (132, 180)) ----
label lr_p17
inc lr_n
if lr_n,>,46,lr_none
walkpos 133,152
walkpos 140,166
walkpos 133,180
walkpos 132,181
label lr_c17
ifnpc 里拉拉,E,lr_hit
; ---- 第 18 站：('o', (102, 180)) ----
label lr_p18
inc lr_n
if lr_n,>,46,lr_none
walkpos 118,186
walkpos 104,183
walkpos 102,181
label lr_c18
ifnpc 里拉拉,E,lr_hit
; ---- 第 19 站：('r', '7013') ----
label lr_p19
inc lr_n
if lr_n,>,46,lr_none
walkpos 88,175
walkpos 74,166
walkpos 60,158
walkpos 46,156
walkpos 45,164
walkpos 46,164
walkpos 47,165
walkpos 48,165
walkpos 49,164
walkpos 53,165
chmap 54,165,25,.err.
waitmap 7013,10,.err.
label lr_i19
walkpos 13,18
walkpos 7,5
walkpos 7,4
label lr_c19
ifnpc 里拉拉,E,lr_hit
walkpos 15,17
walkpos 14,18
chmap 13,19,25,.err.
waitmap 7000,10,.err.
delay 400
; ---- 第 20 站：('o', (58, 139)) ----
label lr_p20
inc lr_n
if lr_n,>,46,lr_none
walkpos 53,166
walkpos 45,166
walkpos 46,152
walkpos 58,140
label lr_c20
ifnpc 里拉拉,E,lr_hit
; ---- 第 21 站：('o', (21, 115)) ----
label lr_p21
inc lr_n
if lr_n,>,46,lr_none
walkpos 44,139
walkpos 30,125
walkpos 21,116
label lr_c21
ifnpc 里拉拉,E,lr_hit
; ---- 第 22 站：('r', '7012') ----
label lr_p22
inc lr_n
if lr_n,>,46,lr_none
walkpos 35,115
walkpos 37,115
chmap 38,115,25,.err.
waitmap 7012,10,.err.
label lr_i22
walkpos 13,23
walkpos 10,10
label lr_c22
ifnpc 里拉拉,E,lr_hit
walkpos 15,22
walkpos 14,23
chmap 13,24,25,.err.
waitmap 7000,10,.err.
delay 400
goto lr_p0
label lr_hit
turn E
delay 300
return
label lr_hitsp
return
label lr_none
print 绕了两圈伊甸园（22 个点）都没看到里拉拉：看一眼任务一览（ESC）里的提示，它写着里拉拉现在的位置。若写的是「肉店 屋里 (0,1)」：那是原版资料的笔误（事件档 event83_1a 的 NpcWarp 把 7011.0.12 写成 7011.0.1），它被送进了墙里，谁都走不到它旁边，只能请开发者处理；别的位置就站到它旁边重跑。
end

label .end.
call @flags_restore
end
label .err.
stopeo
print 走路、对话没有按预期完成：补给后原地重跑，会按任务进度接着做。
end
`,

  },
};
