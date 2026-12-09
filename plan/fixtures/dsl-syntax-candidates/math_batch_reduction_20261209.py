"""Fixed research witness, not a TEI Reader, Provider or production evaluator."""
import itertools
import sqlite3
from fractions import Fraction
import sympy as sp
from sympy.parsing.latex import parse_latex

# Independent hand-written expectation: w=1; residuals 0,2,1,3.
rows = ((1, 1, 1), (2, 2, 0), (3, 3, 2), (4, 4, 1))
expected_ids = frozenset((1, 2, 3, 4))
expected = (Fraction(7, 2), Fraction(19, 2))
w = sp.Symbol('w')
expr = parse_latex(r'\frac{(w-1)^2+(2w)^2+(3w-2)^2+(4w-1)^2}{4}', backend='lark')
assert (expr.subs(w, 1), sp.diff(expr, w).subs(w, 1)) == (sp.Rational(7, 2), sp.Rational(19, 2))

db = sqlite3.connect(':memory:')
db.execute('CREATE TABLE sample(id INTEGER, x INTEGER, y INTEGER)')
db.executemany('INSERT INTO sample VALUES (?,?,?)', rows)

# The batch reduction query is manually authored, not generated from TeX.
def read_batch(ids, param):
    marks = ','.join('?' for _ in ids)
    sql = f'''SELECT id, x, y, (x*?-y)*(x*?-y), 2*x*(x*?-y)
              FROM sample WHERE id IN ({marks}) ORDER BY id'''
    result = db.execute(sql, (param, param, param, *ids)).fetchall()
    assert all(x is not None and y is not None for _, x, y, _, _ in result)
    return (param, tuple(r[0] for r in result), sum(r[3] for r in result), sum(r[4] for r in result))

# Explicit coverage and parameter witness checks are finite-fixture stand-ins.
# They do not prove database snapshot identity or authenticate distributed work.
def merge(parts):
    seen = set()
    for param, ids, _, _ in parts:
        if param != 1 or not ids or len(ids) != len(set(ids)) or seen.intersection(ids):
            raise ValueError('stale parameter or invalid coverage')
        seen.update(ids)
    if seen != expected_ids:
        raise ValueError('wrong sample set')
    return tuple(Fraction(sum(p[i] for p in parts), len(seen)) for i in (2, 3))

# Restricted growth strings enumerate every set partition of the four IDs.
partitions = [labels for labels in itertools.product(range(4), repeat=4)
              if labels[0] == 0 and all(labels[i] <= 1+max(labels[:i]) for i in range(1, 4))]
assert len(partitions) == 15
naive_ok = 0
orders = 0
for labels in partitions:
    groups = [tuple(i+1 for i, g in enumerate(labels) if g == k) for k in range(1+max(labels))]
    parts = [read_batch(group, 1) for group in groups]
    assert merge(parts) == expected
    naive = tuple(sum(Fraction(p[i], len(p[1])) for p in parts)/len(parts) for i in (2, 3))
    naive_ok += naive == expected
    for ordered in itertools.permutations(parts):
        assert merge(ordered) == expected
        orders += 1
    print('partition', labels, 'weighted', merge(parts), 'naive', naive)

bad = {
    'missing': [read_batch((1, 2, 3), 1)],
    'duplicate-and-missing-same-count': [read_batch((1, 2), 1), read_batch((2, 3), 1)],
    'replayed-batch': [read_batch((1, 2), 1), read_batch((3, 4), 1), read_batch((1, 2), 1)],
    'wrong-parameter-complete-coverage': [read_batch((1, 2), 0), read_batch((3, 4), 1)],
    'empty-batch': [read_batch((1, 2, 3, 4), 1), read_batch((), 1)],
    'foreign-sample': [read_batch((1, 2, 3), 1), (1, (9,), 9, 24)],
}
for name, parts in bad.items():
    try:
        merge(parts)
    except ValueError:
        print('refused', name)
    else:
        raise AssertionError(name)
assert naive_ok == 5, naive_ok
assert orders == 75, orders
print('SymPy', sp.__version__, 'SQLite', sqlite3.sqlite_version,
      'partitions', len(partitions), 'ordered_merges', orders,
      'naive_correct', naive_ok, 'negative', len(bad))
