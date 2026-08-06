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
