# Accessibility

Syncwell aims to meet **WCAG 2.2 Level AA** across all user-facing web surfaces:

- **Demo pages** (`examples/demos/`): live demo, convergence playground, kanban board, and collaborative text editor
- **Admin UI** (`internal/server/admin.html`, `admin.css`, `admin.js`)
- **Documentation site** (`website/`)

## Design & Interaction Commitments

- Keyboard-accessible controls with visible `:focus-visible` outlines (`2px solid`, `2px` offset) and `scroll-padding-top` for sticky headers.
- Non-drag alternatives for drag-and-drop workflows (e.g., column selector and arrow-key controls in `examples/demos/kanban.js`).
- High-contrast "editorial ink & paper" light and dark themes, `prefers-reduced-motion: reduce` support, and native `<dialog>` / `<button>` / `<a>` primitives.

## Running Automated Accessibility Checks

```bash
make a11y
```

`make a11y` builds the server and VitePress docs site, then runs `tests/a11y/axe_a11y.py` with `axe-core` across light and dark modes (`chromedriver` and Chrome/Chromium required).

## Reporting Accessibility Issues

If you encounter a keyboard trap, screen-reader issue, contrast failure, or other accessibility barrier, please open an issue using the [Bug report](.github/ISSUE_TEMPLATE/bug_report.yml) template and include the page URL, browser/assistive technology, and light/dark mode setting.
