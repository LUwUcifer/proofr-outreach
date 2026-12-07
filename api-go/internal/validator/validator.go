// Package validator checks that a draft body only names entities present in
// stored data. Every named entity in the body (person, college, company,
// tech) must be a substring of a whitelisted string. Anything else is
// flagged as an error and blocks test-send.
package validator

import (
	"regexp"
	"strings"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

// candidatePattern catches capitalised phrases of one to four words. Single
// lowercase words and pure numbers are never entities.
var candidatePattern = regexp.MustCompile(
	`\b([A-Z][a-zA-Z0-9]{1,}(?:\s+[A-Z][a-zA-Z0-9]{1,}){0,3})\b`,
)

// greetingPrefix strips a courtesy greeting at the start of any line, so
// "Hi Rohan" is scanned as "Rohan" and validated against the founder's
// name rather than rejected as the unverified phrase "Hi Rohan".
var greetingPrefix = regexp.MustCompile(`(?im)^(hi|hello|dear|hey)\b[,\s]+`)

// commonWords is a whitespace-delimited list of words that appear capitalised
// in ordinary prose but are not claims about a specific person, place or
// organisation: pronouns, determiners, conjunctions, modals, greetings,
// months and sentence-starters. Matched case-insensitively.
//
// Groups below are separated by blank lines for readability. A word may
// legitimately appear in more than one group (e.g. "may" is both a modal and
// a month); duplicates are harmless because toSet overwrites.
//
// When in doubt, add the word — a missed word is a false positive (a clean
// draft is blocked), a spurious addition is a missed hallucination.
const commonWords = `
hi hello dear hey greetings
best regards regard thanks thank cheers sincerely
warmly warm kind please kindly

i me my mine myself
im id ive ill
we us our ours
we're we've we'd we'll

you your yours
you're you've you'd you'll

he him his
she her hers
it its it's
they them their theirs
they're they've they'd they'll

the a an
this that these those
some any all many most
both each either neither every
no ok yes one

and or but so if then because
while since as though although unless until
after before during
what who whom whose which when where why how

would could should will shall can may might must
have has had do does did
am are was were be been

looking hope let let's
see saw wanted want thought think wondering wonder
came coming reaching reached
getting got going went
spent spending worked working
built building made making
recently following working
quick chat call intro
just also even really
great nice good cool
interesting curious excited happy

january february march april may june july
august september october november december
monday tuesday wednesday thursday friday saturday sunday

api sdk cli url http https
`

// commonCapitalised is the compiled lookup set. Built once at package init.
var commonCapitalised = toSet(commonWords)

func toSet(words string) map[string]bool {
	set := make(map[string]bool, 200)
	for _, w := range strings.Fields(words) {
		set[strings.ToLower(w)] = true
	}
	return set
}

// Validate checks body against whitelist. Any named entity in body that is
// not a substring of at least one whitelisted string is an error.
func Validate(body string, whitelist []string) models.ValidatorReport {
	if strings.TrimSpace(body) == "" {
		return models.ValidatorReport{
			OK: false,
			Issues: []models.ValidatorIssue{{
				Severity: models.SeverityError,
				Claim:    "",
				Message:  "draft body is empty",
			}},
		}
	}
	normalised := make([]string, 0, len(whitelist))
	for _, w := range whitelist {
		if w = strings.TrimSpace(w); w != "" {
			normalised = append(normalised, strings.ToLower(w))
		}
	}

	// Strip courtesy greetings at line starts so "Hi Rohan" scans as "Rohan".
	scanBody := greetingPrefix.ReplaceAllString(body, "")

	seen := map[string]bool{}
	var issues []models.ValidatorIssue
	for _, m := range candidatePattern.FindAllString(scanBody, -1) {
		key := strings.ToLower(strings.TrimSpace(m))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if commonCapitalised[key] {
			continue
		}
		if strings.ContainsAny(key, ".,;:!?") {
			continue
		}
		if isInWhitelist(key, normalised) {
			continue
		}
		issues = append(issues, models.ValidatorIssue{
			Severity: models.SeverityError,
			Claim:    m,
			Message:  "not found in stored data; review before sending",
		})
	}
	return models.ValidatorReport{OK: len(issues) == 0, Issues: issues}
}

func isInWhitelist(claim string, whitelist []string) bool {
	for _, w := range whitelist {
		if strings.Contains(w, claim) || strings.Contains(claim, w) && len(w) >= 3 {
			return true
		}
	}
	return false
}
