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

// privScript is the one batch of commands that needs root. It is a constant
// (plus the validated home path) so a single admin prompt covers every check.
func privScript(home string) string {
	userTCC := home + "/Library/Application Support/com.apple.TCC/TCC.db"
	return strings.Join([]string{
		"echo '@@lsof'; lsof -nP +c 0 -i 2>&1",
		"echo '@@btm'; sfltool dumpbtm 2>&1",
		"echo '@@crontab'; crontab -l 2>&1",
		"echo '@@profiles'; profiles list 2>&1",
		`echo '@@tcc-system'; sqlite3 '/Library/Application Support/com.apple.TCC/TCC.db' "` + tccQuery + `" 2>&1`,
		`echo '@@tcc-user'; sqlite3 '` + userTCC + `' "` + tccQuery + `" 2>&1`,
		"echo '@@end'",
	}, "\n")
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
func CollectPrivileged(ctx context.Context, home string) (map[string]string, error) {
	if !filepath.IsAbs(home) || strings.ContainsAny(home, `'"\`) {
		return nil, fmt.Errorf("unsupported home path")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*cmdTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/sh", "-c", privScript(home)).CombinedOutput()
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
