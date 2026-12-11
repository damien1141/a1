import { t } from './i18n';
import { Panel, Field, TextInput, ToggleRow, RadioRow } from './ui';
import { PersonasManager } from './PersonasManager';
import type { FormState, DirtyKey } from './configDoc';

// PersonalGroup: memory write paths and the personal-data master switch.
// Dirty keys: memory, personal.

interface Props {
  form: FormState;
  updateForm: (patch: Partial<FormState>, key: DirtyKey) => void;
}

export function PersonalGroup({ form, updateForm }: Props) {
  return (
    <div className="space-y-0">
      <Panel titleKey="memoryHeading" helpKey="memoryHelp">
        <RadioRow
          labelKey="memoryExtractorLabel"
          helpKey="memoryExtractorHelp"
          value={form.memoryExtractor}
          options={[
            { value: '', labelKey: 'memoryExtractorDefault' },
            { value: 'consolidation', labelKey: 'memoryExtractorConsol' },
          ]}
          onChange={v => updateForm({ memoryExtractor: v }, 'memory')}
        />
        <RadioRow
          labelKey="memoryDedupeLabel"
          helpKey="memoryDedupeHelp"
          value={form.memoryDedupeBand}
          options={[
            { value: '', labelKey: 'memoryDedupeMerge' },
            { value: 'log', labelKey: 'memoryDedupeLog' },
            { value: 'off', labelKey: 'memoryDedupeOff' },
          ]}
          onChange={v => updateForm({ memoryDedupeBand: v }, 'memory')}
        />
        <RadioRow
          labelKey="memoryNudgeLabel"
          helpKey="memoryNudgeHelp"
          value={form.memoryCompletionNudge}
          options={[
            { value: '', labelKey: 'memoryNudgeOff' },
            { value: 'on', labelKey: 'memoryNudgeOn' },
            { value: 'log', labelKey: 'memoryNudgeLog' },
          ]}
          onChange={v => updateForm({ memoryCompletionNudge: v }, 'memory')}
        />
      </Panel>

      <Panel titleKey="personalHeading" helpKey="personalHelp">
        <ToggleRow
          titleKey="personalEnabledTitle"
          helpKey="personalEnabledHelp"
          checked={form.personalEnabled}
          onChange={v => updateForm({ personalEnabled: v }, 'personal')}
        />
        {form.personalEnabled && (
          <div className="space-y-4 border-l-2 border-hairline pl-4">
            <Field labelKey="personalCalendarDirLabel" helpKey="personalCalendarDirHelp">
              <TextInput
                value={form.personalCalendarDir}
                placeholder={t('personalCalendarDirPlaceholder')}
                onInput={v => updateForm({ personalCalendarDir: v }, 'personal')}
              />
            </Field>
            <Field labelKey="personalMailDirLabel" helpKey="personalMailDirHelp">
              <TextInput
                value={form.personalMailDir}
                placeholder={t('personalMailDirPlaceholder')}
                onInput={v => updateForm({ personalMailDir: v }, 'personal')}
              />
            </Field>
          </div>
        )}
      </Panel>

      <PersonasManager />
    </div>
  );
}