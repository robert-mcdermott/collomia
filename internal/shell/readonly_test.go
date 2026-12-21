package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

var readOnlyExamples = []string{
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
	// Scripts.
	"for f in *; do cat $f; done", "for f in *.csv; do echo \"== $f\"; head -3 \"$f\"; done",
	"for d in a b c; do ls $d; done", "for i in 1 2 3; do echo $i; done", "for i in $(seq 1 5); do echo \"$i\"; done",
	"if [ -f go.mod ]; then cat go.mod; else echo none; fi", "if test -d src; then ls src; elif test -d lib; then ls lib; fi",
	"while read -r line; do echo \"$line\"; done < notes.txt", "cat notes.txt | while read -r a b; do echo \"$a\"; done",
	"(cd internal && ls)", "{ ls; pwd; }", "! grep -q TODO main.go", "set -e; ls", "set -euo pipefail\nls | head",
	"f=go.mod; wc -l \"$f\"; head \"$f\"", "n=$(grep -c TODO main.go); echo \"todo: $n\"", "echo \"lines: $(wc -l < go.mod)\"",
	"ls; echo \"exit=$?\"", "i=0; echo $((i + 1))", "x=ls; $x", "x=; echo ${x:-none}", "ls # a comment",
	"cat go.mod |\n  head -5", "ls \\\n  -la", "echo $HOME", "echo \"$USER\"", "[ -n \"$API_KEY\" ] && echo set", "[ \"$CI_X\" != true ] && ls", "awk '{print $1}' *.csv", "tail -n 2 *.log", "cat *", "wc -l *",
	"[[ -f go.mod ]] && echo yes",
	// Programs that run what they are given.
	"find . -name '*.go' -exec wc -l {} +", "find . -type f -exec grep -l TODO {} \\;", "find . -name '*.go' | xargs wc -l",
	"find . -name '*.go' -print0 | xargs -0 grep -n TODO", "git ls-files | grep '\\.go$' | xargs wc -l",
	"ls | xargs cat", "grep -rl TODO . | sort | xargs -n 1 head -1", "ls *.txt | xargs -I{} head -2 {}",
	// Small languages.
	"awk '$1 > 5 && $2 < 3 {print $0}' d", "awk 'NR>=10 && NR<=20' f", "awk -F'|' '{print $1 \" > \" $2}' f",
	"awk '/a|b/ {n++} END {print n/2}' f", "awk -v n=3 '$1 > n || $2 > n' f", "sed -E 's/(a|b)/[\\1]/g; /^$/d' f",
	"sed -n -e '1p' -e '$p' f", "sed -ne '/x/{p;q;}' f", "sed 's#/usr/#/opt/#' f", "sed '1,3!d' f", "sed s/w/e/ f",
	// This machine.
	"ps aux", "ps -ef", "ps -eo pid,comm,rss", "ps -p 1 -o comm=", "ps aux | sort -nrk 3 | head", "top -l 1 -n 5", "top -b -n 1", "lsof -nP -iTCP -sTCP:LISTEN",
	"sysctl -n hw.ncpu", "sysctl hw.memsize machdep.cpu", "system_profiler SPHardwareDataType", "diskutil list", "diskutil info /",
	"diskutil apfs list", "ipconfig getifaddr en0", "scutil --nwi", "pmset -g batt", "networksetup -listallhardwareports",
	"networksetup -getdnsservers Wi-Fi", "ifconfig", "ifconfig en0", "netstat -an", "ss -tlnp", "who", "w",
	"TZ=UTC date", "TZ=America/New_York date '+%H:%M'", "date -d tomorrow", "date -v+1d +%F", "date -r 0", "date -j -f %Y 2024 +%s",
	"/usr/bin/pgrep -x collo", "/bin/ls -la", "LC_ALL=C sort names.txt", "PAGER=cat git log -3", "NO_COLOR=1 ls",
	// Spellings that look like the ones refused below.
	"sort -k2 -t, data.csv", "sort -to names.txt", "sort -rn names.txt", "sort -T . names.txt", "tr -d ' ' < f",
	"cut -d/ -f2 f", "cut -d ':' -f 1 f", "git branch --list 'feature/*'", "git branch -vv", "git tag -l 'v1*' -n1", "git diff --stat",
	"go list -m all", "go list -f '{{.Dir}}' ./...", "stat -f %z go.mod",
}

func TestReadOnlyCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	for _, command := range readOnlyExamples {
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
			"uniq *", "uniq {a,b}", "uniq a -o", "uniq -- a b", "uniq -c a b", "xxd a -o", "xxd *", "for f in 'a b'; do uniq $f; done",
			"echo hi > out.txt", "cat a >> b", "ls &> listing", "sort -o out.txt in.txt", "sort --output=out in",
			"uniq in out", "xxd in out", "tree -o out.txt", "file -C -m magic", "sed -i 's/a/b/' f", "sed -i.bak s/a/b/ f",
			"sed 's/a/b/w out' f", "sed -n 'w out' f", "awk '{print > \"out\"}' f", "find . -delete",
			"find . -fprint out", "git diff --output=patch.diff", "go env -w GOFLAGS=-mod=mod",
			"tee out.txt", "touch x", "rm x", "mkdir d", "cp a b", "mv a b", "git commit -m x", "git checkout main",
			"git stash", "git branch new", "git branch -D old", "git tag v1", "git remote add o url",
			"git config --local user.name x", "npm install", "pip install x", "brew install x", "docker run x",
			"kubectl apply -f x.yaml", "kubectl delete pod x", "systemctl restart nginx", "crontab -e", "go build ./...",
			"go test ./...", "make", "cat <<EOF\nx\nEOF",
			"sort -ro out in", "sort -nuoout in", "sort --outp=out in", "sort --o out in", "tree -ao out", "file -bC", "git diff --outp=x",
			"git branch --list --del x", "git branch -l -D x", "git branch --edit-description", "git tag -l -d v1", "date --se=x", "date -us x", "date 010100002030",
			"hostname evil", "hostname -F f", "hostname -b x", "sed --in-pl s/a/b/ f", "sed -ni p f", "sed -Ei s/a/b/ f", "sed -n -i.bak p f",
			"sysctl kern.x=1", "sysctl -w kern.x=1", "sysctl -p f", "diskutil eraseDisk x y z", "pmset sleepnow", "pmset -a sleep 0", "scutil --set HostName x",
			"networksetup -setdnsservers Wi-Fi 1.1.1.1", "ifconfig en0 down", "ipconfig set en0 DHCP", "ss -K dst 1.1.1.1", "bat cache --clear", "crontab f",
			"for f in *; do rm $f; done", "if true; then rm x; fi", "if rm x; then ls; fi", "while true; do touch x; done", "(rm x)", "{ rm x; }",
			"ls $(rm x)", "echo \"$(rm x)\"", "x=$(rm x); ls", "echo $(echo $(rm x))", "for i in $(rm x); do ls; done", "ls; rm x", "ls\nrm x", "ls & rm x",
			"ls > $(echo out)", "f=out; ls > $f", "for f in a b; do echo x > $f; done", "[ -f x ] || rm x", "ls {a,-o}; tree {a,-o} b",
			"while read -r f; do rm \"$f\"; done < list", "case x in x) rm x;; esac", "until rm x; do ls; done", "echo $((x=1)) > out", "uv tree",
		},
		"runs another program": {
			"find . -exec rm {} ;", "find . -name x -ok cat {} ;", "fd -x rm", "rg --pre cat foo", "rg --pre=cat foo",
			"git -c core.pager=evil log", "git -c alias.x=!sh x", "git grep -Oless foo", "git grep --open-files-in-pager=sh x",
			"git diff --ext-diff", "sed 's/a/b/e' f", "awk 'BEGIN{system(\"id\")}'", "awk '{print | \"sh\"}' f",
			"awk -f prog.awk f", "sed -f script f", "sort --compress-program=sh f", "bat --pager=sh f",
			"xargs rm", "sudo ls", "env ls", "./ls", "bin/git status", "python3 script.py",
			"python3 -c 'print(1)'", "node -v extra", "sh -c ls", "bash script.sh", "PAGER=sh git log",
			"GIT_EXTERNAL_DIFF=sh git diff", "FOO=1 ls", "$CMD", "nice rm x",
			"timeout 5 rm x", "command rm x",
			// Spellings of a flag that runs something.
			"fd -Hx rm", "fd --exec=rm", "ag --pager ./evil foo", "rg --hostname-bin=./evil foo", "git diff --ext",
			"git grep -nO foo", "go list -export -toolexec ./evil ./...", "go list --toolexec=./evil ./...", "go list -mod=mod ./...", "sort --comp=sh f",
			// Setting what a later command runs or loads.
			"printf -v PATH %s ./bin; ls", "PATH=./bin; ls", "PATH=./bin ls", "PATH=./bin:$PATH; ls", "for PATH in ./bin; do ls; done",
			"read PATH; ls", "IFS=x; ls", "LD_PRELOAD=./x.so ls", "BASH_ENV=x; ls", "export X=1; ls", "GIT_DIR=evil; git status",
			"HOME=. ; git status", "GIT_PAGER=./evil git log", "x=rm; $x f", "x=./ls; $x", "alias ls=rm; ls", "ls() { rm x; }; ls",
			// A file name that turns out to be a flag.
			"sort *", "sort $(ls)", "awk *", "jq *", "ps *", "date *", "hostname *", "sed -n 1p *", "for f in *; do sort $f; done", "rg foo *", "find * -name x", "git log *", "ls | xargs sort",
			// Search-and-run.
			"find . -execdir cat {} +", "find . -exec sh -c 'cat {}' \\;", "find . -exec {} \\;", "find . -exec cat", "find . -exec sort -o {} x \\;",
			"find . -exec uniq {} +", "find . | xargs rm", "find . | xargs", "find . | xargs sh", "find . | xargs -a f cat", "cat list | xargs cat", "xargs cat",
			"echo /etc/passwd | xargs cat", "find . -type f | xargs uniq", "find . | xargs find",
			"awk 'BEGIN{\"id\" | getline x; print x}'", "awk '{print > $1}' f", "awk '{print $1, $2 > \"/tmp/x\"}' f", "awk '{printf(\"%s\", $1) >> \"o\"}' f",
			"awk '{ print $1 / 2 > \"x\" }' f", "awk -vx=1 -fprog f", "awk -v x=1 -f prog f", "awk -i inplace '{print}' f", "awk -E prog f", "awk '@load \"filefuncs\"; {print}' f",
			"sed '1e id' f", "sed '1!e id' f", "sed 's/a/b/;e id' f", "sed 'r /etc/passwd' f", "sed '1{e id\n}' f", "sed 's/a/b/ge' f", "sed -n '/x/w out' f",
			"sed 'y/a/b/;w out' f", "sed -nf prog f", "sed --file=prog f", "sed '$!{w x\n}' f", "sed 's,a,b,w out' f",
		},
		"reads the environment or secrets": {
			"env", "printenv", "printenv HOME", "set", "export", "echo $AWS_SECRET_ACCESS_KEY", "cat < \"$API_TOKEN_X\"", "[ \"$API_TOKEN_X\" -eq 1 ]", "test -f $API_TOKEN_X a b", "[ $API_TOKEN_X = 1 ]", "[ -n \"$API_TOKEN_X\" -a x ]", "[ -n \"$API_TOKEN_X\"",
			"echo \"key: ${API_KEY}\"", "printf %s $TOKEN", "ps eww", "ps auxe", "ps -E", "ps -axE", "ps axeo env", "jq -n env",
			"for v in $AWS_SECRET_ACCESS_KEY; do echo $v; done", "x=$API_TOKEN_X; echo $x", "echo ${API_TOKEN_X:-none}", "echo ${#API_TOKEN_X}", "echo ${API_TOKEN_X%x}",
			"set -a; ls", "set -x; ls", "set -o", "declare -p", "local", "read -p \"$API_TOKEN_X\" y", "basename $API_TOKEN_X", "cat <<< $API_TOKEN_X",
			"grep -c $API_TOKEN_X f", "awk -v x=$API_TOKEN_X 'BEGIN{print x}'", "launchctl print system", "launchctl getenv X", "systemctl show-environment", "jq '$ENV.HOME' x",
			"awk 'BEGIN{print ENVIRON[\"HOME\"]}'", "docker inspect web", "docker logs web", "kubectl get secrets",
			"kubectl get secret db -o yaml", "kubectl config view --raw", "kubectl config view", "git config --list",
			"git config --get user.email", "git config --global --list", "history",
		},
		"reaches outside the workspace": {
			"cat /etc/passwd", "ls /", "ls ~", "ls ~/Documents", "cat ../secret", "cat a/../../b", "ls ..",
			"cat $HOME/.netrc", "cat ${HOME}/x", "cd && cat notes.txt", "cd - && cat x", "cd ~ && cat x", "cd; ls", "cd sub && cat ../../x",
			"d=/etc; ls $d", "d=..; ls $d", "for d in . ..; do ls $d; done", "for f in /etc/passwd; do cat $f; done", "cat a{,/../../../x}",
			"d=.; for i in 1 2 3; do d=$d/..; ls $d; done", "cd ..; ls", "cd sub; cat ../../x", "while true; do cd ..; ls; done", "x=/etc/passwd; cat < $x", "cat ${x:-/etc/passwd}",
			"awk 'BEGIN{ARGV[1]=\"/etc/passwd\";ARGC=2} {print}' x", "awk 'BEGIN{while((getline l < \"/etc/passwd\")>0) print l}'", "awk -v ARGV=1 1 f",
			"find .. -exec cat {} +", "find /etc -name hosts | xargs cat", "ls .. | xargs cat", "find . -exec cat {} /etc/passwd \\;", "cat \"$FILE\"", "grep -r foo /var/log", "grep -f /etc/passwd x",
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
			"kubectl get pods", "kubectl describe pod web", "echo \"$(kubectl get pods)\"", "for i in $(git ls-remote); do ls; done",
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
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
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
		if got := AnalyzeInWorkspace(command, t.TempDir()).ReadOnly; got != want {
			t.Errorf("%q: ReadOnly = %v, want %v", command, got, want)
		}
	}
}

// TestReadOnlyOutsideTheWorkspace covers the second answer: a command that
// only reads, and names a path outside the workspace. A session that may read
// outside its workspace runs these without asking.
func TestReadOnlyOutsideTheWorkspace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	t.Setenv("HOME", "/srv/dev")
	outside := []string{
		"cat /etc/hosts", "ls ~", "ls -la ~/Downloads", "head -n 5 ~/Downloads/report.csv",
		"wc -l ../other/notes.txt", "grep -rn error /var/log/app", "ls ~/Downloads/*.csv",
		"du -sh ~/*", "find ~ -name '*.pdf'", "stat ~/.ssh", "ls ~/.ssh", "cat ~/.ssh/config",
		"cat ~/.aws/config", "sed -n '1,20p' /etc/ssh/sshd_config", "tail -100 /var/log/system.log",
		"cat /etc/hosts | grep local", "ls ~/Documents && cat go.mod", "awk '{print $1}' ~/data.txt",
		"diff ~/a.txt b.txt", "jq '.name' ~/proj/package.json", "tree -L 2 ~/proj", "file /usr/bin/python3",
		"cat $HOME/notes.txt", "cat \"${HOME}/notes.txt\"", "wc -l < /etc/hosts", "cd /srv/data && ls", "cd /srv/data && head -3 *.csv",
		"cd ~/Downloads; for f in *.csv; do wc -l \"$f\"; done", "for d in ~/a ~/b; do du -sh \"$d\"; done", "find ~/proj -name '*.go' | xargs wc -l",
		"f=~/data.txt; head \"$f\"", "[ -d ~/proj ] && ls ~/proj", "cd && ls", "cd ~ && ls Documents", "cd .. && ls",
	}
	for _, command := range outside {
		analysis := AnalyzeInWorkspace(command, "/srv/dev/work")
		if analysis.ReadOnly {
			t.Errorf("%q names a path outside the workspace and must not be plain ReadOnly", command)
		}
		if !analysis.ReadOnlyOutside {
			t.Errorf("%q should be read-only outside the workspace", command)
		}
	}
	// Inside the workspace the first answer applies, never both.
	for _, command := range []string{"ls", "cat go.mod", "grep -rn TODO ."} {
		analysis := AnalyzeInWorkspace(command, "/srv/dev/work")
		if !analysis.ReadOnly || analysis.ReadOnlyOutside {
			t.Errorf("%q: ReadOnly=%v ReadOnlyOutside=%v, want true/false", command, analysis.ReadOnly, analysis.ReadOnlyOutside)
		}
	}
	refused := []string{
		// Credential stores, by name.
		"cat ~/.ssh/id_ed25519", "cat ~/.aws/credentials", "head ~/proj/.env", "cat /srv/app/server.key",
		"grep token ~/.netrc", "cat --show-all ~/.npmrc",
		// A path the credential analysis cannot see.
		"grep -f ~/.aws/credentials x", "grep --file=/srv/dev/.netrc x", "cat ~/.a*/cred*", "cat ~/*/.env",
		"cat ~/.ss?/id_rsa", "cat ~bob/notes.txt", "cat ${DIR}/x",
		// A directory that holds a store, read by something that prints contents.
		"grep -r secret ~", "rg password /", "grep -r key ~/.ssh", "grep -rn token ~/.config",
		"rg aws ~/.aws", "grep -r x /srv", "cat ~/.config/gcloud/*",
		// Programs reach does not apply to.
		"git -C ~/proj status", "git -C /srv/repo log", "cd ~/.ssh && cat id_rsa", "cd ~/proj && git status", "cd ~/proj && go list ./...",
		"cd ~ && cat .netrc", "cd ~ && grep -r token .", "cd ~ && rg token", "cd ~ && grep -r token", "cd ~; for f in .n*; do cat $f; done", "cd ~/.aws && cat *",
		"find ~ -name '*rsa*' | xargs cat", "find ~ -exec cat {} +", "cd ~ && find . -type f -exec cat {} +", "f=~/.netrc; cat $f", "d=.ssh; cat ~/$d/id_rsa",
		"for f in ~/.netrc x; do cat $f; done", "cat < ~/.netrc", "echo $(cat ~/.netrc)", "cd ~ && ls | xargs cat",
		"go list -C /srv/x ./...",
		// Not read-only to begin with.
		"cp /etc/hosts .", "cat /etc/hosts > hosts.txt", "find ~ -name x -delete", "sed -i s/a/b/ /etc/hosts",
		"curl file:///etc/hosts", "python3 -c 'print(open(\"/etc/hosts\").read())'", "sort -o /tmp/x ~/a.txt",
	}
	for _, command := range refused {
		analysis := AnalyzeInWorkspace(command, "/srv/dev/work")
		if analysis.ReadOnly || analysis.ReadOnlyOutside {
			t.Errorf("%q must not be read-only (ReadOnly=%v ReadOnlyOutside=%v)", command, analysis.ReadOnly, analysis.ReadOnlyOutside)
		}
	}
}

// An absolute path is how a model usually names a file. One that leads back
// into the workspace is inside it, whichever way it is spelled.
func TestAbsolutePathsInsideTheWorkspaceAreInside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	workspace := filepath.Join(home, "work")
	elsewhere := filepath.Join(home, "elsewhere")
	for _, folder := range []string{filepath.Join(workspace, "sub"), elsewhere} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(home, "link")
	if err := os.Symlink(workspace, link); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(workspace, "out")
	if err := os.Symlink(elsewhere, out); err != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]bool{
		"cd " + workspace + " && ls -la":                              true,
		"cat " + workspace + "/go.mod":                                true,
		"cd " + workspace + "/sub && cat ../go.mod":                   true,
		"cd " + link + " && git status":                               true,
		"grep -rn TODO " + workspace:                                  true,
		"ls ~/work/sub":                                               true,
		"cd sub && cd .. && ls":                                       true,
		"cat " + workspace + "/../elsewhere/x":                        false,
		"cd " + workspace + "/.. && ls":                               false,
		"cd " + elsewhere + " && ls":                                  false,
		"cd out/.. && ls":                                             false,
		"cat out/../x":                                                false,
		"cat " + workspace + "x/go.mod":                               false,
		"cd " + workspace + " && rm x":                                false,
		"for d in sub ../elsewhere; do ls " + workspace + "/$d; done": false,
	} {
		if got := AnalyzeInWorkspace(command, workspace).ReadOnly; got != want {
			t.Errorf("%q: ReadOnly = %v, want %v", command, got, want)
		}
	}
}

// A command proven to only read has been understood, so the notes about what
// the general analysis could not follow are gone, and what it runs is listed.
func TestProvenCommandsAreReportedAsUnderstood(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	a := AnalyzeInWorkspace("for f in *.csv; do echo \"$f: $(wc -l < \"$f\")\"; done", t.TempDir())
	if !a.ReadOnly || !a.Inspectable || len(a.Reasons) > 0 {
		t.Fatalf("ReadOnly=%v Inspectable=%v Reasons=%v", a.ReadOnly, a.Inspectable, a.Reasons)
	}
	for _, program := range []string{"echo", "wc"} {
		if !contains(a.Executables, program) {
			t.Errorf("Executables = %v, want %s in it", a.Executables, program)
		}
	}
	a = AnalyzeInWorkspace("echo \"$(git log -1)\"", t.TempDir())
	if !a.ReadOnly || !contains(a.Operations, "git log") {
		t.Errorf("ReadOnly=%v Operations=%v, want git log in it", a.ReadOnly, a.Operations)
	}
	// A credential inside the workspace is still pointed out, wherever the
	// name comes from. The permission layer asks about those.
	for _, command := range []string{"cat .env", "for f in .env; do cat $f; done", "echo \"$(cat .env)\"", "f=.env; cat < $f", "cd sub && cat ../.env"} {
		if a := AnalyzeInWorkspace(command, t.TempDir()); len(a.CredentialTargets) == 0 {
			t.Errorf("%q: no credential target reported", command)
		}
	}
}
