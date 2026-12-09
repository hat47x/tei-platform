import sqlite3
from fractions import Fraction
import sympy as s
from sympy.parsing.latex import parse_latex

# A trusted fixed expression, not an input-language implementation.
a, b = s.symbols('a b')
expr = parse_latex(r'\frac{a}{b}', backend='lark')
assert expr == a / b and expr.free_symbols == {a,b}
# (name, state a, a, state b, b, independent expected status, exact value)
cases = [
    ('half','value',1,'value',2,'value',Fraction(1,2)),
    ('negative','value',-3,'value',2,'value',Fraction(-3,2)),
    ('third','value',1,'value',3,'value',Fraction(1,3)),
    ('large','value',9007199254740993,'value',1,'value',Fraction(9007199254740993)),
    ('zero','value',0,'value',2,'value',Fraction(0)),
    ('zero-denominator','value',1,'value',0,'undefined',None),
    ('zero-over-zero','value',0,'value',0,'undefined',None),
    ('absent-a','absent',None,'value',2,'absent',None),
    ('null-b','value',1,'null',None,'null',None),
    ('unread-b','value',1,'not_fetched',None,'not_fetched',None),
    ('unread-a','not_fetched',None,'value',2,'not_fetched',None),
]
db = sqlite3.connect(':memory:')
# Fixed manually authored target candidate; no automatic general lowering.
query = '''WITH input(sa,a,sb,b) AS (VALUES (?,?,?,?)),
checked AS (SELECT *, CASE
 WHEN sa='not_fetched' OR sb='not_fetched' THEN 'not_fetched'
 WHEN sa='absent' OR sb='absent' THEN 'absent'
 WHEN sa='null' OR sb='null' THEN 'null'
 WHEN b=0 THEN 'undefined' ELSE 'value' END AS status FROM input)
SELECT status, CASE WHEN status='value' THEN CAST(a AS REAL)/b END,
       a/b FROM checked'''
counts = dict(status=0, exact_sympy=0, exact_sql_real=0, exact_sql_native=0, values=0)
for name,sa,x,sb,y,expected,oracle in cases:
    status,real,native = db.execute(query,(sa,x,sb,y)).fetchone()
    assert status == expected
    counts['status'] += 1
    if expected == 'value':
        counts['values'] += 1
        actual = expr.subs({a:s.Integer(x),b:s.Integer(y)})
        assert Fraction(int(actual.p),int(actual.q)) == oracle
        counts['exact_sympy'] += 1
        counts['exact_sql_real'] += Fraction(real) == oracle
        counts['exact_sql_native'] += Fraction(native) == oracle
    else:
        assert real is None and native is None
    print(name, status, real, native, oracle)
assert counts == dict(status=11,exact_sympy=5,exact_sql_real=3,exact_sql_native=2,values=5), counts
print('SymPy',s.__version__,'SQLite',sqlite3.sqlite_version,counts)
