import sys, os, re
exec(open(os.path.join(os.path.dirname(os.path.abspath(__file__)),'..','a-9355','variants.py'),encoding='utf-8').read().split("\nK=(")[0])
K=('order_line_id','sales.order_line_id','order_line_id'); U=('unit_price','std.money','unit_price'); Q=('quantity','std.decimal','quantity')
def r(n,**kw): base(os.path.join(out,n),**kw)
H='applications/order-entry/patterns/line-update-http.tei'; R='applications/order-entry/patterns/line-update.tei'
def noinput(n):
    f=os.path.join(out,n,H); s=open(f,encoding='utf-8').read()
    s2=re.sub(r'            input .*\n','',s); assert s!=s2; open(f,'w',encoding='utf-8',newline='').write(s2)
def swap(n):
    edit(os.path.join(out,n),R,'input memo sales.order_line.memo','input memo sales.order_line.TMP')
    edit(os.path.join(out,n),R,'input note sales.order_line.note','input note sales.order_line.memo')
    edit(os.path.join(out,n),R,'sales.order_line.TMP','sales.order_line.note')
N=dict(extra=[('memo','memo'),('note','note')], params=[K,U,('memo','std.code','memo'),('note','std.code','note')])
r('N0', **N)
r('R1', **N); swap('R1')
r('R2', **N); swap('R2'); noinput('R2')
r('N1', **N); noinput('N1')
