package matcher

import "sort"

const maxPerStartup = 2

// applyDiversity enforces maxPerStartup founders per startup. If that would
// leave fewer than limit results, the cap is relaxed to fill. The result is
// re-sorted by score and re-ranked 1..N.
func applyDiversity(sorted []Result, startupOf map[int64]int64, limit int) []Result {
	picked := make([]Result, 0, limit)
	counts := make(map[int64]int, len(sorted))

	for _, r := range sorted {
		if len(picked) == limit {
			break
		}
		sid := startupOf[r.FounderID]
		if counts[sid] >= maxPerStartup {
			continue
		}
		counts[sid]++
		picked = append(picked, r)
	}

	if len(picked) < limit {
		inPicked := make(map[int64]bool, len(picked))
		for _, r := range picked {
			inPicked[r.FounderID] = true
		}
		for _, r := range sorted {
			if len(picked) == limit {
				break
			}
			if inPicked[r.FounderID] {
				continue
			}
			picked = append(picked, r)
		}
		sort.SliceStable(picked, func(i, j int) bool {
			if picked[i].Score != picked[j].Score {
				return picked[i].Score > picked[j].Score
			}
			return picked[i].FounderID < picked[j].FounderID
		})
	}

	for i := range picked {
		picked[i].Rank = i + 1
	}
	return picked
}
