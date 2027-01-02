package world

import "testing"

// 職業專精獨立於版本紀元：4.0 封頂時仍可選擇、保存，並立即套用戰鬥屬性。
func TestProfessionSpecializationIndependentOfEraCap(t *testing.T) {
	w, id, _ := expPotWorld(t, "jobindependent", 50)
	w.PrivateServer = true
	w.Do(func() {
		e := w.players[id]
		if got := w.getEra(e); got != Era40 {
			t.Fatalf("測試應維持 4.0 封頂，得到紀元 %d", got)
		}
		// 4.0 封頂時，職業專精必須在導師清單中可直接點選，而不是 7.0 鎖定列。
		jobVisible := false
		for _, row := range w.eraHubRows(e) {
			if row.name == "职业专精" {
				jobVisible = true
				if row.sealed {
					t.Error("4.0 封頂時職業專精仍被鎖定")
				}
			}
		}
		if !jobVisible {
			t.Fatal("4.0 封頂時版本紀元導師沒有顯示職業專精")
		}
		if e.inv == nil {
			t.Fatal("測試角色沒有裝備欄，無法驗證完整人物屬性")
		}

		e.jobSpec, e.jobLoaded = "", true
		base := w.stats(e)

		w.eraJobClick(e, nil, 1) // 透過職業清單的第一列實際選擇白狼勇士。
		if got := w.getJobSpec(e); got != "wolf" {
			t.Fatalf("職業清單選擇後應保存 wolf，得到 %q", got)
		}
		wolf := w.stats(e)
		if want := base.Atk + base.Atk*8/100; wolf.Atk != want || wolf.Critical != base.Critical+5 {
			t.Errorf("白狼勇士應攻擊 +8%%、會心 +5：得到攻=%d 會心=%d，基準=%d/%d", wolf.Atk, wolf.Critical, base.Atk, base.Critical)
		}
		wolfFighter := w.playerFighter(e, 0)
		if wolfFighter.Atk != wolf.Atk || wolfFighter.Critical != wolf.Critical {
			t.Errorf("白狼勇士加成未進入實際戰鬥角色：攻=%d 會心=%d", wolfFighter.Atk, wolfFighter.Critical)
		}
		w.setJobSpec(e, "hunter")
		hunter := w.stats(e)
		if want := base.Quick + base.Quick*8/100; hunter.Quick != want || hunter.Avoid != base.Avoid+5 {
			t.Errorf("追獵者應敏捷 +8%%、回避 +5：得到敏=%d 回避=%d，基準=%d/%d", hunter.Quick, hunter.Avoid, base.Quick, base.Avoid)
		}
		hunterFighter := w.playerFighter(e, 0)
		if hunterFighter.Quick != hunter.Quick || hunterFighter.Avoid != hunter.Avoid {
			t.Errorf("追獵者加成未進入實際戰鬥角色：敏捷=%d 回避=%d", hunterFighter.Quick, hunterFighter.Avoid)
		}
		w.setJobSpec(e, "mage")
		mage := w.stats(e)
		if want := base.MaxHP + base.MaxHP*8/100; mage.MaxHP != want {
			t.Errorf("暗靈法師應血量 +8%%：得到 %d，應為 %d", mage.MaxHP, want)
		}
		if want := base.Def + base.Def*8/100; mage.Def != want {
			t.Errorf("暗靈法師應防禦 +8%%：得到 %d，應為 %d", mage.Def, want)
		}
		if want := min(1000, base.MaxMP+50); mage.MaxMP != want {
			t.Errorf("暗靈法師應氣力 +50：得到 %d，應為 %d", mage.MaxMP, want)
		}
		mageFighter := w.playerFighter(e, 0)
		if mageFighter.MaxHP != mage.MaxHP || mageFighter.Def != mage.Def || mageFighter.MaxMP != mage.MaxMP {
			t.Errorf("暗靈法師加成未進入實際戰鬥角色：HP=%d 防禦=%d MP=%d", mageFighter.MaxHP, mageFighter.Def, mageFighter.MaxMP)
		}
		// 模擬暗靈法師狀態下目前 HP/MP 已達職業上限，再切回白狼時必須同步收斂至新上限。
		e.char.HP, e.char.MP = mage.MaxHP, mage.MaxMP
		w.eraJobClick(e, nil, 1)
		wolfAgain := w.stats(e)
		if e.char.HP > wolfAgain.MaxHP || e.char.MP > wolfAgain.MaxMP {
			t.Errorf("切換職業後目前 HP/MP 不可超過新上限：目前=%d/%d 上限=%d/%d", e.char.HP, e.char.MP, wolfAgain.MaxHP, wolfAgain.MaxMP)
		}
		if wolfAgain.Atk != wolf.Atk || wolfAgain.Critical != wolf.Critical {
			t.Errorf("切回白狼後加成不應累加：首次攻/會心=%d/%d，再次=%d/%d", wolf.Atk, wolf.Critical, wolfAgain.Atk, wolfAgain.Critical)
		}
		if got := w.getJobSpec(e); got != "wolf" {
			t.Errorf("切回白狼後職業應保存為 wolf，得到 %q", got)
		}

		// 模擬重新登入時清掉記憶體快取，確認角色專屬 KV 可還原職業。
		e.jobSpec, e.jobLoaded = "", false
		if got := w.getJobSpec(e); got != "wolf" {
			t.Errorf("重新載入應還原白狼勇士，得到 %q", got)
		}
		// 職業開放不能連帶放寬版本封頂。
		if got := w.getEra(e); got != Era40 {
			t.Errorf("選擇職業不應放寬版本封頂：得到紀元 %d", got)
		}
	})
}

// TestProfessionSpecializationIsolatedPerCharacter verifies that two characters
// keep independent profession keys and can reload them in alternating order.
func TestProfessionSpecializationIsolatedPerCharacter(t *testing.T) {
	w, id, _ := expPotWorld(t, "job-isolation", 50)
	w.PrivateServer = true
	w.Do(func() {
		first := w.players[id]
		if first == nil || first.char == nil {
			t.Fatal("測試角色不存在")
		}

		// Create a second test character with a distinct character ID while
		// reusing the same test world/database.
		second := *first
		secondChar := *first.char
		secondChar.ID = first.char.ID + 1000000
		second.char = &secondChar
		second.jobSpec, second.jobLoaded = "", false

		w.setJobSpec(first, "wolf")
		w.setJobSpec(&second, "mage")

		// Clear both in-memory caches and reload in alternating order.
		first.jobSpec, first.jobLoaded = "", false
		second.jobSpec, second.jobLoaded = "", false
		if got := w.getJobSpec(first); got != "wolf" {
			t.Errorf("第一個角色應還原 wolf，得到 %q", got)
		}
		if got := w.getJobSpec(&second); got != "mage" {
			t.Errorf("第二個角色應還原 mage，得到 %q", got)
		}

		// Reload the first again after reading the second to detect shared-key
		// or shared-cache contamination.
		first.jobSpec, first.jobLoaded = "", false
		if got := w.getJobSpec(first); got != "wolf" {
			t.Errorf("讀取第二個角色後，第一個角色仍應是 wolf，得到 %q", got)
		}
		second.jobSpec, second.jobLoaded = "", false
		if got := w.getJobSpec(&second); got != "mage" {
			t.Errorf("重新讀取後第二個角色仍應是 mage，得到 %q", got)
		}
	})
}
