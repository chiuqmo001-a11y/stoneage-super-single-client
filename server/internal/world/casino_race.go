package world

import (
	"fmt"
	"strings"
	"time"
)

// 宠物竞速场（7005）：npc_petracemaster.c（主持人）+ npc_petracepet.c（三只赛跑的宠物）。
// 每局从 27 组同系宠物里随机挑一组（petracegra），三只的「状况」随机（良好 / 普通 / 不佳 / 未知，原版只是显示，不影响跑法）。
// 下注 2 分钟（PETRACEDROPSTAKETIME），押注格是 x22–28 的 y21 / 24 / 27 三排，分别押第 1 / 2 / 3 只；押一张扣 2 分，押中拿回 4 分。
// 跑的时候每只宠物每一步先掷 RAND(0,8)：0 攻击（停 1.5 秒）、1 晕倒（停 2.5 秒）、2 站着（停 0.5 秒），其余照常跑；
// 最后一段直线（showstop）不会再停。三只都到终点后宣布第一名、发积分，30 秒后换下一组宠物开下一局。
// 原版宠物每步随机间隔 20–100 ms；专用 20 ms 时钟按到期时间推进，攻击／晕倒／站立停顿照原版。
//
// 赛道依原版 7005 的三个 routeto 路线：右侧起跑、向上、沿上方转向左侧，再沿左侧抵达终点。

const (
	raceDropStake = 120 * time.Second // PETRACEDROPSTAKETIME
	raceShowWin   = 30 * time.Second  // PETRACESHOWWIN
	raceStretchY  = 30                // 抵达原版 showstop 区（y=30）后，最后直线不再触发停顿
)

type racePetGroup struct {
	sprites [3]int
	names   [3]string
}

// racePetGroups 是 petracegra（_DROPSTAKENEW 版）。
var racePetGroups = []racePetGroup{
	{[3]int{100820, 100821, 100822}, [3]string{"扑满乌力", "乌力莱德", "乌力固力"}},
	{[3]int{100823, 100824, 100825}, [3]string{"布依布鲁", "布依布依", "布依胖"}},
	{[3]int{100842, 100843, 100844}, [3]string{"尼加斯", "尼基斯", "特洛可斯"}},
	{[3]int{100852, 100853, 100855}, [3]string{"克拉尔", "拉斯基", "克达达"}},
	{[3]int{100859, 100856, 100857}, [3]string{"可卡特", "卡卡特", "昆依特"}},
	{[3]int{100864, 100865, 100866}, [3]string{"蓝宝", "瑞德宝", "毛宝"}},
	{[3]int{100829, 100826, 100827}, [3]string{"比比加", "加加", "加斯奥"}},
	{[3]int{100830, 100832, 100833}, [3]string{"乌宝依", "威比", "乌拉拉"}},
	{[3]int{100883, 100884, 100885}, [3]string{"尤里蛙", "裘里蛙", "艾尔蛙"}},
	{[3]int{100898, 100900, 100901}, [3]string{"可可恩", "布兰恩", "迪布恩"}},
	{[3]int{100834, 100836, 100837}, [3]string{"贝洛金", "贝洛贝", "贝洛波波"}},
	{[3]int{100838, 100840, 100841}, [3]string{"蓝龟", "龟之钢", "卡拉龟"}},
	{[3]int{100879, 100881, 100880}, [3]string{"迪加", "波波顿", "砂鲨"}},
	{[3]int{100888, 100887, 100889}, [3]string{"莫拉司", "欧瑟菲", "玛斯特"}},
	{[3]int{100913, 100914, 100915}, [3]string{"莱姆洛斯", "朱利洛斯", "辛普洛斯"}},
	{[3]int{100845, 100846, 100847}, [3]string{"呼波波", "呼鲁鲁", "鲁拉其斯"}},
	{[3]int{100849, 100850, 100851}, [3]string{"邦诺斯娜", "杨格斯", "迪基格斯"}},
	{[3]int{100878, 100876, 100877}, [3]string{"玻洛布斯", "加耶布斯", "迪米布斯"}},
	{[3]int{100908, 100909, 100906}, [3]string{"阿米朵", "邦司凉朵", "朵巴奈特"}},
	{[3]int{100916, 100918, 100919}, [3]string{"立杜鲁斯", "巴克亚司", "雷德力克斯"}},
	{[3]int{100860, 100862, 100861}, [3]string{"司尔顿", "梅尔顿", "格尔希洛"}},
	{[3]int{100867, 100870, 100868}, [3]string{"欧林吉鲁", "芭拉芭", "史凯鲁"}},
	{[3]int{100871, 100873, 100874}, [3]string{"普鲁夏", "萨格鲁", "玛斯贝卡"}},
	{[3]int{100894, 100895, 100896}, [3]string{"固力摩", "摩吉摩吉", "摩米索拉"}},
	{[3]int{100902, 100903, 100905}, [3]string{"格里兰", "摩里", "塔斯夫"}},
	{[3]int{100912, 100911, 100910}, [3]string{"伊夫霍恩", "布依伦斯", "布莱兹"}},
	{[3]int{100891, 100892, 100893}, [3]string{"嘎吱拉", "哥斯哥斯", "蒙哥拉斯"}},
}

var raceStates = []string{"良好", "普通", "不佳", "未知"}

// raceRoute 是原版 7005 每只宠物的起点与三个转向／终点座标。
func raceRoute(k int) [][2]int {
	routes := [3][][2]int{
		{{33, 33}, {33, 12}, {18, 11}, {17, 33}},
		{{35, 26}, {35, 10}, {16, 9}, {15, 33}},
		{{37, 18}, {37, 8}, {14, 7}, {13, 33}},
	}
	if k < 0 || k >= len(routes) {
		return nil
	}
	return routes[k]
}

type raceGame struct {
	master *entity
	pets   [3]*entity
	phase  int // 0 下注中（NPC_State_WaitDropStake）、1 赛跑中、2 宣布第一名（ShowWinPet）
	group  int
	states [3]string
	wins   [27][3]int // 各组每只的胜场（petracegra 的 pet1win..）
	change time.Time  // 下一个状态的时间（NPC_WORK_STATECHANGE）
	say    time.Time  // 下一次倒数广播
	next        [3]time.Time
	masterNext  time.Time // 原版竞速期间主持人每 3 秒检查一次三只宠物是否全部抵达
	wp          [3]int
	done   [3]bool
	hidden [3]bool
	goal   int
	winner int
}

func (w *World) newRace(now time.Time) *raceGame {
	ms, pets := w.casinoFindNPC(casinoFloorRace, "PetRaceMaster"), w.casinoFindNPC(casinoFloorRace, "PetRacePet")
	if len(ms) == 0 || len(pets) < 3 {
		return nil
	}
	g := &raceGame{master: ms[0], states: [3]string{"良好", "良好", "良好"}, winner: -1}
	copy(g.pets[:], pets[:3])
	w.raceReset(g, now, false)
	return g
}

// raceReset 换一组宠物、回到起点、开放下注（ShowWinPet 结束时）。
func (w *World) raceReset(g *raceGame, now time.Time, newGroup bool) {
	if newGroup {
		g.group = w.rnd.IntN(len(racePetGroups))
		for i := range g.states {
			g.states[i] = raceStates[w.rnd.IntN(len(raceStates))]
		}
	}
	grp := racePetGroups[g.group]
	for i, p := range g.pets {
		start := raceRoute(i)[0]
		p.dir = moveDir(0, -1)
		if g.hidden[i] {
			p.x, p.y = start[0], start[1]
			p.name, p.sprite = grp.names[i], grp.sprites[i]
			w.addToFloor(p)
			w.announce(p)
			g.hidden[i] = false
		} else {
			if p.name != grp.names[i] || p.sprite != grp.sprites[i] {
				p.name, p.sprite = grp.names[i], grp.sprites[i]
				w.regroundView(p)
			}
			w.casinoTeleport(p, start[0], start[1])
		}
		g.wp[i], g.done[i], g.next[i] = 1, false, time.Time{}
	}
	g.goal, g.winner = 0, -1
	g.phase, g.change, g.say = 0, now.Add(raceDropStake), now.Add(30*time.Second)
	w.casino().open[casinoFloorRace] = true
}

// raceTick 是 NPC_PetRaceMasterLoop + NPC_PetRacePetLoop。
func (w *World) raceTick(g *raceGame, now time.Time) {
	fl := casinoFloorRace
	switch g.phase {
	case 0:
		if now.Before(g.change) {
			if !now.Before(g.say) {
				rest := int(g.change.Sub(now).Round(time.Second) / time.Second)
				var msg string
				switch {
				case rest > 30:
					msg = fmt.Sprintf("还有%2d分钟%2d秒就要开跑了，请大家踊跃下注！", rest/60, rest%60)
					g.say = now.Add(30 * time.Second)
				default:
					msg = fmt.Sprintf("还有%2d秒就要开跑了，请大家踊跃下注！", rest)
					switch {
					case rest > 10:
						g.say = now.Add(10 * time.Second)
					case rest > 5:
						g.say = now.Add(5 * time.Second)
					default:
						g.say = now.Add(time.Second)
					}
				}
				w.casinoSay(fl, g.master, msg, colorWhite)
			}
			return
		}
		w.casino().open[fl] = false
		w.casinoSay(fl, g.master, "请大家停止下注，宠物赛跑开始罗！", colorWhite)
		g.phase = 1
		// 原版 NPC_PetRaceMasterLoop 将三只宠物设为 Run，并把首次 LOOPINTERVAL 设为 1000ms。
		for i := range g.next {
			g.next[i] = now.Add(time.Second)
		}
		g.masterNext = now.Add(3 * time.Second) // PETRACEMASTER_PETRACING_LOOPTIME
	case 1:
		for i, p := range g.pets {
			if !g.done[i] && !now.Before(g.next[i]) {
				w.racePetStep(g, i, p, now)
			}
		}
		if !now.Before(g.masterNext) {
			g.masterNext = now.Add(3 * time.Second)
			if g.goal == len(g.pets) {
				win := g.pets[g.winner]
				w.casinoSay(fl, g.master, "竞赛结束，胜利的宠物是："+win.name, colorYellow)
				g.wins[g.group][g.winner]++
				g.phase, g.change, g.say = 2, now.Add(raceShowWin), now.Add(10*time.Second)
				w.casinoPay(fl, g.master, petRace1+g.winner) // NPC_givePriceToPlayer
			}
		}
	case 2:
		if !now.Before(g.say) { // 第一名每 10 秒随便做个动作
			w.doAction(g.pets[g.winner], w.rnd.IntN(12), false)
			g.say = now.Add(10 * time.Second)
		}
		if !now.Before(g.change) {
			w.raceReset(g, now, true)
			w.casinoSay(fl, g.master, "宠物竞速准备中，请大家踊跃下注！", colorYellow)
		}
	}
}

// racePetStep 是 NPC_PetRacePetLoop 的 NPC_State_Run 一次。
func (w *World) racePetStep(g *raceGame, i int, p *entity, now time.Time) {
	fl := casinoFloorRace
	route := raceRoute(i)
	target := route[g.wp[i]]
	interval := 50 * time.Millisecond // 原版动作分支默认值；只有一般移动分支才抽 RAND(20,100)
	r := 3
	// 原版以「下一目标点」判断 showstop；进入 x<=STOPX 且 y>=STOPY 的最后直线后不再触发停顿。
	if !(target[0] <= route[len(route)-1][0] && target[1] >= raceStretchY) {
		r = w.rnd.IntN(9)
	}
	say := func(lines ...string) { // 1/4 的机会，9 句里挑到前 3 句才说
		if w.rnd.IntN(4) == 1 {
			if k := w.rnd.IntN(9); k < len(lines) {
				w.casinoSay(fl, g.master, lines[k], colorWhite)
			}
		}
	}
	switch r {
	case 0: // 攻击
		interval = 1500 * time.Millisecond
		w.doAction(p, actAttack, false)
		say("哦～看来"+p.name+"好像发威了唷！", p.name+"使出了奋力的一击～", "咦..."+p.name+"发怒了？")
	case 1: // 晕倒
		interval = 2500 * time.Millisecond
		w.doAction(p, actDown, false)
		say(p.name+"好像晕倒了呢...", p.name+"受伤了吗？", "嘿..."+p.name+"晕倒後又勇敢的爬起来了！")
	case 2: // 站立
		interval = 500 * time.Millisecond
		w.doAction(p, actStand, false)
	default: // 原版只有一般移动时才抽 RAND(20,100)
		interval = time.Duration(20+w.rnd.IntN(81)) * time.Millisecond
	}
	g.next[i] = now.Add(interval)
	t := target
	if p.x == t[0] && p.y == t[1] {
		if g.wp[i]+1 < len(route) {
			g.wp[i]++
			return
		}
		// 到终点
		g.done[i] = true
		g.goal++
		if g.winner < 0 {
			g.winner = i
			w.doAction(p, actStand, false)
			w.casinoSay(fl, g.master, "首先到达目的地的是..."+p.name, colorWhite)
		} else {
			w.removeFromFloor(p) // 原版传到 888 层藏起来
			g.hidden[i] = true
			w.casinoSay(fl, g.master, "接着到达目的地的是..."+p.name, colorWhite)
		}
		return
	}
	w.casinoStep(p, t[0], t[1])
}

// raceStatusText 是「宠物状况」窗口。
func (w *World) raceStatusText() string {
	g := w.casino().race
	if g == nil {
		return "\n\n　　现在没有比赛。"
	}
	total := g.wins[g.group][0] + g.wins[g.group][1] + g.wins[g.group][2]
	var sb strings.Builder
	sb.WriteString("　　　　　宠物状况\n")
	for i := range g.pets {
		rate := 0.0
		if total > 0 {
			rate = float64(g.wins[g.group][i]) / float64(total)
		}
		fmt.Fprintf(&sb, "\n%s号　%s\n　%d胜%d败　状况：%s　胜率%.2f", fw(i+1), racePetGroups[g.group].names[i],
			g.wins[g.group][i], total-g.wins[g.group][i], g.states[i], rate)
	}
	return sb.String()
}

const raceRuleText = "竞速场规则：\n参加竞速的宠物总共有三只，\n可以依照宠物的状况或喜好下注。\n" +
	"把彩卷丢在想押的号码前方，\n押一张扣２分，猜中拿回４分。\n竞速结束时主持人会自动计算。\n" +
	"离开房间或登出的话，押的彩卷\n和积分都拿不回来唷！"
