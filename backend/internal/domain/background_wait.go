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
// end of a later wait on a background task. A wait past its limit ended at the
// limit, whether or not that has been recorded yet.
func (r SessionRecord) IdleSince(now time.Time) time.Time {
	ended := r.BackgroundTaskEndedAt
	if r.BackgroundTaskSince != nil {
		if expiry := r.BackgroundTaskSince.Add(BackgroundTaskLimit); !expiry.After(now) {
			ended = &expiry
		}
	}
	if ended != nil && ended.After(r.Activity.LastActivityAt) {
		return *ended
	}
	return r.Activity.LastActivityAt
}
