import { X } from "lucide-preact";

// Banner dock — persistent inline state above the composer.
//
// ZCode's banner family (ChatErrorBanner, quota / runtime-exit banners):
// distinct state classes get distinct persistent inline banners in one
// dock, while toasts stay for transient acks. Every error in a1 used to
// be a toast — a dropped SSE stream reconnected silently and the user had
// no way to know the transcript was stale. The dock is for things that
// must stay visible until they resolve or get dismissed.

export type BannerTone = 'error' | 'info';

export interface BannerData {
  // Stable id: a producer re-pushing the same id replaces, never stacks.
  id: string;
  tone: BannerTone;
  message: string;
}

const TONE: Record<BannerTone, { box: string; dot: string }> = {
  error: { box: 'bg-cinnabar/8 border-cinnabar/30 text-cinnabar', dot: 'bg-cinnabar' },
  info: { box: 'bg-seal/8 border-seal/30 text-seal', dot: 'bg-seal' },
};

export function BannerDock({ banners, onDismiss }: {
  banners: BannerData[];
  onDismiss: (id: string) => void;
}) {
  if (banners.length === 0) return null;
  return (
    <div class="px-4 pb-1 space-y-1.5" role="status">
      {banners.map(b => (
        <div
          key={b.id}
          class={`flex items-center gap-2 px-3 py-1.5 rounded-sm border text-xs animate-fade-in ${TONE[b.tone].box}`}
        >
          <span class={`h-1.5 w-1.5 rounded-full flex-shrink-0 animate-pulse ${TONE[b.tone].dot}`} />
          <span class="flex-1 min-w-0 truncate" title={b.message}>{b.message}</span>
          <button
            type="button"
            class="flex-shrink-0 opacity-60 hover:opacity-100 active:scale-90 transition-all duration-fast"
            onClick={() => onDismiss(b.id)}
            aria-label="Dismiss banner"
          >
            <X size={12} />
          </button>
        </div>
      ))}
    </div>
  );
}
