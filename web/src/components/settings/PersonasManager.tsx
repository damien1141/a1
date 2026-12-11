import { useCallback, useEffect, useState } from 'preact/hooks';
import { t } from './i18n';
import { Panel, Field, TextInput, TextArea, Select, ToggleRow, inputCls } from './ui';

// PersonasManager: live persona registry over /api/personas (CRUD) and
// /api/personas/active (switch). Immediate-save semantics — the config save
// footer does not cover this panel, exactly like the old page.
//
// Ported row semantics: builtin personas get no Delete button; the editor
// covers name/tagline/emoji/prompt/override + per-persona model, permission
// mode, and memory model (model lists come from /api/models, with an
// "Inherit (global config)" blank option).

interface PersonaDTO {
  id: string;
  name: string;
  tagline?: string;
  emoji?: string;
  prompt?: string;
  overrideSystemPrompt?: boolean;
  builtin?: boolean;
  isActive?: boolean;
  model?: string;
  permissionMode?: string;
  memoryModel?: string;
}

interface ModelInfo {
  name: string;
  contextWindow?: number;
}

interface EditorState {
  editingId: string | null;
  name: string;
  tagline: string;
  emoji: string;
  prompt: string;
  override: boolean;
  model: string;
  permission: string;
  memoryModel: string;
}

const EMPTY_EDITOR: EditorState = {
  editingId: null,
  name: '',
  tagline: '',
  emoji: '',
  prompt: '',
  override: false,
  model: '',
  permission: '',
  memoryModel: '',
};

export function PersonasManager() {
  const [personas, setPersonas] = useState<PersonaDTO[] | null>(null);
  const [models, setModels] = useState<ModelInfo[]>([]);
  const [failed, setFailed] = useState(false);
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<{ text: string; error: boolean } | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await fetch('/api/personas');
      if (!res.ok) {
        setFailed(true);
        return;
      }
      setFailed(false);
      const body = await res.json();
      setPersonas((body.personas || []) as PersonaDTO[]);
    } catch {
      setFailed(true);
    }
  }, []);

  useEffect(() => {
    load();
    fetch('/api/models')
      .then(r => (r.ok ? r.json() : []))
      .then((ms: ModelInfo[]) => setModels(Array.isArray(ms) ? ms : []))
      .catch(() => setModels([]));
  }, [load]);

  const edit = (p: PersonaDTO) => {
    setEditor({
      editingId: p.id,
      name: p.name,
      tagline: p.tagline || '',
      emoji: p.emoji || '',
      prompt: p.prompt || '',
      override: !!p.overrideSystemPrompt,
      model: p.model || '',
      permission: p.permissionMode || '',
      memoryModel: p.memoryModel || '',
    });
    setStatus(null);
  };

  const save = async () => {
    if (!editor || busy) return;
    const name = editor.name.trim();
    if (!name) {
      setStatus({ text: t('personaNameRequired'), error: true });
      return;
    }
    setBusy(true);
    setStatus(null);
    const input = {
      name,
      tagline: editor.tagline.trim(),
      emoji: editor.emoji.trim() || '🧭',
      hue: 200,
      prompt: editor.prompt,
      overrideSystemPrompt: editor.override,
      model: editor.model,
      permissionMode: editor.permission,
      memoryEnabled: false,
      memoryModel: editor.memoryModel,
    };
    try {
      const res = await fetch(
        editor.editingId
          ? '/api/personas/' + encodeURIComponent(editor.editingId)
          : '/api/personas',
        {
          method: editor.editingId ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(input),
        },
      );
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        setStatus({ text: (body.error || t('statusServerError')), error: true });
        return;
      }
      setEditor(null);
      await load();
      setStatus({ text: t('personaSaved'), error: false });
    } catch (err) {
      setStatus({ text: t('personaSaveFailedPrefix') + String(err), error: true });
    } finally {
      setBusy(false);
    }
  };

  const remove = async (id: string) => {
    if (busy) return;
    setBusy(true);
    setStatus(null);
    try {
      const res = await fetch('/api/personas/' + encodeURIComponent(id), { method: 'DELETE' });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setStatus({ text: body.error || t('statusServerError'), error: true });
        return;
      }
      await load();
    } catch (err) {
      setStatus({ text: t('personaSaveFailedPrefix') + String(err), error: true });
    } finally {
      setBusy(false);
    }
  };

  const activate = async (id: string) => {
    if (busy) return;
    setBusy(true);
    setStatus(null);
    try {
      const res = await fetch('/api/personas/active', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setStatus({ text: body.error || t('personaSwitchFailed'), error: true });
        return;
      }
      await load();
    } catch (err) {
      setStatus({ text: t('personaSwitchFailed') + ': ' + String(err), error: true });
    } finally {
      setBusy(false);
    }
  };

  const modelOptions = (
    <>
      <option value="">{t('personaInheritModel')}</option>
      {models.map(m => (
        <option key={m.name} value={m.name}>
          {m.name + (m.contextWindow && m.contextWindow > 0 ? ` — ${Math.round(m.contextWindow / 1000)}K ctx` : '')}
        </option>
      ))}
    </>
  );

  return (
    <Panel titleKey="personasHeading" helpKey="personasHelp">
      {failed && <p className="text-sm text-cinnabar">{t('statusServerError')}</p>}

      {personas && (
        <ul className="space-y-1.5">
          {personas.map(p => (
            <li
              key={p.id}
              className={
                'flex flex-wrap items-center gap-2 rounded-md border px-2.5 py-1.5 ' +
                (p.isActive ? 'border-seal bg-seal/5' : 'border-hairline bg-paper')
              }
            >
              <span className="font-mono text-sm text-ink">
                {(p.emoji ? p.emoji + ' ' : '') + p.name}
                {p.isActive && <span className="text-ink-muted"> · {t('personaActive')}</span>}
              </span>
              {p.builtin && (
                <span className="rounded-full bg-paper-sunk px-1.5 py-0.5 text-[10px] uppercase text-ink-muted">
                  {t('personaBuiltin')}
                </span>
              )}
              <span className="ml-auto flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => activate(p.id)}
                  disabled={busy}
                  className="rounded-md border border-hairline px-2 py-0.5 text-xs text-ink hover:border-ink-light disabled:opacity-50"
                >
                  {t('personaSpeakAs')}
                </button>
                <button
                  type="button"
                  onClick={() => edit(p)}
                  disabled={busy}
                  className="rounded-md border border-hairline px-2 py-0.5 text-xs text-ink hover:border-ink-light disabled:opacity-50"
                >
                  {t('personaEdit')}
                </button>
                {!p.builtin && (
                  <button
                    type="button"
                    onClick={() => remove(p.id)}
                    disabled={busy}
                    className="rounded-md border border-cinnabar/40 px-2 py-0.5 text-xs text-cinnabar hover:bg-cinnabar/10 disabled:opacity-50"
                  >
                    {t('personaDelete')}
                  </button>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}

      {status && (
        <p className={'text-sm ' + (status.error ? 'text-cinnabar' : 'text-moss')}>{status.text}</p>
      )}

      {!editor ? (
        <button
          type="button"
          onClick={() => { setEditor({ ...EMPTY_EDITOR }); setStatus(null); }}
          className="rounded-md border border-hairline px-3 py-1 text-[13px] text-ink hover:border-ink-light"
        >
          {t('personaAdd')}
        </button>
      ) : (
        <div className="space-y-3 rounded-lg border border-hairline bg-paper-card p-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <Field labelKey="personaNameLabel">
              <TextInput value={editor.name} onInput={v => setEditor({ ...editor, name: v })} />
            </Field>
            <Field labelKey="personaTaglineLabel">
              <TextInput value={editor.tagline} onInput={v => setEditor({ ...editor, tagline: v })} />
            </Field>
            <Field labelKey="personaEmojiLabel">
              <TextInput value={editor.emoji} onInput={v => setEditor({ ...editor, emoji: v })} />
            </Field>
          </div>
          <Field labelKey="personaPromptLabel">
            <TextArea
              value={editor.prompt}
              rows={5}
              onInput={v => setEditor({ ...editor, prompt: v })}
            />
          </Field>
          <ToggleRow
            titleKey="personaOverrideTitle"
            helpKey="personaOverrideHelp"
            checked={editor.override}
            onChange={v => setEditor({ ...editor, override: v })}
          />
          <Field labelKey="personaModelLabel">
            <select
              value={editor.model}
              onChange={e => setEditor({ ...editor, model: (e.target as HTMLSelectElement).value })}
              className={inputCls}
            >
              {modelOptions}
            </select>
          </Field>
          <Field labelKey="personaPermissionLabel">
            <Select
              value={editor.permission}
              options={[
                { value: '', labelKey: 'personaPermissionInherit' },
                { value: 'interactive', labelKey: 'modeInteractive' },
                { value: 'readonly', labelKey: 'modeReadonly' },
                { value: 'autopilot', labelKey: 'modeAutopilot' },
                { value: 'yolo', labelKey: 'modeYolo' },
              ]}
              onChange={v => setEditor({ ...editor, permission: v })}
            />
          </Field>
          <Field labelKey="personaMemoryModelLabel">
            <select
              value={editor.memoryModel}
              onChange={e => setEditor({ ...editor, memoryModel: (e.target as HTMLSelectElement).value })}
              className={inputCls}
            >
              {modelOptions}
            </select>
          </Field>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={save}
              disabled={busy || !editor.name.trim()}
              className="rounded-md bg-seal px-3 py-1.5 text-[13px] font-semibold text-on-seal hover:bg-seal-hover disabled:opacity-50"
            >
              {t('personaSave')}
            </button>
            <button
              type="button"
              onClick={() => { setEditor(null); setStatus(null); }}
              className="rounded-md border border-hairline px-3 py-1.5 text-[13px] text-ink-muted hover:text-ink"
            >
              ✕
            </button>
          </div>
        </div>
      )}
    </Panel>
  );
}