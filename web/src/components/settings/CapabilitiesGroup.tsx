import { t } from './i18n';
import { Panel, Field, TextInput, TextArea, ToggleRow } from './ui';
import { McpManager } from './McpManager';
import type { FormState, DirtyKey } from './configDoc';

// CapabilitiesGroup: skills directory, semantic search, web search, browser.
// Dirty keys: skillPath, semantic, search, browser. (The MCP manager has its
// own API and lands in a later batch.)

interface Props {
  form: FormState;
  updateForm: (patch: Partial<FormState>, key: DirtyKey) => void;
}

export function CapabilitiesGroup({ form, updateForm }: Props) {
  return (
    <div className="space-y-0">
      <Panel titleKey="skillsHeading" helpKey="skillsHelp">
        <Field labelKey="skillPathLabel" helpKey="skillPathHelp">
          <TextInput
            value={form.skillPath}
            placeholder={t('skillPathPlaceholder')}
            onInput={v => updateForm({ skillPath: v }, 'skillPath')}
          />
        </Field>
      </Panel>

      <Panel titleKey="semanticHeading" helpKey="semanticHelp">
        <ToggleRow
          titleKey="semanticEnabledTitle"
          helpKey="semanticEnabledHelp"
          checked={form.semanticEnabled}
          onChange={v => updateForm({ semanticEnabled: v }, 'semantic')}
        />
        {form.semanticEnabled && (
          <div className="space-y-4 border-l-2 border-hairline pl-4">
            <Field labelKey="semanticOllamaBaseUrlLabel" helpKey="semanticOllamaBaseUrlHelp">
              <TextInput
                value={form.semanticOllamaBaseUrl}
                placeholder={t('semanticOllamaBaseUrlPlaceholder')}
                onInput={v => updateForm({ semanticOllamaBaseUrl: v }, 'semantic')}
              />
            </Field>
            <Field labelKey="semanticEmbeddingModelLabel" helpKey="semanticEmbeddingModelHelp">
              <TextInput
                value={form.semanticEmbeddingModel}
                placeholder={t('semanticEmbeddingModelPlaceholder')}
                onInput={v => updateForm({ semanticEmbeddingModel: v }, 'semantic')}
              />
            </Field>
          </div>
        )}
      </Panel>

      <Panel titleKey="searchHeading" helpKey="searchHelp">
        <Field labelKey="searchSearxngLabel" helpKey="searchSearxngHelp">
          <TextInput
            value={form.searchSearxngUrl}
            placeholder={t('searchSearxngPlaceholder')}
            onInput={v => updateForm({ searchSearxngUrl: v }, 'search')}
          />
        </Field>
      </Panel>

      <Panel titleKey="browserHeading" helpKey="browserHelp">
        <Field labelKey="browserProfilesLabel" helpKey="browserProfilesHelp">
          <TextArea
            value={form.browserProfiles}
            rows={3}
            onInput={v => updateForm({ browserProfiles: v }, 'browser')}
          />
        </Field>
        <Field labelKey="browserProxyLabel" helpKey="browserProxyHelp">
          <TextInput
            value={form.browserProxy}
            placeholder={t('browserProxyPlaceholder')}
            onInput={v => updateForm({ browserProxy: v }, 'browser')}
          />
        </Field>
      </Panel>

      <McpManager />
    </div>
  );
}