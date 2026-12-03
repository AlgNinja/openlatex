# OpenLaTeX

An open-source, self-hosted Overleaf alternative with a live LaTeX editor, TeXstudio-style 1-click toolbar, PDF export, salted `bcrypt` password hashing, multi-session authentication, and a hardened compiler container.

## Quick Start (Docker Compose)

1. Review `.env` (defaults use `changeMe` for `POSTGRES_PASSWORD` — replace it in production).
2. Start all services:
   ```bash
   docker compose up --build
   ```
3. Open [http://localhost:3000](http://localhost:3000).

---

## Project Structure (Beginner Guide)

```text
openlatex/
├── .env / .env.example        # Environment variables (DB credentials, bcrypt cost, compile limits)
├── docker-compose.yml         # Wires together db, compiler, backend, and frontend containers
│
├── backend/                   # Go API server (auth, documents, compile proxy)
│   ├── cmd/server/main.go     # Entry point: connects DB, runs migrations, registers routes
│   └── internal/
│       ├── config/            # Reads environment variables into a typed Config struct
│       ├── db/                # PostgreSQL connection pool (pgxpool) & auto-migrations
│       ├── httputil/          # Shared JSON response helpers
│       ├── middleware/        # Security headers, CSRF check, and per-IP rate limiter
│       ├── auth/              # Salted bcrypt hashing, multi-session cookies, login/register
│       ├── documents/         # Document CRUD + optimistic version conflict checks
│       └── compiler/          # Worker semaphore + proxy to the compiler container & PDF export
│
├── compiler/                  # Isolated LaTeX compiler container (no internet/LAN access)
│   ├── Dockerfile             # Debian slim + TeX Live + non-root latexuser
│   ├── main.go                # HTTP worker running pdflatex in per-job /tmp directories
│   ├── proc_unix.go           # Kills the entire pdflatex process group on timeout (Linux)
│   └── proc_windows.go        # Process kill fallback for local Windows testing
│
└── frontend/                  # TypeScript + React + Vite web app
    ├── nginx.conf             # Serves static app and proxies /api/* to the Go backend
    └── src/
        ├── api.ts             # Typed fetch wrapper (sends cookies & CSRF header)
        ├── types.ts           # Shared TypeScript interfaces
        ├── App.tsx            # Main workspace coordinator
        └── components/
            ├── AuthPage.tsx        # Sign in & registration screen
            ├── TopNav.tsx          # Title bar, Save, Compile, Export PDF, Sessions, Logout
            ├── Toolbar.tsx         # TeXstudio-style 1-click LaTeX snippet buttons
            ├── DocumentSidebar.tsx # Document list, create, switch, delete
            ├── LatexEditor.tsx     # CodeMirror 6 live LaTeX editor
            ├── PdfPreview.tsx      # Scrollable PDF.js viewer + collapsible compiler logs
            └── SessionsModal.tsx   # View & revoke active login sessions across devices
```

---

## Security Highlights

* **Passwords:** Hashed with `bcrypt` (cost >= 12), which automatically generates a unique 128-bit cryptographic salt per user.
* **Multi-Session Auth:** Every login creates a separate row in `sessions` using a random 256-bit token stored as a `SHA-256` hash in PostgreSQL and sent in an `HttpOnly`, `SameSite=Lax` cookie.
* **Sandboxed Compilation:** `pdflatex` runs inside a separate `compiler` container with `--no-shell-escape`, `openin_any=p`, `openout_any=p`, a read-only root filesystem, `internal: true` networking (no internet), dropped Linux capabilities, and strict timeouts.
* **Concurrency:** Go's `pgxpool` handles concurrent database queries, a bounded semaphore caps concurrent compiles, and `version` checks prevent silent overwrites when editing the same document in two tabs.
