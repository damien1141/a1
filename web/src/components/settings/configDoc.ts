// Data layer for the settings editor — a faithful port of the retired
// config.html page's form model:
//
//   initFormFromDoc(doc)  ≈ the old load() populate section
//   buildPayload(doc, form, dirty)  ≈ the old buildPayload()
//   DirtyKey              ≈ the old `dirty` object's keys
//
// The save contract is a dirty-key merge: every section is either replaced
// from form state (when its key is dirty) or round-tripped verbatim from
// the loaded document. A field the old page read from the form regardless
// of dirty flags (permissions.sandbox, sandboxNetwork, and permissions.bash
// when the toggle is on) keeps that behavior here. Getting this file wrong
// silently corrupts config.yaml on save — it is the highest-risk module in
// the port, so it stays a pure, side-effect-free mirror of the original.

import type { SettingsGroup } from './SettingsEditor';

// ---------------------------------------------------------------------------
// Document shape (the JSON /api/config serves and /api/config accepts)
// ---------------------------------------------------------------------------

export interface ModelRowDoc {
  name?: string;
  description?: string | null;
  apiKeys?: string[] | null;
  apiKey?: string | null;
  baseUrl?: string | null;
  api?: string | null;
  thinkEnabled?: boolean | null;
  thinkLevel?: string | null;
  contextWindow?: number | null;
  imageEnabled?: boolean | null;
  personalRead?: boolean | null;
  personalWrite?: boolean | null;
  headers?: Record<string, string> | null;
  default?: boolean;
}

export interface ConfigDoc {
  path?: string;
  models?: ModelRowDoc[];
  skillPath?: string | null;
  agents?: {
    enabled?: boolean;
    models?: {
      explore?: string | null;
      review?: string | null;
      worker?: string | null;
      candidates?: {
        explore?: string[];
        review?: string[];
        worker?: string[];
      };
    };
  } | null;
  permissions?: {
    mode?: string | null;
    workspaceOnlyWrites?: boolean | null;
    askTimeoutSec?: number | null;
    dangerouslyAllowAll?: boolean | null;
    sandbox?: string | null;
    sandboxNetwork?: string | null;
    bash?: { default?: string | null; allow?: string[]; deny?: string[] } | null;
  };
  tools?: { maxToolCalls?: number | null } | null;
  semanticSearch?: { enabled?: boolean; ollamaBaseUrl?: string | null; embeddingModel?: string | null } | null;
  memory?: { extractor?: string | null; dedupeBand?: string | null; completionNudge?: string | null } | null;
  matrix?: { homeserver?: string | null; room?: string | null; user?: string | null; accessToken?: string | null; password?: string | null } | null;
  stoat?: { token?: string | null; channel?: string | null } | null;
  discord?: { token?: string | null; channel?: string | null; gateway?: string | null } | null;
  usage?: { provider?: string; apiKey?: string | null; refreshSec?: number | null; monthlyBudgetUsd?: number | null } | null;
  compaction?: { mode?: string } | null;
  learning?: { enabled?: boolean; skillsEnabled?: boolean; memoryEnabled?: boolean; intervalTurns?: number | null } | null;
  search?: { searxngUrl?: string | null } | null;
  jev?: {
    provider?: string | null;
    apiKey?: string | null;
    baseUrl?: string | null;
    model?: string | null;
    ollamaBaseUrl?: string | null;
    timeoutSec?: number | null;
  } | null;
  browser?: { profiles?: string[]; proxy?: string | null } | null;
  ui?: { autoExpandToolOutput?: boolean } | null;
  web?: { autoNameSessions?: boolean; darkMode?: boolean | null } | null;
  personal?: { enabled?: boolean; calendarDir?: string | null; mailDir?: string | null } | null;
  personas?: unknown;
  checks?: unknown;
  schedules?: unknown;
  [key: string]: unknown;
}

// ---------------------------------------------------------------------------
// Dirty keys — exact mirror of the old page's `dirty` object, plus the two
// keys markDirty() creates dynamically (autoExpand, autoName).
// ---------------------------------------------------------------------------

export type DirtyKey =
  | 'models' | 'mode' | 'askTimeout' | 'wow' | 'daa' | 'sandbox' | 'tools'
  | 'skillPath' | 'bash' | 'semantic' | 'search' | 'learning' | 'compaction'
  | 'usage' | 'memory' | 'bridges' | 'agents' | 'jev' | 'browser'
  | 'personal' | 'autoExpand' | 'autoName';

// Which dirty keys belong to which nav group — drives the tab dirty dots.
export const DIRTY_KEYS_BY_GROUP: Record<SettingsGroup, DirtyKey[]> = {
  overview: [],
  models: ['models', 'usage'],
  behavior: ['mode', 'askTimeout', 'wow', 'daa', 'sandbox', 'tools', 'bash', 'compaction', 'learning', 'jev'],
  capabilities: ['skillPath', 'semantic', 'search', 'browser'],
  personal: ['memory', 'personal'],
  surfaces: ['bridges', 'autoExpand', 'autoName'],
};

// ---------------------------------------------------------------------------
// Form state — every field the old buildPayload() reads, as plain values.
// ---------------------------------------------------------------------------

export interface HeaderRow {
  name: string;
  value: string;
}

export interface ModelRowForm {
  name: string;
  key: string;
  base: string;
  api: string;
  thinkLevel: string;
  thinkEnabled: boolean;
  thinkEnabledTouched: boolean;
  origThinkEnabled: boolean | null;
  context: string;
  image: boolean;
  imageTouched: boolean;
  origImageEnabled: boolean | null;
  apiKeys: string;
  description: string;
  personalRead: boolean;
  personalReadTouched: boolean;
  origPersonalRead: boolean | null;
  personalWrite: boolean;
  personalWriteTouched: boolean;
  origPersonalWrite: boolean | null;
  headers: HeaderRow[];
  def: boolean;
}

export interface FormState {
  skillPath: string;
  // permissions
  mode: string;
  askTimeout: string;
  wow: boolean;
  daa: boolean;
  sandbox: string;
  sandboxNetwork: string;
  maxToolCalls: string;
  bashOn: boolean;
  bashDefault: string;
  bashAllow: string;
  bashDeny: string;
  // capabilities
  semanticEnabled: boolean;
  semanticOllamaBaseUrl: string;
  semanticEmbeddingModel: string;
  searchSearxngUrl: string;
  browserProfiles: string;
  browserProxy: string;
  // agents
  agentsEnabled: boolean;
  agentsExplore: string;
  agentsReview: string;
  agentsWorker: string;
  agentsCandidatesExplore: string;
  agentsCandidatesReview: string;
  agentsCandidatesWorker: string;
  // behavior extras
  compactionMode: string;
  learningEnabled: boolean;
  learningSkills: boolean;
  learningMemory: boolean;
  learningInterval: string;
  jevProvider: string;
  jevApiKey: string;
  jevBaseURL: string;
  jevApiModel: string;
  jevOllamaModel: string;
  jevOllamaBaseURL: string;
  jevTimeout: string;
  // usage & spend
  usageProvider: string;
  usageApiKey: string;
  usageRefresh: string;
  usageBudget: string;
  // memory
  memoryExtractor: string;
  memoryDedupeBand: string;
  memoryCompletionNudge: string;
  // bridges
  matrixHomeserver: string;
  matrixRoom: string;
  matrixUser: string;
  matrixToken: string;
  matrixPassword: string;
  stoatToken: string;
  stoatChannel: string;
  discordToken: string;
  discordChannel: string;
  discordGateway: string;
  // surfaces
  autoExpand: boolean;
  autoNameSessions: boolean;
  // personal
  personalEnabled: boolean;
  personalCalendarDir: string;
  personalMailDir: string;
  // models
  models: ModelRowForm[];
}

// ---------------------------------------------------------------------------
// Helpers — mirrors of the old page's utilities.
// ---------------------------------------------------------------------------

export function splitLines(value: string): string[] {
  return String(value || '').split('\n').map(s => s.trim()).filter(Boolean);
}

export function splitList(text: string): string[] | null {
  const parts = String(text || '').split(',').map(p => p.trim()).filter(Boolean);
  return parts.length ? parts : null;
}

export function readOptionalInteger(value: string): number | null {
  return String(value || '').trim() ? Number(value) : null;
}

function joinList(a: unknown): string {
  return Array.isArray(a) ? a.join(', ') : '';
}

// foldHeaders is the readHeaders() equivalent: blank names are skipped, an
// all-blank editor yields {} — an explicit clear the server honors.
function foldHeaders(rows: HeaderRow[]): Record<string, string> {
  const headers: Record<string, string> = {};
  for (const entry of rows) {
    const name = entry.name.trim();
    if (!name) continue;
    headers[name] = entry.value.trim();
  }
  return headers;
}

// ---------------------------------------------------------------------------
// initFormFromDoc — the old load() populate section, verbatim semantics.
// ---------------------------------------------------------------------------

export function initFormFromDoc(doc: ConfigDoc | null): FormState {
  const d = doc || {};
  const permissions = d.permissions || {};
  const bash = permissions.bash || {};
  const semantic = d.semanticSearch || {};
  const agents = d.agents || {};
  const agentsModels = agents.models || {};
  const agentsCands = agentsModels.candidates || {};
  const memory = d.memory || {};
  const matrix = d.matrix || {};
  const stoat = d.stoat || {};
  const discord = d.discord || {};
  const usageCfg = d.usage || {};
  const compaction = d.compaction || {};
  const learning = d.learning || {};
  const search = d.search || {};
  const jev = d.jev || {};
  const browser = d.browser || {};
  const ui = d.ui || {};
  const web = d.web || {};
  const personal = d.personal || {};

  const models: ModelRowForm[] = [];
  if (Array.isArray(d.models) && d.models.length > 0) {
    for (const value of d.models) models.push(rowFromDoc(value, models.length === 0));
  } else {
    // The old page always shows one row; the first row defaults on.
    models.push(rowFromDoc({}, true));
  }

  return {
    skillPath: d.skillPath || '',
    mode: permissions.mode || 'interactive',
    askTimeout: permissions.askTimeoutSec != null ? String(permissions.askTimeoutSec) : '120',
    wow: permissions.workspaceOnlyWrites != null ? permissions.workspaceOnlyWrites : true,
    daa: permissions.dangerouslyAllowAll != null ? permissions.dangerouslyAllowAll : false,
    sandbox: permissions.sandbox || '',
    sandboxNetwork: permissions.sandboxNetwork || '',
    maxToolCalls: d.tools?.maxToolCalls != null ? String(d.tools.maxToolCalls) : '',
    bashOn: !!permissions.bash,
    bashDefault: bash.default || 'ask',
    bashAllow: (bash.allow || []).join('\n'),
    bashDeny: (bash.deny || []).join('\n'),
    semanticEnabled: !!semantic.enabled,
    semanticOllamaBaseUrl: semantic.ollamaBaseUrl || '',
    semanticEmbeddingModel: semantic.embeddingModel || '',
    searchSearxngUrl: search.searxngUrl || '',
    browserProfiles: (browser.profiles || []).join('\n'),
    browserProxy: browser.proxy || '',
    agentsEnabled: agents.enabled !== false,
    agentsExplore: agentsModels.explore || '',
    agentsReview: agentsModels.review || '',
    agentsWorker: agentsModels.worker || '',
    agentsCandidatesExplore: joinList(agentsCands.explore),
    agentsCandidatesReview: joinList(agentsCands.review),
    agentsCandidatesWorker: joinList(agentsCands.worker),
    compactionMode: compaction.mode || 'jev',
    learningEnabled: !!learning.enabled,
    learningSkills: learning.enabled ? learning.skillsEnabled !== false : false,
    learningMemory: learning.enabled ? learning.memoryEnabled !== false : false,
    learningInterval: learning.intervalTurns != null ? String(learning.intervalTurns) : '',
    jevProvider: jev.provider || '',
    jevApiKey: jev.apiKey || '',
    jevBaseURL: jev.baseUrl || '',
    // Both model inputs paint the same jev.model key — the provider selects
    // whose meaning applies.
    jevApiModel: jev.model || '',
    jevOllamaModel: jev.model || '',
    jevOllamaBaseURL: jev.ollamaBaseUrl || '',
    jevTimeout: jev.timeoutSec != null ? String(jev.timeoutSec) : '',
    usageProvider: usageCfg.provider || 'none',
    usageApiKey: usageCfg.apiKey || '',
    usageRefresh: usageCfg.refreshSec != null ? String(usageCfg.refreshSec) : '',
    usageBudget: usageCfg.monthlyBudgetUsd != null ? String(usageCfg.monthlyBudgetUsd) : '',
    memoryExtractor: memory.extractor || '',
    memoryDedupeBand: memory.dedupeBand || '',
    memoryCompletionNudge: memory.completionNudge || '',
    matrixHomeserver: matrix.homeserver || '',
    matrixRoom: matrix.room || '',
    matrixUser: matrix.user || '',
    matrixToken: matrix.accessToken || '',
    matrixPassword: matrix.password || '',
    stoatToken: stoat.token || '',
    stoatChannel: stoat.channel || '',
    discordToken: discord.token || '',
    discordChannel: discord.channel || '',
    discordGateway: discord.gateway || '',
    // Absent defaults to true, so the box reflects the effective setting.
    autoExpand: ui.autoExpandToolOutput == null ? true : !!ui.autoExpandToolOutput,
    // Smart session names default to on when the key is absent.
    autoNameSessions: web.autoNameSessions == null ? true : !!web.autoNameSessions,
    personalEnabled: !!personal.enabled,
    personalCalendarDir: personal.calendarDir || '',
    personalMailDir: personal.mailDir || '',
    models,
  };
}

function rowFromDoc(value: ModelRowDoc, firstRow: boolean): ModelRowForm {
  const headers: HeaderRow[] = [];
  if (value.headers) {
    for (const [name, v] of Object.entries(value.headers)) headers.push({ name, value: v });
  }
  if (headers.length === 0) headers.push({ name: '', value: '' });
  return {
    name: value.name || '',
    key: value.apiKey || '',
    base: value.baseUrl || '',
    api: value.api || '',
    thinkLevel: value.thinkLevel || '',
    thinkEnabled: value.thinkEnabled != null ? value.thinkEnabled : false,
    thinkEnabledTouched: false,
    origThinkEnabled: value.thinkEnabled != null ? value.thinkEnabled : null,
    context: value.contextWindow != null ? String(value.contextWindow) : '',
    image: !!value.imageEnabled,
    imageTouched: false,
    origImageEnabled: value.imageEnabled != null ? value.imageEnabled : null,
    apiKeys: Array.isArray(value.apiKeys) ? value.apiKeys.join(', ') : '',
    description: value.description || '',
    personalRead: !!value.personalRead,
    personalReadTouched: false,
    origPersonalRead: value.personalRead != null ? value.personalRead : null,
    personalWrite: !!value.personalWrite,
    personalWriteTouched: false,
    origPersonalWrite: value.personalWrite != null ? value.personalWrite : null,
    headers,
    def: !!value.default || firstRow,
  };
}

// ---------------------------------------------------------------------------
// buildPayload — the old buildPayload(), verbatim semantics.
// ---------------------------------------------------------------------------

export function buildPayload(
  doc: ConfigDoc | null,
  form: FormState,
  dirty: Set<DirtyKey>,
): Record<string, unknown> {
  const orig = doc || {};
  const permissions = orig.permissions || {};
  const payload: Record<string, unknown> = {
    models: form.models.map(row => ({
      name: row.name.trim(),
      description: row.description.trim() || null,
      apiKeys: splitList(row.apiKeys),
      apiKey: row.key.trim(),
      baseUrl: row.base.trim(),
      api: row.api.trim() || null,
      thinkEnabled: row.thinkEnabledTouched ? row.thinkEnabled : row.origThinkEnabled,
      thinkLevel: row.thinkLevel.trim() || null,
      contextWindow: readOptionalInteger(row.context),
      imageEnabled: row.imageTouched ? row.image : row.origImageEnabled,
      personalRead: row.personalReadTouched ? row.personalRead : row.origPersonalRead,
      personalWrite: row.personalWriteTouched ? row.personalWrite : row.origPersonalWrite,
      headers: foldHeaders(row.headers),
      default: row.def,
    })),
    skillPath: dirty.has('skillPath') ? (form.skillPath.trim() || null) : (orig.skillPath != null ? orig.skillPath : null),
    agents: dirty.has('agents') ? {
      enabled: form.agentsEnabled,
      models: {
        explore: form.agentsExplore.trim() || null,
        review: form.agentsReview.trim() || null,
        worker: form.agentsWorker.trim() || null,
        candidates: {
          explore: splitList(form.agentsCandidatesExplore),
          review: splitList(form.agentsCandidatesReview),
          worker: splitList(form.agentsCandidatesWorker),
        },
      },
    } : (orig.agents != null ? orig.agents : null),
    permissions: {
      mode: dirty.has('mode') ? form.mode : (permissions.mode != null ? permissions.mode : null),
      workspaceOnlyWrites: dirty.has('wow') ? form.wow : (permissions.workspaceOnlyWrites != null ? permissions.workspaceOnlyWrites : null),
      askTimeoutSec: dirty.has('askTimeout') ? (readOptionalInteger(form.askTimeout) || null) : (permissions.askTimeoutSec != null ? permissions.askTimeoutSec : null),
      dangerouslyAllowAll: dirty.has('daa') ? form.daa : (permissions.dangerouslyAllowAll != null ? permissions.dangerouslyAllowAll : null),
      sandbox: form.sandbox.trim() || null,
      sandboxNetwork: form.sandboxNetwork.trim() || null,
    },
    tools: dirty.has('tools') ? {
      maxToolCalls: readOptionalInteger(form.maxToolCalls),
    } : (orig.tools != null ? orig.tools : null),
    semanticSearch: dirty.has('semantic') ? {
      enabled: form.semanticEnabled,
      ollamaBaseUrl: form.semanticOllamaBaseUrl.trim() || null,
      embeddingModel: form.semanticEmbeddingModel.trim() || null,
    } : (orig.semanticSearch != null ? orig.semanticSearch : null),
    memory: dirty.has('memory') ? {
      extractor: form.memoryExtractor || null,
      dedupeBand: form.memoryDedupeBand || null,
      completionNudge: form.memoryCompletionNudge || null,
    } : (orig.memory != null ? orig.memory : null),
    matrix: dirty.has('bridges') ? {
      homeserver: form.matrixHomeserver.trim() || null,
      room: form.matrixRoom.trim() || null,
      user: form.matrixUser.trim() || null,
      accessToken: form.matrixToken.trim() || null,
      password: form.matrixPassword.trim() || null,
    } : (orig.matrix != null ? orig.matrix : null),
    stoat: dirty.has('bridges') ? {
      token: form.stoatToken.trim() || null,
      channel: form.stoatChannel.trim() || null,
    } : (orig.stoat != null ? orig.stoat : null),
    discord: dirty.has('bridges') ? {
      token: form.discordToken.trim() || null,
      channel: form.discordChannel.trim() || null,
      gateway: form.discordGateway.trim() || null,
    } : (orig.discord != null ? orig.discord : null),
    usage: dirty.has('usage') ? {
      provider: form.usageProvider,
      apiKey: form.usageApiKey.trim() || null,
      refreshSec: readOptionalInteger(form.usageRefresh) || null,
      monthlyBudgetUsd: parseFloat(form.usageBudget) || null,
    } : (orig.usage != null ? orig.usage : null),
    compaction: dirty.has('compaction') ? {
      mode: form.compactionMode,
    } : (orig.compaction != null ? orig.compaction : null),
    learning: dirty.has('learning') ? {
      enabled: form.learningEnabled,
      skillsEnabled: form.learningSkills,
      memoryEnabled: form.learningMemory,
      intervalTurns: readOptionalInteger(form.learningInterval) || null,
    } : (orig.learning != null ? orig.learning : null),
    search: dirty.has('search') ? {
      searxngUrl: form.searchSearxngUrl.trim() || null,
    } : (orig.search != null ? orig.search : null),
    jev: dirty.has('jev') ? {
      provider: form.jevProvider || null,
      apiKey: form.jevApiKey.trim() || null,
      baseUrl: form.jevBaseURL.trim() || null,
      model: (form.jevProvider === 'ollama' ? form.jevOllamaModel : form.jevApiModel).trim() || null,
      ollamaBaseUrl: form.jevOllamaBaseURL.trim() || null,
      timeoutSec: readOptionalInteger(form.jevTimeout),
    } : (orig.jev != null ? orig.jev : null),
    browser: dirty.has('browser') ? {
      profiles: splitLines(form.browserProfiles),
      proxy: form.browserProxy.trim() || null,
    } : (orig.browser != null ? orig.browser : null),
    ui: dirty.has('autoExpand') ? {
      autoExpandToolOutput: form.autoExpand,
    } : (orig.ui != null ? orig.ui : { autoExpandToolOutput: true }),
    web: dirty.has('autoName') ? {
      autoNameSessions: form.autoNameSessions,
      // No theme form here — the chat UI's theme button owns darkMode.
      // Round-trip whatever the file had so saving the auto-name toggle
      // cannot reset the theme.
      darkMode: orig.web != null ? (orig.web.darkMode ?? null) : null,
    } : (orig.web != null ? orig.web : null),
    personal: dirty.has('personal') ? {
      enabled: form.personalEnabled,
      calendarDir: form.personalCalendarDir.trim() || null,
      mailDir: form.personalMailDir.trim() || null,
    } : (orig.personal != null ? orig.personal : null),
    personas: orig.personas != null ? orig.personas : null,
    // Checks + schedules have no form; round-trip whatever the file had so
    // a full-document save cannot wipe them.
    checks: orig.checks != null ? orig.checks : null,
    schedules: orig.schedules != null ? orig.schedules : null,
  };

  // bash: untouched + present → round-trip; toggle on → replace; toggle off
  // + dirty → omit the key entirely (the old page's removal path).
  const out = payload.permissions as Record<string, unknown>;
  if (permissions.bash && !dirty.has('bash')) {
    out.bash = permissions.bash;
  } else if (form.bashOn) {
    out.bash = {
      default: form.bashDefault || null,
      allow: splitLines(form.bashAllow),
      deny: splitLines(form.bashDeny),
    };
  }

  return payload;
}