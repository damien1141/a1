import { useCallback, useEffect, useRef, useState } from 'preact/hooks';
import { Modal } from '../Modal';
import { t, setSettingsLang, settingsLang } from './i18n';
import type { SettingsLang } from './i18n';
import {
  buildPayload,
  initFormFromDoc,
  DIRTY_KEYS_BY_GROUP,
  type ConfigDoc,
  type DirtyKey,
  type FormState,
} from './configDoc';
import { BehaviorGroup } from './BehaviorGroup';
import { CapabilitiesGroup } from './CapabilitiesGroup';
import { PersonalGroup } from './PersonalGroup';
import { SurfacesGroup } from './SurfacesGroup';
import { OverviewGroup } from './OverviewGroup';
import { ModelsGroup } from './ModelsGroup';

// SettingsEditor is the full config editor ported from the retired
// config.html page: grouped navigation over the same /api/config document,
// the same dirty-key merge semantics, the same en/zh dictionaries.
//
// The editing model mirrors MailAccountsEditor: a local working copy, one
// Save that persists the whole document, closing without saving discards.
// The quick SettingsPanel (kind:'settings') stays for model/think/agents
// memory/theme; this is the whole-file editor behind the palette's
// "Open config editor" verb and the /settings deep link.

export type SettingsGroup =
  | 'overview'
  | 'models'
  | 'behavior'
  | 'capabilities'
  | 'personal'
  | 'surfaces';

const GROUPS: { id: SettingsGroup; labelKey: string }[] = [
  { id: 'overview', labelKey: 'navOverview' },
  { id: 'models', labelKey: 'navModels' },
  { id: 'behavior', labelKey: 'navBehavior' },
  { id: 'capabilities', labelKey: 'navCapabilities' },
  { id: 'personal', labelKey: 'navPersonal' },
  { id: 'surfaces', labelKey: 'navSurfaces' },
];

interface Props {
  onClose: () => void;
}

const GROUP_IDS: string[] = GROUPS.map(g => g.id);

// validateForm — port of the old page's validateForm: first-failure wins,
// and the editor routes to the offending group so the focused field is
// actually visible (the old page's revealField equivalent).
interface ValidationFailure {
  group: SettingsGroup;
  focusId: string;
  text: string;
}

function positiveIntOk(value: string): boolean {
  const v = value.trim();
  return v === '' || (Number.isSafeInteger(Number(v)) && Number(v) > 0);
}

export function validateForm(form: FormState): ValidationFailure | null {
  for (let i = 0; i < form.models.length; i++) {
    const row = form.models[i];
    if (!row) continue;
    if (!row.name.trim()) {
      return { group: 'models', focusId: `model-name-${i}`, text: t('validateModelName', { n: i + 1 }) };
    }
    if (row.def && !row.key.trim()) {
      return { group: 'models', focusId: `model-key-${i}`, text: t('validateDefaultKey') };
    }
    if (!positiveIntOk(row.context)) {
      return {
        group: 'models',
        focusId: `model-context-${i}`,
        text: t('validatePositiveInt', { label: t('validateContextLabel', { n: i + 1 }) }),
      };
    }
  }
  if (!positiveIntOk(form.askTimeout)) {
    return { group: 'behavior', focusId: 'ask-timeout', text: t('validatePositiveInt', { label: t('validateAskTimeoutLabel') }) };
  }
  if (!positiveIntOk(form.jevTimeout)) {
    return { group: 'behavior', focusId: 'jev-timeout', text: t('validatePositiveInt', { label: t('jevTimeoutLabel') }) };
  }
  return null;
}

// Deep link parity with the old page: #/<group> selects the group on boot
// and every tab switch rewrites the hash, so a configured editor can be
// bookmarked per section.
function groupFromHash(): SettingsGroup {
  const m = location.hash.match(/^#\/([a-z]+)$/);
  return m && m[1] && GROUP_IDS.includes(m[1]) ? (m[1] as SettingsGroup) : 'overview';
}

export default function SettingsEditor({ onClose }: Props) {
  const [, setLangTick] = useState(0);
  const [group, setGroupRaw] = useState<SettingsGroup>(groupFromHash);
  const setGroup = (g: SettingsGroup) => {
    setGroupRaw(g);
    history.replaceState(null, '', '#/' + g);
  };
  const [doc, setDoc] = useState<ConfigDoc | null>(null);
  const [form, setForm] = useState<FormState | null>(null);
  const [dirtyKeys, setDirtyKeys] = useState<Set<DirtyKey>>(new Set());
  const [status, setStatus] = useState<{ text: string; level: 'info' | 'success' | 'error' | 'warning' }>({ text: '', level: 'info' });
  const [saving, setSaving] = useState(false);
  // changeVersion mirrors the old page's counter: markDirty bumps it, save()
  // captures it, and the post-save reload refuses to clobber newer edits.
  const changeVersion = useRef(0);
  const dirtyKeysRef = useRef(dirtyKeys);
  dirtyKeysRef.current = dirtyKeys;
  const changeVersionRef = useRef(changeVersion);

  const markDirty = useCallback((key: DirtyKey) => {
    changeVersion.current++;
    setDirtyKeys(prev => {
      const next = new Set(prev);
      next.add(key);
      return next;
    });
  }, []);

  // updateForm is the single write path group components use: it applies a
  // patch to the working copy and stamps the owning dirty key.
  const updateForm = useCallback((patch: Partial<FormState>, key: DirtyKey) => {
    setForm(prev => (prev ? { ...prev, ...patch } : prev));
    markDirty(key);
  }, [markDirty]);

  const load = useCallback(async (messageKey?: string, expectedVersion?: number) => {
    setStatus({ text: t('statusLoading'), level: 'info' });
    try {
      const res = await fetch('/api/config');
      const body = await res.json();
      if (!res.ok) {
        setStatus({ text: body.error || t('statusLoadFailed'), level: 'error' });
        return;
      }
      if (expectedVersion != null && changeVersion.current !== expectedVersion) {
        // The user edited while the save was in flight — the file on disk is
        // saved, but the working copy is newer. Say so instead of clobbering.
        setStatus({ text: t('statusSavedPending'), level: 'warning' });
        return;
      }
      const d = (body || {}) as ConfigDoc;
      setDoc(d);
      setForm(initFormFromDoc(d));
      changeVersion.current = 0;
      setDirtyKeys(new Set());
      setStatus({ text: t(messageKey || 'statusLoaded'), level: 'success' });
    } catch (err) {
      setStatus({ text: t('statusLoadFailedPrefix') + String(err), level: 'error' });
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const save = useCallback(async () => {
    if (saving || !form || !doc) return;
    const failure = validateForm(form);
    if (failure) {
      setGroup(failure.group);
      setStatus({ text: failure.text, level: 'error' });
      // Focus after the group switch renders; the field may live in a
      // group that was hidden a moment ago.
      requestAnimationFrame(() => {
        const el = document.getElementById(failure.focusId);
        if (el) el.focus();
      });
      return;
    }
    const payload = buildPayload(doc, form, dirtyKeysRef.current);
    const savedVersion = changeVersion.current;
    setSaving(true);
    setStatus({ text: t('statusSaving'), level: 'info' });
    try {
      const res = await fetch('/api/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const body = await res.json();
      if (!res.ok) {
        setStatus({
          text: t('statusSaveFailedPrefix') + ((body && body.error) || t('statusServerError')),
          level: 'error',
        });
        return;
      }
      await load('statusSaved', savedVersion);
    } catch (err) {
      setStatus({ text: t('statusSaveFailedPrefix') + String(err), level: 'error' });
    } finally {
      setSaving(false);
    }
  }, [saving, form, doc, load]);

  const switchLang = (l: SettingsLang) => {
    setSettingsLang(l);
    setLangTick(n => n + 1);
  };

  const hasUnsaved = dirtyKeys.size > 0;
  const groupIsDirty = (g: SettingsGroup) =>
    DIRTY_KEYS_BY_GROUP[g].some(k => dirtyKeys.has(k));

  return (
    <Modal
      title={t('pageTitle')}
      subtitle={t('pageLede')}
      size="xl"
      onClose={onClose}
      footer={
        <div className="flex items-center gap-3">
          <span
            className={
              'min-w-0 flex-1 truncate text-[13px] ' +
              (status.level === 'error'
                ? 'text-cinnabar'
                : status.level === 'warning'
                  ? 'text-tool'
                  : status.level === 'success'
                    ? 'text-moss'
                    : 'text-ink-muted')
            }
            role="status"
          >
            {status.text}
          </span>
          {doc && doc.path && (
            <span className="truncate font-mono text-xs text-ink-muted" title={doc.path}>
              {doc.path}
            </span>
          )}
          <button
            type="button"
            onClick={save}
            disabled={!hasUnsaved || saving || !form}
            className={
              'rounded-md px-4 py-1.5 text-[13px] font-semibold transition-colors ' +
              (hasUnsaved && !saving && form
                ? 'bg-seal text-on-seal hover:bg-seal-hover'
                : 'cursor-not-allowed bg-paper-sunk text-ink-muted')
            }
          >
            {t(hasUnsaved ? 'saveChanges' : 'saveConfig')}
          </button>
        </div>
      }
    >
      <div className="flex h-full min-h-0 flex-col">
        <nav
          className="flex flex-wrap gap-1.5 border-b border-hairline px-4 pt-3 pb-3"
          aria-label={t('pageTitle')}
        >
          {GROUPS.map(g => {
            const active = g.id === group;
            return (
              <button
                key={g.id}
                type="button"
                data-group={g.id}
                onClick={() => setGroup(g.id)}
                aria-current={active ? 'page' : undefined}
                className={
                  'settings-tab flex items-center gap-1.5 rounded-full border px-3 py-1 text-[13px] transition-colors ' +
                  (active
                    ? 'border-seal bg-seal/10 font-semibold text-seal'
                    : 'border-hairline bg-paper-card text-ink-muted hover:border-ink-light hover:text-ink')
                }
              >
                <span>{t(g.labelKey)}</span>
                {groupIsDirty(g.id) && (
                  <span
                    className="h-[7px] w-[7px] shrink-0 rounded-full bg-cinnabar"
                    aria-hidden="true"
                  />
                )}
              </button>
            );
          })}
          <button
            type="button"
            onClick={() => switchLang(settingsLang() === 'zh' ? 'en' : 'zh')}
            className="ml-auto rounded-full border border-hairline bg-paper-card px-3 py-1 text-[13px] text-ink-muted hover:border-ink-light hover:text-ink"
          >
            {settingsLang() === 'zh' ? 'EN' : '中文'}
          </button>
        </nav>

        <div className="min-h-0 flex-1 overflow-y-auto px-4 pt-4">
          {form ? (
            group === 'overview' ? <OverviewGroup />
            : group === 'models' ? <ModelsGroup form={form} updateForm={updateForm} />
            : group === 'behavior' ? <BehaviorGroup form={form} updateForm={updateForm} />
            : group === 'capabilities' ? <CapabilitiesGroup form={form} updateForm={updateForm} />
            : group === 'personal' ? <PersonalGroup form={form} updateForm={updateForm} />
            : group === 'surfaces' ? <SurfacesGroup form={form} updateForm={updateForm} />
            : <GroupPlaceholder group={group} markDirty={markDirty} />
          ) : (
            <div className="rounded-lg border border-hairline bg-paper-card p-5 text-sm text-ink-muted">
              {t('statusLoading')}
            </div>
          )}
        </div>
      </div>
    </Modal>
  );
}

interface GroupProps {
  group: SettingsGroup;
  markDirty: (key: DirtyKey) => void;
}

// GroupPlaceholder stands in for the real panels until each group is ported
// (step 4). The stamp button exercises the dirty model: pressing it marks
// the group's first dirty key, lighting the tab dot — enough to verify the
// dirty wiring before the real forms exist.
function GroupPlaceholder({ group, markDirty }: GroupProps) {
  const probeKey = DIRTY_KEYS_BY_GROUP[group][0];
  return (
    <div className="space-y-3">
      <div className="rounded-lg border border-hairline bg-paper-card p-5 text-sm text-ink-muted">
        {group} — pending port
      </div>
      {probeKey && (
        <button
          type="button"
          className="rounded border border-hairline px-2 py-1 text-xs text-ink-muted hover:text-ink"
          onClick={() => markDirty(probeKey)}
        >
          stamp dirty: {probeKey}
        </button>
      )}
    </div>
  );
}