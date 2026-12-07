// Package drafter builds a deterministic cold-email template from a match's
// hooks and the stored facts of the profile, founder and startup.
//
// The template only uses facts already in stored data: every name, college,
// company, skill, project and startup detail in the output appears verbatim
// in a Hook, a ProfileFacts field, or a Startup field. The validator runs
// after generation (and after any LLM rewrite) to confirm that property.
package drafter

import (
	"fmt"
	"strings"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

type Draft struct {
	Subject string
	Body    string
}

// Generate returns the subject and body for the given match context.
func Generate(
	profile models.ProfileFacts,
	founder models.Founder,
	startup models.Startup,
	hooks []models.Hook,
) Draft {
	firstName := firstWord(founder.Name)
	subject := fmt.Sprintf("Intro: %s re %s", profile.Name, startup.Name)

	var b strings.Builder

	fmt.Fprintf(&b, "Hi %s,\n\n", firstName)

	// Intro paragraph: name plus college OR city.
	fmt.Fprintf(&b, "I'm %s", profile.Name)
	if profile.College != "" {
		fmt.Fprintf(&b, " — I studied at %s", profile.College)
	} else if profile.City != "" {
		fmt.Fprintf(&b, ", based in %s", profile.City)
	}
	b.WriteString(".\n\n")

	// Credibility paragraph (optional).
	if s := projectSentence(profile); s != "" {
		b.WriteString(s)
		b.WriteString("\n\n")
	}

	// Homework paragraph (optional).
	if s := startupSentence(startup); s != "" {
		b.WriteString(s)
		b.WriteString("\n\n")
	}

	// Overlap paragraph (optional). Hooks read as a single paragraph of
	// sentences; a trailing blank line separates them from the CTA.
	wroteHook := false
	for _, h := range hooks {
		if s := hookSentence(h, startup); s != "" {
			b.WriteString(s)
			b.WriteString("\n")
			wroteHook = true
		}
	}
	if wroteHook {
		b.WriteString("\n")
	}

	b.WriteString("Would you be open to a quick chat about what you're building?\n\n")
	fmt.Fprintf(&b, "Best,\n%s\n", profile.Name)

	return Draft{Subject: subject, Body: b.String()}
}

// projectSentence picks the user's "best" project — the one with the most
// achievements, then most tech, then longest description — and turns it
// into a credibility line. Uses only what was parsed.
func projectSentence(p models.ProfileFacts) string {
	if len(p.Projects) == 0 {
		return ""
	}
	var best *models.Project
	bestScore := -1
	for i := range p.Projects {
		pr := &p.Projects[i]
		s := len(pr.Achievements)*3 + len(pr.Tech)*2 + len(pr.Description)/100
		if s > bestScore {
			bestScore = s
			best = pr
		}
	}
	if best == nil || strings.TrimSpace(best.Name) == "" {
		return ""
	}
	if len(best.Achievements) > 0 {
		return fmt.Sprintf("Recently I built %s — %s.",
			best.Name, strings.TrimSuffix(strings.TrimSpace(best.Achievements[0]), "."))
	}
	if d := strings.TrimSpace(best.Description); d != "" {
		return fmt.Sprintf("Recently I built %s — %s.",
			best.Name, strings.TrimSuffix(d, "."))
	}
	if len(best.Tech) > 0 {
		return fmt.Sprintf("Recently I built %s using %s.",
			best.Name, strings.Join(best.Tech, ", "))
	}
	return fmt.Sprintf("Recently I built %s.", best.Name)
}

// startupSentence states, briefly, what the founder has built. Uses the
// startup's own one-liner, so nothing is invented. Empty when the startup
// has no one-liner (avoids a filler sentence).
func startupSentence(s models.Startup) string {
	one := strings.TrimSuffix(strings.TrimSpace(s.OneLiner), ".")
	if one == "" {
		return ""
	}
	return fmt.Sprintf("I've been following %s — %s.", s.Name, one)
}

// hookSentence turns one hook into a sentence using only the fact strings
// captured in the hook. Never invents anything.
func hookSentence(h models.Hook, startup models.Startup) string {
	switch h.Kind {
	case "college":
		return fmt.Sprintf("We both went to %s.", h.FounderFact)
	case "employer":
		return fmt.Sprintf("I've also spent time at %s.", h.FounderFact)
	case "skills", "stack":
		return fmt.Sprintf("I've been working with %s too.", h.FounderFact)
	case "city":
		return fmt.Sprintf("We're both in %s.", h.FounderFact)
	case "interest":
		return fmt.Sprintf("I share your interest in %s.", h.FounderFact)
	}
	return ""
}

func firstWord(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t"); i > 0 {
		return s[:i]
	}
	return s
}
