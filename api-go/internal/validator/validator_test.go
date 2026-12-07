package validator

import "testing"

func TestCleanTemplatePasses(t *testing.T) {
	body := "Hi Aditi,\n\nI'm Aditi Rao — I studied at IIT Bombay. I came across Northlight AI and wanted to reach out.\n\nWe both went to IIT Bombay.\nI've also spent time at Stripe.\n\nWould you be open to a quick chat about what you're building?\n\nBest,\nAditi Rao\n"
	whitelist := []string{
		"Aditi Rao", "Aditi", "IIT Bombay", "Northlight AI", "Stripe",
	}
	report := Validate(body, whitelist)
	if !report.OK {
		t.Fatalf("expected clean report, got %+v", report.Issues)
	}
}

func TestHallucinatedCompanyFails(t *testing.T) {
	body := "Hi Aditi,\n\nI saw your background at Google and thought we should connect.\n\nBest,\nAditi\n"
	whitelist := []string{"Aditi", "Northlight AI", "IIT Bombay"}
	report := Validate(body, whitelist)
	if report.OK {
		t.Fatalf("expected error for Google, got clean report")
	}
	if len(report.Issues) != 1 {
		t.Fatalf("expected 1 issue, got %d: %+v", len(report.Issues), report.Issues)
	}
	if report.Issues[0].Claim != "Google" {
		t.Fatalf("wrong claim: %q", report.Issues[0].Claim)
	}
}

func TestUserAddedCollegeFails(t *testing.T) {
	body := "Hi Aditi,\n\nI see we both studied at IIT Delhi.\n\nBest,\nPriya\n"
	whitelist := []string{"Aditi", "IIT Bombay", "Priya"}
	report := Validate(body, whitelist)
	if report.OK {
		t.Fatalf("expected error for IIT Delhi, got clean report")
	}
	found := false
	for _, i := range report.Issues {
		if i.Claim == "IIT Delhi" {
			found = true
		}
	}
	if !found {
		t.Fatalf("IIT Delhi not flagged: %+v", report.Issues)
	}
}

func TestGreetingWordNotFlagged(t *testing.T) {
	body := "Hi there,\n\nBest regards.\n"
	report := Validate(body, []string{})
	if !report.OK {
		t.Fatalf("greetings should not be flagged: %+v", report.Issues)
	}
}

func TestEmptyBodyFails(t *testing.T) {
	report := Validate("", nil)
	if report.OK {
		t.Fatalf("empty body should fail")
	}
}

func TestCaseInsensitiveMatch(t *testing.T) {
	body := "We both went to iit bombay.\n"
	// "iit bombay" is lowercase here; the regex won't match it, so no issue.
	report := Validate(body, []string{"IIT Bombay"})
	if !report.OK {
		t.Fatalf("lowercase entity should not be a claim: %+v", report.Issues)
	}
}

func TestMultiWordEntityExact(t *testing.T) {
	body := "I studied at IIT Bombay and worked on it.\n"
	whitelist := []string{"IIT Bombay"}
	report := Validate(body, whitelist)
	if !report.OK {
		t.Fatalf("IIT Bombay is whitelisted, got issues: %+v", report.Issues)
	}
}
