import sys
p=sys.argv[1]; s=open(p,encoding='utf-8',newline='').read()
a="\t\t\tmu.Lock()\n\t\t\t// Another request can retire this session while UserInfo runs.\n"
assert s.count(a)==1
s=s.replace(a,"\t\t\tmu.Lock()\n\t\t\tif admitted != proof { // as the callback does: a retired generation adds nothing\n\t\t\t\tmu.Unlock()\n\t\t\t\treject(http.StatusServiceUnavailable)\n\t\t\t\treturn\n\t\t\t}\n\t\t\t// Another request can retire this session while UserInfo runs.\n")
open(p,'w',encoding='utf-8',newline='').write(s)
