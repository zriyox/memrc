package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zriyox/memrc/core/agent"
	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/secret"
	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/confedit"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/gitinfo"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/update"
	"github.com/zriyox/memrc/internal/vault"
)

var (
	errUnknownSetting = errors.New("unknown setting")
	errClipboard      = errors.New("can't reach the clipboard")
	errOffline        = errors.New("can't reach GitHub")
	errNotClaude      = errors.New("not a Claude folder")
)

// codes are the errors the window has words for, in either language.
var codes = []struct {
	err  error
	code string
}{
	{db.ErrBusy, "busy"},
	{db.ErrNewerDB, "newer"},
	{db.ErrReadOnly, "readOnly"},
	{memory.ErrChanged, "changed"},
	{agent.ErrChanged, "changed"},
	{memory.ErrNotFound, "gone"},
	{secret.ErrNotFound, "gone"},
	{event.ErrNotFound, "gone"},
	{memory.ErrClaudeOwned, "claude"},
	{memory.ErrChangedLater, "later"},
	{memory.ErrDuplicate, "duplicate"},
	{memory.ErrPinFull, "pinFull"},
	{memory.ErrLooksSecret, "looksSecret"},
	{confedit.ErrUnreadable, "unreadable"},
	{agent.ErrMissing, "missing"},
	{secret.ErrTaken, "taken"},
	{secret.ErrExposed, "exposed"},
	{vault.ErrNoKey, "noKey"},
	{vault.ErrLoose, "loose"},
	{vault.ErrTampered, "tampered"},
	{errOffline, "offline"},
	{errNotClaude, "notClaude"},
	{update.ErrUntrusted, "untrusted"},
	{teamapi.ErrAddress, "address"},
	{teamapi.ErrOffline, "teamOffline"},
	{teamapi.ErrCertificate, "notSame"},
	{team.ErrNotSame, "notSame"},
	{team.ErrAlready, "alreadyIn"},
	{team.ErrTaken, "repoTaken"},
	{team.ErrElsewhere, "elsewhere"},
	{team.ErrNoRemote, "noRemote"},
	{team.ErrNone, "noTeam"},
	{team.ErrNoTeam, "noTeam"},
	{team.ErrPersonal, "personal"},
	{team.ErrNoDoc, "gone"},
	{secret.ErrNoEnv, "whichEnv"},
	{gitinfo.ErrNone, "noHistory"},
	{gitinfo.ErrShallow, "shallow"},
	{secret.ErrNotYet, "keysNotYet"},
	{secret.ErrWhichEnv, "whichEnv"},
}

// serverCodes are the same for what a team's server says.
var serverCodes = map[string]string{
	"password": "teamPassword", "token": "removed", "slow": "slowDown", "admin": "notAdmin",
	"outside": "outside", "secret": "looksSecret", "personal": "personal", "changed": "changed", "missing": "gone",
}

// code turns an error into one the window can put into words. Anything it
// can't goes into the log.
func code(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, db.ErrDamaged) {
		return errors.New("broken:" + lastBackup())
	}
	for _, c := range codes {
		if errors.Is(err, c.err) {
			return errors.New(c.code)
		}
	}
	var no *teamapi.Error
	if errors.As(err, &no) && serverCodes[no.Code] != "" {
		return errors.New(serverCodes[no.Code])
	}
	logProblem("app", err)
	return errors.New("other")
}

// lastBackup is the date of the newest one, empty if there's none.
func lastBackup() string {
	all := db.Backups(filepath.Join(home.Dir(), "backup"))
	if len(all) == 0 {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(all[0]), "memrc-"), ".db")
}

func logProblem(where string, err error) {
	dir := filepath.Join(home.Dir(), "log")
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	f, openErr := os.OpenFile(filepath.Join(dir, "memrc.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if openErr != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\t%s\t\t%v\n", time.Now().Format(time.RFC3339), where, err)
}
