// 3.0 任务「流浪铸造师」的行动脚本（事件 85：幻影之界的奇特的石头 → 伊甸园的流浪铸造师）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "流浪铸造师",
  scripts: {
    "【3.0任务】流浪铸造师 (幻影之界找奇特的石头→铸造师换加工投掷石)": `; 【3.0任务】流浪铸造师（jobdaily 第 35 条「流浪铸造师」，事件 85；原版事件档 npc/add80/eden1/saveking/saveking、saveking5、saveking6）
; 原版流程：做完神秘老人任务（事件 84）→ 伊甸园 (181,52) 守门人（要先解散队伍）放你进幻影之界第一层 → 第一层四个口通第二层四间、每间再四个口通第三层，
;   十六间第三层房间里只有一间有「奇特的石头」（每被拿走一次就随机换到另一间）→ 走到石头面前对话拾起 → 伊甸园 (147,153) 的流浪铸造师收下，给「加工投掷石」（任务完成）。
; 前置：神秘老人任务做完；背包空 2 格（石头 + 加工投掷石）。幻影之界里的怪不会主动攻击（没有遇敌），队伍要先解散（守门人只放单人，脚本会收掉分身）。
; 找石头：石头在哪一间每次不一样，脚本从第一层把十六间房依序看一遍（进房间等半秒、看 NPC 名单里有没有「奇特的石头」，没有就退出去看下一间），看到就走过去拾起；
;   路线就是房间之间的传送口：第一层 (0,12)(13,3)(21,11)(12,24) → 第二层四间，第二层每间 (13,3)(21,11)(12,24)(0,12) → 第三层四间，房间的出口都在 (12,15)。
; 会停在：神秘老人任务没做完、背包满、找了一圈没找到石头。重新运行会按任务进度接着做（人在幻影之界里就先传回伊甸园再从守门人重来）。
call @trip_on
dim round,0
label .log.
stopeo
ifquest 流浪铸造师,已完成,done
ifquest 神秘老人任务,已完成,pre_ok
print 还不能做流浪铸造师：要先做完神秘老人任务（打败黑暗精灵王）。
end
label pre_ok
ifitem 奇特的石头,>=,1,have_stone
ifitem 空位,<,2,bagfull
; 不在伊甸园就传回去：伊甸园 (147,154) 就在流浪铸造师旁边
ifmap 7000,in_eden
qwarp 7000,147,154
waitmap 7000,10,.err.
delay 600
label in_eden
check 队伍人数,<,2,pc_ok
call clr_party
label pc_ok
; 走到伊甸园东北的守门人 (181,52)：站 (181,53) 和他说话
walkpos 145,138
walkpos 151,122
walkpos 162,106
walkpos 162,90
walkpos 164,74
walkpos 174,60
walkpos 181,53
talk 守门人
waitdlg *,0,5,.err.
dlgauto YES,5,.err.
waitmap 60011,8,.err.
delay 500
inc round
if round,>,3,not_found
label search
; ---- 第一层 → 第二层第 1 间 ----
walkwarp 0,12,15,.err.
delay 400
walkwarp 13,3,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 21,11,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 12,24,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 0,12,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 12,15,15,.err.
delay 300
; ---- 第一层 → 第二层第 2 间 ----
walkwarp 13,3,15,.err.
delay 400
walkwarp 13,3,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 21,11,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 12,24,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 0,12,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 12,15,15,.err.
delay 300
; ---- 第一层 → 第二层第 3 间 ----
walkwarp 21,11,15,.err.
delay 400
walkwarp 13,3,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 21,11,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 12,24,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 0,12,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 12,15,15,.err.
delay 300
; ---- 第一层 → 第二层第 4 间 ----
walkwarp 12,24,15,.err.
delay 400
walkwarp 13,3,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 21,11,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 12,24,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 0,12,15,.err.
delay 500
ifnpc 奇特的石头,found
walkpos 13,15
walkwarp 12,15,15,.err.
delay 300
walkwarp 12,15,15,.err.
delay 300
; 十六间都看过了没看到石头（别人刚好拿走？）：回伊甸园后重来一遍
qwarp 7000,147,154
waitmap 7000,10,.err.
delay 600
goto in_eden
label not_found
print 找了几遍十六间房都没看到奇特的石头：补给后重跑再找。
end

; ---------- 看到石头：走过去拾起 ----------
label found
talk 奇特的石头
waitdlg *,0,8,.err.
dlgauto YES,5,.err.
delay 600
ifitem 奇特的石头,>=,1,have_stone
print 没能拾起奇特的石头：看聊天栏提示（背包满了？）后重跑。
end

; ---------- 有石头：传回伊甸园，交给流浪铸造师换加工投掷石 ----------
label have_stone
qwarp 7000,147,154
waitmap 7000,10,.err.
delay 600
walkpos 147,154
talk 流浪铸造师
waitdlg *,0,5,.err.
dlgauto YES,6,.err.
delay 600
ifquest 流浪铸造师,已完成,done
print 流浪铸造师没收下石头：看聊天栏提示（背包满了？）后重跑。
end

label done
print 流浪铸造师做完了（拿到加工投掷石，任务完成）。
end
label bagfull
print 背包空位不够（要空 2 格：奇特的石头、加工投掷石）：整理后重跑。
end
label clr_party
say /clone clear
delay 1500
check 队伍人数,>,1,in_party
return
label in_party
print 队伍里还有分身，收不掉：守门人只放单人进幻影之界，请先 /clone clear 后重跑。
end
label .err.
print 走路、对话没有按预期完成：补给后原地重跑，会按任务进度接着做。
end
`,
  },
};
