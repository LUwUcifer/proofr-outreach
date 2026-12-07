package store

// All SQL lives here. Parameters are numbered (?1, ?2, ...) so a value can be
// reused. The queries are also exercised against the real schema by
// scripts/check_queries.py, which reads these constants.

const founderCols = `f.id, f.startup_id, f.name, f.role, f.college, f.past_companies, f.experience,
	f.city, f.interests, f.bio, f.profile_url, f.email, f.email_status, f.email_confidence,
	f.email_checked_at, f.source_urls, f.created_at`

const startupCols = `s.id, s.name, s.domain, s.sector, s.stage, s.city, s.one_liner, s.why_picked,
	s.tech_stack, s.founded_year, s.team_size, s.careers_url, s.source_url, s.created_at`

const qProfileByMatch = `SELECT p.public_id, p.facts, p.confirmed_at, p.created_at, p.updated_at
FROM profiles p JOIN matches m ON m.profile_id = p.id WHERE m.public_id = ?1`

const qGetMatchByPublicID = `SELECT m.public_id, m.rank, m.score, m.rule_score, m.embed_score,
m.hooks, m.reason, m.created_at, d.public_id,
` + founderCols + `, ` + startupCols + `
FROM matches m
JOIN profiles p  ON p.id = m.profile_id
JOIN founders f  ON f.id = m.founder_id
JOIN startups s  ON s.id = f.startup_id
LEFT JOIN drafts d ON d.match_id = m.id
WHERE m.public_id = ?1`

const qDraftByMatch = `SELECT d.public_id, m.public_id, p.public_id,
d.subject, d.body, d.edited_body, d.generator, d.fallback_reason,
d.validator_report, o.public_id, d.featured_project_index, d.created_at, d.updated_at
FROM drafts d
JOIN matches m  ON m.id = d.match_id
JOIN profiles p ON p.id = m.profile_id
LEFT JOIN outreach o ON o.draft_id = d.id
WHERE m.public_id = ?1`

const qDraftByID = `SELECT d.public_id, m.public_id, p.public_id,
d.subject, d.body, d.edited_body, d.generator, d.fallback_reason,
d.validator_report, o.public_id, d.featured_project_index, d.created_at, d.updated_at
FROM drafts d
JOIN matches m  ON m.id = d.match_id
JOIN profiles p ON p.id = m.profile_id
LEFT JOIN outreach o ON o.draft_id = d.id
WHERE d.public_id = ?1`

const qInsertDraft = `INSERT INTO drafts(match_id, subject, body, edited_body, generator, fallback_reason, validator_report)
SELECT m.id, ?2, ?3, '', ?4, ?5, ?6 FROM matches m WHERE m.public_id = ?1`

const qUpdateDraft = `UPDATE drafts
SET subject = ?2, body = ?3, edited_body = ?4, generator = ?5, fallback_reason = ?6,
    validator_report = ?7, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now')
WHERE public_id = ?1`

const qUpsertDraftEdits = `UPDATE drafts
SET subject = ?2, edited_body = ?3, validator_report = ?4,
    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now')
WHERE public_id = ?1`

const qDraftMatchID = `SELECT id FROM matches WHERE public_id = ?1`
const qDraftRowID = `SELECT id FROM drafts WHERE public_id = ?1`

const qOutreachForDraft = `SELECT id FROM outreach WHERE draft_id = ?1`
const qCreateOutreachForDraft = `INSERT INTO outreach(draft_id, status) VALUES (?1, 'drafted')`
const qSetOutreachStatus = `UPDATE outreach
SET status = ?2, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE draft_id = ?1`
const qAppendOutreachEvent = `INSERT INTO outreach_events(outreach_id, status, note) VALUES (?1, ?2, ?3)`

// ?1 after-id, ?2 q, ?3 sector, ?4 city, ?5 limit
const qListStartups = `SELECT ` + startupCols + `
FROM startups s
WHERE s.id > ?1
  AND (?2 = '' OR s.name LIKE '%' || ?2 || '%' ESCAPE '\' OR s.one_liner LIKE '%' || ?2 || '%' ESCAPE '\')
  AND (?3 = '' OR s.sector = ?3 COLLATE NOCASE)
  AND (?4 = '' OR s.city = ?4 COLLATE NOCASE)
ORDER BY s.id
LIMIT ?5`

const qGetStartup = `SELECT ` + startupCols + ` FROM startups s WHERE s.id = ?1`

const qStartupFounders = `SELECT ` + founderCols + ` FROM founders f WHERE f.startup_id = ?1 ORDER BY f.id`

const qGetFounder = `SELECT ` + founderCols + `, ` + startupCols + `
FROM founders f JOIN startups s ON s.id = f.startup_id
WHERE f.id = ?1`

const qListFoundersWithStartup = `SELECT ` + founderCols + `, ` + startupCols + `, f.embedding
FROM founders f JOIN startups s ON s.id = f.startup_id
ORDER BY f.id`

const qUpdateFounderEmbedding = `UPDATE founders SET embedding = ?2 WHERE id = ?1`

const qUpdateProfileEmbedding = `UPDATE profiles
SET embedding = ?2, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE public_id = ?1`

const qProfileRowID = `SELECT id FROM profiles WHERE public_id = ?1`

const qDeleteMatchesForProfile = `DELETE FROM matches WHERE profile_id = ?1`

const qInsertMatch = `INSERT INTO matches(profile_id, founder_id, rank, score, rule_score,
embed_score, hooks, reason) VALUES (?1,?2,?3,?4,?5,?6,?7,?8)`

const qListMatches = `SELECT m.public_id, m.rank, m.score, m.rule_score, m.embed_score,
m.hooks, m.reason, m.created_at, d.public_id,
` + founderCols + `, ` + startupCols + `
FROM matches m
JOIN profiles p  ON p.id = m.profile_id
JOIN founders f  ON f.id = m.founder_id
JOIN startups s  ON s.id = f.startup_id
LEFT JOIN drafts d ON d.match_id = m.id
WHERE p.public_id = ?1
ORDER BY m.rank`

const qCountStartups = `SELECT COUNT(*) FROM startups`
const qCountFounders = `SELECT COUNT(*) FROM founders`
const qCountSources = `SELECT COUNT(*) FROM sources`
const qFoundersByEmailStatus = `SELECT email_status, COUNT(*) FROM founders GROUP BY email_status`
const qStartupsBySector = `SELECT sector, COUNT(*) FROM startups WHERE sector <> '' GROUP BY sector`
const qStartupsByCity = `SELECT city, COUNT(*) FROM startups WHERE city <> '' GROUP BY city`

const profileCols = `p.public_id, p.facts, p.confirmed_at, p.created_at, p.updated_at`

const qInsertProfile = `INSERT INTO profiles(facts) VALUES (?1)`
const qProfilePublicIDByRow = `SELECT public_id FROM profiles WHERE id = ?1`
const qGetProfile = `SELECT ` + profileCols + ` FROM profiles p WHERE p.public_id = ?1`
const qUpdateProfileFacts = `UPDATE profiles
SET facts = ?2, confirmed_at = NULL, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now')
WHERE public_id = ?1`
const qConfirmProfile = `UPDATE profiles
SET confirmed_at = strftime('%Y-%m-%dT%H:%M:%SZ','now'), updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now')
WHERE public_id = ?1`
const qDeleteProfile = `DELETE FROM profiles WHERE public_id = ?1`

const outreachCols = `o.public_id, d.public_id, m.public_id, o.status, o.notes,
	f.name, s.name, d.subject, o.updated_at, o.id`

const outreachJoin = `FROM outreach o
JOIN drafts d   ON d.id = o.draft_id
JOIN matches m  ON m.id = d.match_id
JOIN profiles p ON p.id = m.profile_id
JOIN founders f ON f.id = m.founder_id
JOIN startups s ON s.id = f.startup_id`

// ?1 profile public id, ?2 status, ?3 cursor updated_at, ?4 cursor id, ?5 limit
// An empty ?3 means "first page".
const qListOutreach = `SELECT ` + outreachCols + ` ` + outreachJoin + `
WHERE p.public_id = ?1
  AND (?2 = '' OR o.status = ?2)
  AND (?3 = '' OR (o.updated_at, o.id) < (?3, ?4))
ORDER BY o.updated_at DESC, o.id DESC
LIMIT ?5`

const qGetOutreach = `SELECT ` + outreachCols + ` ` + outreachJoin + ` WHERE o.public_id = ?1`

const qOutreachEvents = `SELECT id, outreach_id, status, note, created_at
FROM outreach_events WHERE outreach_id = ?1 ORDER BY created_at, id`

const qOutreachRowID = `SELECT id FROM outreach WHERE public_id = ?1`
const qUpdateOutreachNotes = `UPDATE outreach
SET notes = ?2, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id = ?1`
const qUpdateOutreachStatus = `UPDATE outreach
SET status = ?2, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id = ?1`
const qInsertOutreachEvent = `INSERT INTO outreach_events(outreach_id, status, note) VALUES (?1, ?2, ?3)`
