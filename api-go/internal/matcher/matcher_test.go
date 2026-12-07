package matcher

import (
	"math"
	"strings"
	"testing"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

func profile() models.ProfileFacts {
	return models.ProfileFacts{
		Name:      "Aditi",
		College:   "IIT Bombay",
		City:      "Bengaluru",
		Companies: []string{"Stripe"},
		Skills:    []string{"Go", "Python"},
		Interests: []string{"distributed systems"},
	}
}

func founder(id int64, college, city string, companies, interests []string) models.Founder {
	return models.Founder{
		ID: id, Name: "F", College: college, City: city,
		PastCompanies: companies, Interests: interests,
	}
}

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s: got %.10f, want %.10f", name, got, want)
	}
}

// TestScoreMatchesHandComputedWeights is the exact-score test. Every hook
// fires; the sum is computable by hand from the documented weights:
//
//	college  0.30 * 1      = 0.30
//	employer 0.25 * 0.5    = 0.125  (1 shared / 2)
//	skills   0.20 * 1.0    = 0.20   (2 shared / 2)
//	city     0.15 * 1      = 0.15
//	interest 0.10 * 0.5    = 0.05   (1 shared / 2)
//	                rule   = 0.825
//	final (embed=0)        = 0.80 * 0.825 = 0.66
func TestScoreMatchesHandComputedWeights(t *testing.T) {
	candidates := []FounderInput{{
		Founder: founder(1, "IIT Bombay", "Bengaluru",
			[]string{"Stripe"}, []string{"Go", "Python", "distributed systems"}),
	}}
	got := Rank(profile(), nil, candidates, 1)
	approx(t, "rule", got[0].RuleScore, 0.825)
	approx(t, "score", got[0].Score, 0.66)
	approx(t, "embed", got[0].EmbedScore, 0)
}

// TestOnlyCollegeMatches: rule = 0.30, final = 0.24.
func TestOnlyCollegeMatches(t *testing.T) {
	candidates := []FounderInput{{
		Founder: founder(1, "IIT Bombay", "Mumbai",
			[]string{"Flipkart"}, []string{"chess"}),
	}}
	got := Rank(profile(), nil, candidates, 1)
	approx(t, "rule", got[0].RuleScore, 0.30)
	approx(t, "score", got[0].Score, 0.24)
}

// TestNoSharedFacts: rule = 0, score = 0. Not a tiny nonzero from rounding.
func TestNoSharedFacts(t *testing.T) {
	candidates := []FounderInput{{
		Founder: founder(1, "IIT Delhi", "Mumbai", []string{"Flipkart"}, []string{"chess"}),
	}}
	got := Rank(profile(), nil, candidates, 1)
	approx(t, "rule", got[0].RuleScore, 0)
	approx(t, "score", got[0].Score, 0)
}

// TestRankOrderIsStrictlyDescending: strongest hooks first, ranks 1..N.
func TestRankOrderIsStrictlyDescending(t *testing.T) {
	candidates := []FounderInput{
		{Founder: founder(1, "IIT Bombay", "Bengaluru",
			[]string{"Stripe"}, []string{"Go", "Python", "distributed systems"})},
		{Founder: founder(2, "IIT Bombay", "Bengaluru", nil, nil)},
		{Founder: founder(3, "IIT Delhi", "Mumbai", []string{"Flipkart"}, []string{"Python"})},
	}
	got := Rank(profile(), nil, candidates, 3)
	if len(got) != 3 {
		t.Fatalf("got %d, want 3", len(got))
	}
	if got[0].FounderID != 1 || got[1].FounderID != 2 || got[2].FounderID != 3 {
		t.Fatalf("order: %v", []int64{got[0].FounderID, got[1].FounderID, got[2].FounderID})
	}
	if !(got[0].Score > got[1].Score && got[1].Score > got[2].Score) {
		t.Fatalf("scores not descending: %v %v %v", got[0].Score, got[1].Score, got[2].Score)
	}
	for i, r := range got {
		if r.Rank != i+1 {
			t.Fatalf("rank %d: %d", i, r.Rank)
		}
	}
}

// TestEmbeddingTiebreak: identical rule scores; the candidate whose vector
// is closer to the profile embedding wins.
func TestEmbeddingTiebreak(t *testing.T) {
	candidates := []FounderInput{
		{Founder: founder(1, "IIT Bombay", "Bengaluru", nil, nil)},
		{Founder: founder(2, "IIT Bombay", "Bengaluru", nil, nil)},
	}
	candidates[0].Founder.Embedding = EncodeVec([]float32{1, 0, 0})
	candidates[1].Founder.Embedding = EncodeVec([]float32{0, 1, 0})
	profileEmbed := []float32{1, 0, 0}

	got := Rank(profile(), profileEmbed, candidates, 2)
	if got[0].FounderID != 1 {
		t.Fatalf("embed tiebreak picked %d, want 1", got[0].FounderID)
	}
	approx(t, "winner embed", got[0].EmbedScore, 1)
	approx(t, "loser embed", got[1].EmbedScore, 0)
}

// TestEmbeddingDoesNotOverrideFacts: a perfect embedding cannot beat strong
// rule-based overlap.
func TestEmbeddingDoesNotOverrideFacts(t *testing.T) {
	candidates := []FounderInput{
		{Founder: founder(1, "IIT Bombay", "Bengaluru",
			[]string{"Stripe"}, []string{"Go", "Python", "distributed systems"})},
		{Founder: founder(2, "IIT Delhi", "Mumbai", nil, nil)},
	}
	candidates[0].Founder.Embedding = EncodeVec([]float32{0, 1, 0}) // cos = 0
	candidates[1].Founder.Embedding = EncodeVec([]float32{1, 0, 0}) // cos = 1
	profileEmbed := []float32{1, 0, 0}

	got := Rank(profile(), profileEmbed, candidates, 2)
	if got[0].FounderID != 1 {
		t.Fatalf("embed overrode rule: got %d first, want 1", got[0].FounderID)
	}
	// Candidate 1: 0.8*0.825 = 0.66. Candidate 2: 0.8*0 + 0.2*1 = 0.2.
	approx(t, "fact-rich", got[0].Score, 0.66)
	approx(t, "embed-only", got[1].Score, 0.20)
}

// TestDiversityCapsTwoPerStartup: with limit 3 and 3 founders from startup
// 100 + 1 from startup 200, the third slot must go to startup 200.
func TestDiversityCapsTwoPerStartup(t *testing.T) {
	same := models.Startup{ID: 100}
	other := models.Startup{ID: 200}
	candidates := []FounderInput{
		{Founder: founder(1, "IIT Bombay", "Bengaluru", nil, nil), Startup: same},
		{Founder: founder(2, "IIT Bombay", "Bengaluru", nil, nil), Startup: same},
		{Founder: founder(3, "IIT Bombay", "Bengaluru", nil, nil), Startup: same},
		{Founder: founder(4, "IIT Bombay", "Bengaluru", nil, nil), Startup: other},
	}
	got := Rank(profile(), nil, candidates, 3)
	if len(got) != 3 {
		t.Fatalf("got %d, want 3", len(got))
	}
	ids := []int64{got[0].FounderID, got[1].FounderID, got[2].FounderID}
	if ids[0] != 1 || ids[1] != 2 || ids[2] != 4 {
		t.Fatalf("diversity: got %v, want [1 2 4]", ids)
	}
}

// TestDiversityRelaxesWhenNeeded: if the cap would starve the result set, it
// is relaxed rather than returning fewer rows than the table has.
func TestDiversityRelaxesWhenNeeded(t *testing.T) {
	same := models.Startup{ID: 100}
	candidates := []FounderInput{
		{Founder: founder(1, "IIT Bombay", "Bengaluru", nil, nil), Startup: same},
		{Founder: founder(2, "IIT Bombay", "Bengaluru", nil, nil), Startup: same},
	}
	got := Rank(profile(), nil, candidates, 5)
	if len(got) != 2 {
		t.Fatalf("relaxed cap should return 2, got %d", len(got))
	}
	if got[0].Rank != 1 || got[1].Rank != 2 {
		t.Fatalf("ranks: %d %d", got[0].Rank, got[1].Rank)
	}
}

// TestReasonMentionsTopHooksAndEndsInPeriod: at most 3 labels, ending in '.'.
func TestReasonMentionsTopHooksAndEndsInPeriod(t *testing.T) {
	candidates := []FounderInput{{
		Founder: founder(1, "IIT Bombay", "Bengaluru",
			[]string{"Stripe"}, []string{"Go", "Python", "distributed systems"}),
		Startup: models.Startup{ID: 1, Name: "Acme"},
	}}
	got := Rank(profile(), nil, candidates, 1)
	r := got[0].Reason
	if !strings.HasSuffix(r, ".") {
		t.Fatalf("reason not terminated: %q", r)
	}
	if strings.Count(r, ";") > 2 {
		t.Fatalf("reason has more than 3 hooks: %q", r)
	}
	for _, want := range []string{"IIT Bombay", "Stripe", "Go"} {
		if !strings.Contains(r, want) {
			t.Fatalf("reason missing %q: %q", want, r)
		}
	}
}

// TestReasonFallsBackWhenNoHooks: still a full sentence, still ends with '.'.
func TestReasonFallsBackWhenNoHooks(t *testing.T) {
	candidates := []FounderInput{{
		Founder: founder(1, "IIT Delhi", "Mumbai", nil, nil),
		Startup: models.Startup{ID: 1, Name: "Acme"},
	}}
	got := Rank(profile(), nil, candidates, 1)
	if got[0].Reason != "Background at Acme is worth a look." {
		t.Fatalf("fallback reason: %q", got[0].Reason)
	}
}

// TestCityAliasNormalization: Bangalore and Bengaluru are the same city.
func TestCityAliasNormalization(t *testing.T) {
	p := profile()
	p.City = "Bangalore"
	candidates := []FounderInput{{
		Founder: founder(1, "IIT Bombay", "Bengaluru", nil, nil),
	}}
	got := Rank(p, nil, candidates, 1)
	if len(got[0].Hooks) == 0 {
		t.Fatalf("expected a city hook, got none")
	}
	if got[0].Hooks[0].Kind != "city" && !hasHook(got[0].Hooks, "city") {
		t.Fatalf("no city hook in %+v", got[0].Hooks)
	}
}

func hasHook(hooks []models.Hook, kind string) bool {
	for _, h := range hooks {
		if h.Kind == kind {
			return true
		}
	}
	return false
}

// TestCosineAndVecRoundTrip: encode/decode preserves floats; Cosine covers
// identical, orthogonal and opposite vectors.
func TestCosineAndVecRoundTrip(t *testing.T) {
	orig := []float32{0.5, -0.25, 1}
	got := DecodeVec(EncodeVec(orig))
	for i := range orig {
		if got[i] != orig[i] {
			t.Fatalf("[%d]: got %v, want %v", i, got[i], orig[i])
		}
	}
	approx(t, "same", Cosine([]float32{1, 0}, []float32{1, 0}), 1)
	approx(t, "orthogonal", Cosine([]float32{1, 0}, []float32{0, 1}), 0)
	approx(t, "opposite clamps to 0", Cosine([]float32{1, 0}, []float32{-1, 0}), 0)
}
