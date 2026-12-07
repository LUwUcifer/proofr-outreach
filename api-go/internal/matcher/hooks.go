package matcher

import (
	"strings"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

// Per-hook weights. Their sum is 1.0, so scoreHooks returns [0,1].
const (
	WeightCollege  = 0.30
	WeightEmployer = 0.25
	WeightSkills   = 0.20
	WeightCity     = 0.15
	WeightInterest = 0.10
)

// maxSharedTerms is how many shared terms a list-based hook needs to reach
// full strength. Two shared employers is "as good as it gets"; one is half.
const maxSharedTerms = 2

// extractHooks returns every shared fact between the profile and the
// founder, in a stable order.
func extractHooks(p models.ProfileFacts, f models.Founder, s models.Startup) []models.Hook {
	var hooks []models.Hook

	if c := sharedCollege(p.College, f.College); c != "" {
		hooks = append(hooks, models.Hook{
			Kind: "college", Weight: WeightCollege,
			Label:       "Both studied at " + c,
			UserFact:    p.College,
			FounderFact: f.College,
		})
	}

	if shared := intersectionLower(p.Companies, f.PastCompanies); len(shared) > 0 {
		hooks = append(hooks, models.Hook{
			Kind: "employer", Weight: WeightEmployer,
			Label:       "Both worked at " + joinTop(shared, 3),
			UserFact:    strings.Join(p.Companies, ", "),
			FounderFact: strings.Join(shared, ", "),
		})
	}

	if shared := intersectionLower(p.Skills, skillTerms(f, s)); len(shared) > 0 {
		hooks = append(hooks, models.Hook{
			Kind: "skills", Weight: WeightSkills,
			Label:       "Both know " + joinTop(shared, 3),
			UserFact:    strings.Join(p.Skills, ", "),
			FounderFact: strings.Join(shared, ", "),
		})
	}

	if c := sharedCity(p.City, f.City); c != "" {
		hooks = append(hooks, models.Hook{
			Kind: "city", Weight: WeightCity,
			Label:       "Both based in " + c,
			UserFact:    p.City,
			FounderFact: f.City,
		})
	}

	if shared := intersectionLower(p.Interests, f.Interests); len(shared) > 0 {
		hooks = append(hooks, models.Hook{
			Kind: "interest", Weight: WeightInterest,
			Label:       "Both interested in " + joinTop(shared, 3),
			UserFact:    strings.Join(p.Interests, ", "),
			FounderFact: strings.Join(shared, ", "),
		})
	}

	return hooks
}

// scoreHooks sums each hook's weight times its strength.
func scoreHooks(hooks []models.Hook) float64 {
	var total float64
	for _, h := range hooks {
		switch h.Kind {
		case "college", "city":
			total += h.Weight
		case "employer", "skills", "interest":
			n := countTerms(h.FounderFact)
			strength := float64(n) / float64(maxSharedTerms)
			if strength > 1 {
				strength = 1
			}
			total += h.Weight * strength
		}
	}
	if total > 1 {
		total = 1
	}
	return total
}

func countTerms(s string) int {
	if strings.TrimSpace(s) == "" {
		return 0
	}
	return len(strings.Split(s, ", "))
}

// skillTerms merges the founder's stated interests with the startup's tech
// stack, so "you both know Go" fires whether Go appears on the founder's
// profile or on the company's stack.
func skillTerms(f models.Founder, s models.Startup) []string {
	out := make([]string, 0, len(f.Interests)+len(s.TechStack))
	out = append(out, f.Interests...)
	out = append(out, s.TechStack...)
	return out
}

func sharedCollege(a, b string) string {
	x, y := normText(a), normText(b)
	if x == "" || x != y {
		return ""
	}
	return strings.TrimSpace(b)
}

func sharedCity(a, b string) string {
	x, y := normCity(a), normCity(b)
	if x == "" || x != y {
		return ""
	}
	return strings.TrimSpace(b)
}

// intersectionLower compares case-insensitively and preserves the founder's
// casing in the output. Returns items in the profile's order, deduped.
func intersectionLower(user, founder []string) []string {
	fSet := make(map[string]string, len(founder))
	for _, f := range founder {
		k := strings.ToLower(strings.TrimSpace(f))
		if k != "" {
			fSet[k] = strings.TrimSpace(f)
		}
	}
	seen := make(map[string]bool, len(user))
	var out []string
	for _, u := range user {
		k := strings.ToLower(strings.TrimSpace(u))
		if k == "" || seen[k] {
			continue
		}
		if orig, ok := fSet[k]; ok {
			out = append(out, orig)
			seen[k] = true
		}
	}
	return out
}

func joinTop(items []string, n int) string {
	if len(items) > n {
		items = items[:n]
	}
	return strings.Join(items, ", ")
}

func normText(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

var cityAliases = map[string]string{
	"bangalore": "bengaluru",
	"gurgaon":   "gurugram",
}

func normCity(s string) string {
	x := normText(s)
	if a, ok := cityAliases[x]; ok {
		return a
	}
	return x
}
