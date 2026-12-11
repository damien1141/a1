import { useCallback, useEffect, useState } from 'preact/hooks';
import { t } from './i18n';
import { Panel, Field, TextInput, Select } from './ui';

// McpManager: live MCP server registry over /api/mcp (PUT upserts one
// server, DELETE removes by name). Immediate-save semantics — the config
// save footer does not cover this panel, exactly like the old page.

interface ServerDTO {
  name: string;
  source: 'user' | 'project';
  editable: boolean;
  config: {
    transport?: string;
    command?: string[];
    url?: string;
  };
}

export function McpManager() {
  const [servers, setServers] = useState<ServerDTO[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [name, setName] = useState('');
  const [transport, setTransport] = useState('stdio');
  const [command, setCommand] = useState('');
  const [url, setUrl] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    try {
      const res = await fetch('/api/mcp');
      if (!res.ok) {
        setFailed(true);
        return;
      }
      setFailed(false);
      const body = await res.json();
      setServers((body.servers || []) as ServerDTO[]);
    } catch {
      setFailed(true);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const add = async () => {
    const trimmed = name.trim();
    if (!trimmed || busy) return;
    setBusy(true);
    setError('');
    const http = transport === 'http';
    const server = http
      ? { transport: 'http', url: url.trim() }
      : { transport: 'stdio', command: command.trim().split(/\s+/).filter(Boolean) };
    try {
      const res = await fetch('/api/mcp', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: trimmed, server }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        setError(body.error || t('statusServerError'));
        return;
      }
      setName('');
      setCommand('');
      setUrl('');
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  const remove = async (serverName: string) => {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      const res = await fetch('/api/mcp?name=' + encodeURIComponent(serverName), { method: 'DELETE' });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error || t('statusServerError'));
        return;
      }
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Panel titleKey="mcpHeading" helpKey="mcpHelp">
      {failed && <p className="text-sm text-cinnabar">{t('statusServerError')}</p>}

      {servers && servers.length === 0 && !failed && (
        <p className="text-sm text-ink-muted">{t('mcpNone')}</p>
      )}

      {servers && servers.length > 0 && (
        <ul className="space-y-1.5">
          {servers.map(s => (
            <li key={s.name} className="flex items-center gap-2 rounded-md border border-hairline bg-paper px-2.5 py-1.5">
              <span className="font-mono text-sm text-ink">{s.name}</span>
              <span className="rounded-full bg-paper-sunk px-1.5 py-0.5 text-[10px] uppercase text-ink-muted">
                {s.source}
              </span>
              <span className="min-w-0 flex-1 truncate font-mono text-xs text-ink-muted">
                {s.config.transport === 'http'
                  ? s.config.url
                  : (s.config.command || []).join(' ')}
              </span>
              {s.editable && (
                <button
                  type="button"
                  onClick={() => remove(s.name)}
                  disabled={busy}
                  title={t('mcpRemoveServer')}
                  aria-label={t('mcpRemoveServer')}
                  className="shrink-0 rounded border border-cinnabar/40 px-1.5 py-0.5 text-xs text-cinnabar hover:bg-cinnabar/10 disabled:opacity-50"
                >
                  ✕
                </button>
              )}
            </li>
          ))}
        </ul>
      )}

      <div className="space-y-3 border-t border-hairline pt-3">
        <Field labelKey="mcpNameLabel">
          <TextInput value={name} placeholder={t('mcpNamePlaceholder')} onInput={setName} />
        </Field>
        <Field labelKey="mcpTransportLabel">
          <Select
            value={transport}
            options={[
              { value: 'stdio', labelKey: 'mcpTransportStdio' },
              { value: 'http', labelKey: 'mcpTransportHttp' },
            ]}
            onChange={setTransport}
          />
        </Field>
        {transport === 'http' ? (
          <Field labelKey="mcpUrlLabel">
            <TextInput value={url} placeholder={t('mcpUrlPlaceholder')} onInput={setUrl} />
          </Field>
        ) : (
          <Field labelKey="mcpCommandLabel" helpKey="mcpCommandHelp">
            <TextInput value={command} placeholder={t('mcpCommandPlaceholder')} onInput={setCommand} />
          </Field>
        )}
        <button
          type="button"
          onClick={add}
          disabled={busy || !name.trim()}
          className="rounded-md bg-seal px-3 py-1.5 text-[13px] font-semibold text-on-seal hover:bg-seal-hover disabled:opacity-50"
        >
          {t('mcpAddServer')}
        </button>
        {error && <p className="text-sm text-cinnabar">{error}</p>}
      </div>
    </Panel>
  );
}