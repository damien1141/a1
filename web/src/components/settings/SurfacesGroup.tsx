import { t } from './i18n';
import { Panel, Field, TextInput, ToggleRow } from './ui';
import type { FormState, DirtyKey } from './configDoc';

// SurfacesGroup: chat bridges (matrix/stoat/discord), web GUI, terminal UI.
// Dirty keys: bridges, autoName, autoExpand.

interface Props {
  form: FormState;
  updateForm: (patch: Partial<FormState>, key: DirtyKey) => void;
}

export function SurfacesGroup({ form, updateForm }: Props) {
  return (
    <div className="space-y-0">
      <Panel titleKey="bridgesHeading" helpKey="bridgesHelp">
        <div className="space-y-4">
          <Field labelKey="matrixHomeserverLabel">
            <TextInput
              value={form.matrixHomeserver}
              placeholder={t('matrixHomeserverPlaceholder')}
              onInput={v => updateForm({ matrixHomeserver: v }, 'bridges')}
            />
          </Field>
          <Field labelKey="matrixRoomLabel">
            <TextInput
              value={form.matrixRoom}
              placeholder={t('matrixRoomPlaceholder')}
              onInput={v => updateForm({ matrixRoom: v }, 'bridges')}
            />
          </Field>
          <Field labelKey="matrixUserLabel">
            <TextInput value={form.matrixUser} onInput={v => updateForm({ matrixUser: v }, 'bridges')} />
          </Field>
          <Field labelKey="matrixTokenLabel">
            <TextInput
              value={form.matrixToken}
              type="password"
              onInput={v => updateForm({ matrixToken: v }, 'bridges')}
            />
          </Field>
          <Field labelKey="matrixPasswordLabel">
            <TextInput
              value={form.matrixPassword}
              type="password"
              onInput={v => updateForm({ matrixPassword: v }, 'bridges')}
            />
          </Field>
        </div>
        <div className="space-y-4 border-t border-hairline pt-4">
          <Field labelKey="stoatTokenLabel">
            <TextInput
              value={form.stoatToken}
              type="password"
              onInput={v => updateForm({ stoatToken: v }, 'bridges')}
            />
          </Field>
          <Field labelKey="stoatChannelLabel">
            <TextInput value={form.stoatChannel} onInput={v => updateForm({ stoatChannel: v }, 'bridges')} />
          </Field>
        </div>
        <div className="space-y-4 border-t border-hairline pt-4">
          <Field labelKey="discordTokenLabel">
            <TextInput
              value={form.discordToken}
              type="password"
              onInput={v => updateForm({ discordToken: v }, 'bridges')}
            />
          </Field>
          <Field labelKey="discordChannelLabel">
            <TextInput value={form.discordChannel} onInput={v => updateForm({ discordChannel: v }, 'bridges')} />
          </Field>
          <Field labelKey="discordGatewayLabel">
            <TextInput
              value={form.discordGateway}
              placeholder={t('discordGatewayPlaceholder')}
              onInput={v => updateForm({ discordGateway: v }, 'bridges')}
            />
          </Field>
        </div>
      </Panel>

      <Panel titleKey="webGuiHeading" helpKey="webGuiHelp">
        <ToggleRow
          titleKey="autoNameTitle"
          helpKey="autoNameHelp"
          checked={form.autoNameSessions}
          onChange={v => updateForm({ autoNameSessions: v }, 'autoName')}
        />
      </Panel>

      <Panel titleKey="uiHeading" helpKey="uiHelp">
        <ToggleRow
          titleKey="autoExpandLabel"
          helpKey="autoExpandHelp"
          checked={form.autoExpand}
          onChange={v => updateForm({ autoExpand: v }, 'autoExpand')}
        />
      </Panel>
    </div>
  );
}

