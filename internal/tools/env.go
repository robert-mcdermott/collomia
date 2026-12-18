package tools

import (
	"os"
	"regexp"
	"strings"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
)

// filteredEnv is the parent environment without the variables that look like
// they hold a secret. It sits between "full", which hands a command every
// credential in the shell, and "minimal", whose allowlist also drops the
// proxy, the cloud profile, the virtualenv and everything else a tool was
// configured with. It is the default under a sandbox.
//
// It is a filter by name and by shape, so it is not a boundary: a secret in a
// variable called DEPLOY_CFG passes. "minimal" is the setting for when that
// matters. What this does reliably is keep the well-known ones (API keys,
// tokens, passwords, connection strings with a password in them) out of
// commands that never needed them, along with every credential Collomia's own
// configuration uses, which is matched by name and by value whatever it is
// called.
func filteredEnv(known KnownSecrets) []string {
	var env []string
	for _, entry := range os.Environ() {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || secretVariable(name, value) || known.holds(name, value) {
			continue
		}
		env = append(env, entry)
	}
	return env
}

// KnownSecrets are the credentials Collomia's configuration names: the
// variables it reads them from and the values it ended up with. A provider
// key kept in MY_LLM, or a header built from ${CORP_GATEWAY}, would pass a
// filter that only looks at names.
type KnownSecrets struct {
	Names  map[string]bool
	Values []string
}

// SecretsFromConfig collects them from a loaded configuration.
func SecretsFromConfig(cfg appconfig.Config) KnownSecrets {
	known := KnownSecrets{Names: map[string]bool{}}
	name := func(env string) {
		if env = strings.TrimSpace(env); env != "" {
			known.Names[strings.ToUpper(env)] = true
			known.value(os.Getenv(env))
		}
	}
	for _, p := range cfg.Providers {
		name(p.APIKeyEnv)
		name(appconfig.ImplicitCredentialEnv(p.Type))
		known.value(p.APIKey)
		for _, header := range p.Headers {
			known.value(header)
		}
	}
	for _, server := range cfg.MCP {
		for _, value := range server.Env {
			known.value(value)
		}
		for _, header := range server.Headers {
			known.value(header)
		}
	}
	return known
}

// value records a configured value long enough to be a credential. Short
// values ("true", "json") are settings, and matching on them would drop
// unrelated variables that happen to share one.
func (k *KnownSecrets) value(value string) {
	if value = strings.TrimSpace(value); len(value) >= 12 {
		k.Values = append(k.Values, value)
	}
}

func (k KnownSecrets) holds(name, value string) bool {
	if k.Names[strings.ToUpper(name)] {
		return true
	}
	if value = strings.TrimSpace(value); len(value) < 12 {
		return false
	}
	for _, known := range k.Values {
		// Contained, not only equal: a header is often "Bearer " plus the
		// token a variable holds.
		if strings.Contains(known, value) {
			return true
		}
	}
	return false
}

// secretNameParts mark a variable as holding a secret wherever they appear in
// its name: OPENAI_API_KEY, GH_TOKEN, DB_PASSWORD, AWS_SECRET_ACCESS_KEY.
var secretNameParts = []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "PASSWD", "PASSPHRASE", "CREDENTIAL", "PRIVATE", "COOKIE", "AUTH", "SIGNATURE", "BEARER", "JWT", "WEBHOOK", "DSN"}

// urlWithPassword matches a connection string that carries its password:
// postgres://user:pw@host/db.
var urlWithPassword = regexp.MustCompile(`://[^/@:\s]+:[^/@\s]+@`)

func secretVariable(name, value string) bool {
	upper := strings.ToUpper(name)
	// The agent socket is a path, not a secret, and it is most of what
	// people want this setting for. What it permits is said in the docs:
	// a command can ask the agent to sign with the keys it holds.
	// GOPRIVATE is a list of module paths. Dropping it breaks private module
	// downloads and protects nothing.
	if upper == "SSH_AUTH_SOCK" || upper == "GOPRIVATE" {
		return false
	}
	// AUTHOR is not AUTH: GIT_AUTHOR_NAME is who a commit is by.
	// AUTHORIZATION still is.
	matched := strings.ReplaceAll(strings.ReplaceAll(upper, "AUTHORIZ", "AUTH#"), "AUTHOR", "")
	for _, part := range secretNameParts {
		if strings.Contains(matched, part) {
			return true
		}
	}
	for _, suffix := range []string{"_PAT", "_PWD", "_PASS", "_PW"} {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	return urlWithPassword.MatchString(value)
}
