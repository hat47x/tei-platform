package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// 使い捨てデータベースに DDL と Seed を適用する小さなランナ。
// cmd/tei の実PostgreSQL試験と同じ手順（drop → DDL → Seed）である。
func main() {
	dsn, ddlPath, seed1, seed2 := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		fmt.Println("open:", err)
		os.Exit(1)
	}
	defer db.Close()
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			fmt.Println("drop:", err)
			os.Exit(1)
		}
	}
	ddl, err := os.ReadFile(ddlPath)
	if err != nil {
		fmt.Println("read ddl:", err)
		os.Exit(1)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		fmt.Println("ddl:", err)
		os.Exit(1)
	}
	for _, seed := range []string{seed1, seed2} {
		content, err := os.ReadFile(seed)
		if err != nil {
			fmt.Println("read seed:", err)
			os.Exit(1)
		}
		if _, err := db.Exec(string(content)); err != nil {
			fmt.Println("seed:", err)
			os.Exit(1)
		}
	}
	fmt.Println("applied DDL and seeds")
}
