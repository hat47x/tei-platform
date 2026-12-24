import sys, os, re
exec(open(os.path.join(os.path.dirname(os.path.abspath(__file__)),'..','a-9355','variants.py'),encoding='utf-8').read().split("\nK=(")[0])
K=('order_line_id','sales.order_line_id','order_line_id'); U=('unit_price','std.money','unit_price'); Q=('quantity','std.decimal','quantity')
def r(n,**kw): base(os.path.join(out,n),**kw)
H='applications/order-entry/patterns/line-update-http.tei'; R='applications/order-entry/patterns/line-update.tei'
def noinput(n):
    f=os.path.join(out,n,H); s=open(f,encoding='utf-8').read()
    s2=re.sub(r'            input .*\n','',s); assert s!=s2; open(f,'w',encoding='utf-8',newline='').write(s2)
def swap(n):
    edit(os.path.join(out,n),R,'input unit_price sales.order_line.unit_price','input unit_price sales.order_line.TMP')
    edit(os.path.join(out,n),R,'input quantity sales.order_line.quantity','input quantity sales.order_line.unit_price')
    edit(os.path.join(out,n),R,'sales.order_line.TMP','sales.order_line.quantity')
r('P0')
r('Mcap', extra=[('memo','memo')], params=[K,U,('memo','std.code','memo')])
r('V2s', params=[K,('quantity','std.money','unit_price')], write_extra=['quantity'])
r('V2c', params=[K,('new_price','std.money','unit_price'),Q])
r('M', extra=[('memo','memo')], params=[K,U], write_extra=['memo'])
r('Q0', params=[K,U,Q])
r('R1', params=[K,U,Q]); swap('R1')
r('R2', params=[K,U,Q]); swap('R2'); noinput('R2')
r('R3', extra=[('memo','memo')], params=[K,U], write_extra=['memo']); noinput('R3')
