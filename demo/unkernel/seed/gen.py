"""Generate a fictional, privacy-safe sample mailbox for local-eml screenshots.

Every person, company and address here is made up; domains are under
example.com / example.org / example.net.
"""
import io, os, random, sys, zipfile, datetime as dt
from email.message import EmailMessage
from email.utils import format_datetime, make_msgid
from PIL import Image, ImageDraw, ImageFilter

random.seed(42)
OUT = sys.argv[1]
os.makedirs(OUT, exist_ok=True)
KST = dt.timezone(dt.timedelta(hours=9))

ME = ("Jamie Park", "jamie@example.com")
people = {
    "hannah": ("Hannah Berg", "hannah.berg@northwind.example.com"),
    "tomas": ("Tomás Ferreira", "tomas@lumen.example.org"),
    "priya": ("Priya Natarajan", "priya.n@lumen.example.org"),
    "alex": ("Alex Rivera", "alex.rivera@northwind.example.com"),
    "seojun": ("박서준", "seojun.park@hanbit.example.net"),
    "haeun": ("이하은", "haeun.lee@hanbit.example.net"),
    "jisu": ("김지수", "jisu.kim@example.org"),
    "daeun": ("정다은", "daeun.jung@hanbit.example.net"),
    "library": ("서울시립도서관", "noreply@library.example.org"),
    "pay": ("페이북 결제", "receipt@pay.example.net"),
    "air": ("Skyline Air", "itinerary@air.example.com"),
    "git": ("CodeHub", "notifications@codehub.example.com"),
    "tracker": ("Planboard", "digest@planboard.example.com"),
    "bank": ("한빛은행", "alert@bank.example.net"),
    "news": ("Weekend Reads", "hello@weekend.example.org"),
}


def png(w, h, seed, label=None):
    r = random.Random(seed)
    img = Image.new("RGB", (w, h))
    d = ImageDraw.Draw(img)
    c1 = [r.randint(40, 200) for _ in range(3)]
    c2 = [r.randint(80, 255) for _ in range(3)]
    for y in range(h):
        t = y / h
        d.line([(0, y), (w, y)], fill=tuple(int(c1[i] * (1 - t) + c2[i] * t) for i in range(3)))
    for _ in range(18):
        x, y, s = r.randint(0, w), r.randint(0, h), r.randint(w // 20, w // 5)
        col = tuple(r.randint(100, 255) for _ in range(3))
        d.ellipse([x - s, y - s, x + s, y + s], fill=col)
    img = img.filter(ImageFilter.GaussianBlur(r.randint(6, 18)))
    # noise so JPEGs have realistic sizes
    buf = io.BytesIO()
    img.save(buf, "JPEG", quality=92)
    return buf.getvalue()


def pdf(title, pages=1, pad=0):
    objs = []
    content = f"BT /F1 24 Tf 72 720 Td ({title}) Tj ET".encode()
    objs.append(b"<< /Type /Catalog /Pages 2 0 R >>")
    kids = " ".join(f"{3 + i} 0 R" for i in range(pages))
    objs.append(f"<< /Type /Pages /Kids [{kids}] /Count {pages} >>".encode())
    font_id = 3 + pages
    content_id = font_id + 1
    for _ in range(pages):
        objs.append(f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 {font_id} 0 R >> >> /Contents {content_id} 0 R >>".encode())
    objs.append(b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
    objs.append(b"<< /Length %d >>\nstream\n" % len(content) + content + b"\nendstream")
    out = io.BytesIO()
    out.write(b"%PDF-1.4\n")
    offs = []
    for i, o in enumerate(objs, 1):
        offs.append(out.tell())
        out.write(f"{i} 0 obj\n".encode() + o + b"\nendobj\n")
    if pad:
        out.write(b"%" + os.urandom(pad).hex().encode()[:pad] + b"\n")
    x = out.tell()
    out.write(f"xref\n0 {len(objs)+1}\n0000000000 65535 f \n".encode())
    for o in offs:
        out.write(f"{o:010d} 00000 n \n".encode())
    out.write(f"trailer << /Size {len(objs)+1} /Root 1 0 R >>\nstartxref\n{x}\n%%EOF\n".encode())
    return out.getvalue()


def blob(n):
    return os.urandom(n)


def zipped(files):
    b = io.BytesIO()
    with zipfile.ZipFile(b, "w") as z:
        for name, data in files:
            z.writestr(name, data)
    return b.getvalue()


ATT = {
    "pdf": ("application", "pdf"),
    "jpg": ("image", "jpeg"),
    "png": ("image", "png"),
    "xlsx": ("application", "vnd.openxmlformats-officedocument.spreadsheetml.sheet"),
    "docx": ("application", "vnd.openxmlformats-officedocument.wordprocessingml.document"),
    "pptx": ("application", "vnd.openxmlformats-officedocument.presentationml.presentation"),
    "zip": ("application", "zip"),
    "txt": ("text", "plain"),
    "csv": ("text", "csv"),
    "m4a": ("audio", "mp4"),
}


def html_wrap(body_html, accent="#2563eb"):
    return f"""<!doctype html><html><body style="margin:0;background:#f4f5f7;font-family:-apple-system,Segoe UI,Roboto,'Apple SD Gothic Neo','Malgun Gothic',sans-serif;color:#1f2328">
<table width="100%" cellpadding="0" cellspacing="0"><tr><td align="center" style="padding:28px 12px">
<table width="600" cellpadding="0" cellspacing="0" style="background:#ffffff;border-radius:12px;overflow:hidden">
<tr><td style="background:{accent};height:6px"></td></tr>
<tr><td style="padding:28px 32px;font-size:15px;line-height:1.6">{body_html}</td></tr>
<tr><td style="padding:16px 32px 28px;font-size:12px;color:#8a8f98">This is a fictional sample message.</td></tr>
</table></td></tr></table></body></html>"""


count = 0


def write(frm, subject, date, text=None, html=None, to=ME, cc=None, atts=(), msgid=None, reply_to=None, refs=None):
    global count
    m = EmailMessage()
    m["From"] = f'"{frm[0]}" <{frm[1]}>'
    m["To"] = f'"{to[0]}" <{to[1]}>'
    if cc:
        m["Cc"] = ", ".join(f'"{c[0]}" <{c[1]}>' for c in cc)
    m["Subject"] = subject
    m["Date"] = format_datetime(date)
    m["Message-ID"] = msgid or make_msgid(domain=frm[1].split("@")[1])
    if reply_to:
        m["In-Reply-To"] = reply_to
        m["References"] = " ".join(refs or [reply_to])
    m.set_content(text or "(see HTML version)")
    if html:
        m.add_alternative(html, subtype="html")
    for name, data in atts:
        ext = name.rsplit(".", 1)[1].lower()
        mt, st = ATT[ext]
        if mt == "text":
            m.add_attachment(data.decode("utf-8"), subtype=st, filename=name)
        else:
            m.add_attachment(data, maintype=mt, subtype=st, filename=name)
    count += 1
    with open(os.path.join(OUT, f"{count:04d}.eml"), "wb") as f:
        f.write(bytes(m))
    return m["Message-ID"]


def when(y, mo, d, h=None, mi=None):
    if h is None:
        h = random.choices(range(24), weights=[1,1,1,1,1,1,2,4,9,12,12,10,6,9,12,12,11,9,6,5,4,3,2,1])[0]
    if mi is None:
        mi = random.randint(0, 59)
    return dt.datetime(y, mo, d, h, mi, tzinfo=KST)


def rand_date(start, end):
    span = (end - start).days
    while True:
        day = start + dt.timedelta(days=random.randint(0, span))
        # fewer on weekends
        if day.weekday() >= 5 and random.random() < 0.7:
            continue
        return when(day.year, day.month, day.day)


# ---------- threads ----------
def thread(subject, parties, start, n, bodies, first_atts=(), cc=None, html_first=None):
    mid = None
    refs = []
    d = start
    for i in range(n):
        frm = parties[i % len(parties)]
        to = ME if frm != ME else parties[1 if parties[0] == ME else 0]
        subj = subject if i == 0 else "Re: " + subject
        body = bodies[i % len(bodies)]
        mid = write(frm, subj, d, text=body, html=(html_first if i == 0 else None), to=to, cc=cc,
                    atts=first_atts if i == 0 else (), reply_to=mid, refs=list(refs))
        refs.append(mid)
        d = d + dt.timedelta(hours=random.randint(2, 40), minutes=random.randint(0, 59))


P = people
thread("Contract renewal — action needed by Friday", [P["hannah"], ME, P["alex"]], when(2026, 7, 27, 9, 12), 4,
       ["Hi Jamie,\n\nThe Northwind support contract ends on the 31st. I've attached the renewal terms; the only change is the response time for P1 tickets.\n\nCould you sign off by Friday?\n\nThanks,\nHannah",
        "Thanks Hannah. Legal is reading it today. One question: does the new SLA cover weekends?\n\nJamie",
        "Yes, weekends are covered for P1 only. Alex can confirm the on-call rota.\n\nHannah"],
       first_atts=[("Northwind-renewal-2026.pdf", pdf("Renewal terms 2026", pad=180_000)), ("pricing-2026.xlsx", blob(48_000))],
       cc=[P["alex"]])
thread("Your flight to Tokyo is confirmed", [P["air"], ME, P["seojun"]], when(2026, 8, 20, 19, 40), 4,
       ["Booking reference K7Q2LM\nSeoul (ICN) → Tokyo (HND), 14 Sep 2026, 08:35\nSeat 23A\n\nHave a good trip!",
        "서준 씨, 항공권 확정됐어요. 숙소는 신주쿠 쪽으로 잡을까요?",
        "좋아요! 시부야도 괜찮고요. 일정표 공유할게요."],
       first_atts=[("e-ticket-K7Q2LM.pdf", pdf("E-ticket K7Q2LM", pad=60_000))],
       html_first=html_wrap("<h2 style='margin:0 0 12px'>You're all set ✈️</h2><p>Booking reference <b>K7Q2LM</b></p><table style='width:100%;border-collapse:collapse;margin:16px 0'><tr><td style='padding:10px;border:1px solid #e5e7eb'><b>ICN → HND</b><br>14 Sep 2026 · 08:35</td><td style='padding:10px;border:1px solid #e5e7eb'>Seat <b>23A</b><br>Economy</td></tr></table><p>Check in online from 24 hours before departure.</p>", "#0ea5e9"))
thread("회의록: 데이터 파이프라인 마이그레이션", [P["haeun"], ME, P["daeun"]], when(2026, 6, 16, 14, 5), 4,
       ["안녕하세요,\n\n오늘 회의 내용 정리해서 공유드립니다.\n\n1. 배치 작업은 10월까지 새 스케줄러로 이전\n2. 기존 크론은 11월 첫째 주에 종료\n3. 모니터링 대시보드는 다은 님이 담당\n\n수정할 부분 있으면 알려 주세요.\n이하은 드림",
        "정리 감사합니다. 2번은 11월 둘째 주로 미루면 어떨까요? 연말 정산 배치가 겹쳐서요.",
        "네, 그렇게 반영할게요."],
       first_atts=[("회의록_파이프라인_0616.docx", blob(36_000))], cc=[P["daeun"]])
thread("Kickoff deck v3 (final final)", [P["tomas"], ME, P["priya"]], when(2026, 5, 26, 10, 30), 4,
       ["Here's v3 with the timeline slide fixed. Shout if anything's off before Monday.",
        "Looks great. Can we swap slide 4 and 5?",
        "Done — v3.1 is in the same folder."],
       first_atts=[("Kickoff-v3.pptx", blob(820_000)), ("timeline.png", png(1600, 900, 7))])
thread("논문 초록 검토 부탁드려요", [P["daeun"], ME], when(2026, 6, 2, 11, 0), 4,
       ["교수님께 내기 전에 초록 한번 봐 주실 수 있을까요? 300자 제한이라 줄이는 중이에요.",
        "두 번째 문장이 조금 길어요. 결과 부분을 앞으로 빼면 읽기 쉬울 것 같아요.",
        "오 그게 낫네요. 고쳐서 다시 보낼게요!"],
       first_atts=[("초록_초안_v2.pdf", pdf("Abstract draft v2", pad=90_000))])
thread("Weekly digest: 12 issues updated", [P["tracker"], ME], when(2026, 4, 3, 8, 0), 3,
       ["12 issues were updated in Website Redesign this week.\n\n• 5 moved to Done\n• 4 in review\n• 3 new", "Thanks!", ""])
thread("주말 등산 갈 사람?", [P["jisu"], ME, P["seojun"]], when(2026, 4, 24, 21, 10), 3,
       ["이번 토요일 북한산 어때요? 아침 8시 구파발역 출발!", "저 갈게요 🙌", "저도요. 김밥 사 갈게요."],
       first_atts=[("코스.jpg", png(1800, 1200, 21))])
thread("[CodeHub] Pull request #142 was merged", [P["git"], ME, P["priya"]], when(2026, 7, 8, 13, 2), 4,
       ["Merged #142 \"Speed up catalog import\" into main.", "Nice work Priya!", "Thanks! Benchmarks attached."],
       first_atts=[("bench-results.csv", "rows,seconds\n10000,0.8\n100000,6.9\n".encode())])

# ---------- one-offs with variety ----------
start, end = dt.date(2023, 1, 5), dt.date(2026, 11, 20)

singles = [
    (P["library"], "도서 반납 예정 안내", "대출하신 도서의 반납 예정일은 {d}입니다.\n연장은 홈페이지에서 1회 가능합니다.", []),
    (P["pay"], "결제 완료 안내", "결제가 완료되었습니다.\n금액: {n},000원\n가맹점: 동네서점", []),
    (P["bank"], "카드 사용 내역 알림", "승인 {n},900원 · 카페 한빛", []),
    (P["news"], "This weekend: 5 long reads", None, []),
    (P["tracker"], "Weekly digest: {n} issues updated", "{n} issues were updated this week.", []),
    (P["git"], "[CodeHub] New sign-in from Chrome on Windows", "We noticed a new sign-in to your account.", []),
    (P["hannah"], "Q{q} roadmap draft", "Draft roadmap attached. Comments welcome.", ["pdf"]),
    (P["alex"], "Invoice INV-{n}", "Please find invoice INV-{n} attached.", ["pdf"]),
    (P["priya"], "Benchmarks on the 100k catalog", "Numbers from last night's run are in the sheet.", ["xlsx"]),
    (P["tomas"], "Photos from the offsite", "A few of my favourites from the offsite!", ["jpg", "jpg", "jpg"]),
    (P["seojun"], "가족 모임 사진 공유", "지난 주말 사진이에요 :)", ["jpg", "jpg"]),
    (P["jisu"], "9월 독서모임 일정 안내", "이번 달 책은 '작별하지 않는다'입니다. 셋째 주 목요일 7시!", []),
    (P["haeun"], "주간 보고서", "이번 주 보고서 첨부합니다.", ["docx"]),
    (P["daeun"], "설문 결과 정리", "설문 결과 원본과 요약입니다.", ["csv", "xlsx"]),
    (P["air"], "Your receipt from Skyline Air", "Thanks for flying with us. Receipt attached.", ["pdf"]),
    (P["alex"], "Design assets", "All the logo variants, zipped.", ["zip"]),
    (P["priya"], "Voice memo from the call", "Recording from today's call, as promised.", ["m4a"]),
    (P["hannah"], "Lunch Thursday?", "New ramen place opened near the office. Thursday at 12?", []),
    (P["tomas"], "Offer letter — welcome aboard!", "We're delighted to offer you the role. Details attached.", ["pdf"]),
]

for i in range(150):
    frm, subj, body, kinds = random.choice(singles)
    d = rand_date(start, end)
    n = random.randint(12, 98)
    q = (d.month - 1) // 3 + 1
    subj = subj.format(n=n, q=q)
    body = body.format(n=n, d=f"{d.month}월 {min(28, d.day + 14)}일") if body else None
    html = None
    if frm == P["news"]:
        html = html_wrap("<h2 style='margin:0 0 8px'>This weekend: 5 long reads</h2><p style='color:#555'>Slow mornings, good coffee, better stories.</p><ol><li><b>The quiet craft of bookbinding</b></li><li><b>Why we still write letters</b></li><li><b>A walk along the old city wall</b></li><li><b>Notes on keeping a garden</b></li><li><b>How maps get made</b></li></ol>", "#f97316")
        body = "This weekend: 5 long reads"
    atts = []
    for k in kinds:
        tag = f"{n}"
        if k == "pdf":
            pname = {"Invoice": f"INV-{n}.pdf", "Your": f"receipt-{n}.pdf", "Offer": "offer-letter.pdf"}.get(subj.split()[0], f"roadmap-{d.year}-Q{q}.pdf")
            atts.append((pname, pdf(subj, pad=random.randint(20_000, 400_000))))
        elif k == "jpg":
            atts.append((f"IMG_{random.randint(1000, 9999)}.jpg", png(random.choice([1600, 2400]), random.choice([1067, 1600]), random.random())))
        elif k == "xlsx":
            atts.append((f"benchmarks-{tag}.xlsx" if frm == P["priya"] else f"설문결과_{tag}.xlsx", blob(random.randint(20_000, 120_000))))
        elif k == "docx":
            atts.append((f"주간보고_{d:%m%d}.docx", blob(random.randint(25_000, 60_000))))
        elif k == "csv":
            atts.append((f"survey-raw-{tag}.csv", "id,answer\n1,yes\n2,no\n".encode()))
        elif k == "zip":
            atts.append(("logo-assets.zip", zipped([("logo.png", png(800, 800, 3)), ("logo-dark.png", png(800, 800, 4))])))
        elif k == "m4a":
            atts.append((f"call-{d:%Y%m%d}.m4a", blob(random.randint(600_000, 1_400_000))))
    write(frm, subj, d, text=body, html=html, atts=atts)

print("wrote", count)
