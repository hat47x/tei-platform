# Notebook example

`orders.md` is a Markdown notebook with one `tei` cell. It reads `orders.csv`
(relative to the notebook), filters it, aggregates by region, verifies the
aggregate against the total, and draws one bar figure.

```bash
# from the repository root
go run ./cmd/tei notebook -file examples/notebook/orders.md

# the promoted form: report.html, notebook.md, data.xlsx, manifest.json
go run ./cmd/tei notebook -file examples/notebook/orders.md -promote .scratch/orders-promoted
```

The trial is read-only: it does not change a Workspace, and `-promote` refuses a
non-empty directory. To read a database, pass a SQLite file or a PostgreSQL DSN
and call `sql()`:

```bash
tei notebook -db sales.db -eval 'rows = sql("SELECT region, amount FROM sales"); rows'
```

`CREATE TABLE` and `DELETE` are refused; see [docs/notebook.md](../../docs/notebook.md).
