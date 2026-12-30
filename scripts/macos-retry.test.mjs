import assert from 'node:assert/strict';
import test from 'node:test';

import { MAX_ATTEMPTS, NOT_ACQUIRED, decide, retry } from './macos-retry.mjs';

const lost = (name, extra = {}) => ({ name, conclusion: 'cancelled', annotations: [NOT_ACQUIRED], ...extra });
const job = (name, conclusion, annotations = []) => ({ name, conclusion, annotations });
const state = (jobs, run = {}) => ({ jobs, run: { conclusion: 'cancelled', run_attempt: 1, ...run }, superseded: false });

test('the message is the one GitHub leaves on a job no runner took', () => {
  assert.equal(`${NOT_ACQUIRED} of type hosted even after multiple attempts`, 'The job was not acquired by Runner of type hosted even after multiple attempts');
});

test('jobs no runner took are re-run', () => {
  const jobs = [lost('mac-dmg-layout'), job('mac-update-helper', 'success'), job('cli-e2e', 'skipped')];
  assert.deepEqual(decide(state(jobs)), { action: 'rerun-failed' });
});

test('retrying stops at the attempt limit', () => {
  assert.equal(MAX_ATTEMPTS, 3);
  assert.equal(decide(state([lost('a')], { run_attempt: 2 })).action, 'rerun-failed');
  assert.equal(decide(state([lost('a')], { run_attempt: 3 })).action, 'stop');
});

test('a real failure stays red and is not repeated', () => {
  const failed = [job('mac-dmg-layout', 'failure', ['Process completed with exit code 1.'])];
  assert.equal(decide(state(failed, { conclusion: 'failure' })).action, 'stop');
  const timedOut = [job('mac-dmg-layout', 'cancelled', ['The job has exceeded the maximum execution time of 15m0s'])];
  assert.equal(decide(state(timedOut)).action, 'stop');
});

test('beside a real failure only the job no runner took is re-run', () => {
  for (const conclusion of ['failure', 'timed_out']) {
    const jobs = [job('mac-update-helper', conclusion), lost('mac-dmg-layout', { id: 7 })];
    assert.deepEqual(decide(state(jobs, { conclusion: 'failure' })), { action: 'rerun-job', job: 7 });
  }
});

test('a cancellation by a person or by concurrency is not repeated', () => {
  for (const annotations of [[], ['The run was canceled by @someone.', 'The operation was canceled.'], ['Canceling since a higher priority waiting request for macos-1 exists']]) {
    assert.equal(decide(state([job('a', 'cancelled', annotations)])).action, 'stop');
    // Even when another job of the same run had no runner.
    assert.equal(decide(state([lost('b'), job('a', 'cancelled', annotations)])).action, 'stop');
  }
});

test('a successful or superseded run is left alone', () => {
  assert.equal(decide(state([job('a', 'success')], { conclusion: 'success' })).action, 'stop');
  assert.equal(decide({ ...state([lost('a')]), superseded: true }).action, 'stop');
});

// A GitHub that moves to the next scripted attempt on every re-run.
function fakeGitHub(attempts, { newer = [], run = {} } = {}) {
  let current = 0;
  const posts = [];
  const list = () => attempts.slice(0, current + 1).flatMap((jobs, i) =>
    jobs.map((entry, n) => ({ id: (i + 1) * 100 + n, run_attempt: i + 1, completed_at: entry.at ?? `attempt-${i + 1}`, ...entry })));
  return {
    posts,
    get(path) {
      if (/\/jobs\?filter=all/.test(path)) return { jobs: list() };
      const check = path.match(/check-runs\/(\d+)\/annotations/);
      if (check) return (list().find(entry => entry.id === Number(check[1])).annotations ?? []).map(message => ({ message }));
      if (/\/workflows\/\d+\/runs\?/.test(path)) return { workflow_runs: newer };
      const jobs = attempts[current];
      return {
        status: 'completed',
        conclusion: jobs.some(entry => entry.conclusion === 'failure') ? 'failure' : jobs.some(entry => entry.conclusion === 'cancelled') ? 'cancelled' : 'success',
        run_attempt: current + 1,
        run_number: 5,
        workflow_id: 9,
        event: 'push',
        head_branch: 'main',
        head_repository: { id: 1 },
        ...run,
      };
    },
    post(path) {
      posts.push(path);
      current++;
    },
  };
}

const runRetry = github => retry({ github, repo: 'o/r', runId: 42, sleep: async () => {}, log: () => {} });

test('a job that never gets a runner is re-run until the limit', async () => {
  const github = fakeGitHub([[lost('a')], [lost('a')], [lost('a')]]);
  await runRetry(github);
  assert.deepEqual(github.posts, Array(2).fill('repos/o/r/actions/runs/42/rerun-failed-jobs'));
});

test('retrying ends when the re-run passes or really fails', async () => {
  for (const conclusion of ['success', 'failure']) {
    const github = fakeGitHub([[lost('a')], [job('a', conclusion)]]);
    await runRetry(github);
    assert.equal(github.posts.length, 1);
  }
});

test('a job carried into a later attempt keeps the reason it was cancelled', async () => {
  // GitHub copies the jobs it does not re-run: new id, same times, no annotations.
  const failed = { name: 'f', conclusion: 'failure', at: 't0' };
  const github = fakeGitHub([
    [failed, lost('a', { at: 't1' }), lost('b', { at: 't2' })],
    [failed, job('a', 'success'), { name: 'b', conclusion: 'cancelled', at: 't2' }],
    [failed, job('a', 'success'), job('b', 'success')],
  ]);
  await runRetry(github);
  assert.deepEqual(github.posts, ['repos/o/r/actions/jobs/101/rerun', 'repos/o/r/actions/jobs/202/rerun']);
});

test('beside a real failure, a job not yet re-run goes before one that already was', async () => {
  const failed = { name: 'f', conclusion: 'failure', at: 't0' };
  const github = fakeGitHub([
    [failed, lost('a', { at: 't1' }), lost('b', { at: 't2' })],
    // 'a' found no runner again; 'b' is the copy carried over from the first attempt.
    [failed, lost('a', { at: 't3' }), { name: 'b', conclusion: 'cancelled', at: 't2' }],
    [failed, lost('a', { at: 't3' }), job('b', 'success')],
  ]);
  await runRetry(github);
  assert.deepEqual(github.posts, ['repos/o/r/actions/jobs/101/rerun', 'repos/o/r/actions/jobs/202/rerun']);
});

// The merge ref of a called workflow is where a run says which pull request it is for,
// forks included; `pull_requests` is empty for those.
const ofPull = number => ({ head_repository: { id: 1 }, pull_requests: [], referenced_workflows: [{ ref: `refs/pull/${number}/merge` }] });

test('a pull request run is not re-run once a newer one exists', async () => {
  const run = { event: 'pull_request', head_branch: 'feat/a', ...ofPull(1) };
  const github = fakeGitHub([[lost('a')], [job('a', 'success')]], { run, newer: [{ run_number: 6, ...ofPull(1) }] });
  await runRetry(github);
  assert.deepEqual(github.posts, []);
});

test('another pull request from the same branch does not replace the run', async () => {
  const run = { event: 'pull_request', head_branch: 'feat/a', ...ofPull(1) };
  const github = fakeGitHub([[lost('a')], [job('a', 'success')]], { run, newer: [{ run_number: 6, ...ofPull(2) }] });
  await runRetry(github);
  assert.equal(github.posts.length, 1);
});

test('a pull request run that does not say which pull request it is for is left alone', async () => {
  // Re-running it could cancel a newer run of that pull request.
  const run = { event: 'pull_request', head_branch: 'feat/a', pull_requests: [], referenced_workflows: [] };
  const github = fakeGitHub([[lost('a')], [job('a', 'success')]], { run });
  await runRetry(github);
  assert.deepEqual(github.posts, []);
});
