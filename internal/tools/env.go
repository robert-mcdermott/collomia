package tools

import (
	"os"
	"regexp"
	"strings"
)

// filteredEnv is the parent environment without the variables that look like
// they hold a secret. It sits between "full", which hands a command every
// credential in the shell, and "minimal", whose allowlist also drops the
// proxy, the cloud profile, the virtualenv and everything else a tool was
// configured with.
//
// It is a filter by name and by shape, so it is not a boundary: a secret in a
// variable called DEPLOY_CFG passes. "minimal" is the setting for when that
// matters. What this does reliably is keep the well-known ones (API keys,
// tokens, passwords, connection strings with a password in them) out of
// commands that never needed them.
func filteredEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || secretVariable(name, value) {
			continue
		}
		env = append(env, entry)
	}
	return env
}

// secretNameParts mark a variable as holding a secret wherever they appear in
// its name: OPENAI_API_KEY, GH_TOKEN, DB_PASSWORD, AWS_SECRET_ACCESS_KEY.
var secretNameParts = []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "PASSWD", "PASSPHRASE", "CREDENTIAL", "PRIVATE", "COOKIE", "AUTH", "SIGNATURE"}

// urlWithPassword matches a connection string that carries its password:
// postgres://user:pw@host/db.
var urlWithPassword = regexp.MustCompile(`://[^/@:\s]+:[^/@\s]+@`)

func secretVariable(name, value string) bool {
	upper := strings.ToUpper(name)
	// The agent socket is a path, not a secret, and it is most of what
	// people want this setting for. What it permits is said in the docs:
	// a command can ask the agent to sign with the keys it holds.
	if upper == "SSH_AUTH_SOCK" {
		return false
	}
	for _, part := range secretNameParts {
		if strings.Contains(upper, part) {
			return true
		}
	}
	if strings.HasSuffix(upper, "_PAT") || strings.HasSuffix(upper, "_PWD") && upper != "OLDPWD" {
		return true
	}
	return urlWithPassword.MatchString(value)
}
