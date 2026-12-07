// Package matcher ranks founders against a confirmed profile.
//
// The score is a documented hybrid:
//
//	final = (1-EmbedWeight)*rule_score + EmbedWeight*cosine
//
// rule_score is a weighted sum of shared-fact hooks (college, employer,
// skills, city, interests); its weights sum to 1.0, so rule_score is in
// [0,1]. cosine is clamped to [0,1] (see Cosine). final is therefore in
// [0,1], and rule-based overlap always dominates: a founder with strong
// shared facts outranks a founder who is only textually similar.
package matcher

import (
	"sort"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

// EmbedWeight is how much of the final score comes from embedding
// similarity. 0.2 means shared facts contribute 80%.
const EmbedWeight = 0.20

// FounderInput is one candidate with their startup.
type FounderInput struct {
	Founder models.Founder
	Startup models.Startup
}

// Result is one ranked founder, ready to persist and render.
type Result struct {
	FounderID  int64
	Rank       int
	Score      float64
	RuleScore  float64
	EmbedScore float64
	Hooks      []models.Hook
	Reason     string
}

// Rank returns at most limit results, best first, after applying the
// diversity cut. profileEmbed may be empty: the embedding term then
// contributes 0 and the score is purely rule-based.
func Rank(profile models.ProfileFacts, profileEmbed []float32, candidates []FounderInput, limit int) []Result {
	if limit <= 0 || len(candidates) == 0 {
		return nil
	}

	scored := make([]Result, 0, len(candidates))
	for _, c := range candidates {
		hooks := extractHooks(profile, c.Founder, c.Startup)
		rule := scoreHooks(hooks)

		var embed float64
		if len(profileEmbed) > 0 && len(c.Founder.Embedding) > 0 {
			embed = Cosine(profileEmbed, DecodeVec(c.Founder.Embedding))
		}

		scored = append(scored, Result{
			FounderID:  c.Founder.ID,
			Score:      (1-EmbedWeight)*rule + EmbedWeight*embed,
			RuleScore:  rule,
			EmbedScore: embed,
			Hooks:      hooks,
			Reason:     buildReason(hooks, c.Founder, c.Startup),
		})
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		return scored[i].FounderID < scored[j].FounderID
	})

	startupOf := make(map[int64]int64, len(candidates))
	for _, c := range candidates {
		startupOf[c.Founder.ID] = c.Startup.ID
	}
	return applyDiversity(scored, startupOf, limit)
}
