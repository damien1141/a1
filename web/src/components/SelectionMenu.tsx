import { useEffect, useRef, useState } from 'preact/hooks';
import { Copy, Quote, Check } from 'lucide-preact';

// SelectionMenu — the selection-action tooltip, a1's take on ZCode's
// ConversationSelectionTooltip / SelectionActionMenu. Select text in the
// transcript and a small menu appears above the selection: copy it, or
// quote it into the composer (the quote rides as attribution text the
// model can answer against). ZCode's vocabulary is comment / add-to-task /
// ask-in-side-chat; a1 has no tasks or side chat, so the actions that map
// are copy and quote.
//
// Scoping follows ZCode's inspect(): the selection's common ancestor must
// live inside the transcript root, the text must be non-empty and under
// the cap, and the range must have a real rect. A selection outside the
// transcript (the sidebar, the composer) never triggers the menu.

const MAX_QUOTE_LEN = 4000;

interface SelState {
  text: string;
  top: number;
  bottom: number;
  left: number;
}

export function SelectionMenu({
  rootRef,
  onQuote,
}: {
  // preact/hooks does not export RefObject; the structural shape is what
  // ChatArea's useRef<HTMLDivElement>(null) produces.
  rootRef: { current: HTMLDivElement | null };
  onQuote: (text: string) => void;
}) {
  const [sel, setSel] = useState<SelState | null>(null);
  const [copied, setCopied] = useState(false);
  const closeTimer = useRef<ReturnType<typeof setTimeout>>();

  useEffect(() => {
    const onChange = () => {
      clearTimeout(closeTimer.current);
      // Debounce: selectionchange fires per drag move; the menu should
      // appear once the drag settles, not chase the pointer.
      closeTimer.current = setTimeout(() => {
        const root = rootRef.current;
        const selection = window.getSelection();
        if (!root || !selection || selection.isCollapsed || selection.rangeCount === 0) {
          setSel(null);
          return;
        }
        const range = selection.getRangeAt(0);
        const ancestor = range.commonAncestorContainer;
        if (!root.contains(ancestor.nodeType === 3 ? ancestor.parentElement : ancestor)) {
          setSel(null);
          return;
        }
        const text = selection.toString().trim();
        if (!text || text.length > MAX_QUOTE_LEN) {
          setSel(null);
          return;
        }
        const rect = range.getBoundingClientRect();
        if (!rect.width && !rect.height) {
          setSel(null);
          return;
        }
        setCopied(false);
        setSel({ text, top: rect.top, bottom: rect.bottom, left: rect.left + rect.width / 2 });
      }, 120);
    };
    // Scroll (including the transcript's own) invalidates the floating
    // position — ZCode closes on the same signal rather than tracking.
    const onScroll = () => setSel(null);
    document.addEventListener('selectionchange', onChange);
    document.addEventListener('scroll', onScroll, true);
    return () => {
      clearTimeout(closeTimer.current);
      document.removeEventListener('selectionchange', onChange);
      document.removeEventListener('scroll', onScroll, true);
    };
  }, [rootRef]);

  if (!sel) return null;

  const close = () => {
    setSel(null);
    window.getSelection()?.removeAllRanges();
  };

  const doCopy = () => {
    if (navigator.clipboard?.writeText) {
      navigator.clipboard.writeText(sel.text).then(
        () => setCopied(true),
        () => {},
      );
    }
  };

  // Above the selection when there is room, below when the selection sits
  // at the very top of the viewport.
  const menuTop = sel.top > 48 ? sel.top - 40 : sel.bottom + 8;

  return (
    <>
      {/* Click-away / right-click-away backdrop: one tap anywhere else
          dismisses the menu and clears the selection. */}
      <div class="fixed inset-0 z-40" onClick={close} onContextMenu={(e) => { e.preventDefault(); close(); }} />
      <div
        class="fixed z-50 flex items-center gap-0.5 px-1 py-0.5 rounded-sm bg-paper border border-hairline shadow-lg animate-fade-in"
        style={{ top: menuTop, left: sel.left, transform: 'translateX(-50%)' }}
        role="menu"
        aria-label="Selection actions"
      >
        <button
          type="button"
          class="flex items-center gap-1.5 px-2 py-1 rounded-sm text-xs text-ink-light hover:text-seal hover:bg-seal-light transition-colors duration-fast"
          onClick={doCopy}
          title="Copy selection"
          aria-label="Copy selection"
        >
          {copied ? <Check size={12} class="text-moss" /> : <Copy size={12} />}
          {copied ? 'Copied' : 'Copy'}
        </button>
        <button
          type="button"
          class="flex items-center gap-1.5 px-2 py-1 rounded-sm text-xs text-ink-light hover:text-seal hover:bg-seal-light transition-colors duration-fast"
          onClick={() => { onQuote(sel.text); close(); }}
          title="Quote in composer"
          aria-label="Quote selection in composer"
        >
          <Quote size={12} />
          Quote
        </button>
      </div>
    </>
  );
}
