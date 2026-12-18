package world

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"sa/server/internal/store"
)

// 账号共享的随身寄放（stash.go）：开机迁移、同账号各角色共用、上限、家族守护兽。

func stashTestAccount(t *testing.T, db store.Store, name string, chars ...string) (store.Account, []store.Character) {
	t.Helper()
	acc, err := db.CreateAccount(context.Background(), name, "pw", "")
	if err != nil {
		t.Fatal(err)
	}
	var out []store.Character
	for _, cn := range chars {
		c, err := db.CreateCharacter(context.Background(), store.Character{AccountID: acc.ID, Name: cn, Sprite: 100000, Level: 30,
			Floor: 1000, X: 47, Y: 82, Vital: 20, Str: 20, Tgh: 10, Dex: 10, Earth: 10, Charm: 60})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return acc, out
}

// legacyPool 把旧格式的寄放写进角色存档（道具在 characters.pool，宠物在宠物栏 JSON 的 pool）。
func legacyPool(t *testing.T, db store.Store, c store.Character, itemIDs []int, pets []*Pet) store.Character {
	t.Helper()
	var items []*Item
	for _, id := range itemIDs {
		items = append(items, &Item{ID: id})
	}
	c.Pool = poolString(items)
	bag := parsePets("")
	bag.Pets[0] = &Pet{Name: "身上的" + c.Name, Level: 5}
	bag.Pool = pets
	c.Pets = bag.String()
	if err := db.SaveProgress(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetCharacter(context.Background(), c.AccountID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func petNames(pets []*Pet) string {
	var n []string
	for _, p := range pets {
		n = append(n, p.Name)
	}
	return strings.Join(n, ",")
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// 迁移：同账号两个角色各有东西 → 合并后一件不少；只有一个角色 → 内容不变；跑两次 → 不变；别的账号不受影响。
func TestMigrateStashMergesAccountCharacters(t *testing.T) {
	_, db, _ := setup(t)
	ctx := context.Background()
	acc1, cs1 := stashTestAccount(t, db, "mig_a", "迁甲", "迁乙")
	acc2, cs2 := stashTestAccount(t, db, "mig_b", "迁丙")
	acc3, cs3 := stashTestAccount(t, db, "mig_c", "迁丁")
	guard := &Pet{Name: "旧守护兽", Level: 9, Guard: true}
	a := legacyPool(t, db, cs1[0], []int{19626, 19626}, []*Pet{{Name: "甲宠一", Level: 1}, guard})
	b := legacyPool(t, db, cs1[1], []int{19627, 19628, 19629}, []*Pet{{Name: "乙宠一", Level: 2}})
	c := legacyPool(t, db, cs2[0], []int{19630}, nil)
	d := cs3[0] // 没有任何寄放
	_ = d

	if err := MigrateStash(ctx, db, quietLog()); err != nil {
		t.Fatal(err)
	}
	s1 := savedStash(t, db, acc1.ID)
	if len(s1.Items) != 5 || petNames(s1.Pets) != "甲宠一,旧守护兽,乙宠一" {
		t.Fatalf("同账号两个角色应合并成一份，一件不少：道具 %d 宠物 %s", len(s1.Items), petNames(s1.Pets))
	}
	ids := map[int]int{}
	for _, it := range s1.Items {
		ids[it.ID]++
	}
	if ids[19626] != 2 || ids[19627] != 1 || ids[19628] != 1 || ids[19629] != 1 {
		t.Errorf("道具内容不对：%v", ids)
	}
	if !s1.Pets[1].Guard || s1.Pets[1].GuardChar != a.ID {
		t.Errorf("旧档里带守护兽记号的宠物要记下是哪个角色的：%+v", s1.Pets[1])
	}
	s2 := savedStash(t, db, acc2.ID)
	if len(s2.Items) != 1 || s2.Items[0].ID != 19630 || len(s2.Pets) != 0 {
		t.Errorf("只有一个角色：内容应原样搬过去：%+v", s2)
	}
	if raw, _ := db.GetKV(ctx, psStashKey(acc3.ID)); raw != "" {
		t.Errorf("没有寄放的账号不该写出寄放存档：%q", raw)
	}

	// 角色那两处清空了，身上的宠物原封不动
	reload := func(c store.Character) store.Character {
		got, err := db.GetCharacter(ctx, c.AccountID, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, c := range []store.Character{a, b, c} {
		got := reload(c)
		bag := parsePets(got.Pets)
		if got.Pool != "" || len(bag.Pool) != 0 || bag.Pets[0] == nil || !strings.HasPrefix(bag.Pets[0].Name, "身上的") {
			t.Errorf("%s：角色那两处应清空、身上的宠物不动：pool=%q 寄放宠物 %d", c.Name, got.Pool, len(bag.Pool))
		}
	}
	if got := reload(cs3[0]); got.Pets != cs3[0].Pets || got.Pool != cs3[0].Pool {
		t.Errorf("没有寄放的角色不该被改写")
	}

	// 再跑一次（以及再跑两次）：什么都不变
	before := map[string]string{}
	for _, acct := range []int64{acc1.ID, acc2.ID, acc3.ID} {
		before[psStashKey(acct)], _ = db.GetKV(ctx, psStashKey(acct))
	}
	rows := map[int64]store.Character{}
	for _, c := range []store.Character{a, b, c, cs3[0]} {
		rows[c.ID] = reload(c)
	}
	for range 2 {
		if err := MigrateStash(ctx, db, quietLog()); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range before {
		if got, _ := db.GetKV(ctx, k); got != v {
			t.Errorf("重复迁移后 %s 变了", k)
		}
	}
	for _, x := range []store.Character{a, b, c, cs3[0]} {
		if got, want := reload(x), rows[x.ID]; got.Pool != want.Pool || got.Pets != want.Pets {
			t.Errorf("重复迁移后角色 %s 的存档变了", x.Name)
		}
	}
}

// 迁移之后，角色上线看到的就是合并后的那一份；合并后超过上限的照样留着能取，只是满了不能再存。
func TestMigratedStashOverLimitKeepsEverything(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	ctx := context.Background()
	acc, cs := stashTestAccount(t, db, "mig_over", "超甲", "超乙")
	var many []int
	for range 80 {
		many = append(many, 19626)
	}
	var pets []*Pet
	for i := range 40 {
		pets = append(pets, &Pet{Name: fmt.Sprintf("宠%d", i), Level: 1})
	}
	a := legacyPool(t, db, cs[0], many, pets)
	b := legacyPool(t, db, cs[1], many, pets)
	if err := MigrateStash(ctx, db, quietLog()); err != nil {
		t.Fatal(err)
	}
	_ = a
	b, _ = db.GetCharacter(ctx, acc.ID, b.ID) // 上线读的是迁移之后的存档
	cl := &fakeClient{}
	w.Enter(b, cl)
	w.Do(func() {
		p := w.players[int(b.ID)]
		if got := w.poolItemCount(p); got != 160 {
			t.Fatalf("合并后超过上限的也要都在：道具 %d / 160", got)
		}
		if got := w.poolPetCount(p); got != 80 {
			t.Fatalf("宠物 %d / 80", got)
		}
	})
	saved, _ := db.GetCharacter(ctx, acc.ID, b.ID)
	w.Leave(int(b.ID), cl)
	w.Do(func() {})
	cl2 := &fakeClient{}
	w.Enter(saved, cl2)
	w.Do(func() {
		p := w.players[int(b.ID)]
		if w.poolItemCount(p) != 160 || w.poolPetCount(p) != 80 {
			t.Fatalf("重新上线后数量变了：%d / %d", w.poolItemCount(p), w.poolPetCount(p))
		}
		p.char.Gold = 1_000_000
		slot := w.addItem(p.inv, &Item{ID: 19626})
		if why := w.psStoragePoolItem(p, slot); !strings.Contains(why, "满") {
			t.Errorf("超过上限只是不能再存：%q", why)
		}
		if why := w.psStorageDrawItem(p, 0); why != "" {
			t.Errorf("满了也要能取：%q", why)
		}
		if w.poolItemCount(p) != 159 {
			t.Errorf("取回后应剩 159：%d", w.poolItemCount(p))
		}
	})
}

// 迁移前读到的旧角色行上线：stashAdopt 兜底把旧寄放并进来；再上线不复制。
func TestStashAdoptLegacyOnLogin(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	ctx := context.Background()
	acc, cs := stashTestAccount(t, db, "adopt", "收甲", "收乙")
	a := legacyPool(t, db, cs[0], []int{19626}, []*Pet{{Name: "甲宠", Level: 1}})
	b := legacyPool(t, db, cs[1], []int{19627, 19628}, []*Pet{{Name: "乙宠", Level: 1}})
	// 没有跑开机迁移：每个角色上线时把自己身上留着的并进来（甲先上线只有自己的 1 件 1 只，乙上线后是 3 件 2 只）
	wantItems, wantPets := [][2]int{{1, 1}, {3, 2}}, [][2]int{{3, 2}, {3, 2}}
	for round := range 2 {
		for k, c := range []store.Character{a, b} {
			cl := &fakeClient{}
			w.Enter(c, cl)
			w.Do(func() {
				p := w.players[int(c.ID)]
				want := wantItems[k]
				if round == 1 {
					want = wantPets[k]
				}
				if w.poolItemCount(p) != want[0] || w.poolPetCount(p) != want[1] {
					t.Fatalf("第 %d 轮 %s 上线应看到 %d 件 %d 只：%d / %d", round+1, c.Name, want[0], want[1], w.poolItemCount(p), w.poolPetCount(p))
				}
				if p.char.Pool != "" || len(p.pets.Pool) != 0 {
					t.Errorf("角色身上那两处应清空")
				}
			})
			w.Leave(int(c.ID), cl)
			w.Do(func() {})
			// 第二轮拿数据库里存的新行上线（旧的 a、b 变量是迁移前的样子，只在第一轮用）
		}
		a, _ = db.GetCharacter(ctx, acc.ID, a.ID)
		b, _ = db.GetCharacter(ctx, acc.ID, b.ID)
	}
	if s := savedStash(t, db, acc.ID); len(s.Items) != 3 || len(s.Pets) != 2 {
		t.Fatalf("落盘的寄放应是 3 件 2 只：%d / %d", len(s.Items), len(s.Pets))
	}
}

// 同账号两个角色同时在线：甲存、乙取；宠物一样；写库的寄放就是内存里的那份。
func TestStashSharedBetweenCharacters(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	ctx := context.Background()
	acc, cs := stashTestAccount(t, db, "shared", "共甲", "共乙")
	ca, cb := &fakeClient{}, &fakeClient{}
	w.Enter(cs[0], ca)
	w.Enter(cs[1], cb)
	ia, ib := int(cs[0].ID), int(cs[1].ID)
	givePet(t, w, ia, petEnemy(t, g, 1), 5)
	w.Do(func() {
		pa, pb := w.players[ia], w.players[ib]
		pa.pets.Ride, pb.pets.Ride = -1, -1 // 起始宠物在骑乘中，骑乘中的不能寄放
		pa.char.Gold, pb.char.Gold = 100000, 100000
		slot := w.addItem(pa.inv, &Item{ID: 19626})
		if why := w.psStoragePoolItem(pa, slot); why != "" {
			t.Fatalf("甲应存得进：%s", why)
		}
		if w.poolItemCount(pb) != 1 {
			t.Fatalf("乙应看到甲存的：%d", w.poolItemCount(pb))
		}
		if why := w.psStorageDrawItem(pb, 0); why != "" {
			t.Fatalf("乙应取得出来：%s", why)
		}
		if w.countItem(pb, 19626) != 1 || w.poolItemCount(pa) != 0 {
			t.Errorf("取出后乙背包有 1 件、寄放空：%d / %d", w.countItem(pb, 19626), w.poolItemCount(pa))
		}
		// 宠物
		if why := w.psPetDepositRefuse(pa, 0); why != "" {
			t.Fatalf("甲的宠物应能寄放：%s", why)
		}
		w.psDoPetDeposit(pa, 0)
		if w.poolPetCount(pb) != 1 {
			t.Fatalf("乙应看到甲寄放的宠物：%d", w.poolPetCount(pb))
		}
		w.psDoPetDraw(pb, 0)
		if pb.pets.free() == 0 && pb.pets.Pets[0] == nil || w.poolPetCount(pa) != 0 {
			t.Errorf("乙领回后寄放应空：%d", w.poolPetCount(pa))
		}
		if pb.pets.Pets[0] == nil {
			t.Errorf("宠物应在乙身上")
		}
		// 角色自己那两处始终是空的；寄放的钱是各自付的
		if pa.char.Pool != "" || pb.char.Pool != "" || len(pa.pets.Pool) != 0 || len(pb.pets.Pool) != 0 {
			t.Errorf("角色那两处应保持空")
		}
	})
	// 落盘：KV 里是空的（都取回了），两个角色的存档一件不少
	if s := savedStash(t, db, acc.ID); len(s.Items) != 0 || len(s.Pets) != 0 {
		t.Errorf("都取回了，落盘的寄放应空：%+v", s)
	}
	sb, _ := db.GetCharacter(ctx, acc.ID, cs[1].ID)
	if !strings.Contains(sb.Items, "19626") || !strings.Contains(sb.Pets, "\"temp\"") {
		t.Errorf("乙的存档里要有取出来的东西：%q", sb.Items)
	}
}

// 两条线路（两个世界协程）上同账号的两个角色同时存：共用一个 StashHub，一件不丢（用 -race 跑更有说服力）。
func TestStashTwoLinesConcurrent(t *testing.T) {
	_, db, g := setup(t) // 只借它的数据库与资料；两条线路在这里自己建、配好再启动
	w1, w2 := New(g, db, quietLog(), 1), New(g, db, quietLog(), 2)
	w1.PrivateServer, w2.PrivateServer = true, true
	w2.ShareStash(w1.StashHub())
	ctx, cancel := context.WithCancel(context.Background())
	go w1.Run(ctx)
	go w2.Run(ctx)
	t.Cleanup(cancel)
	acc, cs := stashTestAccount(t, db, "twolines", "线甲", "线乙")
	w1.Enter(cs[0], &fakeClient{})
	w2.Enter(cs[1], &fakeClient{})
	var wg sync.WaitGroup
	for i, w := range []*World{w1, w2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := int(cs[i].ID)
			for range 40 {
				w.Do(func() {
					p := w.players[id]
					p.char.Gold = 1_000_000
					slot := w.addItem(p.inv, &Item{ID: 19626})
					if why := w.psStoragePoolItem(p, slot); why != "" {
						t.Errorf("存不进：%s", why)
					}
				})
			}
		}()
	}
	wg.Wait()
	w1.Do(func() {
		if n := w1.poolItemCount(w1.players[int(cs[0].ID)]); n != 80 {
			t.Errorf("两边各存 40 件应共 80 件：%d", n)
		}
	})
	if s := savedStash(t, db, acc.ID); len(s.Items) != 80 {
		t.Errorf("落盘的应是 80 件：%d", len(s.Items))
	}
}

// 上限：道具 100 件，第 101 件被拒；宠物 60 只（原来就是 60，没动），第 61 只被拒。
func TestStashLimits(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	if maxPoolItems != 100 {
		t.Fatalf("道具寄放上限应是 100：%d", maxPoolItems)
	}
	if psPetPoolMax < 50 {
		t.Fatalf("宠物寄放上限至少 50：%d", psPetPoolMax)
	}
	c, cl := petOwner(t, w, db, "limits", 30, 60)
	id := int(c.ID)
	givePet(t, w, id, petEnemy(t, g, 1), 5)
	w.Do(func() {
		p := w.players[id]
		p.pets.Ride = -1 // 新角色的起始宠物在骑乘中，骑乘中的不能寄放
		p.char.Gold = 10_000_000
		var items []*Item
		for range maxPoolItems - 1 {
			items = append(items, &Item{ID: 19626})
		}
		setPoolItems(w, p, items)
		slot := w.addItem(p.inv, &Item{ID: 19626})
		if why := w.psStoragePoolItem(p, slot); why != "" {
			t.Fatalf("第 100 件应存得进：%s", why)
		}
		slot = w.addItem(p.inv, &Item{ID: 19626})
		if why := w.psStoragePoolItem(p, slot); !strings.Contains(why, "满") || p.inv[slot] == nil {
			t.Errorf("第 101 件应被拒并留在背包：%q", why)
		}
		// 入口窗口写的上限
		w.openPortableStorageMain(p)
		var pets []*Pet
		for range psPetPoolMax - 1 {
			pets = append(pets, &Pet{Name: "满", Level: 1})
		}
		setPoolPets(w, p, pets)
		if why := w.psPetDepositRefuse(p, 0); why != "" {
			t.Fatalf("第 %d 只应存得进：%s", psPetPoolMax, why)
		}
		w.psDoPetDeposit(p, 0)
		if w.poolPetCount(p) != psPetPoolMax {
			t.Fatalf("应有 %d 只：%d", psPetPoolMax, w.poolPetCount(p))
		}
	})
	text := fmtMsgs(cl.take())
	if !strings.Contains(text, "item|100|100|50|") {
		t.Errorf("入口窗口应写 100 件上限：%s", text)
	}
	// 再来一只：寄放已满，第 psPetPoolMax+1 只被拒
	w.Do(func() {
		p := w.players[id]
		slot := -1
		for i, pt := range p.pets.Pets {
			if pt != nil && i != p.pets.Ride {
				slot = i
			}
		}
		if slot < 0 {
			t.Fatal("宠物栏里应还有可寄放的宠物")
		}
		if why := w.psPetDepositRefuse(p, slot); !strings.Contains(why, "满") {
			t.Errorf("宠物第 %d 只应被拒：%q", psPetPoolMax+1, why)
		}
	})
}

// 经验之壶「一人一件」：看的是这个角色的道具栏与账号共用的寄放；寄放里有就不能再买，取回后还是一件。
func TestStashExpPotRule(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	_, cs := stashTestAccount(t, db, "potrule", "壶甲", "壶乙")
	w.Enter(cs[0], &fakeClient{})
	w.Enter(cs[1], &fakeClient{})
	w.Do(func() {
		pa, pb := w.players[int(cs[0].ID)], w.players[int(cs[1].ID)]
		pot := w.newExpPotItem()
		if pot == nil {
			t.Skip("没有经验之壶的道具定义")
		}
		setPoolItems(w, pa, []*Item{pot})
		if !w.hasExpPot(pa) || !w.hasExpPot(pb) {
			t.Error("寄放里有壶：同账号两个角色都算有（不会多出一件）")
		}
	})
}

// ---------------- 家族守护兽 ----------------

// 守护兽可以存、可以取：取回的还是守护兽，家族资料不变；存着的时候不会被当成「守护兽消失了」。
func TestStashGuardPetStoreAndFetch(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	ctx := context.Background()
	acc, cs := stashTestAccount(t, db, "guard1", "族长甲", "同账号乙")
	cl := &fakeClient{}
	w.Enter(cs[0], cl)
	l := int(cs[0].ID)
	givePet(t, w, l, petEnemy(t, g, 1), 5)
	w.Do(func() {
		w.players[l].char.Gold = 200000
		w.players[l].setEventDone(4)
		w.players[l].pets.Ride = -1
	})
	w.Family(l, "A|守护家族|0|0|主旨|0")
	cl.take()
	var famPet string
	w.Do(func() {
		p := w.players[l]
		if !p.pets.Pets[0].Guard {
			t.Fatal("成立家族后第 1 格应是守护兽")
		}
		famPet = w.fam.list[1].PetName
		if why := w.psPetDepositRefuse(p, 0); why != "" {
			t.Fatalf("守护兽应存得进：%s", why)
		}
		w.psDoPetDeposit(p, 0)
		if w.poolPetCount(p) != 1 || p.pets.Pets[0] != nil {
			t.Fatalf("守护兽应进寄放")
		}
		pt := w.poolPets(p)[0]
		if !pt.Guard || pt.GuardChar != p.char.ID || !w.hasGuard(p) {
			t.Errorf("存着的时候守护兽记号还在、家族看得到它：%+v hasGuard=%v", pt, w.hasGuard(p))
		}
	})
	if s := savedStash(t, db, acc.ID); len(s.Pets) != 1 || !s.Pets[0].Guard {
		t.Errorf("落盘的寄放里应有守护兽：%+v", s.Pets)
	}
	// 下线再上线：存着守护兽不算「守护兽消失了」
	saved, _ := db.GetCharacter(ctx, acc.ID, cs[0].ID)
	w.Leave(l, cl)
	w.Do(func() {})
	cl2 := &fakeClient{}
	w.Enter(saved, cl2)
	if strings.Contains(fmtMsgs(cl2.take()), "守护兽消失了") {
		t.Error("守护兽存在寄放里，上线时不该提示守护兽消失")
	}
	w.Do(func() {
		p := w.players[l]
		if w.poolPetCount(p) != 1 || w.poolPets(p)[0].GuardChar != p.char.ID {
			t.Fatalf("重新上线后寄放里还是它")
		}
		// 取出来：还是守护兽，家族资料不变
		w.psDoPetDraw(p, 0)
		pt := p.pets.Pets[0]
		if pt == nil || !pt.Guard || pt.GuardChar != 0 || w.poolPetCount(p) != 0 {
			t.Fatalf("取回后应是身上的守护兽：%+v", pt)
		}
		if w.fam.list[1].PetName != famPet {
			t.Errorf("家族资料里的守护兽不该变：%q → %q", famPet, w.fam.list[1].PetName)
		}
	})
}

// 同账号另一个角色（没有家族）上线、取用，不会弄坏族长存在寄放里的守护兽；他也取不出来（用户 2026-11-30 定：不让取），族长自己领回仍是守护兽。
func TestStashGuardPetOtherCharacter(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	ctx := context.Background()
	_, cs := stashTestAccount(t, db, "guard2", "族长丙", "路人丁")
	cl := &fakeClient{}
	w.Enter(cs[0], cl)
	l := int(cs[0].ID)
	givePet(t, w, l, petEnemy(t, g, 1), 5)
	w.Do(func() {
		w.players[l].char.Gold = 200000
		w.players[l].setEventDone(4)
		w.players[l].pets.Ride = -1
	})
	w.Family(l, "A|守护家族二|0|0|主旨|0")
	w.Do(func() { w.psDoPetDeposit(w.players[l], 0) })
	// 路人丁上线：famLogin 会清非族长的守护兽记号，不能清到族长的
	other := &fakeClient{}
	w.Enter(cs[1], other)
	o := int(cs[1].ID)
	w.Do(func() {
		po := w.players[o]
		pets := w.poolPets(po)
		if len(pets) != 1 || !pets[0].Guard || pets[0].GuardChar != cs[0].ID {
			t.Fatalf("路人上线不能清掉族长的守护兽记号：%+v", pets)
		}
		po.char.Gold = 1000
		other.take()
		count := func() (n int) {
			for _, p := range po.pets.Pets {
				if p != nil {
					n++
				}
			}
			return
		}
		before := count() // 新角色自己带着新手骑宠
		w.psDoPetDraw(po, 0)
		if count() != before {
			t.Errorf("别的角色不该取得出族长的守护兽：宠物栏 %d → %d 只", before, count())
		}
		if pets := w.poolPets(po); len(pets) != 1 || !pets[0].Guard || pets[0].GuardChar != cs[0].ID {
			t.Fatalf("被拒之后守护兽应原样留在寄放里：%+v", pets)
		}
	})
	if !strings.Contains(fmtMsgs(other.take()), "只能由那个角色领回") {
		t.Error("应说明这只是其他角色的家族守护兽、只能由那个角色领回")
	}
	_ = ctx
	// 族长自己领回：仍是守护兽
	w.Do(func() {
		pl := w.players[l]
		w.psDoPetDraw(pl, 0)
		var got *Pet
		for _, p := range pl.pets.Pets {
			if p != nil && p.Guard {
				got = p
			}
		}
		if got == nil || got.GuardChar != 0 || w.poolPetCount(pl) != 0 {
			t.Errorf("族长自己领回的应仍是守护兽、寄放里不再有它：%+v", got)
		}
	})
}

// 存着守护兽时解散家族 / 重新指定：寄放里那只的记号跟着清掉。
func TestStashGuardPetClearedOnDisbandAndReassign(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	_, cs := stashTestAccount(t, db, "guard3", "族长戊")
	cl := &fakeClient{}
	w.Enter(cs[0], cl)
	l := int(cs[0].ID)
	givePet(t, w, l, petEnemy(t, g, 1), 5)
	givePet(t, w, l, petEnemy(t, g, 1), 6)
	w.Do(func() {
		w.players[l].char.Gold = 200000
		w.players[l].setEventDone(4)
		w.players[l].pets.Ride = -1
	})
	w.Family(l, "A|守护家族三|0|0|主旨|0")
	w.Do(func() { w.psDoPetDeposit(w.players[l], 0) })
	// 重新指定：第 2 只宠物（现在在宠物栏第 2 格）当守护兽，寄放里那只清掉
	w.Family(l, "X|P|1")
	w.Do(func() {
		p := w.players[l]
		if !p.pets.Pets[1].Guard {
			t.Fatal("第 2 格应成为守护兽")
		}
		if pt := w.poolPets(p)[0]; pt.Guard || pt.GuardChar != 0 {
			t.Errorf("重新指定后寄放里的旧守护兽记号应清掉：%+v", pt)
		}
		w.psDoPetDeposit(p, 1) // 新的守护兽也存进去
		if w.guardInStash(p) != 1 {
			t.Fatalf("寄放里应有 1 只守护兽")
		}
	})
	w.Family(l, "E|1") // 解散
	w.Do(func() {
		p := w.players[l]
		if w.guardInStash(p) != 0 || w.hasGuard(p) {
			t.Error("解散后寄放里的守护兽记号应清掉")
		}
		for _, pt := range w.poolPets(p) {
			if pt.Guard {
				t.Errorf("还有带记号的：%+v", pt)
			}
		}
	})
}
