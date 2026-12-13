package permission

var defaultBashAllow = []string{
	// git: only the subcommands that are read-only for ANY arguments stay
	// on the prefix allowlist. diff/log/show/branch are deliberately absent:
	// a prefix regex cannot express their constraints (git branch -D x
	// destroys a branch; git log --output=f writes a file), and the semantic
	// read-only classifier judges them precisely instead.
	`^git (status|rev-parse|describe)\b`,
	`^go (test|build|vet|fmt|mod|list|env|version)\b`,
	`^ls\b`,
	`^pwd\b`,
	`^echo\b`,
	`^cat\b`,
	`^head\b`,
	`^tail\b`,
	`^wc\b`,
	`^which\b`,
	`^type\b`,
	`^true\b`,
	`^false\b`,
}

var defaultBashDeny = []string{
	`\bsudo\b`,
	`\bsu\b`,
	// Any recursive/force rm (not only rm -rf /).
	`\brm\s+-[a-zA-Z]*[rf][a-zA-Z]*\b`,
	`\brm\s+--recursive\b`,
	`\brm\s+--force\b`,
	`>\s*/etc/`,
	`curl\s+.*\|\s*(ba)?sh`,
	`wget\s+.*\|\s*(ba)?sh`,
	// Any pipe into a shell (child policies default-allow bash).
	`\|\s*(ba)?sh\b`,
	`mkfs\b`,
	`dd\s+if=`,
	`:(){ :\|:& };:`,
}
