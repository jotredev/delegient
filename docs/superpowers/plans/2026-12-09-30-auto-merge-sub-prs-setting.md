# Auto-merge sub-PRs project setting (issue #30) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a per-project setting, ON by default, that decides whether the orchestrator integrates worker sub-PRs into the issue branch by itself, stored in the project config, exposed by the API, editable in Project Settings, and forcing automatic review for orchestrator sub-PRs when ON.

**Architecture:** One new optional field on `domain.ProjectConfig` (`AutoMergeSubPRs *bool`, nil means ON) plus two pure accessors that later work (#29) consumes. The field travels unchanged through the existing config pipeline (domain JSON blob in SQLite under `~/.delegient`, `GET/PUT /api/v1/projects/{id}/config`, generated OpenAPI + TS types). The CLI keeps a hand-mirrored `projectConfig` struct that must round-trip the field. The frontend adds a toggle in Project Settings → Agents, inside the Orchestrator role block (issue #19: "junto a los demás ajustes del orquestador"). No merge logic lives here: this issue only stores the decision and exposes helpers; #29 performs the merge.

**Tech Stack:** Go 1.x (backend/), Electron + React + TypeScript (frontend/), react-i18next, vitest, openapi-typescript.

## Global Constraints

- Branch: `feat/30-auto-merge-sub-prs-setting`, created from `feat/19-orchestrator-workflow` (NOT from `main`). The PR targets `feat/19-orchestrator-workflow`. If that branch is not present locally, `git fetch origin feat/19-orchestrator-workflow` first. (At planning time neither branch existed in the local clone.)
- Branch names, commit messages, PR title and body in English. Conventional commits (`feat:`, `test:`, `chore:`, `docs:`).
- NEVER add any AI attribution: no `Co-Authored-By` trailers naming an AI, no "Generated with" footer, no AI mention in branch, commits, PR, issue comments (issue #12). This overrides any default attribution lines. Commit with plain messages only.
- One issue per PR: do not implement the merge itself (#29), the plan data (#31+), or prompt changes.
- App state stays under `~/.delegient` only; do not touch OS app-data paths. Tests must not use the real `~/.delegient` (use `t.TempDir()` / existing fixtures).
- API contract change: edit `backend/internal/httpd/controllers/dto.go` / `specgen/build.go` only if needed (expected: NOT needed, `domain.ProjectConfig` is already a named schema), then run `npm run api` from the repo root and commit `backend/internal/httpd/apispec/openapi.yaml` and `frontend/src/api/schema.ts` together with the Go change.
- Do not hand-edit generated files (`openapi.yaml`, `schema.ts`, `storage/sqlite/gen/*`). No new SQLite migration is needed (config is a JSON blob).
- All visible text via i18n (#11): keys in `frontend/src/renderer/i18n/*.json` (all locale catalogs must keep key parity), no hardcoded literals in components (`renderer-coverage.test.ts` enforces it).
- UI work must follow `DESIGN.md` (settings rows use the existing `ProjectToggleRow`, shadcn primitives, no new visual language). Read `DESIGN.md` settings sections before Task 5.
- Test and lint commands (run in this order, narrowest first, full suites before PR):
  - `cd backend && go test ./internal/domain/... ./internal/cli/... ./internal/httpd/...`
  - `cd backend && go test ./...`
  - `npm run lint` (repo root)
  - `npm run frontend:typecheck` (repo root)
  - `cd frontend && npx vitest run src/renderer/components/ProjectSettingsForm.test.tsx src/renderer/i18n`
- Hard rule: this setting only ever concerns PRs whose target branch is an orchestrator issue branch. It must NEVER enable merging into the project's default branch. The accessors below encode that by requiring the caller to state explicitly that the target is an issue branch.

## Review Focus

Reviewers should check:
1. Default semantics: a project with no stored value (nil) must behave as ON, and ON must NOT be persisted (store `undefined`/omit) so older projects need no migration; only OFF is stored as `false`.
2. The accessors cannot be read as permission to merge into the default branch (the `isIssueBranch` parameter is mandatory and `false` always yields the direct-task behavior).
3. `AutoReview` for direct tasks is unchanged; only sub-PRs of the orchestrator get the forced review.
4. CLI `projectConfig` mirror round-trips `autoMergeSubPrs` (otherwise `delegient project set-config` would silently reset it).
5. Scratch projects and Cloud projects do not render or send the setting.
6. i18n: es text is exactly the spec label; all locale files keep key parity.

## Interfaces / Produces (consumed by the #29 plan)

Exact Go contract in `backend/internal/domain/projectconfig.go`:

```go
// Field on ProjectConfig (JSON key "autoMergeSubPrs"; nil = ON, only false is stored):
AutoMergeSubPRs *bool `json:"autoMergeSubPrs,omitempty"`

// Accessors (value receiver, pure, no I/O):
func (c ProjectConfig) AutoMergeSubPRsEnabled() bool
func (c ProjectConfig) AutoReviewRequiredFor(targetIsIssueBranch bool) bool
```

- `AutoMergeSubPRsEnabled()` returns `true` when `AutoMergeSubPRs == nil` or `*AutoMergeSubPRs == true`, `false` only when explicitly `false`.
- `AutoReviewRequiredFor(targetIsIssueBranch)` returns `c.AutoReview || (targetIsIssueBranch && c.AutoMergeSubPRsEnabled())`. It never returns true because of this setting when the target is not an issue branch.
- The merge gate in #29 must compute: `merge allowed only if c.AutoMergeSubPRsEnabled() && targetIsIssueBranch && target != default branch && CI green && review approved && no conflicts`. This issue provides the first term only; #29 owns the rest.
- API: field appears on the `ProjectConfig` schema of `GET /api/v1/projects/{id}`, `PUT /api/v1/projects/{id}/config`. TS type: `components["schemas"]["ProjectConfig"]["autoMergeSubPrs"]?: boolean` in `frontend/src/api/schema.ts`.
- Frontend: `ProjectSettingsDraft.autoMergeSubPRs?: boolean`, capability flag `Capabilities.autoMergeSubPRs?: boolean`.
- i18n keys: `settings.project.autoMergeSubPRsToggle`, `settings.project.autoMergeSubPRsDescription`.

## File Structure

Modify:
- `backend/internal/domain/projectconfig.go` (field + two accessors)
- `backend/internal/domain/projectconfig_test.go` (tests)
- `backend/internal/cli/project.go` (mirror field in `projectConfig`)
- `backend/internal/cli/project_test.go` (round-trip test)
- `backend/internal/httpd/apispec/openapi.yaml` (generated)
- `frontend/src/api/schema.ts` (generated)
- `frontend/src/renderer/components/settings/ProjectAgentRoleControls.tsx` (new toggle component)
- `frontend/src/renderer/components/ProjectSettingsEditor.tsx` (draft field, capability, row)
- `frontend/src/renderer/components/ProjectSettingsForm.tsx` (load/save, capability, scratch strip)
- `frontend/src/renderer/components/ProjectSettingsForm.test.tsx` (tests)
- `frontend/src/renderer/i18n/{en,es,de,fr,ja,ko,pt-BR,ru,tr,zh-CN}.json` (two keys each)

Not touched: `CloudProjectSettingsForm.tsx` (field optional, capability off), `dto.go`, `specgen/build.go` (verify only), SQLite files.

---

### Task 0: Branch setup

**Files:** none

- [ ] **Step 1: Create the branch from the orchestrator workflow branch**

```bash
cd /Users/jorgeetrejoo/Desktop/jotredev/delegient
git fetch origin feat/19-orchestrator-workflow
git switch -c feat/30-auto-merge-sub-prs-setting origin/feat/19-orchestrator-workflow
git status -sb
```
Expected: `## feat/30-auto-merge-sub-prs-setting...origin/feat/19-orchestrator-workflow`. If #29's work already landed on that branch, rebase is not needed; just keep going.

- [ ] **Step 2: Baseline test run for the touched packages**

```bash
cd backend && go test ./internal/domain/... ./internal/cli/... ./internal/httpd/...
```
Expected: all `ok`. If a baseline test already fails, stop and report instead of continuing.

---

### Task 1: Domain field and accessors (TDD)

**Files:**
- Modify: `backend/internal/domain/projectconfig.go`
- Test: `backend/internal/domain/projectconfig_test.go`

- [ ] **Step 1: Write the failing tests** (append to `projectconfig_test.go`; add `"encoding/json"` to its imports if absent)

```go
func TestAutoMergeSubPRsEnabled(t *testing.T) {
	on, off := true, false
	cases := []struct {
		name string
		cfg  ProjectConfig
		want bool
	}{
		{"unset defaults to on", ProjectConfig{}, true},
		{"explicit true", ProjectConfig{AutoMergeSubPRs: &on}, true},
		{"explicit false", ProjectConfig{AutoMergeSubPRs: &off}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.AutoMergeSubPRsEnabled(); got != tc.want {
				t.Fatalf("AutoMergeSubPRsEnabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAutoReviewRequiredFor(t *testing.T) {
	on, off := true, false
	cases := []struct {
		name          string
		cfg           ProjectConfig
		issueBranch   bool
		want          bool
	}{
		{"direct task, review off, setting default", ProjectConfig{}, false, false},
		{"direct task keeps its own autoReview", ProjectConfig{AutoReview: true}, false, true},
		{"sub-PR, review off, setting on by default", ProjectConfig{}, true, true},
		{"sub-PR, review off, setting explicit on", ProjectConfig{AutoMergeSubPRs: &on}, true, true},
		{"sub-PR, review off, setting off", ProjectConfig{AutoMergeSubPRs: &off}, true, false},
		{"sub-PR, review on, setting off", ProjectConfig{AutoReview: true, AutoMergeSubPRs: &off}, true, true},
		{"non-issue target never forced even with setting on", ProjectConfig{AutoMergeSubPRs: &on}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.AutoReviewRequiredFor(tc.issueBranch); got != tc.want {
				t.Fatalf("AutoReviewRequiredFor(%v) = %v, want %v", tc.issueBranch, got, tc.want)
			}
		})
	}
}

func TestAutoMergeSubPRsJSONKey(t *testing.T) {
	off := false
	data, err := json.Marshal(ProjectConfig{AutoMergeSubPRs: &off})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"autoMergeSubPrs":false}` {
		t.Fatalf("marshal = %s", data)
	}
	data, err = json.Marshal(ProjectConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{}` {
		t.Fatalf("unset field must be omitted, got %s", data)
	}
	var got ProjectConfig
	if err := json.Unmarshal([]byte(`{"autoMergeSubPrs":false}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.AutoMergeSubPRs == nil || *got.AutoMergeSubPRs {
		t.Fatalf("unmarshal lost explicit false: %+v", got.AutoMergeSubPRs)
	}
	if (ProjectConfig{AutoMergeSubPRs: &off}).IsZero() {
		t.Fatal("explicit false must count as a configured setting (not zero)")
	}
}
```

- [ ] **Step 2: Run to verify failure**

```bash
cd backend && go test ./internal/domain/ -run 'AutoMergeSubPRs|AutoReviewRequiredFor' 
```
Expected: FAIL with `unknown field AutoMergeSubPRs in struct literal` / undefined method.

- [ ] **Step 3: Implement.** In `projectconfig.go`, after the `AutoInjectReview` field block add:

```go
	// AutoMergeSubPRs controls whether the orchestrator integrates its workers'
	// sub-PRs into the issue branch by itself. Nil keeps the default (on), so only
	// an explicit false is stored. It only concerns PRs whose target branch is an
	// orchestrator issue branch; it never enables merging into the default branch.
	// While on, automatic review is mandatory for those sub-PRs even when AutoReview
	// is off for direct tasks (see AutoReviewRequiredFor).
	AutoMergeSubPRs *bool `json:"autoMergeSubPrs,omitempty"`
```

and, after `DefaultWorkerReviewer` (before `RoleOverride`), the accessors:

```go
// AutoMergeSubPRsEnabled reports whether the orchestrator may integrate worker
// sub-PRs into the issue branch on its own. Unset means on.
func (c ProjectConfig) AutoMergeSubPRsEnabled() bool {
	return c.AutoMergeSubPRs == nil || *c.AutoMergeSubPRs
}

// AutoReviewRequiredFor reports whether automatic review must run for a PR.
// targetIsIssueBranch must be true only when the PR's base is an orchestrator
// issue branch. Automatic review is then mandatory while AutoMergeSubPRs is on,
// even if AutoReview is off for direct tasks. For any other target the project's
// own AutoReview applies unchanged: this setting never reaches the default branch.
func (c ProjectConfig) AutoReviewRequiredFor(targetIsIssueBranch bool) bool {
	return c.AutoReview || (targetIsIssueBranch && c.AutoMergeSubPRsEnabled())
}
```

- [ ] **Step 4: Run to verify pass**

```bash
cd backend && gofmt -l internal/domain && go test ./internal/domain/...
```
Expected: no gofmt output; `ok  .../internal/domain`.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/domain/projectconfig.go backend/internal/domain/projectconfig_test.go
git commit -m "feat(domain): add autoMergeSubPrs project setting"
```

---

### Task 2: CLI mirror round-trip (TDD)

**Files:**
- Modify: `backend/internal/cli/project.go` (struct `projectConfig`, near line 140)
- Test: `backend/internal/cli/project_test.go`

- [ ] **Step 1: Write the failing test.** Look at the existing test that uses `storedProjectConfig` and `projectConfigServer` (search `storedProjectConfig`) and copy its invocation style. Add a sibling test:

```go
func TestProjectSetConfigPreservesAutoMergeSubPRs(t *testing.T) {
	stored := `{"sessionPrefix":"old","autoMergeSubPrs":false}`
	srv, capture := projectConfigServer(t, `{"project":{"id":"demo","config":`+stored+`}}`)
	// Same invocation as the existing preserve test using storedProjectConfig:
	// run `project set-config demo --session-prefix new` against srv.
	runProjectSetConfig(t, srv, "demo", "--session-prefix", "new")
	if !strings.Contains(string(capture.putBody), `"autoMergeSubPrs":false`) {
		t.Fatalf("set-config dropped autoMergeSubPrs: %s", capture.putBody)
	}
}
```
(`runProjectSetConfig` stands for the helper/pattern already used by the neighbouring test; reuse that exact call, do not invent a new harness. If the neighbouring test builds the command inline, inline the same lines.)

- [ ] **Step 2: Run to verify failure**

```bash
cd backend && go test ./internal/cli/ -run TestProjectSetConfigPreservesAutoMergeSubPRs
```
Expected: FAIL, body lacks `autoMergeSubPrs` (the field is silently dropped by the mirror struct).

- [ ] **Step 3: Implement.** In `type projectConfig struct`, after `AutoInjectReview`:

```go
	// AutoMergeSubPRs must round-trip so a CLI edit of another field never
	// resets the orchestrator sub-PR integration choice.
	AutoMergeSubPRs *bool `json:"autoMergeSubPrs,omitempty"`
```

- [ ] **Step 4: Run to verify pass**

```bash
cd backend && gofmt -l internal/cli && go test ./internal/cli/...
```
Expected: `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/cli/project.go backend/internal/cli/project_test.go
git commit -m "feat(cli): round-trip autoMergeSubPrs through project set-config"
```

---

### Task 3: API contract regeneration and wire check

**Files:**
- Modify (generated): `backend/internal/httpd/apispec/openapi.yaml`, `frontend/src/api/schema.ts`

- [ ] **Step 1: Regenerate**

```bash
cd /Users/jorgeetrejoo/Desktop/jotredev/delegient && npm run api
git diff --stat
```
Expected: only `openapi.yaml` and `schema.ts` change, each adding an `autoMergeSubPrs` boolean property on the `ProjectConfig` schema. If other unrelated drift appears, stop and report.

- [ ] **Step 2: Verify the schema content**

```bash
grep -n "autoMergeSubPrs" backend/internal/httpd/apispec/openapi.yaml frontend/src/api/schema.ts
```
Expected: one property in `ProjectConfig` in each file (the `DomainProjectConfig` -> `ProjectConfig` rename lives in `specgen/build.go`; no edit needed since the type is already registered).

- [ ] **Step 3: Run spec drift/parity tests**

```bash
cd backend && go test ./internal/httpd/...
```
Expected: `ok`.

- [ ] **Step 4: Commit**

```bash
git add backend/internal/httpd/apispec/openapi.yaml frontend/src/api/schema.ts
git commit -m "chore(api): regenerate OpenAPI and TS types for autoMergeSubPrs"
```

---

### Task 4: i18n keys (all locales)

**Files:**
- Modify: `frontend/src/renderer/i18n/{en,es,de,fr,ja,ko,pt-BR,ru,tr,zh-CN}.json`

Insert two keys right after `"settings.project.workersRequestReviewToggle"` in each catalog (tab indentation, same as the file). Copy the existing repo practice: only `en` and `es` carry real text for this key group; the other locales receive the English text (see how `settings.project.workersRequestReviewToggle` is English in `es.json`/`de.json` today) so the key-parity test in `instance.test.ts` passes.

- [ ] **Step 1: Add the keys**

es.json (spec text, verbatim label):
```json
	"settings.project.autoMergeSubPRsToggle": "Integrar automáticamente los PRs de los workers en la rama del issue",
	"settings.project.autoMergeSubPRsDescription": "Cuando está activado, el orquestador integra solo un PR de worker en la rama del issue si el CI está en verde, la revisión está aprobada y no hay conflictos. La revisión automática pasa a ser obligatoria para esos PRs aunque esté apagada en las tareas directas. Nunca integra en la rama por defecto.",
```
en.json and every other locale:
```json
	"settings.project.autoMergeSubPRsToggle": "Automatically merge worker PRs into the issue branch",
	"settings.project.autoMergeSubPRsDescription": "When enabled, the orchestrator merges a worker PR into the issue branch by itself only if CI is green, the review is approved and there are no conflicts. Automatic review becomes mandatory for those PRs even if it is off for direct tasks. It never merges into the default branch.",
```
Use a one-off script rather than hand edits for the 8 non-en/es files, e.g. (run from repo root; scratch file lives outside the repo):
```bash
node -e '
const fs=require("fs");const dir="frontend/src/renderer/i18n/";
const en=["settings.project.autoMergeSubPRsToggle","Automatically merge worker PRs into the issue branch","settings.project.autoMergeSubPRsDescription","When enabled, the orchestrator merges a worker PR into the issue branch by itself only if CI is green, the review is approved and there are no conflicts. Automatic review becomes mandatory for those PRs even if it is off for direct tasks. It never merges into the default branch."];
const es=["settings.project.autoMergeSubPRsToggle","Integrar automáticamente los PRs de los workers en la rama del issue","settings.project.autoMergeSubPRsDescription","Cuando está activado, el orquestador integra solo un PR de worker en la rama del issue si el CI está en verde, la revisión está aprobada y no hay conflictos. La revisión automática pasa a ser obligatoria para esos PRs aunque esté apagada en las tareas directas. Nunca integra en la rama por defecto."];
for(const f of fs.readdirSync(dir).filter(n=>n.endsWith(".json"))){
 const v=f==="es.json"?es:en;let s=fs.readFileSync(dir+f,"utf8");
 const anchor=/^(\t"settings\.project\.workersRequestReviewToggle": .*,\n)/m;
 if(!anchor.test(s))throw new Error("anchor missing in "+f);
 s=s.replace(anchor,(m)=>m+`\t${JSON.stringify(v[0])}: ${JSON.stringify(v[1])},\n\t${JSON.stringify(v[2])}: ${JSON.stringify(v[3])},\n`);
 fs.writeFileSync(dir+f,s);
}'
git diff --stat frontend/src/renderer/i18n
```
Expected: each of the 10 catalogs shows +2 lines. If the anchor throws for a locale, add the keys next to its `settings.project.autoReviewDescription` instead.

- [ ] **Step 2: Validate**

```bash
cd frontend && node -e 'for (const f of require("fs").readdirSync("src/renderer/i18n").filter(n=>n.endsWith(".json"))) JSON.parse(require("fs").readFileSync("src/renderer/i18n/"+f,"utf8"))' && npx vitest run src/renderer/i18n
```
Expected: valid JSON; i18n tests pass (key parity and placeholder checks).

- [ ] **Step 3: Commit**

```bash
git add frontend/src/renderer/i18n
git commit -m "feat(i18n): add auto-merge sub-PRs setting texts"
```

---

### Task 5: Settings UI (TDD)

**Files:**
- Modify: `frontend/src/renderer/components/settings/ProjectAgentRoleControls.tsx`
- Modify: `frontend/src/renderer/components/ProjectSettingsEditor.tsx`
- Modify: `frontend/src/renderer/components/ProjectSettingsForm.tsx`
- Test: `frontend/src/renderer/components/ProjectSettingsForm.test.tsx`

Read `DESIGN.md` settings rules and keep to the existing toggle row. Placement (decided by the coordinator from issue #19, binding): Project Settings → Agents, inside the Orchestrator role block rendered by the `visibleRoles` loop in `ProjectSettingsEditor.tsx` (role === "orchestrator"), directly after its agent/model/effort controls. Not in the "Pull requests" section.

- [ ] **Step 1: Write the failing tests.** Next to the existing `"loads and saves whether workers request an Delegient review"` test (about line 1170), reuse `mockProject`, `renderSettings`, `submitSettings`, `putMock`. The test locale renders English.

```tsx
	it("shows the auto-merge sub-PRs switch on by default and does not store the default", async () => {
		mockProject({
			id: "proj-1", name: "Project One", kind: "single_repo", path: "/repo/project-one",
			repo: "git@github.com:acme/project-one.git", defaultBranch: "main",
			config: { worker: { agent: "codex" }, orchestrator: { agent: "claude-code" } },
		});
		renderSettings("proj-1", undefined, "general");
		const toggle = await screen.findByRole("switch", { name: "Automatically merge worker PRs into the issue branch" });
		expect(toggle).toBeChecked();
		// Make an unrelated edit so a save happens.
		await userEvent.click(await screen.findByRole("switch", { name: "Workers request a built-in review" }));
		submitSettings();
		await waitFor(() => expect(putMock).toHaveBeenCalledTimes(1));
		expect(putMock.mock.calls[0]?.[1]?.body.config.autoMergeSubPrs).toBeUndefined();
	});

	it("saves autoMergeSubPrs false when the switch is turned off, and loads it back off", async () => {
		mockProject({
			id: "proj-1", name: "Project One", kind: "single_repo", path: "/repo/project-one",
			repo: "git@github.com:acme/project-one.git", defaultBranch: "main",
			config: { worker: { agent: "codex" }, orchestrator: { agent: "claude-code" } },
		});
		renderSettings("proj-1", undefined, "general");
		const toggle = await screen.findByRole("switch", { name: "Automatically merge worker PRs into the issue branch" });
		await userEvent.click(toggle);
		expect(toggle).not.toBeChecked();
		submitSettings();
		await waitFor(() => expect(putMock).toHaveBeenCalledTimes(1));
		expect(putMock.mock.calls[0]?.[1]?.body.config.autoMergeSubPrs).toBe(false);
	});

	it("loads a stored autoMergeSubPrs false as off", async () => {
		mockProject({
			id: "proj-1", name: "Project One", kind: "single_repo", path: "/repo/project-one",
			repo: "git@github.com:acme/project-one.git", defaultBranch: "main",
			config: { autoMergeSubPrs: false, worker: { agent: "codex" }, orchestrator: { agent: "claude-code" } },
		});
		renderSettings("proj-1", undefined, "general");
		expect(await screen.findByRole("switch", { name: "Automatically merge worker PRs into the issue branch" })).not.toBeChecked();
	});

	it("hides the auto-merge sub-PRs switch for scratch projects and never sends the field", async () => {
		mockProject({ id: "proj-s", name: "Scratch", kind: "scratch", path: "/scratch", config: { worker: { agent: "codex" }, orchestrator: { agent: "claude-code" }, autoMergeSubPrs: false } });
		renderSettings("proj-s", undefined, "general");
		await screen.findByText("Scratch");
		expect(screen.queryByRole("switch", { name: "Automatically merge worker PRs into the issue branch" })).not.toBeInTheDocument();
	});
```
Adapt `mockProject` field names to whatever the helper's existing calls use (copy a nearby call verbatim); the assertions above are the contract.

- [ ] **Step 2: Run to verify failure**

```bash
cd frontend && npx vitest run src/renderer/components/ProjectSettingsForm.test.tsx -t "auto-merge sub-PRs|autoMergeSubPrs"
```
Expected: FAIL (switch not found).

- [ ] **Step 3: Implement.**

(a) `ProjectAgentRoleControls.tsx`, after `ProjectWorkersRequestReviewToggle`:
```tsx
export function ProjectAutoMergeSubPRsToggle({ checked, onCheckedChange }: { checked: boolean; onCheckedChange: (checked: boolean) => void }) {
	const { t } = useTranslation();
	return <ProjectToggleRow id="project-auto-merge-sub-prs" label={t("settings.project.autoMergeSubPRsToggle")} description={t("settings.project.autoMergeSubPRsDescription")} checked={checked} onCheckedChange={onCheckedChange} />;
}
```

(b) `ProjectSettingsEditor.tsx`:
- import `ProjectAutoMergeSubPRsToggle` in the existing import from `./settings/ProjectAgentRoleControls`.
- `ProjectSettingsDraft`: add `/** Local-only: the orchestrator merges worker sub-PRs into the issue branch itself. On unless false. */ autoMergeSubPRs?: boolean;`
- `Capabilities`: add `autoMergeSubPRs?: boolean;`
- In the Orchestrator role block of the Agents page (the `visibleRoles` loop, role === "orchestrator"), after its agent/model/effort controls:
```tsx
{capabilities.autoMergeSubPRs && settingRow("autoMergeSubPRs", ["autoMergeSubPRs"], <ProjectAutoMergeSubPRsToggle checked={draft.autoMergeSubPRs ?? true} onCheckedChange={(autoMergeSubPRs) => patch({ autoMergeSubPRs })} />)}
```

(c) `ProjectSettingsForm.tsx`:
- `initialValues`: `autoMergeSubPRs: config.autoMergeSubPrs ?? true,`
- in the non-scratch `next` config, after `workersRequestReview`: `// On is the default, so only an explicit off is stored.` then `autoMergeSubPrs: values.autoMergeSubPRs === false ? false : undefined,`
- `scratchSupportedConfig`: destructure and drop `autoMergeSubPrs: _autoMergeSubPrs,`
- `capabilities` prop: add `autoMergeSubPRs: !isScratchProject`.

- [ ] **Step 4: Run to verify pass, plus the guards**

```bash
cd frontend && npx vitest run src/renderer/components/ProjectSettingsForm.test.tsx src/renderer/components/CloudProjectSettingsForm.test.tsx src/renderer/components/ProjectSettingsEditor.test.tsx src/renderer/i18n
cd .. && npm run frontend:typecheck
```
Expected: all pass; typecheck clean (Cloud form still compiles because the draft field is optional).

- [ ] **Step 5: Visual check (per AGENTS.md)** run `delegient preview <dev url>` from the session or the desktop lab skill to confirm the row renders in Settings > Project > Agents > Orchestrator in es and en. Capture a screenshot for the PR body.

- [ ] **Step 6: Commit**

```bash
git add frontend/src/renderer/components
git commit -m "feat(settings): add auto-merge sub-PRs toggle to project settings"
```

---

### Task 6: Full verification and PR

- [ ] **Step 1: Full suites**

```bash
cd /Users/jorgeetrejoo/Desktop/jotredev/delegient/backend && go test ./... && go vet ./...
cd .. && npm run lint && npm run frontend:typecheck
cd frontend && npx vitest run
```
Expected: all green. Report any job that cannot run locally explicitly instead of calling it passed.

- [ ] **Step 2: Confirm the API artifacts are in sync**

```bash
cd /Users/jorgeetrejoo/Desktop/jotredev/delegient && npm run api && git status --porcelain
```
Expected: empty output (generated files already committed).

- [ ] **Step 3: Push and open the PR against the workflow branch** (follow `.agents/skills/pr-description/SKILL.md`; English; no AI attribution)

```bash
git push -u origin feat/30-auto-merge-sub-prs-setting
gh pr create --base feat/19-orchestrator-workflow --title "feat: auto-merge sub-PRs project setting" --body "<description per pr-description skill: change counts, screenshots, closes #30, explicit note that merging itself is #29>"
```
Expected: PR URL printed, base `feat/19-orchestrator-workflow`.

## Review notes / open questions

1. Placement: resolved by the coordinator. Agents → Orchestrator role block, per issue #19.
2. No `set-config` CLI flag is added (surgical; the CLI only needs to preserve the value). Add one later if wanted.
3. Cloud projects are out of scope (capability off, field optional in the draft).
4. Enforcement of "auto review mandatory" lives in #29 through `AutoReviewRequiredFor`; this issue only provides and tests the helper. Existing per-session `AutoReviewEnabled` seeding in `session_manager/manager.go` (~line 7038) is intentionally left unchanged here because a spawn does not know the PR target yet.
5. The branches `feat/19-orchestrator-workflow` and `feat/30-...` did not exist in the local clone when this plan was written; fetch first.
