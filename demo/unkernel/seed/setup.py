import json, os, random, sys, urllib.request

random.seed(7)
TOK = open(sys.argv[1]).read().strip()
BASE = "http://127.0.0.1:%s/api" % os.environ.get("PORT", "7878")


def call(method, path, body=None):
    req = urllib.request.Request(BASE + path, method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Authorization": "Bearer " + TOK, "Content-Type": "application/json"})
    with urllib.request.urlopen(req) as r:
        t = r.read()
        return json.loads(t) if t.strip() else None


items = []
off = 0
while True:
    page = call("GET", f"/emails?limit=200&offset={off}")
    items += page["items"]
    if len(page["items"]) < 200:
        break
    off += 200

cat_of = {
    "northwind": 1, "lumen": 1, "hanbit.example": 1, "codehub": 1, "planboard": 1,  # work
    "pay.example": 2, "bank.example": 2,  # receipts
    "jisu": 3, "library": 3,  # family / personal
    "air.example": 4,  # travel
    "huaxin.example": 1, "aoba.example": 1, "naniwa.example": 1, "yonghe.example": 1, "harbour.example": 1,
    "cjbank.example": 2, "yhbank.example": 2, "aobabank.example": 2, "midori-shop.example": 2,
    "rail.example": 4, "kamogawa-hotel.example": 4,
}
for e in items:
    frm = e["from"]
    for k, c in cat_of.items():
        if k in frm and random.random() < 0.8:
            call("PUT", f"/emails/{e['sha256']}/category/{c}")
            break
    if random.random() < 0.15 or "Tokyo" in e["subject"] or "Contract" in e["subject"]:
        call("PUT", f"/emails/{e['sha256']}/star")

call("PUT", "/read-tracking", {"enabled": True, "existing": "read"})
recent = sorted(items, key=lambda e: e["sent_at"] or "", reverse=True)
for e in recent[:40]:
    if random.random() < 0.45:
        call("DELETE", f"/emails/{e['sha256']}/read")

# one newsletter marked spam so the health card has something
for e in items:
    if e["subject"].startswith("This weekend"):
        call("PUT", f"/emails/{e['sha256']}/flag", {"flag": "spam"})
        break

lang = sys.argv[2] if len(sys.argv) > 2 else "en"
names = {"en": ["Work", "Receipts", "Personal", "Travel"], "ko": ["업무", "영수증", "개인", "여행"], "ja": ["仕事", "領収書", "個人", "旅行"], "zh": ["工作", "收据", "个人", "旅行"]}[lang]
for i, n in enumerate(names, 1):
    call("PUT", f"/categories/{i}", {"name": n})
print("ok", len(items))
