package world

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"

	"sa/server/internal/battle"
)

// 单机模拟家族成员系统（psclan.go）：
//   - 随着玩家个人声望、已占庄园数量、庄园声望与版本纪元的提升，源源不断有像真玩家一样的模拟族人主动慕名加入你的家族；
//   - 每位模拟成员都有独立的姓名、外观、职业定位（输出/奶妈/控场）、等级、专属时代战宠与个人声望，会随时间与参战不断练级成长；
//   - 若玩家已通过官方家族管理员成立家族，这些模拟成员会自动同步写入真实家族成员名单（达到 5 人正式成立门槛，家族名单里真实可见）；
//   - 在【四大庄园踢馆 / 庄园守馆】时，若玩家队伍未满 5 人，最精锐的模拟家族成员会带着各自战宠自动列阵助战，战后还会获得经验升级与成长！

const (
	psSeqClanRoster = 9287
	simClanIDBase   = int64(800_000_000)
	simClanMax      = 30
)

type simClanMember struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Sprite   int    `json:"sprite"`
	Level    int    `json:"lv"`
	Role     string `json:"role"`  // dps / healer / control
	PetID    int    `json:"petId"` // 当前主战宠 enemyID
	PetName  string `json:"petName"`
	PetLevel int    `json:"petLv"`
	Fame     int    `json:"fame"` // 模拟成员个人声望（内部值 ×100）
	Wins     int    `json:"wins"` // 参与踢馆/守馆胜场
	JoinedAt int64  `json:"joinedAt"`
}

type simClanState struct {
	Members      []simClanMember `json:"members"`
	LastTrainDay int64           `json:"lastTrain"`
	NextSeq      int             `json:"nextSeq"`
}

var simClanNamePool = []string{
	"阿布", "萨姆猛将", "渔村阿海", "加加铁卫", "卡村疾风",
	"暴龙驯兽师", "绿虎骑士", "红人龙控", "机暴先锋", "年兽猎人",
	"琉璃剑圣", "玄黄战魂", "漆黑行者", "英雄岛老兵", "伊甸守护",
	"尼斯小霸王", "雷龙车夫", "料理大厨", "灵石矿工", "天空勇者",
	"海贼猎手", "图腾祭司", "白虎近卫", "青龙游侠", "朱雀法师",
	"玄武重盾", "星光牧师", "深海潜行者", "石器老炮", "尼斯传说",
}

var simClanSprites = []int{
	100000, 100005, 100010, 100015, 100020, 100025,
	100030, 100035, 100040, 100045, 100050, 100055,
}

func simClanPetForEra(stage int, idx int) (int, string) {
	type petPick struct {
		id   int
		name string
	}
	var pool []petPick
	switch {
	case stage >= Era70:
		pool = []petPick{{2449, "黑狼"}, {2080, "无魔兽"}, {1946, "机豹"}, {1645, "金暴"}, {353, "机暴"}, {1845, "青龙"}}
	case stage >= Era50:
		pool = []petPick{{1946, "机豹"}, {1975, "暗月狼"}, {1979, "地魔兽"}, {1980, "水魔兽"}, {353, "机暴"}, {1645, "金暴"}}
	case stage >= Era40:
		pool = []petPick{{353, "机暴"}, {1645, "金暴"}, {1795, "水年兽"}, {352, "红暴"}, {351, "蓝暴"}, {310, "金虎"}}
	case stage >= Era30:
		pool = []petPick{{352, "红暴"}, {351, "蓝暴"}, {1794, "地年兽"}, {1796, "火年兽"}, {55, "蓝人龙"}, {333, "蓝雷龙"}}
	default: // 2.5（人龙：54 利则诺顿=绿、55 扬奇洛斯=蓝、57 邦奇诺=红，同 quickwarp.ts / psequip_v2.go）
		pool = []petPick{{57, "红人龙"}, {55, "蓝人龙"}, {54, "绿人龙"}, {307, "绿虎"}, {310, "金虎"}, {333, "蓝雷龙"}, {38, "石龟"}}
	}
	p := pool[idx%len(pool)]
	return p.id, p.name
}

// desiredClanMembers 根据玩家个人声望、占领庄园数、庄园声望、人物等级与版本纪元计算应慕名加入的模拟家族人数（2..30）。
func (w *World) desiredClanMembers(e *entity) int {
	if e == nil || e.isClone {
		return 0
	}
	fameDisp := e.char.Fame / 100
	owned := w.manorAnyOwnedCount(e)
	era := max(Era25, w.getEra(e))

	// 基础 2 位初始热心族友 + 声望吸引 + 九大庄园号召 + 版本进度 + 等级威望
	want := 2
	want += min(10, fameDisp/120)
	want += min(12, owned*2)
	want += min(6, (era-Era25)*1)
	if e.char.Level >= 30 {
		want++
	}
	if e.char.Level >= 80 {
		want++
	}
	if e.char.Trans >= 1 {
		want += 2
	}
	return min(simClanMax, max(2, want))
}

func (w *World) loadClanState(e *entity) simClanState {
	var st simClanState
	if e == nil || e.isClone {
		return st
	}
	if val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_clan_members:%d", e.char.ID)); err == nil && val != "" {
		_ = json.Unmarshal([]byte(val), &st)
	}
	return st
}

func (w *World) saveClanState(e *entity, st simClanState) {
	if e == nil || e.isClone {
		return
	}
	b, _ := json.Marshal(st)
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_clan_members:%d", e.char.ID), string(b))
}

// syncSimClanMembers 检查声望/庄园/等级增长，自动招募新模拟族人、推进现有族人练级与战宠升级，并同步至官方家族名单。
// 返回（当前总模拟成员数，本次新加入人数）。
func (w *World) syncSimClanMembers(e *entity, notify bool) (int, int) {
	if !w.PrivateServer || e == nil || e.isClone {
		return 0, 0
	}
	st := w.loadClanState(e)
	want := w.desiredClanMembers(e)
	era := max(Era25, w.getEra(e))
	nowUnix := w.now().Unix()

	usedNames := map[string]bool{}
	for _, m := range st.Members {
		usedNames[m.Name] = true
	}

	roles := []string{cloneRoleDPS, cloneRoleDPS, cloneRoleHealer, cloneRoleControl}
	joined := 0
	var joinedNames []string
	for len(st.Members) < want && len(st.Members) < simClanMax {
		st.NextSeq++
		seq := st.NextSeq
		name := ""
		for k := 0; k < len(simClanNamePool); k++ {
			cand := simClanNamePool[(seq+k-1)%len(simClanNamePool)]
			if !usedNames[cand] {
				name = cand
				break
			}
		}
		if name == "" {
			name = fmt.Sprintf("族友%d号", seq)
		}
		usedNames[name] = true

		// 新加入成员等级跟随玩家当前等级上下小幅浮动（至少 15 级，方便立刻能帮手）
		baseLv := max(15, e.char.Level-4+rand.IntN(7))
		baseLv = min(MaxLevel, baseLv)
		petID, petName := simClanPetForEra(era, seq)
		petLv := min(MaxLevel, max(15, baseLv+rand.IntN(4)-1))
		role := roles[(seq-1)%len(roles)]

		m := simClanMember{
			ID:       simClanIDBase + e.char.ID*100 + int64(seq),
			Name:     name,
			Sprite:   simClanSprites[(seq-1)%len(simClanSprites)],
			Level:    baseLv,
			Role:     role,
			PetID:    petID,
			PetName:  petName,
			PetLevel: petLv,
			Fame:     (20 + baseLv*3) * 100,
			JoinedAt: nowUnix,
		}
		st.Members = append(st.Members, m)
		joined++
		joinedNames = append(joinedNames, fmt.Sprintf("%s(Lv.%d·%s)", m.Name, m.Level, m.PetName))
	}

	// 模拟成员随玩家成长持续自主练级（每次间隔 >= 5 分钟或玩家等级远高于成员时自动追赶练级，并随版本换强力宠）
	progressed := false
	if nowUnix-st.LastTrainDay >= 300 || joined > 0 {
		st.LastTrainDay = nowUnix
		for i := range st.Members {
			m := &st.Members[i]
			targetLv := min(MaxLevel, max(m.Level, e.char.Level+2))
			if m.Level < targetLv {
				gain := max(1, (targetLv-m.Level+1)/2)
				m.Level = min(MaxLevel, m.Level+gain)
				m.PetLevel = min(MaxLevel, max(m.PetLevel+gain, m.Level))
				m.Fame += gain * 150
				progressed = true
			}
			// 进入更高版本后，部分精锐模拟成员自动换上新版本招牌战宠
			if era >= Era30 && m.PetID < 350 && rand.IntN(3) == 0 {
				m.PetID, m.PetName = simClanPetForEra(era, i+era)
				progressed = true
			}
		}
	}

	if joined > 0 || progressed {
		w.saveClanState(e, st)
	}
	// 同步写入官方家族成员表（若玩家已创建/身处家族且为族长）
	w.syncSimMembersIntoOfficialFamily(e, st.Members)

	if notify && joined > 0 {
		show := joinedNames
		if len(show) > 3 {
			show = show[:3]
		}
		suffix := ""
		if len(joinedNames) > 3 {
			suffix = fmt.Sprintf(" 等 %d 人", len(joinedNames))
		}
		w.sysMsg(e, fmt.Sprintf("【家族招新】因你的声望与威望提升，模拟玩家 %s%s 慕名加入家族战队（当前 %d 人，踢馆/守馆将自动列阵助战）！",
			strings.Join(show, "、"), suffix, len(st.Members)), colorYellow)
	}
	return len(st.Members), joined
}

// syncSimMembersIntoOfficialFamily 把模拟族人同步到玩家担任族长的真实家族中（支持家族成员查看与正式成立判定）。
func (w *World) syncSimMembersIntoOfficialFamily(e *entity, sims []simClanMember) {
	if e == nil || w.fam == nil || len(sims) == 0 {
		return
	}
	defer w.famLock()()
	fm, _, me := w.fmOf(e)
	if fm == nil || me == nil || me.Duty != fmDutyLeader {
		return
	}
	changed := false
	existing := map[int64]int{}
	for i, m := range fm.Members {
		if m != nil {
			existing[m.ID] = i
		}
	}
	for _, sm := range sims {
		if idx, ok := existing[sm.ID]; ok {
			m := fm.Members[idx]
			if m.Level != sm.Level || m.Fame != sm.Fame {
				m.Level = sm.Level
				m.Fame = sm.Fame
				changed = true
			}
			continue
		}
		// 找一个空位插入正式成员
		slot := -1
		for i := 1; i < fmMaxMember; i++ {
			if fm.Members[i] == nil {
				slot = i
				break
			}
		}
		if slot < 0 {
			break
		}
		duty := fmDutyMember
		if fm.elders() < 2 && sm.Level >= 50 {
			duty = fmDutyElder
		}
		fm.Members[slot] = &fmMember{
			ID:       sm.ID,
			Name:     sm.Name,
			Level:    sm.Level,
			Duty:     duty,
			Fame:     sm.Fame,
			Momentum: (sm.Level + sm.Wins*5) * 100,
			Event:    true,
		}
		changed = true
	}
	if changed {
		fm.recount()
		w.fam.save(fm)
	}
}

// buildClanAllyEntity 为庄园踢馆/守馆临时构建一名模拟家族助战成员实体（含独立属性、装备与专属战宠，战后清理不污染玩家正常队伍）。
func (w *World) buildClanAllyEntity(owner *entity, sm simClanMember, idx int) *entity {
	w.cloneSeq++
	cid := cloneIDBase + w.cloneSeq
	lv := max(10, sm.Level)
	// 按等级与角色定位分配真实石器四围点数（每级 3 点 + 初始 20 点）
	totalPts := 20 + (lv-1)*3
	var vit, str, tgh, dex int
	switch sm.Role {
	case cloneRoleHealer:
		vit, tgh, dex, str = totalPts*40/100, totalPts*30/100, totalPts*25/100, totalPts*5/100
	case cloneRoleControl:
		dex, vit, tgh, str = totalPts*45/100, totalPts*30/100, totalPts*20/100, totalPts*5/100
	default: // dps
		str, dex, vit, tgh = totalPts*42/100, totalPts*30/100, totalPts*20/100, totalPts*8/100
	}
	cl := &entity{
		id:          cid,
		kind:        "player",
		name:        fmt.Sprintf("[族]%s", sm.Name),
		sprite:      sm.Sprite,
		floor:       owner.floor,
		x:           owner.x,
		y:           owner.y,
		dir:         owner.dir,
		client:      nopClient{},
		visible:     map[int]bool{},
		fs:          fsParty,
		isClone:     true,
		cloneOwner:  owner.id,
		cloneRole:   sm.Role,
		clonePetSrc: -1,
		fm:          owner.fm,
		dispTrans:   dispTransOf(sm.Name), // 名字颜色：同一个族人每次叫出来都一样
	}
	cl.char = owner.char
	cl.char.ID = int64(cid)
	cl.char.Name = cl.name
	cl.char.Level = lv
	cl.char.Vital, cl.char.Str, cl.char.Tgh, cl.char.Dex = vit, str, tgh, dex
	cl.inv = parseInventory(owner.inv.String())
	cl.magic = parseMagic(magicString(owner.magic))
	cl.pets = &petBag{Battle: -1, Ride: -1}

	// 构建模拟成员自己的时代战宠并升至 sm.PetLevel
	if w.game.Battle != nil {
		if pt := w.createAuthenticPet(sm.PetID, cl.char.ID, true); pt != nil {
			targetLv := max(1, min(MaxLevel, sm.PetLevel))
			for pt.Level < targetLv {
				w.petLevelUp(pt)
				pt.Level++
			}
			pt.VariableAI = battle.MaxVariableAI
			d, _ := w.petDerive(pt)
			pt.HP = d.HP
			cl.pets.Pets[0] = pt
			cl.pets.Battle = 0
		}
	}
	maxHP, maxMP := w.maxHPMP(cl)
	cl.char.HP, cl.char.MP = maxHP, maxMP
	cl.level = lv
	return cl
}

// pickClanReinforcements 挑出最多 need 名最精锐的模拟家族成员（优先补齐 1 奶妈 + 输出/控场）。
func (w *World) pickClanReinforcements(owner *entity, need int) []simClanMember {
	if need <= 0 {
		return nil
	}
	w.syncSimClanMembers(owner, false)
	st := w.loadClanState(owner)
	if len(st.Members) == 0 {
		return nil
	}
	list := append([]simClanMember(nil), st.Members...)
	sort.Slice(list, func(i, j int) bool {
		if list[i].Level != list[j].Level {
			return list[i].Level > list[j].Level
		}
		return list[i].Wins > list[j].Wins
	})
	var picked []simClanMember
	used := map[int64]bool{}
	// 优先确保至少带 1 名奶妈
	for _, m := range list {
		if m.Role == cloneRoleHealer && len(picked) < need {
			picked = append(picked, m)
			used[m.ID] = true
			break
		}
	}
	for _, m := range list {
		if len(picked) >= need {
			break
		}
		if used[m.ID] {
			continue
		}
		picked = append(picked, m)
		used[m.ID] = true
	}
	return picked
}

// rewardClanReinforcements 庄园战后给参战模拟成员加经验、升级并累加胜场与声望。
func (w *World) rewardClanReinforcements(owner *entity, ids []int64, won bool) string {
	if owner == nil || len(ids) == 0 {
		return ""
	}
	idSet := map[int64]bool{}
	for _, id := range ids {
		idSet[id] = true
	}
	st := w.loadClanState(owner)
	lvUps := 0
	for i := range st.Members {
		m := &st.Members[i]
		if !idSet[m.ID] {
			continue
		}
		if won {
			m.Wins++
			m.Fame += 300
			if m.Level < MaxLevel {
				m.Level++
				m.PetLevel = min(MaxLevel, m.PetLevel+1)
				lvUps++
			}
		} else {
			m.Fame += 100
		}
	}
	w.saveClanState(owner, st)
	w.syncSimMembersIntoOfficialFamily(owner, st.Members)
	if won && lvUps > 0 {
		return fmt.Sprintf("｜👥 助战的 %d 位模拟族人获实战历练，其中 %d 人升级！", len(ids), lvUps)
	}
	return ""
}

func (w *World) handleClanRosterSelect(p, n *entity, idx int) {
	st := w.loadClanState(p)
	list := append([]simClanMember(nil), st.Members...)
	sort.Slice(list, func(i, j int) bool { return list[i].Level > list[j].Level })
	shown := min(4, len(list))
	switch {
	case idx >= 1 && idx <= shown:
		m := list[idx-1]
		w.sysMsg(p, fmt.Sprintf("【家族成员详情】%s（Lv.%d · 定位:%s）｜主战宠：%s(Lv.%d)｜个人声望：%d｜踢馆/守馆胜场：%d（庄园战队伍不满5人时自动出战！）",
			m.Name, m.Level, cloneRoleLabel(m.Role), m.PetName, m.PetLevel, m.Fame/100, m.Wins), colorYellow)
	case idx == shown+1:
		cnt, joined := w.syncSimClanMembers(p, false)
		fameDisp := p.char.Fame / 100
		nextFame := ((fameDisp / 120) + 1) * 120
		if joined > 0 {
			w.sysMsg(p, fmt.Sprintf("【家族招新成功】新增 %d 名模拟族人加入！当前家族模拟成员共 %d/%d 人，全员已同步练级！", joined, cnt, simClanMax), colorYellow)
		} else {
			w.sysMsg(p, fmt.Sprintf("【家族招新】当前已有 %d/%d 名模拟族人（声望达 %d、占领更多庄园可吸引更多高手加盟）！", cnt, simClanMax, nextFame), colorYellow)
		}
	case idx == shown+2:
		w.handleClanCmd(p)
	}
}

func (w *World) handleClanCmd(e *entity) {
	cnt, _ := w.syncSimClanMembers(e, false)
	st := w.loadClanState(e)
	list := append([]simClanMember(nil), st.Members...)
	sort.Slice(list, func(i, j int) bool { return list[i].Level > list[j].Level })
	var parts []string
	for i, m := range list {
		if i >= 12 {
			parts = append(parts, fmt.Sprintf("…等共%d人", len(list)))
			break
		}
		parts = append(parts, fmt.Sprintf("%s(Lv%d·%s·%s)", m.Name, m.Level, cloneRoleLabel(m.Role), m.PetName))
	}
	w.sysMsg(e, fmt.Sprintf("【模拟家族成员(%d/%d人)】踢馆/守馆时自动补齐5人阵：%s", cnt, simClanMax, strings.Join(parts, "、")), colorYellow)
}

// tickSimClanMembers 世界定时轮询时给在线玩家静默刷新模拟家族成员招新与自主练级。
func (w *World) tickSimClanMembers() {
	if !w.PrivateServer {
		return
	}
	for _, p := range w.players {
		if p == nil || p.isClone || p.fight != nil {
			continue
		}
		w.syncSimClanMembers(p, true)
	}
}
