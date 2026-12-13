package permission

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The classifier's contract is asymmetry: a false negative (a safe command
// not classified) costs one prompt; a false positive (a mutating command
// classified read-only) is a new hole. The tables below pin both sides —
// the true list proves the fast path is real, the false list proves every
// mutation route stays out.

func TestIsReadOnlyBashCommand_True(t *testing.T) {
	readOnly := []string{
		// plain inspection
		"ls", "ls -la /tmp", "pwd", "echo hi", "printf '%s\\n' x", "date",
		"cat foo.txt", "head -5 x", "tail -n 20 y", "wc -l z", "stat x",
		"file x", "du -sh .", "df -h", "tree -L 1", "readlink x", "realpath x",
		"basename /a/b", "dirname /a/b", "nl x", "tac x", "rev x", "od x",
		"xxd x", "strings x", "cmp x y", "diff a.txt b.txt", "uniq x",
		"cut -d: -f1 /etc/passwd", "tr 'a' 'b'", "comm a b", "join a b",
		"column x", "fmt x", "md5sum x", "sha256sum x", "cksum x",
		// search
		"grep -r TODO .", "rg pattern src", "ag TODO", "fd pattern",
		"zgrep foo x.gz", "zcat x.gz", "pgrep a1",
		// find without action flags
		"find . -name '*.go'", "find /tmp -type f -newer x", "find . -size +1M",
		// sed/sort/curl without write flags
		"sed 's/a/b/' file.txt", "sed -n '1,5p' file.txt",
		"sort data.csv", "sort -k2 -r data.csv",
		"curl -sL https://example.com", "curl --head https://example.com",
		"curl -s https://example.com", "curl -sS -k https://example.com",
		// system inspection
		"ps aux", "lsof -i", "ss -tlnp", "netstat -an", "free -h", "uptime",
		"vmstat 1 2", "uname -a", "hostname", "whoami", "id", "groups",
		"cal", "nproc", "arch", "last", "w", "users", "lastlog",
		"ping -c 1 example.com", "traceroute example.com", "dig example.com",
		"nslookup example.com",
		"which go", "type ls", "whereis python", "locate x",
		"test -f x", "[ -d y ]", "expr 1 + 1", "seq 1 5", "true", "false",
		"sleep 0.1", "yes",
		// conditionally read-only programs, safe flags only
		"dmesg --level=err", "journalctl -n 20", "journalctl -u a1 --since today",
		"ip addr show", "ip route get 1.2.3.4", "ip -s link",
		"systemctl status a1", "systemctl is-active nginx", "systemctl --user status",
		"timeout 5 ls", "timeout -s KILL 10 cat x", "timeout 1m git status",
		// wrappers
		"command ls", "time ls", "nice -n 5 ls", "nice ls", "env ls",
		"env FOO=1 ls", "env FOO=bar", "FOO=1 ls", "FOO=bar pwd",
		// cd is shell state, not mutation
		"cd /tmp", "cd ..",
		// git: unconditionally read-only subcommands
		"git status", "git diff", "git diff HEAD~1 --stat", "git log --oneline -5",
		"git show abc123", "git rev-parse HEAD", "git describe --tags",
		"git ls-files", "git ls-tree HEAD", "git ls-remote origin", "git grep TODO",
		"git shortlog -sn", "git blame x", "git annotate x", "git merge-base a b",
		"git name-rev HEAD", "git diff-tree HEAD", "git diff-index HEAD",
		"git fsck", "git version", "git help log", "git reflog", "git whatchanged",
		// git: conditional subcommands, read shape
		"git branch", "git branch -a", "git branch -vv", "git branch --show-current",
		"git branch --format=%(refname)",
		"git config --list", "git config --get x", "git config --global --list",
		"git config user.name", "git config -l",
		"git remote -v", "git remote get-url origin", "git remote show origin",
		"git tag", "git tag -l", "git stash list", "git stash show",
		"git bisect log", "git bisect visual", "git worktree list",
		"git submodule status",
		// git global options before the subcommand
		"git -C /tmp status", "git -c user.email=x log", "git --no-pager diff",
		"git --version", "git --exec-path",
		// redirects to /dev/null are discarded output
		"ls 2>/dev/null", "ls >/dev/null", "grep x y 2>>/dev/null",
		// chains: every segment read-only, worst verdict wins
		"git status && ls -la", "grep -r x . | head -5", "cat x | wc -l",
		"find . -name '*.go' | grep TODO | head -1",
		"git log --oneline | wc -l && du -sh .",
		// quoted substitutions are literal text
		"echo '$(ls)'", "echo '`whoami`'",
	}
	for _, cmd := range readOnly {
		t.Run(cmd, func(t *testing.T) {
			assert.True(t, isReadOnlyBashCommand(cmd), "must classify read-only")
		})
	}
}

func TestIsReadOnlyBashCommand_False(t *testing.T) {
	notReadOnly := []string{
		// empty / degenerate
		"", "   ", ";", "&&",
		// file mutation
		"rm x", "rm -rf /tmp/x", "mv a b", "cp a b", "touch x", "mkdir x",
		"chmod 777 x", "chown x y", "ln -s a b", "truncate -s 0 x",
		"dd if=/dev/zero of=x bs=1M count=1",
		// redirects and substitution
		"echo x > f", "echo x >> f", "cat x > y", "ls > /dev/nullx",
		"$(whoami)", "`whoami`", "FOO=$(ls)",
		// double-quoted substitution — the hole hasBashControlSyntax misses
		`echo "$(rm -rf /)"`, `echo "$(whoami)"`, "echo `${X}`",
		// chains with one mutating segment
		"ls && rm x", "ls | sh", "cat x | grep y && mv x z", "cd /tmp && rm x",
		// interpreters and runners
		"python -c 'x'", "python3 script.py", "node -e 'x'", "perl -e 'x'",
		"ruby -e 'x'", "bash -c 'x'", "sh x.sh", "make", "make build",
		"cmake .", "npm install", "xargs rm", "xargs ls", "parallel ls",
		"watch ls", "nohup x", "eval x", "source x", ". x",
		// env/aliases
		"export FOO=1", "unset FOO", "alias x=y",
		// signals and processes
		"kill 123", "pkill x", "killall x",
		// write-flag variants of the conditionally-read-only programs
		"sort -o out in", "sort --output=out in",
		"sed -i 's/a/b/' f", "sed --in-place 's/a/b/' f", "sed -i.bak 's/a/b/' f",
		"find . -delete", "find . -exec rm {} +", "find . -ok rm {} +",
		"find . -fls list", "find . -fprint out",
		"curl -o x url", "curl -O url", "curl -d 'a=b' url", "curl -X POST url",
		"curl -H 'X: y' url", "curl -c cookies url", "wget url",
		"dmesg -c", "dmesg --clear",
		"journalctl --flush", "journalctl --rotate", "journalctl --vacuum-size=100M",
		"ip addr add 1.2.3.4/24 dev eth0", "ip link set eth0 up",
		"ip route add default via 1.2.3.4",
		"systemctl restart a1", "systemctl stop nginx", "systemctl enable x",
		"systemctl start a1", "systemctl daemon-reload",
		// timeout without a duration, or with a mutating inner command
		"timeout rm x", "timeout", "timeout 5 rm x",
		// nice/env edge shapes
		"nice", "nice -n", "env -i ls",
		// git: every mutation route
		"git commit -m x", "git push", "git pull", "git fetch", "git checkout x",
		"git switch x", "git reset --hard", "git clean -fd", "git rebase x",
		"git merge x", "git apply patch", "git am patch", "git rm x", "git mv a b",
		"git add x", "git gc", "git prune", "git repack", "git update-ref x y",
		"git hash-object -w x", "git clone url", "git init", "git archive HEAD",
		"git notes add -m x", "git stash push", "git stash drop", "git stash clear",
		"git reflog expire --expire=now", "git reflog delete", "git bisect start",
		"git worktree add /tmp/w", "git submodule update",
		"git branch -D x", "git branch newbranch", "git branch --unset-upstream x",
		"git branch -m old new",
		"git config user.name x", "git config --add x y", "git config --unset x",
		"git config --global user.name x",
		"git remote add origin url", "git remote set-url origin url",
		"git tag v1", "git tag -d v1",
		"git -x status", "git log --output=x",
		// unknown programs and flags
		"weird-tool --flag", "deploy --prod", "FOO", "x",
		// tar/gzip/rsync/docker/gh: write modes, excluded wholesale
		"tar -cf a.tar b", "tar -xf a.tar", "gzip x", "rsync a b", "docker ps",
		"docker run x", "kubectl get pods", "gh pr list",
	}
	for _, cmd := range notReadOnly {
		t.Run(cmd, func(t *testing.T) {
			assert.False(t, isReadOnlyBashCommand(cmd), "must NOT classify read-only")
		})
	}
}

func TestIsReadOnlyBashCommand_Helpers(t *testing.T) {
	// The substitution scan must see inside double quotes and ignore single.
	assert.True(t, hasDangerousSubstitution(`echo "$(rm -rf /)"`))
	assert.True(t, hasDangerousSubstitution("echo `id`"))
	assert.True(t, hasDangerousSubstitution("echo ${X}"))
	assert.False(t, hasDangerousSubstitution("echo '$(ls)'"))
	assert.False(t, hasDangerousSubstitution("echo 'a $b'"))
	assert.False(t, hasDangerousSubstitution("echo plain"))

	// Durations.
	assert.True(t, isDuration("5"))
	assert.True(t, isDuration("1.5s"))
	assert.True(t, isDuration("10ms"))
	assert.True(t, isDuration("2m"))
	assert.True(t, isDuration("1h"))
	assert.False(t, isDuration(""))
	assert.False(t, isDuration("s"))
	assert.False(t, isDuration("5x"))
	assert.False(t, isDuration("-1"))

	// Env assignments.
	assert.True(t, isEnvAssignment("FOO=1"))
	assert.True(t, isEnvAssignment("_X="))
	assert.False(t, isEnvAssignment("1FOO=x"))
	assert.False(t, isEnvAssignment("FOO"))
	assert.False(t, isEnvAssignment(""))
}
