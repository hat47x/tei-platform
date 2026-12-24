import sys
which=sys.argv[1]
def ed(f,o,n):
    b=open(f).read(); assert b.count(o)==1,(f,o); open(f,"w").write(b.replace(o,n))
D="internal/database/migration/"
if which=="1":
    ed(D+"declared_history.go",'''	if _, err := tx.ExecContext(ctx, historyTableAddServerIdentity); err != nil {
		return fmt.Errorf("add the server identity column to the migration history table: %w", err)
	}
''',"")
else:
    ed(D+"locked_apply.go","	history, err := ReadHistoryFromDatabase(ctx, tx, definition.Database)\n",'''	if _, err := tx.ExecContext(ctx, strings.Replace(historyTableAddServerIdentity, "ALTER TABLE", "ALTER TABLE IF EXISTS", 1)); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("add the server identity column to the migration history table: %w", err)
	}
	history, err := ReadHistoryFromDatabase(ctx, tx, definition.Database)
''')
