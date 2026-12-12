package modules

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestModesPersist(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("CREATE TABLE settings (key TEXT PRIMARY KEY,value TEXT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	r, err := Load(db)
	if err != nil {
		t.Fatal(err)
	}
	if r.Mode(Series) != Builtin || r.Enabled(Comics) || r.Mode("nothing") != Off {
		t.Fatal("wrong defaults")
	}
	if err := r.Set(Comics, Builtin); err == nil {
		t.Fatal("comics has no built-in mode")
	}
	if err := r.Set("nothing", Off); err == nil {
		t.Fatal("set an unknown module")
	}
	if err := r.Set(Comics, Connected); err != nil {
		t.Fatal(err)
	}
	if err := r.Set(Movies, Off); err != nil {
		t.Fatal(err)
	}
	r, err = Load(db)
	if err != nil {
		t.Fatal(err)
	}
	if r.Mode(Comics) != Connected || r.Mode(Movies) != Off || r.Mode(Series) != Builtin {
		t.Fatal("modes not saved")
	}
}
