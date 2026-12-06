-- 001_init.sql: core schema. JSON columns are TEXT guarded by json_valid().
-- Timestamps are UTC ISO-8601 strings.

CREATE TABLE startups (
                          id          INTEGER PRIMARY KEY,
                          name        TEXT NOT NULL,
                          domain      TEXT NOT NULL UNIQUE,
                          sector      TEXT NOT NULL DEFAULT '',
                          stage       TEXT NOT NULL DEFAULT '',
                          city        TEXT NOT NULL DEFAULT '',
                          one_liner   TEXT NOT NULL DEFAULT '',
                          why_picked  TEXT NOT NULL DEFAULT '',
                          tech_stack  TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(tech_stack)),
                          founded_year INTEGER,
                          team_size   TEXT NOT NULL DEFAULT '',
                          careers_url TEXT NOT NULL DEFAULT '',
                          source_url  TEXT NOT NULL DEFAULT '',
                          embedding   BLOB,
                          created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE founders (
                          id               INTEGER PRIMARY KEY,
                          startup_id       INTEGER NOT NULL REFERENCES startups(id) ON DELETE CASCADE,
                          name             TEXT NOT NULL,
                          role             TEXT NOT NULL DEFAULT '',
                          college          TEXT NOT NULL DEFAULT '',
                          past_companies   TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(past_companies)),
    -- [{company, role, years}] shown on the founder profile view
                          experience       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(experience)),
                          city             TEXT NOT NULL DEFAULT '',
                          interests        TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(interests)),
                          bio              TEXT NOT NULL DEFAULT '',
                          profile_url      TEXT NOT NULL DEFAULT '',
                          email            TEXT NOT NULL DEFAULT '',
                          email_status     TEXT NOT NULL DEFAULT 'unknown'
                              CHECK (email_status IN ('verified','risky','catch_all','invalid','unknown')),
                          email_confidence REAL NOT NULL DEFAULT 0 CHECK (email_confidence BETWEEN 0 AND 1),
                          email_checked_at TEXT,
    -- map of field name -> source URL, so every fact is traceable
                          source_urls      TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(source_urls)),
                          embedding        BLOB,
                          created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_founders_startup ON founders(startup_id);

CREATE TABLE profiles (
                          id            INTEGER PRIMARY KEY,
                          public_id   TEXT NOT NULL UNIQUE DEFAULT (lower(hex(randomblob(16)))), -- opaque id exposed by the API
                          raw_text      TEXT NOT NULL DEFAULT '',
                          facts         TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(facts)),
                          embedding     BLOB,
                          confirmed_at  TEXT,
                          created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
                          updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE matches (
                         id          INTEGER PRIMARY KEY,
                         public_id   TEXT NOT NULL UNIQUE DEFAULT (lower(hex(randomblob(16)))), -- opaque id exposed by the API
                         profile_id  INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
                         founder_id  INTEGER NOT NULL REFERENCES founders(id) ON DELETE CASCADE,
                         rank        INTEGER NOT NULL DEFAULT 0, -- final position after the diversity cut
                         score       REAL NOT NULL,
                         rule_score  REAL NOT NULL DEFAULT 0,
                         embed_score REAL NOT NULL DEFAULT 0,
                         hooks       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(hooks)),
                         reason      TEXT NOT NULL DEFAULT '',
                         created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
                         UNIQUE (profile_id, founder_id)
);
CREATE INDEX idx_matches_profile_rank ON matches(profile_id, rank);

CREATE TABLE drafts (
                        id               INTEGER PRIMARY KEY,
                        public_id   TEXT NOT NULL UNIQUE DEFAULT (lower(hex(randomblob(16)))), -- opaque id exposed by the API
                        match_id         INTEGER NOT NULL UNIQUE REFERENCES matches(id) ON DELETE CASCADE,
                        subject          TEXT NOT NULL DEFAULT '',
                        body             TEXT NOT NULL DEFAULT '',
                        edited_body      TEXT NOT NULL DEFAULT '',
                        generator        TEXT NOT NULL DEFAULT 'template' CHECK (generator IN ('template','llm')),
    -- Why the draft fell back to the template generator; NULL when it did not.
                        fallback_reason  TEXT,
                        validator_report TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(validator_report)),
                        created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
                        updated_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE outreach (
                          id         INTEGER PRIMARY KEY,
                          public_id   TEXT NOT NULL UNIQUE DEFAULT (lower(hex(randomblob(16)))), -- opaque id exposed by the API
                          draft_id   INTEGER NOT NULL UNIQUE REFERENCES drafts(id) ON DELETE CASCADE,
                          status     TEXT NOT NULL DEFAULT 'drafted'
                              CHECK (status IN ('drafted','test_sent','replied','follow_up','closed')),
                          notes      TEXT NOT NULL DEFAULT '',
                          updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_outreach_status ON outreach(status);

-- Every status change, so the tracker can show "what happened next".
CREATE TABLE outreach_events (
                                 id          INTEGER PRIMARY KEY,
                                 outreach_id INTEGER NOT NULL REFERENCES outreach(id) ON DELETE CASCADE,
                                 status      TEXT NOT NULL
                                     CHECK (status IN ('drafted','test_sent','replied','follow_up','closed')),
                                 note        TEXT NOT NULL DEFAULT '',
                                 created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_outreach_events_outreach ON outreach_events(outreach_id, created_at);

-- Every address tried for a founder, with evidence. Backs the email-finding
-- section of the methodology Doc and the cost-per-1000 numbers.
CREATE TABLE email_candidates (
                                  id          INTEGER PRIMARY KEY,
                                  founder_id  INTEGER NOT NULL REFERENCES founders(id) ON DELETE CASCADE,
                                  address     TEXT NOT NULL,
                                  pattern     TEXT NOT NULL DEFAULT '',   -- e.g. first.last
                                  mx_ok       INTEGER NOT NULL DEFAULT 0 CHECK (mx_ok IN (0,1)),
                                  catch_all   INTEGER NOT NULL DEFAULT 0 CHECK (catch_all IN (0,1)),
                                  smtp_result TEXT NOT NULL DEFAULT 'not_checked'
                                      CHECK (smtp_result IN ('not_checked','accepted','rejected','blocked','timeout')),
                                  smtp_detail TEXT NOT NULL DEFAULT '',
                                  status      TEXT NOT NULL DEFAULT 'unknown'
                                      CHECK (status IN ('verified','risky','catch_all','invalid','unknown')),
                                  checked_at  TEXT,
                                  UNIQUE (founder_id, address)
);

-- Log of every page used to build the database, with the robots.txt result,
-- so sourcing is auditable against each site's rules.
CREATE TABLE sources (
                         id             INTEGER PRIMARY KEY,
                         url            TEXT NOT NULL UNIQUE,
                         kind           TEXT NOT NULL DEFAULT '',  -- directory | company_site | press | github
                         robots_allowed INTEGER NOT NULL DEFAULT 1 CHECK (robots_allowed IN (0,1)),
                         fetched_at     TEXT,
                         note           TEXT NOT NULL DEFAULT ''
);