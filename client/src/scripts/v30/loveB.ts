// 3.0 任务「水城爱情故事B（力之手环线）」的行动脚本。
// 只改这一个档：档案摆法、写法规范、不准碰的地方见 reports/marathon_tools/SCRIPT3040_BRIEF.md。
import type { TaskScriptFile } from "../taskfile.ts";

export const TASK: TaskScriptFile = {
  id: "水城爱情故事B",
  pre: ["金飞任务"],
  // A / B 二选一。完成判断不覆盖：只做了另一条线时这一条照实显示「没做」（scriptmeta 的测试也这样要求）；
  // 这时再去跑它，脚本自己会认出另一条线已做完并提示结束。
  scripts: {
    "【3.0任务】水城爱情故事B (喀尔斯→莉娜花圈→莉娜卡蜜儿→花贝项链→麦特→卡蜜儿与信、贝壳、真心项链→力之手环)": `; 任务日志「水城爱情故事B」（jobdaily 第 38 条：事件 92、93、90、91，ENDEV=107 已完成），奖励「力之手环」（攻+37 防+37 敏-37 魅+8）。
; 原版数据：gamedata/npc/add80/eden2/love.create、love/love-{kurs,lina,matt,carmeier}、matthome.arg、carmhome.arg（尼克斯水城 7200，条件 LV>99、金飞任务做完 ENDEV=81）。
; （原版对话档里把这条线叫「A 线 90~93」，任务日志叫「水城爱情故事B」，以任务日志为准。）
;   1. 喀尔斯(55,51)：跟他说话接下（事件 92）
;   2. 莉娜(83,32)：对她说暗语「喀尔斯」，拿「莉娜编的花圈」→ 对喀尔斯说「莉娜」交出花圈（事件 92 完成）
;   3. ★二选一：莉娜：对她说「卡蜜儿」走这一条（事件 93）；对麦特说「卡蜜儿」是另一条「水城爱情故事A」（心之手环），选了一条另一条就做不了
;   4. 喀尔斯：对他说「花贝项炼」，拿「花贝项链制作元件表」
;   5. 找齐千年花、草的蔓、柔软的黏土、圣兽之鳞各 1 个交给喀尔斯，换「花贝项链」
;   6. 麦特家（水城 (60,85) 的门 → 7207）麦特(5,6)：带着花贝项链对他说「卡蜜儿」（事件 90）→ 回喀尔斯那里拿「喀尔斯写的信」（事件 93 完成）
;   7. 带着花贝项链和信到城西南 (16,104) 的屋子（7210）找卡蜜儿，换「卡蜜儿写的信」（事件 90 完成）→ 信交喀尔斯，换「心之贝壳」和「力之砂」
;   8. 贝壳和砂交卡蜜儿，换「真心项链」（事件 91）→ 项链交麦特（事件 91 完成）→ 回卡蜜儿那里领力之手环，任务完成（事件 107）
; 暗语要站在 NPC 面前说：脚本先 talk 他（走过去并面向他）、点掉对话框，再 say 暗语。
; 材料（花贝项链要的四样）：
;   草的蔓、柔软的黏土：脚本自己去萨姆吉尔村素材屋(牙、皮) 买（约 400 石币）；
;   圣兽之鳞：24H 大厅「3.0任务行商」（5 声望）；千年花：24H 大厅「合成素材行商」的「[2.5]10级经典物理素材」里的「千年花(10)×5包」（5 万石，拆开会出 5 个）。
;   这两样脚本自己去大厅买（talk → buy，两位都是表格窗：圣兽之鳞在行商的清单里直接买；千年花要进「[2.5]10级经典物理素材」那一类，引擎会自己逐类找），再自己拆千年花包。
;   花费：圣兽之鳞 5 声望、千年花 5 万石币、草的蔓与柔软的黏土约 400 石币；买不成（声望 / 石币不够、背包满）就印出原因并停下，不会死循环，补够后原地重跑会接着做。
; 续跑：先看任务日志（A、B 都在进行中 = 还没选线；A 没了 = 已选 B），再看身上的信 / 项链 / 贝壳 / 元件表接着做；在屋里就先出门。
; 需要：人物 100 级以上、金飞任务做完、背包空 8 格以上（拆开的千年花占 5 格，加草的蔓、柔软的黏土、圣兽之鳞各 1 格）、石币 5 万多（千年花）、声望 5（圣兽之鳞）、不用组队（分身不影响）。
; 不动 ASSA 的抓宠 / 清包 / 吃肉开关；只开三个脚本开关。
label .log.
stopeo
call @trip_on
dim tries,0
ifquest 水城爱情故事B,已完成,done
ifquest 水城爱情故事A,已完成,other_done
ifquest 水城爱情故事B,进行中,b_going
ifquest 水城爱情故事A,进行中,other_line

; ---------- 还没接：喀尔斯 ----------
check 人物等级,<,100,lowlv
ifquest 金飞,已完成,pre_ok
print 要先做完「金飞任务」，喀尔斯才会理你。
end
label pre_ok
ifitem 空位,<,2,bagfull
print 第一步：找尼克斯水城的喀尔斯接任务……
call go_kurs
talk 喀尔斯
call dlg
ifquest 水城爱情故事B,进行中,b_going
print 喀尔斯没有接话，请看对话内容后再跑。
end

; ---------- 选线之前：莉娜的花圈 → 喀尔斯，然后到选线的地方 ----------
label b_going
inc tries
if tries,>,8,.err.
; A 的任务日志也在进行中 = 还没选线（只做到花圈这一段）；A 不见了 = 已经选了 B 线
ifquest 水城爱情故事A,进行中,b_pre
goto b_line
label b_pre
ifitem 莉娜编的花圈,>=,1,b_wreath
print 第二步：对莉娜说「喀尔斯」，拿莉娜编的花圈……
call go_lina
talk 莉娜
call dlg
say 喀尔斯
call dlg
; 没拿到花圈 = 花圈已经交给喀尔斯了（只差选线）
ifitem 莉娜编的花圈,<,1,b_choose
label b_wreath
print 第三步：带着花圈对喀尔斯说「莉娜」，交出花圈……
call go_kurs
talk 喀尔斯
call dlg
say 莉娜
call dlg
label b_choose
; 二选一：不可逆，要玩家点头
pause 要走「力之手环线」了：对莉娜说「卡蜜儿」，一说就定下这一条，之后「水城爱情故事A」（心之手环）就做不了（二选一）。确认选力之手环就点续跑；想要心之手环就停止脚本，改跑「水城爱情故事A」。
print 第四步：对莉娜说「卡蜜儿」，选力之手环线……
call go_lina
talk 莉娜
call dlg
say 卡蜜儿
call dlg
ifquest 水城爱情故事A,进行中,b_choose_fail
goto b_line
label b_choose_fail
print 莉娜没有让你选这一条（还没做完喀尔斯、莉娜花圈那一段？）：请看对话内容后再跑。
end

; ---------- 已选力之手环线：按身上的东西判断做到哪 ----------
label b_line
inc tries
if tries,>,10,.err.
ifquest 水城爱情故事B,已完成,done
ifitem 真心项链,>=,1,b_s9
ifitem 心之贝壳,>=,1,b_s8
ifitem 卡蜜儿写的信,>=,1,b_s7
ifitem 喀尔斯写的信,>=,1,b_s6
; 元件表要先看：ifitem 是名字包含比对，「花贝项链」也对得上「花贝项链制作元件表」（两样不会同时在身上）
ifitem 花贝项链制作元件表,>=,1,b_mats
ifitem 花贝项链,>=,1,b_s5
; 身上什么都没有：刚选完线 → 对喀尔斯说「花贝项炼」拿元件表；要是已经做到最后（真心项链交了麦特），就去卡蜜儿那里领手环（丢了东西的，喀尔斯、卡蜜儿都会补发）
print 第五步：对喀尔斯说「花贝项炼」，拿花贝项链制作元件表……
call go_kurs
talk 喀尔斯
call dlg
say 花贝项炼
call dlg
ifitem 花贝项链制作元件表,>=,1,b_mats
print 身上没有东西、喀尔斯也没给元件表：去卡蜜儿那里看看……
goto b_s10

; ---------- 材料 → 喀尔斯做花贝项链 ----------
label b_mats
call mats
print 第六步：材料交给喀尔斯，换花贝项链……
call go_kurs
talk 喀尔斯
call dlg
ifitem 花贝项链制作元件表,>=,1,mats_fail
goto b_line

; ---------- 花贝项链 → 麦特说「卡蜜儿」→ 喀尔斯要信 ----------
label b_s5
print 第七步：带着花贝项链去麦特家对麦特说「卡蜜儿」……
call go_matt
talk 麦特
call dlg
say 卡蜜儿
call dlg
print 第八步：回喀尔斯那里拿喀尔斯写的信……
call go_kurs
talk 喀尔斯
call dlg
ifitem 喀尔斯写的信,>=,1,b_s6
goto b_line

; ---------- 项链和信 → 卡蜜儿 → 喀尔斯 → 贝壳和砂 → 卡蜜儿 → 真心项链 → 麦特 → 卡蜜儿 ----------
label b_s6
print 第九步：带着花贝项链和喀尔斯的信去城西南的屋子找卡蜜儿……
call go_carm
talk 卡蜜儿
call dlg
ifitem 卡蜜儿写的信,>=,1,b_s7
print 没有拿到卡蜜儿写的信：请确认身上有花贝项链和喀尔斯写的信，再跑。
end
label b_s7
print 第十步：卡蜜儿的信交给喀尔斯，换心之贝壳和力之砂……
call go_kurs
talk 喀尔斯
call dlg
ifitem 心之贝壳,>=,1,b_s8
goto b_line
label b_s8
print 第十一步：贝壳和砂交给卡蜜儿，换真心项链……
call go_carm
talk 卡蜜儿
call dlg
ifitem 真心项链,>=,1,b_s9
goto b_line
label b_s9
print 第十二步：真心项链交给麦特……
call go_matt
talk 麦特
call dlg
label b_s10
ifitem 空位,<,1,bagfull
print 第十三步：回卡蜜儿那里领力之手环……
call go_carm
talk 卡蜜儿
call dlg
ifquest 水城爱情故事B,已完成,done
goto b_line

; ================= 材料：缺什么补什么 =================
label mats
; 背包空位按「还缺哪些」算：千年花一包拆开占 5 格（包在身上、还没拆：要 4 格空位）、草的蔓 / 柔软的黏土 / 圣兽之鳞各 1 格；什么都没有时一共 8 格
dim need,0
ifitem 千年花(10)×5包,>=,1,n_pack
ifitem 千年花,>=,1,n_others
inc need,5
goto n_others
label n_pack
inc need,4
label n_others
ifitem 草的蔓,>=,1,n_a
inc need
label n_a
ifitem 柔软的黏土,>=,1,n_b
inc need
label n_b
ifitem 圣兽之鳞,>=,1,n_c
inc need
label n_c
ifitem 空位,<,need,bagfull_m
; 千年花的包拆开会出 5 个：已经买了没拆的先拆
ifitem 千年花(10)×5包,>=,1,m_open
ifitem 草的蔓,<,1,m_shop
ifitem 柔软的黏土,<,1,m_shop
goto m_scale
label m_shop
ifstone <,400,nomoney
print 去萨姆吉尔村素材屋(牙、皮) 买草的蔓、柔软的黏土……
call leave
qwarp 1000,106,93
waitmap 1000,8,.err.
delay 500
chmap 106,91,15,.err.
waitmap 1009,8,.err.
walkpos 25,24
talk 素材屋(牙、皮)
delay 1000
button 买
delay 900
ifitem 草的蔓,>=,1,m_b2
buy 草的蔓,1
delay 800
label m_b2
ifitem 柔软的黏土,>=,1,m_b3
buy 柔软的黏土,1
delay 800
label m_b3
button 离开
delay 500
button 离开
delay 500
ifitem 草的蔓,<,1,mats_fail
ifitem 柔软的黏土,<,1,mats_fail
label m_scale
ifitem 圣兽之鳞,>=,1,m_flower
print 去 24H 大厅「3.0任务行商」买圣兽之鳞（5 声望）……
call @hall_arrive
talk 3.0任务行商
delay 1200
buy 圣兽之鳞,1
delay 1000
; 买完会重新打开清单：回「0」关掉
button 0
delay 600
ifitem 圣兽之鳞,>=,1,m_flower
print 没买到圣兽之鳞：要 5 声望（声望不够就先去攒）、背包要有空位；原因看上一行脚本日志和聊天栏，处理后原地重跑会接着做。
end
label m_flower
ifitem 千年花(10)×5包,>=,1,m_open
ifitem 千年花,>=,1,m_ok
ifstone <,50000,nomoney2
print 去 24H 大厅「合成素材行商」买「千年花(10)×5包」（5 万石币）……
ifmap 2009,m_f_here
call @hall_arrive
label m_f_here
talk 合成素材行商
delay 1200
buy 千年花,1
delay 1000
; 买完是分类里的清单：回「0」关掉；再按一次是保险（已经关了就没有窗口，不会误点）
button 0
delay 600
button 0
delay 400
ifitem 千年花(10)×5包,>=,1,m_open
ifitem 千年花,>=,1,m_ok
print 没买到千年花（合成素材行商「[2.5]10级经典物理素材」里的「千年花(10)×5包」）：要 5 万石币、背包要留 5 格；原因看上一行脚本日志和聊天栏，处理后原地重跑会接着做。
end
label m_open
useitem 千年花(10)×5包
delay 1500
ifitem 千年花(10)×5包,>=,1,m_open_fail
ifitem 千年花,<,1,m_open_fail
label m_ok
ifitem 草的蔓,<,1,mats_fail
ifitem 柔软的黏土,<,1,mats_fail
ifitem 圣兽之鳞,<,1,mats_fail
return
label m_open_fail
print 千年花的包拆不开（背包要留 5 格空位），整理背包后重跑。
end

; ================= 走路 =================
; 在屋里先出门（出口都在左边 (0,5)，落在城里的门口）
label leave
ifmap 7207,lv_m
ifmap 7213,lv_m
ifmap 7210,lv_c
ifmap 7214,lv_c
return
label lv_m
walkpos 2,5
chmap 0,5,15,.err.
waitmap 7200,8,.err.
return
label lv_c
walkpos 2,5
chmap 0,5,15,.err.
waitmap 7200,8,.err.
return
; 喀尔斯(55,51)、莉娜(83,32)：快捷传送到他们旁边，talk 会走过去
label go_kurs
call leave
qwarp 7200,55,54
waitmap 7200,8,.err.
delay 500
return
label go_lina
call leave
qwarp 7200,83,34
waitmap 7200,8,.err.
delay 500
return
; 麦特家：城里 (60,85) 的门，没有花贝项链就进 7207，麦特在 (5,6)
label go_matt
ifmap 7207,gm_in
call leave
qwarp 7200,59,85
waitmap 7200,8,.err.
chmap 60,85,15,.err.
waitmap 7207,8,.err.
label gm_in
walkpos 4,6
return
; 城西南 (16,104) 的门：带着花贝项链、看过信才进卡蜜儿那间 7210，不然是空屋 7214
label go_carm
ifmap 7210,gc_in
call leave
qwarp 7200,15,104
waitmap 7200,8,.err.
chmap 16,104,15,.err.
waitmap 7210,8,carm_x
label gc_in
walkpos 2,4
return
; 对话：看到对话框就一路点完（放弃任务的选项脚本会自动避开）
label dlg
waitdlg *,0,4,dlg_ret
dlgauto YES,10,none
delay 600
label dlg_ret
return

label carm_x
print 城西南的门进去是空屋，卡蜜儿不在：要带着花贝项链和喀尔斯写的信（或已经见过卡蜜儿）。请先做完前面的步骤再跑。
end
label done
print 「水城爱情故事B」已完成：拿到力之手环（攻+37 防+37 敏-37 魅+8）。
beep
end
label other_done
print 已经做完「水城爱情故事A」（心之手环）：A、B 二选一，这一条做不了了。
end
label other_line
print 你已经选了「水城爱情故事A」（心之手环线），力之手环线（B）和它二选一，做不了：想做完请跑「水城爱情故事A」的脚本。
end
label lowlv
print 喀尔斯只理 100 级以上的人（原版条件 LV>99），先练级再来。
end
label bagfull
print 背包空位不够（接任务、领信与手环都要空 1~2 格），整理后原地重跑会接着做。
end
label bagfull_m
print 背包空位不够（花贝项链的材料：什么都没有时要 8 格——千年花拆开占 5 格，草的蔓、柔软的黏土、圣兽之鳞各 1 格），整理后原地重跑会接着做。
end
label nomoney
print 买草的蔓、柔软的黏土要 400 石币左右，石币不够。
end
label nomoney2
print 买千年花要 5 万石币，石币不够：先攒够再原地重跑，会接着做。
end
label mats_fail
print 材料没有凑齐或喀尔斯没有收：请看身上有没有千年花、草的蔓、柔软的黏土、圣兽之鳞各 1 个、还有花贝项链制作元件表，再重跑。
end
label .end.
end
label .err.
print [异常] 走路、换图或对话超时，原地重跑会照任务进度接着做。
end
`,
  },
};
