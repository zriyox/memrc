package secret

import (
	"errors"
	"strings"
)

// ErrRisky is for a field whose name would change how programs run, not just
// hand them a value.
var ErrRisky = errors.New("that name would change how programs run on a colleague's computer; give the field another name")

// riskyNames are environment variables that make a shell, an interpreter, git
// or the loader run something. A key a colleague shares ends up in the
// environment of whatever one's own agent runs, so these can't be among its
// fields. One's own keys are one's own business.
var riskyNames = map[string]bool{
	"PATH": true, "PATHEXT": true, "COMSPEC": true, "HOME": true, "USERPROFILE": true, "SHELL": true, "IFS": true,
	"ENV": true, "BASH_ENV": true, "PROMPT_COMMAND": true, "ZDOTDIR": true, "PS4": true,
	"NODE_OPTIONS": true, "NODE_PATH": true, "PYTHONPATH": true, "PYTHONSTARTUP": true, "PYTHONHOME": true,
	"PERL5LIB": true, "PERL5OPT": true, "RUBYOPT": true, "RUBYLIB": true, "CLASSPATH": true,
	"JAVA_TOOL_OPTIONS": true, "_JAVA_OPTIONS": true, "JDK_JAVA_OPTIONS": true, "GOFLAGS": true,
	"EDITOR": true, "VISUAL": true, "PAGER": true, "BROWSER": true, "SSH_ASKPASS": true, "SUDO_ASKPASS": true,
}

var riskyStarts = []string{"LD_", "DYLD_", "GIT_", "BASH_FUNC_", "NPM_CONFIG_", "PIP_"}

// risky says whether a field of that name could run something. Windows reads
// names without minding their case, so neither does this.
func risky(name string) bool {
	up := strings.ToUpper(name)
	if riskyNames[up] {
		return true
	}
	for _, s := range riskyStarts {
		if strings.HasPrefix(up, s) {
			return true
		}
	}
	return false
}

func riskyField(all []field) string {
	for _, f := range all {
		if risky(f.Name) {
			return f.Name
		}
	}
	return ""
}
