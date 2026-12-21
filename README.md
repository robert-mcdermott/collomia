# Collomia product site

The static site served at <https://robert-mcdermott.github.io/collomia/>.

This branch (`gh-pages`) is an orphan branch: it shares no history with `main`
and contains only the site. Nothing here is built or generated — GitHub Pages
serves these files directly, and `.nojekyll` keeps Jekyll from touching them.

## Layout

```
index.html                    the whole page
assets/styles.css             all styling; palette lives in :root at the top
assets/site.js                tabs, phone menu, expand all, copy buttons
assets/work-session*.webp     hero, Work tab (wide, and narrow for phones)
assets/dev-session*.webp      hero, Developer tab (wide, and narrow for phones)
assets/approval.webp          permission dialog
assets/controls.webp          session controls menu
assets/social-card.png        1200 x 630 link preview
assets/collo-screenshot.png   the old hero image; unused, kept for existing links
assets/favicon.svg
.nojekyll                     required: serve files verbatim
```

## Editing

Open `index.html` in a browser. There is no build step, no dependency, and no
external network request at runtime (no CDN fonts or scripts), so what you see
locally is what Pages serves.

Colors are defined once as custom properties at the top of `assets/styles.css`
and are drawn from the TUI's own palette.

## Screenshots

The screenshots are real sessions of the released binary, not mockups. To
replace them when a release changes how the interface looks:

- Run the released `collo` with `HOME` set to an empty folder holding made-up
  sample files, so no personal path, name, or configuration is on screen. Create
  `Library/Caches` in it on macOS, or sandboxed Go builds cannot make their cache.
- Capture the wide shots at about 150 columns (2560 x 1500) and the narrow ones
  at about 53 columns, by resuming the same session in a narrow terminal. A wide
  terminal is unreadable on a phone.
- Save as WebP, set `width` and `height` to the real pixel size, and write an
  `alt` that says what the screen shows. A caption must be true of both versions.

## Keeping it accurate

Claims on this page are taken from `main`'s `README.md`, `CHANGELOG.md`, `docs/FEATURES.md`,
`docs/WORK_MODE.md`, `docs/COMPLETION.md`, `docs/SECURITY.md`, and `docs/BETA.md`.
Last reviewed against v0.8.0 (`main` at `c206f76`). When a capability's status changes in
those documents — particularly anything marked experimental — update the page
to match rather than letting it drift ahead of what ships.


The current page leads with Developer and Work task profiles. Keep these separate
from Standard/Orchestrated execution and permission autonomy. Work uses Standard
execution and ordinary folders, and since v0.8.0 reads outside its folder by
default, so do not say the two profiles share one permission boundary; do not add a required sample project or imply
that specialized tools are bundled. Example prompts describe possible requests,
not guaranteed outcomes on every model.

The hero's "New in" panel names the current release and its three main changes;
update it when a release ships (its link, `releases/latest`, needs no change). The `#models` section's setup snippet is an illustrative rendering of
the token-limits screen, written to match `internal/tui/setupview.go` on
`main`; keep its wording in step if that screen changes.

Before publishing, check desktop and phone layout, in-page links, the phone menu,
both sets of tabs, the expandable sections, and copy buttons (including clipboard
failure). The page must still work with JavaScript off. Keep assets and scripts
local. A failed clipboard operation must not show a success message.

The `?v=` on the stylesheet and script links defeats browser caching. Change it
whenever either file changes.
