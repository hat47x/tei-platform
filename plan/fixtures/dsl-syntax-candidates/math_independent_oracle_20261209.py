"""Research fixture: fixed, trusted TeX only; no production evaluation or authority."""
from fractions import Fraction
from itertools import product
import sympy as sp
from sympy.parsing.latex import parse_latex

x, y, w = sp.symbols('x y w')
source = r'(xw-y)^2'


def compile_fixed(tex):
    expr = parse_latex(tex, backend='lark')
    assert expr.free_symbols == {x, y, w}
    derivative = sp.diff(expr, w)
    return expr, derivative, sp.lambdify((x, y, w), (expr, derivative), 'math')


def oracle(a, b, p):
    # Separately authored residual specification, not derived from TeX/AD.
    r = a*p-b
    return r*r, 2*a*r


expr, derivative, compute = compile_fixed(source)
points = list(product(range(-2, 3), repeat=3))
assert len(points) == 125
assert all(compute(*point) == oracle(*point) for point in points)
mutants = {
    'plus-residual': r'(xw+y)^2',
    'missing-square': r'xw-y',
    'wrong-feature': r'(yw-x)^2',
}
for name, tex in mutants.items():
    e, d, f = compile_fixed(tex)
    shared = sum(f(*p) == tuple(int(t.subs(dict(zip((x, y, w), p)))) for t in (e,d))
                 for p in points)
    independent = sum(f(*p) == oracle(*p) for p in points)
    assert shared == len(points) and independent < shared
    print(name, 'shared-oracle', shared, 'independent-oracle', independent)
# A forward-value witness alone cannot detect an incorrect derivative.
wrong_grad = [(compute(*p)[0], -compute(*p)[1]) for p in points]
assert all(v[0] == oracle(*p)[0] for p, v in zip(points, wrong_grad))
print('gradient-sign', 'forward-only', len(points), 'independent',
      sum(v == oracle(*p) for p, v in zip(points, wrong_grad)))

# An incremental cache may reuse only the unchanged mathematical inputs.
# id, x, y, label; label is irrelevant in this deliberately closed model.
base = ((1,1,1,'a'), (2,2,0,'b'), (3,3,2,'c'), (4,4,1,'d'))

def aggregate(parts):
    return tuple(Fraction(sum(v[i] for v in parts), len(parts)) for i in (0,1))


def key(row, p):
    return row[:3] + (p, source)


cache = {key(row, 1): compute(row[1], row[2], 1) for row in base}
assert aggregate(list(cache.values())) == (Fraction(7,2), Fraction(19,2))
variants = [
    ('label', ((1,1,1,'new'),)+base[1:], 1, 4),
    ('x', ((1,2,1,'a'),)+base[1:], 1, 3),
    ('y', ((1,1,2,'a'),)+base[1:], 1, 3),
    ('insert', base+((5,5,2,'e'),), 1, 4),
    ('delete', base[:-1], 1, 3),
    ('reorder', base[::-1], 1, 4),
    ('parameter', base, 2, 0),
]
for name, rows, p, expected_hits in variants:
    hits = 0
    parts = []
    for row in rows:
        k = key(row,p)
        if k in cache:
            hits += 1
            parts.append(cache[k])
        else:
            parts.append(compute(row[1], row[2], p))
    expected = aggregate([oracle(row[1],row[2],p) for row in rows])
    assert aggregate(parts) == expected and hits == expected_hits
    # Negative control: blindly reuse the old aggregate for every change.
    print(name, 'hits', hits, 'expected', expected,
          'old-aggregate-correct', aggregate(list(cache.values())) == expected)
# Missing the target dependency would reuse a stale result for a changed y.
old = base[0]
changed = variants[2][1][0]
assert old[:2] == changed[:2]
assert compute(old[1],old[2],1) != oracle(changed[1],changed[2],1)
print('SymPy', sp.__version__, 'points', len(points), 'incremental-variants', len(variants))
