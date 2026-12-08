package secret

import (
	"strings"
	"testing"
)

func TestWhatPeoplePaste(t *testing.T) {
	block := "-----BEGIN OPENSSH " + "PRIVATE KEY-----\nMADEUP\n-----END OPENSSH " + "PRIVATE KEY-----"
	for words, want := range map[string]string{ // secrets in brackets
		"ssh deploy@192.0.2.10":                                                           "ssh SSH_HOST=192.0.2.10 SSH_PORT=22 SSH_USER=deploy",
		"ssh -p 2222 deploy@192.0.2.10":                                                   "ssh SSH_HOST=192.0.2.10 SSH_PORT=2222 SSH_USER=deploy",
		"ssh -i ~/.ssh/work_key -p 2200 root@box.example.com":                             "ssh SSH_HOST=box.example.com SSH_PORT=2200 SSH_USER=root SSH_KEY_FILE=~/.ssh/work_key",
		"ssh -J jump.example.com dev@198.51.100.8":                                        "ssh SSH_HOST=198.51.100.8 SSH_PORT=22 SSH_USER=dev SSH_JUMP=jump.example.com",
		"ssh my-server":                                                                   "ssh SSH_HOST=my-server SSH_PORT=22",
		"测试服务器 192.0.2.7 账号 root 密码：aB3x9tQ7":                                             "ssh SSH_HOST=192.0.2.7 SSH_PORT=22 SSH_USER=root SSH_PASSWORD=[aB3x9tQ7]",
		"192.0.2.7:2222\n用户名: admin\n密码: p4ss-w0rd":                                       "ssh SSH_HOST=192.0.2.7 SSH_PORT=2222 SSH_USER=admin SSH_PASSWORD=[p4ss-w0rd]",
		"服务器 192.0.2.9 端口 10022 密码是 hello123":                                             "ssh SSH_HOST=192.0.2.9 SSH_PORT=10022 SSH_USER=root SSH_PASSWORD=[hello123]",
		"https://api.example.com/v1 sk-EXAMPLEexample1234":                                "api API_URL=https://api.example.com/v1 API_KEY=[sk-EXAMPLEexample1234]",
		"http://192.0.2.5:8080/v1 key 是 EXAMPLEexample1234":                               "api API_URL=http://192.0.2.5:8080/v1 API_KEY=[EXAMPLEexample1234]",
		"curl https://api.example.com/v1/chat -H 'Authorization: Bearer EXAMPLE-token-1'": "api API_URL=https://api.example.com/v1/chat API_KEY=[EXAMPLE-token-1]",
		"SMS_URL=https://sms.example.com\nSMS_KEY=EXAMPLE123":                             "api SMS_URL=https://sms.example.com SMS_KEY=[EXAMPLE123]",
		"export DB_PASSWORD=\"EXAMPLE 1\"\n# note\nDB_HOST=db.example.com":                "db DB_PASSWORD=[EXAMPLE 1] DB_HOST=db.example.com",
		"postgres://app:EXAMPLEpw@db.example.com:5432/shop":                               "db DB_TYPE=postgres DB_HOST=db.example.com:5432 DB_NAME=shop DB_USER=app DB_PASSWORD=[EXAMPLEpw]",
		"redis://:EXAMPLEpw@192.0.2.3:6379/0":                                             "db DB_TYPE=redis DB_HOST=192.0.2.3:6379 DB_NAME=0 DB_PASSWORD=[EXAMPLEpw]",
		"今天天气不错":                                                                          "",
		"帮我看一下 README":                                                                    "",
		"https://example.com 打不开了":                                                        "api API_URL=https://example.com",
		"192.0.2.8 登录用这个\n" + block:                                                       "ssh SSH_HOST=192.0.2.8 SSH_PORT=22 SSH_USER=root SSH_PRIVATE_KEY=[" + block + "]",
		"PORT=8080\nCACHE_URL=https://u:pw@c.example.com":                                 "api PORT=8080 CACHE_URL=[https://u:pw@c.example.com]",
		"mysql://app:a%40b@db.example.com/shop":                                           "db DB_TYPE=mysql DB_HOST=db.example.com DB_NAME=shop DB_USER=app DB_PASSWORD=[a@b]",
		"I'd like to ssh into it":                                                         "ssh SSH_HOST=into SSH_PORT=22", // can't win them all; the user sees it before it's saved
	} {
		p, ok := ReadPaste(words)
		got := p.Group
		for _, x := range p.Parts {
			if x.Secret {
				x.Value = "[" + x.Value + "]"
			}
			got += " " + x.Name + "=" + x.Value
		}
		if got != want || ok != (want != "") {
			t.Errorf("%q\n got %q\nwant %q", strings.ReplaceAll(words, "\n", "\\n"), got, want)
		}
	}
}
