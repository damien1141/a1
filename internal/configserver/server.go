package configserver

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/damien1141/a1/internal/telemetry"
	"github.com/damien1141/a1/internal/util"
)

// ConfigDoc is the JSON/YAML representation of the config editor document.
type ConfigDoc struct {
	Path           string             `yaml:"-"                         json:"path,omitempty"`
	Models         []ModelDoc         `yaml:"models"                    json:"models"`
	SkillPath      *string            `yaml:"skill_path,omitempty"      json:"skillPath,omitempty"`
	Permissions    *PermDoc           `yaml:"permissions,omitempty"     json:"permissions,omitempty"`
	Agents         *AgentsDoc         `yaml:"agents,omitempty"          json:"agents,omitempty"`
	SemanticSearch *SemanticSearchDoc `yaml:"semantic_search,omitempty" json:"semanticSearch,omitempty"`
	// Search is the fetch tool's web-search backends block. It was absent
	// from this document entirely, so editing any other setting in the web
	// editor rewrote the whole config WITHOUT it — a configured SearXNG URL
	// was silently deleted by an unrelated save.
	Search *SearchDoc `yaml:"search,omitempty" json:"search,omitempty"`
	// Learning gates the auto-learning loop (background reviews that write
	// memories and author skills). Absent = off: a configured skills directory
	// is not consent to write into it.
	Learning *LearningDoc `yaml:"learning,omitempty" json:"learning,omitempty"`
	// Compaction selects how context is reduced when the window fills.
	Compaction *CompactionDoc `yaml:"compaction,omitempty" json:"compaction,omitempty"`
	// Usage points at the provider whose spend and balance the surfaces show.
	Usage *UsageDoc `yaml:"usage,omitempty" json:"usage,omitempty"`
	// Memory selects the memory write path.
	Memory *MemoryDoc `yaml:"memory,omitempty" json:"memory,omitempty"`
	// Matrix, Stoat and Discord are the chat bridges. Each carries a credential,
	// so an omitted block MUST carry the file's value — the same protection every
	// other section needs (four separate data-loss bugs during the context pass).
	Matrix   *MatrixDoc   `yaml:"matrix,omitempty"  json:"matrix,omitempty"`
	Stoat    *StoatDoc    `yaml:"stoat,omitempty"   json:"stoat,omitempty"`
	Discord  *DiscordDoc  `yaml:"discord,omitempty" json:"discord,omitempty"`
	Jev      *JevDoc      `yaml:"jev,omitempty"             json:"jev,omitempty"`
	Browser  *BrowserDoc  `yaml:"browser,omitempty"         json:"browser,omitempty"`
	Personal *PersonalDoc `yaml:"personal,omitempty"       json:"personal,omitempty"`
	UI       *UIDoc       `yaml:"ui,omitempty"              json:"ui,omitempty"`
	Web      *WebDoc      `yaml:"web,omitempty"             json:"web,omitempty"`
	Personas *PersonasDoc `yaml:"personas,omitempty"        json:"personas,omitempty"`
	Tools    *ToolsDoc    `yaml:"tools,omitempty"           json:"tools,omitempty"`
	// Checks and Schedules have no editor form; they round-trip from the
	// payload so a full-document save cannot silently wipe them — the same
	// protection Tools got (a config-defined evidence check or a Clock
	// schedule is exactly the kind of thing a user would discover missing
	// only when it fails to fire).
	Checks    []map[string]any `yaml:"checks,omitempty"    json:"checks,omitempty"`
	Schedules []map[string]any `yaml:"schedules,omitempty" json:"schedules,omitempty"`
}

// ModelDoc describes a single model entry. APIKeys round-trips the
// credential pool (extra keys beyond api_key); it is declared here for the
// same reason BrowserDoc.Proxy is — a field the editor form does not know
// about must still survive a full-document save.
type ModelDoc struct {
	Name          string   `yaml:"name"                     json:"name"`
	APIKey        string   `yaml:"api_key"                  json:"apiKey"`
	APIKeys       []string `yaml:"api_keys,omitempty"       json:"apiKeys,omitempty"`
	BaseURL       string   `yaml:"base_url"                 json:"baseUrl"`
	ContextWindow *int     `yaml:"context_window,omitempty" json:"contextWindow,omitempty"`
	ImageEnabled  *bool    `yaml:"image_enabled,omitempty"  json:"imageEnabled,omitempty"`
	API           string   `yaml:"api,omitempty"            json:"api,omitempty"`
	ThinkEnabled  *bool    `yaml:"think_enabled,omitempty"  json:"thinkEnabled,omitempty"`
	ThinkLevel    string   `yaml:"think_level,omitempty"    json:"thinkLevel,omitempty"`
	PersonalRead  *bool    `yaml:"personal_read,omitempty"  json:"personalRead,omitempty"`
	PersonalWrite *bool    `yaml:"personal_write,omitempty" json:"personalWrite,omitempty"`
	// Description is a human note on what this model is good at. It is the text a
	// sub-agent role selector reads when choosing a model for a task; it is never
	// sent to the model itself.
	Description string            `yaml:"description,omitempty"    json:"description,omitempty"`
	Headers     map[string]string `yaml:"headers,omitempty"        json:"headers,omitempty"`
	Default     bool              `yaml:"default,omitempty"        json:"default,omitempty"`
}

// PermDoc describes permissions settings.
type PermDoc struct {
	Mode                *string  `yaml:"mode,omitempty"                  json:"mode,omitempty"`
	WorkspaceOnlyWrites *bool    `yaml:"workspace_only_writes,omitempty" json:"workspaceOnlyWrites,omitempty"`
	AskTimeoutSec       *int     `yaml:"ask_timeout_sec,omitempty"       json:"askTimeoutSec,omitempty"`
	DangerouslyAllowAll *bool    `yaml:"dangerously_allow_all,omitempty" json:"dangerouslyAllowAll,omitempty"`
	Sandbox             *string  `yaml:"sandbox,omitempty"               json:"sandbox,omitempty"`
	SandboxNetwork      *string  `yaml:"sandbox_network,omitempty"       json:"sandboxNetwork,omitempty"`
	Bash                *BashDoc `yaml:"bash,omitempty"                  json:"bash,omitempty"`
}

// BashDoc describes bash permission settings.
type BashDoc struct {
	Default *string  `yaml:"default,omitempty" json:"default,omitempty"`
	Allow   []string `yaml:"allow"             json:"allow,omitempty"`
	Deny    []string `yaml:"deny"              json:"deny,omitempty"`
}

// AgentsDoc describes agent settings.
type AgentsDoc struct {
	Enabled *bool            `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	Models  *AgentsModelsDoc `yaml:"models,omitempty"  json:"models,omitempty"`
}

// AgentsModelsDoc describes model assignments for agent roles.
type AgentsModelsDoc struct {
	Explore string `yaml:"explore" json:"explore,omitempty"`
	Review  string `yaml:"review"  json:"review,omitempty"`
	Worker  string `yaml:"worker"  json:"worker,omitempty"`
	// Candidates widens a role's choice: with two or more names the decision model
	// picks per task from each model's `description`. One name, or none, keeps the
	// static field above and no model call is made.
	Candidates *AgentsCandidatesDoc `yaml:"candidates,omitempty" json:"candidates,omitempty"`
}

// AgentsCandidatesDoc is the per-role candidate pool.
type AgentsCandidatesDoc struct {
	Explore []string `yaml:"explore,omitempty" json:"explore,omitempty"`
	Review  []string `yaml:"review,omitempty"  json:"review,omitempty"`
	Worker  []string `yaml:"worker,omitempty"  json:"worker,omitempty"`
}

// SemanticSearchDoc describes semantic search settings.
type SemanticSearchDoc struct {
	Enabled        bool   `yaml:"enabled"         json:"enabled"`
	OllamaBaseURL  string `yaml:"ollama_base_url" json:"ollamaBaseUrl"`
	EmbeddingModel string `yaml:"embedding_model" json:"embeddingModel"`
}

// SearchDoc describes the fetch tool's web-search backends.
type SearchDoc struct {
	// SearxngURL is a self-hosted SearXNG base ("http://127.0.0.1:8888").
	// Empty leaves the engine unregistered.
	SearxngURL string `yaml:"searxng_url,omitempty" json:"searxngUrl,omitempty"`
}

// UsageDoc configures provider spend/balance reporting.
type UsageDoc struct {
	Provider         string  `yaml:"provider,omitempty"          json:"provider,omitempty"`
	BaseURL          string  `yaml:"base_url,omitempty"          json:"baseUrl,omitempty"`
	APIKey           string  `yaml:"api_key,omitempty"           json:"apiKey,omitempty"`
	RefreshSec       int     `yaml:"refresh_sec,omitempty"       json:"refreshSec,omitempty"`
	MonthlyBudgetUsd float64 `yaml:"monthly_budget_usd,omitempty" json:"monthlyBudgetUsd,omitempty"`
}

// MemoryDoc selects how memories are written.
type MemoryDoc struct {
	// Extractor is "" or "extractor" (default, decision-model chunk extractor) or
	// "consolidation" (the previous one-LLM-completion-per-N-turns path).
	Extractor string `yaml:"extractor,omitempty" json:"extractor,omitempty"`
	// DedupeBand is "", "merge", "log", or "off" — what the decision model may do
	// about an ambiguous similarity match.
	DedupeBand string `yaml:"dedupe_band,omitempty" json:"dedupeBand,omitempty"`
	// CompletionNudge is "", "off", "log", or "on" — whether a decision model may
	// re-open a turn it judges unfinished. Off by default: the fixture measures two
	// over-nudges in ten, and those cost the user a round trip.
	CompletionNudge string `yaml:"completion_nudge,omitempty" json:"completionNudge,omitempty"`
}

// MatrixDoc configures the Matrix bridge.
type MatrixDoc struct {
	Homeserver  string `yaml:"homeserver,omitempty"   json:"homeserver,omitempty"`
	User        string `yaml:"user,omitempty"         json:"user,omitempty"`
	AccessToken string `yaml:"access_token,omitempty" json:"accessToken,omitempty"`
	Password    string `yaml:"password,omitempty"     json:"password,omitempty"`
	Room        string `yaml:"room,omitempty"         json:"room,omitempty"`
}

// StoatDoc configures the Stoat bridge.
type StoatDoc struct {
	Token   string `yaml:"token,omitempty"   json:"token,omitempty"`
	Channel string `yaml:"channel,omitempty" json:"channel,omitempty"`
	API     string `yaml:"api,omitempty"     json:"api,omitempty"`
	WS      string `yaml:"ws,omitempty"      json:"ws,omitempty"`
}

// DiscordDoc configures the Discord bridge.
type DiscordDoc struct {
	Token   string `yaml:"token,omitempty"   json:"token,omitempty"`
	Channel string `yaml:"channel,omitempty" json:"channel,omitempty"`
	API     string `yaml:"api,omitempty"     json:"api,omitempty"`
	Gateway string `yaml:"gateway,omitempty" json:"gateway,omitempty"`
}

// CompactionDoc selects the compaction mode.
type CompactionDoc struct {
	// Mode is "jev" (default), "llm", or "off".
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
}

// LearningDoc describes the auto-learning loop settings.
type LearningDoc struct {
	Enabled       *bool `yaml:"enabled,omitempty"        json:"enabled,omitempty"`
	SkillsEnabled *bool `yaml:"skills_enabled,omitempty" json:"skillsEnabled,omitempty"`
	MemoryEnabled *bool `yaml:"memory_enabled,omitempty" json:"memoryEnabled,omitempty"`
	IntervalTurns int   `yaml:"interval_turns,omitempty" json:"intervalTurns,omitempty"`
}

// JevDoc describes the decision-model backend shared by the judge tool,
// the fetch engine classifier, the evidence verdict gate, compaction
// boundaries, and the bash risk guard. Provider selects "api"
// (TypeSafe System One) or "ollama" (a local model); empty keeps JEV off
// unless the TYPESAFE_API_KEY environment fallback applies.
type JevDoc struct {
	Provider      string `yaml:"provider,omitempty"       json:"provider,omitempty"`
	APIKey        string `yaml:"api_key,omitempty"        json:"apiKey,omitempty"`
	BaseURL       string `yaml:"base_url,omitempty"       json:"baseUrl,omitempty"`
	Model         string `yaml:"model,omitempty"          json:"model,omitempty"`
	OllamaBaseURL string `yaml:"ollama_base_url,omitempty" json:"ollamaBaseUrl,omitempty"`
	TimeoutSec    int    `yaml:"timeout_sec,omitempty"    json:"timeoutSec,omitempty"`
}

// BrowserDoc describes browser settings. Proxy was previously present in the
// HTML form but missing from this struct, so the field was silently dropped
// on save — the field is now declared and round-trips correctly.
type BrowserDoc struct {
	Profiles []string `yaml:"profiles"        json:"profiles"`
	Proxy    string   `yaml:"proxy,omitempty" json:"proxy,omitempty"`
}

// PersonalDoc describes the personal-data section: one master switch for
// the dashboard's calendar / kanban / mail widgets plus the local
// directories they read. Paths round-trip verbatim — home expansion is a
// runtime-parse concern (project.expandHome), not the editor's.
type PersonalDoc struct {
	Enabled     *bool  `yaml:"enabled,omitempty"      json:"enabled,omitempty"`
	CalendarDir string `yaml:"calendar_dir,omitempty" json:"calendarDir,omitempty"`
	MailDir     string `yaml:"mail_dir,omitempty"     json:"mailDir,omitempty"`
}

// UIDoc describes terminal UI presentation settings.
type UIDoc struct {
	// AutoExpandToolOutput is a pointer so an absent key round-trips as absent
	// (the resolver defaults it to true) rather than as an explicit false.
	AutoExpandToolOutput *bool `yaml:"auto_expand_tool_output" json:"autoExpandToolOutput"`
}

// WebDoc is the web GUI's section. Pointers so absent keys round-trip as
// absent (the resolvers default them: auto-name on, theme follows the OS).
// DarkMode is declared — not just tolerated — for the same reason as
// ToolsDoc.MaxToolCalls: the editor's full-file rewrite must never wipe a
// theme choice the chat UI's button wrote to the file.
type WebDoc struct {
	AutoNameSessions *bool `yaml:"auto_name_sessions,omitempty" json:"autoNameSessions,omitempty"`
	DarkMode         *bool `yaml:"dark_mode,omitempty"         json:"darkMode,omitempty"`
}

// PersonasDoc stores the active persona ID at the config-file level so the
// choice survives across machines when config.yaml is synced. The persona
// registry itself (with avatars and per-persona memory banks) lives under
// ~/.a1/personas/ rather than in config.yaml, because it is binary + multi-
// file data that does not round-trip cleanly through YAML.
type PersonasDoc struct {
	Active string `yaml:"active,omitempty" json:"active,omitempty"`
}

// ToolsDoc holds tool-execution limits. MaxToolCalls is a pointer so an
// absent key round-trips as absent (unlimited) rather than being written as
// an explicit zero. The field is declared (not just tolerated) so the
// editor's full-file rewrite never wipes a budget set from the TUI palette.
type ToolsDoc struct {
	MaxToolCalls *int `yaml:"max_tool_calls,omitempty" json:"maxToolCalls,omitempty"`
}

// ModelListRequest is the request body for /api/models.
type ModelListRequest struct {
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`
	API     string `json:"api"`
}

type modelListItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
}

type modelListResponse struct {
	Data   []modelListItem `json:"data"`
	Models []modelListItem `json:"models"`
}

const (
	defaultOpenAIBaseURL  = "https://api.openai.com/v1"
	KiloGatewayBaseURL    = "https://api.kilo.ai/api/gateway"
	anthropicAPIVersion   = "2023-06-01"
	modelListRequestLimit = 15 * time.Second
	modelListBodyLimit    = int64(4 << 20)
)

// configTokenCookie names the session cookie Start() sets when the editor
// page loads. The browser replays it on every same-origin /api/* fetch, so
// the editor's JavaScript needs no token plumbing; a raw local request
// without the cookie is refused.
const configTokenCookie = "a1_config_token"

// Handler bundles the config file path with shared config-server helpers.
type Handler struct {
	ConfigPath string
	configHTML []byte
	// configToken, when non-empty, is required on every /api/* request via
	// the configTokenCookie cookie. Start() generates one per run; a Handler
	// built directly (tests) leaves it empty and skips the check.
	configToken string
}

//go:embed config.html
var embeddedConfigHTML []byte

// loadConfigHTML returns the editor document. The copy embedded in the binary
// wins so an installed binary works from any directory; locating it on disk was
// the only mechanism before embed and would silently 500 outside a source tree.
func loadConfigHTML() ([]byte, error) {
	if len(embeddedConfigHTML) > 0 {
		return embeddedConfigHTML, nil
	}
	path, err := locateConfigHTML()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if (r.URL.Path == "/api/config" || r.URL.Path == "/api/models" || r.URL.Path == "/api/stats") &&
		!isLoopbackHost(r.Host) {
		writeConfigErr(w, http.StatusForbidden, errors.New("request origin is not allowed"))
		return
	}
	// Loopback binding stops remote hosts, but every local process shares
	// 127.0.0.1. The cookie Start() sets on the editor page is the only
	// credential a raw local caller lacks, so every non-page request must
	// carry it once a token is armed.
	if r.URL.Path != "/" && !h.hasConfigToken(r) {
		writeConfigErr(w, http.StatusForbidden, errors.New("missing or invalid config token"))
		return
	}

	switch r.URL.Path {
	case "/":
		if h.configToken != "" {
			http.SetCookie(w, &http.Cookie{
				Name:     configTokenCookie,
				Value:    h.configToken,
				Path:     "/",
				HttpOnly: true, // the page never needs to read it; fetch replays it
				SameSite: http.SameSiteStrictMode,
			})
		}
		html, err := h.loadHTML()
		if err != nil {
			writeConfigErr(w, http.StatusInternalServerError, err)
			return
		}
		html = applyPageTheme(html, h.savedDarkMode())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// no-store: the TUI launches this page on a fresh random port per
		// run, and a browser that cached a previous build's HTML kept
		// showing the old design ("config activated from the TUI doesn't
		// get the updated design language"). The webserver's /settings mount
		// already sets this; keep both surfaces consistent.
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(html)
	case "/api/config":
		h.handleConfig(w, r)
	case "/api/models":
		h.handleModels(w, r)
	case "/api/stats":
		h.handleStats(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) loadHTML() ([]byte, error) {
	if len(h.configHTML) > 0 {
		return h.configHTML, nil
	}
	html, err := loadConfigHTML()
	if err != nil {
		return nil, err
	}
	h.configHTML = html
	return html, nil
}

// htmlThemeTag is the exact opening tag the theme stamp replaces — the
// editor document's own <html lang="en">. The page's boot script checks
// for a pre-set data-theme before applying its fallback chain (stored
// choice, then OS preference), so the stamped choice wins pre-paint.
const htmlThemeTag = `<html lang="en">`

// savedDarkMode resolves the persisted web.dark_mode choice off the
// config file (nil = no explicit choice — follow the OS). Read per page
// serve: the file is small, page loads are rare, and a toggle saved from
// the chat UI lands here on the next reload with no cache to invalidate.
// A malformed file degrades to nil — a broken config must not break the
// editor the user would fix it with.
func (h *Handler) savedDarkMode() *bool {
	doc, err := readConfigDoc(h.ConfigPath)
	if err != nil || doc.Web == nil {
		return nil
	}
	return doc.Web.DarkMode
}

// applyPageTheme stamps the persisted theme onto the editor document's
// <html> tag — the persistence half of "the theme follows the config
// screen": the chat UI's button writes web.dark_mode, and this page (the
// config screen) reads it server-side, so the two documents agree even
// though they never share a stylesheet. A nil theme leaves the page
// untouched; the boot script then follows the same-origin stored choice
// and the OS preference, the same chain the chat page uses.
func applyPageTheme(html []byte, dark *bool) []byte {
	if dark == nil {
		return html
	}
	t := "light"
	if *dark {
		t = "dark"
	}
	return bytes.Replace(html, []byte(htmlThemeTag), []byte(`<html lang="en" data-theme="`+t+`">`), 1)
}

func (h *Handler) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		doc, err := readConfigDoc(h.ConfigPath)
		if err != nil {
			writeConfigErr(w, http.StatusInternalServerError, err)
			return
		}
		doc.Path = h.ConfigPath
		writeConfigJSON(w, doc)
	case http.MethodPost:
		if status, err := validateLocalJSONRequest(r); err != nil {
			writeConfigErr(w, status, err)
			return
		}
		var doc ConfigDoc
		if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
			writeConfigErr(w, http.StatusBadRequest, fmt.Errorf("bad request: %w", err))
			return
		}
		// The editor page has no tools form, no checks form, and no
		// schedules form, so its payload never carries those blocks.
		// Carry the file's existing values over, otherwise every editor
		// save would wipe a max_tool_calls set from the TUI palette or
		// a config-defined evidence check / Clock schedule. An
		// explicit payload value (including an empty array, "clear
		// them") wins.
		if doc.Tools == nil || doc.Search == nil || doc.Learning == nil || doc.Compaction == nil || doc.Usage == nil || doc.Agents == nil || doc.Memory == nil || doc.Matrix == nil || doc.Stoat == nil || doc.Discord == nil || doc.Checks == nil || doc.Schedules == nil || doc.Web == nil || doc.Web.DarkMode == nil || len(doc.Models) > 0 {
			if cur, err := readConfigDoc(h.ConfigPath); err == nil {
				if doc.Tools == nil {
					doc.Tools = cur.Tools
				}
				// The fetch tool's search backends. A payload that omits the
				// block (every save made before the editor had a Web search
				// panel) must keep the file's value, or one unrelated edit
				// deletes a configured SearXNG URL.
				if doc.Search == nil {
					doc.Search = cur.Search
				}
				// Learning: a payload from a page predating the panel must keep
				// the file's value, or one unrelated save turns the loop off.
				if doc.Learning == nil {
					doc.Learning = cur.Learning
				}
				if doc.Compaction == nil {
					doc.Compaction = cur.Compaction
				}
				// Usage carries the API key. A payload from a page predating the
				// panel must not silently drop the credential.
				if doc.Usage == nil {
					doc.Usage = cur.Usage
				}
				if doc.Memory == nil {
					doc.Memory = cur.Memory
				}
				if doc.Matrix == nil {
					doc.Matrix = cur.Matrix
				}
				if doc.Stoat == nil {
					doc.Stoat = cur.Stoat
				}
				if doc.Discord == nil {
					doc.Discord = cur.Discord
				}
				// Agents: the editor has role fields but the candidate pool is new,
				// so a payload that omits it must keep the file's value — otherwise
				// one unrelated save silently empties the selector's options.
				if doc.Agents == nil {
					doc.Agents = cur.Agents
				} else if doc.Agents.Models == nil {
					doc.Agents.Models = cur.Agents.Models
				} else if doc.Agents.Models.Candidates == nil && cur.Agents != nil && cur.Agents.Models != nil {
					doc.Agents.Models.Candidates = cur.Agents.Models.Candidates
				}
				if doc.Checks == nil {
					doc.Checks = cur.Checks
				}
				if doc.Schedules == nil {
					doc.Schedules = cur.Schedules
				}
				// The web block's theme key has no editor
				// form (the chat UI's theme button owns
				// it), so a payload that carries web for
				// the auto-name toggle still arrives
				// without darkMode — carry it the way
				// apiKeys carry, or every editor save
				// would reset the theme to "system".
				if doc.Web == nil {
					doc.Web = cur.Web
				} else if doc.Web.DarkMode == nil && cur.Web != nil {
					doc.Web.DarkMode = cur.Web.DarkMode
				}
				// Per-model carry for the field the editor
				// form does not know about: a model entry
				// posted without apiKeys keeps the file's
				// pool (matched by name — the editor's job
				// is editing connection settings, not
				// rotating credentials); an explicit value,
				// including an empty array ("clear them"),
				// wins. headers follows the same rule — the
				// editor posts an explicit object ({} clears,
				// the row map wins), so only a payload that
				// omits the key entirely (a stale page from
				// before the field existed) carries.
				for i := range doc.Models {
					if doc.Models[i].APIKeys != nil {
						continue
					}
					for j := range cur.Models {
						if cur.Models[j].Name == doc.Models[i].Name {
							doc.Models[i].APIKeys = cur.Models[j].APIKeys
							break
						}
					}
				}
				for i := range doc.Models {
					if doc.Models[i].Headers != nil {
						continue
					}
					for j := range cur.Models {
						if cur.Models[j].Name == doc.Models[i].Name {
							doc.Models[i].Headers = cur.Models[j].Headers
							break
						}
					}
				}
			}
		}
		if err := validateConfigDoc(&doc); err != nil {
			writeConfigErr(w, http.StatusBadRequest, err)
			return
		}
		if err := writeConfigDoc(h.ConfigPath, &doc); err != nil {
			writeConfigErr(w, http.StatusInternalServerError, err)
			return
		}
		writeConfigJSON(w, map[string]string{"status": "saved"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleModels fetches model IDs through the local config server so the page
// does not need cross-origin access to a provider API.
func (*Handler) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if status, err := validateLocalJSONRequest(r); err != nil {
		writeConfigErr(w, status, err)
		return
	}

	var input ModelListRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeConfigErr(w, http.StatusBadRequest, fmt.Errorf("bad request: %w", err))
		return
	}

	baseURL := strings.TrimSpace(input.BaseURL)
	apiKey := strings.TrimSpace(input.APIKey)
	anthropic := isAnthropicAPI(input.API, baseURL, input.Model)
	if baseURL == "" {
		if anthropic {
			baseURL = "https://api.anthropic.com"
		} else {
			baseURL = defaultOpenAIBaseURL
		}
	}
	endpoint, err := modelListEndpoint(baseURL, anthropic)
	if err != nil {
		writeConfigErr(w, http.StatusBadRequest, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), modelListRequestLimit)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		writeConfigErr(w, http.StatusBadRequest, fmt.Errorf("build model list request: %w", err))
		return
	}
	request.Header.Set("Accept", "application/json")
	if anthropic {
		request.Header.Set("X-Api-Key", apiKey)
		request.Header.Set("Anthropic-Version", anthropicAPIVersion)
	} else {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}

	response, err := modelListHTTPClient().Do(request)
	if err != nil {
		writeConfigErr(w, http.StatusBadGateway, fmt.Errorf("fetch model list: %w", err))
		return
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, modelListBodyLimit+1))
	if err != nil {
		writeConfigErr(w, http.StatusBadGateway, fmt.Errorf("read model list: %w", err))
		return
	}
	if int64(len(body)) > modelListBodyLimit {
		writeConfigErr(w, http.StatusBadGateway, errors.New("model list response is too large"))
		return
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		message := strings.TrimSpace(string(body))
		if len(message) > 500 {
			message = message[:500]
		}
		if message == "" {
			message = response.Status
		}
		writeConfigErr(w, http.StatusBadGateway, fmt.Errorf("model list request failed: %s", message))
		return
	}

	var payload modelListResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		writeConfigErr(w, http.StatusBadGateway, fmt.Errorf("decode model list: %w", err))
		return
	}
	models := collectModelIDs(append(payload.Data, payload.Models...))
	sort.Strings(models)
	writeConfigJSON(w, struct {
		Models []string `json:"models"`
	}{Models: models})
}

func (*Handler) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !isLoopbackHost(r.Host) {
		writeConfigErr(w, http.StatusForbidden, errors.New("request origin is not allowed"))
		return
	}

	rec := telemetry.GlobalRecorder()
	snapshot := telemetry.Snapshot{}
	if rec != nil {
		snapshot = rec.Snapshot()
	}
	writeConfigJSON(w, snapshot)
}

func modelListHTTPClient() *http.Client {
	client := *util.DefaultHTTPClient()
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		origin := via[0].URL
		if !strings.EqualFold(req.URL.Scheme, origin.Scheme) ||
			!strings.EqualFold(req.URL.Host, origin.Host) {
			return errors.New("model list redirect changed origin")
		}
		return nil
	}
	return &client
}

func isAnthropicAPI(api, baseURL, model string) bool {
	switch strings.TrimSpace(api) {
	case "Anthropic":
		return true
	case "OpenAI", "OpenAIResponses", "Gemini":
		return false
	}
	return strings.Contains(strings.ToLower(baseURL), "anthropic") ||
		strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "claude")
}

func modelListEndpoint(baseURL string, anthropic bool) (string, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("base URL must be an absolute HTTP(S) URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("base URL must use http or https")
	}

	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, "/models") {
		if anthropic && !strings.HasSuffix(path, "/v1") {
			path += "/v1"
		}
		path += "/models"
	}
	u.Path = path
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func collectModelIDs(items []modelListItem) []string {
	seen := make(map[string]struct{}, len(items))
	models := make([]string, 0, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = strings.TrimSpace(item.Name)
		}
		if id == "" {
			id = strings.TrimSpace(item.DisplayName)
		}
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	return models
}

func validateLocalJSONRequest(r *http.Request) (int, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return http.StatusUnsupportedMediaType, errors.New("content type must be application/json")
	}
	origin := r.Header.Get("Origin")
	originURL, err := url.Parse(origin)
	if err != nil || origin == "" || originURL.Scheme == "" || originURL.Host == "" ||
		originURL.User != nil || originURL.Path != "" || originURL.RawQuery != "" || originURL.Fragment != "" {
		return http.StatusForbidden, errors.New("request origin is not allowed")
	}

	expectedScheme := "http"
	if r.TLS != nil {
		expectedScheme = "https"
	}
	if !strings.EqualFold(originURL.Scheme, expectedScheme) || !strings.EqualFold(originURL.Host, r.Host) {
		return http.StatusForbidden, errors.New("request origin is not allowed")
	}
	return 0, nil
}

func isLoopbackHost(rawHost string) bool {
	u, err := url.Parse("http://" + rawHost)
	if err != nil || u.Host != rawHost || u.User != nil || u.Path != "" {
		return false
	}
	hostname := u.Hostname()
	if strings.EqualFold(hostname, "localhost") {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

// hasConfigToken reports whether the request carries the cookie matching the
// armed token. With no token armed (a Handler built directly, e.g. in tests)
// there is nothing to check, so it passes.
func (h *Handler) hasConfigToken(r *http.Request) bool {
	if h.configToken == "" {
		return true
	}
	c, err := r.Cookie(configTokenCookie)
	return err == nil && c.Value == h.configToken
}

func readConfigDoc(path string) (*ConfigDoc, error) {
	doc := &ConfigDoc{}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return doc, nil
		}
		return nil, err
	}
	if err := yaml.Unmarshal(data, doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func validateConfigDoc(doc *ConfigDoc) error {
	if len(doc.Models) == 0 {
		return errors.New("at least one model is required")
	}
	hasDefault := false
	for i := range doc.Models {
		m := &doc.Models[i]
		if m.Name == "" {
			return fmt.Errorf("model %d has no name", i+1)
		}
		if !m.Default {
			continue
		}
		if hasDefault {
			return errors.New("only one model may be marked default")
		}
		hasDefault = true
		if m.APIKey == "" {
			return fmt.Errorf("default model %q is missing api_key", m.Name)
		}
	}
	if !hasDefault {
		doc.Models[0].Default = true
		if doc.Models[0].APIKey == "" {
			return fmt.Errorf("default model %q is missing api_key", doc.Models[0].Name)
		}
	}
	// The jev: section is validated at save time so a typo'd provider
	// is rejected here with a clear message; the runtime resolver stays
	// lenient (unknown provider = off, debuglog note) so a hand-edited
	// config.yaml never bricks the harness.
	if doc.Jev != nil {
		switch strings.TrimSpace(doc.Jev.Provider) {
		case "", "api", "ollama":
		default:
			return fmt.Errorf("jev.provider must be \"api\" or \"ollama\" (got %q)", doc.Jev.Provider)
		}
		if doc.Jev.TimeoutSec < 0 {
			return errors.New("jev.timeout_sec must be a positive number of seconds")
		}
	}
	return nil
}

func writeConfigDoc(path string, doc *ConfigDoc) error {
	data, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	// config.yaml holds provider API keys: owner-only read/write (0600).
	// WriteFile applies the mode only on creation, so a pre-existing 0644
	// file would keep it — the chmod afterwards enforces 0600 either way.
	if cur, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".bak", cur, 0o600); err != nil {
			return fmt.Errorf("backup config: %w", err)
		}
		if err := os.Chmod(path+".bak", 0o600); err != nil {
			return fmt.Errorf("backup config perms: %w", err)
		}
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func writeConfigJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func writeConfigErr(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// Start launches the config editor webserver and returns the listener address
// plus a stop function. The caller owns the goroutine lifetime.
func Start(ctx context.Context, configPath string) (string, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}

	page, err := loadConfigHTML()
	if err != nil {
		return "", nil, fmt.Errorf("read config html: %w", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	addr := ln.Addr().(*net.TCPAddr)
	pageURL := fmt.Sprintf("http://127.0.0.1:%d/", addr.Port)

	// Arm a per-run token: the editor page sets it as an HttpOnly cookie, and
	// every /api/* request must replay it. Loopback binding alone would let
	// any local process read/write the config (API keys included); the cookie
	// is the one credential a raw local caller does not have.
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		_ = ln.Close()
		return "", nil, fmt.Errorf("config token: %w", err)
	}

	srv := &http.Server{
		Handler:           &Handler{ConfigPath: configPath, configHTML: page, configToken: hex.EncodeToString(token)},
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	stopped := make(chan struct{})
	stop := func() {
		_ = srv.Close()
		<-stopped
	}

	go func() {
		defer close(stopped)
		select {
		case err := <-errc:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				fmt.Fprintf(os.Stderr, "config server error: %v\n", err)
			}
		case <-ctx.Done():
			_ = srv.Shutdown(context.Background())
		}
	}()

	return pageURL, stop, nil
}

func locateConfigHTML() (string, error) {
	start, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	dir := start
	for {
		for _, rel := range []string{"config.html", filepath.Join("internal", "configserver", "config.html")} {
			candidate := filepath.Join(dir, rel)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("config.html not found from %s", start)
}

// OpenBrowser best-effort opens url in the default browser.
func OpenBrowser(ctx context.Context, url string) {
	if ctx == nil {
		ctx = context.Background()
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", url)
	case "linux":
		cmd = exec.CommandContext(ctx, "xdg-open", url)
	default:
		return
	}
	_ = cmd.Start()
}
