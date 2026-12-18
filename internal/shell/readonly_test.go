package shell

import (
	"runtime"
	"testing"
)

func TestReadOnlyCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	readOnly := []string{
		"ls", "ls -la", "ls -la src", "pwd", "cat README.md", "head -n 20 go.mod", "tail -50 app.log",
		"wc -l *.go", "grep -rn TODO .", "grep -rn 'foo$' internal", "grep -e '/api/' -r .",
		"rg --files", "rg -n 'func main' cmd", "grep -e 'a.*b' -e '/x/' notes.txt", "sed -e 1,5p -n f.txt", "find . -name '*.go' -type f", "fd -e go",
		"git status", "git status --short", "git log --oneline -20", "git diff", "git diff HEAD~1..HEAD",
		"git show HEAD:go.mod", "git branch", "git branch -a", "git branch --show-current", "git remote -v",
		"git tag", "git stash list", "git --no-pager log -5", "git -C sub status", "git rev-parse HEAD",
		"git blame README.md", "git config --local --get remote.origin.url",
		"git log --oneline | head -20", "cat go.mod | grep require | wc -l", "ls -la && git status",
		"cd internal && ls", "git status 2>&1", "ls missing 2>/dev/null", "wc -l < go.mod",
		"sed -n '1,40p' main.go", "sed -n '/start/,/end/p' notes.txt", "sed 's/foo/bar/g' a.txt",
		"awk '{print $1}' data.txt", "awk -F, '{print $2}' data.csv", "jq '.name' package.json",
		"sort names.txt | uniq -c", "diff a.txt b.txt", "stat go.mod", "du -sh .", "df -h", "tree -L 2",
		"date", "date +%s", "whoami", "uname -a", "hostname", "which go", "command -v go", "type ls",
		"echo hello", "printf '%s\\n' done", "test -f go.mod", "true", "echo /etc/passwd is a path",
		"go version", "go env GOPATH", "go list ./...", "go doc fmt.Println",
		"python3 --version", "node --version", "cargo --version", "npm ls", "pip list", "uv pip list",
		"brew list", "docker ps", "docker images",
		"systemctl status nginx", "launchctl list", "crontab -l", "timeout 5 git status", "time ls",
		"basename src/main.go", "md5sum go.mod", "xxd go.mod", "file go.mod", "pgrep -fl collo",
	}
	for _, command := range readOnly {
		if a := AnalyzeInWorkspace(command, t.TempDir()); !a.ReadOnly {
			t.Errorf("%q should be read-only (inspectable=%v reasons=%v)", command, a.Inspectable, a.Reasons)
		}
	}
}

// Each of these is a way a command that looks like a reader writes a file,
// runs a program, reads the environment, or reaches outside the workspace.
func TestCommandsThatAreNotReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	notReadOnly := map[string][]string{
		"writes a file": {
			"echo hi > out.txt", "cat a >> b", "ls &> listing", "sort -o out.txt in.txt", "sort --output=out in",
			"uniq in out", "xxd in out", "tree -o out.txt", "file -C -m magic", "sed -i 's/a/b/' f", "sed -i.bak s/a/b/ f",
			"sed 's/a/b/w out' f", "sed -n 'w out' f", "awk '{print > \"out\"}' f", "find . -delete",
			"find . -fprint out", "git diff --output=patch.diff", "go env -w GOFLAGS=-mod=mod",
			"tee out.txt", "touch x", "rm x", "mkdir d", "cp a b", "mv a b", "git commit -m x", "git checkout main",
			"git stash", "git branch new", "git branch -D old", "git tag v1", "git remote add o url",
			"git config --local user.name x", "npm install", "pip install x", "brew install x", "docker run x",
			"kubectl apply -f x.yaml", "kubectl delete pod x", "systemctl restart nginx", "crontab -e", "go build ./...",
			"go test ./...", "make", "cat <<EOF\nx\nEOF",
		},
		"runs another program": {
			"find . -exec rm {} ;", "find . -name x -ok cat {} ;", "fd -x rm", "rg --pre cat foo", "rg --pre=cat foo",
			"git -c core.pager=evil log", "git -c alias.x=!sh x", "git grep -Oless foo", "git grep --open-files-in-pager=sh x",
			"git diff --ext-diff", "sed 's/a/b/e' f", "awk 'BEGIN{system(\"id\")}'", "awk '{print | \"sh\"}' f",
			"awk -f prog.awk f", "sed -f script f", "sort --compress-program=sh f", "bat --pager=sh f",
			"xargs rm", "ls | xargs cat", "sudo ls", "env ls", "./ls", "bin/git status", "python3 script.py",
			"python3 -c 'print(1)'", "node -v extra", "sh -c ls", "bash script.sh", "PAGER=sh git log",
			"GIT_EXTERNAL_DIFF=sh git diff", "FOO=1 ls", "for f in *; do cat $f; done", "$CMD", "nice rm x",
			"timeout 5 rm x", "command rm x",
		},
		"reads the environment or secrets": {
			"env", "printenv", "printenv HOME", "set", "export", "echo $HOME", "echo $AWS_SECRET_ACCESS_KEY",
			"echo \"key: ${API_KEY}\"", "printf %s $TOKEN", "ps aux", "ps -ef", "jq -n env", "jq '$ENV.HOME' x",
			"awk 'BEGIN{print ENVIRON[\"HOME\"]}'", "docker inspect web", "docker logs web", "kubectl get secrets",
			"kubectl get secret db -o yaml", "kubectl config view --raw", "kubectl config view", "git config --list",
			"git config --get user.email", "git config --global --list", "history",
		},
		"reaches outside the workspace": {
			"cat /etc/passwd", "ls /", "ls ~", "ls ~/Documents", "cat ../secret", "cat a/../../b", "ls ..",
			"cat $HOME/.netrc", "cat ${HOME}/x", "cat \"$FILE\"", "grep -r foo /var/log", "grep -f /etc/passwd x",
			"grep --file=/etc/passwd x", "grep -f/etc/passwd x", "grep --regexp=root /etc/passwd",
			"grep -f patterns /etc/passwd", "grep -e root /etc/passwd", "grep -rne root /etc", "rg --files /etc",
			"rg -e root /etc/passwd", "sed --expression=p /etc/passwd", "sed -e p /etc/passwd", "sed -n p /etc/passwd",
			"awk '{print}' /etc/passwd", "awk --source '{print}' /etc/passwd", "jq . /etc/config.json", "find / -name x", "find ~ -name x", "cd / && ls",
			"cd .. && ls", "git -C /tmp/other status", "git -C ../other log", "head -c 10 {/etc/passwd,x}",
			"wc -l < /etc/passwd", "cat < ../x", "diff a /etc/hosts", "git diff --no-index a /etc/hosts",
			"stat C:\\\\Windows", "du -sh ~/.ssh", "tail -n 5 /var/log/system.log", "df -h /",
		},
		"uses the network": {
			"git ls-remote", "git fetch", "curl https://example.com", "ping -c 1 example.com", "git remote show origin",
			"kubectl get pods", "kubectl describe pod web",
		},
		"cannot be read": {
			"ls $(pwd)", "cat `which go`", "echo 'unterminated", "eval ls", "diff <(ls a) <(ls b)",
		},
	}
	for why, commands := range notReadOnly {
		for _, command := range commands {
			if a := AnalyzeInWorkspace(command, t.TempDir()); a.ReadOnly {
				t.Errorf("%q must not be read-only: it %s", command, why)
			}
		}
	}
}

func TestReadOnlyRedirections(t *testing.T) {
	for command, want := range map[string]bool{
		"ls":                    true,
		"ls 2>&1":               true,
		"ls >/dev/null":         true,
		"ls > /dev/null 2>&1":   true,
		"ls 2>/dev/null | head": true,
		"echo '>' file":         true,
		`echo "a > b"`:          true,
		"wc -l < notes.txt":     true,
		"ls > out":              false,
		"ls >> out":             false,
		"ls 2> errors":          false,
		"ls >&out":              false,
		"ls &> out":             false,
		"ls >| out":             false,
		"cat << EOF":            false,
		"cat <<< text":          false,
		"cat < /etc/passwd":     false,
		"cat <> file":           false,
	} {
		if got := readOnlyRedirections(command); got != want {
			t.Errorf("readOnlyRedirections(%q) = %v, want %v", command, got, want)
		}
	}
}
