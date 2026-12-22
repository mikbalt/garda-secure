# GARDA web

The admin, supervisor, HR and client dashboard: React 19, Vite, TypeScript,
TanStack Query and Tailwind 4. Read [DESIGN.md](DESIGN.md) before you change UI.

## See it in a browser (demo mode, no backend)

You need Node 24 (the version CI uses) and npm. The commands are the same in
PowerShell on Windows and in bash on WSL or Linux:

```sh
cd web
npm ci
npm run dev:demo
```

Open the URL Vite prints (`http://localhost:5173` by default). Demo mode
(`.env.demo`, `VITE_DEMO=true`) runs on sample data in the browser, without the
API or Keycloak. The bar at the top switches roles or starts empty; the UI
opens in Indonesian, and the ID/EN toggle in the header switches language. The mock API
is `src/demo/mockApi/` (one file per resource); keep it in sync when the API changes.

## Connected to a real backend

Start the API and Keycloak first: see [../backend/README.md](../backend/README.md).
Then copy the dev settings and start Vite. It proxies `/api` to
`localhost:8080` and `/auth` to `localhost:8081`.

PowerShell:

```powershell
Copy-Item .env.example .env.local
npm run dev
```

bash (WSL/Linux):

```bash
cp .env.example .env.local
npm run dev
```

`.env.example` documents each `VITE_*` variable: `VITE_API_URL`,
`VITE_KEYCLOAK_URL`, `VITE_KEYCLOAK_CLIENT_ID`, `VITE_KEYCLOAK_REALMS` and
`VITE_IDLE_LOGOUT_MINUTES`.

## Checks CI runs

```sh
npm run lint && npm run typecheck && npm test && npm run build
npm run e2e   # demo build + production CSP + axe; PW_CHANNEL=chrome uses your Chrome
```

## Routes

From `src/App.tsx`. Each page checks a capability from `src/lib/roles.ts`;
unknown paths redirect to `/`.

| Route | Page |
|---|---|
| `/` | Today: the site dashboard (a platform operator lands on `/settings`) |
| `/overview` | All locations: today's numbers for every site you can see |
| `/attendance` | Clock-ins and clock-outs per shift |
| `/schedules` | Roster and shift patterns |
| `/guards` | Guards of the site and their PINs |
| `/patrol` | Live rounds, past patrols and checkpoint routes |
| `/incidents` | Incidents, SOS alerts, defects and the visitor log |
| `/reports`, `/reports/timesheet` | Downloadable reports; "Rekap jam kerja" (hours per shift as an Excel CSV) |
| `/setup/wizard` | Guided setup from an empty install (`/setup` redirects here) |
| `/settings` | Sites, tablets, alert rules; operator settings |
| `/flags` | Fraud signals to review |
| `/audit` | Audit log |
| `/users` | Users, roles and tablet accounts |
| `/notifications` | Your own push notifications |

## Graphite brand

`/`, `/overview` and `/patrol` use the Night Watch · Graphite brand; the other
pages keep the Buku Jaga look. To convert a page, follow [GRAPHITE.md](GRAPHITE.md).
