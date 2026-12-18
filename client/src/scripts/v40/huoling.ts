// 4.0 任务「火灵勇士任务」的行动脚本（事件 111：团长辛克莱尔、火山道场第二十层勇士、国王赫肯豪、火精灵沙拉曼达）。
// 只改这一个档；档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "火灵勇士任务",
  pre: ["成人礼","金飞任务","火神祭任务"],
  scripts: {
    "【4.0任务】火灵勇士任务 (辛克莱尔→传送点→第二十队勇士→国王→火精灵)": `; 【4.0任务】火灵勇士任务（jobdaily 第 41 条「火灵勇士任务」，事件 111；原版事件档 npc/eden3/warrior/zingclear、warppoint.arg、warrior20.arg、hokenhow、saramanda）
; 原版流程：人物 101 级以上、做完成人礼、金飞任务、火神祭任务 → 火灵道场柜台（火山道场 (39,75) 进门）的团长辛克莱尔 (16,8) 接任务（事件 111）
;   → 踩柜台里的传送点 (11,8) 被送到火山道场第二十层 (10,13)（本服维持原版：直接最后一队，一场战斗）→ 和第二十队勇士 (10,11) 对话，五个 100 级勇士，打赢送到第二十一层
;   → 国王赫肯豪 (11,11) 给「忠诚之心」（事件 111 完成，任务完成）→ 国王身后的门 (18,9) 通到火精灵沙拉曼达 (29,15)，领「火魔法戒指3」。
; 前置：人物 101 级以上；做完成人礼、金飞任务、火神祭任务。背包空 2 格（忠诚之心、火魔法戒指3），宠物不用空位。
; 头目战（五个勇士）：开打前补满人和宠物的血、骑上骑宠、叫分身凑满 5 人（preset grind、focus on）；打输被送回记录点，脚本解散分身、照同样顺序重来（连续 10 次没打过才放弃）；
;   打赢后不自己解散分身：靠赶路时遇敌逃跑自动解散。不硬保证打赢：太强的话停下说明，练强再来。
; 会停在：等级 / 前置没到、背包满、传送不过去、连续 10 次打输。
; 阶段判断：看任务日志「火灵勇士任务」和所在楼层（柜台、第二十层、第二十一层、火精灵房间）；断点续跑从所在位置接着走。
label .log.
stopeo
call @trip_on
ifquest 火灵勇士任务,已完成,done_chk
ifmap 60342,at21
ifmap 60313,at_fire
ifmap 60336,at20
ifquest 火灵勇士任务,进行中,q_doing
; ---------- 还没接 ----------
check 人物等级,<,101,low_lv
ifquest 成人礼,已完成,pre1
print 还不能做火灵勇士任务：要先做完成人礼。
end
label pre1
ifquest 金飞任务,已完成,pre2
print 还不能做火灵勇士任务：要先做完金飞任务。
end
label pre2
ifquest 火神祭任务,已完成,pre3
print 还不能做火灵勇士任务：要先做完火神祭任务（德夫那一个）。
end
label pre3
ifitem 空位,<,2,bagfull
call go_counter
talk 辛克莱尔
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifquest 火灵勇士任务,进行中,q_doing
print 辛克莱尔没有派任务：人物要 101 级以上、做完成人礼、金飞任务和火神祭任务；看聊天栏提示后重跑。
end

; ---------- 进行中：回柜台踩传送点去第二十层 ----------
label q_doing
ifitem 空位,<,2,bagfull
call go_counter
label go_gate
chmap 11,8,25,.err.
waitmap 60336,10,.err.
delay 600

; ---------- 第二十层：五个 100 级勇士（头目战） ----------
label at20
walkpos 10,12
label boss20
call @boss_on
talk 第二十队勇士
; 战斗型 NPC 多半直接开战、不弹对话框：有对话框就点是，没有也不算错
dlgauto YES,3,none
; 战斗时间不算在等待里：打赢马上送到第二十一层，20 秒还在原地就是打输了
waitmap 60342,20,w_lose
call @boss_off
goto at21
label w_lose
ifmap 60342,w_won
call @boss_retry
; 打输会被送回记录点：回柜台重新走一遍
ifmap 60336,boss20
call go_counter
goto go_gate
label w_won
call @boss_off

; ---------- 第二十一层：国王赫肯豪给忠诚之心 ----------
label at21
ifquest 火灵勇士任务,已完成,at21_ring
talk 赫肯豪
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifquest 火灵勇士任务,已完成,at21_ring
print 国王没有给忠诚之心：背包满了的话整理后重跑，原地重跑会接着做。
end
label at21_ring
ifitem 火魔法戒指3,>=,1,q_done
ifitem 空位,<,1,bagfull
label ring_go
label hl3_in
label hl3_go
chmap 18,9,25,.err.
waitmap 60313,10,.err.
; ---------- 火精灵沙拉曼达给火魔法戒指3 ----------
label at_fire
label hl4_in
ifpos 15,15,8,hl40
label hl4_go
label hl40
walkpos 15,15
walkpos 28,14
talk 沙拉曼达
waitdlg *,0,5,.err.
dlgauto YES,8,.err.
delay 600
ifitem 火魔法戒指3,>=,1,q_done
print 火精灵没有给火魔法戒指3：背包满了的话整理后重跑，原地重跑会接着做。
end

; ---------- 去火灵道场柜台（在路上哪一段就从哪一段接着走） ----------
label go_counter
ifmap 60337,gc_ret
ifmap 7301,hl2_in
ifmap 7302,hl1_in
qwarp 7302,22,22
waitmap 7302,10,.err.
delay 600
label hl1_in
ifpos 17,37,8,hl10
label hl1_go
label hl10
walkpos 17,37
chmap 18,44,25,.err.
waitmap 7301,10,.err.
delay 600
label hl2_in
ifpos 38,75,8,hl22
ifpos 39,90,8,hl21
ifpos 39,105,8,hl20
label hl2_go
label hl20
walkpos 39,105
label hl21
walkpos 39,90
label hl22
walkpos 38,75
chmap 39,75,25,.err.
waitmap 60337,10,.err.
label gc_ret
return

; 任务做完了但还没有火魔法戒指3：柜台的柯亚 (13,8) 直接传到火精灵那里，补领
label done_chk
ifitem 火魔法戒指3,>=,1,q_done
ifmap 60313,at_fire
ifmap 60342,ring_go
ifitem 空位,<,1,bagfull
call go_counter
talk 柯亚
dlgauto YES,4,none
waitmap 60313,10,.err.
delay 600
goto at_fire
label q_done
print 火灵勇士任务做完了（忠诚之心已领过，火魔法戒指3 在背包里）。下一步可做「火城黑虎任务」（蒙达山找葳娜，90 级以上）。
end
label low_lv
print 火灵勇士任务要人物 101 级以上，先练级再来。
end
label bagfull
print 背包空位不够（要空 2 格：忠诚之心、火魔法戒指3）：整理后重跑，会接着做。
end
label .err.
print 走路、对话、传送或战斗没有按预期完成（传不去火城的话，请看聊天栏的提示）：补给后原地重跑，会按任务进度接着做。
end
`,
  },
};
