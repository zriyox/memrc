package secret

import (
	"strings"
	"testing"
)

func TestHints(t *testing.T) {
	key, git := "sk-"+strings.Repeat("aB3", 10), "ghp_"+strings.Repeat("a1B2", 9)
	pem := strings.Repeat("-", 5) + "BEGIN OPENSSH PRIVATE KEY" + strings.Repeat("-", 5) + "\nabc\n"
	for _, c := range []struct{ message, value, want string }{
		{"https://api.example.com/v1 @@ use this", key, "api.example.com: API_KEY API_URL=https://api.example.com/v1"},
		{"@@\n地址 https://www.example.cn/v1，试试", key, "example.cn: API_KEY API_URL=https://www.example.cn/v1"},
		{"FISH_API_KEY=@@", key, "FISH: FISH_API_KEY"},
		{"export FISH_API_KEY='@@'", key, "FISH: FISH_API_KEY"},
		{"短信接口的 key 是 @@", key, "短信接口: API_KEY"},
		{"这个密码是 @@", "hunter22", ": PASSWORD"},
		{"服务器 192.0.2.7 账号 root 密码：@@", "P9x!kk22", "192.0.2.7: SSH_PASSWORD SSH_HOST=192.0.2.7 SSH_USER=root"},
		{"IP Address: 192.0.2.7\nUsername: root\nPassword: @@", "a(b)3c$9t", "192.0.2.7: SSH_PASSWORD SSH_HOST=192.0.2.7 SSH_USER=root"},
		{"ssh -p 2222 deploy@host.example.com 密码 @@", "P9x!kk22", "host.example.com: SSH_PASSWORD SSH_HOST=host.example.com SSH_PORT=2222 SSH_USER=deploy"},
		{"mysql 192.0.2.8 端口 3306 用户名 app 密码：@@", "P9x!kk22", "192.0.2.8: DB_PASSWORD DB_HOST=192.0.2.8 DB_PORT=3306 DB_USER=app"},
		{"postgres://app:@@@db.example.com:5432/shop", "m4riadb_pw", "db.example.com: DB_PASSWORD DB_TYPE=postgres DB_HOST=db.example.com DB_PORT=5432 DB_USER=app DB_NAME=shop"},
		{"后台 https://admin.example.com 账号 boss 密码：@@", "P9x!kk22", "admin.example.com: LOGIN_PASSWORD LOGIN_URL=https://admin.example.com LOGIN_USER=boss"},
		{"root@192.0.2.9 用这个私钥登\n@@", pem, "192.0.2.9: SSH_PRIVATE_KEY SSH_HOST=192.0.2.9 SSH_USER=root"},
		{"私钥给你\n@@", pem, "SSH key: SSH_PRIVATE_KEY"},
		{"用这个 @@", git, "GitHub: GITHUB_TOKEN"},
		{"see https://user:pw123456@host.example.com/x?token=abc @@", key, "host.example.com: API_KEY API_URL=https://host.example.com/x"},
		{"http://localhost:3000 @@", key, ": API_KEY"},
		{"@@", key, ": API_KEY"},
	} {
		h := hintFor(strings.Replace(c.message, "@@", c.value, 1), c.value)
		got := h.name + ": " + h.param
		for _, p := range h.plain {
			got += " " + p.Name + "=" + p.Plain
		}
		if got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.message, got, c.want)
		}
	}
}

func TestExcerptsAreAroundTheKey(t *testing.T) {
	got := excerpt(strings.Repeat("很", 100)+"短信的 sk-"+strings.Repeat("aB3", 10)+" 拿去用"+strings.Repeat("长", 100), "sk-"+strings.Repeat("aB3", 10))
	if !strings.Contains(got, "短信的 *** 拿去用") || len([]rune(got)) > MaxNote {
		t.Error(got)
	}
}
