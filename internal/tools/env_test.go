package tools

import (
	"strings"
	"testing"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
)

func TestFilteredEnvDropsWhatLooksLikeASecretAndKeepsTheRest(t *testing.T) {
	dropped := map[string]string{
		"OPENAI_API_KEY":        "sk-1",
		"ANTHROPIC_API_KEY":     "sk-2",
		"GH_TOKEN":              "t",
		"GITHUB_PAT":            "p",
		"NPM_TOKEN":             "n",
		"AWS_SECRET_ACCESS_KEY": "s",
		"AWS_SESSION_TOKEN":     "s",
		"DB_PASSWORD":           "pw",
		"PGPASSWORD":            "pw",
		"MYSQL_PWD":             "pw",
		"GOOGLE_CREDENTIALS":    "{}",
		"SIGNING_PRIVATE_PEM":   "x",
		"BASIC_AUTH":            "u:p",
		"SESSION_COOKIE":        "c",
		"GPG_PASSPHRASE":        "x",
		"DATABASE_URL":          "postgres://app:hunter2@db.internal/app",
		"lower_api_key":         "k",
		"HTTP_AUTHORIZATION":    "Basic abc",
		"SLACK_WEBHOOK_URL":     "https://hooks.example.com/T/B/x",
		"SENTRY_DSN":            "https://abc@sentry.example.com/1",
		"DB_PASS":               "pw",
		"UPSTREAM_BEARER":       "b",
	}
	kept := map[string]string{
		"SSH_AUTH_SOCK":    "/tmp/agent.sock",
		"AWS_PROFILE":      "dev",
		"AWS_REGION":       "us-west-2",
		"KUBECONFIG":       "/home/u/.kube/config",
		"VIRTUAL_ENV":      "/work/.venv",
		"HTTPS_PROXY":      "http://proxy.example.com:3128",
		"GOPATH":           "/home/u/go",
		"NODE_OPTIONS":     "--max-old-space-size=4096",
		"PWD":              "/work",
		"OLDPWD":           "/",
		"PLAIN_URL":        "https://example.com/path",
		"COLLO_TEST_KEEP":  "1",
		"GIT_AUTHOR_NAME":  "A Person",
		"GIT_AUTHOR_EMAIL": "person@example.invalid",
		"GOPRIVATE":        "example.com/internal/*",
		"XAUTHORITY":       "/home/u/.Xauthority",
	}
	for name, value := range dropped {
		t.Setenv(name, value)
	}
	for name, value := range kept {
		t.Setenv(name, value)
	}
	env := map[string]string{}
	for _, entry := range filteredEnv(KnownSecrets{}) {
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
	}
	for name := range dropped {
		if _, present := env[name]; present {
			t.Errorf("%s reached the command", name)
		}
	}
	for name, value := range kept {
		if env[name] != value {
			t.Errorf("%s was dropped or changed: %q", name, env[name])
		}
	}
}

func TestCommandEnvSettingSelectsTheEnvironment(t *testing.T) {
	t.Setenv("COLLO_TEST_API_KEY", "secret")
	t.Setenv("COLLO_TEST_PROFILE", "dev")
	has := func(env []string, name string) bool {
		for _, entry := range env {
			if strings.HasPrefix(entry, name+"=") {
				return true
			}
		}
		return false
	}
	build := func(setting, sandbox string) *RunCommandTool {
		cfg := appconfig.Defaults()
		cfg.Permissions.CommandEnv, cfg.Permissions.Sandbox = setting, sandbox
		tool, err := ConfiguredRunCommandTool(t.TempDir(), cfg, 1024)
		if err != nil {
			t.Fatal(err)
		}
		return tool
	}
	// filtered: the profile passes, the key does not, sandbox or no sandbox.
	for _, sandbox := range []string{"auto", "off"} {
		env := build("filtered", sandbox).commandEnv(nil)
		if !has(env, "COLLO_TEST_PROFILE") || has(env, "COLLO_TEST_API_KEY") {
			t.Errorf("filtered with sandbox=%s: profile=%v key=%v", sandbox, has(env, "COLLO_TEST_PROFILE"), has(env, "COLLO_TEST_API_KEY"))
		}
	}
	// The unset default: filtered under a sandbox, the parent's without one.
	if env := build("", "auto").commandEnv(nil); !has(env, "COLLO_TEST_PROFILE") || has(env, "COLLO_TEST_API_KEY") {
		t.Errorf("unset under a sandbox should be filtered: profile=%v key=%v", has(env, "COLLO_TEST_PROFILE"), has(env, "COLLO_TEST_API_KEY"))
	}
	if env := build("", "off").commandEnv(nil); env != nil {
		t.Errorf("unset without a sandbox should inherit the parent environment")
	}
	// minimal passes neither.
	if env := build("minimal", "auto").commandEnv(nil); has(env, "COLLO_TEST_PROFILE") || has(env, "COLLO_TEST_API_KEY") {
		t.Errorf("minimal passed a parent variable")
	}
	// full inherits: nil means "the parent's environment, as it is".
	if env := build("full", "auto").commandEnv(nil); env != nil {
		t.Errorf("full should inherit the parent environment, got a %d-entry copy", len(env))
	}
}

// A name filter cannot know that MY_LLM holds the provider's key. The
// configuration does, so whatever it reads a credential from, or ends up
// using as one, is dropped by name and by value.
func TestFilteredEnvDropsTheCredentialsTheConfigurationUses(t *testing.T) {
	t.Setenv("MY_LLM", "provider-credential-0001")
	t.Setenv("CORP_GATEWAY", "gateway-credential-0002")
	t.Setenv("MCP_UPSTREAM", "mcp-credential-000003")
	t.Setenv("SAME_VALUE_ELSEWHERE", "provider-credential-0001")
	t.Setenv("UNRELATED_SETTING", "application/json")
	t.Setenv("SHORT_SETTING", "true")
	cfg := appconfig.Defaults()
	cfg.Providers["corp"] = appconfig.Provider{
		Type: "openai", APIKeyEnv: "MY_LLM", APIKey: "provider-credential-0001",
		// As loaded: ${CORP_GATEWAY} has already been expanded.
		Headers: map[string]string{"X-Gateway": "Bearer gateway-credential-0002", "Accept": "application/json"},
	}
	cfg.MCP["docs"] = appconfig.MCPServer{Transport: "stdio", Env: map[string]string{"UPSTREAM": "mcp-credential-000003", "DEBUG": "true"}}
	tool, err := ConfiguredRunCommandTool(t.TempDir(), cfg, 1024)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]bool{}
	for _, entry := range tool.commandEnv(nil) {
		name, _, _ := strings.Cut(entry, "=")
		env[name] = true
	}
	for _, name := range []string{"MY_LLM", "CORP_GATEWAY", "MCP_UPSTREAM", "SAME_VALUE_ELSEWHERE"} {
		if env[name] {
			t.Errorf("%s holds a credential the configuration uses and reached the command", name)
		}
	}
	// A short or ordinary configured value must not take unrelated variables
	// with it.
	for _, name := range []string{"SHORT_SETTING", "PATH"} {
		if !env[name] {
			t.Errorf("%s was dropped", name)
		}
	}
}
