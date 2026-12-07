# Proofr Outreach Tool

A cold-emailing tool built for the Proofr Founding Full-Stack Tech Internship. It matches a user's CV to founders of Indian startups, ranks them by shared hooks (college, city, past employers, skills), generates personalized emails, and tracks outreach.

## Architecture

| Path | Stack | Purpose |
| --- | --- | --- |
| `api-go/` | Go (`net/http`) | Core API, SQLite database, SMTP sender, and email verifier |
| `ml-py/` | Python (FastAPI) | CV parsing (PDF/DOCX), rule-based fact extraction, and text embeddings |
| `web/` | Next.js (TypeScript, Tailwind) | Frontend UI |
| `scripts/` | Python | Utilities for generating seed data |
| `data/seed/` | CSV | Files used to populate the database |
| `docker-compose.yml` | Docker Compose | Orchestrates the API, ML service, and Mailpit (local SMTP) |

## Prerequisites

- **Docker & Docker Compose**
- **Node.js** v18 or higher, and npm
- **Python 3.12**, for running local scripts. Python 3.13+ may have issues compiling ML dependencies such as `greenlet`.
- **Go 1.26+** (optional), only needed to run the Go API outside Docker

## Local Setup

### 1. Clone the repository and set up environment variables

```bash
git clone <your-repo-url>
cd proofr-outreach

# Backend environment
cp .env.example .env

# Frontend environment
cp web/.env.local.example web/.env.local
```

Open `.env` and set `TEST_RECIPIENT` to your own email address. The app only sends test emails to this address and never emails real founders.

### 2. Generate seed data

A Python script generates realistic test data (40 startups and 80 founders) into `data/seed/`.

```bash
cd scripts

# Use a virtual environment to avoid system package conflicts
python3.12 -m venv .venv
.venv/bin/pip install requests beautifulsoup4

# Generate the CSVs into the root data/seed/ directory
.venv/bin/python generate_seed_data.py

cd ..
```

### 3. Start the backend stack (Docker)

Build and start the Go API, Python ML service, and Mailpit SMTP server:

```bash
docker compose up -d --build --wait
```

The `--wait` flag blocks until all services pass their health checks.

### 4. Seed the database

Load the CSVs into the SQLite database running inside the Docker container:

```bash
docker compose exec -T api /app/seed
```

Expected output:

```text
level=INFO msg=seeded startups=40 founders=80 sources=80
```

### 5. Run the email prober (Phase 2)

The seed data includes generated emails marked as risky. This script runs MX and SMTP checks to verify whether they work, then updates the database.

```bash
cd api-go
go run ./cmd/probe
cd ..
```

### 6. Start the frontend

```bash
cd web
npm install
npm run dev
```

Open <http://localhost:3000> in your browser.

## How to Use the App

1. **Upload CV.** Drop a PDF, DOCX, or TXT file on the homepage, or enter details manually. The ML service parses it.
2. **Confirm details.** Review the extracted facts (name, college, skills, etc.) and click **Confirm & find matches**.
3. **Matches.** The engine runs matching against the 40 seeded startups and ranks founders by shared hooks. You'll see a score and the exact hooks (e.g., "Both studied at IIT Bombay").
4. **Draft email.** Click **Draft email** on a match. The Go backend generates a personalized template using the shared hooks and your projects.
5. **Test send.** Click **Test-send to yourself**. The email is sent to Mailpit.
6. **View email.** Go to <http://localhost:8025> (Mailpit UI) to see the rendered email.
7. **Outreach board.** Open the **Board** tab in the header for a Trello-style kanban board tracking your outreach statuses.

## Running Tests

Run the full suite (Go unit tests, Python ML tests, and frontend linting):

```bash
make test
```

Or run each part individually:

```bash
# Go API & matcher tests
cd api-go && go test ./...

# Python ML & parser tests
cd ml-py && .venv/bin/python -m pytest -q

# Frontend
cd web && npm run lint
```

## Troubleshooting

| Problem | Fix |
| --- | --- |
| "Externally managed environment" when running Python | Don't use a global `pip install`. Always use the virtual environment (`scripts/.venv/bin/python` or `ml-py/.venv/bin/python`). |
| Frontend shows old data | Next.js caches aggressively. After reseeding the database, restart the frontend server and open the app in a new Incognito window. |
| Database is empty after restart | Stop the stack with `docker compose down` (without `-v`). Using `-v` wipes the persistent `dbdata` volume. |
| Port conflicts | If ports 8080, 8000, 3000, or 8025 are in use, stop the conflicting services or change the mappings in `docker-compose.yml` and `web/.env.local`. |
