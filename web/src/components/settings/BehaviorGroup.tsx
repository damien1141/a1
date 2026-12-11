import { t } from './i18n';
import { Panel, Field, TextInput, TextArea, Select, ToggleRow } from './ui';
import type { FormState, DirtyKey } from './configDoc';

// BehaviorGroup: permission mode, approval timeout, workspace-only writes,
// skip-all-permissions, sandbox, max tool calls, and the bash command-rule
// override. Dirty keys: mode, askTimeout, wow, daa, sandbox, tools, bash.

interface Props {
  form: FormState;
  updateForm: (patch: Partial<FormState>, key: DirtyKey) => void;
}

const MODE_HINTS: Record<string, string> = {
  interactive: 'modeHintInteractive',
  readonly: 'modeHintReadonly',
  autopilot: 'modeHintAutopilot',
  'headless-strict': 'modeHintHeadless',
};

export function BehaviorGroup({ form, updateForm }: Props) {
  const hintKey = MODE_HINTS[form.mode];
  return (
    <div className="space-y-0">
      <Panel titleKey="permHeading" helpKey="permHelp">
        <Field labelKey="modeLabel" helpKey="modeHelp">
          <Select
            value={form.mode}
            options={[
              { value: 'interactive', labelKey: 'modeInteractive' },
              { value: 'readonly', labelKey: 'modeReadonly' },
              { value: 'autopilot', labelKey: 'modeAutopilot' },
              { value: 'headless-strict', labelKey: 'modeHeadless' },
            ]}
            onChange={v => updateForm({ mode: v }, 'mode')}
          />
          {hintKey && <p className="mt-1 text-xs text-ink-muted">{t(hintKey)}</p>}
        </Field>

        <Field labelKey="askTimeoutLabel" helpKey="askTimeoutHelp" unit="seconds">
          <TextInput
            id="ask-timeout"
            value={form.askTimeout}
            type="number"
            placeholder={t('askTimeoutPlaceholder')}
            onInput={v => updateForm({ askTimeout: v }, 'askTimeout')}
          />
        </Field>

        <ToggleRow
          titleKey="wowTitle"
          helpKey="wowHelp"
          checked={form.wow}
          onChange={v => updateForm({ wow: v }, 'wow')}
        />
        <ToggleRow
          titleKey="daaTitle"
          helpKey="daaHelp"
          danger
          checked={form.daa}
          onChange={v => updateForm({ daa: v }, 'daa')}
        />

        <div className="grid gap-4 sm:grid-cols-2">
          <Field labelKey="sandboxLabel" helpKey="sandboxHelp">
            <TextInput
              value={form.sandbox}
              placeholder="default"
              onInput={v => updateForm({ sandbox: v }, 'sandbox')}
            />
          </Field>
          <Field labelKey="sandboxNetLabel" helpKey="sandboxNetHelp">
            <TextInput
              value={form.sandboxNetwork}
              placeholder="default"
              onInput={v => updateForm({ sandboxNetwork: v }, 'sandbox')}
            />
          </Field>
        </div>

        <Field labelKey="maxToolCallsLabel" helpKey="maxToolCallsHelp">
          <TextInput
            value={form.maxToolCalls}
            type="number"
            onInput={v => updateForm({ maxToolCalls: v }, 'tools')}
          />
        </Field>
      </Panel>

      <Panel titleKey="rulesHeading" helpKey="rulesHelp">
        <ToggleRow
          titleKey="bashTitle"
          helpKey="bashHelp"
          checked={form.bashOn}
          onChange={v => updateForm({ bashOn: v }, 'bash')}
        />
        {form.bashOn && (
          <div className="space-y-4 border-l-2 border-hairline pl-4">
            <Field labelKey="bashDefaultLabel" helpKey="policyHelp">
              <Select
                value={form.bashDefault}
                options={[
                  { value: 'ask', labelKey: 'policyAsk' },
                  { value: 'allow', labelKey: 'policyAllow' },
                  { value: 'deny', labelKey: 'policyDeny' },
                ]}
                onChange={v => updateForm({ bashDefault: v }, 'bash')}
              />
            </Field>
            <Field labelKey="bashAllowLabel" helpKey="bashAllowHelp">
              <TextArea
                value={form.bashAllow}
                rows={3}
                onInput={v => updateForm({ bashAllow: v }, 'bash')}
              />
            </Field>
            <Field labelKey="bashDenyLabel" helpKey="bashDenyHelp">
              <TextArea
                value={form.bashDeny}
                rows={3}
                onInput={v => updateForm({ bashDeny: v }, 'bash')}
              />
            </Field>
          </div>
        )}
      </Panel>

      <Panel titleKey="compactionHeading" helpKey="compactionHelp">
        <Field labelKey="compactionModeLabel">
          <Select
            value={form.compactionMode}
            options={[
              { value: 'jev', labelKey: 'compactionModeJev' },
              { value: 'llm', labelKey: 'compactionModeLlm' },
              { value: 'off', labelKey: 'compactionModeOff' },
            ]}
            onChange={v => updateForm({ compactionMode: v }, 'compaction')}
          />
        </Field>
      </Panel>

      <Panel titleKey="learningHeading" helpKey="learningHelp">
        <ToggleRow
          titleKey="learningEnabledTitle"
          helpKey="learningEnabledHelp"
          checked={form.learningEnabled}
          onChange={v => updateForm({ learningEnabled: v, learningSkills: v ? form.learningSkills : false, learningMemory: v ? form.learningMemory : false }, 'learning')}
        />
        {form.learningEnabled && (
          <div className="space-y-4 border-l-2 border-hairline pl-4">
            <Field labelKey="learningIntervalLabel" helpKey="learningIntervalHelp">
              <TextInput
                value={form.learningInterval}
                type="number"
                placeholder="10"
                onInput={v => updateForm({ learningInterval: v }, 'learning')}
              />
            </Field>
            <ToggleRow
              titleKey="learningMemoryTitle"
              helpKey="learningMemoryHelp"
              checked={form.learningMemory}
              onChange={v => updateForm({ learningMemory: v }, 'learning')}
            />
            <ToggleRow
              titleKey="learningSkillsTitle"
              helpKey="learningSkillsHelp"
              checked={form.learningSkills}
              onChange={v => updateForm({ learningSkills: v }, 'learning')}
            />
          </div>
        )}
      </Panel>

      <Panel titleKey="agentsHeading" helpKey="agentsHelp">
        <ToggleRow
          titleKey="agentsEnabledLabel"
          helpKey="agentsEnabledHelp"
          checked={form.agentsEnabled}
          onChange={v => updateForm({ agentsEnabled: v }, 'agents')}
        />
        {form.agentsEnabled && (
          <div className="space-y-4 border-l-2 border-hairline pl-4">
            <Field labelKey="agentsWorkerLabel">
              <TextInput value={form.agentsWorker} onInput={v => updateForm({ agentsWorker: v }, 'agents')} />
            </Field>
            <Field labelKey="agentsExploreLabel">
              <TextInput value={form.agentsExplore} onInput={v => updateForm({ agentsExplore: v }, 'agents')} />
            </Field>
            <Field labelKey="agentsReviewLabel">
              <TextInput value={form.agentsReview} onInput={v => updateForm({ agentsReview: v }, 'agents')} />
            </Field>
            <Field labelKey="agentsCandLabel" helpKey="agentsCandHelp">
              <div className="space-y-2">
                <TextInput
                  value={form.agentsCandidatesExplore}
                  placeholder="explore: none"
                  onInput={v => updateForm({ agentsCandidatesExplore: v }, 'agents')}
                />
                <TextInput
                  value={form.agentsCandidatesReview}
                  placeholder="review: none"
                  onInput={v => updateForm({ agentsCandidatesReview: v }, 'agents')}
                />
                <TextInput
                  value={form.agentsCandidatesWorker}
                  placeholder="worker: none"
                  onInput={v => updateForm({ agentsCandidatesWorker: v }, 'agents')}
                />
              </div>
            </Field>
          </div>
        )}
      </Panel>

      <Panel titleKey="jevHeading" helpKey="jevHelp">
        <Field labelKey="jevProviderLabel">
          <Select
            value={form.jevProvider}
            options={[
              { value: '', labelKey: 'jevProviderOff' },
              { value: 'api', labelKey: 'jevProviderApi' },
              { value: 'ollama', labelKey: 'jevProviderOllama' },
            ]}
            onChange={v => updateForm({ jevProvider: v }, 'jev')}
          />
        </Field>
        {form.jevProvider === 'api' && (
          <div className="space-y-4 border-l-2 border-hairline pl-4">
            <Field labelKey="jevApiKeyLabel" helpKey="jevApiKeyHelp">
              <TextInput
                value={form.jevApiKey}
                type="password"
                placeholder={t('jevApiKeyPlaceholder')}
                onInput={v => updateForm({ jevApiKey: v }, 'jev')}
              />
            </Field>
            <Field labelKey="jevBaseURLLabel" helpKey="jevBaseURLHelp">
              <TextInput value={form.jevBaseURL} onInput={v => updateForm({ jevBaseURL: v }, 'jev')} />
            </Field>
            <Field labelKey="jevApiModelLabel" helpKey="jevApiModelHelp">
              <TextInput value={form.jevApiModel} onInput={v => updateForm({ jevApiModel: v }, 'jev')} />
            </Field>
          </div>
        )}
        {form.jevProvider === 'ollama' && (
          <div className="space-y-4 border-l-2 border-hairline pl-4">
            <Field labelKey="jevOllamaModelLabel" helpKey="jevOllamaModelHelp">
              <TextInput value={form.jevOllamaModel} onInput={v => updateForm({ jevOllamaModel: v }, 'jev')} />
            </Field>
            <Field labelKey="jevOllamaBaseURLLabel" helpKey="jevOllamaBaseURLHelp">
              <TextInput value={form.jevOllamaBaseURL} onInput={v => updateForm({ jevOllamaBaseURL: v }, 'jev')} />
            </Field>
          </div>
        )}
        {form.jevProvider !== '' && (
          <Field labelKey="jevTimeoutLabel" helpKey="jevTimeoutHelp" unit="seconds">
            <TextInput id="jev-timeout" value={form.jevTimeout} type="number" onInput={v => updateForm({ jevTimeout: v }, 'jev')} />
          </Field>
        )}
      </Panel>
    </div>
  );
}

