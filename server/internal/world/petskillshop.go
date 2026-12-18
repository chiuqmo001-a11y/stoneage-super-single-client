package world

import (
	"fmt"
	"strconv"
	"strings"

	"sa/server/internal/data"
)

// 宠物技能店（npc_petskillshop.c）：参数 pet_skill 列出卖的技能编号，skill_rate 是价格倍率。
// 窗口是 petskillshop（WINDOW_MESSAGETYPE_PETSKILLSHOP），文字照原版的字串：
//   "1|店名|main_msg|技能名|价格|说明|技能名|价格|说明…"（_VERSION_25：每个技能后面没有 "|0"）
// 客户端回传 "第几个技能|第几只宠物|第几格|价格"（都从 1 起，价格服务端会重算）。

const seqPetSkillShop = 260 // CHAR_WINDOWTYPE_WINDOWPETSKILLSHOP

// petSkillShopEntry 店里的一项技能与价格（原版 = 技能价格 × skill_rate；单机补的照 psPetShopExtraSkills 的价）。
type petSkillShopEntry struct {
	skill *data.Skill
	price int
}

// psPetShopExtraSkills 单机补进渔村宠物店（2003 的「饲育员」，参数档 gamedata/npc/genout/psks_2003_18_14）的技能：
// 2026-11-27 用户定，常规宠技不再由培育大师 / 初级军需官的「常规宠技大全」卖，统一在渔村宠物店学；
// 大全里有、这位饲育员原版清单（0,1,2,3,10,51,200,201,11,20,40,30,150,130,61,80,90,110）没有的 12 个补在原版清单后面，
// 价格用常规宠技大全原来的石币价（原版那 18 个照旧用技能价格 × skill_rate）。只在单机（PrivateServer）生效。
var psPetShopExtraSkills = []psSkillOffer{
	{31, "双重突击", 6000},
	{50, "背水之战其之1", 2000},
	{120, "地球一周", 6000},
	{626, "手下留情(抓宠)", 3000},
	{542, "疾速攻击", 4000},
	{543, "破除防御之2", 5000},
	{619, "回旋攻击", 5000},
	{620, "威吓攻击", 5000},
	{621, "追迹攻击", 5000},
	{506, "MP攻击", 4000},
	{60, "毒攻击", 2500},
	{100, "泥醉攻击", 2500},
}

// psPetShopFloor / psPetShopName 补技能的那位饲育员（渔村宠物店）。
const (
	psPetShopFloor = 2003
	psPetShopName  = "饲育员"
)

// petSkillShopList：参数 pet_skill 里的技能（找不到的略过，ILLEGAL 的原版不卖）；单机的渔村饲育员再补 psPetShopExtraSkills。
func (w *World) petSkillShopList(n *entity) []petSkillShopEntry {
	list, _ := data.ArgField(n.npc.Arg, "pet_skill")
	rate := petSkillRate(n)
	var out []petSkillShopEntry
	have := map[int]bool{}
	for _, id := range strings.Split(list, ",") {
		if s := w.game.Battle.Skills[data.Atoi(id)]; strings.TrimSpace(id) != "" && s != nil {
			out = append(out, petSkillShopEntry{s, int(float64(s.Price) * rate)})
			have[s.ID] = true
		}
	}
	if w.PrivateServer && n.floor == psPetShopFloor && n.npc.Name == psPetShopName {
		for _, ex := range psPetShopExtraSkills {
			if s := w.game.Battle.Skills[ex.SkillID]; s != nil && !have[s.ID] {
				out = append(out, petSkillShopEntry{s, ex.Price})
			}
		}
	}
	return out
}

func petSkillRate(n *entity) float64 {
	s, ok := data.ArgField(n.npc.Arg, "skill_rate")
	if !ok {
		return 1.0
	}
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

// petSkillShopOpen 是 NPC_PetSkillShopTalked + NPC_PetSkillMakeStr：面对面 2 格内或相邻。
func (w *World) petSkillShopOpen(p, n *entity) {
	if !faceToFace(p, n, 2) && max(abs(p.x-n.x), abs(p.y-n.y)) > 1 {
		return
	}
	w.petSkillShopWindow(p, n)
}

func (w *World) petSkillShopWindow(p, n *entity) {
	msg, ok := data.ArgField(n.npc.Arg, "main_msg")
	if !ok {
		return
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "1|%s|%s", n.name, msg)
	for _, en := range w.petSkillShopList(n) {
		fmt.Fprintf(&sb, "|%s|%d|%s", en.skill.Name, en.price, en.skill.Comment)
	}
	w.sendWindow(p, n, "petskillshop", 0, seqPetSkillShop, sb.String())
}

// petSkillShopReply 是 NPC_PetSkillShopWindowTalked：换掉宠物的第 slot 格技能，收技能价格 × skill_rate。
// 离 NPC 超过 2 格、战斗中、钱不够都不处理；买完重新显示窗口。
func (w *World) petSkillShopReply(p, n *entity, text string) {
	if max(abs(p.x-n.x), abs(p.y-n.y)) > 2 || p.fight != nil {
		return
	}
	f := strings.Split(text, "|")
	for len(f) < 4 {
		f = append(f, "")
	}
	skill, petNo, slot := data.Atoi(f[0]), data.Atoi(f[1]), data.Atoi(f[2])-1
	list := w.petSkillShopList(n)
	pet := w.petAt(p, petNo-1)
	if skill < 1 || skill > len(list) || pet == nil || slot < 0 || slot >= petSkillMax {
		return
	}
	s, cost := list[skill-1].skill, list[skill-1].price
	if p.char.Gold < cost {
		return
	}
	pet.Skills[slot] = s.ID // CHAR_setPetSkill
	p.char.Gold -= cost
	w.petsChanged(p)
	w.sendInventory(p)
	w.petSkillShopWindow(p, n)
}
