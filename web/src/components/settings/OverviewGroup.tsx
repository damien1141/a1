import { useEffect, useState } from 'preact/hooks';
import { t } from './i18n';

// OverviewGroup: tool-usage stats for the current session, ported from the
// old page's stats section (read-only; Refresh refetches /api/stats).

interface StatsSnapshot {
  totalCalls?: number | null;
  totalOK?: number | null;
  totalErrors?: number | null;
  byTool?: Record<string, number> | null;
  ok?: Record<string, number> | null;
  errors?: Record<string, number> | null;
}

export function OverviewGroup() {
  const [snapshot, setSnapshot] = useState<StatsSnapshot | null>(null);
  const [failed, setFailed] = useState(false);

  const load = async () => {
    try {
      const res = await fetch('/api/stats');
      if (!res.ok) {
        setFailed(true);
        return;
      }
      setFailed(false);
      setSnapshot((await res.json()) as StatsSnapshot);
    } catch {
      setFailed(true);
    }
  };

  useEffect(() => { load(); }, []);

  const byTool = snapshot?.byTool || {};
  const okByTool = snapshot?.ok || {};
  const errorsByTool = snapshot?.errors || {};
  const empty = !snapshot || (snapshot.totalCalls == null && Object.keys(byTool).length === 0);
  const tools = Object.keys(byTool).sort((a, b) => (byTool[b] || 0) - (byTool[a] || 0));

  return (
    <div className="space-y-5">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h3 className="font-serif text-base font-semibold text-ink">{t('statsHeading')}</h3>
          <p className="mt-0.5 text-xs text-ink-muted">{t('statsHelp')}</p>
        </div>
        <button
          type="button"
          onClick={load}
          className="rounded-md border border-hairline px-3 py-1 text-[13px] text-ink-muted hover:border-ink-light hover:text-ink"
        >
          {t('refreshStats')}
        </button>
      </div>

      {failed && (
        <p className="text-sm text-cinnabar">{t('statusServerError')}</p>
      )}

      {!failed && empty && (
        <div className="rounded-lg border border-hairline bg-paper-card p-5 text-sm text-ink-muted">
          {t('noStats')}
        </div>
      )}

      {!failed && !empty && (
        <>
          <div className="grid grid-cols-3 gap-3">
            {(
              [
                [snapshot!.totalCalls || 0, 'statsTotalCalls'],
                [snapshot!.totalOK || 0, 'statsTotalOK'],
                [snapshot!.totalErrors || 0, 'statsTotalErrors'],
              ] as [number, string][]
            ).map(([value, key]) => (
              <div key={key} className="rounded-lg border border-hairline bg-paper-card p-4 text-center">
                <div className="font-mono text-2xl font-semibold text-ink">{value}</div>
                <div className="mt-1 text-xs text-ink-muted">{t(key)}</div>
              </div>
            ))}
          </div>

          <div>
            <div className="text-sm font-semibold text-ink">{t('toolUsageTitle')}</div>
            <p className="mt-0.5 text-xs text-ink-muted">{t('toolUsageHelp')}</p>
            <div className="mt-2 overflow-hidden rounded-lg border border-hairline">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-hairline bg-paper-sunk text-left text-xs text-ink-muted">
                    <th className="px-3 py-1.5 font-medium"></th>
                    <th className="px-3 py-1.5 text-right font-medium">{t('toolColumnCalls')}</th>
                    <th className="px-3 py-1.5 text-right font-medium">{t('toolColumnOK')}</th>
                    <th className="px-3 py-1.5 text-right font-medium">{t('toolColumnErrors')}</th>
                  </tr>
                </thead>
                <tbody>
                  {tools.map(tool => (
                    <tr key={tool} className="border-b border-hairline/50 last:border-b-0">
                      <td className="px-3 py-1.5 font-mono text-xs text-ink">{tool}</td>
                      <td className="px-3 py-1.5 text-right font-mono text-xs text-ink">{byTool[tool] || 0}</td>
                      <td className="px-3 py-1.5 text-right font-mono text-xs text-moss">{okByTool[tool] || 0}</td>
                      <td className="px-3 py-1.5 text-right font-mono text-xs text-cinnabar">{errorsByTool[tool] || 0}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}
    </div>
  );
}