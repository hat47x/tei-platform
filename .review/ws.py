import sys
r=sys.argv[1]
def ed(p,*rs):
    s=open(r+p,encoding='utf-8').read()
    for a,b in rs: assert s.count(a)==1,(p,a); s=s.replace(a,b)
    open(r+p,'w',encoding='utf-8').write(s)
ed('/semantic/school/student.tei',("    attribute status type std.code\n","    attribute status type std.code\n    attribute heldOn type std.date\n    attribute seenAt type std.datetime\n    attribute active type std.boolean\n    attribute weight type std.decimal\n    attribute ratio type std.decimal\n    attribute clock type std.time\n    attribute memo type std.text max-length 3\n    attribute note type std.text max-length 3\n"))
c="    column school.student."
ed('/databases/school-core/persistence/student.tei',("class_id -> class_id storage int64 required","class_id -> class_id storage int64 optional"),("full_name -> full_name storage varchar required","full_name -> full_name storage varchar(5) required"),("score -> score storage decimal required","score -> score storage decimal optional"),("status -> status storage varchar required\n","status -> status storage varchar optional\n"+c+"held_on -> held_on storage date optional\n"+c+"seen_at -> seen_at storage datetime-tz optional\n"+c+"active -> active storage boolean optional\n"+c+"weight -> weight storage decimal(12,3) optional\n"+c+"ratio -> ratio storage decimal optional\n"+c+"clock -> clock storage varchar optional\n"+c+"memo -> memo storage varchar optional\n"+c+"note -> note storage text optional\n"))
