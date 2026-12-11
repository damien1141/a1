import { useState } from 'preact/hooks';
import { t } from './i18n';
import { Panel, Field, TextInput, Select, ToggleRow, inputCls } from './ui';
import type { FormState, DirtyKey, HeaderRow, ModelRowForm } from './configDoc';

// ModelsGroup: the model row cards + usage & spend, ported from the old
// page's #models section. Row semantics kept verbatim:
//   - thinkEnabled/imageEnabled/personalRead/personalWrite carry a
//     touched/orig pair — untouched rows round-trip the loaded value even
//     if the user fiddles with other fields (buildPayload relies on it).
//   - exactly one row is the startup model (radio); the first row is the
//     fallback when the document has no default.
//   - remove is disabled at one row; add appends a non-default row.

interface Props {
  form: FormState;
  updateForm: (patch: Partial<FormState>, key: DirtyKey) => void;
}

const API_OPTIONS = [
  { value: '', labelKey: 'apiUnset' },
  { value: 'OpenAI', labelKey: 'apiOpenAI' },
  { value: 'OpenAIResponses', labelKey: 'apiOpenAIResponses' },
  { value: 'Anthropic', labelKey: 'apiAnthropic' },
  { value: 'Gemini', labelKey: 'apiGemini' },
];

const THINK_LEVELS = [
  { value: '', labelKey: 'thinkUnset' },
  { value: 'off', labelKey: 'thinkOff' },
  { value: 'minimal', labelKey: 'thinkMinimal' },
  { value: 'low', labelKey: 'thinkLow' },
  { value: 'medium', labelKey: 'thinkMedium' },
  { value: 'high', labelKey: 'thinkHigh' },
  { value: 'xhigh', labelKey: 'thinkXHigh' },
  { value: 'max', labelKey: 'thinkMax' },
];

export function ModelsGroup({ form, updateForm }: Props) {
  const rows = form.models;

  const patchRow = (i: number, patch: Partial<ModelRowForm>) => {
    const models = rows.map((r, idx) => (idx === i ? { ...r, ...patch } : r));
    updateForm({ models }, 'models');
  };

  const addRow = () => {
    const models = [...rows, {
      name: '', key: '', base: '', api: '', thinkLevel: '',
      thinkEnabled: false, thinkEnabledTouched: false, origThinkEnabled: null,
      context: '', image: false, imageTouched: false, origImageEnabled: null,
      apiKeys: '', description: '',
      personalRead: false, personalReadTouched: false, origPersonalRead: null,
      personalWrite: false, personalWriteTouched: false, origPersonalWrite: null,
      headers: [{ name: '', value: '' }],
      def: false,
    }];
    updateForm({ models }, 'models');
  };

  const removeRow = (i: number) => {
    if (rows.length <= 1) return;
    let models = rows.filter((_, idx) => idx !== i);
    // Mirror syncModelStates: if the default row went away, the first row
    // becomes the startup model.
    if (!models.some(r => r.def)) {
      models = models.map((r, idx) => (idx === 0 ? { ...r, def: true } : r));
    }
    updateForm({ models }, 'models');
  };

  const setDefault = (i: number) => {
    const models = rows.map((r, idx) => ({ ...r, def: idx === i }));
    updateForm({ models }, 'models');
  };

  const count = rows.length;

  return (
    <div className="space-y-0">
      <div className="flex items-start justify-between gap-3 border-b border-hairline py-4">
        <div>
          <h3 className="font-serif text-base font-semibold text-ink">
            {t('modelsHeading')}
            <span className="ml-2 text-xs font-normal text-ink-muted">
              {count === 1 ? t('modelCountOne') : t('modelCount', { n: count })}
            </span>
          </h3>
          <p className="mt-0.5 text-xs text-ink-muted">{t('modelsHelp')}</p>
        </div>
        <button
          type="button"
          onClick={addRow}
          className="shrink-0 rounded-md border border-hairline px-3 py-1 text-[13px] text-ink hover:border-ink-light"
        >
          {t('addModel')}
        </button>
      </div>

      <div className="space-y-4 py-4">
        {rows.map((row, i) => (
          <ModelRowCard
            key={i}
            row={row}
            index={i}
            canRemove={rows.length > 1}
            onPatch={patch => patchRow(i, patch)}
            onRemove={() => removeRow(i)}
            onSetDefault={() => setDefault(i)}
          />
        ))}
      </div>

      <UsagePanel form={form} updateForm={updateForm} />
    </div>
  );
}

interface RowCardProps {
  row: ModelRowForm;
  index: number;
  canRemove: boolean;
  onPatch: (patch: Partial<ModelRowForm>) => void;
  onRemove: () => void;
  onSetDefault: () => void;
}

function ModelRowCard({ row, index, canRemove, onPatch, onRemove, onSetDefault }: RowCardProps) {
  const [keyVisible, setKeyVisible] = useState(false);

  const patchHeaders = (headers: HeaderRow[]) => onPatch({ headers });

  return (
    <div
      className={
        'rounded-lg border p-4 ' +
        (row.def ? 'border-seal bg-seal/5' : 'border-hairline bg-paper-card')
      }
    >
      <div className="flex items-center justify-between gap-3">
        <label className="flex cursor-pointer items-center gap-2 text-sm text-ink">
          <input
            type="radio"
            name="default-model"
            checked={row.def}
            onChange={onSetDefault}
            className="accent-seal"
          />
          {row.def ? (
            <span className="rounded-full bg-seal px-2 py-0.5 text-xs font-semibold text-on-seal">
              {t('setStartupModel')}
            </span>
          ) : (
            <span className="text-xs text-ink-muted">{t('setStartupModel')}</span>
          )}
        </label>
        <button
          type="button"
          onClick={onRemove}
          disabled={!canRemove}
          title={canRemove ? t('removeModel') : t('keepOneModel')}
          className={
            'rounded-md border px-2 py-1 text-xs ' +
            (canRemove
              ? 'border-cinnabar/40 text-cinnabar hover:bg-cinnabar/10'
              : 'cursor-not-allowed border-hairline text-ink-muted')
          }
        >
          {t('removeModel')}
        </button>
      </div>

      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        <Field labelKey="modelName" helpKey="modelNameHelp">
          <TextInput id={`model-name-${index}`} value={row.name} placeholder={t('modelNamePlaceholder')} onInput={v => onPatch({ name: v })} />
        </Field>
        <Field labelKey="modelDescription" helpKey="modelDescriptionHelp">
          <TextInput
            value={row.description}
            placeholder={t('modelDescriptionPlaceholder')}
            onInput={v => onPatch({ description: v })}
          />
        </Field>
        <Field labelKey="apiKey" helpKey="apiKeyHelp">
          <div className="flex items-center gap-1.5">
            <TextInput
              id={`model-key-${index}`}
              value={row.key}
              type={keyVisible ? 'text' : 'password'}
              placeholder={t('apiKeyPlaceholder')}
              onInput={v => onPatch({ key: v })}
            />
            <button
              type="button"
              onClick={() => setKeyVisible(v => !v)}
              aria-pressed={keyVisible}
              className="shrink-0 rounded border border-hairline px-2 py-1 text-xs text-ink-muted hover:text-ink"
            >
              {t(keyVisible ? 'hideKey' : 'showKey')}
            </button>
          </div>
        </Field>
        <Field labelKey="apiKeysLabel" helpKey="apiKeysHelp">
          <TextInput
            value={row.apiKeys}
            placeholder={t('apiKeysPlaceholder')}
            onInput={v => onPatch({ apiKeys: v })}
          />
        </Field>
        <Field labelKey="apiBase" helpKey="apiBaseHelp">
          <TextInput value={row.base} placeholder={t('apiBasePlaceholder')} onInput={v => onPatch({ base: v })} />
        </Field>
        <Field labelKey="apiRouter" helpKey="apiRouterHelp">
          <Select value={row.api} options={API_OPTIONS} onChange={v => onPatch({ api: v })} />
        </Field>
        <Field labelKey="contextWindow" helpKey="contextWindowHelp">
          <TextInput id={`model-context-${index}`} value={row.context} type="number" onInput={v => onPatch({ context: v })} />
        </Field>
        <Field labelKey="thinkLevel" helpKey="thinkLevelHelp">
          <Select value={row.thinkLevel} options={THINK_LEVELS} onChange={v => onPatch({ thinkLevel: v })} />
        </Field>
      </div>

      <div className="mt-3 space-y-2.5">
        <ToggleRow
          titleKey="thinkEnabledLabel"
          helpKey="thinkEnabledHelp"
          checked={row.thinkEnabled}
          onChange={v => onPatch({ thinkEnabled: v, thinkEnabledTouched: true })}
        />
        <ToggleRow
          titleKey="imageEnabled"
          helpKey="imageEnabledHelp"
          checked={row.image}
          onChange={v => onPatch({ image: v, imageTouched: true })}
        />
        <ToggleRow
          titleKey="personalReadLabel"
          helpKey="personalReadHelp"
          checked={row.personalRead}
          onChange={v => onPatch({ personalRead: v, personalReadTouched: true })}
        />
        <ToggleRow
          titleKey="personalWriteLabel"
          helpKey="personalWriteHelp"
          checked={row.personalWrite}
          onChange={v => onPatch({ personalWrite: v, personalWriteTouched: true })}
        />
      </div>

      <div className="mt-3 border-t border-hairline pt-3">
        <div className="text-xs font-medium text-ink">{t('modelHeaders')}</div>
        <p className="mt-0.5 text-xs text-ink-muted">{t('modelHeadersHelp')}</p>
        <div className="mt-2 space-y-1.5">
          {row.headers.map((h, hi) => (
            <div key={hi} className="flex items-center gap-1.5">
              <input
                value={h.name}
                placeholder={t('headerNamePlaceholder')}
                onInput={e => {
                  const headers = row.headers.map((x, xi) =>
                    xi === hi ? { ...x, name: (e.target as HTMLInputElement).value } : x);
                  patchHeaders(headers);
                }}
                className={inputCls + ' !mt-0 font-mono text-xs'}
              />
              <span className="text-ink-muted">:</span>
              <input
                value={h.value}
                placeholder={t('headerValuePlaceholder')}
                onInput={e => {
                  const headers = row.headers.map((x, xi) =>
                    xi === hi ? { ...x, value: (e.target as HTMLInputElement).value } : x);
                  patchHeaders(headers);
                }}
                className={inputCls + ' !mt-0 font-mono text-xs'}
              />
              <button
                type="button"
                onClick={() => patchHeaders(row.headers.filter((_, xi) => xi !== hi))}
                title={t('removeHeader')}
                aria-label={t('removeHeader')}
                className="shrink-0 rounded border border-hairline px-1.5 py-1 text-xs text-ink-muted hover:text-cinnabar"
              >
                ✕
              </button>
            </div>
          ))}
          <button
            type="button"
            onClick={() => patchHeaders([...row.headers, { name: '', value: '' }])}
            className="rounded border border-hairline px-2 py-1 text-xs text-ink-muted hover:text-ink"
          >
            {t('addHeader')}
          </button>
        </div>
      </div>
    </div>
  );
}

function UsagePanel({ form, updateForm }: Props) {
  return (
    <Panel titleKey="usageHeading" helpKey="usageHelp">
      <Field labelKey="usageProviderLabel" helpKey="usageProviderHelp">
        <Select
          value={form.usageProvider}
          options={[
            { value: 'none', labelKey: 'usageProviderNone' },
            { value: 'nano-gpt', labelKey: 'usageProviderNano' },
          ]}
          onChange={v => updateForm({ usageProvider: v }, 'usage')}
        />
      </Field>
      <Field labelKey="usageApiKeyLabel" helpKey="usageApiKeyHelp">
        <TextInput value={form.usageApiKey} type="password" onInput={v => updateForm({ usageApiKey: v }, 'usage')} />
      </Field>
      <Field labelKey="usageRefreshLabel" helpKey="usageRefreshHelp" unit="seconds">
        <TextInput value={form.usageRefresh} type="number" onInput={v => updateForm({ usageRefresh: v }, 'usage')} />
      </Field>
      <Field labelKey="usageBudgetLabel" helpKey="usageBudgetHelp">
        <TextInput value={form.usageBudget} type="number" onInput={v => updateForm({ usageBudget: v }, 'usage')} />
      </Field>
    </Panel>
  );
}
