package secret

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/zriyox/memrc/internal/text"
	"github.com/zriyox/memrc/internal/vault"
)

// hint is what the message around a key says about it.
type hint struct {
	name  string  // empty if it says nothing
	param string  // what to call the value
	plain []Input // what else it takes to use it: an address, a user name
}

func (h *hint) add(name, plain string) {
	if plain != "" && !text.HasKey(plain) {
		h.plain = append(h.plain, Input{Name: name, Plain: plain})
	}
}

// makers are companies whose keys can be told apart.
var makers = []struct{ prefix, name, param string }{
	{"sk-ant-", "Anthropic", "ANTHROPIC_API_KEY"}, {"sk-proj-", "OpenAI", "OPENAI_API_KEY"}, {"sk-or-", "OpenRouter", "OPENROUTER_API_KEY"},
	{"ghp_", "GitHub", "GITHUB_TOKEN"}, {"gho_", "GitHub", "GITHUB_TOKEN"}, {"github_pat_", "GitHub", "GITHUB_TOKEN"}, {"glpat-", "GitLab", "GITLAB_TOKEN"},
	{"AKIA", "AWS", "AWS_ACCESS_KEY_ID"}, {"LTAI", "Aliyun", "ALIYUN_ACCESS_KEY_ID"}, {"AKID", "Tencent Cloud", "TENCENT_SECRET_ID"},
	{"xox", "Slack", "SLACK_TOKEN"}, {"AIza", "Google", "GOOGLE_API_KEY"}, {"hf_", "Hugging Face", "HF_TOKEN"}, {"npm_", "npm", "NPM_TOKEN"},
}

var (
	setting  = regexp.MustCompile("([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)[\"'`]?\\s*[=:：]\\s*[\"'`]?$")
	suffix   = regexp.MustCompile(`(?:_(?:API|ACCESS|SECRET|PRIVATE|AUTH|APP|KEY|TOKEN|PASSWORD|PASSWD|PWD|ID))+$`)
	link     = regexp.MustCompile("https?://[A-Za-z0-9][^\\s\"'<>`，。；、（）)\\]}]*|\\b\\d{1,3}(?:\\.\\d{1,3}){3}\\b|ssh\\s[^\\n]*?@[A-Za-z0-9][A-Za-z0-9.-]+")
	inLink   = regexp.MustCompile(`([a-z][a-z0-9+]*)://([^\s:/@"']*):$`)
	restLink = regexp.MustCompile(`^@([A-Za-z0-9.-]+)(?::(\d+))?(?:/([A-Za-z0-9_-]+))?`)
	userIs   = regexp.MustCompile(`(?i)(?:user ?name|user|login|用户名|用户|账号|账户|帐号)\s*(?:是|为|is|[:：=])?\s*["']?([A-Za-z][A-Za-z0-9._@-]{1,40})`)
	userAt   = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_-]*)@(?:\d|[A-Za-z0-9-]+\.)`)
	portIs   = regexp.MustCompile(`(?i)(?:\bport|端口|\s-p)\s*(?:是|为|is|[:：=])?\s*(\d{2,5})\b`)
	database = regexp.MustCompile(`(?i)mysql|mariadb|postgres|redis|mongo|数据库|database`)
	called   = regexp.MustCompile("(?i)([\\p{Han}A-Za-z0-9][\\p{Han}A-Za-z0-9 .-]{0,24}?)\\s*的?\\s*(?:api\\s*)?(?:key|token|密钥|秘钥|密码|口令)\\s*(?:就?是|为|is)?\\s*[:：=]?\\s*[\"'`]?$")
	saysNowt = regexp.MustCompile(`(?i)^(?:(?:这个|那个|这是|这里是|我的|你的|用这个|用|新的?|一个|给你|我给你|账号|用户名|登录|the|my|your|this|that|new|use|here|is|a|root|admin|api|access)\s*)+$`)
	labels   = []struct {
		re   *regexp.Regexp
		name string
	}{
		{regexp.MustCompile("(?i)(?:密码|口令|password|passwd|passcode|pwd)[\\w-]*[\"'`]?\\s*(?:就?是|为|is|=>|[:：=])?\\s*[\"'`]?$"), "PASSWORD"},
		{regexp.MustCompile("(?i)(?:令牌|token|bearer)[\\w-]*[\"'`]?\\s*(?:就?是|为|is|=>|[:：=])?\\s*[\"'`]?$"), "TOKEN"},
		{regexp.MustCompile("(?i)secret[\\w -]*[\"'`]?\\s*(?:就?是|为|is|=>|[:：=])?\\s*[\"'`]?$"), "SECRET"},
	}
	schemes = []string{"postgres", "postgresql", "mysql", "mariadb", "redis", "rediss", "mongodb", "amqp"}
)

// nearby is how far from a key to look for what it's for, in bytes.
const nearby = 400

// hintFor works out what a key in a message is for.
func hintFor(message, value string) hint {
	i := strings.Index(message, value)
	if i < 0 {
		return hint{param: "API_KEY"}
	}
	before, after := message[max(0, i-nearby):i], message[i+len(value):min(len(message), i+len(value)+nearby)]
	h := inAddress(before, after)
	if h.name != "" {
		return h
	}
	h.param = labelOf(before)
	var own string
	if m := setting.FindStringSubmatch(before); m != nil {
		h.param, own = m[1], m[1]
		h.name = suffix.ReplaceAllString(m[1], "")
	}
	h.around(before, after, value, own == "")
	if m := called.FindStringSubmatch(before); m != nil && h.name == "" && !saysNowt.MatchString(m[1]) {
		h.name = strings.TrimSpace(m[1])
	}
	if text.HasKey(h.name) || strings.Contains(h.name, "***") {
		h.name = ""
	}
	return h
}

// inAddress is for passwords inside one, like postgres://app:X@db.example.com/shop.
func inAddress(before, after string) hint {
	m, r := inLink.FindStringSubmatch(before), restLink.FindStringSubmatch(after)
	if m == nil || r == nil {
		return hint{}
	}
	kind := "LOGIN"
	h := hint{name: r[1]}
	if slices.Contains(schemes, m[1]) {
		kind = "DB"
		h.add("DB_TYPE", m[1])
	}
	h.param = kind + "_PASSWORD"
	h.add(kind+"_HOST", r[1])
	h.add(kind+"_PORT", r[2])
	h.add(kind+"_USER", m[2])
	if kind == "DB" {
		h.add("DB_NAME", r[3])
	}
	return h
}

// around looks at what's near a key. rename says whether it may have another
// parameter name.
func (h *hint) around(before, after, value string, rename bool) {
	where, near := closest(before, after), before+"\n"+after
	if strings.HasPrefix(value, "-----BEGIN") {
		h.name, h.param = "SSH key", "SSH_PRIVATE_KEY"
		if where != "" && !strings.HasPrefix(where, "http") {
			h.name = where
			h.login("SSH", where, near)
		}
		return
	}
	for _, m := range makers {
		if strings.HasPrefix(value, m.prefix) {
			h.name = m.name
			if rename {
				h.param = m.param
			}
			return
		}
	}
	if where == "" {
		return
	}
	h.name = hostOf(where)
	kind := ""
	switch {
	case strings.HasPrefix(where, "http") && h.param != "PASSWORD":
		h.add("API_URL", where)
		return
	case strings.HasPrefix(where, "http"):
		h.add("LOGIN_URL", where)
		kind = "LOGIN"
	case h.param == "PASSWORD" && database.MatchString(near):
		kind = "DB"
	case h.param == "PASSWORD":
		kind = "SSH"
	default:
		h.add("HOST", where)
		return
	}
	if rename {
		h.param = kind + "_PASSWORD"
	}
	h.login(kind, where, near)
}

// login adds what else it takes to log in somewhere.
func (h *hint) login(kind, where, near string) {
	if !strings.HasPrefix(where, "http") {
		h.add(kind+"_HOST", where)
		if m := portIs.FindStringSubmatch(near); m != nil {
			h.add(kind+"_PORT", m[1])
		}
	}
	m := userIs.FindStringSubmatch(near)
	if m == nil {
		m = userAt.FindStringSubmatch(near)
	}
	if m != nil {
		h.add(kind+"_USER", m[1])
	}
}

func labelOf(before string) string {
	for _, l := range labels {
		if l.re.MatchString(before) {
			return l.name
		}
	}
	return "API_KEY"
}

// closest is the address nearest to a key.
func closest(before, after string) string {
	var found string
	far := nearby + 1
	if all := link.FindAllStringIndex(before, -1); len(all) > 0 {
		last := all[len(all)-1]
		found, far = before[last[0]:last[1]], len(before)-last[1]
	}
	if first := link.FindStringIndex(after); first != nil && first[0] < far {
		found = after[first[0]:first[1]]
	}
	if strings.HasPrefix(found, "ssh") {
		return found[strings.LastIndexByte(found, '@')+1:]
	}
	return plainLink(found)
}

// plainLink drops what an address shouldn't be remembered with.
func plainLink(s string) string {
	if !strings.HasPrefix(s, "http") {
		return s
	}
	u, err := url.Parse(strings.TrimRight(s, ".,:;!?*"))
	if err != nil || u.Hostname() == "" || u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" {
		return ""
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

func hostOf(s string) string {
	if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
		return strings.TrimPrefix(u.Hostname(), "www.")
	}
	return s
}

// Kinds says what sort of thing a key is for, in words people search by.
func (x Secret) Kinds() []string {
	var out []string
	for _, p := range x.Params {
		for prefix, words := range map[string]string{"SSH_": "服务器 server ssh", "DB_": "数据库 database", "LOGIN_": "登录 账号 login", "API_": "接口 api"} {
			if strings.HasPrefix(p.Name, prefix) && !slices.Contains(out, words) {
				out = append(out, words)
			}
		}
	}
	return out
}

// Group is the sort of thing a key is for: ssh, db or api.
func (x Secret) Group() string {
	for prefix, group := range map[string]string{"SSH_": "ssh", "DB_": "db", "PG_": "db", "MYSQL_": "db", "REDIS_": "db", "DATABASE_": "db"} {
		if slices.ContainsFunc(x.Params, func(p Param) bool { return strings.HasPrefix(p.Name, prefix) }) {
			return group
		}
	}
	return "api"
}

// nobodyNamed matches the names of keys that don't have one, in any language.
var nobodyNamed = regexp.MustCompile(`^(?:Unnamed key|没起名的密钥) \d+$`)

// newKey makes an entry for a key that turned up in an old conversation.
func newKey(ctx context.Context, tx *sql.Tx, name, unnamed string, at int64) (string, error) {
	for i := 1; ; i++ {
		try := fmt.Sprintf("%s %d", unnamed, i)
		if name != "" {
			try = numbered(name, i)
		}
		id, fresh, err := ensure(ctx, tx, try)
		if err != nil {
			return "", err
		}
		if fresh {
			_, err := tx.ExecContext(ctx, `UPDATE secret SET created_at = ? WHERE id = ?`, at, id)
			return id, err
		}
	}
}

func numbered(name string, i int) string {
	if i == 1 {
		return name
	}
	return fmt.Sprintf("%s %d", name, i)
}

// christen names a key nobody named, if the message it was in says how.
func christen(ctx context.Context, tx *sql.Tx, id string, h hint) (bool, error) {
	var now string
	if err := tx.QueryRowContext(ctx, `SELECT name FROM secret WHERE id = ?`, id).Scan(&now); err != nil || !nobodyNamed.MatchString(now) || h.name == "" {
		return false, err
	}
	for i := 1; ; i++ {
		err := rename(ctx, tx, id, numbered(h.name, i))
		if !errors.Is(err, ErrTaken) {
			return err == nil, err
		}
	}
}

// details fills in the rest of what a message says about a key.
func details(ctx context.Context, tx *sql.Tx, v *vault.Vault, id string, x sent) error {
	have, err := params(ctx, tx, id)
	if err != nil {
		return err
	}
	has := func(name string) bool { return slices.ContainsFunc(have, func(r row) bool { return r.name == name }) }
	for _, p := range x.hint.plain {
		if !has(p.Name) {
			if err := savePlain(ctx, tx, id, p.Name, p.Plain); err != nil {
				return err
			}
		}
		// An earlier version called every address this.
		if _, err := tx.ExecContext(ctx, `DELETE FROM secret_param WHERE secret_id = ? AND name = 'URL' AND plain = ?`, id, p.Plain); err != nil {
			return err
		}
	}
	others, err := pointersTo(ctx, tx, id, Unknown)
	if err != nil || len(others) > 0 || x.hint.param == "" || has(x.hint.param) {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE secret_param SET name = ?, cipher = ? WHERE secret_id = ? AND name = ? AND fingerprint = ?`,
		x.hint.param, v.Seal(x.value, bind(id, x.hint.param)), id, Unknown, v.Fingerprint(x.value))
	return err
}
