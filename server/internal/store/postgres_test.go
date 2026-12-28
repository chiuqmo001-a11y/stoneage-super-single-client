package store

import ("testing"; "context"; "os")

func TestPGPlaceholders(t *testing.T) {
 got := pgPlaceholders("SELECT * FROM characters WHERE account_id = ? AND id BETWEEN ? AND ?")
 want := "SELECT * FROM characters WHERE account_id = $1 AND id BETWEEN $2 AND $3"
 if got != want {
  t.Fatalf("pgPlaceholders() = %q, want %q", got, want)
 }
}

func TestPGPlaceholdersNoArguments(t *testing.T) {
 const query = "SELECT id, name FROM accounts ORDER BY id"
 if got := pgPlaceholders(query); got != query {
  t.Fatalf("pgPlaceholders() changed a query without placeholders: %q", got)
 }
}

func TestPGPlaceholdersAcrossLines(t *testing.T) {
 got := pgPlaceholders("UPDATE characters SET level = ?\nWHERE id = ?")
 want := "UPDATE characters SET level = $1\nWHERE id = $2"
 if got != want {
  t.Fatalf("pgPlaceholders() = %q, want %q", got, want)
 }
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
 loggedIn, err := db.Authenticate(ctx, name, "0123456789abcdef0123456789abcdef")
 if err != nil || loggedIn.ID != account.ID { t.Fatalf("Authenticate() = %+v, %v", loggedIn, err) }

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

 character.Level = 7
 character.Exp = 12345
 character.Gold = 678
 if err := db.SaveProgress(ctx, character); err != nil { t.Fatal(err) }
 got, err = db.GetCharacter(ctx, account.ID, character.ID)
 if err != nil { t.Fatal(err) }
 if got.Level != 7 || got.Exp != 12345 || got.Gold != 678 { t.Fatalf("SaveProgress() not persisted: %+v", got) }

 id, err := db.AddDengon(ctx, "ci-test-board", "hello from CI")
 if err != nil || id != 1 { t.Fatalf("AddDengon() = %d, %v", id, err) }
}
