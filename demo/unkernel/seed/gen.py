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



# ---------- Chinese and Japanese ----------
# Appended after everything above so the earlier emails come out unchanged.
# Written to exercise CJK search: pinyin-initial search (polyphones such as
# 重庆 chóng, 银行 háng, 长沙 cháng vs 行长 hángzhǎng, surnames 曾 Zēng,
# 单 Shàn, 解 Xiè), Traditional vs Simplified forms of the same word
# (银行/銀行, 重庆/重慶), and Japanese readings (日本橋 にほんばし in Tokyo vs
# にっぽんばし in Osaka, 三田 みた vs さんだ, 東海林 しょうじ, 小鳥遊 たかなし,
# 河野 こうの, 一日 ついたち, 生 なま/せい). A few use legacy charsets
# (GB2312, Big5, ISO-2022-JP, Shift_JIS) the way older mail systems send them.
import base64

zh = {
    "wangfang": ("王芳", "wang.fang@huaxin.example.com"),
    "zeng": ("曾志强", "zeng.zhiqiang@huaxin.example.com"),
    "shan": ("单丽", "shan.li@example.org"),
    "xie": ("解明", "xie.ming@changjiang.example.net"),
    "cjbank": ("长江银行", "service@cjbank.example.net"),
    "rail": ("铁路客票服务", "ticket@rail.example.net"),
    "chen": ("陳志明", "chen.zhiming@yonghe.example.com"),
    "lin": ("林怡君", "yijun.lin@example.org"),
    "yhbank": ("永和銀行", "notice@yhbank.example.com"),
    "wong": ("黃嘉欣", "kayan.wong@harbour.example.com"),
}
ja = {
    "tanaka": ("田中 健太", "kenta.tanaka@aoba.example.com"),
    "shoji": ("東海林 美咲", "misaki.shoji@aoba.example.com"),
    "takanashi": ("小鳥遊 ひより", "hiyori.takanashi@example.org"),
    "kono": ("河野 拓也", "takuya.kono@naniwa.example.com"),
    "nakajima": ("中島 さくら", "sakura.nakajima@example.net"),
    "aobabank": ("あおば銀行", "info@aobabank.example.com"),
    "hotel": ("ホテル鴨川", "reserve@kamogawa-hotel.example.com"),
    "shop": ("ﾈｯﾄｼｮｯﾌﾟ ﾐﾄﾞﾘ", "order@midori-shop.example.com"),
}


def cjk_zip(files):
    return zipped([(n, d.encode("utf-8") if isinstance(d, str) else d) for n, d in files])


def legacy(frm, subject, date, body, charset, msgid_domain):
    """A plain-text email encoded the way older systems do: body and headers in
    a legacy charset (GB2312, Big5, ISO-2022-JP, Shift_JIS), not UTF-8."""
    global count
    enc = "7bit" if charset == "iso-2022-jp" else "base64"
    raw = body.encode(charset)
    if enc == "base64":
        raw = base64.encodebytes(raw)
    # Encoded-words by hand: email.header.Header would turn Shift_JIS into
    # ISO-2022-JP, which has no half-width katakana.
    def ew(t):
        return f"=?{charset}?B?{base64.b64encode(t.encode(charset)).decode()}?="
    name = ew(frm[0])
    head = (f"From: {name} <{frm[1]}>\r\n"
            f'To: "{ME[0]}" <{ME[1]}>\r\n'
            f"Subject: {ew(subject)}\r\n"
            f"Date: {format_datetime(date)}\r\n"
            f"Message-ID: {make_msgid(domain=msgid_domain)}\r\n"
            f"MIME-Version: 1.0\r\n"
            f"Content-Type: text/plain; charset={charset}\r\n"
            f"Content-Transfer-Encoding: {enc}\r\n\r\n").encode("ascii")
    count += 1
    with open(os.path.join(OUT, f"{count:04d}.eml"), "wb") as f:
        f.write(head + raw.replace(b"\r\n", b"\n").replace(b"\n", b"\r\n"))


Z, J = zh, ja

# Simplified Chinese (mainland)
thread("重庆分公司报价单（请审阅）", [Z["wangfang"], ME, Z["zeng"]], when(2026, 3, 9, 10, 20), 3,
       ["Jamie 你好，\n\n附件是重庆分公司下季度的报价单，重要条款在第二页。\n长沙和厦门的报价下周一起发给你。\n\n如有问题请随时联系。\n王芳\n华信科技 重庆分公司",
        "王芳你好，收到了，谢谢。第二页的付款周期能改成 45 天吗？\n\nJamie",
        "Jamie 你好，我是曾志强，负责重庆的合同。45 天没问题，我们重新出一版。\n\n曾志强"],
       first_atts=[("报价单_重庆分公司_2026Q2.pdf", pdf("Quotation Chongqing 2026 Q2", pad=40_000))],
       cc=[Z["zeng"]])
write(Z["shan"], "长沙出差行程（4月15日—18日）", when(2026, 4, 2, 16, 5),
      text="Jamie：\n\n长沙出差的行程表在附件里。\n15日 下午到长沙南站，晚上吃湘菜\n16日 拜访长江银行长沙分行，和解行长开会\n17日 岳麓山、橘子洲\n18日 上午返程\n\n住宿订在五一广场附近。\n单丽",
      atts=[("行程表_长沙.xlsx", blob(22_000)), ("长沙_橘子洲.jpg", png(900, 600, 88))])
write(Z["xie"], "关于下周会议的安排", when(2026, 4, 8, 9, 40), cc=[Z["shan"]],
      text="您好，\n\n我是长江银行长沙分行的解明。行长希望把会议改到16日下午两点，地点在分行三楼会议室。\n会上主要了解贵司的数据归档方案，以及银行业务系统的对接需求。\n\n谢谢！\n解明")
write(Z["cjbank"], "【长江银行】信用卡账单提醒", when(2026, 5, 3, 8, 0),
      text="尊敬的客户：\n\n您尾号 0428 的信用卡本期账单金额为 3,268.50 元，最后还款日为 5 月 20 日。\n本期消费：重庆火锅 486.00 元；成都东站 154.00 元；厦门鼓浪屿 320.00 元。\n\n长江银行",
      html=html_wrap("<h2 style='margin:0 0 12px'>信用卡账单提醒</h2><p>本期账单金额 <b>3,268.50 元</b></p><p>最后还款日：<b>5 月 20 日</b></p><ul><li>重庆火锅 486.00 元</li><li>成都东站 154.00 元</li><li>厦门鼓浪屿 320.00 元</li></ul>", "#b91c1c"),
      atts=[("账单_2026年4月.pdf", pdf("Statement 2026-04", pad=25_000))])
write(Z["rail"], "购票成功：重庆北 → 成都东", when(2026, 6, 12, 21, 18),
      text="您已成功购买 6 月 20 日 G8607 次列车车票。\n重庆北 08:12 开 → 成都东 09:46 到\n2 车 07F 号 二等座\n\n请携带有效身份证件乘车。")
legacy(Z["zeng"], "合同已盖章（重庆）", when(2026, 6, 25, 15, 30),
       "Jamie 你好：\n\n重庆项目的合同已经盖章，原件下周快递给你。\n顺便说一下，乐山和蚌埠的两个客户也想了解我们的方案。\n\n曾志强", "gb2312", "huaxin.example.com")

# Traditional Chinese (Taiwan, Hong Kong)
thread("臺北會議記錄與行李寄存", [Z["chen"], ME, Z["lin"]], when(2026, 7, 14, 11, 0), 3,
       ["Jamie 您好，\n\n附上今天在臺北開會的會議記錄。會計部門下週會寄發票過去。\n你的行李我們先幫你寄放在信義區的辦公室。\n\n陳志明",
        "謝謝志明！我覺得記錄寫得很清楚。行李週五去拿。\n\nJamie",
        "Jamie，我是怡君。週五下午我在辦公室，直接來就好。高雄的行程我再另外寄。\n\n林怡君"],
       first_atts=[("會議記錄_臺北_0714.docx", blob(30_000))], cc=[Z["lin"]])
write(Z["lin"], "高雄、臺南兩天一夜行程", when(2026, 7, 20, 18, 45),
      text="Jamie：\n\n第一天：高雄駁二、旗津吃海鮮\n第二天：臺南赤崁樓、安平老街，晚上搭高鐵回臺北\n\n車票不貴，很便宜，搭高鐵也很方便。照片附上。\n怡君",
      atts=[("旗津.jpg", png(900, 600, 91)), ("臺南_赤崁樓.jpg", png(900, 600, 92))])
legacy(Z["yhbank"], "永和銀行 信用卡消費通知", when(2026, 8, 2, 12, 9),
       "親愛的客戶您好：\n\n您的信用卡於 08/02 消費新臺幣 1,280 元，商店：重慶南路書店。\n如非本人交易，請立即與本行聯繫。\n\n永和銀行 敬上", "big5", "yhbank.example.com")
write(Z["wong"], "尖沙咀晚飯 + 會議資料", when(2026, 9, 5, 17, 30),
      text="Jamie，\n\n星期五七點喺尖沙咀海港城附近食飯好唔好？之後去旺角行下。\n開會嘅資料我放咗喺附件個 zip 度。\n\n黃嘉欣",
      atts=[("會議資料.zip", cjk_zip([("議程.txt", "一、年度預算\n二、香港辦公室搬遷\n三、銀行戶口安排\n"),
                                      ("出席名單.csv", "姓名,部門\n黃嘉欣,財務\n陳志明,業務\n"),
                                      ("維港.jpg", png(640, 400, 93))]))])

# Japanese
thread("【見積書送付】大阪 日本橋店 改装工事", [J["kono"], ME, J["tanaka"]], when(2026, 2, 17, 13, 45), 3,
       ["Jamie様\n\nいつもお世話になっております。なにわ設計の河野です。\n大阪・日本橋（にっぽんばし）店の改装工事の見積書をお送りします。\n東京の日本橋（にほんばし）店とは別件ですので、ご注意ください。\n\nよろしくお願いいたします。\n河野 拓也",
        "河野様\n\nお世話になっております。見積書、拝受いたしました。\n社内で確認のうえ、今週中にご連絡いたします。\n\nJamie",
        "河野様\n\nあおば商事の田中です。Jamie に代わってご連絡いたします。\n来月一日（ついたち）からの着工で問題ございません。\n\n田中 健太"],
       first_atts=[("見積書_大阪日本橋店.pdf", pdf("Estimate Osaka Nipponbashi", pad=35_000)), ("見積明細.xlsx", blob(18_000))],
       cc=[J["tanaka"]])
write(J["shoji"], "議事録：12月1日 定例ミーティング", when(2026, 12, 1, 17, 10), cc=[J["tanaka"]],
      text="Jamieさん\n\n東海林（しょうじ）です。本日のミーティングの議事録を共有します。\n\n1. 三田（みた）オフィスの移転は来年4月\n2. 兵庫の三田（さんだ）倉庫は現状維持\n3. 年末の打ち上げは新宿で、生ビール飲み放題\n\nご確認をお願いします。\n東海林 美咲",
      atts=[("議事録_1201.docx", blob(24_000))])
write(J["takanashi"], "京都旅行の写真です", when(2026, 11, 8, 20, 30),
      text="Jamieさん、こんばんは！小鳥遊（たかなし）です。\n先週の京都、楽しかったですね。先斗町（ぽんとちょう）の写真を送ります。\n次は札幌か神戸に行きたいです。\n\nひより",
      atts=[("京都_先斗町.jpg", png(900, 600, 94)), ("嵐山.jpg", png(900, 600, 95))])
legacy(J["nakajima"], "Re: 先生への年賀状について", when(2026, 12, 3, 22, 5),
       "Jamieさん\n\n中島（なかじま）です。先生への年賀状、生年月日の欄は不要だと思います。\n明日（あした）の午後、品川駅で渡しますね。\n今日はもう遅いので、また。\n\nさくら", "iso-2022-jp", "example.net")
write(J["aobabank"], "【あおば銀行】お振込み完了のお知らせ", when(2026, 11, 25, 9, 2),
      text="Jamie Park 様\n\nお振込みが完了しました。\n振込先：ホテル鴨川\n金額：48,600円\n\nあおば銀行 インターネットバンキング",
      html=html_wrap("<h2 style='margin:0 0 12px'>お振込み完了のお知らせ</h2><p>振込先：<b>ホテル鴨川</b></p><p>金額：<b>48,600円</b></p><p style='color:#555'>このメールは送信専用です。</p>", "#059669"))
write(J["hotel"], "ご予約確認：京都 ホテル鴨川（11月1日〜3日）", when(2026, 10, 12, 14, 0),
      text="Jamie Park 様\n\nこの度はホテル鴨川をご予約いただき、誠にありがとうございます。\nチェックイン：11月1日（日）15:00\nチェックアウト：11月3日（火）11:00\nお部屋：和室 鴨川ビュー\n\n地図を添付いたします。",
      atts=[("地図_ホテル鴨川.pdf", pdf("Hotel Kamogawa map", pad=20_000))])
legacy(J["shop"], "ご注文ありがとうございます（注文番号 A-2611）", when(2026, 11, 28, 23, 41),
       "Jamie Park 様\n\nﾈｯﾄｼｮｯﾌﾟ ﾐﾄﾞﾘ をご利用いただきありがとうございます。\nご注文商品：抹茶ラテ 12本セット\nお支払い：ｸﾚｼﾞｯﾄｶｰﾄﾞ\nお届け予定：12月2日\n\n※本メールは送信専用です。", "shift_jis", "midori-shop.example.com")
write(J["tanaka"], "大阪出張の資料一式", when(2026, 12, 8, 10, 15),
      text="Jamieさん\n\n大阪出張の資料をまとめて zip にしました。\n難波・心斎橋・日本橋の店舗リストと、地図が入っています。\n\n田中",
      atts=[("大阪出張資料.zip", cjk_zip([("店舗リスト.csv", "店舗,住所\n日本橋店,大阪市浪速区日本橋\n心斎橋店,大阪市中央区心斎橋筋\n"),
                                         ("メモ.txt", "重要：日本橋（にっぽんばし）店は月曜定休。\n"),
                                         ("地図/難波.jpg", png(640, 400, 96))]))])

print("wrote", count)
