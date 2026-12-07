// Package drafter builds a deterministic cold-email template from a match's
// hooks and the stored facts of the profile, founder and startup.
//
// The template only uses facts already in stored data: every name, college,
// company and skill in the output appears verbatim in a Hook or in the
// profile/founder/startup fields. The validator runs after the template
// (and after any LLM rewrite) to confirm that property still holds.
package drafter

import (
	"fmt"
	"strings"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

// Draft is the template generator's output before validation.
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
	fmt.Fprintf(&b, "I'm %s", profile.Name)
	if profile.College != "" {
		fmt.Fprintf(&b, " — I studied at %s", profile.College)
	} else if profile.City != "" {
		fmt.Fprintf(&b, ", based in %s", profile.City)
	}
	fmt.Fprintf(&b, ". I came across %s and wanted to reach out.\n\n", startup.Name)

	for _, h := range hooks {
		if s := hookSentence(h, startup); s != "" {
			b.WriteString(s)
			b.WriteString("\n")
		}
	}
	b.WriteString("\nWould you be open to a quick chat about what you're building?\n\n")
	fmt.Fprintf(&b, "Best,\n%s\n", profile.Name)

	return Draft{Subject: subject, Body: b.String()}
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
