import type { ComponentChildren } from 'preact';
import { t } from './i18n';

// Shared form primitives for the settings editor — the Tailwind rendering
// of the old config.html page's .panel / .field / .toggle-row anatomy, using
// the chat UI's palette tokens (paper/ink/hairline/seal/cinnabar).

export const inputCls =
  'mt-0.5 w-full px-2 py-1.5 text-sm bg-paper border border-hairline rounded-sm outline-none focus:border-seal';
export const labelCls = 'block';
// Label and help are block-level: as inline spans they flowed onto one
// line ("API Key Hidden by default; click Show…") instead of stacking.
export const labelSpanCls = 'block text-xs font-medium text-ink';
export const helpCls = 'block mt-0.5 text-xs text-ink-muted';

// Panel is one titled block inside a group: heading + help text, then body.
export function Panel({
  titleKey,
  helpKey,
  children,
}: {
  titleKey: string;
  helpKey?: string;
  children: ComponentChildren;
}) {
  return (
    <section className="border-b border-hairline py-5 first:pt-1 last:border-b-0">
      <h3 className="font-serif text-base font-semibold text-ink">{t(titleKey)}</h3>
      {helpKey && <p className="mt-0.5 max-w-prose text-xs text-ink-muted">{t(helpKey)}</p>}
      <div className="mt-3 space-y-4">{children}</div>
    </section>
  );
}

// Field wraps a labeled control with its help text. `unit` renders the small
// trailing unit the old page showed (e.g. "seconds").
export function Field({
  labelKey,
  helpKey,
  unit,
  children,
}: {
  labelKey: string;
  helpKey?: string;
  unit?: string;
  children: ComponentChildren;
}) {
  return (
    <label className={labelCls}>
      <span className={labelSpanCls}>
        {t(labelKey)}
        {unit && <span className="ml-1.5 text-xs font-normal text-ink-muted">{unit}</span>}
      </span>
      {helpKey && <span className={helpCls}>{t(helpKey)}</span>}
      {children}
    </label>
  );
}

export function TextInput({
  value,
  onInput,
  placeholder,
  type = 'text',
  id,
}: {
  value: string;
  onInput: (v: string) => void;
  placeholder?: string;
  type?: string;
  id?: string;
}) {
  return (
    <input
      id={id}
      type={type}
      value={value}
      onInput={e => onInput((e.target as HTMLInputElement).value)}
      placeholder={placeholder}
      autoComplete="off"
      spellcheck={false}
      className={inputCls}
    />
  );
}

export function TextArea({
  value,
  onInput,
  rows = 3,
}: {
  value: string;
  onInput: (v: string) => void;
  rows?: number;
}) {
  return (
    <textarea
      value={value}
      onInput={e => onInput((e.target as HTMLTextAreaElement).value)}
      rows={rows}
      className={inputCls + ' font-mono text-xs'}
    />
  );
}

export function Select({
  value,
  options,
  onChange,
}: {
  value: string;
  options: { value: string; labelKey: string }[];
  onChange: (v: string) => void;
}) {
  return (
    <select
      value={value}
      onChange={e => onChange((e.target as HTMLSelectElement).value)}
      className={inputCls}
    >
      {options.map(o => (
        <option key={o.value} value={o.value}>
          {t(o.labelKey)}
        </option>
      ))}
    </select>
  );
}

// ToggleRow is the old page's .toggle-row: checkbox + title + help, with a
// danger variant (cinnabar accent) for the risky toggles.
export function ToggleRow({
  titleKey,
  helpKey,
  checked,
  onChange,
  danger,
}: {
  titleKey: string;
  helpKey?: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  danger?: boolean;
}) {
  return (
    <label className="flex cursor-pointer items-start gap-2.5">
      <input
        type="checkbox"
        checked={checked}
        onChange={e => onChange(e.currentTarget.checked)}
        className={'mt-0.5 h-4 w-4 ' + (danger ? 'accent-cinnabar' : 'accent-seal')}
      />
      <span className="min-w-0">
        <span className={'block text-sm ' + (danger ? 'text-cinnabar' : 'text-ink')}>
          {t(titleKey)}
        </span>
        {helpKey && <span className={helpCls}>{t(helpKey)}</span>}
      </span>
    </label>
  );
}

// RadioRow is the old page's radio field (e.g. memory write path).
export function RadioRow({
  labelKey,
  helpKey,
  value,
  options,
  onChange,
}: {
  labelKey: string;
  helpKey?: string;
  value: string;
  options: { value: string; labelKey: string }[];
  onChange: (v: string) => void;
}) {
  return (
    <fieldset>
      <legend className={labelSpanCls}>{t(labelKey)}</legend>
      {helpKey && <p className={helpCls}>{t(helpKey)}</p>}
      <div className="mt-1.5 space-y-1">
        {options.map(o => (
          <label key={o.value} className="flex cursor-pointer items-center gap-2 text-sm text-ink">
            <input
              type="radio"
              checked={value === o.value}
              onChange={() => onChange(o.value)}
              className="accent-seal"
            />
            {t(o.labelKey)}
          </label>
        ))}
      </div>
    </fieldset>
  );
}