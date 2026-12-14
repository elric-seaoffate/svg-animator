# 04 — Web GUI Integration, Live Data Binding & Accessibility

SVG Animator Studio produces **standalone, collision-free, declarative SVG + CSS visual widgets**. Your web application remains responsible for semantic HTML structure, routing, keyboard focus, ARIA state, and application data flow.

## 1. Mounting Versioned Widgets via `output-manifest.json`

Never hard-code versioned paths like `v1/router.svg` inside application code! Instead, read `output-manifest.json` (or a generated manifest map) at runtime so selective regenerations (`v1 → v2`) automatically load the newest verified SHA-256 without rebuilding the website:

```javascript
async function mountWidget(containerEl, entry, baseUrl) {
  const art = entry.outputs[0];
  const resp = await fetch(`${baseUrl}/${art.path}?v=${art.sha256.slice(0, 12)}`);
  const svgMarkup = await resp.text();
  // Scope SVG into container; never inject untrusted third-party HTML
  const parser = new DOMParser();
  const doc = parser.parseFromString(svgMarkup, 'image/svg+xml');
  const svg = doc.documentElement;
  svg.setAttribute('aria-hidden', 'true'); // Host HTML provides accessible semantics
  svg.setAttribute('focusable', 'false');
  svg.style.width = '100%';
  svg.style.height = 'auto';
  svg.style.display = 'block';
  containerEl.replaceChildren(svg);
  return svg;
}
```

## 2. Live Data Binding Without Rebuilding the Site

Compiled Studio SVGs include stable semantic IDs (`*-value`, `*-arc`, `*-text`, `*-frame`, `data-animation-state`):

```javascript
function updateGaugeWidget(svgEl, pct, colorHex) {
  const clamped = Math.max(0, Math.min(100, Number(pct) || 0));
  const valEl = svgEl.querySelector('[id$="-value"]');
  if (valEl) valEl.textContent = `${Math.round(clamped)}%`;
  const arcEl = svgEl.querySelector('[id$="-arc"]');
  if (arcEl) {
    const r = parseFloat(arcEl.getAttribute('r') || '36');
    const circ = 2 * Math.PI * r;
    arcEl.setAttribute('stroke-dasharray', `${(circ * clamped / 100).toFixed(2)} ${circ.toFixed(2)}`);
    if (colorHex) arcEl.setAttribute('stroke', colorHex);
  }
}
```

## 3. Mandatory Web Accessibility & Responsive Rules

1. **Interactive widgets MUST use native HTML controls:** Wrap navigation widgets and clickable device cards in `<button type="button" aria-label="..." aria-pressed="...">` or `<a href="...">` with visible `:focus-visible` outlines.
2. **Decorative SVG hiding:** Set `aria-hidden="true"` and `focusable="false"` on mounted `<svg>` artwork while keeping human-readable labels, status text, and live metric readouts (`aria-live="polite"`) in accessible HTML (visible or `.sr-only`).
3. **Responsive scaling:** Preserve `viewBox` on `<svg>`, use CSS `aspect-ratio` and `width: 100%; height: auto;`, and test both desktop (`1440px`) and narrow (`<=480px`) viewports.
4. **Reduced motion:** All Studio compiled SVGs include `@media (prefers-reduced-motion: reduce)` CSS rules; also honour user-toggled reduced-motion classes in the host web GUI.
