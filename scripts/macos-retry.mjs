// Re-runs the macOS tests GitHub cancelled because no runner took them.
// .github/workflows/macos-retry.yml runs this after each run of macos.yml.
import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';

export const NOT_ACQUIRED = 'The job was not acquired by Runner';
export const MAX_ATTEMPTS = 3; // the first run included
const POLL_MS = 60_000;

const FAILED = ['failure', 'timed_out'];
const stop = reason => ({ action: 'stop', reason });

/** `jobs` are those of the latest attempt, with their annotation messages and how often each has run. */
export function decide({ run, jobs, superseded }) {
  if (!['cancelled', 'failure'].includes(run.conclusion)) return stop(`the run ended as ${run.conclusion}`);
  if (superseded) return stop('a newer run may have replaced this one');
  const cancelled = jobs.filter(job => job.conclusion === 'cancelled');
  const lost = cancelled.filter(job => job.annotations.some(message => message.includes(NOT_ACQUIRED)));
  if (lost.length === 0) return stop('no job was left without a runner');
  // A person, concurrency or a timeout cancelled something too: do not undo that.
  if (lost.length < cancelled.length) return stop('a job was cancelled for another reason');
  if (run.run_attempt >= MAX_ATTEMPTS) return stop(`no runner after ${run.run_attempt} attempts`);
  // Re-running every unsuccessful job would repeat a real failure, so take one lost job at a time.
  if (jobs.some(job => FAILED.includes(job.conclusion))) {
    // The least run first, or one job could take every attempt and leave another without a re-run.
    const [next] = lost.toSorted((a, b) => a.executions - b.executions);
    return { action: 'rerun-job', job: next.id };
  }
  return { action: 'rerun-failed' };
}

function latestJobs(github, repo, runId, attempt) {
  const { jobs } = github.get(`repos/${repo}/actions/runs/${runId}/jobs?filter=all&per_page=100`);
  return jobs
    .filter(job => job.run_attempt === attempt)
    .map(job => {
      if (job.conclusion !== 'cancelled') return { ...job, annotations: [] };
      // A job carried over from an earlier attempt is a copy with the same completion time
      // and no annotations: ask the original too, and count the two as one execution.
      const sameName = jobs.filter(other => other.name === job.name);
      const annotations = sameName
        .filter(other => other.completed_at === job.completed_at)
        .flatMap(other => github.get(`repos/${repo}/check-runs/${other.id}/annotations`))
        .map(annotation => annotation.message);
      return { ...job, annotations, executions: new Set(sameName.map(other => other.completed_at)).size };
    });
}

// The number macos.yml groups a pull request run by, read from the merge ref of the workflow it
// calls. `pull_requests` is empty for forks and lists every open pull request of a shared branch.
function pullNumber(run) {
  return run.referenced_workflows?.map(called => called.ref?.match(/^refs\/pull\/(\d+)\/merge$/)?.[1]).find(Boolean);
}

// Re-running an old pull request run would cancel the newer one through its concurrency group.
function isSuperseded(github, repo, run) {
  if (run.event !== 'pull_request') return false;
  const number = pullNumber(run);
  if (!number) return true; // Cannot tell, so do not risk cancelling a newer run.
  const branch = encodeURIComponent(run.head_branch);
  const { workflow_runs: runs } = github.get(`repos/${repo}/actions/workflows/${run.workflow_id}/runs?branch=${branch}&event=pull_request&per_page=20`);
  return runs.some(other => other.run_number > run.run_number && pullNumber(other) === number);
}

/**
 * Stays until the run no longer needs a retry. It waits for each re-run itself
 * because GitHub does not promise a new workflow_run event for a re-run asked
 * for with GITHUB_TOKEN.
 */
export async function retry({ github, repo, runId, sleep, log }) {
  let previous = 0;
  for (;;) {
    const run = github.get(`repos/${repo}/actions/runs/${runId}`);
    if (run.status !== 'completed' || run.run_attempt <= previous) {
      await sleep(POLL_MS);
      continue;
    }
    const jobs = latestJobs(github, repo, runId, run.run_attempt);
    const next = decide({ run, jobs, superseded: isSuperseded(github, repo, run) });
    if (next.action === 'stop') {
      log(`Not retrying: ${next.reason}.`);
      return;
    }
    log(`Attempt ${run.run_attempt} of ${MAX_ATTEMPTS} left jobs without a runner: ${next.action}.`);
    github.post(next.action === 'rerun-job' ? `repos/${repo}/actions/jobs/${next.job}/rerun` : `repos/${repo}/actions/runs/${runId}/rerun-failed-jobs`);
    previous = run.run_attempt;
  }
}

function gh(...args) {
  return execFileSync('gh', ['api', ...args], { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
}

const github = {
  // The wait spans many requests; one passing API error must not end it.
  get(path) {
    for (let attempt = 1; ; attempt++) {
      try {
        return JSON.parse(gh(path));
      } catch (error) {
        if (attempt === 3) throw error;
        Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 5000);
      }
    }
  },
  post(path) {
    gh('--method', 'POST', path);
  },
};

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  await retry({
    github,
    repo: process.env.GITHUB_REPOSITORY,
    runId: process.env.RUN_ID,
    sleep: ms => new Promise(resolve => setTimeout(resolve, ms)),
    log: console.log,
  });
}
