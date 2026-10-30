package audit

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

const tccQuery = "select service, client from access where auth_value=2 and service in " +
	"('kTCCServiceAccessibility','kTCCServiceScreenCapture','kTCCServiceListenEvent'," +
	"'kTCCServicePostEvent','kTCCServiceSystemPolicyAllFiles') order by service;"

// privCommands are the commands that need root, by the key their output is
// stored under. They are constants (plus the validated home path) so a
// single admin prompt covers every check.
func privCommands(home string) [][2]string {
	userTCC := home + "/Library/Application Support/com.apple.TCC/TCC.db"
	return [][2]string{
		{"lsof", "lsof -nP +c 0 -i 2>&1"},
		{"btm", "sfltool dumpbtm 2>&1"},
		{"crontab", "crontab -l 2>&1"},
		{"profiles", "profiles list 2>&1"},
		{"tcc-system", `sqlite3 '/Library/Application Support/com.apple.TCC/TCC.db' "` + tccQuery + `" 2>&1`},
		{"tcc-user", `sqlite3 '` + userTCC + `' "` + tccQuery + `" 2>&1`},
	}
}

// privKeys says which privileged outputs each check reads, so the monitor
// runs only what the checks it is about to run need.
var privKeys = map[string][]string{
	"network":  {"lsof"},
	"btm":      {"btm"},
	"cron":     {"crontab"},
	"profiles": {"profiles"},
	"privacy":  {"tcc-system", "tcc-user"},
}

// PrivKeysFor lists the privileged outputs the given checks read.
func PrivKeysFor(checks []Check) []string {
	var keys []string
	for _, c := range checks {
		keys = append(keys, privKeys[c.ID]...)
	}
	return keys
}

// privScript is the batch for the given keys, every command when none are
// given.
func privScript(home string, keys ...string) string {
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	var lines []string
	for _, c := range privCommands(home) {
		if len(keys) == 0 || want[c[0]] {
			lines = append(lines, "echo '@@"+c[0]+"'; "+c[1])
		}
	}
	return strings.Join(append(lines, "echo '@@end'"), "\n")
}

// RunPrivileged runs the privileged batch behind the standard macOS admin
// prompt and stores each output in e.Priv. It returns an error if the user
// declines or the prompt fails.
func (e *Env) RunPrivileged(ctx context.Context) error {
	if strings.ContainsAny(e.Home, `'"\`) {
		return fmt.Errorf("unsupported home path")
	}
	script := privScript(e.Home)
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(script)
	apple := `do shell script "` + esc + `" with administrator privileges`

	// Prompt can take as long as the user needs, so no short timeout here.
	out, err := exec.CommandContext(ctx, "osascript", "-e", apple).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "-128") {
			return fmt.Errorf("admin prompt was cancelled")
		}
		return fmt.Errorf("admin command failed: %s", msg)
	}
	e.Priv = splitPriv(string(out))
	return nil
}

// CollectPrivileged runs the privileged batch directly. It is for the helper
// daemon (cmd/mohtaatd), which is already root, so there is no prompt; home is
// the caller's home folder, looked up by the daemon from the caller's uid.
//
// keys narrows the batch to those outputs (see PrivKeysFor); none means all.
func CollectPrivileged(ctx context.Context, home string, keys ...string) (map[string]string, error) {
	if !filepath.IsAbs(home) || strings.ContainsAny(home, `'"\`) {
		return nil, fmt.Errorf("unsupported home path")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*cmdTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/sh", "-c", privScript(home, keys...)).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("privileged batch failed: %w", err)
	}
	return splitPriv(string(out)), nil
}

// UsePrivileged stores a privileged batch collected elsewhere (the helper)
// and marks the scan as running with admin rights.
func (e *Env) UsePrivileged(priv map[string]string) {
	e.Priv, e.Admin = priv, true
}

func splitPriv(out string) map[string]string {
	out = strings.ReplaceAll(strings.ReplaceAll(out, "\r\n", "\n"), "\r", "\n")
	res := map[string]string{}
	var key string
	var b strings.Builder
	flush := func() {
		if key != "" {
			res[key] = strings.TrimSpace(b.String())
		}
		b.Reset()
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "@@") {
			flush()
			key = strings.TrimPrefix(l, "@@")
			continue
		}
		b.WriteString(l + "\n")
	}
	flush()
	delete(res, "end")
	return res
}
