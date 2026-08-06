# UI verification rubric — Mini-DST visualizer

Run this before claiming any frontend work is done. Every item is binary:
it is checkable by reading a file or looking at one screenshot. No item says
"looks right". A cheap model must be able to run this list unchanged.

Source of visual truth: `stitch_mini_dst_visualizer_new.zip` →
`bauhaus/DESIGN.md`. Token contract: ADR 010. Theme contract: ADR 011.

---

## A. Build gates (run the commands, paste output in PROGRESS.md)

- [ ] `cd pkg/visualization && npx tsc --noEmit` exits 0 with no output
- [ ] `cd pkg/visualization && npm run build` prints `built in` and no `error`
- [ ] `go build ./...` exits 0
- [ ] `go vet ./...` exits 0
- [ ] `go test ./...` shows no `FAIL`
- [ ] Server starts: `go run ./cmd/server --port <p>` prints `listening`

## B. Routing

- [ ] `curl -o /dev/null -w '%{http_code}'` returns **200** for each of
      `/`, `/monitor`, `/runner`, `/logs`, `/history`
- [ ] A path with a file extension that does not exist (e.g. `/nope.js`)
      returns **404**, not the HTML shell
- [ ] `/` renders the landing page (no side rail visible)
- [ ] `/monitor` renders the console shell (side rail visible)

## C. Token discipline

- [ ] `grep -nE '#[0-9a-fA-F]{3,6}' src/index.css` returns only lines inside
      the `:root` / `:root[data-theme='dark']` blocks. Any hex outside those
      blocks is a defect unless a comment on the same or preceding line
      explains why it is theme-independent.
- [ ] `grep -n 'border-radius' src/*.css` shows only `0` or `999px`
- [ ] `grep -n 'box-shadow' src/*.css` shows no value with a non-zero blur
      (third length must be `0`)
- [ ] `grep -c 'var(--white)' src/index.css` returns **0** — that token was
      split into `--surface-0` (a surface) and `--on-accent` (a foreground)
- [ ] Every rule with `background: var(--yellow)` that contains text also
      sets `color: var(--on-yellow)`

## D. Theme (check BOTH, never infer one from the other)

For theme in {light, dark}:

- [ ] Toggle in the top bar switches it; the icon changes (moon ↔ sun)
- [ ] `localStorage['mini-dst-theme']` holds the chosen value after clicking
- [ ] Reloading the page keeps the chosen theme with **no flash** of the
      other one (the inline script in `index.html` is what guarantees this)
- [ ] `document.documentElement.getAttribute('data-theme')` is `dark` in
      dark and `null` in light
- [ ] Body text contrast ≥ 4.5:1 against its surface; large text ≥ 3:1
- [ ] The log stream, the Runner console, and RAW_DUMP are **dark in both
      themes** — they use `--term-bg`, not `--ink`
- [ ] Role colours are identical in both themes: leader = yellow,
      candidate = red, follower = blue — in the roster pills, the term
      chart legend, AND the 3D topology
- [ ] No control renders light-on-yellow or light-on-white in either theme

## E. Screens (screenshot each; look at the screenshot)

- [ ] Landing `/`: nav, hero with the skewed yellow plate, concept section,
      three pillars, CTA with the WebGL shader visibly rendering, footer
- [ ] Monitor: with no run, an empty state naming how to start one
- [ ] Monitor: with a live run, 3D topology + tailing log + meters + roster
- [ ] Runner: form locked once a run starts; `New_Config` unlocks it
- [ ] Runner: console streams lines and follows the tail
- [ ] History: totals, comparative chart, run cards, archive table
- [ ] Logs: filter chips, search, scrubber, event table, TRACE_DETAILS
- [ ] Logs: filtering to ERRORS and clicking the row shows the violation
      message, the raw dump, and a working jump control

## F. Interaction and accessibility

- [ ] Every interactive element has a visible `:focus-visible` ring
- [ ] Interactive targets are ≥ 44px tall (`.btn`, `.transport-btn`,
      `.side-rail-item`) or ≥ 40px with ≥ 8px surrounding gap (`.icon-btn`)
- [ ] Every icon-only control has an `aria-label`
- [ ] Colour is never the only signal: every coloured status also carries a
      text label
- [ ] `prefers-reduced-motion: reduce` stops the 3D rotation, the shader
      animation, and the spinner
- [ ] Console shows zero errors after a full click-through of all 5 routes

## G. Ledger

- [ ] PROGRESS.md has a work-item row and a close-out for this session
- [ ] Any irreversible choice has an ADR in `decisions/`
- [ ] Anything found but deliberately not fixed is written down as such

---

## H. Honesty of displayed data

Every number on screen must be traceable to an authority. These are the
checks that catch a UI which *looks* alive but is reporting fiction.

- [ ] The live event counter equals `wc -l` of the run's `.jsonl` while the
      run is paused. Not "close" — equal.
- [ ] A run that finishes below `maxEvents` still shows 100% progress
- [ ] Pausing flips the UI status to PAUSED **and** `GET /api/runs/:id`
      agrees
- [ ] Resume advances the counter again; Terminate ends at a stable count
      that matches the trace file
- [ ] Violation totals in the live view match History for the same run
- [ ] A trace with no `.meta.json` shows "unknown" for seed/nodes, never `0`
- [ ] No control is a duplicate of another control's action
- [ ] Every button either changes something observable or is disabled with a
      visible reason
- [ ] Metric labels describe what is actually computed ("clean events", not
      "health", when the number is simply 1 - violations/events)

## Known failure modes on this project

1. **A themed token used where a fixed one belongs.** Symptom: light text on
   a yellow button in dark mode. Cause: `--ink` is themed; accent fills need
   `--on-yellow` / `--on-accent`. This has happened twice.
2. **A deliberately inverted panel double-inverting.** Symptom: a blinding
   white log pane in dark mode. Cause: using `--ink` as a background instead
   of `--term-bg`.
3. **Unstyled native elements.** Symptom: overlapping text in a narrow
   column. Cause: a `<button>` used as a layout container without resetting
   its UA styles. Check every `<button>` that wraps other elements.
4. **Screenshots that lie.** The capture can return a stale frame while the
   renderer is busy. If a screenshot looks blank or wrong, query the DOM
   (`getBoundingClientRect`, `getComputedStyle`) before believing it.
5. **Browser extensions repainting the page.** Dark Reader will invert
   everything and make the CSS look broken. Verify computed styles before
   concluding the stylesheet is at fault.

6. **Counting what was delivered instead of what happened.** The live event
   counter was `len(trace)` on the consumer side, but the live sink drops
   events when full — so a fast run under-reported by ~33%. Live telemetry
   must read an authoritative counter (`Recorder.ExecutedCount()`), never a
   tally of what arrived.
7. **Dropping a terminal message.** `broadcast` drops for slow subscribers,
   which is right for a superseded batch and wrong for `done`. Dropping it
   froze progress short of 100%. Terminal messages use `broadcastFinal`.
8. **Rendering unknown as zero.** A trace with no metadata sidecar displayed
   "SEED 0 / NODES 0". Zero is a valid-looking value, so this reads as data
   rather than absence. Show "unknown".
9. **Two controls, one action.** DEPLOY_FAULT and START_SIM both started the
   run. Redundant controls make a real interface feel like a mock-up.
10. **Inventing a persona.** "OPERATOR_01 / ROOT_ACCESS" implied an auth
    system that does not exist. Dashboard theatre makes real data look fake.
