package main

// Register the built-in drivers for the CLI's database/sql entry points.
import (
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)
