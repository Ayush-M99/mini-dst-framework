# ADR 010 — Bauhaus / Neo-Brutalist design system replaces the dark amber theme

## Status

Accepted — 2026-08-06.

## Context

Phase 4's visual direction was recorded in `CLAUDE.md` as dark mode, a single
amber accent (`#D4A843`), and IBM Plex Sans + JetBrains Mono. The Phase 4
visualizer was built to that direction and shipped.

A newer Stitch export, `stitch_mini_dst_visualizer_new.zip`, supersedes the
one the original build was derived from. It carries an explicit design system
(`bauhaus/DESIGN.md`) plus five fully realised screens — Monitor, Runner,
Log Explorer, History, and a landing page — and that system is not a
refinement of the old one. It is its opposite: a **light** warm-paper
background, three saturated primaries, oversized geometric display type, and
elevation expressed as solid offset blocks rather than shadow.

The user's instruction was to rebuild the frontend "EXACTLY SAME" as that
export. That directly contradicts the direction recorded in `CLAUDE.md`, and
this project's own rule is that contradictions get flagged rather than
silently resolved.

## Decision

Adopt the Bauhaus / Neo-Brutalist system from the new export as the sole
visual direction, and retire the dark amber theme.

Tokens, taken from the export rather than invented:

| Role | Value |
|------|-------|
| Background / surface | `#f5f0e8` (warm off-white) |
| Ink (text, borders) | `#1a1a1a` |
| Accent — highlight / active / leader | `#ffcc00` |
| Accent — destructive / alert / violation | `#e63b2e` (error `#cc0000`) |
| Accent — interactive / link / follower | `#0055ff` |
| Display type | Space Grotesk 500/700 |
| Body type | Inter 400–700 |
| Mono type | JetBrains Mono 400/500/700 |
| Border radius | `0` (pills/dots excepted) |
| Elevation | `4px 4px 0 0 #1a1a1a`, `8px 8px 0 0` for lifted |

Consequences that follow from the tokens rather than from taste:

- **Fonts stay self-hosted.** Space Grotesk was added to `public/fonts`
  alongside the existing faces. The export links Google Fonts; we do not,
  because the app is served by an embedded Go binary that must render
  identically with no network.
- **Colour is load-bearing.** Role and severity are encoded in colour
  (leader/violation/follower), so the shell declares `darkreader-lock` and
  `color-scheme: light`. Auto-inverting extensions turn that mapping into
  noise. Every colour-coded element also carries a text label, so the
  encoding survives a monochrome screenshot or a colour-blind reader.
- **The 3D topology went flat.** `NetworkTopology3D` now renders unlit
  `MeshBasicMaterial` cubes with black `EdgesGeometry` outlines instead of
  shaded spheres. Shading is a gradient, and this system has none. The leader
  also renders larger, so role reads from shape as well as hue.

## Rationale

The export is a complete, self-consistent system with real screens, not a
palette suggestion — reinterpreting it would have produced something that was
neither the old design nor the new one. The user's instruction was explicit
and was restated after the conflict was known.

The functional argument is independent of taste: this UI is dense with
status. A limited palette of three saturated accents against flat paper gives
more separable states at a glance than a dark theme with one accent and
tinted neutrals, which had to lean on subtle luminance differences that
photograph and project poorly.

## Alternatives considered

- **Keep the dark amber theme, take only the layout.** Rejected: the
  instruction was explicit, and the export's layout depends on its colour
  blocking — the stat blocks are *made of* colour.
- **Support both themes behind a toggle.** Rejected for v1. Two themes means
  every state needs contrast verification twice, and nothing in the product
  asks for it. `color-scheme: light` is declared, so this stays reversible.
- **Reinterpret the export loosely.** Rejected: "EXACTLY SAME" was the ask.

## Enforcement

- `CLAUDE.md` → *Visual Design Direction* restates these tokens and defers to
  `bauhaus/DESIGN.md` on conflict.
- All tokens live as CSS custom properties at the top of
  `pkg/visualization/src/index.css`. Components reference `var(--…)`; raw
  hex in a component is a review failure, with two documented exceptions
  (`#ff6b5e`, `#6f9bff`) that lift red and blue to AA contrast on the ink
  console surface.
- No `border-radius` other than `0` or `999px`, and no `box-shadow` with a
  non-zero blur radius.
