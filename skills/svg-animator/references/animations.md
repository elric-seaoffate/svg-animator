# Animations, Low-Load Effects & Widget States

## Filter-Free Low-Load Effects (`lite.create`)

All 8 Stage 16D Low-Load Effects compile to lightweight, filter-free declarative SVG/CSS without requiring WASM at playback time:

1. `perimeter-tracer` — animated stroke tracer around `rect`, `rounded`, `pill`, `circle`, `ellipse`, or `polygon` (`variant`, `sides: 3..64`, `strokeWidth`, `color`, `speed`, `play`).
2. `pulse` — smooth scale/opacity heartbeat pulse (`radius`, `color`, `speed`, `play`).
3. `flash` — timed alert flash/strobe indicator (`radius`, `color`, `speed`, `play`).
4. `flow-lite` — multi-point dashed/dotted animated path flow (`color`, `strokeWidth`, `speed`, `play`).
5. `radar-lite` — expanding concentric radar ping rings (`variant`, `radius`, `color`, `speed`, `play`).
6. `gauge-lite` — zero-idle-animation numeric gauge (`gaugeStyle`: `ring`, `hbar`, `vbar`, `segmented`, `level`) with `minValue`, `maxValue`, `value`, `unit`, `text`, `color`, and `strokeWidth`.
7. `oscilloscope-lite` — waveform display (`waveform`: `ecg`, `sine`, `square`, `triangle`, `sawtooth`, `polyline`, `bezier`, `color`, `speed`, `play`).
8. `text-lite` — styled text and badge container (`variant`: `none`, `rect`, `rounded`, `pill`) with `text`, `color`, `fontSize`, `strokeWidth`, `width`, `height`, `speed`, and `play`.

## Optical, Camera & Timeline Skills

- `glow.create` — radial hotspot glow (`x`, `y`, `radius`, `color`).
- `ripple.create` — expanding liquid ripple (`x`, `y`, `radius`, `speed`).
- `camera.configure` — `static`, `ken-burns`, `perspective-tilt`, `handheld-drift`.
- `optics.configure` — vignette, blur, and focus-pull effects.
- `timeline.configure` — `duration`, `playbackMode` (`once`, `loop`, `pingpong`), `fps`.
- `presentation.configure` & `presentation.slide.add` — multi-slide editable animated presentations.

## Widget Runtime Isolation

Pass `widgetIsolated: true` to `export.svg` or `POST /api/agent/v1/export` (`format: "widget-package"`) to generate collision-free DOM/CSS IDs and `widget-manifest.json` + `js/svg-widget.js` compatible with multi-instance embedding.
