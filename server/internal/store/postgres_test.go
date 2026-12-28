package store

import "testing"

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
