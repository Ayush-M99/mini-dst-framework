# ADR 011 — A real theme axis, and a landing page outside the console shell

## Status

Accepted — 2026-08-06. Extends ADR 010; does not replace it.

## Context

Two requests arrived together, and they turned out to be the same problem.

1. **Dark mode.** ADR 010 committed the app to a single light Bauhaus
   palette and shipped `darkreader-lock` to stop extensions inverting it.
   That defended the design by fighting the user's environment. The Stitch
   export itself does not support that reading: its `tailwind.config` sets
   `darkMode: "class"` and its markup carries `dark:` variants throughout.
   Dark mode was always in the spec; the first pass simply skipped it.
2. **The landing page.** The export ships six screens. Five were built. The
   sixth — `mini_dst_immersive_landing_page`, plus its `shader/` companion —
   was not, so the app opened straight into an operator console with no
   front door and no statement of what Mini-DST is.

The connection: the landing page's CTA is a fixed ink slab with a dark WebGL
shader behind it, and the console already had deliberately inverted panels
(the log stream, the Runner console, RAW_DUMP). Both features need the same
missing concept — **surfaces that do not participate in theming** — and
neither can be built correctly without it.

The stylesheet had no theme axis at all: every colour was a single literal
in `:root`, and `--white` was doing two incompatible jobs, serving as both a
surface background and the foreground for text on saturated accents.

## Decision

Split the tokens into three families, and re-bind only one of them.

**1. Fixed — never themed.**
`--yellow`, `--red`, `--blue` (role/severity encoding is data, not
decoration), `--on-accent` (#fff, text on saturated fills), `--on-yellow`
(#1a1a1a, text on yellow), `--term-bg`/`--term-fg` (terminal surfaces),
`--cta-bg`/`--cta-fg` (the landing CTA slab).

**2. Themed — re-bound under `:root[data-theme='dark']`.**
The `--paper-*` surface ramp, `--surface-0`, `--ink`, `--ink-soft`,
`--line`, `--red-deep`, `--blue-text`, the pales, and the console text
colours.

**3. Derived — free.**
`--sh*` are built from `--ink`, so neo-brutalist offset shadows invert with
the theme without a single extra rule.

Three consequences that are the whole point:

- **`--ink` means "structure and foreground", not "black"; `--paper` means
  "page", not "white".** In dark they swap roles rather than each inverting.
  A panel deliberately inverted in light stays deliberately inverted in dark
  instead of double-inverting into invisibility.
- **A fixed accent fill requires a fixed foreground.** `--ink` is themed, so
  a yellow button inheriting it renders light-on-yellow in dark mode. This
  is the failure this ADR exists to make structurally impossible, and it is
  the one the first implementation pass hit twice.
- **Terminals stay dark in both themes.** The log stream, the Runner console
  and RAW_DUMP use `--term-bg`. Letting them swap would produce blinding
  white slabs in dark mode.

Routing changes: `/` is the landing page and renders outside the operator
shell (it carries its own nav and runs full-bleed). The console moves under
a layout route — `/monitor`, `/runner`, `/logs`, `/history`.

`darkreader-lock` stays. The app now has a real dark mode, and colour is
load-bearing in both themes; a generic inverter destroys that mapping either
way. The difference is that the user is no longer forced into one theme —
they get a first-class toggle instead of an extension's guess.

## Rationale

Hand-writing dark overrides for ~90 rules would have been faster to start
and permanently wrong: the two bugs above are structural, not cosmetic, and
overrides would have reproduced both. Re-binding a small set of variables
makes the correct result the default and the incorrect one hard to write.

Theme selection follows an explicit choice first, the OS preference second.
An operator who picked light must not be flipped at sunset. The initial
attribute is set by an inline script in `index.html` before first paint,
because a theme toggle is judged almost entirely on whether it flashes.

The landing page sits outside the shell because a marketing page and a dense
dashboard should not share a layout or a spacing rhythm — 96px section
padding against the console's 24px.

## Alternatives considered

- **Two stylesheets, or a `.dark` class on every rule.** Rejected: doubles
  the surface area for drift, and every new rule needs remembering twice.
- **Invert with a CSS filter.** Rejected: destroys the accent semantics, the
  exact failure the Dark Reader episode demonstrated.
- **Keep `darkreader-lock` and no dark mode.** Rejected: the export's own
  config anticipates dark mode, and defending a design by fighting the
  user's environment is the wrong trade.
- **Landing page inside the shell at `/`.** Rejected: the side rail and top
  bar are operator chrome and mean nothing to a first-time reader.

## Enforcement

- `docs/UI-RUBRIC.md` is the binary checklist; section C checks token
  discipline mechanically and section D forces both themes to be verified
  rather than one inferred from the other.
- No raw hex outside the `:root` blocks in either stylesheet. Verified by
  grep; there are currently zero.
- Any rule with `background: var(--yellow)` that contains text must also set
  `color: var(--on-yellow)`.
- Terminal-like surfaces use `--term-bg`/`--term-fg`, never `--ink`/`--paper`.
