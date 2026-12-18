// 3.0 任务「盐矿任务」的行动脚本（事件 86、87：盐商比兹、塔耳塔的沙尔特、哈罗山的医生）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "盐矿任务",
  scripts: {
    "【3.0任务】盐矿任务 (比兹→沙尔特→森林洞窟医生的香草→采盐证)": `; 【3.0任务】盐矿任务（jobdaily 第 36 条「盐矿任务」，事件 86、87；原版事件档 npc/add80/eden2/salt/salt86_01~04、npc/jaruga/event/event01_2）
; 原版流程：人物 91 级以上、做完金飞任务 → 伊甸园 (61,60) 进民房找盐商比兹 (9,8) 接委托（事件 86）→ 塔耳塔地城：入口 (14,1) → 中央区 (12,1) → 北方通道 (0,7) 进盐矿管理处找沙尔特 (14,12)，
;   他说心脏不好、想要医生的药（事件 87 进行中）→ 去加鲁卡（塔姆塔姆村东口 (85,77) 出村，往西南走到 (452,162)）的森林洞窟：1 楼 → 4 楼 → 山顶 20105，咍罗山的医生 (16,20) 给「哈罗的香草」
;   → 回沙尔特 (14,12) 交香草，给「采盐证」（事件 87 完成，任务完成）。采盐证可以给盐矿管理处的守卫杭得 (24,4) 进盐矿，但不要交给比兹（他会收走）；脚本不进盐矿、不卖盐。
; 前置：人物 91 级以上、金飞任务做完；背包空 2 格（香草、采盐证）。会停在：等级 / 金飞没到、背包满。路上遇敌直接逃跑，换层补血。
; 阶段判断：任务日志「盐矿任务」进行中（比兹那段起）；沙尔特那段没有单独的日志，所以身上没有香草时脚本总是先找沙尔特说一次话（已经开了事件就只是聊天），再去找医生。
call @trip_on
label .log.
stopeo
ifquest 盐矿任务,已完成,q_done
ifquest 盐矿任务,进行中,q_doing
; ---------- 还没接 ----------
check 人物等级,<,91,low_lv
ifquest 金飞任务,已完成,pre_ok
print 还不能做盐矿任务：要先做完金飞任务。
end
label pre_ok
ifitem 空位,<,2,bagfull
ifmap 7019,bz_talk
ifmap 7000,bz_in
qwarp 7000,147,154
waitmap 7000,10,.err.
delay 600
label bz_in
label bz_in
ifpos 64,63,6,bz8
ifpos 78,66,6,bz7
ifpos 92,64,6,bz6
ifpos 106,70,6,bz5
ifpos 118,84,6,bz4
ifpos 132,98,6,bz3
ifpos 138,112,6,bz2
ifpos 145,126,6,bz1
ifpos 147,140,6,bz0
ifpos 147,154,4,bz0
goto bz0
label bz0
walkpos 147,140
label bz1
walkpos 145,126
label bz2
walkpos 138,112
label bz3
walkpos 132,98
label bz4
walkpos 118,84
label bz5
walkpos 106,70
label bz6
walkpos 92,64
label bz7
walkpos 78,66
label bz8
walkpos 64,63
chmap 61,60,25,.err.
waitmap 7019,10,.err.
heal 60
label bz_talk
talk 盐商比兹
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifquest 盐矿任务,进行中,q_doing
print 盐商比兹没让你接委托：人物要 91 级以上、做完金飞任务；看聊天栏提示后重跑。
end

; ---------- 进行中 ----------
label q_doing
ifitem 空位,<,1,bagfull
ifitem 哈罗的香草,>=,1,q_back
; 在森林洞窟里：接着往山顶走
ifmap 20105,h_top
ifmap 20104,h_4
ifmap 20103,h_3
ifmap 20102,h_2
ifmap 20101,h_1
; 先到沙尔特那里说一次话（没开事件 87 的话就是这一步开事件）
call go_salt
ifitem 哈罗的香草,>=,1,q_back
goto go_herb

; ---------- 去加鲁卡森林洞窟山顶找咍罗山的医生拿香草 ----------
label go_herb
ifmap 200,h_200
ifmap 3100,h_3100
qwarp 3100,83,72
waitmap 3100,10,.err.
delay 600
label h_3100

chmap 85,78,25,.err.
waitmap 200,10,.err.
heal 60
label h_200
label cb_in
ifpos 451,160,6,cb7
ifpos 462,146,6,cb6
ifpos 470,132,6,cb5
ifpos 470,129,6,cb4
ifpos 469,127,6,cb3
ifpos 470,125,6,cb2
ifpos 472,118,6,cb1
ifpos 482,104,6,cb0
ifpos 481,92,4,cb0
goto cb0
label cb0
walkpos 482,104
label cb1
walkpos 472,118
label cb2
walkpos 470,125
label cb3
walkpos 469,127
label cb4
walkpos 470,129
label cb5
walkpos 470,132
label cb6
walkpos 462,146
label cb7
walkpos 451,160
chmap 452,162,25,.err.
waitmap 20101,10,.err.
heal 60
label h_1
label c1_in
ifpos 17,8,6,c14
ifpos 28,18,6,c13
ifpos 26,30,6,c12
ifpos 16,41,6,c11
ifpos 22,55,6,c10
ifpos 29,69,4,c10
goto c10
label c10
walkpos 22,55
label c11
walkpos 16,41
label c12
walkpos 26,30
label c13
walkpos 28,18
label c14
walkpos 17,8
chmap 13,4,25,.err.
waitmap 20102,10,.err.
heal 60
label h_2
label c2_in
ifpos 19,9,6,c22
ifpos 18,23,6,c21
ifpos 14,37,6,c20
ifpos 12,49,4,c20
goto c20
label c20
walkpos 14,37
label c21
walkpos 18,23
label c22
walkpos 19,9
chmap 20,8,25,.err.
waitmap 20103,10,.err.
heal 60
label h_3
label c3_in
ifpos 27,32,6,c31
ifpos 27,19,6,c30
ifpos 20,7,4,c30
goto c30
label c30
walkpos 27,19
label c31
walkpos 27,32
chmap 14,32,25,.err.
waitmap 20104,10,.err.
heal 60
label h_4
label c4_in
ifpos 13,23,6,c41
ifpos 18,33,6,c40
ifpos 32,23,4,c40
goto c40
label c40
walkpos 18,33
label c41
walkpos 13,23
chmap 23,19,25,.err.
waitmap 20105,10,.err.
heal 60
label h_top
talk 咍罗山的医生
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 哈罗的香草,>=,1,q_back
print 医生没给哈罗的香草：看聊天栏提示（背包满了？）后重跑。
end

; ---------- 带香草回沙尔特换采盐证 ----------
label q_back
call go_salt
ifquest 盐矿任务,已完成,q_done
print 沙尔特没收下香草：看聊天栏提示（背包满了？）后重跑。
end

; ---------- 去塔耳塔盐矿管理处找沙尔特说话（在路上哪一层就从哪一层接着走） ----------
label go_salt
ifmap 7109,gs_talk
ifmap 7108,gs_7108
ifmap 7112,gs_7112
ifmap 7100,gs_7100
qwarp 7100,15,14
waitmap 7100,10,.err.
delay 600
label gs_7100

chmap 14,1,25,.err.
waitmap 7112,10,.err.
heal 60
label gs_7112
label sb_in
ifpos 9,6,6,sb1
ifpos 8,17,6,sb0
ifpos 13,29,4,sb0
goto sb0
label sb0
walkpos 8,17
label sb1
walkpos 9,6
chmap 12,1,25,.err.
waitmap 7108,10,.err.
heal 60
label gs_7108
label sc_in
ifpos 2,7,6,sc0
ifpos 13,14,4,sc0
goto sc0
label sc0
walkpos 2,7
chmap 0,7,25,.err.
waitmap 7109,10,.err.
heal 60
label gs_talk
talk 沙尔特
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
return

label q_done
ifitem 采盐证,>=,1,q_ok
ifitem 空位,<,1,bagfull
print 盐矿任务做完了，但身上没有采盐证（弄丢了？）：再到哈罗山找医生拿香草、交给沙尔特会重领。
ifitem 哈罗的香草,>=,1,q_back
goto go_herb
label q_ok
print 盐矿任务做完了：采盐证在背包里，可以给盐矿管理处的守卫杭得 (24,4) 进塔耳塔盐矿；别把采盐证交给比兹（他会收走）。
end
label low_lv
print 盐矿任务要人物 91 级以上，先练级再来。
end
label bagfull
print 背包空位不够（要空 2 格：哈罗的香草、采盐证）：整理后重跑。
end
label .err.
print 走路、对话没有按预期完成：补给后原地重跑，会按任务进度接着做。
end
`,
  },
};
