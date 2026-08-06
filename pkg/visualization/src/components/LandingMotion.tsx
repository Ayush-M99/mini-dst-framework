import React from 'react';

// The export's landing page is "immersive" because of four behaviours, not
// because of its layout: a custom cursor, scroll-triggered reveals, magnetic
// hover on interactive elements, and per-character stagger on the headline.
// Ported here from mini_dst_immersive_landing_page/code.html.
//
// All four are motion. Every one of them checks prefers-reduced-motion and
// pointer type first, and the page is fully usable with all four disabled.

/** True only for a mouse-like pointer on a user who hasn't asked for less motion. */
export function useRichPointer(): boolean {
  const [ok, setOk] = React.useState(false);

  React.useEffect(() => {
    const fine = window.matchMedia('(pointer: fine)');
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)');
    const update = () => setOk(fine.matches && !reduce.matches);
    update();
    fine.addEventListener('change', update);
    reduce.addEventListener('change', update);
    return () => {
      fine.removeEventListener('change', update);
      reduce.removeEventListener('change', update);
    };
  }, []);

  return ok;
}

/**
 * The 40px ring that follows the pointer and swells over interactive targets.
 * The native cursor is hidden only while this is mounted, and only on the
 * landing page — hiding it app-wide would be hostile in the console.
 */
export const CustomCursor: React.FC = () => {
  const active = useRichPointer();
  const ref = React.useRef<HTMLDivElement>(null);

  React.useEffect(() => {
    if (!active) return;
    const el = ref.current;
    if (!el) return;

    document.body.classList.add('cursor-hidden');

    let x = window.innerWidth / 2;
    let y = window.innerHeight / 2;
    let raf = 0;

    // Position is written in a rAF rather than in the mousemove handler:
    // mousemove can fire far more often than the compositor paints.
    const paint = () => {
      el.style.transform = `translate(${x}px, ${y}px) translate(-50%, -50%)`;
      raf = requestAnimationFrame(paint);
    };
    raf = requestAnimationFrame(paint);

    const onMove = (e: MouseEvent) => {
      x = e.clientX;
      y = e.clientY;
    };
    const onOver = (e: MouseEvent) => {
      const t = e.target as HTMLElement | null;
      el.classList.toggle('hovering', !!t?.closest('a, button, input, select, .magnetic'));
    };

    window.addEventListener('mousemove', onMove, { passive: true });
    window.addEventListener('mouseover', onOver, { passive: true });

    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseover', onOver);
      document.body.classList.remove('cursor-hidden');
    };
  }, [active]);

  if (!active) return null;
  return <div ref={ref} className="custom-cursor" aria-hidden="true" />;
};

/**
 * Adds `.active` to every `[data-reveal]` element while it is on screen.
 * The export re-triggers on re-entry rather than firing once, so scrolling
 * back up replays the reveal; that behaviour is preserved.
 */
export function useScrollReveal(): void {
  React.useEffect(() => {
    const nodes = Array.from(document.querySelectorAll<HTMLElement>('[data-reveal]'));
    if (nodes.length === 0) return;

    // Reduced motion: show everything immediately, observe nothing.
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      nodes.forEach((n) => n.classList.add('active'));
      return;
    }

    // Hysteresis, not a single threshold. A reveal translates its element by
    // 64px, which changes the element's own intersection ratio, which can
    // drop it back below a single threshold and un-reveal it — the two states
    // then oscillate and everything sits at partial opacity forever.
    // Activate at 15% visible, deactivate only at 0% (fully off screen), so
    // the two triggers can never chase each other.
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((e) => {
          if (e.intersectionRatio >= 0.15) e.target.classList.add('active');
          else if (e.intersectionRatio === 0) e.target.classList.remove('active');
        });
      },
      { threshold: [0, 0.15] }
    );
    nodes.forEach((n) => io.observe(n));
    return () => io.disconnect();
  }, []);
}

/** Pulls `.magnetic` elements a few px toward the pointer while it's near. */
export function useMagnetic(): void {
  const active = useRichPointer();

  React.useEffect(() => {
    if (!active) return;
    const nodes = Array.from(document.querySelectorAll<HTMLElement>('.magnetic'));
    if (nodes.length === 0) return;

    const STRENGTH = 0.35;
    const cleanups: Array<() => void> = [];

    nodes.forEach((node) => {
      const onMove = (e: MouseEvent) => {
        const r = node.getBoundingClientRect();
        const dx = e.clientX - (r.left + r.width / 2);
        const dy = e.clientY - (r.top + r.height / 2);
        node.style.transform = `translate(${dx * STRENGTH}px, ${dy * STRENGTH}px)`;
      };
      const onLeave = () => {
        node.style.transform = '';
      };
      node.addEventListener('mousemove', onMove);
      node.addEventListener('mouseleave', onLeave);
      cleanups.push(() => {
        node.removeEventListener('mousemove', onMove);
        node.removeEventListener('mouseleave', onLeave);
        node.style.transform = '';
      });
    });

    return () => cleanups.forEach((fn) => fn());
  }, [active]);
}

/**
 * Splits text into per-character spans with a staggered transition delay.
 * The whole string stays in the DOM as text, so screen readers and
 * find-in-page still see one word rather than a pile of letters.
 */
export const SplitText: React.FC<{ text: string; stagger?: number; className?: string }> = ({
  text,
  stagger = 0.03,
  className
}) => {
  const rich = useRichPointer();
  if (!rich) return <span className={className}>{text}</span>;

  return (
    <span className={className} aria-label={text}>
      {/* Characters must be inline-block to be transformable, but that also
          makes every character a line-break opportunity. Combined with a
          non-breaking space between words (the first attempt here), the only
          legal break points were mid-word — "...WELCOME T / O MINI-DST".
          Real spaces between words, and a nowrap span around each word,
          restores normal wrapping while keeping the per-character stagger. */}
      {(() => {
        const words = text.split(' ');
        let i = 0;
        return words.map((word, w) => {
          const chars = word.split('').map((ch) => {
            const el = (
              <span
                key={i}
                className="split-char"
                aria-hidden="true"
                style={{ transitionDelay: `${i * stagger}s` }}
              >
                {ch}
              </span>
            );
            i += 1;
            return el;
          });
          i += 1;
          return (
            <React.Fragment key={`w${w}`}>
              <span className="split-word" aria-hidden="true">{chars}</span>
              {w < words.length - 1 ? ' ' : null}
            </React.Fragment>
          );
        });
      })()}
    </span>
  );
};
