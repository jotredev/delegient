package domain

import "time"

// BackgroundTaskLimit is how long a background task keeps its worker busy,
// counted from when the task started. Past it a process left open, such as a
// development server, no longer holds the worker.
const BackgroundTaskLimit = 2 * time.Hour

// WaitingOnBackgroundTask reports a worker that ended its turn and still has a
// background task running. It is the one rule every surface and automatic
// review read.
func (r SessionRecord) WaitingOnBackgroundTask(now time.Time) bool {
	return r.Kind == KindWorker && !r.IsTerminated && r.Activity.State == ActivityIdle &&
		r.BackgroundTaskSince != nil && now.Sub(*r.BackgroundTaskSince) < BackgroundTaskLimit
}

// IdleSince is when the worker last became idle: its latest activity, or the
// end of a later wait on a background task.
func (r SessionRecord) IdleSince() time.Time {
	if r.BackgroundTaskEndedAt != nil && r.BackgroundTaskEndedAt.After(r.Activity.LastActivityAt) {
		return *r.BackgroundTaskEndedAt
	}
	return r.Activity.LastActivityAt
}
