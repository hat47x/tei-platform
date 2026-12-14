# Notebook example

`orders.md` is a Markdown notebook with one `tei` cell. `orders.ipynb` is the same
trial as nbformat 4.5. Both read `orders.csv` (relative to the notebook), filter
it, aggregate by region, verify the aggregate against the total, and draw one bar
figure.

```bash
# from the repository root
go run ./cmd/tei notebook -file examples/notebook/orders.md
go run ./cmd/tei notebook -file examples/notebook/orders.ipynb

# the promoted form: report.html, notebook.md, notebook.ipynb, app.html,
# data.xlsx, orders.csv and manifest.json
go run ./cmd/tei notebook -file examples/notebook/orders.md -promote .scratch/orders-promoted

# a standalone read-only analysis app for a colleague
go run ./cmd/tei notebook -file examples/notebook/orders.md -app .scratch/orders-app.html

# an interactive session (a blank line ends a cell; :quit exits)
go run ./cmd/tei notebook -repl
```

The trial is read-only: it does not change a Workspace, and `-promote` refuses a
non-empty directory. To read a database, pass a SQLite file or a PostgreSQL DSN
and call `sql()`:

```bash
tei notebook -db sales.db -eval 'rows = sql("SELECT region, amount FROM sales"); rows'
```

`CREATE TABLE` and `DELETE` are refused; see [docs/notebook.md](../../docs/notebook.md).
