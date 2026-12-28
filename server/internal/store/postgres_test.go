package store

import (
 "context"
 "os"
 "testing"
)

func TestPGPlaceholders(t *testing.T) {
 got := pgPlaceholders("SELECT * FROM characters WHERE account_id = ? AND id BETWEEN ? AND ?")
 want := "SELECT * FROM characters WHERE account_id = $1 AND id BETWEEN $2 AND $3"
 if got != want { t.Fatalf("pgPlaceholders() = %q, want %q", got, want) }
}

func TestPGPlaceholdersNoArguments(t *testing.T) {
 const query = "SELECT id, name FROM accounts ORDER BY id"
 if got := pgPlaceholders(query); got != query { t.Fatalf("changed query without placeholders: %q", got) }
}

func TestPGPlaceholdersAcrossLines(t *testing.T) {
 got := pgPlaceholders("UPDATE characters SET level = ?\nWHERE id = ?")
 want := "UPDATE characters SET level = $1\nWHERE id = $2"
 if got != want { t.Fatalf("pgPlaceholders() = %q, want %q", got, want) }
}

func TestPGPlaceholdersIgnoreQuotedTextAndComments(t *testing.T) {
 query := "SELECT '?' AS literal, \"?\" AS ident, ? -- ? in comment\n/* ? /* nested ? */ still comment */ WHERE id = ?"
 want := "SELECT '?' AS literal, \"?\" AS ident, $1 -- ? in comment\n/* ? /* nested ? */ still comment */ WHERE id = $2"
 if got := pgPlaceholders(query); got != want { t.Fatalf("pgPlaceholders() = %q, want %q", got, want) }
}

func TestPGPlaceholdersIgnoreDollarQuotedText(t *testing.T) {
 query := "SELECT $$?$$, $body$ ? $body$, ?"
 want := "SELECT $$?$$, $body$ ? $body$, $1"
 if got := pgPlaceholders(query); got != want { t.Fatalf("pgPlaceholders() = %q, want %q", got, want) }
}

func TestPostgresIntegration(t *testing.T) {
 url := os.Getenv("TEST_DATABASE_URL")
 if url == "" { t.Skip("TEST_DATABASE_URL is not set") }
 ctx := context.Background()
 db, err := OpenPostgres(url)
 if err != nil { t.Fatal(err) }
 defer db.Close()

 name := "ci_test_account"
 account, err := db.CreateAccount(ctx, name, "0123456789abcdef0123456789abcdef", "abcdef0123456789abcdef0123456789")
 if err != nil { t.Fatal(err) }
 exists, err := db.AccountExists(ctx, "CI_TEST_ACCOUNT")
 if err != nil || !exists { t.Fatalf("AccountExists() = %v, %v", exists, err) }
 loggedIn, err := db.Authenticate(ctx, "CI_TEST_ACCOUNT", "0123456789abcdef0123456789abcdef")
 if err != nil || loggedIn.ID != account.ID { t.Fatalf("Authenticate() = %+v, %v", loggedIn, err) }
 info, err := db.AccountInfo(ctx, account.ID)
 if err != nil || info.Name != name || !info.HasSecret { t.Fatalf("AccountInfo() = %+v, %v", info, err) }

 character := Character{
  AccountID: account.ID, Name: "CI Test Character", Sprite: 1, Level: 1,
  Hometown: 1, Floor: 1, X: 10, Y: 10, Face: 30000,
  Vital: 10, Str: 10, Tgh: 0, Dex: 0, Earth: 10, Water: 0,
  Fire: 0, Wind: 0, Charm: 60, HP: -1, MP: 100,
 }
 character, err = db.CreateCharacter(ctx, character)
 if err != nil { t.Fatal(err) }
 got, err := db.GetCharacter(ctx, account.ID, character.ID)
 if err != nil { t.Fatal(err) }
 if got.Name != character.Name || got.Level != 1 { t.Fatalf("GetCharacter() = %+v", got) }

 // 驗證角色完整欄位：裝備/背包、寵物、任務、家族、魔法與其他狀態。
 character.Level, character.Exp, character.Gold = 7, 12345, 678
 character.Items = "{\"equipment\":[1,2],\"inventory\":[3,4]}"
 character.Pets = "{\"pets\":[{\"id\":99}]}"
 character.EndEvents, character.NowEvents = "1,2,3", "4,5"
 character.Family, character.Pool = "{\"family\":7}", "[{\"item\":8}]"
 character.Magic, character.AddExp = "{\"fire\":22}", "15,3600"
 character.DP, character.Trans, character.HP, character.MP = 987, 2, 88, 66
 character.Points, character.SavePoints, character.Fame = 9, 123456, 77
 character.Luck, character.LuckTime, character.TransEq = 4, 1700000000, 1234
 if err := db.SaveProgress(ctx, character); err != nil { t.Fatal(err) }
 got, err = db.GetCharacter(ctx, account.ID, character.ID)
 if err != nil { t.Fatal(err) }
 if got.Level != 7 || got.Exp != 12345 || got.Gold != 678 ||
  got.Items != character.Items || got.Pets != character.Pets ||
  got.EndEvents != character.EndEvents || got.NowEvents != character.NowEvents ||
  got.Family != character.Family || got.Pool != character.Pool ||
  got.Magic != character.Magic || got.AddExp != character.AddExp ||
  got.DP != character.DP || got.Trans != character.Trans || got.HP != 88 || got.MP != 66 ||
  got.Points != 9 || got.SavePoints != 123456 || got.Fame != 77 ||
  got.Luck != 4 || got.LuckTime != 1700000000 || got.TransEq != 1234 {
  t.Fatalf("SaveProgress() fields not persisted: %+v", got)
 }

 if err := db.SavePosition(ctx, character.ID, 9, 20, 21, 3); err != nil { t.Fatal(err) }
 if err := db.AddLogin(ctx, character.ID); err != nil { t.Fatal(err) }
 if err := db.SaveExpPets(ctx, character.ID, 23456, "{\"pets\":[{\"id\":100}]}"); err != nil { t.Fatal(err) }
 got, err = db.GetCharacter(ctx, account.ID, character.ID)
 if err != nil { t.Fatal(err) }
 if got.Floor != 9 || got.X != 20 || got.Y != 21 || got.Dir != 3 || got.Logins != 1 || got.Exp != 23456 {
  t.Fatalf("position/login/exp-pet save failed: %+v", got)
 }

 second, err := db.CreateCharacter(ctx, Character{
  AccountID: account.ID, Name: "CI Test Character Two", Sprite: 2, Level: 2,
  Hometown: 1, Floor: 1, X: 1, Y: 1, Face: 30000, Vital: 10, Str: 10,
  Earth: 10, Charm: 60, HP: -1, MP: 100,
 })
 if err != nil { t.Fatal(err) }
 listed, err := db.ListCharacters(ctx, account.ID)
 if err != nil || len(listed) != 2 { t.Fatalf("ListCharacters() = %d, %v", len(listed), err) }
 character.Gold = 700
 second.Gold = 800
 if err := db.SaveMultiProgress(ctx, character, second); err != nil { t.Fatal(err) }
 if err := db.SaveProgressAndKV(ctx, character, map[string]string{"ci_stash": "{\"items\":[1]}"}); err != nil { t.Fatal(err) }
 if err := db.SaveProgressesAndKV(ctx, map[string]string{"ci_world": "ready"}, character, second); err != nil { t.Fatal(err) }
 value, err := db.GetKV(ctx, "ci_stash")
 if err != nil || value != "{\"items\":[1]}" { t.Fatalf("GetKV(stash) = %q, %v", value, err) }
 if err := db.PutKV(ctx, "ci_world", "updated"); err != nil { t.Fatal(err) }
 value, err = db.GetKV(ctx, "ci_world")
 if err != nil || value != "updated" { t.Fatalf("GetKV(world) = %q, %v", value, err) }

 if err := db.SaveFamily(ctx, 42, "{\"name\":\"CI family\"}"); err != nil { t.Fatal(err) }
 families, err := db.LoadFamilies(ctx)
 if err != nil || families[42] != "{\"name\":\"CI family\"}" { t.Fatalf("LoadFamilies() = %#v, %v", families, err) }
 if err := db.SaveFamily(ctx, 42, "{\"name\":\"updated\"}"); err != nil { t.Fatal(err) }
 families, err = db.LoadFamilies(ctx)
 if err != nil || families[42] != "{\"name\":\"updated\"}" { t.Fatalf("SaveFamily upsert failed: %#v, %v", families, err) }
 if err := db.DeleteFamily(ctx, 42); err != nil { t.Fatal(err) }

 id, err := db.AddDengon(ctx, "ci-test-board", "hello from CI")
 if err != nil || id != 1 { t.Fatalf("AddDengon() = %d, %v", id, err) }
 id, err = db.AddDengon(ctx, "ci-test-board", "second post")
 if err != nil || id != 2 { t.Fatalf("AddDengon() second = %d, %v", id, err) }
 posts, err := db.DengonPosts(ctx, "ci-test-board", 1, 2)
 if err != nil || posts[1] != "hello from CI" || posts[2] != "second post" { t.Fatalf("DengonPosts() = %#v, %v", posts, err) }
 maxID, err := db.DengonMaxID(ctx, "ci-test-board")
 if err != nil || maxID != 2 { t.Fatalf("DengonMaxID() = %d, %v", maxID, err) }

 if err := db.SetPassword(ctx, name, "fedcba9876543210fedcba9876543210"); err != nil { t.Fatal(err) }
 if _, err := db.Authenticate(ctx, name, "fedcba9876543210fedcba9876543210"); err != nil { t.Fatal(err) }
 if err := db.ResetPassword(ctx, name, "abcdef0123456789abcdef0123456789", "00112233445566778899aabbccddeeff"); err != nil { t.Fatal(err) }
 if _, err := db.Authenticate(ctx, name, "00112233445566778899aabbccddeeff"); err != nil { t.Fatal(err) }

 ranking, err := db.DuelRanking(ctx, 0, 10)
 if err != nil || len(ranking) != 2 { t.Fatalf("DuelRanking() = %#v, %v", ranking, err) }
 if err := db.DeleteCharacter(ctx, account.ID, second.ID); err != nil { t.Fatal(err) }
 if _, err := db.GetCharacter(ctx, account.ID, second.ID); err != ErrNotFound { t.Fatalf("deleted character lookup error = %v", err) }
}
