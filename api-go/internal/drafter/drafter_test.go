package drafter

import (
	"strings"
	"testing"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

func TestGenerateUsesOnlyStoredFacts(t *testing.T) {
	profile := models.ProfileFacts{Name: "Aditi Rao", College: "IIT Bombay", City: "Bengaluru"}
	founder := models.Founder{Name: "Rohan Mehta", Role: "CTO"}
	startup := models.Startup{Name: "Northlight AI"}
	hooks := []models.Hook{
		{Kind: "college", FounderFact: "IIT Bombay", Label: "Both studied at IIT Bombay"},
		{Kind: "employer", FounderFact: "Stripe", Label: "Both worked at Stripe"},
	}

	d := Generate(profile, founder, startup, hooks)

	// Facts must all appear.
	for _, want := range []string{"Rohan", "Aditi Rao", "IIT Bombay", "Northlight AI", "Stripe"} {
		if !strings.Contains(d.Body, want) {
			t.Fatalf("body missing %q:\n%s", want, d.Body)
		}
	}
	// Template must not invent anything not in the hooks.
	if strings.Contains(d.Body, "Python") {
		t.Fatalf("body mentions Python but no hook does:\n%s", d.Body)
	}
	if !strings.HasSuffix(d.Body, "\n") {
		t.Fatalf("body not newline-terminated:\n%q", d.Body)
	}
	if !strings.HasSuffix(d.Subject, "Northlight AI") {
		t.Fatalf("subject does not end with startup name: %q", d.Subject)
	}
}

func TestGenerateWithNoHooks(t *testing.T) {
	profile := models.ProfileFacts{Name: "Aditi", College: "IIT Bombay"}
	founder := models.Founder{Name: "Rohan Mehta"}
	startup := models.Startup{Name: "Acme"}

	d := Generate(profile, founder, startup, nil)
	if !strings.Contains(d.Body, "Hi Rohan,") {
		t.Fatalf("greeting missing: %q", d.Body)
	}
	if !strings.Contains(d.Body, "Aditi") {
		t.Fatalf("user name missing: %q", d.Body)
	}
}

func TestGenerateHandlesMissingCollege(t *testing.T) {
	profile := models.ProfileFacts{Name: "Aditi", City: "Bengaluru"}
	founder := models.Founder{Name: "Rohan Rao"}
	startup := models.Startup{Name: "Acme"}

	d := Generate(profile, founder, startup, nil)
	if strings.Contains(d.Body, "studied at") {
		t.Fatalf("body mentions college though none stored: %q", d.Body)
	}
	if !strings.Contains(d.Body, "Bengaluru") {
		t.Fatalf("body should mention city as fallback: %q", d.Body)
	}
}

func TestFirstWord(t *testing.T) {
	cases := map[string]string{
		"Aditi Rao":      "Aditi",
		"Rahul de Souza": "Rahul",
		"Cher":           "Cher",
		"":               "",
	}
	for in, want := range cases {
		if got := firstWord(in); got != want {
			t.Fatalf("firstWord(%q) = %q, want %q", in, got, want)
		}
	}
}
