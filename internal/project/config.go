package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/damien1141/a1/internal/evidence"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
	"github.com/damien1141/a1/internal/permission"
	"github.com/damien1141/a1/internal/project/model"
	"github.com/damien1141/a1/internal/schedule"
)

// Config is the project-level configuration loaded from ~/.a1/config.yaml.
// All models live in one flat list under the models key; DefaultModel names
// the entry used to start sessions (empty → the first entry).
type Config struct {
	Models         []llm.ModelConfig
	DefaultModel   string // name of the default model; "" → first entry
	SkillPath      string
	Permissions    permission.Policy
	Agents         AgentsConfig
	SemanticSearch SemanticSearchConfig
	Search         SearchConfig
	Learning       LearningConfig
	Compaction     CompactionConfig
	Usage          UsageConfig
	Jev            jev.Settings
	Browser        BrowserConfig
	Personal       PersonalConfig
	UI             UIConfig
	Web            WebConfig
	Matrix         MatrixConfig
	Stoat          StoatConfig
	Discord        DiscordConfig
	Personas       *PersonasConfig
	Memory         MemoryConfig
	Tools          ToolsConfig
	Checks         []CheckConfig
	Schedules      []ScheduleConfig
}

// CheckConfig defines one config-defined evidence check: a named command
// whose completed runs record `check:<name>` evidence in the ledger. The
// contract tool can then declare `check:<name>` as a done-criterion and
// the harness judges it like any built-in check — five lines of config
// teaches the ledger a custom stack.
//
//	checks:
//	  - name: lint
//	    command: "make lint"
//	  - name: health
//	    command: "curl -s localhost:3000/health"
//	    pattern: '"status":"ok"'
type CheckConfig struct {
	Name    string `yaml:"name"`
	Command string `yaml:"command"`
	// Success is the expected exit status in "exit:<n>" form; empty
	// defaults to exit:0.
	Success string `yaml:"success,omitempty"`
	// Pattern is an optional success regex over the combined output; a
	// passing run must match it in addition to the exit status.
	Pattern string `yaml:"pattern,omitempty"`
}

// EvidenceChecks converts the config-defined checks into ledger check
// definitions. Entries with a missing name or command are dropped (a
// half-written check teaches nothing); a malformed success form falls
// back to exit:0.
func (c *Config) EvidenceChecks() []evidence.CheckDef {
	if c == nil || len(c.Checks) == 0 {
		return nil
	}
	defs := make([]evidence.CheckDef, 0, len(c.Checks))
	for _, cc := range c.Checks {
		name := strings.TrimSpace(cc.Name)
		command := strings.TrimSpace(cc.Command)
		if name == "" || command == "" {
			continue
		}
		def := evidence.CheckDef{Name: name, Command: command, Pattern: cc.Pattern}
		if rest, ok := strings.CutPrefix(strings.TrimSpace(cc.Success), "exit:"); ok {
			if n, err := strconv.Atoi(rest); err == nil && n >= 0 {
				def.Exit = n
			}
		}
		defs = append(defs, def)
	}
	if len(defs) == 0 {
		return nil
	}
	return defs
}

// ScheduleConfig declares one wake-up schedule (Bet 01 Clock) in
// config.yaml:
//
//	schedules:
//	  - id: nightly-lint
//	    prompt: "Run make lint and fix new warnings."
//	    cron: "30 3 * * *"
//	    # or fixed_rate: 15m
//	    # or one_time: 2026-12-01T09:00:00Z
//	    role: worker        # default: worker (headless-strict)
//	    contract: [go-build, go-test:...]
//	    timeout_sec: 1800
//	    enabled: true       # default true; false removes it from the active set
//
// Exactly one trigger (cron / fixed_rate / one_time) per entry. Entries are
// synced into the vault's schedules table at boot; config wins id conflicts.
type ScheduleConfig struct {
	ID          string   `yaml:"id"`
	Prompt      string   `yaml:"prompt"`
	Description string   `yaml:"description,omitempty"`
	Cron        string   `yaml:"cron,omitempty"`
	FixedRate   string   `yaml:"fixed_rate,omitempty"`
	OneTime     string   `yaml:"one_time,omitempty"`
	WorkDir     string   `yaml:"workdir,omitempty"`
	Role        string   `yaml:"role,omitempty"`
	Contract    []string `yaml:"contract,omitempty"`
	TimeoutSec  int      `yaml:"timeout_sec,omitempty"`
	Enabled     *bool    `yaml:"enabled,omitempty"`
}

// ScheduleDefs converts config-declared schedules into scheduler entries.
// Entries missing a prompt or id are dropped (a half-written schedule
// teaches nothing); a malformed trigger fails loud — a typo'd cron that
// silently never fires is exactly the failure the Clock exists to kill.
// enabled:false entries are dropped from the active set (Sync's orphan
// pass disables whatever row the id previously owned).
func (c *Config) ScheduleDefs() ([]schedule.Schedule, error) {
	if c == nil || len(c.Schedules) == 0 {
		return nil, nil
	}
	var defs []schedule.Schedule
	for i, sc := range c.Schedules {
		id := strings.TrimSpace(sc.ID)
		prompt := strings.TrimSpace(sc.Prompt)
		if id == "" || prompt == "" {
			continue
		}
		if sc.Enabled != nil && !*sc.Enabled {
			continue
		}
		trigger, err := schedule.ParseTrigger(sc.Cron, sc.FixedRate, sc.OneTime)
		if err != nil {
			return nil, fmt.Errorf("schedules[%d] (%s): %w", i, id, err)
		}
		def := schedule.Schedule{
			ID:          id,
			Prompt:      prompt,
			Description: strings.TrimSpace(sc.Description),
			Trigger:     trigger,
			WorkDir:     strings.TrimSpace(sc.WorkDir),
			Role:        strings.TrimSpace(sc.Role),
			Contract:    sc.Contract,
			Source:      "config",
		}
		if sc.TimeoutSec > 0 {
			def.Timeout = time.Duration(sc.TimeoutSec) * time.Second
		}
		defs = append(defs, def)
	}
	return defs, nil
}

// ToolsConfig holds tool-execution limits.
type ToolsConfig struct {
	// MaxToolCalls caps executed tool calls per user turn. 0 (the default,
	// and what a missing key means) = unlimited. Yolo permission mode
	// ignores the cap entirely.
	MaxToolCalls int
}

// MatrixConfig is the matrix: section — the `a1 matrix` chat bridge
// (internal/matrix). One homeserver account bridges ONE room onto one a1
// session; the command boots the webserver in-process on an ephemeral
// loopback port and the bridge talks to it through the same chat API the
// GUI uses, so no new network surface opens on the agent side.
//
//	matrix:
//	  homeserver: "https://matrix.org"
//	  user: "a1bot"            # localpart or full @id (password login)
//	  password: "hunter2"      # or access_token: syt_… for token auth
//	  room: "#a1-bridge:matrix.org"
//
// The v1 bridge speaks plaintext rooms only — rooms with encryption enabled
// cannot be read without a megolm implementation, and the bridge says so at
// startup rather than silently ignoring messages.
type MatrixConfig struct {
	// Homeserver is the client-server API base URL. A bare host gets
	// https:// prefixed at connect time.
	Homeserver string `yaml:"homeserver,omitempty"`
	// User is the bridge account: a full @user:host id or a localpart
	// (resolved against the homeserver). Optional when access_token is
	// set — whoami derives the id from the token.
	User string `yaml:"user,omitempty"`
	// AccessToken authenticates directly (element's "show access token"
	// or an existing session). Wins over password when both are set.
	AccessToken string `yaml:"access_token,omitempty"`
	// Password is the m.login.password fallback when no token is given;
	// the granted token is cached in the bridge state file so reboots
	// do not mint a fresh session each time.
	Password string `yaml:"password,omitempty"`
	// Room is the bridged room: a #alias:homeserver (resolved via
	// /join) or a !id:homeserver. Joined at startup — invites are not
	// auto-accepted.
	Room string `yaml:"room,omitempty"`
}

// Configured reports whether the matrix section carries enough to boot the
// bridge: a homeserver, a room, and one auth path (token, or user+password).
// A half-written section must fail loudly at startup, not at first message.
func (c MatrixConfig) Configured() bool {
	if c.Homeserver == "" || c.Room == "" {
		return false
	}
	return c.AccessToken != "" || (c.User != "" && c.Password != "")
}

// StoatConfig is the stoat: section — the `a1 stoat` chat bridge
// (stoat.chat, the Revolt lineage). One bot token, one channel id;
// the API and websocket endpoints default to the production hosts and
// exist as overrides for self-hosters and tests.
//
//	stoat:
//	  token: "bot token from stoat's bot settings"
//	  channel: "channel id to bridge"
//
// The bot must already be a member of the channel's server (invite it
// like any user); the bridge validates visibility at startup with one
// channel fetch and refuses the unbridgeable kinds.
type StoatConfig struct {
	// Token is the bot token (X-Bot-Token on REST, Authenticate on
	// the event websocket). Create one in the client's bot settings.
	Token string `yaml:"token,omitempty"`
	// Channel is the channel id to bridge: a server text channel, a
	// group, or a DM. One channel, one session — the bridge's whole
	// scope.
	Channel string `yaml:"channel,omitempty"`
	// API overrides the REST base URL (default https://api.stoat.chat).
	API string `yaml:"api,omitempty"`
	// WS overrides the event websocket URL (default
	// wss://stoat.chat/events).
	WS string `yaml:"ws,omitempty"`
}

// Configured reports whether the stoat section carries enough to boot
// the bridge: a token and a channel. Half-sections are exactly as
// unconfigured as no section.
func (c StoatConfig) Configured() bool {
	return c.Token != "" && c.Channel != ""
}

// DiscordConfig is the discord: section — the `a1 discord` chat bridge.
// One bot token, one channel id; the REST and gateway endpoints default
// to the production hosts and exist as overrides for proxies and tests.
//
//	discord:
//	  token: "bot token from the Developer Portal"
//	  channel: "channel id to bridge"
//
// The bot must already be in the server (invite it like any user) with
// VIEW_CHANNEL on the bridged channel, and the MESSAGE CONTENT intent
// must be enabled in the Developer Portal — without it, messages arrive
// with empty content and the bridge sees nothing.
type DiscordConfig struct {
	// Token is the bot token from the Developer Portal (Bot → Reset
	// Token). Authorization: Bot on REST, identify on the gateway.
	Token string `yaml:"token,omitempty"`
	// Channel is the channel id to bridge: a guild text channel, an
	// announcement channel, or a DM. One channel, one session — the
	// bridge's whole scope.
	Channel string `yaml:"channel,omitempty"`
	// API overrides the REST base URL (default
	// https://discord.com/api/v10).
	API string `yaml:"api,omitempty"`
	// Gateway overrides the websocket URL (default
	// wss://gateway.discord.gg; ?v=10&encoding=json is appended when
	// no version is present).
	Gateway string `yaml:"gateway,omitempty"`
}

// Configured reports whether the discord section carries enough to boot
// the bridge: a token and a channel. Half-sections are exactly as
// unconfigured as no section.
func (c DiscordConfig) Configured() bool {
	return c.Token != "" && c.Channel != ""
}

// PersonasConfig stores the active persona ID at the config-file level. The
// persona registry itself (with avatars and per-persona memory banks) lives
// under ~/.a1/personas/.
type PersonasConfig struct {
	Active string `yaml:"active,omitempty"`
}

// AgentsConfig controls whether the main agent may spawn sub-agents
// (agent_spawn / agent_wait / …). Default is enabled; set enabled: false
// to keep ordinary sessions lean and avoid loading the extra tool schemas.
type AgentsConfig struct {
	Enabled bool // true when absent from config
	// Models names optional per-role defaults (explore|review|worker).
	// Empty → inherit the parent session model.
	Models AgentsRoleModels
}

// AgentsRoleModels maps sub-agent roles to configured model names.
//
// Explore/Review/Worker are the STATIC mapping and remain the fallback: a role
// with a name here goes to that model unless the selector is enabled. Candidates
// widens the choice for a role to several models, each described by its own
// `models[].description`, so the decision model can pick per task ("this is a
// narrow file-locate job" → the cheap fast model).
type AgentsRoleModels struct {
	Explore string `yaml:"explore"`
	Review  string `yaml:"review"`
	Worker  string `yaml:"worker"`
	// Candidates, when non-empty for a role, is the pool the selector chooses
	// from. Empty means "no choice to make" and the static field above applies
	// with no model call at all — a one-entry list is not worth a round trip.
	Candidates AgentsRoleCandidates `yaml:"candidates,omitempty"`
	// SelectorEnabled turns the per-task model choice on. Nil means ON when a
	// candidate pool exists (the pool is the opt-in), and the palette toggle flips
	// this at runtime so a user can stop the extra call without editing config.
	SelectorEnabled *bool `yaml:"selector_enabled,omitempty"`
}

// AgentsRoleCandidates lists candidate model names per role.
type AgentsRoleCandidates struct {
	Explore []string `yaml:"explore,omitempty"`
	Review  []string `yaml:"review,omitempty"`
	Worker  []string `yaml:"worker,omitempty"`
}

// SemanticSearchConfig controls the local semantic code search index.
type SemanticSearchConfig struct {
	Enabled        bool   `yaml:"enabled"`
	OllamaBaseURL  string `yaml:"ollama_base_url"`
	EmbeddingModel string `yaml:"embedding_model"`
}

// MemoryConfig is the memory: section — which write path stores memories.
type MemoryConfig struct {
	// Extractor selects how memories are written: "" or "extractor" (default)
	// uses the decision-model chunk extractor; "consolidation" restores the
	// previous behavior where one LLM completion per N turns did everything.
	Extractor string `yaml:"extractor,omitempty"`
	// CompletionNudge selects whether a decision model may re-open a finished turn
	// it judges to be partial. Three values:
	//
	//   "" / "off" (default) — never nudge. The measured 8/10 with two
	//       over-nudges is not worth an extra round trip by default on a surface
	//       where the user already sees the answer.
	//   "on" — nudge a partial-looking turn. Bounded by the same budget the
	//       verification gate uses (two re-opens), so one wrong judgement costs at
	//       most one extra round.
	//   "log" — ask and record, nudge nothing.
	//
	// Default is OFF rather than on: the two errors the fixture measures are both
	// over-nudges, and a nudge that fires on a finished turn is noise the user pays
	// for directly. Turning it on is a preference, not a bug fix.
	CompletionNudge string `yaml:"completion_nudge,omitempty"`

	// DedupeBand selects what the decision model is allowed to do about an
	// ambiguous cosine match. Three values:
	//
	//   "" / "merge" (default) — it may merge. A wrong merge can be undone by a
	//       later pass, and the fixture measures ZERO wrong merges at 0.70.
	//   "log" — ask, record, decide nothing. The observation mode.
	//   "off" — never ask. No call, plain lexical threshold.
	//
	// The default is merge-only rather than symmetric: letting the model SPLIT a
	// pair the threshold would have merged is the direction this fixture does not
	// support, and it is also the direction whose failure (a duplicate) is
	// recoverable anyway — so there is nothing to gain.
	DedupeBand string `yaml:"dedupe_band,omitempty"`
}

// CompletionNudgeMode resolves the completion_nudge setting.
func (c MemoryConfig) CompletionNudgeMode() string {
	switch strings.ToLower(strings.TrimSpace(c.CompletionNudge)) {
	case "on", "log", "off":
		return strings.ToLower(strings.TrimSpace(c.CompletionNudge))
	default:
		return "off"
	}
}

// DedupeBandMode resolves the dedupe_band setting.
func (c MemoryConfig) DedupeBandMode() string {
	switch strings.ToLower(strings.TrimSpace(c.DedupeBand)) {
	case "merge", "off":
		return strings.ToLower(strings.TrimSpace(c.DedupeBand))
	case "", "log":
		// Default is log, not merge. The added near-identical-distinct fixture case
		// measured a real false positive: "decay probe number 5" vs "number 6" was
		// merged, destroying a distinct stored fact. A wrong merge is irreversible
		// in a way a missed merge is not, so the safe default is to observe.
		return "log"
	default:
		return "log" // unknown value: do nothing rather than guess
	}
}

// ExtractorEnabled reports whether the decision-model chunk extractor is the
// memory write path. Unset means yes — extraction is the default; the escape
// hatch is an explicit "consolidation", which restores the previous behavior
// where one LLM completion per N turns did all the work.
func (c MemoryConfig) ExtractorEnabled() bool {
	return !strings.EqualFold(strings.TrimSpace(c.Extractor), "consolidation")
}

// SearchConfig configures the fetch tool's web-search backends.
type SearchConfig struct {
	// SearxngURL is a self-hosted SearXNG base URL ("http://127.0.0.1:8888").
	// Empty leaves the engine unregistered, so the router keeps its previous
	// scrape-based fallbacks. The A1_SEARXNG_URL env var overrides it.
	SearxngURL string `yaml:"searxng_url,omitempty"`
}

// BrowserConfig controls browser tool behavior and profiles.
type BrowserConfig struct {
	Profiles []string `yaml:"profiles"`
	// Proxy is an optional HTTP/HTTPS/SOCKS proxy URL used by the browser, e.g.
	// "http://127.0.0.1:8885". Empty → no proxy. Set at launch time, so the
	// browser must be closed and reopened for a change to take effect.
	Proxy string `yaml:"proxy,omitempty"`
	// Headless overrides the display probe for the interactive browser:
	// true forces an invisible daemon even on a desktop (CI, shared
	// machines); false forces a visible window even where DISPLAY/
	// WAYLAND_DISPLAY were not inherited (tmux over SSH). nil → detect
	// (headed when a graphical session is reachable). The A1_BROWSER_HEADLESS
	// env var still wins over this for per-invocation control.
	Headless *bool `yaml:"headless,omitempty"`
}

// PersonalConfig is the personal-data section (personal:): the dashboard's
// calendar / kanban / mail widgets and the agent-side personal tools all
// hang off one master switch, plus the sources the calendar and mail
// surfaces read. The calendar is deliberately local-file based; the mail
// surface reads local Maildirs AND remote IMAP accounts (chunk 7 — the
// v1 "local only" mail ruling was relaxed by the user's ask for multiple
// accounts and mail servers; everything stays READ-ONLY either way).
type PersonalConfig struct {
	// Enabled is the master switch for personal-data surfaces. Nil means
	// off: personal data stays locked until the user opts in — the section
	// existing in config.yaml is not consent.
	Enabled *bool `yaml:"enabled,omitempty"`
	// CalendarDir is a local directory of .ics files the calendar widget
	// (and, when the model is opted in, the calendar tool) reads. Empty =
	// the feature reports "not configured".
	CalendarDir string `yaml:"calendar_dir,omitempty"`
	// MailDir is a local Maildir root the mail surface reads (read-only,
	// always — flags are never written back). Empty = not configured.
	// Legacy single-root spelling: it feeds ResolvedMailAccounts as one
	// account named "local", so the two spellings compose.
	MailDir string `yaml:"mail_dir,omitempty"`
	// MailAccounts is the multi-account mail list (chunk 7): any mix of
	// maildir roots and IMAP servers. Every account is read-only on every
	// surface — the web reader shows bodies, the agent facade keeps to
	// envelopes, and nothing anywhere writes back.
	MailAccounts []MailAccount `yaml:"mail_accounts,omitempty"`
}

// MailAccount is one mail source: a local Maildir root or a remote IMAP
// server. The two kinds share one shape so the web widget can treat them
// identically — Type picks the reader, the rest fills in per kind.
type MailAccount struct {
	// Name is the display label and the ?account= key on the mail
	// endpoints. Empty names default to the root's basename (maildir)
	// or the host (imap); collisions get numeric suffixes at resolve
	// time, so the key is always unique.
	Name string `yaml:"name,omitempty"`
	// Type is "maildir" (the default) or "imap". Anything else degrades
	// that account to an honest per-account error, never a 500.
	Type string `yaml:"type,omitempty"`
	// Root is the Maildir root directory (maildir accounts).
	Root string `yaml:"root,omitempty"`
	// Host, Port, Username, Password are the IMAP server's address and
	// credentials (imap accounts). Port defaults to 993 with TLS on,
	// 143 with it off. The password sits in config.yaml beside the
	// model api_keys — the config file is already this project's
	// secret store.
	Host     string `yaml:"host,omitempty"`
	Port     int    `yaml:"port,omitempty"`
	Username string `yaml:"username,omitempty"`
	Password string `yaml:"password,omitempty"`
	// TLS selects implicit TLS (the default) for imap accounts. There is
	// no starttls spelling: implicit TLS or plaintext, stated plainly.
	TLS *bool `yaml:"tls,omitempty"`
	// Mailbox is the box the widget opens first for this account.
	// Empty = "INBOX" (the IMAP convention; the maildir reader maps it
	// to the box literally named inbox when INBOX is absent).
	Mailbox string `yaml:"mailbox,omitempty"`
}

// ResolvedMailAccounts normalizes the mail configuration into the account
// list the surfaces read: the legacy mail_dir (when set and not duplicated
// by an explicit account) is PREPENDED as "local" so an existing setup's
// widget default does not move, names are defaulted and de-duplicated, and
// types default to maildir. Resolution is lenient — a malformed account
// (an imap entry with no host, say) stays in the list and degrades to an
// honest per-account error at read time; configuration mistakes must be
// visible, never fatal to the whole surface.
func (c PersonalConfig) ResolvedMailAccounts() []MailAccount {
	var out []MailAccount
	if root := strings.TrimSpace(c.MailDir); root != "" {
		out = append(out, MailAccount{Name: "local", Type: "maildir", Root: root})
	}
	for i, a := range c.MailAccounts {
		r := a
		if strings.TrimSpace(r.Type) == "" {
			r.Type = "maildir"
		}
		r.Type = strings.ToLower(strings.TrimSpace(r.Type))
		r.Name = strings.TrimSpace(r.Name)
		if r.Name == "" {
			switch {
			case r.Type == "imap" && strings.TrimSpace(r.Host) != "":
				r.Name = strings.TrimSpace(r.Host)
			case strings.TrimSpace(r.Root) != "":
				r.Name = filepath.Base(strings.TrimSpace(r.Root))
			default:
				r.Name = fmt.Sprintf("account-%d", i+1)
			}
		}
		out = append(out, r)
	}
	// De-duplicate names: the ?account= key must be unambiguous. First
	// occurrence keeps the bare name; later twins get "-2", "-3", …
	seen := map[string]int{}
	for i := range out {
		n := out[i].Name
		if _, dup := seen[n]; dup {
			seen[n]++
			out[i].Name = fmt.Sprintf("%s-%d", n, seen[n])
		} else {
			seen[n] = 1
		}
	}
	return out
}

// EnabledResolved resolves the master switch, defaulting to LOCKED when
// the key is absent: personal data is opt-in, never opt-out.
func (c PersonalConfig) EnabledResolved() bool {
	if c.Enabled == nil {
		return false
	}
	return *c.Enabled
}

// LearningConfig controls the automatic learning loop: the background reviews
// that distil turns into durable memories and write NEW SKILLS.
//
// Enabled is a pointer and nil means OFF. Configuring a skills directory is not
// consent to have the harness write into it: before this section existed, the
// loop was gated only on SkillPath != "", so every install with skills enabled
// accumulated generated skills whether the user wanted them or not. Same
// nil-means-off contract as personal.enabled.
type LearningConfig struct {
	Enabled *bool `yaml:"enabled,omitempty"`
	// SkillsEnabled and MemoryEnabled narrow the master switch: a user may want
	// memory reviews without the harness authoring new skills. Nil inherits
	// Enabled, so the common case stays one key.
	SkillsEnabled *bool `yaml:"skills_enabled,omitempty"`
	MemoryEnabled *bool `yaml:"memory_enabled,omitempty"`
	// IntervalTurns overrides the review cadence (default 10). Zero or negative
	// keeps the default; it does not disable — Enabled does that.
	IntervalTurns int `yaml:"interval_turns,omitempty"`
}

// EnabledResolved reports whether the learning loop may run at all.
func (c LearningConfig) EnabledResolved() bool {
	if c.Enabled == nil {
		return false
	}
	return *c.Enabled
}

// SkillsResolved reports whether skill authoring may run: the master switch,
// narrowed by skills_enabled when set.
func (c LearningConfig) SkillsResolved() bool {
	if !c.EnabledResolved() {
		return false
	}
	if c.SkillsEnabled == nil {
		return true
	}
	return *c.SkillsEnabled
}

// MemoryResolved reports whether memory reviews may run: the master switch,
// narrowed by memory_enabled when set.
func (c LearningConfig) MemoryResolved() bool {
	if !c.EnabledResolved() {
		return false
	}
	if c.MemoryEnabled == nil {
		return true
	}
	return *c.MemoryEnabled
}

// CompactionConfig selects how context is reduced when the window fills.
//
// Mode is "jev" (default), "llm", or "off". It is a plain string so a typo is
// reportable rather than silently coerced; the resolver falls back to the
// previous behaviour (llm) when the decision model is unavailable, because a
// config gap must never turn into a session that silently overflows.
type CompactionConfig struct {
	Mode string `yaml:"mode,omitempty"`
}

// ResolvedMode returns the configured mode name, defaulting to "jev".
func (c CompactionConfig) ResolvedMode() string {
	if m := strings.ToLower(strings.TrimSpace(c.Mode)); m != "" {
		return m
	}
	return "jev"
}

// UsageConfig points at the provider whose spend and balance the surfaces show.
//
// The provider is the source of truth for money (see internal/usage): it reports
// net cost with refunds applied and bills reasoning tokens outside totalTokens, so
// a local token×price model would disagree with it in both directions.
type UsageConfig struct {
	// Provider is "nano-gpt" or "none". Empty means none.
	Provider string `yaml:"provider,omitempty"`
	// BaseURL overrides the provider default (for a proxy or a mirror).
	BaseURL string `yaml:"base_url,omitempty"`
	// APIKey is the credential for the usage endpoints. Empty falls back to the
	// active model's key, which is the same credential in practice.
	APIKey string `yaml:"api_key,omitempty"`
	// RefreshSec is how often the snapshot refreshes. Zero uses the default.
	RefreshSec int `yaml:"refresh_sec,omitempty"`
	// MonthlyBudgetUsd, when set, gives the "used X of Y" readout a denominator.
	// Absent leaves the balance as the only number, which is still useful.
	MonthlyBudgetUsd float64 `yaml:"monthly_budget_usd,omitempty"`
}

// ResolvedProvider returns the provider name, defaulting to "none".
func (c UsageConfig) ResolvedProvider() string {
	if p := strings.ToLower(strings.TrimSpace(c.Provider)); p != "" {
		return p
	}
	return "none"
}

// ResolvedRefreshSec returns the refresh interval in seconds.
func (c UsageConfig) ResolvedRefreshSec() int {
	if c.RefreshSec > 0 {
		return c.RefreshSec
	}
	return 300
}

// UIConfig controls transcript presentation.
type UIConfig struct {
	// AutoExpandToolOutput starts file-editing rows expanded, so a diff is
	// visible without a keypress. Read/grep rows stay collapsed to one line and
	// bash rows stay a tail preview regardless — they are the highest-volume
	// rows and their bodies are one Enter away. Individual rows can always be
	// collapsed or opened, and the choice sticks for the session. Defaults to
	// true; set `auto_expand_tool_output: false` to opt out.
	AutoExpandToolOutput *bool `yaml:"auto_expand_tool_output"`
}

// AutoExpandToolOutput resolves the setting, defaulting to true when the key is
// absent so a fresh config shows tool output without extra setup.
func (c UIConfig) AutoExpandToolOutputResolved() bool {
	if c.AutoExpandToolOutput == nil {
		return true
	}
	return *c.AutoExpandToolOutput
}

// WebConfig is the web GUI's section of config.yaml.
type WebConfig struct {
	// AutoNameSessions titles a session with the memory-ops model right
	// after its first exchange (the sidebar and topbar show the generated
	// name instead of the first-message preview). Nil = on.
	AutoNameSessions *bool `yaml:"auto_name_sessions"`
	// DarkMode is the web GUI's persisted theme choice, written by the
	// theme button (and the Settings picker) via PUT /api/theme: true =
	// dark, false = light, nil = no choice — the GUI follows the OS
	// preference. It exists so a choice made in one browser reaches
	// every other one (and the /settings config screen, which reads the
	// file server-side): localStorage is per-browser and dies with it.
	DarkMode *bool `yaml:"dark_mode,omitempty"`
	// Palette is the web GUI's color palette choice, written by the
	// palette picker via PUT /api/palette: "frosted" = the Dark Frosted
	// glassmorphism palette; nil/absent/"classic" = the default warm
	// paper/charcoal themes. Like DarkMode it exists so a choice made in
	// one browser reaches every other one (and the /settings screen).
	Palette *string `yaml:"palette,omitempty"`
}

// AutoNameSessionsResolved resolves the toggle, defaulting to on: smart
// names are the feature's whole point, and opting out is the explicit act.
func (c WebConfig) AutoNameSessionsResolved() bool {
	if c.AutoNameSessions == nil {
		return true
	}
	return *c.AutoNameSessions
}

func (c *Config) Model() llm.ModelConfig {
	m := *c.defaultEntry()
	if m.SkillPath == "" {
		m.SkillPath = c.SkillPath
	}
	return m
}

// AllModels returns every configured model with the skill path applied — the
// complete set of switchable models.
func (c *Config) AllModels() []llm.ModelConfig {
	all := make([]llm.ModelConfig, len(c.Models))
	copy(all, c.Models)
	for i := range all {
		if all[i].SkillPath == "" {
			all[i].SkillPath = c.SkillPath
		}
	}
	return all
}

// FindModel returns the configured model whose name matches, so callers can
// switch to it with its own api_key/base_url/context_window.
func (c *Config) FindModel(name string) (llm.ModelConfig, bool) {
	for _, m := range c.AllModels() {
		if m.Name == name {
			return m, true
		}
	}
	return llm.ModelConfig{}, false
}

// defaultEntry returns the default model entry (DefaultModel by name, else
// the first entry), creating one if the config has no models yet so env-only
// setups can still apply A1_* overrides.
func (c *Config) defaultEntry() *llm.ModelConfig {
	if c.DefaultModel != "" {
		for i := range c.Models {
			if c.Models[i].Name == c.DefaultModel {
				return &c.Models[i]
			}
		}
	}
	if len(c.Models) > 0 {
		return &c.Models[0]
	}
	c.Models = append(c.Models, llm.ModelConfig{})
	return &c.Models[0]
}

// loadConfig reads the config file, applies environment overrides, and fills
// in defaults. A missing file yields a zero Config so env-only setups work.
func loadConfig(global GlobalLayout) (*Config, error) {
	cfg, err := parseConfigFile(global.ConfigFile())
	if err != nil {
		return nil, err
	}
	applyEnvOverrides(cfg)

	if len(cfg.Models) == 0 {
		return nil, fmt.Errorf("missing models (add at least one model in %s)", global.ConfigFile())
	}
	def := cfg.defaultEntry()
	if def.Name == "" {
		return nil, fmt.Errorf("missing model name (set A1_MODEL or models[].name in %s)", global.ConfigFile())
	}
	if def.APIKey == "" {
		return nil, fmt.Errorf("missing api_key (set A1_API_KEY or models[].api_key in %s)", global.ConfigFile())
	}
	if cfg.SkillPath == "" {
		cfg.SkillPath = global.SkillsDir()
	}
	// Push the jev: section to the decision-model package. Every
	// surface that loads config — TUI boot, web GUI boot, the web
	// GUI's save→reload→next-turn flow — funnels through here, so the
	// two wired call sites (fetch classify, evidence verdict) resolve
	// the current settings per decision without their own plumbing.
	// A missing section stores zero settings: the TYPESAFE_* env
	// fallback applies, preserving env-only setups.
	jev.Configure(cfg.Jev)
	return cfg, nil
}

// parseConfigFile reads models, skill_path, and permissions from the YAML
// config file. A missing file yields a zero Config with DefaultPolicy for
// permissions; a malformed file is an error so bad config never silently
// degrades to defaults.
func parseConfigFile(path string) (*Config, error) {
	cfg := &Config{Permissions: permission.DefaultPolicy(), Agents: AgentsConfig{Enabled: true}}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	// Pointer fields distinguish "key absent" from "zero value", so per-key
	// defaults (and permission.DefaultPolicy) survive decoding and are only
	// overridden by keys that are actually present.
	var raw fileConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	for _, m := range raw.Models {
		mc := modelEntryToConfig(m)
		if m.Default && cfg.DefaultModel == "" {
			cfg.DefaultModel = mc.Name
		}
		cfg.Models = append(cfg.Models, mc)
	}
	if raw.SkillPath != nil {
		cfg.SkillPath = *raw.SkillPath
	}
	if raw.Permissions != nil {
		applyPermissions(&cfg.Permissions, raw.Permissions)
	}
	if raw.Agents != nil {
		if raw.Agents.Enabled != nil {
			cfg.Agents.Enabled = *raw.Agents.Enabled
		}
		if raw.Agents.Models != nil {
			cfg.Agents.Models = AgentsRoleModels{
				SelectorEnabled: raw.Agents.Models.SelectorEnabled,
				Candidates: AgentsRoleCandidates{
					Explore: trimAll(raw.Agents.Models.Candidates.Explore),
					Review:  trimAll(raw.Agents.Models.Candidates.Review),
					Worker:  trimAll(raw.Agents.Models.Candidates.Worker),
				},
				Explore: strings.TrimSpace(raw.Agents.Models.Explore),
				Review:  strings.TrimSpace(raw.Agents.Models.Review),
				Worker:  strings.TrimSpace(raw.Agents.Models.Worker),
			}
		}
	}
	if raw.SemanticSearch != nil {
		cfg.SemanticSearch = SemanticSearchConfig{
			Enabled:        raw.SemanticSearch.Enabled,
			OllamaBaseURL:  strings.TrimSpace(raw.SemanticSearch.OllamaBaseURL),
			EmbeddingModel: strings.TrimSpace(raw.SemanticSearch.EmbeddingModel),
		}
	}
	if raw.Jev != nil {
		cfg.Jev = jev.Settings{
			Provider:      strings.ToLower(strings.TrimSpace(raw.Jev.Provider)),
			APIKey:        strings.TrimSpace(raw.Jev.APIKey),
			BaseURL:       strings.TrimSpace(raw.Jev.BaseURL),
			Model:         strings.TrimSpace(raw.Jev.Model),
			OllamaBaseURL: strings.TrimSpace(raw.Jev.OllamaBaseURL),
			TimeoutSec:    raw.Jev.TimeoutSec,
		}
	}
	if raw.Memory != nil {
		cfg.Memory = MemoryConfig{
			Extractor: strings.ToLower(strings.TrimSpace(raw.Memory.Extractor)),
		}
	}
	if raw.Search != nil {
		cfg.Search = SearchConfig{
			SearxngURL: strings.TrimSpace(raw.Search.SearxngURL),
		}
	}
	if raw.Browser != nil {
		cfg.Browser = BrowserConfig{
			Profiles: append([]string(nil), raw.Browser.Profiles...),
			Proxy:    strings.TrimSpace(raw.Browser.Proxy),
			Headless: raw.Browser.Headless,
		}
	}
	if raw.Usage != nil {
		cfg.Usage = UsageConfig{
			Provider:         strings.TrimSpace(raw.Usage.Provider),
			BaseURL:          strings.TrimSpace(raw.Usage.BaseURL),
			APIKey:           strings.TrimSpace(raw.Usage.APIKey),
			RefreshSec:       raw.Usage.RefreshSec,
			MonthlyBudgetUsd: raw.Usage.MonthlyBudgetUsd,
		}
	}
	if raw.Compaction != nil {
		cfg.Compaction = CompactionConfig{Mode: strings.TrimSpace(raw.Compaction.Mode)}
	}
	if raw.Learning != nil {
		cfg.Learning = LearningConfig{
			Enabled:       raw.Learning.Enabled,
			SkillsEnabled: raw.Learning.SkillsEnabled,
			MemoryEnabled: raw.Learning.MemoryEnabled,
			IntervalTurns: raw.Learning.IntervalTurns,
		}
	}
	if raw.Personal != nil {
		cfg.Personal = PersonalConfig{
			Enabled:     raw.Personal.Enabled,
			CalendarDir: ExpandHome(strings.TrimSpace(raw.Personal.CalendarDir)),
			MailDir:     ExpandHome(strings.TrimSpace(raw.Personal.MailDir)),
		}
		for _, a := range raw.Personal.MailAccounts {
			cfg.Personal.MailAccounts = append(cfg.Personal.MailAccounts, MailAccount{
				Name:     strings.TrimSpace(a.Name),
				Type:     strings.TrimSpace(a.Type),
				Root:     ExpandHome(strings.TrimSpace(a.Root)),
				Host:     strings.TrimSpace(a.Host),
				Port:     a.Port,
				Username: strings.TrimSpace(a.Username),
				Password: a.Password,
				TLS:      a.TLS,
				Mailbox:  strings.TrimSpace(a.Mailbox),
			})
		}
	}
	if raw.UI != nil {
		cfg.UI = UIConfig{AutoExpandToolOutput: raw.UI.AutoExpandToolOutput}
	}
	if raw.Web != nil {
		cfg.Web = WebConfig{AutoNameSessions: raw.Web.AutoNameSessions, DarkMode: raw.Web.DarkMode, Palette: raw.Web.Palette}
	}
	if raw.Matrix != nil {
		cfg.Matrix = MatrixConfig{
			Homeserver:  strings.TrimSpace(raw.Matrix.Homeserver),
			User:        strings.TrimSpace(raw.Matrix.User),
			AccessToken: strings.TrimSpace(raw.Matrix.AccessToken),
			Password:    raw.Matrix.Password,
			Room:        strings.TrimSpace(raw.Matrix.Room),
		}
	}
	if raw.Stoat != nil {
		cfg.Stoat = StoatConfig{
			Token:   strings.TrimSpace(raw.Stoat.Token),
			Channel: strings.TrimSpace(raw.Stoat.Channel),
			API:     strings.TrimSpace(raw.Stoat.API),
			WS:      strings.TrimSpace(raw.Stoat.WS),
		}
	}
	if raw.Discord != nil {
		cfg.Discord = DiscordConfig{
			Token:   strings.TrimSpace(raw.Discord.Token),
			Channel: strings.TrimSpace(raw.Discord.Channel),
			API:     strings.TrimSpace(raw.Discord.API),
			Gateway: strings.TrimSpace(raw.Discord.Gateway),
		}
	}
	if raw.Personas != nil {
		cfg.Personas = &PersonasConfig{Active: strings.TrimSpace(raw.Personas.Active)}
	}
	if raw.Tools != nil && raw.Tools.MaxToolCalls != nil && *raw.Tools.MaxToolCalls > 0 {
		cfg.Tools.MaxToolCalls = *raw.Tools.MaxToolCalls
	}
	cfg.Checks = raw.Checks
	cfg.Schedules = raw.Schedules
	return cfg, nil
}

func modelEntryToConfig(m modelEntry) llm.ModelConfig {
	cfg := llm.ModelConfig{Name: m.Name, APIKey: m.APIKey, BaseURL: m.BaseURL}
	// api_keys are the credential pool's extras beyond the single api_key
	// (ModelConfig.APIKeys is extras-only; consumers union it with APIKey).
	// api_key stays required — it is the no-pool default and the
	// configserver's validation anchor.
	if len(m.APIKeys) > 0 {
		cfg.APIKeys = append([]string(nil), m.APIKeys...)
	}
	// A built-in preset supplies base_url / context_window / image_enabled / api
	// when the entry omits them; the explicit fields below still win so
	// users can override any default.
	if preset, ok := model.Lookup(m.Name); ok {
		pc := preset.Config
		if cfg.BaseURL == "" {
			cfg.BaseURL = pc.BaseURL
		}
		if pc.ContextWindow > 0 {
			cfg.ContextWindow = pc.ContextWindow
		}
		cfg.ImageEnabled = pc.ImageEnabled
		if cfg.API == "" {
			cfg.API = pc.API
		}
		// Inherit the preset's thinking config so models like deepseek-flash
		// ship with sensible defaults (thinking enabled, high mode).
		cfg.Think = pc.Think
	}
	if m.API != "" {
		cfg.API = m.API
	}
	if m.ContextWindow != nil && *m.ContextWindow > 0 {
		cfg.ContextWindow = *m.ContextWindow
	}
	if m.ImageEnabled != nil {
		cfg.ImageEnabled = *m.ImageEnabled
	}
	if m.ThinkEnabled != nil {
		cfg.Think.Enabled = *m.ThinkEnabled
	}
	if m.ThinkLevel != nil && *m.ThinkLevel != "" {
		mode := llm.ThinkMode(*m.ThinkLevel)
		cfg.Think.Mode = mode
		cfg.Think.Enabled = mode != llm.Off
	}
	if m.PersonalRead != nil {
		cfg.PersonalRead = *m.PersonalRead
	}
	if m.PersonalWrite != nil {
		cfg.PersonalWrite = *m.PersonalWrite
	}
	if len(m.Headers) > 0 {
		for name, value := range m.Headers {
			key := strings.TrimSpace(name)
			if key == "" {
				continue
			}
			if cfg.Headers == nil {
				cfg.Headers = make(map[string]string, len(m.Headers))
			}
			cfg.Headers[key] = strings.TrimSpace(value)
		}
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	return cfg
}

// fileConfig mirrors the YAML keys in ~/.a1/config.yaml.
type fileConfig struct {
	Models         []modelEntry          `yaml:"models"`
	SkillPath      *string               `yaml:"skill_path"`
	Permissions    *permConfig           `yaml:"permissions"`
	Agents         *agentsConfig         `yaml:"agents"`
	SemanticSearch *semanticSearchConfig `yaml:"semantic_search"`
	Search         *searchConfig         `yaml:"search"`
	Learning       *learningConfig       `yaml:"learning"`
	Compaction     *compactionConfig     `yaml:"compaction"`
	Usage          *usageConfig          `yaml:"usage"`
	Jev            *jevConfig            `yaml:"jev"`
	Browser        *browserConfig        `yaml:"browser"`
	Personal       *personalConfig       `yaml:"personal"`
	UI             *uiConfig             `yaml:"ui"`
	Web            *webConfig            `yaml:"web"`
	Matrix         *matrixYAML           `yaml:"matrix"`
	Stoat          *stoatYAML            `yaml:"stoat"`
	Discord        *discordYAML          `yaml:"discord"`
	Personas       *personasConfig       `yaml:"personas"`
	Memory         *memoryConfig         `yaml:"memory"`
	Tools          *toolsConfig          `yaml:"tools"`
	Checks         []CheckConfig         `yaml:"checks"`
	Schedules      []ScheduleConfig      `yaml:"schedules"`
}

type personasConfig struct {
	Active string `yaml:"active,omitempty"`
}

// toolsConfig mirrors the optional tools block. MaxToolCalls is a pointer so
// an absent key stays unlimited rather than reading as an explicit 0.
// searchConfig mirrors the optional search block.
type searchConfig struct {
	SearxngURL string `yaml:"searxng_url"`
}

// memoryConfig mirrors the optional memory block.
type memoryConfig struct {
	Extractor string `yaml:"extractor"`
}

type toolsConfig struct {
	MaxToolCalls *int `yaml:"max_tool_calls"`
}

type agentsConfig struct {
	// Enabled is a pointer so omitting the key keeps the default (on).
	Enabled *bool             `yaml:"enabled"`
	Models  *AgentsRoleModels `yaml:"models"`
}

type usageConfig struct {
	Provider         string  `yaml:"provider"`
	BaseURL          string  `yaml:"base_url"`
	APIKey           string  `yaml:"api_key"`
	RefreshSec       int     `yaml:"refresh_sec"`
	MonthlyBudgetUsd float64 `yaml:"monthly_budget_usd"`
}

type compactionConfig struct {
	Mode string `yaml:"mode"`
}

type learningConfig struct {
	Enabled       *bool `yaml:"enabled"`
	SkillsEnabled *bool `yaml:"skills_enabled"`
	MemoryEnabled *bool `yaml:"memory_enabled"`
	IntervalTurns int   `yaml:"interval_turns"`
}

type semanticSearchConfig struct {
	Enabled        bool   `yaml:"enabled"`
	OllamaBaseURL  string `yaml:"ollama_base_url"`
	EmbeddingModel string `yaml:"embedding_model"`
}

type webConfig struct {
	AutoNameSessions *bool   `yaml:"auto_name_sessions"`
	DarkMode         *bool   `yaml:"dark_mode"`
	Palette          *string `yaml:"palette"`
}

// matrixYAML mirrors the matrix: block on the wire. Password keeps its
// whitespace (trimming a real password would silently break logins).
type matrixYAML struct {
	Homeserver  string `yaml:"homeserver"`
	User        string `yaml:"user"`
	AccessToken string `yaml:"access_token"`
	Password    string `yaml:"password"`
	Room        string `yaml:"room"`
}

// stoatYAML mirrors the stoat: block on the wire.
type stoatYAML struct {
	Token   string `yaml:"token"`
	Channel string `yaml:"channel"`
	API     string `yaml:"api"`
	WS      string `yaml:"ws"`
}

// discordYAML mirrors the discord: block on the wire.
type discordYAML struct {
	Token   string `yaml:"token"`
	Channel string `yaml:"channel"`
	API     string `yaml:"api"`
	Gateway string `yaml:"gateway"`
}

// jevConfig mirrors the jev: block — the decision-model backend shared
// by the judge tool, fetch routing, evidence verdicts, compaction
// boundaries, and the bash risk guard. Pointer fields
// on fileConfig distinguish "no jev: section" (env fallback applies) from
// a present one. Provider is normalized to lowercase at parse.
type jevConfig struct {
	Provider      string `yaml:"provider"`
	APIKey        string `yaml:"api_key"`
	BaseURL       string `yaml:"base_url"`
	Model         string `yaml:"model"`
	OllamaBaseURL string `yaml:"ollama_base_url"`
	TimeoutSec    int    `yaml:"timeout_sec"`
}

type browserConfig struct {
	Profiles []string `yaml:"profiles"`
	Proxy    string   `yaml:"proxy,omitempty"`
	Headless *bool    `yaml:"headless,omitempty"`
}

// personalConfig mirrors the personal: block. Paths are trimmed and
// home-expanded at parse (expandHome), so runtime consumers never see a
// literal ~; the config editor, which round-trips the file directly,
// preserves whatever spelling the user wrote.
type personalConfig struct {
	Enabled      *bool         `yaml:"enabled,omitempty"`
	CalendarDir  string        `yaml:"calendar_dir,omitempty"`
	MailDir      string        `yaml:"mail_dir,omitempty"`
	MailAccounts []MailAccount `yaml:"mail_accounts,omitempty"`
}

type uiConfig struct {
	AutoExpandToolOutput *bool `yaml:"auto_expand_tool_output"`
}

type modelEntry struct {
	Name          string         `yaml:"name"`
	APIKey        string         `yaml:"api_key"`
	APIKeys       stringList     `yaml:"api_keys"`
	BaseURL       string         `yaml:"base_url"`
	ContextWindow *int           `yaml:"context_window"`
	ImageEnabled  *bool          `yaml:"image_enabled"`
	API           llm.RouterType `yaml:"api"`
	Default       bool           `yaml:"default"`
	ThinkEnabled  *bool          `yaml:"think_enabled"`
	ThinkLevel    *string        `yaml:"think_level"`
	PersonalRead  *bool          `yaml:"personal_read,omitempty"`
	PersonalWrite *bool          `yaml:"personal_write,omitempty"`
	// Headers are extra HTTP headers sent with every request to this
	// endpoint (provider routing keys, tenant tags). Blank names are
	// dropped; the rest are trimmed at parse so runtime consumers never
	// see stray whitespace.
	Headers map[string]string `yaml:"headers,omitempty"`
}

type permConfig struct {
	Mode                permission.Mode `yaml:"mode"`
	WorkspaceOnlyWrites *bool           `yaml:"workspace_only_writes"`
	AskTimeoutSec       *int            `yaml:"ask_timeout_sec"`
	DangerouslyAllowAll *bool           `yaml:"dangerously_allow_all"`
	BashRiskGuard       *bool           `yaml:"bash_risk_guard"`
	Sandbox             *string         `yaml:"sandbox"`
	SandboxNetwork      *string         `yaml:"sandbox_network"`
	Bash                *bashConfig     `yaml:"bash"`
}

type bashConfig struct {
	Default *string     `yaml:"default"`
	Allow   *stringList `yaml:"allow"`
	Deny    *stringList `yaml:"deny"`
}

// applyPermissions merges the file's permissions block over DefaultPolicy.
// An explicitly set list (even an empty one) replaces the default list.
func applyPermissions(p *permission.Policy, raw *permConfig) {
	if raw.Mode != "" {
		p.Mode = raw.Mode
	}
	if raw.WorkspaceOnlyWrites != nil {
		p.WorkspaceOnlyWrites = *raw.WorkspaceOnlyWrites
	}
	if raw.AskTimeoutSec != nil && *raw.AskTimeoutSec > 0 {
		p.AskTimeoutSec = *raw.AskTimeoutSec
	}
	if raw.DangerouslyAllowAll != nil {
		p.DangerouslyAllowAll = *raw.DangerouslyAllowAll
	}
	if raw.BashRiskGuard != nil {
		p.BashRiskGuard = *raw.BashRiskGuard
	}
	if raw.Sandbox != nil {
		p.Sandbox = strings.ToLower(strings.TrimSpace(*raw.Sandbox))
	}
	if raw.SandboxNetwork != nil {
		p.SandboxNetwork = strings.ToLower(strings.TrimSpace(*raw.SandboxNetwork))
	}
	if b := raw.Bash; b != nil {
		if b.Default != nil {
			p.BashDefault = parseDecision(*b.Default, p.BashDefault)
		}
		// The user's list extends the built-in safe patterns rather than
		// replacing them. Replacing meant one entry — `allow: [make]` — silently
		// discarded the fourteen defaults, so git status, ls, and go test all
		// fell through to `default: ask` and every command started prompting.
		//
		// An explicitly empty list is the opt-out, and YAML distinguishes it from
		// an absent key: absent unmarshals to nil, `[]` to a non-nil zero-length
		// slice. So `allow: []` is the one case that really means "no built-ins".
		if b.Allow != nil {
			if len(*b.Allow) == 0 {
				p.BashAllow = nil
			} else {
				p.BashAllow = unionStrings(p.BashAllow, *b.Allow)
			}
		}
		// The deny list unions rather than replaces, because the hard defaults
		// are safety-net patterns (sudo, rm -rf, curl|sh) that exist to be
		// non-overridable. A config that narrows safety must say so explicitly
		// with an empty list.
		if b.Deny != nil {
			if len(*b.Deny) == 0 {
				p.BashDeny = nil
			} else {
				p.BashDeny = unionStrings(p.BashDeny, *b.Deny)
			}
		}
	}
}

// unionStrings concatenates the two lists while dropping duplicates from extra,
// so a config's deny patterns add to the hard defaults instead of silently
// discarding sudo / rm -rf / curl|sh. Order is preserved: defaults first, then
// anything the user added, so the first match wins for the common patterns.
func unionStrings(base, extra []string) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, list := range [][]string{base, extra} {
		for _, s := range list {
			if seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// stringList accepts either a single YAML scalar or a sequence, so both
// `allow: "go test ./..."` and the block list form in the README work.
type stringList []string

func (s *stringList) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		*s = stringList{node.Value}
	case yaml.SequenceNode:
		items := make(stringList, 0, len(node.Content))
		for _, n := range node.Content {
			items = append(items, n.Value)
		}
		*s = items
	default:
		return errors.New("expected a string or a list of strings")
	}
	return nil
}

func countIndent(line string) int {
	n := 0
	for _, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 2
		default:
			return n / 2
		}
	}
	// Treat 2 spaces as one indent level for our hand-rolled parser.
	return n / 2
}

func parseDecision(val string, def permission.Decision) permission.Decision {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "allow":
		return permission.Allow
	case "deny", "reject":
		return permission.Deny
	case "ask":
		return permission.Ask
	default:
		return def
	}
}

func applyEnvOverrides(c *Config) {
	if v := envWithDeprecation("A1_API_KEY", "PHI_API_KEY"); v != "" {
		c.defaultEntry().APIKey = v
	}
	// A1_API_KEYS extends the default model's credential pool (comma-
	// separated); it never replaces A1_API_KEY, which stays the pool's
	// first key.
	if v := os.Getenv("A1_API_KEYS"); v != "" {
		entry := c.defaultEntry()
		for _, k := range strings.Split(v, ",") {
			if k = strings.TrimSpace(k); k != "" {
				entry.APIKeys = append(entry.APIKeys, k)
			}
		}
	}
	if v := envWithDeprecation("A1_BASE_URL", "PHI_BASE_URL"); v != "" {
		c.defaultEntry().BaseURL = v
	}
	if v := envWithDeprecation("A1_MODEL", "PHI_MODEL"); v != "" {
		c.defaultEntry().Name = v
		c.DefaultModel = v
	}
	if v := envWithDeprecation("A1_SKILL_PATH", "PHI_SKILL_PATH"); v != "" {
		c.SkillPath = v
	}
	if v := envWithDeprecation("A1_THINK_LEVEL", "PHI_THINK_LEVEL"); v != "" {
		entry := c.defaultEntry()
		entry.Think.Mode = llm.ThinkMode(v)
		entry.Think.Enabled = (v != string(llm.Off))
	}
	if v := envWithDeprecation("A1_THINK_ENABLED", "PHI_THINK_ENABLED"); v != "" {
		entry := c.defaultEntry()
		entry.Think.Enabled = v == "true" || v == "1" || v == "yes"
	}
}

// ExpandHome resolves a leading ~ to the user's home directory so config
// paths can stay short (~/.a1/calendar). A ~ followed by anything other
// than a path separator is left alone (no ~user lookups); an empty path or
// one without the prefix is returned unchanged. Errors resolving the home
// dir degrade to the original path — a config typo should not brick boot.
// Exported since chunk 8: the web's mail configurator applies the same
// rule to editor-typed roots, so "~" means the same thing on both sides
// of the wire and there is one rule to test, not two that agree by luck.
func ExpandHome(path string) string {
	if path == "" || path[0] != '~' {
		return path
	}
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return path
}

// envWithDeprecation reads newKey, falling back to the pre-rename PHI_*
// name for one deprecation cycle (identity hygiene, Phase 4): a hard switch
// would silently ignore exported vars in users' shells and CI, so the old
// name still works but says goodbye on stderr every time it is the one
// actually consumed.
func envWithDeprecation(newKey, oldKey string) string {
	if v := os.Getenv(newKey); v != "" {
		return v
	}
	if v := os.Getenv(oldKey); v != "" {
		fmt.Fprintf(os.Stderr, "warning: %s is deprecated; use %s (renamed with the fork)\n", oldKey, newKey)
		return v
	}
	return ""
}

// SetDangerouslyAllowAll persists permissions.dangerously_allow_all in config.yaml
// ("Allow All for Every Session"). Uses a yaml.Node surgical edit so comments,
// key order, and formatting are preserved — the old map[string]any round-trip
// stripped comments and alphabetized keys.
func SetDangerouslyAllowAll(global GlobalLayout, enabled bool) error {
	return modifyConfigYAML(global, func(root *yaml.Node) {
		perms := getOrCreateMapping(root, "permissions")
		setScalar(perms, "dangerously_allow_all", enabled)
	})
}

// AppendBashAllow appends a regex pattern to permissions.bash.allow in
// config.yaml, creating the section if needed. Duplicates are skipped.
// Uses a yaml.Node surgical edit so comments, key order, and formatting
// are preserved — the old map[string]any round-trip stripped comments
// and alphabetized keys.
func AppendBashAllow(global GlobalLayout, pattern string) error {
	trimmed := strings.TrimSpace(pattern)
	if trimmed == "" {
		return nil
	}
	return modifyConfigYAML(global, func(root *yaml.Node) {
		perms := getOrCreateMapping(root, "permissions")
		bash := getOrCreateMapping(perms, "bash")
		allow := getOrCreateSequence(bash, "allow")
		for _, item := range allow.Content {
			if item.Value == trimmed {
				return // duplicate, no-op
			}
		}
		allow.Content = append(allow.Content, &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: trimmed,
		})
	})
}

// modifyConfigYAML reads config.yaml as a yaml.Node tree, calls fn to
// surgically modify it, and writes it back. Comments, key order, and
// formatting are preserved because the Node tree carries them as
// HeadComment/FootComment/LineComment fields that survive the round-trip.
// An empty or missing file is treated as a fresh mapping so fn can add
// keys to it.
func modifyConfigYAML(global GlobalLayout, fn func(root *yaml.Node)) error {
	path := global.ConfigFile()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	var node yaml.Node
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, &node); err != nil {
			return fmt.Errorf("parse config.yaml: %w", err)
		}
	}
	// yaml.Unmarshal into a bare yaml.Node wraps the document in a
	// DocumentNode whose Content[0] is the root mapping. Normalize so
	// fn always sees a mapping root.
	root := &node
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	if root.Kind == 0 || root.Kind != yaml.MappingNode {
		// Empty file or non-mapping root: create a fresh mapping.
		root = &yaml.Node{Kind: yaml.MappingNode}
	}

	fn(root)

	out, err := yaml.Marshal(root)
	if err != nil {
		return fmt.Errorf("marshal config.yaml: %w", err)
	}
	//nolint:gosec // G306: config.yaml is meant to be user-readable
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

// getOrCreateMapping finds a mapping-valued child of parent named key,
// creating it (empty mapping) if absent. Returns the child node.
func getOrCreateMapping(parent *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			child := parent.Content[i+1]
			if child.Kind != yaml.MappingNode {
				// Existing key is not a mapping; replace it.
				child = &yaml.Node{Kind: yaml.MappingNode}
				parent.Content[i+1] = child
			}
			return child
		}
	}
	// Not found: append a new key + empty mapping.
	parent.Content = append(parent.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.MappingNode},
	)
	return parent.Content[len(parent.Content)-1]
}

// getOrCreateSequence finds a sequence-valued child of parent named key,
// creating it (empty sequence) if absent. Returns the child node.
func getOrCreateSequence(parent *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			child := parent.Content[i+1]
			if child.Kind != yaml.SequenceNode {
				child = &yaml.Node{Kind: yaml.SequenceNode}
				parent.Content[i+1] = child
			}
			return child
		}
	}
	parent.Content = append(parent.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.SequenceNode},
	)
	return parent.Content[len(parent.Content)-1]
}

// setScalar sets a scalar-valued child of parent named key to value,
// creating it if absent. Existing comments on the key AND value nodes
// are preserved: when replacing the value, we copy HeadComment,
// FootComment, and LineComment from the old value node to the new
// one so inline comments like `dangerously_allow_all: false  # off`
// survive the edit.
func setScalar(parent *yaml.Node, key string, value any) {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			old := parent.Content[i+1]
			new := scalarNode(value)
			new.HeadComment = old.HeadComment
			new.FootComment = old.FootComment
			new.LineComment = old.LineComment
			parent.Content[i+1] = new
			return
		}
	}
	parent.Content = append(parent.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		scalarNode(value),
	)
}

// scalarNode builds a yaml.Node for a bool or string scalar.
func scalarNode(value any) *yaml.Node {
	n := &yaml.Node{Kind: yaml.ScalarNode}
	switch v := value.(type) {
	case bool:
		n.Tag = "!!bool"
		n.Value = strconv.FormatBool(v)
	case int:
		n.Tag = "!!int"
		n.Value = strconv.Itoa(v)
	case string:
		n.Tag = "!!str"
		n.Value = v
	default:
		n.Tag = "!!str"
		n.Value = fmt.Sprintf("%v", v)
	}
	return n
}

// SetMaxToolCalls persists tools.max_tool_calls in config.yaml — the
// per-turn tool-call budget set from the command palette. n <= 0 removes
// the key (unlimited) and prunes an empty tools block. Uses a yaml.Node
// surgical edit so comments, key order, and formatting are preserved,
// mirroring SetDangerouslyAllowAll.
func SetMaxToolCalls(global GlobalLayout, n int) error {
	return modifyConfigYAML(global, func(root *yaml.Node) {
		if n <= 0 {
			tools := findMapping(root, "tools")
			if tools == nil {
				return
			}
			removeKey(tools, "max_tool_calls")
			if len(tools.Content) == 0 {
				removeKey(root, "tools")
			}
			return
		}
		tools := getOrCreateMapping(root, "tools")
		setScalar(tools, "max_tool_calls", n)
	})
}

// findMapping returns the mapping-valued child of parent named key, or nil
// when absent (read-only counterpart to getOrCreateMapping).
func findMapping(parent *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key && parent.Content[i+1].Kind == yaml.MappingNode {
			return parent.Content[i+1]
		}
	}
	return nil
}

// SetMailAccounts persists personal.mail_accounts — the dashboard's mail
// configurator (chunk 8). The list is replaced WHOLESALE: the caller sends
// the complete account list it wants on disk, and this function makes it
// so, mirroring how POST /api/config replaces the document. Fields are
// written sparsely (empty keys omitted, tls only when explicitly set), so
// a saved file looks hand-written. An empty list removes the sequence and
// prunes the personal block when it empties (SetMaxToolCalls' pruning
// discipline) — but never removes keys this function does not own:
// mail_dir, calendar_dir, and enabled survive an empty save untouched.
//
// What this function does NOT do is validate: shape is the caller's
// ruling (the webserver's configurator refuses known-bad entries with a
// 400; hand-edited YAML keeps the read path's lenient degrade). And it
// writes passwords as plain scalars on purpose — config.yaml is already
// this project's secret store (the model api_keys live there); the file's
// permissions are the boundary, same as every other credential it holds.
func SetMailAccounts(global GlobalLayout, accts []MailAccount) error {
	return modifyConfigYAML(global, func(root *yaml.Node) {
		if len(accts) == 0 {
			personal := findMapping(root, "personal")
			if personal == nil {
				return
			}
			removeKey(personal, "mail_accounts")
			if len(personal.Content) == 0 {
				removeKey(root, "personal")
			}
			return
		}
		personal := getOrCreateMapping(root, "personal")
		seq := getOrCreateSequence(personal, "mail_accounts")
		seq.Content = nil
		for _, a := range accts {
			m := &yaml.Node{Kind: yaml.MappingNode}
			if a.Name != "" {
				setScalar(m, "name", a.Name)
			}
			if a.Type != "" {
				setScalar(m, "type", a.Type)
			}
			if a.Root != "" {
				setScalar(m, "root", a.Root)
			}
			if a.Host != "" {
				setScalar(m, "host", a.Host)
			}
			if a.Port != 0 {
				setScalar(m, "port", a.Port)
			}
			if a.Username != "" {
				setScalar(m, "username", a.Username)
			}
			if a.Password != "" {
				setScalar(m, "password", a.Password)
			}
			if a.TLS != nil {
				setScalar(m, "tls", *a.TLS)
			}
			if a.Mailbox != "" {
				setScalar(m, "mailbox", a.Mailbox)
			}
			seq.Content = append(seq.Content, m)
		}
	})
}

// SetWebDarkMode persists web.dark_mode — the theme button's config-file
// toggle. nil removes the key (the GUI follows the OS preference again) and
// prunes an empty web block; true/false are the explicit choices. Like every
// surgical setter it preserves comments, key order, and sibling keys
// (auto_name_sessions survives a theme flip untouched), mirroring
// SetMaxToolCalls' discipline.
func SetWebDarkMode(global GlobalLayout, dark *bool) error {
	return modifyConfigYAML(global, func(root *yaml.Node) {
		if dark == nil {
			web := findMapping(root, "web")
			if web == nil {
				return
			}
			removeKey(web, "dark_mode")
			if len(web.Content) == 0 {
				removeKey(root, "web")
			}
			return
		}
		web := getOrCreateMapping(root, "web")
		setScalar(web, "dark_mode", *dark)
	})
}

// SetWebPalette writes (or, for "", removes) the web palette choice.
func SetWebPalette(global GlobalLayout, palette string) error {
	return modifyConfigYAML(global, func(root *yaml.Node) {
		if palette == "" {
			web := findMapping(root, "web")
			if web == nil {
				return
			}
			removeKey(web, "palette")
			if len(web.Content) == 0 {
				removeKey(root, "web")
			}
			return
		}
		web := getOrCreateMapping(root, "web")
		setScalar(web, "palette", palette)
	})
}

// removeKey deletes the key/value pair named key from a mapping node.
// No-op when the key is absent.
func removeKey(parent *yaml.Node, key string) {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			parent.Content = append(parent.Content[:i], parent.Content[i+2:]...)
			return
		}
	}
}

// trimAll trims every entry and drops blanks, so a candidate list never carries an
// empty model name into a lookup.
func trimAll(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}
