# Design rules

All values live in `app/web/static/app.css`.

- **Type:** Bricolage Grotesque for headings (`bricolage.woff2`), the system font for body text. Headings: letter spacing -0.035em; text: 0.
- **Colours (light/dark follows the system):** background #fff / #000, surfaces #f5f5f7 / #1c1c1e, text #1d1d1f / #f5f5f7, accent (live, delete, active button) #fa2d48 / #ff4d68 (tokens `--accent` and `--live`).
- **Shape (tokens in app.css):** cards `--r-card` 14px, buttons `--r-btn` 10px, windows (search, edit) `--r-sheet` 18px, covers `--r-cover` 7px (large on a detail page: `--r-cover-lg` 10px), artists round. Only menu pills, the search button and icon buttons are pill-shaped. Images get a 1px black/white border at 10%. Shadows for depth, lines for structure.
- **Motion:** pressed = scale 0.97 in 180ms (all buttons, small ones too). New page: blocks come in 10px upwards with a fade (360ms, 40ms between blocks). The segmented control (Day/Week/Month, Library, tabs in the edit window) is one shared part (`seg.js`) whose white block slides with a spring. Hover only on devices with a mouse. "Reduce motion" = fades only. A search window opened from the keyboard only gets a quick fade.
- **Material:** the search window, top bar and tab bar are translucent with blur.
- **View Transitions:** only for the cover that flows into the detail page (and for light/dark). The data is already loaded then and the hero gets no intro animation of its own, otherwise ghost images appear. Never for ordinary page changes.
