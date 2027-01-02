# Review only: applies the checks under discussion to a copy of the product.
import sys
d = "tools/reference-first-web-target/"
def sub(name, a, b):
    s = open(d + name, encoding="utf-8", newline="").read()
    assert s.count(a) == 1, (name, s.count(a))
    open(d + name, "w", encoding="utf-8", newline="").write(s.replace(a, b))
late = "\t\t\t// Another request can retire this session while UserInfo runs.\n"
sub("oidc_browser.go", late, "\t\t\tif admitted != proof { // as the callback does\n\t\t\t\tmu.Unlock()\n\t\t\t\treject(http.StatusServiceUnavailable)\n\t\t\t\treturn\n\t\t\t}\n" + late)
if sys.argv[1] == "both":
    old = "\tif after != proof {\n\t\treturn http.StatusUnauthorized\n"
    sub("oidc_browser.go", old, old.replace("Unauthorized", "ServiceUnavailable"))
    sub("declared_update_normal_start_test.go", 'stage == "during" && got != 401', 'stage == "during" && got != 503')
