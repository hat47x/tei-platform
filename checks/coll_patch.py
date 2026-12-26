p="internal/database/migration/plan.go"; b=open(p).read()
o="\t\tif change.Kind == schemadiff.AddUniqueConstraint || change.Kind == schemadiff.AddIndex {\n\t\t\tadded["
assert b.count(o)==1
n="""\t\t// A foreign key needs a key with its column's own collation, which is not
\t\t// observed: an index that states one is not taken for a replacement.
\t\tif change.Index != nil && slices.ContainsFunc(change.Index.Keys, func(key physical.IndexKey) bool { return key.Collation != "" }) {
\t\t\tcontinue
\t\t}
"""
open(p,"w").write(b.replace(o,n+o))
