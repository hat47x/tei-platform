p="internal/database/migration/plan.go"; b=open(p).read()
def r(o,n):
    global b; assert b.count(o)==1,o; b=b.replace(o,n)
r("\tadded := map[string]bool{}\n","""\t// SQLite accepts only a key with its column's own collation. That collation is
\t// not observed, so a replacement states none, which inherits it, or the same
\t// one as the key it replaces.
\tcollatedKey := func(change schemadiff.Change) string {
\t\tcolumns := slices.Clone(uniqueColumns(change))
\t\tfor i := range columns {
\t\t\tif change.Index != nil && change.Index.Keys[i].Collation != "" {
\t\t\t\tcolumns[i] += "\\x1e" + change.Index.Keys[i].Collation
\t\t\t}
\t\t}
\t\treturn uniqueKey(change.Table, columns)
\t}
\tadded := map[string]bool{}
""")
r("added[uniqueKey(change.Table, uniqueColumns(change))] = true","added[collatedKey(change)] = true")
r("referencedByKept[referenced] && !added[referenced] {","referencedByKept[referenced] && !added[referenced] && !added[collatedKey(change)] {")
open(p,"w").write(b)
