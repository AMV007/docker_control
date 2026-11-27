# Screens and Components

Single-page web app served by the DockUp service at `http://<nas>:8099`. English UI. Layout: top bar + content area; 4 main screens plus setup/login overlays.

## Navigation

```mermaid
flowchart LR
    S[Setup] -->|token + password| C[Containers]
    L[Login] -->|success| C
    C <-->|open row| D[Container details]
    C --> H[History]
    C --> ST[Settings]
    H -->|open entry| D
    D -->|back| C
    ST -->|logout| L
    C -->|session expired| L
```

Global: theme toggle, account menu (logout; password changes live in Settings > Security), "Demo mode" banner when the fake engine is active. An expired or invalid session returns the user to Login with the current path in `next`.

## 1. Setup

First-run screen shown while no admin password exists (FR-3.7.1).

- **Content:** product mark, one-paragraph explanation, one-time setup-token field with a hint to read `/var/packages/dockup/var/setup.token` on the NAS, password + confirmation fields, strength/validation hint, "Create password" button.
- **States:** idle; inline validation (too short, mismatch, missing token); submitting; invalid-token error; server error with retry.
- **Behavior:** success authenticates the user, deletes the token file and goes to Containers; setup is impossible once a password exists (server rejects; UI shows Login). Starting the service while a password exists removes a stale token.

## 2. Login

Shown when unauthenticated and setup is complete (FR-3.7.2).

- **Content:** password field, "Sign in", rate-limit message, app version.
- **States:** idle; wrong password; rate-limited with countdown; server error.
- **Behavior:** success goes to the requested screen or Containers.

## 3. Containers (dashboard)

Main screen (FR-3.1.1–FR-3.1.5, FR-3.2.1–FR-3.2.3, FR-3.3.1, FR-3.3.8, FR-3.4.4).

- **Header:** title, scheduler status chip ("Next run: today 03:00 (Europe/Moscow)" / "Disabled" / warning when enabled without a next run), buttons "Check now", "Run now", refresh. Next-run time is shown in the NAS timezone; `Local` falls back to its UTC offset.
- **Summary cards:** containers total, enabled, updates available, problems (containers whose current check failed, whose health is `unhealthy`, whose state is `dead`, or whose name appears in the last completed run's problem list), last run (relative time, result badge, trigger and counts, persisted for manual and scheduled runs). The Problems card and filter use the same predicate.
- **Toolbar:** search input, filter tabs All / Enabled / Updates / Problems, project grouping toggle.
- **Container list:**
  - Grouped by project when grouping is on; standalone containers under "Standalone".
  - Row: name, image:tag, state dot + health when present, project/service line, update-status badge, check error and checked time, last update, toggle, "Check"/"Retry" and "Update" row actions. Local-image registry errors and failed-check timestamps are visible.
  - Enabled toggles are optimistic with rollback on API error and a toast.
  - Update always opens a confirmation; it explains the restart and, when no newer image is known, that DockUp will pull and update only if the digest changed. While another run is active, confirmation primary actions are disabled but the dialog remains dismissible.
  - Unsafe containers (`--rm`, swarm) show an info tooltip and a disabled toggle (FR-3.3.7).
- **States:** initial loading skeleton; empty (no containers) with a Container Manager hint; Docker unreachable error with retry; check in progress per row; run in progress with a progress drawer.
- **Progress drawer:** run title, current container and step, per-container result list, live log (SSE, `role="log"`), live summary region, cancel-free design (runs are short), "Close" when finished. A run lost after a service restart becomes failed with an explanatory error instead of locking Close.
- **Real-time:** active run updates rows and summary through SSE; reconnects reload run state (FR-3.3.8).

## 4. Container details

Drawer or full-height panel opened from a row (FR-3.1.4, FR-3.3.1, FR-3.6.3).

- **Content:** name, project/service, image:tag, local image ID and digest, remote digest, state, health, restart policy, created, networks, ports, mounts summary, relevant labels, auto-update toggle, actions (Check, Update), recent history (last 5). The panel opens from the container name or row and fetches a fresh inspect response.
- **States:** loading; inspect error with retry; no history empty state; update confirmation; live progress if an update is running for this container.

## 5. History

Update log (FR-3.6.1, FR-3.6.2).

- **Content:** table (time, container, project, from → to, status, trigger, duration), filters by container and status, 20-entry pagination, row opens entry details (message, digests, image IDs).
- **States:** loading; empty ("No updates yet" with a hint to enable containers); error with retry.
- **Behavior:** live refresh when a run finishes; the current filter and page are preserved. History pagination scans the newest-first sequence index; there is no separate time index.

## 6. Settings

Tabbed settings page (FR-3.2.4, FR-3.4.1–FR-3.4.3, FR-3.5.1–FR-3.5.4, FR-3.7.3, FR-3.7.4).

- **Layout:** Schedule, Notifications, Registries, Security and About tabs; the shared header shows dirty/saved state with Discard and Save changes. Inactive panels stay mounted but hidden; tabs wrap below 540 px so every section remains visible.
- **Behavior:** validation errors appear inline and switch to the tab that owns the first invalid field. Save applies without a restart. Masked secrets keep their stored value unless replaced. "Send test" saves pending edits first; failures keep the form intact.
- **States:** loading; load error with retry; overview warning with retry while settings remain editable; saving state on the shared action bar.

### 6.1 Schedule
- Enable scheduler; mode interval (hours) or daily time; maintenance window start/end with "allow all day"; timezone read-only.
- Shows next run preview and last run.
- Validation: interval 1–168, start ≠ end, HH:MM format; health timeout 30–3600 s and settle time 5–600 s.

### 6.2 Notifications
- DSM notifications toggle + availability hint + "Send test".
- Telegram: token (masked), chat ID, enable, "Send test".
- Webhook: URL, secret (masked), enable, "Send test", last response status.
- Event checkboxes: updates installed, failures/rollbacks, check errors.
- Save applies without restart (FR-3.7.4).

### 6.3 Registries
- List of registry credentials: host, username, masked password, remove; add form; "Test" per entry.
- A test requires an image reference whose registry host matches the credential.
- Hint that Docker Hub official images work anonymously.

### 6.4 Security
- Change password (current + new + confirmation, minimum 10 characters, maximum 72 bytes).
- Session note; logout everywhere with confirmation (invalidates sessions). An expired cookie on any protected request redirects to Login with `next` preserved.

### 6.5 About
- App version, Docker Engine version/API, data file location, log path, timezone, uptime, link to README install notes.

## 7. Shared components

- App shell: top bar with product mark, primary nav (Containers, History, Settings), scheduler chip, theme toggle, account menu.
- Status badge and state dot with accessible text labels (not color-only).
- Toggle switch with label and disabled reason tooltip.
- Confirm dialog (destructive actions).
- Toast stack (success, error, info) with auto-dismiss and manual close.
- Field with inline error, help text and dirty state.
- Secret input with reveal toggle and "unchanged" placeholder.
- Skeleton, empty state, error state with retry.
- Relative time + absolute time tooltip.
- Theme: light/dark/system, persisted in `localStorage`, follows OS changes.

## 8. Responsive behavior

- ≥1140 px: full five-column tables; summary cards stay in one row above 1100 px.
- 1024–1139 px: the container table hides the Last update column so row actions stay visible; summary cards use two columns at 1100 px and below.
- 761–1023 px: container and history rows become cards; summary cards use two columns; the top bar stays on one row.
- 521–760 px: card rows; the top bar nav wraps to a second row, search takes a full row, history filters stack and dialogs become bottom sheets.
- ≤540 px: settings tabs wrap; ≤520 px: the container detail panel becomes full-screen; ≤420 px: container filter tabs use a 2×2 grid.
- Summary cards use a 2×2 grid below 520 px.
- Minimum supported width: 360 px.
