import { X } from "lucide-preact";

// Banner dock — persistent status chips, top-right of the viewport.
//
// ZCode's banner family (ChatErrorBanner, quota / runtime-exit banners):
// things that must stay visible until resolved. Every error in a1 used to
// be a toast — a dropped SSE stream reconnected silently and the user had
// no way to know the transcript was stale. The dock is for that class.
//
// The chips float over the top-right corner instead of riding a full-width
// row above the composer: a long banner pushed the message bar down and
// read as page furniture; a state notice is a state notice, and a small
// chip in the corner says so without reshaping the layout. z-30 sits under
// the modal layer (z-40) so an open overlay is never obscured by a chip.

export type BannerTone = 'error' | 'info';

export interface BannerData {
  // Stable id: a producer re-pushing the same id replaces, never stacks.
  id: string;
  tone: BannerTone;
  message: string;
}

const TONE: Record<BannerTone, { box: string; dot: string }> = {
  error: { box: 'bg-cinnabar/10 border-cinnabar/35 text-cinnabar', dot: 'bg-cinnabar' },
  info: { box: 'bg-seal/10 border-seal/35 text-seal', dot: 'bg-seal' },
};

export function BannerDock({ banners, onDismiss }: {
  banners: BannerData[];
  onDismiss: (id: string) => void;
}) {
  if (banners.length === 0) return null;
  return (
    <div
      class="fixed top-3 right-3 z-30 flex flex-col items-end gap-1.5"
      role="status"
    >
      {banners.map(b => (
        <div
          key={b.id}
          class={`flex items-center gap-1.5 max-w-[340px] px-2.5 py-1 rounded-full border text-[11px] shadow-sm animate-fade-in ${TONE[b.tone].box}`}
        >
          <span class={`h-1.5 w-1.5 rounded-full flex-shrink-0 animate-pulse ${TONE[b.tone].dot}`} />
          <span class="min-w-0 truncate" title={b.message}>{b.message}</span>
          <button
            type="button"
            class="flex-shrink-0 opacity-60 hover:opacity-100 active:scale-90 transition-all duration-fast"
            onClick={() => onDismiss(b.id)}
            aria-label="Dismiss banner"
          >
            <X size={11} />
          </button>
        </div>
      ))}
    </div>
  );
}