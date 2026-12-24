import sys, os, shutil, json, re
repo, out = sys.argv[1], sys.argv[2]
def edit(root, path, old, new):
    f = os.path.join(root, path); s = open(f, encoding='utf-8').read()
    assert s.count(old) == 1, (path, old, s.count(old))
    open(f, 'w', encoding='utf-8', newline='').write(s.replace(old, new, 1))
def put(root, path, content):
    f = os.path.join(root, path); os.makedirs(os.path.dirname(f), exist_ok=True)
    open(f, 'w', encoding='utf-8', newline='').write(content)
SEM='semantic/sales/order.tei'; LINE='databases/sales-core/persistence/order-line.tei'
CON='databases/sales-core/contracts/order-line.tei'
def base(root, ver='version', params=None, extra=(), immutable=False, write_extra=()):
    shutil.copytree(os.path.join(repo,'reference/workspace'), root)
    params = params or [('order_line_id','sales.order_line_id','order_line_id'),('unit_price','std.money','unit_price')]
    edit(root, SEM, '    attribute shippedOn type std.date\n}', '    attribute shippedOn type std.date\n    attribute %s type std.integer\n%s}' % (ver, ''.join('    attribute %s type std.code\n'%n for n,_ in extra)))
    if immutable:
        edit(root, SEM, 'attribute unitPrice type std.money', 'attribute unitPrice type std.money immutable')
    edit(root, SEM, '    attribute orderedOn type std.date\n    relation customer', '    attribute orderedOn type std.date\n    attribute version type std.integer\n    relation customer')
    vid = re.sub('([A-Z])', lambda m:'_'+m.group(1).lower(), ver)
    cols = '    column sales.order_line.%s -> row_version storage int64 required\n' % vid
    cols += ''.join('    column sales.order_line.%s -> %s storage varchar optional\n'%(c,c) for _,c in extra)
    edit(root, LINE, '    column sales.order_line.shipped_on -> shipped_on storage date optional\n', '    column sales.order_line.shipped_on -> shipped_on storage date optional\n'+cols)
    edit(root, LINE, '    primary-key sales.order_line.order_line_id\n', '    primary-key sales.order_line.order_line_id\n    version sales.order_line.%s\n' % vid)
    ORD='databases/sales-core/persistence/order.tei'
    edit(root, ORD, '    column sales.order.ordered_on -> ordered_on storage date optional\n', '    column sales.order.ordered_on -> ordered_on storage date optional\n    column sales.order.version -> row_version storage int64 required\n')
    edit(root, ORD, '    primary-key sales.order.order_id\n', '    primary-key sales.order.order_id\n    version sales.order.version\n')
    qr='databases/sales-core/query-realizations/'
    edit(root, qr+'order-line-find-by-order.tei', '        column shipped_on -> sales.order_line.shipped_on\n', '        column shipped_on -> sales.order_line.shipped_on\n        column row_version -> sales.order_line.%s\n' % vid)
    edit(root, qr+'order-line-find-by-order.sql', '    shipped_on\nFROM', '    shipped_on,\n    row_version\nFROM')
    writes = ''.join('    write sales.order_line.%s\n'%a for _,_,a in params if a!='order_line_id') + ''.join('    write sales.order_line.%s\n'%a for a in write_extra)
    edit(root, CON, '    read sales.order_line\n', '    read sales.order_line\n'+writes)
    put(root,'semantic/sales/line-actions.tei', 'namespace sales\n\ncapability update_line {\n%s    output sales.order_line\n    effect update sales.order_line\n}\n' % ''.join('    input %s %s\n'%(p,t) for p,t,_ in params))
    b = ''.join('            input %s sales.order_line.%s\n'%(p,a) for p,_,a in params)
    items = ''.join('        item sales.order_line.%s\n'%a for _,_,a in params)
    put(root,'applications/order-entry/patterns/line-update.tei', 'pattern order_entry.line_update record {\n    data sales.order_line\n    interaction {\n%s        command sales.update_line {\n%s        }\n    }\n}\n' % (items,b))
    put(root,'applications/order-entry/patterns/line-update-http.tei', 'pattern order_entry.line_update_http command {\n    capability sales.update_line\n    interaction {\n        command sales.update_line {\n%s            bind http-api {\n                route "/order-lines/unit-price"\n                method post\n                body json\n            }\n        }\n    }\n}\n' % b)
    put(root,'applications/order-entry/realizations/update-line.tei','realize sales.update_line with custom go\n')
K=('order_line_id','sales.order_line_id','order_line_id'); U=('unit_price','std.money','unit_price'); Q=('quantity','std.decimal','quantity')
def r(n,**kw): base(os.path.join(out,n),**kw)
def extra(name, col, cap=True):
    return dict(extra=[(name,col)], params=[K,U]+([(col,'std.code',col)] if cap else []), write_extra=([] if cap else [col]))
r('V0')
r('V1', immutable=True)
r('V2', immutable=True, params=[K,('new_price','std.money','unit_price'),Q])
r('V2c', params=[K,('new_price','std.money','unit_price'),Q])
r('V3', ver='version')
r('V3r', ver='lockNo')
r('V3u', write_extra=['version'])
r('V4a', **extra('expected','expected'))
r('V4b', **extra('expectedVersion','expected_version'))
r('V4b2', **extra('expectedVersion','expected_version', cap=False))
r('V4c', **extra('workspaceRevision','workspace_revision'))
r('V5', extra=[('expected','expected')])
