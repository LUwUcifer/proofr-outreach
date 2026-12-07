package matcher

import (
	"strings"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

// maxReasonHooks is how many hooks the reason mentions.
const maxReasonHooks = 3

// buildReason composes one sentence from the top hooks. The Phase 5 validator
// re-checks every name in this string against stored facts, so the function
// only uses text from Hook.Label (which is itself derived from stored data).
func buildReason(hooks []models.Hook, founder models.Founder, startup models.Startup) string {
	if len(hooks) == 0 {
		return "Background at " + startup.Name + " is worth a look."
	}
	labels := make([]string, 0, maxReasonHooks)
	for i, h := range hooks {
		if i >= maxReasonHooks {
			break
		}
		labels = append(labels, h.Label)
	}
	return strings.Join(labels, "; ") + "."
}
