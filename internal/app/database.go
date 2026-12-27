package app

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/hyperdesign/hyper-stack/internal/envfile"
)

// envDBName is what can be used as it is: the names end up in SQL and in file names.
var envDBName = regexp.MustCompile(`^[a-z0-9_][a-z0-9_-]{0,63}$`)

// readEnv returns the values of the project's own .env, without falling back to
// .env.example: that one says nothing about what this project uses.
func readEnv(root string) map[string]string {
	b, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		return nil
	}
	return envfile.Parse(string(b))
}

// envDatabase is the database on this computer's MySQL that the project's .env
// names, or "". The names a new Laravel comes with do not count.
func (a *App) envDatabase(root string) string {
	env := readEnv(root)
	if c := env["DB_CONNECTION"]; c != "mysql" && c != "mariadb" {
		return ""
	}
	if !slices.Contains([]string{"127.0.0.1", "localhost", "::1"}, env["DB_HOST"]) || env["DB_PORT"] != a.mysqlPort() {
		return ""
	}
	db := strings.ToLower(env["DB_DATABASE"]) // MySQL on Windows and Mac does not tell them apart
	if db == "laravel" || db == "homestead" || !envDBName.MatchString(db) {
		return ""
	}
	return db
}

// envDatabases lists every database the project's .env names, whatever the
// connection: DB_DATABASE, a second one such as DB_DATABASE_GEN, and so on.
func envDatabases(root string) []string {
	var out []string
	for k, v := range readEnv(root) {
		if strings.Contains(k, "DATABASE") && v != "" {
			out = append(out, v)
		}
	}
	return out
}
