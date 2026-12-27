package cli

import "testing"

// The driver uses port 3306 and this machine when the DSN names none. Doctor
// said that such a database does not answer.
func TestDatabaseHostDefaults(t *testing.T) {
	for _, c := range []struct{ db, dsn, want string }{
		{"mysql", "app:app@tcp(localhost:3307)/app", "localhost:3307"},
		{"mysql", "app:app@tcp(db.local)/app", "db.local:3306"},
		{"mysql", "app:app@tcp([::1])/app", "[::1]:3306"},
		{"mysql", "app:app@tcp([::1]:3307)/app", "[::1]:3307"},
		{"mysql", "app:app@/app", "127.0.0.1:3306"},
		{"mysql", "app:p@ss/w@tcp(db)/app", "db:3306"},
		{"mysql", "app:app@unix(/tmp/mysql.sock)/app", ""},
		{"postgres", "postgres://app:app@db.local/app", "db.local:5432"},
		{"postgres", "postgres://app:app@[::1]/app", "[::1]:5432"},
		{"postgres", "host=db.local user=app", ""},
	} {
		if got := databaseHost(c.db, c.dsn); got != c.want {
			t.Errorf("databaseHost(%s, %q) = %q, want %q", c.db, c.dsn, got, c.want)
		}
	}
}
