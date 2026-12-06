#!/usr/bin/env python3
"""Run the SQL constants from internal/store/queries.go against the real schema.

Usage: python3 scripts/check_queries.py   (from api-go/)
Catches syntax errors, wrong column counts and wrong semantics without needing
a Go SQLite driver.
"""
import glob, re, sqlite3, sys

src = open("internal/store/queries.go").read()
consts = {}
for name, expr in re.findall(r"^const (\w+) = (.*?)(?=^\s*(?:const |//)|\Z)", src, re.S | re.M):
    out = []
    for tok in re.findall(r"`[^`]*`|\w+", expr):
        out.append(tok[1:-1] if tok.startswith("`") else consts[tok])
    consts[name] = "".join(out)
Q = lambda n: consts[n]

db = sqlite3.connect(":memory:")
db.execute("pragma foreign_keys=1")
# Apply every migration in version order, as the Go runner does.
for f in sorted(glob.glob("internal/db/migrations/*.sql")):
    db.executescript(open(f).read())

fails = 0
def check(label, cond):
    global fails
    print(("ok   " if cond else "FAIL ") + label)
    fails += (not cond)

# ---- schema ----
draft_cols = {r[1]: r for r in db.execute("pragma table_info(drafts)")}
check("drafts.fallback_reason exists and is nullable",
      "fallback_reason" in draft_cols and draft_cols["fallback_reason"][3] == 0)

# ---- seed ----
for i, (n, sec, city, one) in enumerate([
    ("Alpha", "DevTools", "Bengaluru", "Build tools for 100% teams"),
    ("Beta", "Fintech", "Mumbai", "Payments_rail"),
    ("Gamma", "devtools", "bengaluru", "Observability"),
    ("Delta", "AI", "Delhi", "Agents")], 1):
    db.execute("insert into startups(name,domain,sector,city,one_liner,tech_stack) values(?,?,?,?,?,'[\"go\"]')",
               (n, f"{n.lower()}.com", sec, city, one))
    db.execute("insert into founders(startup_id,name,experience) values(?,?, '[{\"company\":\"X\",\"role\":\"Eng\",\"years\":\"2\"}]')", (i, f"F{i}"))

# ---- startups ----
def startups(after=0, q="", sector="", city="", limit=25):
    return db.execute(Q("qListStartups"), (after, q, sector, city, limit)).fetchall()
check("list startups: column count matches scanStartup (14)", len(startups()[0]) == 14)
check("list all", len(startups()) == 4)
check("paging: limit 2 after 0", [r[0] for r in startups(limit=2)] == [1, 2])
check("paging: after id 2", [r[0] for r in startups(after=2, limit=5)] == [3, 4])
check("sector filter is case-insensitive", sorted(r[1] for r in startups(sector="DEVTOOLS")) == ["Alpha", "Gamma"])
check("city filter is case-insensitive", len(startups(city="BENGALURU")) == 2)
like = lambda s: s.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_")
check("q escapes % (matches only the literal)", [r[1] for r in startups(q=like("100%"))] == ["Alpha"])
db.execute("insert into startups(name,domain,one_liner) values('Eps','eps.com','PaymentsXrail')")
check("q escapes _ (literal match only, not a wildcard)", [r[1] for r in startups(q=like("s_rail"))] == ["Beta"])
db.execute("delete from startups where name='Eps'")
check("q matches one_liner substring", [r[1] for r in startups(q="observ")] == ["Gamma"])
check("get startup", len(db.execute(Q("qGetStartup"), (1,)).fetchall()) == 1 and not db.execute(Q("qGetStartup"), (99,)).fetchall())
fr = db.execute(Q("qStartupFounders"), (1,)).fetchall()
check("founders: column count matches scanFounder (17)", len(fr[0]) == 17)
gf = db.execute(Q("qGetFounder"), (1,)).fetchone()
check("get founder: 17 founder + 14 startup columns", len(gf) == 31)

# ---- stats ----
check("counts", [db.execute(Q(n)).fetchone()[0] for n in ("qCountStartups", "qCountFounders", "qCountSources")] == [4, 4, 0])
check("group by email status", db.execute(Q("qFoundersByEmailStatus")).fetchall() == [("unknown", 4)])
check("group by sector/city run", len(db.execute(Q("qStartupsBySector")).fetchall()) == 4 and len(db.execute(Q("qStartupsByCity")).fetchall()) == 4)

# ---- profiles ----
cur = db.execute(Q("qInsertProfile"), ('{"name":"K","college":"IIIT"}',))
pub = db.execute(Q("qProfilePublicIDByRow"), (cur.lastrowid,)).fetchone()[0]
p = db.execute(Q("qGetProfile"), (pub,)).fetchone()
check("get profile: 5 columns, confirmed_at NULL", len(p) == 5 and p[2] is None)
db.execute(Q("qConfirmProfile"), (pub,))
check("confirm sets confirmed_at", db.execute(Q("qGetProfile"), (pub,)).fetchone()[2] is not None)
n = db.execute(Q("qUpdateProfileFacts"), (pub, '{"name":"K2","college":"IIIT"}')).rowcount
r = db.execute(Q("qGetProfile"), (pub,)).fetchone()
check("update facts clears confirmed_at", n == 1 and r[2] is None and "K2" in r[1])
check("update unknown id affects 0 rows", db.execute(Q("qUpdateProfileFacts"), ("nope", "{}")).rowcount == 0)

# ---- outreach: two profiles, 3 outreach rows for the first ----
pid = db.execute("select id from profiles").fetchone()[0]
db.execute("insert into profiles(facts) values('{}')")
pid2 = db.execute("select max(id) from profiles").fetchone()[0]
pub2 = db.execute("select public_id from profiles where id=?", (pid2,)).fetchone()[0]
def mk(profile, founder, t):
    m = db.execute("insert into matches(profile_id,founder_id,score) values(?,?,1)", (profile, founder)).lastrowid
    d = db.execute("insert into drafts(match_id,subject) values(?,?)", (m, f"subj{m}")).lastrowid
    o = db.execute("insert into outreach(draft_id,updated_at) values(?,?)", (d, t)).lastrowid
    return o
o1 = mk(pid, 1, "2026-12-06T10:00:00Z")
o2 = mk(pid, 2, "2026-12-06T11:00:00Z")
o3 = mk(pid, 3, "2026-12-06T11:00:00Z")   # same timestamp as o2: id breaks the tie
mk(pid2, 4, "2026-12-06T12:00:00Z")
check("drafts.fallback_reason defaults to NULL",
      db.execute("select count(*) from drafts where fallback_reason is not null").fetchone()[0] == 0)
db.execute("update drafts set fallback_reason='llm unavailable' where id=1")
check("drafts.fallback_reason accepts text",
      db.execute("select fallback_reason from drafts where id=1").fetchone()[0] == "llm unavailable")
def lst(profile, status="", ct="", cid=0, limit=10):
    return db.execute(Q("qListOutreach"), (profile, status, ct, cid, limit)).fetchall()
rows = lst(pub)
check("outreach list: 10 columns, scoped to profile (no leak)", len(rows[0]) == 10 and len(rows) == 3)
check("order: updated_at desc then id desc", [r[9] for r in rows] == [o3, o2, o1])
check("status filter", lst(pub, status="closed") == [] and len(lst(pub, status="drafted")) == 3)
page1 = lst(pub, limit=2)
last = page1[-1]
page2 = lst(pub, ct=last[8], cid=last[9], limit=2)
check("keyset paging across a timestamp tie", [r[9] for r in page1] == [o3, o2] and [r[9] for r in page2] == [o1])
check("other profile sees only its own", len(lst(pub2)) == 1)
check("get outreach", db.execute(Q("qGetOutreach"), (rows[0][0],)).fetchone()[9] == o3)

# ---- outreach updates ----
db.execute(Q("qUpdateOutreachNotes"), (o1, "called"))
db.execute(Q("qUpdateOutreachStatus"), (o1, "replied"))
db.execute(Q("qInsertOutreachEvent"), (o1, "replied", "called"))
db.execute(Q("qInsertOutreachEvent"), (o1, "closed", ""))
ev = db.execute(Q("qOutreachEvents"), (o1,)).fetchall()
check("events: 5 columns, ordered", len(ev[0]) == 5 and [e[2] for e in ev] == ["replied", "closed"])
try:
    db.execute(Q("qUpdateOutreachStatus"), (o1, "sent")); check("bad status rejected", False)
except sqlite3.IntegrityError:
    check("bad status rejected by CHECK", True)

# ---- delete cascades ----
db.execute(Q("qDeleteProfile"), (pub,))
left = [db.execute(f"select count(*) from {t}").fetchone()[0] for t in ("matches", "drafts", "outreach", "outreach_events")]
check("delete profile cascades (only other profile's rows remain)", left == [1, 1, 1, 0])
sys.exit(1 if fails else 0)