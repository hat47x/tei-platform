"""Fixed affine-unit research witness; not a product parser or conversion registry."""
from fractions import Fraction as Q
from itertools import product
import sympy as sp
from sympy.parsing.latex import parse_latex

# Explicit, independently specified Fahrenheit/Celsius anchors.
anchors = {32: 0, 50: 10, 68: 20, 86: 30, 104: 40}
f = sp.Symbol('f')
tex = r'\frac{5(f-32)}{9}'
expr = parse_latex(tex, backend='lark')
assert expr.free_symbols == {f}

def convert(value):
    result = expr.subs(f, sp.Rational(value.numerator, value.denominator))
    return Q(int(result.p), int(result.q))

assert all(convert(Q(k)) == v for k, v in anchors.items())
assert sp.diff(expr, f) == sp.Rational(5, 9)
weights = (Q(-1), Q(0), Q(1, 2), Q(1), Q(2))
counts = {'normalized': 0, 'unnormalized': 0, 'bad_unnormalized': 0}
for a, b, u, v in product(anchors, anchors, weights, weights):
    expected = u*anchors[a] + v*anchors[b]
    actual = convert(u*a + v*b)
    if u+v == 1:
        assert actual == expected
        counts['normalized'] += 1
    else:
        assert actual != expected
        counts['unnormalized'] += 1
        counts['bad_unnormalized'] += actual != expected
    # Algebraic offset correction for linear combinations of coordinates.
    assert actual - Q(160, 9)*(u+v-1) == expected

# Differences are quantities with no affine offset; never convert as a point.
point_as_delta_ok = 0
for a,b in product(anchors, repeat=2):
    delta = Q(a-b)*Q(5,9)
    assert delta == anchors[a]-anchors[b]
    point_as_delta_ok += convert(Q(a-b)) == delta
assert point_as_delta_ok == 0

# A squared residual and its gradient change scale differently depending on
# the variable with respect to which differentiation is performed.
p, t = sp.symbols('p t')
loss_f = (p-t)**2
loss_c = (expr.subs(f,p)-expr.subs(f,t))**2
assert sp.expand(loss_c-Q(25,81)*loss_f) == 0
assert sp.expand(sp.diff(loss_c,p)-Q(25,81)*sp.diff(loss_f,p)) == 0
for a,b in product(anchors, repeat=2):
    expected = (anchors[a]-anchors[b])**2
    grad_c = 2*(anchors[a]-anchors[b])
    assert loss_c.subs({p:a,t:b}) == expected
    assert sp.diff(loss_c,p).subs({p:a,t:b}) == Q(5,9)*grad_c
    assert Q(5,9)*2*(a-b) == grad_c

assert counts == {'normalized': 125, 'unnormalized': 500, 'bad_unnormalized': 500}, counts
print('SymPy',sp.__version__, 'anchor points',len(anchors), counts)
print('difference pairs',25,'point-as-delta correct',point_as_delta_ok)
print('loss and gradient pairs',25)
