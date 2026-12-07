package keys

import (
	"strings"
	"testing"
)

// Every one of these is made up. They're put together here in pieces so that
// nothing scanning this file mistakes them for real ones.
var planted = func() map[string]string {
	r := func(s string, n int) string { return strings.Repeat(s, n) }
	d := strings.Repeat("-", 5)
	pem := d + "BEGIN PRIVATE KEY" + d + "\nMIIEvQ\n" + d + "END PRIVATE KEY" + d
	return map[string]string{
		"sk-" + r("aB3", 10):                "用这个 %s 调一下接口",
		"sk-" + "ant-api03-" + r("xY7", 12): "key: %s",
		"sk-" + "proj-" + r("q9Z", 12):      "OPENAI_API_KEY=%s",
		"ghp_" + r("a1B2", 9):               "%s",
		"github" + "_pat_" + r("a1B2_", 10): "git token 是 %s 你用吧",
		"AKIA" + r("Q7W3", 4):               "aws %s",
		"LTAI" + r("5tQz", 5):               "阿里云 %s",
		"AKID" + r("x8Yz", 6):               "腾讯云 id %s",
		"xoxb-" + r("12ab-", 6):             "slack %s",
		"AIza" + r("Sy9_", 9):               "google: %s",
		"glpat-" + r("aZ1-", 6):             "gitlab %s",
		"hf_" + r("aBc1", 9):                "huggingface token %s",
		"npm_" + r("aB1c", 9):               "%s 发包用",
		"eyJ" + r("hbG1", 5) + ".eyJ" + r("zdW1", 5) + "." + r("x9_", 6): "Authorization: Bearer %s",
		pem:             "私钥：\n%s\n放服务器上",
		"Zr1yo@2026":    "密码是 %s",
		"hunter2hunter": "the password is %s.",
		"P9x!kk22":      "服务器 192.0.2.1 账号 root 密码：%s",
		"a8f3c9d2e1":    "口令=%s",
		"Qwe123!@#":     "password: `%s`",
		"7f3a9b2c4d":    "secret = \"%s\"",
		"tok_9f8e7d6c":  "token：%s，记一下",
		"c0ffee12345":   "api_key: %s",
		"zxcv1234ASDF":  "API Key = '%s'",
		"9d8s7f6g5h":    "access-key: %s",
		"Rt5yUi8o":      "pwd: %s",
		"m4riadb_pw":    "postgres://app:%s@db.example.com:5432/shop",
		"r3dis-pass":    "redis://:%s@cache:6379",
		"abc123def456":  "DB_PASSWORD=%s",
		"Xk29-fj38-Qm":  "秘钥为 %s",
	}
}()

func TestFindsKeys(t *testing.T) {
	missed := 0
	for key, sentence := range planted {
		found := Find(strings.Replace(sentence, "%s", key, 1))
		if len(found) != 1 || found[0] != key {
			missed++
			t.Logf("%q: found %d", sentence, len(found))
		}
	}
	t.Logf("%d of %d", len(planted)-missed, len(planted))
	if len(planted) != 30 || missed > 2 {
		t.Errorf("missed %d of %d", missed, len(planted))
	}
}

func TestLeavesOrdinaryTextAlone(t *testing.T) {
	for _, s := range []string{
		"token: 用户登录后的凭证", "密码是什么？", "the password is wrong", "secret = os.Getenv(\"X\")", "token = user.token",
		"password: process.env.DB_PASS", "api_key: ${API_KEY}", "API key: OPENAI_API_KEY", "密钥是从哪来的，到哪去",
		"token: src/auth/token2.ts", "secret: https://example.com/a1b2c3d4", "每次 token 是 2479 个", "commit cec658b1f0aa3be5d0c7f7a8",
		"password=" + "***", "密码：同上", "token usage is 12k",
	} {
		if found := Find(s); len(found) != 0 {
			t.Errorf("%q: found %d", s, len(found))
		}
	}
}

func TestPastedLogsDoNotCount(t *testing.T) {
	var log strings.Builder
	for i := range 20 {
		log.WriteString("token: a1b2c3d4e5f" + string(rune('a'+i)) + "\n")
	}
	if found := Find(log.String()); found != nil {
		t.Errorf("found %d", len(found))
	}
}

func TestPasswordsCanHaveAnythingInThem(t *testing.T) {
	for message, want := range map[string]string{
		"IP: 192.0.2.7\nUsername: root\nPassword: aB4(x)3c$9t": "aB4(x)3c$9t",
		"Password: aB4)3c$9t 放上去":                              "aB4)3c$9t",
		"Password: k{9]q,Z;7w!\nthanks":                        "k{9]q,Z;7w!",
		"密码：Q7#w(2)e>r5，记一下":                                   "Q7#w(2)e>r5",
		"密码是abc123xyz然后登录":                                     "abc123xyz",
		"(password: abc123xyz)":                                "abc123xyz",
		`{"user":"a","password":"a1(b2)c3"}`:                   "a1(b2)c3",
		"password=abc123xyz,user=root":                         "abc123xyz",
		"the password is hunter2hunter.":                       "hunter2hunter",
		"password: aB4xx9c. Then":                              "aB4xx9c",
	} {
		if got := Find(message); len(got) != 1 || got[0] != want {
			t.Errorf("%q: got %q", message, got)
		}
		if h := Hide(message); strings.Contains(h, want) || strings.Contains(h, want[len(want)-4:]) {
			t.Errorf("%q: some of it is left in %q", message, h)
		}
	}
	for _, s := range []string{"password: getEnv2(name)", "password: <your-pass1>", "密码：{{pass1word}}", "password = $pass1word", "password: ${P4SSWORD}"} {
		if got := Find(s); len(got) != 0 {
			t.Errorf("%q: found %q", s, got)
		}
	}
}

func TestHideLeavesNoEndBehind(t *testing.T) {
	if got := Hide("token: a1b2c3d4e5(f6g7) and more"); got != "token: *** and more" {
		t.Error(got)
	}
	if got := Hide("postgres://app:m4riadb_pw@db.example.com:5432/shop"); got != "postgres://app:***@db.example.com:5432/shop" {
		t.Error(got)
	}
}
