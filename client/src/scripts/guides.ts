// 内置任务脚本：3.0 / 4.0 阶段指引（只看进度、印下一步，不代走路、对话、战斗）。
// 3.0 与 4.0 已合并成一个纪元，对所有人开放。
// 神秘老人只是普通 3.0 任务；各任务的前置只照原版资料（npc 的 REQUEST 条件），标题的版本号照官方（地城古瓜 = 3.0）。
// 由 assascript.ts 的 BUILTIN_SCRIPTS 拆出来（scripts/index.ts 合并）；脚本里的 call @名字 是共用片段（scripts/snippets.ts），引擎开跑时接上。

export const GUIDES_30_40: Record<string, string> = {
  "【3.0指引】金飞任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 进行中与已完成的指引由服务端按任务旗标、道具、宠物、所在楼层判断。
label .log.
ifquest 金飞任务,已接,guide_log
ifitem 捕捉飞龙证明书,>=,1,guide_cert
ifitem 打工少年的推荐函,>=,1,guide_letter
print 当前阶段：还没接金飞任务。下一步：到 24H 大厅（玛丽娜丝的便利商店）找 3.0任务行商 (18,33)，用 10 声望买「打工少年的推荐函」。
goto guide_end
label guide_letter
print 当前阶段：拿到打工少年的推荐函。下一步：到波拉岛 (501,647) 找霍特雷敦助手进训练师的住所（ESC 快捷传送到爱丽考古队驻地，出门往东南走），把推荐函交给霍特雷敦 (30,24)，换捕捉飞龙证明书。
goto guide_end
label guide_cert
ifpet 帖拉格恩,>=,1,guide_cert_pet
ifpet 洛卡伦恩,>=,1,guide_cert_pet
ifpet 加宝格恩,>=,1,guide_cert_pet
ifpet 朵拉比斯,>=,1,guide_cert_pet
print 当前阶段：拿到捕捉飞龙证明书。下一步：抓帖拉格恩、洛卡伦恩、加宝格恩、朵拉比斯其中一只（等级不限）；加宝格恩在吉鲁岛门的洞窟（吉鲁岛 (122,170) 入口）地下 1、2 楼都遇得到；ESC 快捷传送「分级练级 → 吉鲁北玛摩那斯区」到 (134,50)，一路往南走约 124 步到 (120,170)（途经 (154,79)、(142,109)、(133,139)、(118,153)），东边就是洞口。
goto guide_end
label guide_cert_pet
print 当前阶段：捕捉飞龙证明书和飞龙都有了。下一步：到波拉岛 (501,647) 找霍特雷敦助手进训练师的住所，把证明书和飞龙交给霍特雷敦 (30,24)，接下任务（飞龙不要设成出战或骑乘）。
goto guide_end
label guide_log
questhint 金飞任务
label guide_end
`,

  "【3.0指引】动物园任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 进行中会列出三只动物（拉斯基、1 级雷尔胖、1 级波波顿）还缺哪只、救拉斯基走到哪一步。
label .log.
ifquest 动物园任务,已接,guide_log
ifquest 金飞任务,已完成,guide_start
print 当前阶段：还不能接动物园任务。下一步：先做完金飞任务（执行「【3.0指引】金飞任务」看进度）。
goto guide_end
label guide_start
print 当前阶段：还没接动物园任务。下一步：伊甸园 (31,95) 进动物园，找沙利斯园长 (30,9) 接任务。救拉斯基那段要一直带着不可思议的贝壳（24H 大厅 1.82-2.0任务行商免费领）。
goto guide_end
label guide_log
questhint 动物园任务
label guide_end
`,

  "【3.0指引】神秘老人任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 做完后的流浪铸造师也会一起提示。
label .log.
ifquest 神秘老人任务,已接,guide_log
ifquest 动物园任务,已完成,guide_king
print 当前阶段：还不能接神秘老人任务。下一步：先做完动物园任务（含救出拉斯基）。
goto guide_end
label guide_king
ifquest 精灵王任务,已完成,guide_start
print 当前阶段：还不能接神秘老人任务。下一步：先做完精灵王任务。
goto guide_end
label guide_start
ifpet 塔斯夫,>=,1,guide_start_pet
print 当前阶段：还没接神秘老人任务。下一步：到伊甸园 (105,96) 找神秘老人接任务。之后要抓一只塔斯夫（出伊甸园西门 (9,120) 或南门 (95,189) 到伊甸园区遇敌，等级不限、不要改名）。
goto guide_end
label guide_start_pet
print 当前阶段：还没接神秘老人任务（塔斯夫已经有了）。下一步：到伊甸园 (105,96) 找神秘老人接任务，再把塔斯夫交给找宠物的小孩（伊甸园 (115,157)）。
goto guide_end
label guide_log
questhint 神秘老人任务
label guide_end
`,

  "【3.0指引】流浪铸造师 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 流浪铸造师在神秘老人任务做完后才收奇特的石头（任务日志只有「已完成」一行）。
label .log.
ifquest 流浪铸造师,已完成,guide_log
ifquest 神秘老人任务,进行中,guide_busy
ifquest 神秘老人任务,已完成,guide_ready
print 当前阶段：还不能做。下一步：先做完神秘老人任务（执行「【3.0指引】神秘老人任务」看进度），铸造师才收奇特的石头。
goto guide_end
label guide_busy
print 当前阶段：神秘老人任务进行中，流浪铸造师现在不收石头。下一步：先打倒黑暗精灵王、做完神秘老人任务，再拿一颗奇特的石头给他。
goto guide_end
label guide_ready
ifitem 奇特的石头,>=,1,guide_stone
print 当前阶段：神秘老人任务已完成。下一步：从伊甸园 (181,52) 守门人进幻影之界拿一颗奇特的石头，拿去交给伊甸园 (147,153) 的流浪铸造师。石头每被拿走一次就换到第三层的另一间，现在在哪一间看下一行：
questhint 神秘老人任务
goto guide_end
label guide_stone
print 当前阶段：拿到奇特的石头。下一步：交给伊甸园 (147,153) 的流浪铸造师，换加工投掷石。
goto guide_end
label guide_log
questhint 流浪铸造师
label guide_end
`,

  "【3.0指引】盐矿任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 要人物 91 级以上、金飞任务做完。
label .log.
ifquest 盐矿任务,已接,guide_log
ifquest 金飞任务,已完成,guide_start
print 当前阶段：还不能接盐矿任务。下一步：先做完金飞任务。
goto guide_end
label guide_start
print 当前阶段：还没接盐矿任务。下一步：人物要 91 级以上；到伊甸园 (61,60) 进民房找盐商比兹 (9,8) 接任务，再到塔耳塔地城入口 (14,1) → 中央区 (12,1) → 北方通道 (0,7) 进盐矿管理处找沙尔特 (14,12)。
goto guide_end
label guide_log
questhint 盐矿任务
label guide_end
`,

  "【3.0指引】水怪任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 要人物 91 级以上、金飞任务做完，见克拉肯要带不可思议的贝壳。
label .log.
ifquest 水怪任务,已接,guide_log
ifquest 金飞任务,已完成,guide_start
print 当前阶段：还不能接水怪任务。下一步：先做完金飞任务。
goto guide_end
label guide_start
print 当前阶段：还没接水怪任务。下一步：人物要 91 级以上；到尼克斯水城 (104,27) 找近卫长邬莉叶接任务。接下后先去伊甸动物园找副园长巴克 (41,4) 要回小水怪，再下地下水路把小水怪还给克拉肯（先下水路的话会被克拉肯拉去打一场，之后还是要回来找巴克）。
goto guide_end
label guide_log
questhint 水怪任务
label guide_end
`,

  "【3.0指引】水城爱情故事A (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 心之手环线（A，攻-37 防+37 敏+37 魅+8）。和力之手环线（B）二选一：选了一条，另一条就做不了。
label .log.
ifquest 水城爱情故事A,已接,guide_log
ifquest 水城爱情故事B,已完成,guide_other_done
ifquest 水城爱情故事B,进行中,guide_other
ifquest 金飞任务,已完成,guide_start
print 当前阶段：还不能接水城爱情故事。下一步：先做完金飞任务。
goto guide_end
label guide_start
print 当前阶段：还没接水城爱情故事。下一步：人物要 100 级以上；到尼克斯水城 (55,51) 找喀尔斯接任务 → 找莉娜 (83,32) 说「喀尔斯」拿花圈 → 回喀尔斯说「莉娜」。之后选心之手环：进麦特家（水城 (60,85)）对麦特说「卡蜜儿」。
goto guide_end
label guide_other_done
print 当前阶段：你已经做完力之手环线（B）。下一步：两条线二选一，心之手环线做不了了。
goto guide_end
label guide_other
print 当前阶段：你走的是力之手环线（B），和心之手环线二选一，现在不能改。下一步：执行「【3.0指引】水城爱情故事B」看进度。
goto guide_end
label guide_log
print （心之手环、力之手环二选一；下面的指引会标明你走的是哪一条）
questhint 水城爱情故事A
label guide_end
`,

  "【3.0指引】水城爱情故事B (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 力之手环线（B，攻+37 防+37 敏-37 魅+8）。和心之手环线（A）二选一：选了一条，另一条就做不了。
label .log.
ifquest 水城爱情故事B,已接,guide_log
ifquest 水城爱情故事A,已完成,guide_other_done
ifquest 水城爱情故事A,进行中,guide_other
ifquest 金飞任务,已完成,guide_start
print 当前阶段：还不能接水城爱情故事。下一步：先做完金飞任务。
goto guide_end
label guide_start
print 当前阶段：还没接水城爱情故事。下一步：人物要 100 级以上；到尼克斯水城 (55,51) 找喀尔斯接任务 → 找莉娜 (83,32) 说「喀尔斯」拿花圈 → 回喀尔斯说「莉娜」。之后选力之手环：对莉娜说「卡蜜儿」。
goto guide_end
label guide_other_done
print 当前阶段：你已经做完心之手环线（A）。下一步：两条线二选一，力之手环线做不了了。
goto guide_end
label guide_other
print 当前阶段：你走的是心之手环线（A），和力之手环线二选一，现在不能改。下一步：执行「【3.0指引】水城爱情故事A」看进度。
goto guide_end
label guide_log
print （心之手环、力之手环二选一；下面的指引会标明你走的是哪一条）
questhint 水城爱情故事B
label guide_end
`,

  "【3.0指引】小小战士大大志向 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「小小战士大大志向」= jobdaily 第 39 条（事件 98–105，地城古瓜；官方 3.0 地城任务「料理铁人的修业」）。原版接任务的条件：LV>100、金飞（81）、精灵王（72）、神秘老人（84）。进行中、已完成的指引由服务端按旗标、道具、宠物、所在楼层算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 小小战士大大志向,已接,guide_log
print 当前阶段：还没接小小战士大大志向。下一步：101 级以上，并完成金飞任务、精灵王任务、神秘老人任务（原版接任务的条件）。到塔耳塔地城东南区 (26,26) 进战士团，从 (32,29) 进餐厅找古瓜 (14,6) 接任务。
ifquest 金飞任务,已完成,pre_1
print 前置还差：金飞任务。
label pre_1
ifquest 精灵王任务,已完成,pre_2
print 前置还差：精灵王任务。
label pre_2
ifquest 神秘老人任务,已完成,pre_3
print 前置还差：神秘老人任务（原版要先做完才接得到）。
label pre_3
goto guide_end
label guide_log
questhint 小小战士大大志向
label guide_end
`,

  "【3.0指引】捉迷藏的里奥 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「捉迷藏的里奥」= jobdaily_h5 第 76 条（单机补的官方 3.0 任务，没有任务旗标，靠身上的「里奥的愿藏娃娃」1/10～9/10 记进度）。身上有娃娃就是进行中，指引（第几次、里奥现在在哪）由服务端算好（quest_guide30.go 的 guide30Leo），这里用 questhint 读出来；没有娃娃时任务日志里没有这个任务，只能印固定的说明。
label .log.
ifquest 捉迷藏的里奥,已接,guide_log
print 当前阶段：身上没有「里奥的愿藏娃娃」（还没开始，或上一轮已经领过奖）。下一步：到北岛找他，点他对话就会拿到「里奥的愿藏娃娃」1/10（背包留 1 格），不用说暗语。
print 里奥躲在北岛 15 个点轮流出现（全服共用），每被找到一次就换去下一个点，走完 15 点回第 1 点。第 1 点是卡坦村外左方 (215,92)，依序是：2 小猪岛入口前的树旁 (581,333)；3 萨姆吉尔村内酒保上方（村内）(126,64)；4 梦德洞窟附近、梦德守门者上方 (454,121)；5 过了萨村庄园后的右方 (656,629)；6 再往北一点的树林空地 (658,597)；7 霍尔特村的左方 (536,118)；8 玛丽娜丝渔村右方的出口 (117,640)；9 小猪岛入口前的树旁 (562,358)；10 柯尔克村里 (35,62)；11 玄黄的那个小岛 (350,345)；12 阿布洞前 (154,384)；13 愿藏桥往下走不远处 (416,475)；14 岬之家的后面 (651,687)；15 阿布洞口前不远处 (167,399)。现在他在哪，看任务窗口里「捉迷藏的里奥」那一项的提示。
print 找满 10 次的奖励：一件随机素材（灵木的叶、强的绳、魔术笔(油性)、上等的黏土、出水草、追灯草、硬的壳、最坚实的绳其一）加一只随机 1 级宠物（石龟、卡拉宝斯、鲁尼帖斯、姆伊、卡克尔其一）。领奖前宠物栏要留 1 格（放不下他不收娃娃、也不换位置）。拿完奖励后再找他会从 1/10 重新开始，可以重复做。
goto guide_end
label guide_log
questhint 捉迷藏的里奥
label guide_end
`,

  "【4.0指引】火神祭任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「火神祭任务」= jobdaily 第 40 条（事件 110，npc/eden3/offer）。进行中、已完成的指引由服务端按旗标、道具、宠物、所在楼层算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 火神祭任务,已接,guide_log
print 当前阶段：还没接火神祭任务。下一步：要先完成 2.5 精灵王任务，91 级以上，并完成成人礼、金飞任务。到弗烈顿火城（ESC 快捷传送），从 (59,110) 进民房找受伤的德夫 (13,10) 接任务。
ifquest 成人礼,已完成,pre_1
print 前置还差：成人礼。
label pre_1
ifquest 金飞任务,已完成,pre_2
print 前置还差：金飞任务。
label pre_2
ifquest 精灵王任务,已完成,pre_3
print 前置还差：精灵王任务。
label pre_3
goto guide_end
label guide_log
questhint 火神祭任务
label guide_end
`,

  "【4.0指引】火灵勇士任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「火灵勇士任务」= jobdaily 第 41 条（事件 111，npc/eden3/warrior、npc/add80/eden3/warrior）。进行中、已完成的指引由服务端按旗标、道具、宠物、所在楼层算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 火灵勇士任务,已接,guide_log
print 当前阶段：还没接火灵勇士任务。下一步：101 级以上，并完成成人礼、金飞任务、火神祭任务。ESC 快捷传送「火山祭坛」，从祭坛南边出口 (18,44) 出去到火山道场，(39,75) 进火灵道场柜台找团长辛克莱尔 (16,8) 接任务。
ifquest 成人礼,已完成,pre_1
print 前置还差：成人礼。
label pre_1
ifquest 金飞任务,已完成,pre_2
print 前置还差：金飞任务。
label pre_2
ifquest 火神祭任务,已完成,pre_3
print 前置还差：火神祭任务。
label pre_3
goto guide_end
label guide_log
questhint 火灵勇士任务
label guide_end
`,

  "【4.0指引】火城黑虎任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「火城黑虎任务」= jobdaily 第 42 条（事件 112，卡罗的回忆，npc/eden3/karo）。进行中、已完成的指引由服务端按旗标、道具、宠物、所在楼层算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 火城黑虎任务,已接,guide_log
ifitem 葳娜的缎带,>=,1,guide_ribbon
print 当前阶段：还没接火城黑虎任务。下一步：要先完成 2.5 精灵王任务，90 级以上，并完成成人礼、金飞任务。去蒙达山：ESC 快捷传送「蒙达村」，从村子北边出口 (33,25) 出村到伊甸大陆东方，往西走到 (82,364) 进蒙达村地下通路，(55,13) 进海底通道，(89,19) 上蒙达山，山上 (36,74) 进山洞通道，从洞口 (6,23) 进去找葳娜 (15,15) 拿葳娜的缎带。
ifquest 成人礼,已完成,pre_1
print 前置还差：成人礼。
label pre_1
ifquest 金飞任务,已完成,pre_2
print 前置还差：金飞任务。
label pre_2
ifquest 精灵王任务,已完成,pre_3
print 前置还差：精灵王任务。
label pre_3
goto guide_end
label guide_ribbon
ifmap 60305,guide_room
print 当前阶段：拿到葳娜的缎带。下一步：到蒙达山山洞通道（蒙达山 36,74 进洞），带着缎带和守在洞口的黑豹查拉 (6,24) 对话，进去找变了样子的葳娜 (15,15) 接任务。
goto guide_end
label guide_room
print 当前阶段：查拉放你进了葳娜的房间。下一步：找变了样子的葳娜 (15,15) 对话接任务（缎带会交给她）。
goto guide_end
label guide_log
questhint 火城黑虎任务
label guide_end
`,

  "【4.0指引】风城小猪任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「风城小猪任务」= jobdaily 第 43 条（事件 113、121，npc/eden3/pig）。进行中、已完成的指引由服务端按旗标、道具、宠物、所在楼层算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 风城小猪任务,已接,guide_log
print 当前阶段：还没接风城小猪任务。下一步：90 级以上，并完成成人礼、金飞任务、火城黑虎任务。到亚伊欧风城（ESC 快捷传送），从 (35,129) 进民房找小男孩欧弟 (18,11) 接任务。之后一路要带着不可思议的贝壳（24H 大厅 1.82-2.0任务行商免费领）。
ifquest 成人礼,已完成,pre_1
print 前置还差：成人礼。
label pre_1
ifquest 金飞任务,已完成,pre_2
print 前置还差：金飞任务。
label pre_2
ifquest 火城黑虎任务,已完成,pre_3
print 前置还差：火城黑虎任务。
label pre_3
goto guide_end
label guide_log
questhint 风城小猪任务
label guide_end
`,

  "【4.0指引】风城王子任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「风城王子任务」= jobdaily 第 44 条（事件 114，npc/eden3/prince）。进行中、已完成的指引由服务端按旗标、道具、宠物、所在楼层算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 风城王子任务,已接,guide_log
print 当前阶段：还没接风城王子任务。下一步：90 级以上，并完成成人礼、金飞任务、火城黑虎任务、风城小猪任务。到亚伊欧风城 (86,134) 找守卫队长进王宫，找老臣布得耳斯 (27,10) 接任务、领找王子的委托书。
ifquest 成人礼,已完成,pre_1
print 前置还差：成人礼。
label pre_1
ifquest 金飞任务,已完成,pre_2
print 前置还差：金飞任务。
label pre_2
ifquest 火城黑虎任务,已完成,pre_3
print 前置还差：火城黑虎任务。
label pre_3
ifquest 风城小猪任务,已完成,pre_4
print 前置还差：风城小猪任务。
label pre_4
goto guide_end
label guide_log
questhint 风城王子任务
label guide_end
`,

  "【4.0指引】贪婪的林务局长 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「贪婪的林务局长」= jobdaily 第 45 条（事件 115，npc/add80/eden3/lumberjack）。进行中、已完成的指引由服务端按旗标、道具、宠物、所在楼层算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 贪婪的林务局长,已接,guide_log
print 当前阶段：还没接贪婪的林务局长。下一步：90 级以上，并完成成人礼、金飞任务、火城黑虎任务、风城小猪任务、风城王子任务。到玛丽娜丝渔村 (46,71) 找风精灵弗斯温蒂接任务。
ifquest 成人礼,已完成,pre_1
print 前置还差：成人礼。
label pre_1
ifquest 金飞任务,已完成,pre_2
print 前置还差：金飞任务。
label pre_2
ifquest 火城黑虎任务,已完成,pre_3
print 前置还差：火城黑虎任务。
label pre_3
ifquest 风城小猪任务,已完成,pre_4
print 前置还差：风城小猪任务。
label pre_4
ifquest 风城王子任务,已完成,pre_5
print 前置还差：风城王子任务。
label pre_5
goto guide_end
label guide_log
questhint 贪婪的林务局长
label guide_end
`,

  "【4.0指引】水城顽皮公主 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「水城顽皮公主」= jobdaily 第 46 条（事件 124、116，npc/eden3/princess）。进行中、已完成的指引由服务端按旗标、道具、宠物、所在楼层算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 水城顽皮公主,已接,guide_log
print 当前阶段：还没接水城顽皮公主。下一步：要先完成 2.5 精灵王任务，90 级以上，并完成成人礼、金飞任务、火城黑虎任务。到尼克斯水城 (100,22) 进尼克斯王宫，找女王娜丽斯 (45,18) 接任务。
ifquest 成人礼,已完成,pre_1
print 前置还差：成人礼。
label pre_1
ifquest 金飞任务,已完成,pre_2
print 前置还差：金飞任务。
label pre_2
ifquest 火城黑虎任务,已完成,pre_3
print 前置还差：火城黑虎任务。
label pre_3
ifquest 精灵王任务,已完成,pre_4
print 前置还差：精灵王任务。
label pre_4
goto guide_end
label guide_log
questhint 水城顽皮公主
label guide_end
`,

  "【4.0指引】讦谯龙任务 (阶段指引)": `; 只显示阶段指引：当前阶段、下一步做什么、怎么做。不代走路、不代对话、不代战斗（用户 2026-11-27 定：3.0–4.0 只给指引）。
; 任务日志「讦谯龙任务」= jobdaily 第 77 条（官方 4.0 蜥蜴任务，npc/eden3/gan：加加村霍奇斯、水井地下洞窟庄董）。原版这个任务没有任务旗标，靠身上的道具和宠物推进：
; 身上有手电筒到布伊比的牙任何一件、或带着艾蜜 / 雷诛 / 讦谯龙时任务日志才有这一条（进行中），没有「已完成」，可以重复做。阶段指引由服务端按道具、宠物算好（quest_guide40.go），这里用 questhint 读出来。
label .log.
ifquest 讦谯龙任务,已接,guide_log
print 当前阶段：还没接讦谯龙任务（第一次做，或中途把任务道具弄丢了要重来，都是从这一步开始）。下一步：先完成成人礼。建议 76 级以上（要抓三只 79 级人宠，自己至少 74 级），身上准备 2 万石币，另备「贝诺美斯Lv4棍棒」（24H 大厅初级军需官卖 15520 石币，猛毒不耗气，最多扣到剩 1 血，毒不死；行动脚本没有会自己去买）。准备好了到加加村 (94,60) 找村民霍奇斯拿手电筒。全程要抓三只 79 级人宠（艾蜜、雷诛、讦谯龙），活捉时不要带分身，否则会被分身打死：赶路用 ESC 快捷传送——雷诛在「分级练级 → 五兄弟的山寨」进去再走上 4 楼，小象区用「分级练级 → 吉鲁北玛摩那斯区」落地再往南走约 26 步（福尔德村外的石头洞穴只是备用路线）。做完交回讦谯龙，庄董会送你随机一瓶改点酒（威士忌 / 白兰地 / 高梁酒 / 伏特加，喝下去把那一项的 10 点退回来重新分配；那一项不足 10 点时用不了，也不会消耗）。这个任务可以重复做。
ifquest 成人礼,已完成,pre_1
print 前置还差：成人礼。
label pre_1
ifquest 精灵王任务,已完成,pre_2
print 前置还差：精灵王任务。
label pre_2
goto guide_end
label guide_log
questhint 讦谯龙任务
label guide_end
`,
};
