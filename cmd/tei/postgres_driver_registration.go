package main

// Register pgx for the CLI's database/sql entry points at composition time.
import _ "github.com/jackc/pgx/v5/stdlib"
