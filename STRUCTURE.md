# Struktur proyek Home Labs

## 1. Arsitektur yang dipilih

Gunakan **modular monolith**, bukan microservices untuk setiap fitur. Satu HTTP/API process ringan; UI disajikan sebagai static build. Modul business logic dipisahkan dengan batas yang jelas. Operasi berprivilege dipisahkan sebagai worker/broker berdasarkan izin OS, bukan sekadar fungsi terpisah dalam HTTP server.

Diagram:

~~~mermaid
flowchart TD
  UI[Vue 3 SPA] -->|HTTPS same origin| Proxy[Private HTTPS reverse proxy]
  Proxy --> HTTP[Go net/http - non-root]
  HTTP --> Auth[Auth + session + authorization + CSRF]
  Auth --> Modules[Feature services]
  Modules --> Meta[(SQLite metadata + job state)]
  Modules --> Metrics[Metrics collector]
  Modules --> Jobs[Job dispatcher]
  Jobs -->|Typed requests / Unix socket scoped| Workers[Isolated workers per privilege]
  Workers --> Docker[Docker daemon / SDK]
  Workers --> FS[Approved volume roots]
  Workers --> DB[Database engines]
  Workers --> Backup[Backup repository / Restic]
  Workers --> PTY[Scoped container terminal]
  Modules --> Audit[Restricted audit log]
  Jobs -->|Persisted events / SSE| HTTP
~~~

Prinsip:
- Satu Go module di backend; jangan membuat satu service/container untuk setiap menu.
- Satu Vue SPA; setiap route memuat komponen/fitur sendiri secara lazy.
- Pinia hanya untuk state lintas view: sesi/status, job deployment, preferensi UI, inventory cache yang diizinkan. State sensitif tetap di server, tidak persisten di browser.
- API, business logic, repository dan adapter tidak saling bergantung melingkar.
- Worker dapat memakai binary yang sama dengan profil berbeda tetapi layanan, user, socket dan izin per domain harus terpisah; tidak ada satu daemon root umum untuk seluruh menu.
- Gunakan Unix domain socket dan kontrak request bertipe; autentikasi peer/izin socket, job ID, scope dan otorisasi. Worker menolak operasi yang tidak dikenal/di luar allowlist.
- HTTP tidak memiliki Docker socket, root host, master key generik atau repository backup yang dapat dihapus.
- Struktur ini adalah **rencana**. File .go/.vue/.ts/.sql di pohon berikut adalah target implementasi, bukan file yang sudah selesai.

## 2. Pohon struktur target

~~~text
Home-Labs/
├── README.md
├── SECURITY.md
├── STRUCTURE.md
├── TASKS.md
├── design.md
├── docs/
│   ├── API.md
│   └── DATA_AND_DEPLOYMENT.md
├── backend/
│   ├── go.mod
│   ├── go.sum
│   ├── cmd/
│   │   ├── homelabs/
│   │   │   └── main.go                 # bootstrap HTTP non-root
│   │   └── homelabs-worker/
│   │       └── main.go                 # profil worker terbatas melalui config
│   ├── internal/
│   │   ├── bootstrap/                  # wiring config, dependencies, graceful stop
│   │   ├── httpapi/
│   │   │   ├── router.go
│   │   │   ├── response.go
│   │   │   └── middleware/
│   │   │       ├── auth.go
│   │   │       ├── authorize.go
│   │   │       ├── csrf.go
│   │   │       ├── limits.go
│   │   │       └── headers.go
│   │   ├── platform/
│   │   │   ├── config/                 # validated config, no secrets in source
│   │   │   ├── sqlite/                 # sql.DB, migrations, transactions
│   │   │   ├── secrets/                # key-store interface, encrypted references
│   │   │   ├── broker/                 # typed worker protocol, socket clients
│   │   │   ├── clock/                  # UTC timestamps, testable clock
│   │   │   ├── events/                 # SSE hub, replay, auth expiry
│   │   │   └── assets/                 # embed built frontend dist
│   │   ├── modules/
│   │   │   ├── auth/                   # password, login, MFA, reauthentication
│   │   │   ├── sessions/               # session store, revocation, TTL
│   │   │   ├── home/                   # overview aggregation, online shortcuts
│   │   │   ├── monitor/                # CPU, RAM, disk, temperature, history
│   │   │   ├── storage/                # approved roots, browsing, preview/jobs
│   │   │   ├── applications/           # catalog, templates, install/redeploy
│   │   │   ├── containers/             # status, ports, lifecycle, scoped actions
│   │   │   ├── database/               # connections, SQLite files, role-scoped query
│   │   │   ├── backup/                 # repos, snapshots, plans, staged restore
│   │   │   ├── terminal/               # target resolution, WS session authorizer
│   │   │   ├── network/                # interfaces, safe settings/inventory
│   │   │   ├── security/               # account, MFA, active sessions, activity
│   │   │   ├── settings/               # hostname, preferences, update status
│   │   │   ├── jobs/                   # persistent job lifecycle, cancel, resume
│   │   │   └── audit/                  # append-only events, restricted reader
│   │   └── worker/
│   │       ├── protocol/               # typed request/response + scope
│   │       ├── docker/                 # Docker SDK only in authorized profile
│   │       ├── files/                  # safe os.Root, quota, streaming
│   │       ├── database/               # engine connectors, exports, SQLite backup
│   │       ├── backup/                 # restic, engine-native backup/restore
│   │       ├── terminal/               # scoped PTY and container exec
│   │       └── system/                 # narrowly allowed system actions
│   ├── migrations/
│   │   ├── 000001_init.up.sql
│   │   └── ...
│   ├── catalog/
│   │   └── templates/                  # validated reviewed application descriptors
│   └── integration/
│       └── README.md                   # disposable integration environment
├── frontend/
│   ├── package.json
│   ├── package-lock.json
│   ├── vite.config.ts
│   ├── tsconfig.json
│   ├── index.html                      # Vue entry only, not full production UI
│   ├── public/                         # small vetted public assets only
│   ├── src/
│   │   ├── main.ts
│   │   ├── App.vue
│   │   ├── router/
│   │   │   ├── index.ts
│   │   │   └── guards.ts
│   │   ├── layouts/
│   │   │   ├── AuthLayout.vue
│   │   │   └── DashboardLayout.vue
│   │   ├── views/                      # one route/view; composition only
│   │   │   ├── LoginView.vue
│   │   │   ├── HomeView.vue
│   │   │   ├── ApplicationsView.vue
│   │   │   ├── FileManagerView.vue
│   │   │   ├── ContainerView.vue
│   │   │   ├── DatabaseView.vue
│   │   │   ├── BackupView.vue
│   │   │   ├── MonitorView.vue
│   │   │   ├── NetworkView.vue
│   │   │   ├── TerminalView.vue
│   │   │   ├── SecurityView.vue
│   │   │   ├── SettingsView.vue
│   │   │   └── NotFoundView.vue
│   │   ├── features/
│   │   │   ├── auth/                   # LoginForm, TOTP challenge
│   │   │   ├── home/                   # DesktopGrid, OnlineApplications
│   │   │   ├── monitor/                # LivePulse, DriveUsage, sparklines
│   │   │   ├── applications/           # AppCatalog, AppIcon, DeployForm
│   │   │   ├── storage/                # RootExplorer, FileList, FilePreview
│   │   │   ├── containers/             # ContainerTable, actions, inspect
│   │   │   ├── database/               # ConnectionList, DB tabs, CreateDatabase
│   │   │   ├── backup/                 # SnapshotList, plans, repos, restore
│   │   │   ├── terminal/               # TargetPicker, TerminalConsole
│   │   │   ├── network/                # NetworkSummary, restricted controls
│   │   │   ├── security/               # Account, TOTPSetup, Sessions, Activity
│   │   │   └── settings/               # Preferences and optional Dev Lab entry
│   │   ├── components/
│   │   │   ├── shell/                  # Header, Hamburger, Dock, Breadcrumb
│   │   │   ├── ui/                     # Icon, Button, Dialog, Dropdown, Tabs
│   │   │   ├── jobs/                   # DeployConsole, PersistentJobIndicator
│   │   │   └── data/                   # StatusDot, EmptyState, Table, Progress
│   │   ├── composables/                # useSSE, useJob, useViewport, useDialog
│   │   ├── stores/                     # auth, inventory, jobs; no persistent secrets
│   │   ├── api/                        # typed same-origin fetch + contracts
│   │   ├── types/                      # shared view/domain DTO types
│   │   ├── utils/                      # units, dates, safe URLs, formatting
│   │   ├── styles/
│   │   │   ├── tokens.css              # Citrus Luxe palette and spacing
│   │   │   ├── base.css
│   │   │   └── responsive.css
│   │   └── assets/                     # vetted, optimized original logos/icons
│   └── design/                         # supplied visual sources, excluded from production
│       ├── final.html                   # standalone reference, all menus
│       ├── index.html                   # list of page previews
│       ├── pages/                       # separate clickable preview entry HTML
│       ├── fragments/                   # one actual HTML fragment per route and shell
│       ├── assets/                      # extracted reference artwork
│       └── ASSETS.md
├── deploy/
│   ├── systemd/                        # plan: HTTP + worker units per profile
│   └── reverse-proxy/                  # plan: private HTTPS and stream settings
└── tests/
    ├── e2e/                            # browser view + secure workflow tests
    ├── security/                       # authz, paths, jobs, permissions
    └── performance/                    # repeatable target-host benchmark
~~~

## 3. Backend module pattern

Each feature uses only the layers needed. Avoid generic repositories for everything and avoid circular dependencies.

~~~text
modules/backup/
  model.go       # typed plan/snapshot/restore models
  handler.go     # HTTP request parsing and response
  service.go     # authorization policy, workflow and validation
  repository.go  # metadata interface/SQLite access (not raw backup storage)
  service_test.go
~~~

- Handler → service → repository/worker client. Worker implementation lives in internal/worker, not HTTP handler.
- Jobs own cancellation, retry policy and persisted state; modules submit typed operation and authorize job retrieval.
- Audit is an explicit dependency. Never log tokens, passwords, file contents, database credentials or query text containing secrets.
- Use dependency injection via small interfaces and standard Go context. No global mutable service state beyond synchronized caches.
- Use standard library first; add vetted third-party dependencies only when needed. Examples: modernc.org/sqlite, Go crypto libraries, Docker SDK in permitted worker, WebSocket and TOTP libraries reviewed/pinned, optional system metrics library. No mandatory Redis, message broker or external panel DB.
- SQLite holds panel metadata only. No application file contents or master secret keys. Use migrations with versioning and backups.

## 4. Feature ownership and data flow

| Module | Owns | Delegates / constraints |
|---|---|---|
| Auth/sessions | Identity, MFA, login/lock/revoke | Secrets adapter; server session; authorization on every route. |
| Home/monitor | Aggregated metrics, recent history, storage status, online links | Worker for approved inventory; sample periodically; bounded buffers. |
| Storage | Virtual root, file UI requests, volume registry and status | File worker bound to approved directories. System worker reconciles approved mounts on boot, udev events and timer. Read-only default, safe preview, scoped changes. |
| Applications | Catalog, install/manual template settings, redeploy | Containers worker and jobs; validated source/image/port and volumes. |
| Containers | Container inventory, states, lifecycle, port info | Docker SDK in isolated broker; no arbitrary privileged deployment. |
| Database | Catalog of connections, engines, logical DB and SQLite files | Database worker; secrets references, read-only console, scoped admin ops. |
| Backup | Repository metadata, schedules, retention, snapshots, restore workflows | Restic/native DB backup worker; offline/immutable; staged restore. |
| Terminal | Target discovery, session authorization and cleanup | Scoped container PTY/exec worker; no generic host root shell. |
| Network | Private network inventory, interface/IP/health | Controlled admin actions only; no open public management port by default. |
| Security/audit | Password/MFA setup, sessions, activity view | Auth/session/audit services; policy stays in SECURITY.md, not copied into UI. |
| Settings | Preferences/local hostname, system version | Restricted platform operations; settings not security bypass. |

## 5. Frontend route-to-file mapping

Source of visual truth is frontend/design/final.html (prototype 19), not imagined redesigned Vue screens. Use extracted HTML plus rendered preview. Retain user-selected UX and state semantics, but rewrite behavior through legitimate typed API.

| Route | Vue file | HTML entry preview | HTML fragment |
|---|---|---|---|
| /access | LoginView.vue | pages/login.html | fragments/login.html |
| / | HomeView.vue | pages/home.html | fragments/home.html |
| /kits | ApplicationsView.vue | pages/applications.html | fragments/applications.html |
| /shelves | FileManagerView.vue | pages/file-manager.html | fragments/file-manager.html |
| /capsules | ContainerView.vue | pages/container.html | fragments/container.html |
| /vaults | DatabaseView.vue | pages/database.html | fragments/database.html |
| /archive | BackupView.vue | pages/backup.html | fragments/backup.html |
| /vitals | MonitorView.vue | pages/monitor.html | fragments/monitor.html |
| /links | NetworkView.vue | pages/network.html | fragments/network.html |
| /console | TerminalView.vue | pages/terminal.html | fragments/terminal.html |
| /shield | SecurityView.vue | pages/security.html | fragments/security.html |
| /controls | SettingsView.vue | pages/settings.html | fragments/settings.html |

Use route lazy loading and features organized by responsibility. Shared header/dock/dialog are mounted once. Deploy progress is a shared job component outside the Applications route so navigation only changes visible pane, not the underlying job. On refresh, query persisted active job IDs from backend; do not store credentials or log content in localStorage.

## 6. What actually exists in this ZIP

Documentation, planned-folder README markers, screenshot-equivalent interactive HTML design reference, page entry HTML, fragments and extracted art. No production Go files, package manifests, Vue source, migrations, unit config or executable deploy scripts yet. This prevents placeholders being mistaken for working implementations. Use TASKS.md to create real source files in the target tree in order.
