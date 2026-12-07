package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/luwucifer/proofr-outreach/api-go/internal/db"
	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

// SQL implements Store on top of database/sql.
type SQL struct{ db *sql.DB }

func NewSQL(d *sql.DB) *SQL { return &SQL{db: d} }

var _ Store = (*SQL)(nil)

type scanner interface{ Scan(dest ...any) error }

type startupRaw struct {
	s             models.Startup
	tech, created string
	year          sql.NullInt64
}

func (x *startupRaw) dest() []any {
	s := &x.s
	return []any{&s.ID, &s.Name, &s.Domain, &s.Sector, &s.Stage, &s.City, &s.OneLiner,
		&s.WhyPicked, &x.tech, &x.year, &s.TeamSize, &s.CareersURL, &s.SourceURL, &x.created}
}

func (x *startupRaw) finish() (models.Startup, error) {
	s := x.s
	if err := db.ScanJSONCol(x.tech, &s.TechStack); err != nil {
		return s, err
	}
	if s.TechStack == nil {
		s.TechStack = []string{}
	}
	if x.year.Valid {
		y := int(x.year.Int64)
		s.FoundedYear = &y
	}
	s.CreatedAt = parseTime(x.created)
	return s, nil
}

func (s *SQL) ListFoundersWithStartup(ctx context.Context) ([]FounderWithStartup, error) {
	rows, err := s.db.QueryContext(ctx, qListFoundersWithStartup)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FounderWithStartup
	for rows.Next() {
		var fr founderRaw
		var sr startupRaw
		var emb []byte
		dest := append(fr.dest(), sr.dest()...)
		dest = append(dest, &emb)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		f, err := fr.finish()
		if err != nil {
			return nil, err
		}
		f.Embedding = emb
		st, err := sr.finish()
		if err != nil {
			return nil, err
		}
		out = append(out, FounderWithStartup{Founder: f, Startup: st})
	}
	return out, rows.Err()
}

func (s *SQL) UpdateFounderEmbedding(ctx context.Context, founderID int64, blob []byte) error {
	return s.execOne(ctx, qUpdateFounderEmbedding, founderID, blob)
}

func (s *SQL) UpdateProfileEmbedding(ctx context.Context, profilePublicID string, blob []byte) error {
	return s.execOne(ctx, qUpdateProfileEmbedding, profilePublicID, blob)
}

func (s *SQL) profileRowID(ctx context.Context, publicID string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, qProfileRowID, publicID).Scan(&id)
	return id, notFound(err)
}

func (s *SQL) ReplaceMatches(ctx context.Context, profilePublicID string, matches []MatchInput) error {
	pid, err := s.profileRowID(ctx, profilePublicID)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, qDeleteMatchesForProfile, pid); err != nil {
		return err
	}
	for _, m := range matches {
		hooks, err := db.MarshalJSONCol(m.Hooks)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, qInsertMatch,
			pid, m.FounderID, m.Rank, m.Score, m.RuleScore, m.EmbedScore,
			hooks, m.Reason); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQL) ListMatches(ctx context.Context, profilePublicID string) ([]MatchDetail, error) {
	rows, err := s.db.QueryContext(ctx, qListMatches, profilePublicID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MatchDetail{}
	for rows.Next() {
		var (
			m       models.Match
			hooks   string
			created string
			draftID sql.NullString
			fr      founderRaw
			sr      startupRaw
		)
		dest := []any{&m.PublicID, &m.Rank, &m.Score, &m.RuleScore, &m.EmbedScore,
			&hooks, &m.Reason, &created, &draftID}
		dest = append(dest, fr.dest()...)
		dest = append(dest, sr.dest()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if err := db.ScanJSONCol(hooks, &m.Hooks); err != nil {
			return nil, err
		}
		if m.Hooks == nil {
			m.Hooks = []models.Hook{}
		}
		m.CreatedAt = parseTime(created)
		f, err := fr.finish()
		if err != nil {
			return nil, err
		}
		st, err := sr.finish()
		if err != nil {
			return nil, err
		}
		out = append(out, MatchDetail{
			Match:   m,
			Founder: f,
			Startup: st,
			DraftID: draftID.String,
		})
	}
	return out, rows.Err()
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func parseNullTime(s sql.NullString) *time.Time {
	if !s.Valid || s.String == "" {
		return nil
	}
	t := parseTime(s.String)
	return &t
}

// ---- row scanners ----

func scanStartup(r scanner) (models.Startup, error) {
	var (
		s             models.Startup
		tech, created string
		year          sql.NullInt64
	)
	if err := r.Scan(&s.ID, &s.Name, &s.Domain, &s.Sector, &s.Stage, &s.City, &s.OneLiner,
		&s.WhyPicked, &tech, &year, &s.TeamSize, &s.CareersURL, &s.SourceURL, &created); err != nil {
		return s, err
	}
	if err := db.ScanJSONCol(tech, &s.TechStack); err != nil {
		return s, err
	}
	if s.TechStack == nil {
		s.TechStack = []string{}
	}
	if year.Valid {
		y := int(year.Int64)
		s.FoundedYear = &y
	}
	s.CreatedAt = parseTime(created)
	return s, nil
}

// founderDest returns scan destinations for founderCols, plus a finish func
// that decodes the JSON columns once the scan has happened.
type founderRaw struct {
	f                                      models.Founder
	past, exp, interests, sources, created string
	checked                                sql.NullString
}

func (x *founderRaw) dest() []any {
	f := &x.f
	return []any{&f.ID, &f.StartupID, &f.Name, &f.Role, &f.College, &x.past, &x.exp, &f.City,
		&x.interests, &f.Bio, &f.ProfileURL, &f.Email, &f.EmailStatus, &f.EmailConfidence,
		&x.checked, &x.sources, &x.created}
}

func (x *founderRaw) finish() (models.Founder, error) {
	f := x.f
	if err := db.ScanJSONCol(x.past, &f.PastCompanies); err != nil {
		return f, err
	}
	if err := db.ScanJSONCol(x.exp, &f.Experience); err != nil {
		return f, err
	}
	if err := db.ScanJSONCol(x.interests, &f.Interests); err != nil {
		return f, err
	}
	if err := db.ScanJSONCol(x.sources, &f.SourceURLs); err != nil {
		return f, err
	}
	if f.PastCompanies == nil {
		f.PastCompanies = []string{}
	}
	if f.Experience == nil {
		f.Experience = []models.Experience{}
	}
	if f.Interests == nil {
		f.Interests = []string{}
	}
	if f.SourceURLs == nil {
		f.SourceURLs = map[string]string{}
	}
	f.EmailCheckedAt = parseNullTime(x.checked)
	f.CreatedAt = parseTime(x.created)
	return f, nil
}

func scanFounder(r scanner) (models.Founder, error) {
	var x founderRaw
	if err := r.Scan(x.dest()...); err != nil {
		return models.Founder{}, err
	}
	return x.finish()
}

func scanProfile(r scanner) (models.Profile, error) {
	var (
		p                       models.Profile
		facts, created, updated string
		confirmed               sql.NullString
	)
	if err := r.Scan(&p.PublicID, &facts, &confirmed, &created, &updated); err != nil {
		return p, err
	}
	if err := db.ScanJSONCol(facts, &p.Facts); err != nil {
		return p, err
	}
	normalizeFacts(&p.Facts)
	p.ConfirmedAt = parseNullTime(confirmed)
	p.CreatedAt, p.UpdatedAt = parseTime(created), parseTime(updated)
	return p, nil
}

// NormalizeFacts makes nil slices empty so JSON output never contains null.
func normalizeFacts(f *models.ProfileFacts) {
	if f.Skills == nil {
		f.Skills = []string{}
	}
	if f.Companies == nil {
		f.Companies = []string{}
	}
	if f.Projects == nil {
		f.Projects = []models.Project{}
	}
	if f.Positions == nil {
		f.Positions = []string{}
	}
	if f.Interests == nil {
		f.Interests = []string{}
	}
	if f.Achievements == nil {
		f.Achievements = []string{}
	}
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---- startups, founders, stats ----

func (s *SQL) ListStartups(ctx context.Context, f StartupFilter) ([]models.Startup, string, error) {
	after, err := parseIDCursor(f.Cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, qListStartups,
		after, escapeLike(f.Q), f.Sector, f.City, f.Limit+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var items []models.Startup
	for rows.Next() {
		st, err := scanStartup(rows)
		if err != nil {
			return nil, "", err
		}
		items = append(items, st)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) > f.Limit {
		items = items[:f.Limit]
		next = idCursor(items[len(items)-1].ID)
	}
	return items, next, nil
}

func (s *SQL) GetStartup(ctx context.Context, id int64) (StartupDetail, error) {
	st, err := scanStartup(s.db.QueryRowContext(ctx, qGetStartup, id))
	if err != nil {
		return StartupDetail{}, notFound(err)
	}
	rows, err := s.db.QueryContext(ctx, qStartupFounders, id)
	if err != nil {
		return StartupDetail{}, err
	}
	defer rows.Close()
	founders := []models.Founder{}
	for rows.Next() {
		f, err := scanFounder(rows)
		if err != nil {
			return StartupDetail{}, err
		}
		founders = append(founders, f)
	}
	return StartupDetail{Startup: st, Founders: founders}, rows.Err()
}

func (s *SQL) GetFounder(ctx context.Context, id int64) (FounderDetail, error) {
	var (
		fr founderRaw
		sr struct {
			st            models.Startup
			tech, created string
			year          sql.NullInt64
		}
	)
	st := &sr.st
	dest := append(fr.dest(), &st.ID, &st.Name, &st.Domain, &st.Sector, &st.Stage, &st.City,
		&st.OneLiner, &st.WhyPicked, &sr.tech, &sr.year, &st.TeamSize, &st.CareersURL,
		&st.SourceURL, &sr.created)
	if err := s.db.QueryRowContext(ctx, qGetFounder, id).Scan(dest...); err != nil {
		return FounderDetail{}, notFound(err)
	}
	f, err := fr.finish()
	if err != nil {
		return FounderDetail{}, err
	}
	if err := db.ScanJSONCol(sr.tech, &st.TechStack); err != nil {
		return FounderDetail{}, err
	}
	if st.TechStack == nil {
		st.TechStack = []string{}
	}
	if sr.year.Valid {
		y := int(sr.year.Int64)
		st.FoundedYear = &y
	}
	st.CreatedAt = parseTime(sr.created)
	return FounderDetail{Founder: f, Startup: *st}, nil
}

func (s *SQL) count(ctx context.Context, q string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, q).Scan(&n)
	return n, err
}

func (s *SQL) groupCounts(ctx context.Context, q string, seed []string) (map[string]int, error) {
	out := map[string]int{}
	for _, k := range seed {
		out[k] = 0
	}
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

func (s *SQL) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	var err error
	if st.Startups, err = s.count(ctx, qCountStartups); err != nil {
		return st, err
	}
	if st.Founders, err = s.count(ctx, qCountFounders); err != nil {
		return st, err
	}
	if st.Sources, err = s.count(ctx, qCountSources); err != nil {
		return st, err
	}
	statuses := []string{models.EmailVerified, models.EmailRisky, models.EmailCatchAll, models.EmailInvalid, models.EmailUnknown}
	if st.FoundersByEmailStatus, err = s.groupCounts(ctx, qFoundersByEmailStatus, statuses); err != nil {
		return st, err
	}
	if st.StartupsBySector, err = s.groupCounts(ctx, qStartupsBySector, nil); err != nil {
		return st, err
	}
	if st.StartupsByCity, err = s.groupCounts(ctx, qStartupsByCity, nil); err != nil {
		return st, err
	}
	return st, nil
}

// ---- profiles ----

func (s *SQL) CreateProfile(ctx context.Context, facts models.ProfileFacts) (models.Profile, error) {
	normalizeFacts(&facts)
	js, err := db.MarshalJSONCol(facts)
	if err != nil {
		return models.Profile{}, err
	}
	res, err := s.db.ExecContext(ctx, qInsertProfile, js)
	if err != nil {
		return models.Profile{}, err
	}
	rowID, err := res.LastInsertId()
	if err != nil {
		return models.Profile{}, err
	}
	var pub string
	if err := s.db.QueryRowContext(ctx, qProfilePublicIDByRow, rowID).Scan(&pub); err != nil {
		return models.Profile{}, err
	}
	return s.GetProfile(ctx, pub)
}

func (s *SQL) GetProfile(ctx context.Context, publicID string) (models.Profile, error) {
	p, err := scanProfile(s.db.QueryRowContext(ctx, qGetProfile, publicID))
	return p, notFound(err)
}

func (s *SQL) UpdateProfileFacts(ctx context.Context, publicID string, facts models.ProfileFacts) (models.Profile, error) {
	normalizeFacts(&facts)
	js, err := db.MarshalJSONCol(facts)
	if err != nil {
		return models.Profile{}, err
	}
	if err := s.execOne(ctx, qUpdateProfileFacts, publicID, js); err != nil {
		return models.Profile{}, err
	}
	return s.GetProfile(ctx, publicID)
}

func (s *SQL) ConfirmProfile(ctx context.Context, publicID string) (models.Profile, error) {
	if err := s.execOne(ctx, qConfirmProfile, publicID); err != nil {
		return models.Profile{}, err
	}
	return s.GetProfile(ctx, publicID)
}

func (s *SQL) DeleteProfile(ctx context.Context, publicID string) error {
	return s.execOne(ctx, qDeleteProfile, publicID)
}

// execOne runs a statement that must affect exactly the targeted row.
func (s *SQL) execOne(ctx context.Context, q string, args ...any) error {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- outreach ----

func scanOutreach(r scanner) (OutreachItem, int64, error) {
	var (
		o       OutreachItem
		updated string
		rowID   int64
	)
	if err := r.Scan(&o.ID, &o.DraftID, &o.MatchID, &o.Status, &o.Notes,
		&o.FounderName, &o.StartupName, &o.Subject, &updated, &rowID); err != nil {
		return o, 0, err
	}
	o.UpdatedAt = parseTime(updated)
	return o, rowID, nil
}

func (s *SQL) ListOutreach(ctx context.Context, f OutreachFilter) ([]OutreachItem, string, error) {
	curTime, curID := "", int64(0)
	if f.Cursor != "" {
		p, err := decodeCursor(f.Cursor, 2)
		if err != nil {
			return nil, "", err
		}
		if _, err := time.Parse(time.RFC3339, p[0]); err != nil {
			return nil, "", ErrBadCursor
		}
		if _, err := fmt.Sscan(p[1], &curID); err != nil {
			return nil, "", ErrBadCursor
		}
		curTime = p[0]
	}
	rows, err := s.db.QueryContext(ctx, qListOutreach, f.ProfileID, f.Status, curTime, curID, f.Limit+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	type pair struct {
		item  OutreachItem
		rowID int64
	}
	var all []pair
	for rows.Next() {
		o, id, err := scanOutreach(rows)
		if err != nil {
			return nil, "", err
		}
		all = append(all, pair{o, id})
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(all) > f.Limit {
		all = all[:f.Limit]
		last := all[len(all)-1]
		next = encodeCursor(last.item.UpdatedAt.UTC().Format(time.RFC3339), fmt.Sprint(last.rowID))
	}
	items := make([]OutreachItem, 0, len(all))
	for _, p := range all {
		items = append(items, p.item)
	}
	return items, next, nil
}

func (s *SQL) GetOutreach(ctx context.Context, publicID string) (OutreachDetail, error) {
	o, rowID, err := scanOutreach(s.db.QueryRowContext(ctx, qGetOutreach, publicID))
	if err != nil {
		return OutreachDetail{}, notFound(err)
	}
	rows, err := s.db.QueryContext(ctx, qOutreachEvents, rowID)
	if err != nil {
		return OutreachDetail{}, err
	}
	defer rows.Close()
	events := []models.OutreachEvent{}
	for rows.Next() {
		var e models.OutreachEvent
		var created string
		if err := rows.Scan(&e.ID, &e.OutreachID, &e.Status, &e.Note, &created); err != nil {
			return OutreachDetail{}, err
		}
		e.CreatedAt = parseTime(created)
		events = append(events, e)
	}
	return OutreachDetail{OutreachItem: o, Events: events}, rows.Err()
}

func (s *SQL) UpdateOutreach(ctx context.Context, publicID string, status *string, notes *string) (OutreachDetail, error) {
	var rowID int64
	if err := s.db.QueryRowContext(ctx, qOutreachRowID, publicID).Scan(&rowID); err != nil {
		return OutreachDetail{}, notFound(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OutreachDetail{}, err
	}
	defer tx.Rollback()
	if notes != nil {
		if _, err := tx.ExecContext(ctx, qUpdateOutreachNotes, rowID, *notes); err != nil {
			return OutreachDetail{}, err
		}
	}
	if status != nil {
		if _, err := tx.ExecContext(ctx, qUpdateOutreachStatus, rowID, *status); err != nil {
			return OutreachDetail{}, err
		}
		note := ""
		if notes != nil {
			note = *notes
		}
		if _, err := tx.ExecContext(ctx, qInsertOutreachEvent, rowID, *status, note); err != nil {
			return OutreachDetail{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return OutreachDetail{}, err
	}
	return s.GetOutreach(ctx, publicID)
}

func scanMatchDetail(r scanner) (MatchDetail, error) {
	var (
		m       models.Match
		hooks   string
		created string
		draftID sql.NullString
		fr      founderRaw
		sr      startupRaw
	)
	dest := []any{&m.PublicID, &m.Rank, &m.Score, &m.RuleScore, &m.EmbedScore,
		&hooks, &m.Reason, &created, &draftID}
	dest = append(dest, fr.dest()...)
	dest = append(dest, sr.dest()...)
	if err := r.Scan(dest...); err != nil {
		return MatchDetail{}, err
	}
	if err := db.ScanJSONCol(hooks, &m.Hooks); err != nil {
		return MatchDetail{}, err
	}
	if m.Hooks == nil {
		m.Hooks = []models.Hook{}
	}
	m.CreatedAt = parseTime(created)
	f, err := fr.finish()
	if err != nil {
		return MatchDetail{}, err
	}
	st, err := sr.finish()
	if err != nil {
		return MatchDetail{}, err
	}
	return MatchDetail{Match: m, Founder: f, Startup: st, DraftID: draftID.String}, nil
}

func (s *SQL) GetMatchByPublicID(ctx context.Context, publicID string) (MatchDetail, error) {
	row := s.db.QueryRowContext(ctx, qGetMatchByPublicID, publicID)
	d, err := scanMatchDetail(row)
	return d, notFound(err)
}

func scanDraftDetail(r scanner) (DraftDetail, error) {
	var (
		d          models.Draft
		fallback   sql.NullString
		report     string
		outreachID sql.NullString
		profileID  string
		created    string
		updated    string
		matchID    string
	)
	if err := r.Scan(&d.PublicID, &matchID, &profileID, &d.Subject, &d.Body, &d.EditedBody,
		&d.Generator, &fallback, &report, &outreachID, &d.FeaturedProjectIndex,
		&created, &updated); err != nil {
		return DraftDetail{}, err
	}
	if fallback.Valid {
		s := fallback.String
		d.FallbackReason = &s
	}
	if err := db.ScanJSONCol(report, &d.ValidatorReport); err != nil {
		return DraftDetail{}, err
	}
	d.CreatedAt = parseTime(created)
	d.UpdatedAt = parseTime(updated)
	return DraftDetail{Draft: d, OutreachID: outreachID.String, MatchID: matchID, ProfileID: profileID}, nil
}

func (s *SQL) UpsertDraftForMatch(ctx context.Context, matchPublicID, subject, body string,
	generator string, fallbackReason *string, report models.ValidatorReport,
	featuredProjectIndex int) (DraftDetail, error) {
	reportJSON, err := db.MarshalJSONCol(report)
	if err != nil {
		return DraftDetail{}, err
	}
	var fallback any
	if fallbackReason != nil {
		fallback = *fallbackReason
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DraftDetail{}, err
	}
	defer tx.Rollback()

	var matchRowID int64
	if err := tx.QueryRowContext(ctx, qDraftMatchID, matchPublicID).Scan(&matchRowID); err != nil {
		return DraftDetail{}, notFound(err)
	}

	res, err := tx.ExecContext(ctx, `UPDATE drafts
		SET subject = ?2, body = ?3, generator = ?4, fallback_reason = ?5,
		    validator_report = ?6, featured_project_index = ?7,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now')
		WHERE match_id = ?1`,
		matchRowID, subject, body, generator, fallback, reportJSON, featuredProjectIndex)
	if err != nil {
		return DraftDetail{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO drafts(match_id, subject, body, generator,
			fallback_reason, validator_report, featured_project_index)
			VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7)`,
			matchRowID, subject, body, generator, fallback, reportJSON, featuredProjectIndex); err != nil {
			return DraftDetail{}, err
		}
	}

	var draftRowID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM drafts WHERE match_id = ?1`, matchRowID).Scan(&draftRowID); err != nil {
		return DraftDetail{}, err
	}
	var outreachRowID int64
	err = tx.QueryRowContext(ctx, qOutreachForDraft, draftRowID).Scan(&outreachRowID)
	if err == sql.ErrNoRows {
		if _, err := tx.ExecContext(ctx, qCreateOutreachForDraft, draftRowID); err != nil {
			return DraftDetail{}, err
		}
	} else if err != nil {
		return DraftDetail{}, err
	}

	if err := tx.Commit(); err != nil {
		return DraftDetail{}, err
	}
	return s.GetDraftByMatchPublicID(ctx, matchPublicID)
}

func (s *SQL) GetDraftByMatchPublicID(ctx context.Context, matchPublicID string) (DraftDetail, error) {
	d, err := scanDraftDetail(s.db.QueryRowContext(ctx, qDraftByMatch, matchPublicID))
	return d, notFound(err)
}

func (s *SQL) GetDraftByPublicID(ctx context.Context, draftPublicID string) (DraftDetail, error) {
	d, err := scanDraftDetail(s.db.QueryRowContext(ctx, qDraftByID, draftPublicID))
	return d, notFound(err)
}

func (s *SQL) UpdateDraftEdits(ctx context.Context, draftPublicID, subject, editedBody string, report models.ValidatorReport) (DraftDetail, error) {
	reportJSON, err := db.MarshalJSONCol(report)
	if err != nil {
		return DraftDetail{}, err
	}
	if err := s.execOne(ctx, qUpsertDraftEdits, draftPublicID, subject, editedBody, reportJSON); err != nil {
		return DraftDetail{}, err
	}
	return s.GetDraftByPublicID(ctx, draftPublicID)
}

func (s *SQL) MarkTestSent(ctx context.Context, draftPublicID string) (OutreachDetail, error) {
	var draftRowID int64
	if err := s.db.QueryRowContext(ctx, qDraftRowID, draftPublicID).Scan(&draftRowID); err != nil {
		return OutreachDetail{}, notFound(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OutreachDetail{}, err
	}
	defer tx.Rollback()

	var outreachRowID int64
	if err := tx.QueryRowContext(ctx, qOutreachForDraft, draftRowID).Scan(&outreachRowID); err != nil {
		return OutreachDetail{}, notFound(err)
	}
	if _, err := tx.ExecContext(ctx, qSetOutreachStatus, draftRowID, models.StatusTestSent); err != nil {
		return OutreachDetail{}, err
	}
	if _, err := tx.ExecContext(ctx, qAppendOutreachEvent, outreachRowID, models.StatusTestSent, "test send via Mailpit"); err != nil {
		return OutreachDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return OutreachDetail{}, err
	}

	var outreachPublicID string
	if err := s.db.QueryRowContext(ctx, `SELECT public_id FROM outreach WHERE id = ?1`, outreachRowID).Scan(&outreachPublicID); err != nil {
		return OutreachDetail{}, err
	}
	return s.GetOutreach(ctx, outreachPublicID)
}

func (s *SQL) GetProfileByMatchPublicID(ctx context.Context, matchPublicID string) (models.Profile, error) {
	p, err := scanProfile(s.db.QueryRowContext(ctx, qProfileByMatch, matchPublicID))
	return p, notFound(err)
}
