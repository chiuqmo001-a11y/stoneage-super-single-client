package battle

import "testing"

// 回复连骑宠一起：按人与骑宠各缺多少的比例分（Magic_RideGetHP），两边都不超过上限；没骑就全给人。
func TestRideHeal(t *testing.T) {
	p := player(0)
	p.HP = p.MaxHP - 20
	p.Ride = &Mount{Name: "m", HP: 20, MaxHP: 100, Atk: 10, Def: 10, Quick: 10}
	ch, pet := p.heal(50) // 缺 20 + 80 = 100：人拿 10、骑宠拿 40
	if ch != 10 || pet != 40 || p.HP != p.MaxHP-10 || p.Ride.HP != 60 {
		t.Fatalf("应按 20:80 分：人 %d 骑宠 %d（hp %d/%d ride %d）", ch, pet, p.HP, p.MaxHP, p.Ride.HP)
	}
	ch, pet = p.heal(1000) // 多出来的不算
	if ch != 10 || pet != 40 || p.HP != p.MaxHP || p.Ride.HP != 100 {
		t.Fatalf("超过上限应截掉：人 %d 骑宠 %d", ch, pet)
	}
	p.Ride.Fell = true
	p.HP -= 30
	if ch, pet = p.heal(50); ch != 30 || pet != 0 {
		t.Fatalf("落马后只回人：人 %d 骑宠 %d", ch, pet)
	}
}

// 骑乘时挨打的闪避、被会心用人宠分摊的敏捷（20% 人 + 80% 骑宠）；没骑、落马就是自己的敏捷。
func TestRideDefQuick(t *testing.T) {
	p := player(0)
	p.Quick = 10
	if got := p.defQuick(); got != 10 {
		t.Fatalf("没骑应是自己的敏捷：%v", got)
	}
	p.Ride = &Mount{Name: "m", HP: 100, MaxHP: 100, Quick: 200}
	if got := p.defQuick(); got != 10*0.2+200*0.8 {
		t.Fatalf("骑着应 20%% 人 + 80%% 骑宠：%v", got)
	}
	// 敌人打骑着高敏骑宠的人：被会心的机率比没骑时低（守方敏捷高）、闪避比没骑时高
	b := New(rnd(9))
	a := &Fighter{Slot: 10, Level: 50, HP: 100, MaxHP: 100, Atk: 50, Def: 10, Quick: 100}
	riding := b.criticalPer(a, p)
	p.Ride.Fell = true
	walking := b.criticalPer(a, p)
	if riding >= walking {
		t.Fatalf("骑高敏骑宠时被会心的机率应较低：骑 %d 没骑 %d", riding, walking)
	}
	p.Ride.Fell = false
	dodge := func() int {
		n := 0
		for i := 0; i < 4000; i++ {
			if b.duck(a, p, 0) {
				n++
			}
		}
		return n
	}
	rideDodge := dodge()
	p.Ride.Fell = true
	walkDodge := dodge()
	if rideDodge <= walkDodge {
		t.Fatalf("骑高敏骑宠时闪避应较高：骑 %d 没骑 %d", rideDodge, walkDodge)
	}
}
