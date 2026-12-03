package operation

import "sort"

// TargetEvidence is historical evidence, not current mutation authority.
// A missing Materialization means no copy fingerprint baseline is available.
type TargetEvidence struct {
	Snapshot        Snapshot
	Materialization *Materialization
}

// LatestTargets reads each destination's newest effective after-state. It does
// not require the destination to exist or match, and never falls through a
// removal/fork to an older activation. Undo removes entries in the normal way.
func (j *Journal) LatestTargets() ([]TargetEvidence, error) {
	entries, err := j.entries()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var result []TargetEvidence
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		for _, snapshot := range entry.After {
			if seen[snapshot.Path] {
				continue
			}
			seen[snapshot.Path] = true
			if entry.ResourceKind != "skill" || !snapshot.Exists {
				continue
			}
			evidence := TargetEvidence{Snapshot: snapshot}
			for _, item := range entry.Materializations {
				if item.Destination == snapshot.Path {
					copy := item
					evidence.Materialization = &copy
					break
				}
			}
			result = append(result, evidence)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Snapshot.Path < result[j].Snapshot.Path })
	return result, nil
}
