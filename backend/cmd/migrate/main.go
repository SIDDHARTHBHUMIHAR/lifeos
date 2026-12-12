// Command migrate applies SQL migrations from the embedded migrations directory.
//
// Usage: migrate [up|down|status|redo|version|create NAME]
package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/siddharth/lifeos/backend/migrations"
)

func main() {
	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	if cmd == "create" {
		if len(os.Args) < 3 {
			log.Fatal("usage: migrate create NAME")
		}
		// Creating files writes to the source tree, not the embedded FS.
		if err := goose.Create(nil, "migrations", os.Args[2], "sql"); err != nil {
			log.Fatal(err)
		}
		return
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatal(err)
	}
	if err := goose.Run(cmd, db, "."); err != nil {
		log.Fatal(fmt.Errorf("migrate %s: %w", cmd, err))
	}
}
