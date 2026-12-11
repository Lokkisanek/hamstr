# Hamstr web UI

Svelte 5 + Vite single-page app: first-run setup wizard, sign-in and the dashboard.
It is compiled into `server/internal/webui/dist` and embedded into the server binary, so the
server serves the UI itself; there is nothing extra to deploy.

## Develop

Run a Hamstr server on the default port (Docker or `go run ./cmd/hamstr` in `server/`), then:

```bash
npm install
npm run dev      # http://localhost:5173, API calls are proxied to :4267
npm run check    # type check
npm run build    # writes ../server/internal/webui/dist
```

After `npm run build`, rebuild or restart the Go server to embed the new files.

## Design

The theme is a burrow at night: deep ink blue with the golden colour of a hamster's fur as
the only accent. Tokens live in `src/app.css`.

- **Shapes:** squircles via CSS `corner-shape: squircle` (class `sq`, radius from `--r`).
  Browsers without support get sharp corners. Never plain rounded corners.
- **Type:** Bricolage Grotesque (variable, self-hosted via Fontsource; no external font
  requests). Headlines use the narrow width axis.
- **Motion:** one moment only: the setup progress tunnel fills with gold as you advance.
  Respects `prefers-reduced-motion`.

```
src/
  app.css            design tokens and shared styles
  App.svelte         decides between setup, sign-in and dashboard
  lib/api.ts         typed API client
  lib/format.ts      byte formatting and the squircle SVG path helper
  components/        Logo (squircle hamster), Burrow (setup progress)
  views/             Setup, Login, Dashboard
```
