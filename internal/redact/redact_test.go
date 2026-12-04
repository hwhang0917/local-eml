package redact

import (
	"strings"
	"testing"
)

// Fake credentials, built by concatenation so the repository itself doesn't
// trip GitHub's push protection or other secret scanners.
var (
	awsKey    = "AKIA" + "IOSFODNN7EXAMPLE"
	ghToken   = "ghp_" + "aB3dE5fG7hI9jK1lM3nO5pQ7rS9tU1vW3xY5"
	openAIKey = "sk-proj-" + "Xy7aB2cD4eF6gH8iJ0kL1mN3oP5qR7sT9uV"
	antKey    = "sk-ant-" + "api03-Zz9yX8wV7uT6sR5qP4oN3mL2kJ1"
	slackTok  = "xoxb-" + "123456789012-1234567890123-AbCdEfGhIjKlMnOpQrStUvWx"
	googleKey = "AIza" + "SyD3x7Kq9Lm2Np4Rs6Tu8Vw0Xy1Za3Bc5DE"
	stripeKey = "sk_live_" + "51HxYz2AbCdEfGhIjKlMnOp"
	jwt       = "eyJhbGciOiJIUzI1NiJ9" + ".eyJzdWIiOiIxMjM0NTY3ODkwIn0" + ".dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U"
	randomTok = "q8Xv2LmN4pR7sT1wZ6yB3cD9fG5hJ0kA"
)

func TestMaskKnownFormats(t *testing.T) {
	cases := []struct {
		name, in, secret, kind string
	}{
		{"aws", "aws key " + awsKey + " for prod", awsKey, "aws-access-key"},
		{"github", "token=" + ghToken, ghToken, ""},
		{"openai", "OPENAI_API_KEY=" + openAIKey, openAIKey, ""},
		{"anthropic", "use " + antKey + " here", antKey, "anthropic-key"},
		{"slack", "bot: " + slackTok, slackTok, ""},
		{"google", "maps " + googleKey, googleKey, "google-api-key"},
		{"stripe", "stripe " + stripeKey, stripeKey, "stripe-key"},
		{"jwt", "Cookie: session " + jwt, jwt, ""},
		{"url password", "DATABASE_URL postgres://admin:S3cr3tPass@db.internal:5432/app", "S3cr3tPass", "url-password"},
		{"reset link", "Reset here: https://example.com/reset?token=Zx81kLmQ0pW2&lang=ko", "Zx81kLmQ0pW2", "url-token"},
		{"random", "the value " + randomTok + " was generated", randomTok, "random-token"},
		{"bearer", "Authorization: Bearer abcDEF123ghiJKL456mnoPQR789", "abcDEF123ghiJKL456mnoPQR789", ""},
		{"mcp token", "leml_mcp_" + strings.Repeat("ab12", 16), "leml_mcp_" + strings.Repeat("ab12", 16), "local-eml-token"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, n := Mask(c.in)
			if n == 0 || strings.Contains(out, c.secret) {
				t.Fatalf("not masked: %q -> %q", c.in, out)
			}
			if c.kind != "" && !strings.Contains(out, Prefix+c.kind+"]") {
				t.Errorf("want kind %s: %q", c.kind, out)
			}
		})
	}
}

func TestMaskPrivateKeys(t *testing.T) {
	key := "-----BEGIN OPENSSH PRIVATE KEY-----\n" +
		"b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW\n" +
		"QyNTUxOQAAACDa0OPEwqLgWAs7ejRwkyM4ZPCszmbWEC1CyJZMiCLhTwAAAJgM0ap2DNGq\n" +
		"-----END OPENSSH PRIVATE KEY-----"
	in := "Here is the server key:\n\n" + key + "\n\nThanks, Minsu"
	out, n := Mask(in)
	if n != 1 || strings.Contains(out, "b3BlbnNz") || strings.Contains(out, "PRIVATE KEY") {
		t.Fatalf("key not masked whole: %q", out)
	}
	if !strings.HasPrefix(out, "Here is the server key:") || !strings.HasSuffix(out, "Thanks, Minsu") {
		t.Errorf("text around the key changed: %q", out)
	}

	// Quoted in a reply, and cut off before END.
	cut := "> -----BEGIN RSA PRIVATE KEY-----\n> Proc-Type: 4,ENCRYPTED\n" +
		"> MIIEpAIBAAKCAQEA3Tz2mr7SZiAMfQyuvBjM9OiZ1BjP5CE/Wm/Rr500P\n> RK+Lh9x5eJPo5CAZ3/ANBE0sTK0ZsDGMak2m1g7\n\nsee below"
	out, _ = Mask(cut)
	if strings.Contains(out, "MIIEp") || strings.Contains(out, "RK+Lh9") || !strings.HasSuffix(out, "see below") {
		t.Fatalf("truncated key: %q", out)
	}
}

func TestMaskLabeledValues(t *testing.T) {
	cases := []struct{ in, secret string }{
		{"password: hunter2", "hunter2"},
		{"Password = Tr0ub4dor&3", "Tr0ub4dor&3"},
		{"DB_PASSWORD=correcthorse", "correcthorse"},
		{`{"api_key": "k-9fj2-ab"}`, "k-9fj2-ab"},
		{"aws_secret_access_key = wJalrXUtnFEMIbK7MDENGbPxRfiCY", "wJalrXUtnFEMIbK7MDENGbPxRfiCY"},
		{"The wifi password is guest2024!", "guest2024!"},
		{"Your PIN is 4821.", "4821"},
		{"비밀번호: qwer1234", "qwer1234"},
		{"임시 비밀번호는 Xk29!a 입니다", "Xk29!a"},
		{"비밀번호는 abcd1234입니다.", "abcd1234"},
		{"비번 0915", "0915"},
		{"인증번호 [482913]을 입력해 주세요", "482913"},
		{"パスワード：himitsu99", "himitsu99"},
		{"暗証番号は 7731 です", "7731"},
		{"ID: hong / PASS: abc123", "abc123"},
		{`password "correct horse battery"`, ""},
		{`password: "correct horse battery"`, "correct horse battery"},
	}
	for _, c := range cases {
		out, n := Mask(c.in)
		if c.secret == "" {
			continue
		}
		if n == 0 || strings.Contains(out, c.secret) {
			t.Errorf("not masked: %q -> %q", c.in, out)
		}
	}
}

// Mail people actually ask an agent about must come through untouched.
func TestNoFalsePositives(t *testing.T) {
	clean := []string{
		// Korean mail
		"안녕하세요, 김민수입니다. 지난주 회의록 공유드립니다. 다음 회의는 12월 10일 오후 3시입니다.",
		"주문번호: 2024120412345678 / 결제금액 39,800원 / 배송조회 CJ대한통운 6012-3456-7890",
		"[쿠팡] 주문하신 상품이 발송되었습니다. 주문번호 31000123456789",
		"비밀번호 변경 안내: 고객님의 비밀번호가 2024-12-01에 변경되었습니다.",
		"비밀번호는 8자 이상으로 설정해 주세요.",
		"비밀번호를 잊으셨나요? 아래 버튼을 눌러 재설정하세요.",
		"암호화폐 시세 알림: 비트코인 1억 2천만원",
		"계좌번호 국민 123456-01-234567 예금주 홍길동",
		// English mail
		"Your order #112-3456789-1234567 has shipped. Track: 1Z999AA10123456784",
		"Order ORD-20241204-ABCD1234 confirmed. Invoice INV2024120400012.",
		"Your password has been changed. If this wasn't you, reset your password.",
		"Your password is incorrect.",
		"Forgot your password? Click the link below.",
		"Password: ********",
		"Password reset: https://example.com/account/reset",
		"Message-ID: <CAKx7Wq3sZ9dPq2LmN8vB4tR6yU1oI0eW@mail.gmail.com>",
		"In-Reply-To: <PSAPR06MB4389C1F5E9D2A1B3C4D5E6F7@PSAPR06MB4389.apcprd06.prod.outlook.com>",
		"commit 9fceb02d0ae598e95dc970b74767f19372d61af8 fixes the bug",
		"sha256: e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"request id 3f2504e0-4f89-11d3-9a0c-0305e82c3301",
		"AbstractSingletonProxyFactoryBean2024 is a class name",
		"See https://github.com/hwhang0917/local-eml/pull/94 for details.",
		"utm_source=newsletter_2024_december_campaign",
		"Meeting at 10:30, room B2. Boarding pass for KE123 attached.",
		"The token economy talk was great.",
		"Our secretary will send the agenda.",
		"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGQ5xZ8Kx7Lm2Np4Rs6Tu8Vw0Xy1Za3Bc5D9fG5hJ0kA minsu@laptop",
		// Japanese mail
		"ご注文番号：250-1234567-8901234。お届け予定日は12月6日です。",
		"パスワードを忘れた場合はこちら",
	}
	for _, s := range clean {
		if out, n := Mask(s); n != 0 {
			t.Errorf("false positive:\n  in:  %q\n  out: %q", s, out)
		}
	}
}

func TestPGPSignatureLeftAlone(t *testing.T) {
	sig := "-----BEGIN PGP SIGNATURE-----\n\niQEzBAEBCAAdFiEEq8Xv2LmN4pR7sT1wZ6yB3cD9fG5hJ0kAq8Xv2LmN4pR7\n=Ab3x\n-----END PGP SIGNATURE-----"
	if out, n := Mask(sig); n != 0 {
		t.Errorf("signature masked: %q", out)
	}
}

func TestMaskKeepsTextAndCounts(t *testing.T) {
	in := "first " + awsKey + " then password: hunter2 and " + ghToken
	out, n := Mask(in)
	if n != 3 || Count(out) != 3 {
		t.Fatalf("n=%d count=%d out=%q", n, Count(out), out)
	}
	if !strings.HasPrefix(out, "first [REDACTED:aws-access-key] then password: [REDACTED:password] and ") {
		t.Errorf("unexpected: %q", out)
	}
	if out, n := Mask("nothing here"); n != 0 || out != "nothing here" {
		t.Errorf("clean text changed: %q", out)
	}
}

func TestMaskIdempotent(t *testing.T) {
	in := "password: hunter2, key " + awsKey
	once, _ := Mask(in)
	twice, n := Mask(once)
	if twice != once || n != 0 {
		t.Errorf("second pass changed text: %q -> %q (%d)", once, twice, n)
	}
}

func FuzzMask(f *testing.F) {
	f.Add("password: hunter2 " + awsKey)
	f.Add("-----BEGIN RSA PRIVATE KEY-----\nabc")
	f.Add("비밀번호는 ")
	f.Fuzz(func(t *testing.T, s string) {
		out, n := Mask(s)
		if n == 0 && out != s {
			t.Fatalf("changed without findings")
		}
	})
}

// A long newsletter-sized body; import runs this once per message.
func BenchmarkMask(b *testing.B) {
	para := "안녕하세요, 이번 주 소식입니다. Order ORD-20241204-ABCD1234 shipped. " +
		"See https://example.com/track?id=12345&utm_source=newsletter for details.\n"
	body := strings.Repeat(para, 1000) + "password: hunter2\n"
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		Mask(body)
	}
}

// Cases shared with the maintainer's Rust masker for another archive, so the
// two tools agree on what counts as a secret. The Rust version masks a whole
// "Bearer ..." header and writes a bare [REDACTED]; here only the token is
// masked and the mask names its kind, so the check is on the leftover text.
func TestSharedCasesWithRustMasker(t *testing.T) {
	cases := []struct{ in, secret string }{
		{"key:\n-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNz\n-----END OPENSSH PRIVATE KEY-----\nthanks", "b3BlbnNz"},
		{"-----BEGIN RSA PRIVATE KEY-----\nMIIEow", "MIIEow"},
		{"aws AKIAIOSFODNN7EXAMPLE here", "AKIAIOSFODNN7EXAMPLE"},
		{"use ghp_0123456789abcdefghijABCDEFGHIJ012345 ok", "ghp_0123"},
		{"sk-ant-api03-abcdefghijklmnopqrstuv", "abcdefghijklmnopqrstuv"},
		{"Authorization: Bearer abcdefghijklmnop1234", "abcdefghijklmnop1234"},
		{"postgres://admin:hunter2@db.local/app", "hunter2"},
		{"password: hunter2 ok", "hunter2"},
		{`DB_PASSWORD="a b c"`, "a b c"},
		{"aws_secret_access_key = wJalrXUt", "wJalrXUt"},
		{"API key: abcdef", "abcdef"},
		{"id/pw: admin/1234", "admin/1234"},
		{"비밀번호는 qwer1234 입니다", "qwer1234"},
		{"비번 qwer1234!", "qwer1234"},
		{"pw 1234", "1234"},
		{"토큰: abc123def", "abc123def"},
	}
	for _, c := range cases {
		out, n := Mask(c.in)
		if n == 0 || strings.Contains(out, c.secret) {
			t.Errorf("not masked: %q -> %q", c.in, out)
		}
	}
	for _, s := range []string{
		"Deploy the API today",
		"password reset 했어요",
		"비밀번호 변경했습니다",
		"비번 뭐야?",
		"토큰 2개 발급",
		"암호화: AES",
		"see https://example.com:8080/a@b",
		"3:30 meeting @ office",
		"secret 2024 plan",
		"password 2024-12-01 changed",
	} {
		if out, n := Mask(s); n != 0 {
			t.Errorf("false positive: %q -> %q", s, out)
		}
	}
}
