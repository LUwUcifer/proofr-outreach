package drafter

import (
	"strings"
	"testing"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

func TestGenerateUsesOnlyStoredFacts(t *testing.T) {
	profile := models.ProfileFacts{
		Name:    "Aditi Rao",
		College: "IIT Bombay",
		Projects: []models.Project{
			{Name: "Rate limiter", Description: "Token bucket", Tech: []string{"Go", "Redis"}},
		},
	}
	founder := models.Founder{Name: "Rohan Mehta", Role: "CTO"}
	startup := models.Startup{Name: "Northlight AI", OneLiner: "AI code review for large monorepos"}
	hooks := []models.Hook{
		{Kind: "college", FounderFact: "IIT Bombay", Label: "Both studied at IIT Bombay"},
	}

	d := Generate(profile, founder, startup, hooks, -1)

	for _, want := range []string{
		"Rohan", "Aditi Rao", "IIT Bombay",
		"Rate limiter", "Northlight AI", "AI code review for large monorepos",
	} {
		if !strings.Contains(d.Body, want) {
			t.Fatalf("body missing %q:\n%s", want, d.Body)
		}
	}
	if strings.Contains(d.Body, "Python") {
		t.Fatalf("body mentions Python but no fact does:\n%s", d.Body)
	}
}

func TestGenerateWithNoHooks(t *testing.T) {
	profile := models.ProfileFacts{Name: "Aditi", College: "IIT Bombay"}
	founder := models.Founder{Name: "Rohan Mehta"}
	startup := models.Startup{Name: "Acme"}

	d := Generate(profile, founder, startup, nil, -1)
	if !strings.Contains(d.Body, "Hi Rohan,") {
		t.Fatalf("greeting missing: %q", d.Body)
	}
	if !strings.Contains(d.Body, "Aditi") {
		t.Fatalf("user name missing: %q", d.Body)
	}
}

func TestGenerateHandlesMissingCollege(t *testing.T) {
	profile := models.ProfileFacts{Name: "Aditi", City: "Bengaluru"}
	_ = models.Founder{Name: "Rohan Rao"}
	startup := models.Startup{Name: "Acme"}

	d := Generate(profile, models.Founder{Name: "Rohan"}, startup, nil, -1)
	if strings.Contains(d.Body, "studied at") {
		t.Fatalf("body mentions college though none stored: %q", d.Body)
	}
	if !strings.Contains(d.Body, "Bengaluru") {
		t.Fatalf("body should mention city as fallback: %q", d.Body)
	}
}

func TestProjectAchievementIsPreferred(t *testing.T) {
	profile := models.ProfileFacts{
		Name: "Aditi Rao",
		Projects: []models.Project{
			{
				Name:         "Rate limiter",
				Description:  "Token bucket in Go",
				Achievements: []string{"Won Smart India Hackathon 2019"},
			},
		},
	}
	startup := models.Startup{Name: "Acme", OneLiner: "Builds tools"}

	d := Generate(profile, models.Founder{Name: "Rohan"}, startup, nil, -1)
	if !strings.Contains(d.Body, "Won Smart India Hackathon 2019") {
		t.Fatalf("achievement missing:\n%s", d.Body)
	}
	if strings.Contains(d.Body, "Token bucket") {
		t.Fatalf("description leaked in when achievement was available:\n%s", d.Body)
	}
}

func TestGenerateOmitsEmptyProjectAndStartup(t *testing.T) {
	// No projects, no one-liner: the two new sentences must not appear.
	profile := models.ProfileFacts{Name: "Aditi Rao", College: "IIT Bombay"}
	startup := models.Startup{Name: "Acme"}
	d := Generate(profile, models.Founder{Name: "Rohan"}, startup, nil, -1)

	if strings.Contains(d.Body, "Recently I built") {
		t.Fatalf("unexpected project sentence:\n%s", d.Body)
	}
	if strings.Contains(d.Body, "I've been following") {
		t.Fatalf("unexpected startup sentence:\n%s", d.Body)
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

func TestProjectChoiceIsHonored(t *testing.T) {
	profile := models.ProfileFacts{
		Name: "Aditi Rao",
		Projects: []models.Project{
			{Name: "Rate limiter", Achievements: []string{"Won Hackathon"}},
			{Name: "Chat server", Description: "WebSockets in Rust"},
		},
	}
	startup := models.Startup{Name: "Acme", OneLiner: "Builds tools"}

	// choice 0 → Rate limiter (also what auto would pick, but explicit)
	d := Generate(profile, models.Founder{Name: "Rohan"}, startup, nil, 0)
	if !strings.Contains(d.Body, "Rate limiter") {
		t.Fatalf("choice 0: %q", d.Body)
	}
	// choice 1 → Chat server (auto would pick Rate limiter, so this proves
	// the explicit index overrides the auto logic).
	d = Generate(profile, models.Founder{Name: "Rohan"}, startup, nil, 1)
	if !strings.Contains(d.Body, "Chat server") || strings.Contains(d.Body, "Rate limiter") {
		t.Fatalf("choice 1: %q", d.Body)
	}
}
