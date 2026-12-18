// 3.0 任务「神秘老人任务」：只做「阶段指引／迷宫寻路」（不代对话、不代战斗；照 2.5 精灵王那支的做法）。
// 只改这一个档：档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "神秘老人任务",
  // 神秘老人要精灵王任务、动物园任务做完才接得到（原版 saveking 条件 ENDEV=72、83）
  pre: ["动物园任务"],
  scripts: {
    "【3.0任务】神秘老人任务 (阶段指引／迷宫寻路)": `; 3.0 神秘老人任务「幻影之界」的阶段指引与迷宫寻路：只走路、不代对话、不代战斗（照 2.5 精灵王那支「阶段指引／两座迷宫寻路」的做法）。
; 任务日志「神秘老人任务」（jobdaily 第 34 条：事件 84），原版数据 gamedata/npc/add80/eden1/saveking/saveking*（神秘老人、找宠物的小孩、守门人、石柱、奇特的石头、黑暗精灵王），服务端阶段逻辑 quest_guide30.go guide30Elder。
; 手动做的部分：到伊甸园 (105,96) 找神秘老人接任务、抓塔斯夫交给找宠物的小孩换园长通行证、(181,52) 守门人进幻影之界（解散队伍一个人进）、拾起石头、和石柱对话、打黑暗精灵王、领戒指。
; 站在幻影之界里运行，脚本自动走路：
;   第一层 60011 → 第二层 60012~60015 → 第三层 60016~60031：奇特的石头在第三层 16 间里的一间（每被拿走一次就换一间），脚本从第一层逐间找，看到石头就走到它旁边停下，请你自己点它拾起来；
;   拿到石头后：任务进行中 → 退回第一层走到石柱 (7,4) 旁边停下，请你自己和石柱对话传到第四层；任务已完成（给流浪铸造师用）→ 退回第一层出口回伊甸园；
;   第四层 60032 → 走楼梯 (20,5) 到第五层 60033，走到黑暗精灵王 (17,12) 旁边停下，请你自己准备好（补满血、骑宠、5 人分身队、头目配置）再和他对话开战；
;   打赢后（60034）先走开一步，自己和黑暗精灵王对话领戒指、找小精灵回伊甸园。
; 每换一层补到 60% 血（缺东西只提示）。不在幻影之界里就印出服务端的阶段指引，不走路。不改任何 ASSA 开关。
label .log.
stopeo
call @trip_on
label top
ifmap 60011,l1
ifmap 60012,l2
ifmap 60013,l2
ifmap 60014,l2
ifmap 60015,l2
ifmap 60016,l3
ifmap 60017,l3
ifmap 60018,l3
ifmap 60019,l3
ifmap 60020,l3
ifmap 60021,l3
ifmap 60022,l3
ifmap 60023,l3
ifmap 60024,l3
ifmap 60025,l3
ifmap 60026,l3
ifmap 60027,l3
ifmap 60028,l3
ifmap 60029,l3
ifmap 60030,l3
ifmap 60031,l3
ifmap 60032,l4_1
ifmap 60033,l5_1
ifmap 60034,l6
; ---------- 不在幻影之界：只印阶段指引 ----------
ifquest 神秘老人任务,已完成,out_done
questhint 神秘老人任务
end
label out_done
print 神秘老人任务已完成。之后做流浪铸造师要再进幻影之界拿奇特的石头：到伊甸园 (181,52) 找守门人，一个人进去后再运行这支脚本，会带你找到石头。
questhint 神秘老人任务
end

; ================= 第一层 60011：落脚在 (12,15)（出口回伊甸园）或刚从第二层退回来（落在那一间的入口格上） =================
label l1
heal 60
ifitem 奇特的石头,>=,1,l1_stone
; 第二层四间依序：60012 走 (0,12)、60013 走 (13,3)、60014 走 (21,11)、60015 走 (12,24)；刚从哪一间退回来，下一间就接着去
ifpos 12,24,2,l1_none
ifpos 21,11,2,l1_to15
ifpos 13,3,2,l1_to14
ifpos 0,12,2,l1_to13
label l1_to12
print 第一层：先去第二层的 60012（走 (0,12)）找石头……
chmap 0,12,40,.err.
waitmap 60012,10,.err.
goto top
label l1_to13
print 第一层：这一间没有石头，去第二层的 60013（走 (13,3)）……
chmap 13,3,40,.err.
waitmap 60013,10,.err.
goto top
label l1_to14
print 第一层：这一间没有石头，去第二层的 60014（走 (21,11)）……
chmap 21,11,40,.err.
waitmap 60014,10,.err.
goto top
label l1_to15
print 第一层：这一间没有石头，去第二层的 60015（走 (12,24)）……
chmap 12,24,40,.err.
waitmap 60015,10,.err.
goto top
label l1_none
print 十六间都找过了没看到奇特的石头：石头可能在别人那里 / 被你拿着。身上有的话直接退回来；没有就把脚本停一下再运行，会重新从头找。
end
label l1_stone
ifquest 神秘老人任务,已完成,l1_smith
; 任务进行中：拿着石头去石柱 (7,4)
walkpos 8,5
print 到石柱 (7,4) 旁边了：请自己和石柱对话，会传到第四层（手动）。
end
label l1_smith
print 神秘老人任务已完成：石头要拿去交给伊甸园 (147,153) 的流浪铸造师，现在走第一层的出口 (12,15) 回伊甸园。
walkpos 11,15
chmap 12,15,40,.err.
waitmap 7000,10,.err.
end

; ================= 第二层 60012~60015：落脚在 (12,15)（回第一层的口）或刚从第三层退回来（落在那一间的入口格上） =================
label l2
heal 60
ifitem 奇特的石头,>=,1,l2_up
; 四个口依序 (13,3)、(21,11)、(12,24)、(0,12)；刚从哪个口退回来，下一个口就接着去
ifpos 0,12,2,l2_up
ifpos 12,24,2,l2_to4
ifpos 21,11,2,l2_to3
ifpos 13,3,2,l2_to2
label l2_to1
chmap 13,3,40,.err.
delay 1500
goto top
label l2_to2
chmap 21,11,40,.err.
delay 1500
goto top
label l2_to3
chmap 12,24,40,.err.
delay 1500
goto top
label l2_to4
chmap 0,12,40,.err.
delay 1500
goto top
label l2_up
walkpos 11,15
chmap 12,15,40,.err.
waitmap 60011,10,.err.
goto top

; ================= 第三层 60016~60031：落脚在 (12,15)（回第二层的口）；石头在哪一间看它在不在视野里 =================
label l3
heal 60
delay 1500
ifitem 奇特的石头,>=,1,l3_back
ifnpc 奇特的石头,l3_found
label l3_back
; 这一间没有石头（或已经拿到了）：从入口格退回第二层
walkpos 11,15
chmap 12,15,40,.err.
delay 1500
goto top
label l3_found
ifmap 60016,found_60016
ifmap 60017,found_60017
ifmap 60018,found_60018
ifmap 60019,found_60019
ifmap 60020,found_60020
ifmap 60021,found_60021
ifmap 60022,found_60022
ifmap 60023,found_60023
ifmap 60024,found_60024
ifmap 60025,found_60025
ifmap 60026,found_60026
ifmap 60027,found_60027
ifmap 60028,found_60028
ifmap 60029,found_60029
ifmap 60030,found_60030
ifmap 60031,found_60031
label found_60016
walkpos 7,7
goto found_end
label found_60017
walkpos 8,8
goto found_end
label found_60018
walkpos 20,5
goto found_end
label found_60019
walkpos 19,18
goto found_end
label found_60020
walkpos 5,18
goto found_end
label found_60021
walkpos 7,4
goto found_end
label found_60022
walkpos 18,5
goto found_end
label found_60023
walkpos 7,7
goto found_end
label found_60024
walkpos 6,21
goto found_end
label found_60025
walkpos 18,17
goto found_end
label found_60026
walkpos 9,7
goto found_end
label found_60027
walkpos 7,5
goto found_end
label found_60028
walkpos 19,18
goto found_end
label found_60029
walkpos 5,18
goto found_end
label found_60030
walkpos 8,8
goto found_end
label found_60031
walkpos 18,5
goto found_end
label found_end
print 奇特的石头就在眼前：请自己点它、拾起来（手动）。拿到后再运行这支脚本，会带你走回去。
end

; ================= 第四层 60032：从石柱传来落在 (4,20)，走蛇形迷宫到楼梯 (20,5) 上第五层（路点用地图算的最短路，约每 7 步一个；断了重跑从最近的路点接着走） =================
label l4_1
heal 60
ifpos 20,5,4,l4_1_8
ifpos 16,4,4,l4_1_7
ifpos 9,4,4,l4_1_6
ifpos 4,10,4,l4_1_5
ifpos 9,14,4,l4_1_4
ifpos 16,14,4,l4_1_3
ifpos 18,19,4,l4_1_2
ifpos 11,20,4,l4_1_1
label l4_1_1
walkpos 11,20
label l4_1_2
walkpos 18,19
label l4_1_3
walkpos 16,14
label l4_1_4
walkpos 9,14
label l4_1_5
walkpos 4,10
label l4_1_6
walkpos 9,4
label l4_1_7
walkpos 16,4
label l4_1_8
chmap 20,5,60,.err.
waitmap 60033,10,.err.
goto top

; ================= 第五层 60033：落在 (20,5)，走到黑暗精灵王 (17,12) 旁边停下 =================
label l5_1
heal 60
ifpos 17,11,4,l5_1_1
label l5_1_1
walkpos 17,11
print 到黑暗精灵王 (17,12) 旁边了：先自己补满血、骑上骑宠、叫 5 人分身队并设头目配置，再和他对话开战（Lv120、7000 血、每回合全体魔法，带 9 个手下，要集火打精灵王本人）。
end

label l6
print 已打赢黑暗精灵王：你被送到精灵王那一格上，先自己走开一步，再和黑暗精灵王 (17,12) 对话领戒指（任务完成），再找小精灵 (14,10) 回伊甸园。
end
label .end.
end
label .err.
print [异常] 走路或换层超时，原地再运行一次会按楼层接着走。
end
`,
  },
};
