package secret

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Sorts of keys.
const (
	GroupSSH = "ssh"
	GroupAPI = "api"
	GroupDB  = "db"
)

// Pasted is what something a person pasted turned out to be.
type Pasted struct {
	Group string
	Name  string // a suggestion
	Parts []Part
}

// Part is one thing it takes to use a key.
type Part struct {
	Name, Value string
	Secret      bool
}

var (
	sshCommand = regexp.MustCompile(`(?m)\bssh\s+(\S.*)$`)
	dbAddress  = regexp.MustCompile(`(?i)\b(postgres(?:ql)?|mysql|mariadb|mongodb(?:\+srv)?|rediss?)://(?:([^:@/\s]*)(?::([^@\s]*))?@)?([^/\s?"']+)(?:/([^\s?"']*))?`)
	ipAddress  = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})(?::(\d+))?\b`)
	webAddress = regexp.MustCompile(`https?://[^\s"'，,。；;）)]+`)
	saidPass   = regexp.MustCompile(`(?i)(?:密码|口令|password|passwd|pwd)\s*(?:是|为|[:：=])?\s*(\S+)`)
	saidUser   = regexp.MustCompile(`(?i)(?:账号|帐号|用户名?|user(?:name)?)\s*(?:是|为|[:：=])?\s*([\w.@-]+)`)
	saidPort   = regexp.MustCompile(`(?i)(?:端口|port)\s*(?:是|为|[:：=])?\s*(\d+)`)
	saidKey    = regexp.MustCompile(`(?i)(?:key|token|密钥|令牌)\s*(?:是|为|[:：=])?\s*([\w.-]{8,})`)
	bearer     = regexp.MustCompile(`(?i)Bearer\s+([^\s"']+)`)
	keyShape   = regexp.MustCompile(`\b((?:sk|pk|ghp|gho|glpat|xox[bp]|AKIA)[-_]?[\w-]{8,})`)
	envLine    = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?([A-Za-z_]\w*)[ \t]*=[ \t]*(.*?)[ \t]*\r?$`)
	aBlock     = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
)

// ReadPaste works out what someone pasted: an ssh command, a server described
// in words, the address of a database, an address and a key, a curl command, or
// the lines of an .env file. It reports false if it's none of those.
func ReadPaste(words string) (Pasted, bool) {
	words = strings.TrimSpace(words)
	for _, read := range []func(string) (Pasted, bool){readSSH, readDB, readServer, readSettings, readAPI} {
		if p, ok := read(words); ok {
			return p, true
		}
	}
	return Pasted{}, false
}

func (p *Pasted) add(name, value string, secret bool) {
	if value != "" {
		p.Parts = append(p.Parts, Part{name, value, secret})
	}
}

func firstOf(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func readSSH(words string) (Pasted, bool) {
	m := sshCommand.FindStringSubmatch(words)
	if m == nil {
		return Pasted{}, false
	}
	port, user, host, file, jump := "22", "", "", "", ""
	args := strings.Fields(m[1])
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i++; i < len(args) {
				return args[i]
			}
			return ""
		}
		switch a := args[i]; {
		case a == "-p":
			port = next()
		case a == "-i":
			file = next()
		case a == "-J":
			jump = next()
		case a == "-l":
			user = next()
		case a == "-o" || a == "-L" || a == "-R" || a == "-D" || a == "-F":
			next()
		case strings.HasPrefix(a, "-") || host != "":
		default:
			host = a
		}
	}
	if u, h, ok := strings.Cut(host, "@"); ok {
		user, host = u, h
	}
	if host == "" || !hostLike.MatchString(host) {
		return Pasted{}, false
	}
	p := Pasted{Group: GroupSSH, Name: host}
	p.add("SSH_HOST", host, false)
	p.add("SSH_PORT", port, false)
	p.add("SSH_USER", user, false)
	p.add("SSH_JUMP", jump, false)
	p.add("SSH_KEY_FILE", file, false)
	p.add("SSH_PASSWORD", firstOf(saidPass, words), true)
	p.add("SSH_PRIVATE_KEY", aBlock.FindString(words), true)
	return p, true
}

var hostLike = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func readDB(words string) (Pasted, bool) {
	m := dbAddress.FindStringSubmatch(words)
	if m == nil {
		return Pasted{}, false
	}
	plain := func(s string) string {
		if out, err := url.PathUnescape(s); err == nil {
			return out
		}
		return s
	}
	host := m[4]
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	p := Pasted{Group: GroupDB, Name: host}
	p.add("DB_TYPE", strings.ToLower(m[1]), false)
	p.add("DB_HOST", m[4], false)
	p.add("DB_NAME", m[5], false)
	p.add("DB_USER", plain(m[2]), false)
	p.add("DB_PASSWORD", plain(m[3]), true)
	return p, true
}

// readServer understands a server in words.
func readServer(words string) (Pasted, bool) {
	ip, pass := ipAddress.FindStringSubmatch(words), firstOf(saidPass, words)
	key := aBlock.FindString(words)
	if ip == nil || pass == "" && key == "" || webAddress.MatchString(words) {
		return Pasted{}, false
	}
	port, user := ip[2], firstOf(saidUser, words)
	if port == "" {
		port = firstOf(saidPort, words)
	}
	if port == "" {
		port = "22"
	}
	if user == "" {
		user = "root"
	}
	p := Pasted{Group: GroupSSH, Name: ip[1]}
	p.add("SSH_HOST", ip[1], false)
	p.add("SSH_PORT", port, false)
	p.add("SSH_USER", user, false)
	p.add("SSH_PASSWORD", pass, true)
	p.add("SSH_PRIVATE_KEY", key, true)
	return p, true
}

// readSettings understands the lines of an .env file.
func readSettings(words string) (Pasted, bool) {
	p := Pasted{}
	seen := map[string]bool{}
	for _, m := range envLine.FindAllStringSubmatch(words, -1) {
		name, value := m[1], m[2]
		if n := len(value); n > 1 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}
		if value == "" || seen[name] {
			continue
		}
		seen[name] = true
		in := Input{Name: name, Plain: value}
		p.add(name, value, in.check() != nil || hasLogin(value))
		if h := hostOf(value); p.Name == "" && h != value {
			p.Name = h
		}
	}
	if len(p.Parts) == 0 {
		return p, false
	}
	var as Secret
	for _, x := range p.Parts {
		as.Params = append(as.Params, Param{Name: x.Name})
	}
	p.Group = as.Group()
	return p, true
}

// hasLogin is true for an address with a password in it.
func hasLogin(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.User == nil {
		return false
	}
	_, has := u.User.Password()
	return has
}

func readAPI(words string) (Pasted, bool) {
	at := webAddress.FindString(words)
	key := ""
	for _, re := range []*regexp.Regexp{bearer, keyShape, saidKey} {
		if key = firstOf(re, words); key != "" {
			break
		}
	}
	if at == "" && key == "" {
		return Pasted{}, false
	}
	p := Pasted{Group: GroupAPI, Name: hostOf(at)}
	p.add("API_URL", at, false)
	p.add("API_KEY", key, true)
	return p, true
}
