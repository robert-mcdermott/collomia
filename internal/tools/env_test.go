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
	}
	kept := map[string]string{
		"SSH_AUTH_SOCK":   "/tmp/agent.sock",
		"AWS_PROFILE":     "dev",
		"AWS_REGION":      "us-west-2",
		"KUBECONFIG":      "/home/u/.kube/config",
		"VIRTUAL_ENV":     "/work/.venv",
		"HTTPS_PROXY":     "http://proxy.example.com:3128",
		"GOPATH":          "/home/u/go",
		"NODE_OPTIONS":    "--max-old-space-size=4096",
		"PWD":             "/work",
		"OLDPWD":          "/",
		"PLAIN_URL":       "https://example.com/path",
		"COLLO_TEST_KEEP": "1",
	}
	for name, value := range dropped {
		t.Setenv(name, value)
	}
	for name, value := range kept {
		t.Setenv(name, value)
	}
	env := map[string]string{}
	for _, entry := range filteredEnv() {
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
	// minimal, and the unset default under a sandbox, pass neither.
	for _, setting := range []string{"minimal", ""} {
		env := build(setting, "auto").commandEnv(nil)
		if has(env, "COLLO_TEST_PROFILE") || has(env, "COLLO_TEST_API_KEY") {
			t.Errorf("command_env=%q under a sandbox passed a parent variable", setting)
		}
	}
	// full inherits: nil means "the parent's environment, as it is".
	if env := build("full", "auto").commandEnv(nil); env != nil {
		t.Errorf("full should inherit the parent environment, got a %d-entry copy", len(env))
	}
}
