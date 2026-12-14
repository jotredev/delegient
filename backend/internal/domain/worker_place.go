package domain

// OccupiesWorkerPlace reports whether a session holds one of its project's
// worker places. A worker holds its place from start until its work is merged
// or the session is closed; waiting on review or CI, and hibernating, keep it.
func OccupiesWorkerPlace(s Session) bool {
	if s.Kind != KindWorker || s.IsTaskPreparation || s.IsTerminated {
		return false
	}
	return s.Status != StatusTerminated && s.Status != StatusMerged
}
