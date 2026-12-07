Proofr Outreach Tool
A cold-emailing tool designed for the Proofr Founding Full-Stack Tech Internship. It matches a user's CV to founders of Indian startups, ranks them based on shared hooks (college, city, past employers, skills), generates personalized emails, and tracks outreach.

Architecture
api-go/: Go (net/http). The core API, SQLite database, SMTP sender, and email verifier.

ml-py/: Python (FastAPI). Handles CV parsing (PDF/DOCX), rule-based fact extraction, and text embeddings.

web/: Next.js (TypeScript, Tailwind). The frontend UI.

scripts/: Python utilities for generating seed data.

data/seed/: CSV files used to populate the database.

docker-compose.yml: Orchestrates the API, ML service, and Mailpit (local SMTP).

Prerequisites
Before you begin, ensure you have the following installed:

Docker & Docker Compose

Node.js (v18 or higher) & npm

Python 3.12 (For running local scripts. Note: Python 3.13+ may have issues compiling ML dependencies like greenlet).

Go 1.26+ (Optional: only if you want to run the Go API outside of Docker).

## Local Setup Guide
1. Clone the repository and set up environment variables
   bash
   git clone <your-repo-url>
   cd proofr-outreach

# Set up backend environment
cp .env.example .env

# Set up frontend environment
cp web/.env.local.example web/.env.local
Open .env and set TEST_RECIPIENT to your actual email address. The app will only send test emails to this address (it will never email real founders).

2. Generate Seed Data
   We use a Python script to generate realistic test data (startups and founders).

bash
cd scripts

# Create a virtual environment to avoid system package conflicts
python3.12 -m venv .venv
.venv/bin/pip install requests beautifulsoup4

# Generate the CSVs into the root data/seed/ directory
.venv/bin/python generate_seed_data.py

cd ..
Note: This generates 40 startups and 80 founders in data/seed/.

3. Start the Backend Stack (Docker)
   Build and start the Go API, Python ML service, and Mailpit SMTP server.

bash
docker compose up -d --build --wait
The --wait flag blocks until all services pass their health checks.

4. Seed the Database
   Load the CSVs into the SQLite database running inside the Docker container.

bash
docker compose exec -T api /app/seed
Expected output: level=INFO msg=seeded startups=40 founders=80 sources=80

5. Run the Email Prober (Phase 2)
   The seed data includes generated emails marked as risky. This script runs MX and SMTP checks to verify if they actually work and updates the database.

bash
cd api-go
go run ./cmd/probe
cd ..
6. Start the Frontend
   bash
   cd web
   npm install
   npm run dev
   Open http://localhost:3000 in your browser.

## How to Use the App
Upload CV: Drop a PDF, DOCX, or TXT file on the homepage (or enter details manually). The ML service parses it.

Confirm Details: Review the extracted facts (Name, College, Skills, etc.) and click Confirm & find matches.

Matches: The engine automatically runs matching against the 40 seeded startups, ranking founders based on shared hooks. You'll see a score and the exact hooks (e.g., "Both studied at IIT Bombay").

Draft Email: Click Draft email on a match. The Go backend generates a personalized template using the shared hooks and your projects.

Test Send: Click Test-send to yourself. The email will be sent to Mailpit.

View Email: Go to http://localhost:8025 (Mailpit UI) to view the rendered email.

Outreach Board: Check the Board tab in the header to see a Trello-style kanban board tracking your outreach statuses.

🧪 Running Tests
To run the full test suite (Go unit tests, Python ML tests, and frontend linting):

bash
make test
To run them individually:

bash
# Go API & Matcher tests
cd api-go && go test ./...

# Python ML & Parser tests
cd ml-py && .venv/bin/python -m pytest -q

# Frontend
cd web && npm run lint
🛠 Troubleshooting
"Externally managed environment" when running Python: Do not use global pip install. Always use the virtual environment (scripts/.venv/bin/python or ml-py/.venv/bin/python).

Frontend shows old data: Next.js caches aggressively. If you reseed the database, restart the frontend server and open the app in a new Incognito window.

Database is empty after restart: Ensure you used docker compose down (without -v) when stopping the stack. Using -v wipes the persistent dbdata volume.

Port Conflicts: If ports 8080, 8000, 3000, or 8025 are in use, stop the conflicting services or change the mappings in docker-compose.yml and web/.env.local.