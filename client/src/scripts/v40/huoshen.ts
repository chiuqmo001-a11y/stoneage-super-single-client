// 4.0 任务「火神祭任务」的行动脚本（事件 110：德夫、祭司拉法特、火山洞窟四层的火山怪）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "火神祭任务",
  pre: ["成人礼","金飞任务"],
  scripts: {
    "【4.0任务】火神祭任务 (德夫→拉法特火把→火山洞窟四层取四种肉→交德夫)": `; 【4.0任务】火神祭任务（jobdaily 第 40 条「火神祭任务」，事件 110；原版事件档 npc/eden3/offer/druve、larfart；遇敌 battle/encount 842~845、group 995~998）
; 原版流程：人物 91 级以上、做完成人礼和金飞任务 → 弗烈顿火城 (59,110) 进民房找受伤的德夫 (13,10) 接任务（事件 110）→ 火山祭坛 (22,21) 的祭司拉法特给「圣火火把」
;   → 带着火把进火山洞窟：一层打火山拉斯基、二层火山瑞德宝、三层火山耶普鲁、四层火山贝洛波波，各掉一种肉（身上没有火把这四种怪不会出现）
;   → 回民房找德夫交四种肉，领「熔岩斧」（事件 110 完成，任务完成）。火把只烧一个小时，熄灭了要回拉法特换新的（他会收走身上已打到的肉，要重新打齐）。
; 前置：人物 91 级以上；做完成人礼、金飞任务。背包要空 6 格（火把 1、四种肉 4、熔岩斧 1）。不能组队（脚本开头会收回分身）。
; 会停在：等级 / 前置没到、背包满、人物倒下两次、传送不过去。耶普鲁的肉掉率最低，要多打一阵；火把可能中途熄灭，脚本每 480 轮会回拉法特看一次。
; 每层开刷前补满人宠的血、骑上骑宠（不叫分身）。
; 阶段判断：看任务日志「火神祭任务」、背包里四种肉和圣火火把；断点续跑从所在楼层接着走。不改 ASSA 的开关（肉是任务道具，自动吃肉、丢肉都不会动它们）。
label .log.
stopeo
call @trip_on
call @clone_clr_ret
set 只打,0
let torch_n=0
ifquest 火神祭任务,已完成,q_done
ifquest 火神祭任务,进行中,q_doing
; ---------- 还没接 ----------
check 人物等级,<,91,low_lv
ifquest 成人礼,已完成,pre1
print 还不能做火神祭任务：要先做完成人礼。
end
label pre1
ifquest 金飞任务,已完成,pre2
print 还不能做火神祭任务：要先做完金飞任务。
end
label pre2
ifitem 空位,<,6,bagfull
call go_druve
ifquest 火神祭任务,进行中,q_doing
print 德夫没有派任务：人物要 91 级以上、做完成人礼和金飞任务；看聊天栏提示后重跑。
end

; ---------- 进行中 ----------
label q_doing
ifitem 火山拉斯基的肉,<,1,chk_torch
ifitem 火山瑞德宝的肉,<,1,chk_torch
ifitem 火山耶普鲁的肉,<,1,chk_torch
ifitem 火山贝洛波波的肉,<,1,chk_torch
goto deliver
label chk_torch
ifitem 圣火火把,>=,1,farm_pick
goto get_torch

; ---------- 去火山祭坛找拉法特领圣火火把 ----------
label get_torch
ifitem 空位,<,1,bagfull
ifmap 7302,la_talk
qwarp 7302,22,22
waitmap 7302,10,.err.
delay 600
label la_talk
talk 拉法特
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 圣火火把,>=,1,t_ok
print 拉法特没有给火把：背包满了的话整理后重跑，原地重跑会接着做。
end
label t_ok
let torch_n=0
goto q_doing
; 火把可能熄灭了（同名的火把分不出亮灭）：回拉法特说一次话，亮着的他不会动，熄灭的会换新的（并收走已打到的肉，下面会重新打）
label torch_refresh
let torch_n=0
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 火把烧了很久了：回拉法特那里看一下有没有熄灭（熄灭了会换新火把，已打到的肉要重打）。
goto get_torch

; ---------- 按缺的肉挑楼层 ----------
label farm_pick
ifitem 火山拉斯基的肉,<,1,f1_go
ifitem 火山瑞德宝的肉,<,1,f2_go
ifitem 火山耶普鲁的肉,<,1,f3_go
ifitem 火山贝洛波波的肉,<,1,f4_go
goto q_doing

label f1_go
ifmap 60338,f1_here
qwarp 60338,25,25
waitmap 60338,10,.err.
delay 600
heal 60
label f1_here
ifitem 空位,<,1,bagfull
print 火山洞窟第 1 层：打「火山拉斯基」拿「火山拉斯基的肉」（掉率高）
; 原地打道具的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
set 赶路逃跑,0
set 只打,火山拉斯基
set 够数停遇敌,火山拉斯基的肉,1
let fn=0
label f1_loop
ifitem 火山拉斯基的肉,>=,1,f1_ok
ifmap 60338,f1_chk
goto lost
label f1_chk
check 战败次数,>=,2,dead
inc torch_n
if torch_n,>,480,torch_refresh
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开，保证真的开着
inc fn
if fn,<,10,f1_go2
let fn=0
stopeo
label f1_go2
eo
delay 3000
goto f1_loop
label f1_ok
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 拿到「火山拉斯基的肉」了。
delay 1200
goto farm_pick

label f2_go
ifmap 60339,f2_here
ifmap 60338,f2_a
ifmap 60340,f2_q
ifmap 60341,f2_q
label f2_q
qwarp 60338,25,25
waitmap 60338,10,.err.
delay 600
label f2_a
call hs1_in
label f2_here
ifitem 空位,<,1,bagfull
print 火山洞窟第 2 层：打「火山瑞德宝」拿「火山瑞德宝的肉」（约一半掉）
; 原地打道具的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
set 赶路逃跑,0
set 只打,火山瑞德宝
set 够数停遇敌,火山瑞德宝的肉,1
let fn=0
label f2_loop
ifitem 火山瑞德宝的肉,>=,1,f2_ok
ifmap 60339,f2_chk
goto lost
label f2_chk
check 战败次数,>=,2,dead
inc torch_n
if torch_n,>,480,torch_refresh
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开，保证真的开着
inc fn
if fn,<,10,f2_go2
let fn=0
stopeo
label f2_go2
eo
delay 3000
goto f2_loop
label f2_ok
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 拿到「火山瑞德宝的肉」了。
delay 1200
goto farm_pick

label f3_go
ifmap 60340,f3_here
ifmap 60339,f3_a
ifmap 60338,f3_b
ifmap 60341,f3_q
label f3_q
qwarp 60338,25,25
waitmap 60338,10,.err.
delay 600
label f3_b
call hs1_in
label f3_a
call hs2_in
label f3_here
ifitem 空位,<,1,bagfull
print 火山洞窟第 3 层：打「火山耶普鲁」拿「火山耶普鲁的肉」（掉率最低，怪也爱逃跑，要打很久）
; 原地打道具的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
set 赶路逃跑,0
set 只打,火山耶普鲁
set 够数停遇敌,火山耶普鲁的肉,1
let fn=0
label f3_loop
ifitem 火山耶普鲁的肉,>=,1,f3_ok
ifmap 60340,f3_chk
goto lost
label f3_chk
check 战败次数,>=,2,dead
inc torch_n
if torch_n,>,480,torch_refresh
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开，保证真的开着
inc fn
if fn,<,10,f3_go2
let fn=0
stopeo
label f3_go2
eo
delay 3000
goto f3_loop
label f3_ok
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 拿到「火山耶普鲁的肉」了。
delay 1200
goto farm_pick

label f4_go
ifmap 60341,f4_here
ifmap 60340,f4_c
ifmap 60339,f4_a
ifmap 60338,f4_b
label f4_q
qwarp 60338,25,25
waitmap 60338,10,.err.
delay 600
label f4_b
call hs1_in
label f4_a
call hs2_in
label f4_c
call hs3_in
label f4_here
ifitem 空位,<,1,bagfull
print 火山洞窟第 4 层：打「火山贝洛波波」拿「火山贝洛波波的肉」（掉率高）
; 原地打道具的准头目：开刷前补满血、骑上骑宠，不叫分身
call @boss_solo
set 赶路逃跑,0
set 只打,火山贝洛波波
set 够数停遇敌,火山贝洛波波的肉,1
let fn=0
label f4_loop
ifitem 火山贝洛波波的肉,>=,1,f4_ok
ifmap 60341,f4_chk
goto lost
label f4_chk
check 战败次数,>=,2,dead
inc torch_n
if torch_n,>,480,torch_refresh
; 一路逃跑也会挨打：打怪前先补血（血太少 ASSA 会自己关掉原地遇敌，就会一直停在这里）
heal 80
; 人物战败后服务端会悄悄关掉原地遇敌、不通知这边，这边还以为开着：每隔十轮先关一次再开，保证真的开着
inc fn
if fn,<,10,f4_go2
let fn=0
stopeo
label f4_go2
eo
delay 3000
goto f4_loop
label f4_ok
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 拿到「火山贝洛波波的肉」了。
delay 1200
goto farm_pick

; ---------- 楼梯：一层到二层、二层到三层、三层到四层（从所在位置接着走） ----------
label hs1_in
ifpos 42,10,8,hs13
ifpos 42,25,8,hs12
ifpos 41,40,8,hs11
ifpos 27,40,8,hs10
label hs1_go
label hs10
walkpos 27,40
label hs11
walkpos 41,40
label hs12
walkpos 42,25
label hs13
walkpos 42,10
chmap 45,3,25,.err.
waitmap 60339,10,.err.
heal 60
return
label hs2_in
ifpos 45,23,8,hs21
ifpos 38,8,8,hs20
label hs2_go
label hs20
walkpos 38,8
label hs21
walkpos 45,23
chmap 45,28,25,.err.
waitmap 60340,10,.err.
heal 60
return
label hs3_in
ifpos 10,11,8,hs33
ifpos 18,20,8,hs32
ifpos 33,14,8,hs31
ifpos 38,23,8,hs30
label hs3_go
label hs30
walkpos 38,23
label hs31
walkpos 33,14
label hs32
walkpos 18,20
label hs33
walkpos 10,11
chmap 15,4,25,.err.
waitmap 60341,10,.err.
heal 60
return

; ---------- 回火城民房找德夫（在路上哪一段就从哪一段接着走） ----------
label go_druve
ifmap 7303,dv_talk
ifmap 7300,hw_in
qwarp 7300,39,48
waitmap 7300,10,.err.
delay 600
label hw_in
ifpos 56,108,8,hw3
ifpos 42,93,8,hw2
ifpos 31,78,8,hw1
ifpos 24,63,8,hw0
label hw_go
label hw0
walkpos 24,63
label hw1
walkpos 31,78
label hw2
walkpos 42,93
label hw3
walkpos 56,108
chmap 59,110,25,.err.
waitmap 7303,10,.err.
label dv_talk
talk 德夫
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
return

label deliver
ifitem 空位,<,1,bagfull
print 四种肉备齐了：回火城民房找德夫交肉。
call go_druve
ifquest 火神祭任务,已完成,q_done
print 德夫没有收下祭品：背包满了的话整理后重跑（要空 1 格放熔岩斧），原地重跑会接着做。
end
label q_done
print 火神祭任务做完了，熔岩斧在背包里。下一步可做「火灵勇士任务」（人物 101 级以上）。
end
label low_lv
print 火神祭任务要人物 91 级以上，先练级再来。
end
label bagfull
print 背包空位不够（一路要用到：火把 1、四种肉 4、熔岩斧 1）：整理后重跑，会接着做。
end
label lost
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 人物被送出了火山洞窟（倒下被送回村，或离开了这一层）：补给后重跑，会接着做。
end
label dead
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 人物已经倒下两次了，火山洞窟里的怪这样打不过：带上战宠、补好血、练强一点再来。重跑会接着做。
beep
end
label .err.
stopeo
set 够数停遇敌,0
set 只打,0
set 赶路逃跑,1
print 走路、对话或传送没有按预期完成（传不去火城的话，请看聊天栏的提示）：补给后原地重跑，会按任务进度接着做。
end
`,
  },
};
