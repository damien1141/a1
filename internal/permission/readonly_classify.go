package permission

import (
	"regexp"
	"strings"
)

// Semantic read-only bash classifier — the deterministic allow path beside
// the deny list and the regex allowlist.
//
// The allowlist knows a fixed set of command prefixes; everything else
// falls into the ambiguity zone, where the policy default (often Ask) or a
// JEV round trip decides. But a large class of commands that match neither
// list can only read: grep, find, du, git log, a pipe of two of them. This
// classifier answers them without a prompt and without a model call.
//
// The contract mirrors the risk classifier's, inverted:
//
//   - Conservative by construction. Any doubt — an unknown program, a flag
//     that might write, a wrapper whose inner command is unclear — is
//     "not read-only", and the command proceeds exactly as it would have
//     without this file. A false negative costs one prompt; a false
//     positive would be a new hole.
//   - The deny list always wins: this runs after it.
//   - A stated BashDefault=Deny wins too (the containment branch makes the
//     same call: the operator said no, semantics do not overrule).
//   - Never overrides containment or the mode folds.
//
// Line endings, quoting, and wrappers: segments are split exactly as the
// allowlist splits them (splitBashSegments), and each must be a simple
// command (hasBashControlSyntax) — plus the stricter substitution check
// below, because hasBashControlSyntax's quote handling misses $( and
// backticks INSIDE double quotes, where command substitution is real.

// devNullRedirectRe matches FD redirects to /dev/null ("2> /dev/null",
// ">> /dev/null"). hasBashControlSyntax already treats these as simple (the
// output is discarded, nothing is mutated); the classifier strips them
// before token analysis so a trailing "2>/dev/null" never parses as a flag.
var devNullRedirectRe = regexp.MustCompile(`[0-9]?\s*>>?\s*/dev/null\b`)

// isReadOnlyBashCommand reports whether a bash command can only read: every
// top-level segment is a simple command with no dangerous substitution, and
// each is classified read-only on its own semantics. The worst verdict wins,
// exactly like the allowlist's chain logic.
func isReadOnlyBashCommand(cmd string) bool {
	segs := splitBashSegments(cmd)
	if len(segs) == 0 {
		return false
	}
	for _, seg := range segs {
		if hasBashControlSyntax(seg) || hasDangerousSubstitution(seg) {
			return false
		}
		if !isReadOnlySimpleCommand(seg, 0) {
			return false
		}
	}
	return true
}

// hasDangerousSubstitution reports whether seg contains $(, ${, or a
// backtick outside single quotes — including inside double quotes, where
// command substitution is real but hasBashControlSyntax's quote handling
// does not see it. echo "$(rm -rf /)" must never classify read-only.
func hasDangerousSubstitution(seg string) bool {
	inSingle, inDouble, escaped := false, false, false
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		switch {
		case escaped:
			escaped = false
		case c == '\\' && !inSingle:
			escaped = true
		case c == '\'' && !inDouble:
			inSingle = !inSingle
		case c == '"' && !inSingle:
			inDouble = !inDouble
		case inSingle:
			// Single quotes swallow everything; $ and ` inside are literal.
		case c == '`':
			return true
		case c == '$' && i+1 < len(seg) && (seg[i+1] == '(' || seg[i+1] == '{'):
			return true
		}
	}
	return false
}

// isReadOnlySimpleCommand classifies one segment (quotes resolved). depth
// bounds wrapper recursion (command/time/nice/env/timeout).
func isReadOnlySimpleCommand(seg string, depth int) bool {
	stripped := devNullRedirectRe.ReplaceAllString(seg, " ")
	// A redirect that survived the /dev/null strip is a real one. The allow
	// list's devnull check is a prefix match ("/dev/nullx" passes it), so
	// re-check strictly here: anything still carrying ">" writes a file.
	if strings.Contains(stripped, ">") {
		return false
	}
	toks := tokenizeBashArgs(stripped)
	// Env assignment prefixes are harmless: FOO=1 ls ... is ls.
	for len(toks) > 0 && isEnvAssignment(toks[0]) {
		toks = toks[1:]
	}
	return isReadOnlyTokens(toks, depth)
}

// isReadOnlyTokens classifies a resolved token list.
func isReadOnlyTokens(toks []string, depth int) bool {
	if len(toks) == 0 || depth > 3 {
		return false
	}
	prog, rest := toks[0], toks[1:]
	switch prog {
	case "command", "time":
		return isReadOnlyTokens(rest, depth+1)
	case "nice":
		stripped := stripNiceArgs(rest)
		if stripped == nil {
			return false
		}
		return isReadOnlyTokens(stripped, depth+1)
	case "env":
		for len(rest) > 0 && isEnvAssignment(rest[0]) {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			// env with only VAR=VAL assignments: prints the environment,
			// mutates nothing.
			return true
		}
		return isReadOnlyTokens(rest, depth+1)
	case "timeout":
		return isReadOnlyTimeout(rest, depth)
	case "cd":
		return true
	case "git":
		return isReadOnlyGit(rest)
	case "find":
		return !hasFindWriteFlags(rest)
	case "sed":
		return !hasSedInPlaceFlags(rest)
	case "sort":
		return !hasSortOutputFlags(rest)
	case "curl":
		return isReadOnlyCurl(rest)
	case "dmesg":
		return !hasDmesgClearFlags(rest)
	case "journalctl":
		return !hasJournalctlWriteFlags(rest)
	case "ip":
		return !hasIPMutationWords(rest)
	case "systemctl":
		return isReadOnlySystemctl(rest)
	}
	return readOnlyPrograms[prog]
}

// readOnlyPrograms are programs that cannot mutate anything regardless of
// arguments: they read, compute, or print, and every flag shapes output.
// Interpreters (sh/python/node/…), anything that runs other commands
// (xargs/watch/parallel/make), and anything with a write mode (tar/gzip/
// rsync/docker/gh/…) are deliberately absent — the list is an allowlist of
// its own, and absence means "not classified read-only".
var readOnlyPrograms = map[string]bool{
	"ls": true, "pwd": true, "echo": true, "printf": true, "date": true,
	"uname": true, "hostname": true, "whoami": true, "id": true, "arch": true,
	"nproc": true, "uptime": true, "groups": true, "cal": true, "seq": true,
	"yes": true, "true": true, "false": true, "sleep": true,
	"basename": true, "dirname": true, "realpath": true, "readlink": true,
	"tree": true, "du": true, "df": true, "stat": true, "file": true,
	"wc": true, "head": true, "tail": true, "cat": true, "tac": true,
	"rev": true, "nl": true, "od": true, "xxd": true, "strings": true,
	"cmp": true, "diff": true, "uniq": true, "cut": true, "tr": true,
	"comm": true, "join": true, "column": true, "fmt": true,
	"md5sum": true, "sha1sum": true, "sha256sum": true, "sha384sum": true,
	"sha512sum": true, "b2sum": true, "cksum": true,
	"which": true, "type": true, "whereis": true, "locate": true,
	"ps": true, "free": true, "vmstat": true, "iostat": true, "mpstat": true,
	"pidstat": true, "sar": true, "lsof": true, "netstat": true, "ss": true,
	"last": true, "w": true, "users": true, "lastlog": true,
	"dig": true, "nslookup": true, "host": true, "ping": true,
	"traceroute": true,
	"grep":       true, "rg": true, "ag": true, "fd": true, "zgrep": true,
	"zcat": true, "pgrep": true,
	"test": true, "[": true, "expr": true, "bc": true,
}

// tokenizeBashArgs splits a segment on unquoted whitespace, resolving quotes
// (the resolved token is what flag analysis must see: a quoted sed script is
// one token, and a quoted "-e" is not a flag).
func tokenizeBashArgs(s string) []string {
	var toks []string
	var cur strings.Builder
	inTok := false
	inSingle, inDouble, escaped := false, false, false
	flush := func() {
		if inTok {
			toks = append(toks, cur.String())
		}
		cur.Reset()
		inTok = false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case escaped:
			cur.WriteByte(c)
			escaped = false
			inTok = true
		case c == '\\' && !inSingle:
			escaped = true
			inTok = true
		case c == '\'' && !inDouble:
			inSingle = !inSingle
			inTok = true
		case c == '"' && !inSingle:
			inDouble = !inDouble
			inTok = true
		case inSingle || inDouble:
			cur.WriteByte(c)
			inTok = true
		case c == ' ' || c == '\t':
			flush()
		default:
			cur.WriteByte(c)
			inTok = true
		}
	}
	flush()
	return toks
}

func isEnvAssignment(tok string) bool {
	if tok == "" {
		return false
	}
	if !((tok[0] >= 'a' && tok[0] <= 'z') || (tok[0] >= 'A' && tok[0] <= 'Z') || tok[0] == '_') {
		return false
	}
	for i := 1; i < len(tok); i++ {
		c := tok[i]
		switch {
		case c == '=':
			return true
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_':
			continue
		default:
			return false
		}
	}
	return false
}

// stripNiceArgs removes nice's priority flags, returning nil when an
// unrecognized flag appears (the command then classifies as not read-only).
func stripNiceArgs(args []string) []string {
	for {
		if len(args) == 0 {
			return nil
		}
		switch {
		case args[0] == "-n" || args[0] == "--adjustment":
			if len(args) < 2 {
				return nil
			}
			args = args[2:]
		case strings.HasPrefix(args[0], "--adjustment="):
			args = args[1:]
		case len(args[0]) > 2 && args[0][0] == '-' && args[0][1] != '-' && isAllDigits(args[0][1:]):
			args = args[1:] // legacy nice -<adjustment>
		default:
			return args
		}
	}
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isReadOnlyTimeout classifies "timeout [-s SIG] [-k DUR] <DURATION> cmd…".
func isReadOnlyTimeout(args []string, depth int) bool {
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		if (args[i] == "-s" || args[i] == "--signal" || args[i] == "-k" || args[i] == "--kill-after") && i+1 < len(args) {
			i += 2
		} else {
			i++
		}
		if i > 6 {
			return false
		}
	}
	if i >= len(args) || !isDuration(args[i]) {
		return false
	}
	return isReadOnlyTokens(args[i+1:], depth+1)
}

// isDuration reports whether s is a GNU timeout duration: a number with an
// optional ms/s/m/h/d suffix (bare number = seconds).
func isDuration(s string) bool {
	i := 0
	for i < len(s) && (s[i] == '.' || (s[i] >= '0' && s[i] <= '9')) {
		i++
	}
	num, suffix := s[:i], s[i:]
	if num == "" || num == "." {
		return false
	}
	switch suffix {
	case "", "ms", "s", "m", "h", "d":
		return true
	}
	return false
}

// --- git ---------------------------------------------------------------

// gitReadOnlySubs are git subcommands that are read-only regardless of
// flags. Everything else is either conditional below or not read-only.
var gitReadOnlySubs = map[string]bool{
	"status": true, "diff": true, "log": true, "show": true, "rev-parse": true,
	"describe": true, "shortlog": true, "blame": true, "annotate": true,
	"whatchanged": true, "grep": true, "ls-files": true, "ls-tree": true,
	"ls-remote": true, "diff-tree": true, "diff-index": true, "merge-base": true,
	"name-rev": true, "version": true, "help": true, "fsck": true,
}

func isReadOnlyGit(args []string) bool {
	// Skip global options before the subcommand. -C/-c take a separate
	// value; the --git-dir/--work-tree/--namespace forms take =value.
	for len(args) > 0 {
		a := args[0]
		if !strings.HasPrefix(a, "-") {
			break
		}
		switch {
		case a == "--version" || a == "-h" || a == "--help" || a == "--exec-path" ||
			a == "--html-path" || a == "--man-path" || a == "--info-path":
			return true // prints and exits
		case a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace":
			if len(args) < 2 {
				return false
			}
			args = args[2:]
		case strings.HasPrefix(a, "--git-dir=") || strings.HasPrefix(a, "--work-tree=") ||
			strings.HasPrefix(a, "--namespace="):
			args = args[1:]
		case a == "--no-pager" || a == "--paginate" || a == "-p":
			args = args[1:]
		default:
			return false // unknown global option: conservative
		}
	}
	if len(args) == 0 {
		return false
	}
	sub, rest := args[0], args[1:]
	if gitReadOnlySubs[sub] {
		// --output=<file> is the one write flag these subcommands share
		// (diff/log/show/grep family): it redirects the report to a file.
		for _, a := range rest {
			if a == "--output" || strings.HasPrefix(a, "--output=") {
				return false
			}
		}
		return true
	}
	switch sub {
	case "branch":
		return isReadOnlyGitBranch(rest)
	case "config":
		return isReadOnlyGitConfig(rest)
	case "remote":
		return len(rest) > 0 && (rest[0] == "-v" || rest[0] == "--verbose" ||
			rest[0] == "get-url" || rest[0] == "show")
	case "tag":
		return len(rest) == 0 || rest[0] == "-l" || rest[0] == "--list"
	case "stash":
		return len(rest) > 0 && (rest[0] == "list" || rest[0] == "show")
	case "reflog":
		return len(rest) == 0 || (rest[0] != "expire" && rest[0] != "delete")
	case "bisect":
		return len(rest) > 0 && (rest[0] == "log" || rest[0] == "visual")
	case "worktree":
		return len(rest) > 0 && rest[0] == "list"
	case "submodule":
		return len(rest) > 0 && rest[0] == "status"
	}
	return false
}

// gitBranchSafeFlags are the branch flags that only list or inspect. Any
// positional argument (a branch name to create/rename/delete) or any other
// flag disqualifies — "git branch -D x" and "git branch newbranch" must not
// classify read-only even though bare "git branch" lists.
var gitBranchSafeFlags = map[string]bool{
	"-a": true, "-l": true, "-r": true, "-v": true, "-vv": true, "-V": true,
	"--all": true, "--list": true, "--remotes": true, "--verbose": true,
	"--show-current": true,
}

func isReadOnlyGitBranch(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "--format=") {
			continue
		}
		if !gitBranchSafeFlags[a] {
			return false
		}
	}
	return true
}

// isReadOnlyGitConfig: write flags kill it; --get/--list/-l are read
// queries; with no read flag, exactly one positional is a key lookup
// ("git config user.name") — two or more would be a set.
func isReadOnlyGitConfig(args []string) bool {
	positional := 0
	for _, a := range args {
		switch {
		case a == "--add" || a == "--unset" || a == "--replace-all":
			return false
		case a == "--get" || a == "--get-regexp" || a == "--list" || a == "-l":
			return true
		case strings.HasPrefix(a, "--get=") || strings.HasPrefix(a, "--get-regexp="):
			return true
		case strings.HasPrefix(a, "-"):
			continue // --global, --local, --system, --file=…
		default:
			positional++
		}
	}
	return positional == 1
}

// --- flag-checked programs ----------------------------------------------

// hasFindWriteFlags: find's action flags write (or run commands); everything
// else about find is inspection.
func hasFindWriteFlags(args []string) bool {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		f := strings.TrimLeft(a, "-")
		for _, w := range []string{"delete", "exec", "execdir", "ok", "okdir", "fls", "fprint"} {
			if strings.HasPrefix(f, w) {
				return true
			}
		}
	}
	return false
}

// hasSedInPlaceFlags: sed writes only with -i (also the -i.bak and bundled
// cluster forms) or --follow-symlinks.
func hasSedInPlaceFlags(args []string) bool {
	for _, a := range args {
		if a == "--in-place" || strings.HasPrefix(a, "--in-place=") || a == "--follow-symlinks" {
			return true
		}
		if len(a) >= 2 && a[0] == '-' && a[1] != '-' && strings.ContainsRune(a[1:], 'i') {
			return true
		}
	}
	return false
}

// hasSortOutputFlags: sort writes only with -o (also -oFILE and --output).
func hasSortOutputFlags(args []string) bool {
	for _, a := range args {
		if a == "-o" || a == "--output" || strings.HasPrefix(a, "--output=") {
			return true
		}
		if len(a) > 2 && a[0] == '-' && a[1] != '-' && strings.ContainsRune(a[1:], 'o') {
			return true
		}
	}
	return false
}

// curlReadFlags are the long curl flags that only shape output. Any other
// flag (write, data, method, header, cookie…) means not read-only — curl's
// flag surface is large, so the safe set is deliberately small.
var curlReadFlags = map[string]bool{
	"--silent": true, "--show-error": true, "--location": true, "--head": true,
	"--include": true, "--insecure": true, "--fail": true, "--glob": true,
	"--verbose": true, "--version": true, "--help": true,
}

// curlShortSafe are the single-letter curl flags that only shape output;
// they may appear bundled ("-sL" is -s -L). Flags that take values (-A, -e,
// -H, -b, -c, -d, -o, -m, -r…) are absent: an unrecognised letter is
// not-safe, so the cluster check is conservative by construction.
const curlShortSafe = "sSLIikfgv"

func isReadOnlyCurl(args []string) bool {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue // URL / positional
		}
		if strings.HasPrefix(a, "--") {
			if curlReadFlags[a] || strings.HasPrefix(a, "--range=") {
				continue
			}
			return false
		}
		for _, r := range a[1:] {
			if !strings.ContainsRune(curlShortSafe, r) {
				return false
			}
		}
	}
	return true
}

func hasDmesgClearFlags(args []string) bool {
	for _, a := range args {
		if a == "--clear" {
			return true
		}
		if len(a) >= 2 && a[0] == '-' && a[1] != '-' && strings.ContainsRune(a[1:], 'c') {
			return true
		}
	}
	return false
}

var journalctlWritePrefixes = []string{"--flush", "--rotate", "--sync", "--relinquish", "--vacuum"}

func hasJournalctlWriteFlags(args []string) bool {
	for _, a := range args {
		for _, p := range journalctlWritePrefixes {
			if strings.HasPrefix(a, p) {
				return true
			}
		}
	}
	return false
}

var ipMutationWords = map[string]bool{
	"add": true, "del": true, "delete": true, "set": true,
	"change": true, "flush": true, "replace": true,
}

func hasIPMutationWords(args []string) bool {
	for _, a := range args {
		if ipMutationWords[strings.ToLower(a)] {
			return true
		}
	}
	return false
}

var systemctlReadOnlySubs = map[string]bool{
	"status": true, "is-active": true, "is-enabled": true, "show": true,
	"cat": true, "list-units": true, "list-unit-files": true,
	"list-timers": true, "is-system-running": true, "list-jobs": true,
}

// isReadOnlySystemctl: the first non-flag token must be a read-only
// subcommand. Anything else (start/stop/restart/enable/mask/…) is not.
func isReadOnlySystemctl(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		return systemctlReadOnlySubs[a]
	}
	return false
}
