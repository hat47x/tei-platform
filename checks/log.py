import sys
p = "tools/reference-first-web-target/declared_update_target_authz_test.go"
s = open(p, encoding="utf-8", newline="").read()
m = '\thook = func() error { return errors.New("directory offline") }\n'
assert s.count(m) == 1, s.count(m)
s = s.replace(m, "\treview03vSend(t, &hook, send)\n\tseen = seen[:1]\n" + m)
open(p, "w", encoding="utf-8", newline="").write(s)
