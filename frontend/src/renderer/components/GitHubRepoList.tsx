import { Link2, Lock, LoaderCircle, Search } from "@/components/app-icons";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { aoBridge } from "../lib/bridge";
import { repositoryKey } from "../hooks/useClonedRepositories";
import { loadGitHubRepos, type GitHubRepo } from "./GitHubRepoPicker";
import { Button } from "./ui/button";
import { Checkbox } from "./ui/checkbox";
import { Input } from "./ui/input";

export type SelectedRepo = { url: string; fullName: string | null };

const URL_PATTERN = /^(https?:\/\/|git@|ssh:\/\/)\S+$/;
const MAX_REMOTE_ROWS = 30;

function sameRepo(a: { url: string }, b: { url: string }) {
	if (a.url === b.url) return true;
	const left = repositoryKey(a.url);
	return left !== null && left === repositoryKey(b.url);
}

export function GitHubRepoList({
	clonedRepos,
	disabled,
	onChange,
	selected,
}: {
	clonedRepos: ReadonlySet<string>;
	disabled?: boolean;
	onChange: (next: SelectedRepo[]) => void;
	selected: readonly SelectedRepo[];
}) {
	const { t } = useTranslation();
	const [own, setOwn] = useState<GitHubRepo[] | null>(null);
	const [failed, setFailed] = useState(false);
	const [attempt, setAttempt] = useState(0);
	const [query, setQuery] = useState("");
	const [remote, setRemote] = useState<GitHubRepo[]>([]);
	const [searching, setSearching] = useState(false);
	const [pasted, setPasted] = useState("");
	const term = query.trim();

	useEffect(() => {
		let cancelled = false;
		setFailed(false);
		setOwn(null);
		loadGitHubRepos().then(
			(rows) => {
				if (!cancelled) setOwn(rows);
			},
			() => {
				if (!cancelled) setFailed(true);
			},
		);
		return () => {
			cancelled = true;
		};
	}, [attempt]);

	useEffect(() => {
		setRemote([]);
		if (term.length < 2) {
			setSearching(false);
			return;
		}
		let cancelled = false;
		setSearching(true);
		const timer = window.setTimeout(() => {
			void aoBridge.app.listGitHubRepos(term).catch(() => []).then((rows) => {
				if (cancelled) return;
				setRemote(rows);
				setSearching(false);
			});
		}, 400);
		return () => {
			cancelled = true;
			window.clearTimeout(timer);
		};
	}, [term]);

	const rows = useMemo(() => {
		const needle = term.toLowerCase();
		const mine = (own ?? []).filter((r) => !needle || r.fullName.toLowerCase().includes(needle) || r.description.toLowerCase().includes(needle));
		const seen = new Set(mine.map((r) => r.fullName.toLowerCase()));
		return [...mine, ...remote.filter((r) => !seen.has(r.fullName.toLowerCase())).slice(0, MAX_REMOTE_ROWS)];
	}, [own, remote, term]);

	const extraRows = useMemo(
		() => selected.filter((entry) => !rows.some((row) => sameRepo(entry, row))),
		[rows, selected],
	);

	const loading = !failed && (own === null || searching);
	const pastedUrl = pasted.trim();
	const pastedValid = URL_PATTERN.test(pastedUrl);

	const toggle = (repo: GitHubRepo, checked: boolean) => {
		const next = selected.filter((entry) => !sameRepo(entry, repo));
		onChange(checked ? [...next, { url: repo.url, fullName: repo.fullName }] : next);
	};

	const uncheck = (entry: SelectedRepo) => onChange(selected.filter((item) => item !== entry));

	const addPasted = () => {
		if (!pastedValid) return;
		if (!selected.some((entry) => sameRepo(entry, { url: pastedUrl }))) {
			onChange([...selected, { url: pastedUrl, fullName: null }]);
		}
		setPasted("");
	};

	return (
		<div className="flex flex-col gap-2">
			<label className="search-field focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring">
				<Search aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
				<input
					aria-label={t("createProject.repoList.search")}
					placeholder={t("createProject.repoList.search")}
					value={query}
					disabled={disabled}
					onChange={(event) => setQuery(event.target.value)}
					onKeyDown={(event) => {
						if (event.key === "Enter") event.preventDefault();
					}}
					className="min-w-0 flex-1 bg-transparent text-[13px] text-foreground outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50"
				/>
			</label>
			<div role="group" aria-label={t("createProject.repoList.label")} className="list-surface max-h-56 overflow-y-auto bg-(--piece)">
				{extraRows.map((entry) => {
					const label = entry.fullName ?? entry.url;
					const avatarOwner = entry.fullName ? entry.fullName.split("/")[0] : null;
					return (
						<label key={`selected:${entry.url}`} className="list-row min-h-9 cursor-pointer bg-(--list-row-active) text-[13px] transition-colors">
							<Checkbox aria-label={label} checked disabled={disabled} onCheckedChange={() => uncheck(entry)} />
							{avatarOwner ? (
								<img alt="" className="size-icon-base shrink-0 rounded-full" decoding="async" draggable={false} src={`https://github.com/${avatarOwner}.png?size=40`} referrerPolicy="no-referrer" />
							) : (
								<Link2 className="size-icon-base shrink-0 text-muted-foreground" aria-hidden="true" />
							)}
							<span className="min-w-0 flex-1 truncate">{label}</span>
						</label>
					);
				})}
				{rows.map((repo) => {
					const alreadyProject = clonedRepos.has(repositoryKey(repo.fullName) ?? "");
					const checked = !alreadyProject && selected.some((entry) => sameRepo(entry, repo));
					return (
						<label key={repo.fullName} className={`list-row min-h-9 text-[13px] transition-colors ${alreadyProject ? "opacity-60" : "cursor-pointer hover:bg-(--list-row-hover)"} ${checked ? "bg-(--list-row-active)" : ""}`}>
							<Checkbox aria-label={repo.fullName} checked={checked} disabled={disabled || alreadyProject} onCheckedChange={(value) => toggle(repo, value === true)} />
							<img alt="" className="size-icon-base shrink-0 rounded-full" decoding="async" draggable={false} src={repo.avatarUrl} referrerPolicy="no-referrer" />
							<span className="min-w-0 flex-1 truncate">{repo.fullName}</span>
							{repo.isPrivate ? <Lock aria-label={t("firstRun.privateRepo")} className="!size-3 shrink-0" /> : null}
							{alreadyProject ? <span className="shrink-0 text-xs text-muted-foreground">{t("createProject.repoList.alreadyProject")}</span> : null}
						</label>
					);
				})}
				{loading ? (
					<p role="status" className="flex items-center justify-center gap-2 px-3 py-3 text-xs text-muted-foreground">
						<LoaderCircle className="size-3.5 animate-spin" aria-hidden="true" />
						{t("createProject.repoList.loading")}
					</p>
				) : null}
				{failed ? (
					<div className="flex flex-col items-center gap-2 px-3 py-3 text-xs text-muted-foreground">
						<p role="alert">{t("createProject.repoList.error")}</p>
						<Button type="button" size="xs" variant="secondary" onClick={() => setAttempt((count) => count + 1)}>
							{t("createProject.repoList.retry")}
						</Button>
					</div>
				) : null}
				{!loading && !failed && rows.length === 0 ? (
					<p className="px-3 py-3 text-center text-xs text-muted-foreground">{t("createProject.repoList.empty")}</p>
				) : null}
			</div>
			<div className="flex items-center gap-1 rounded-(--radius-control) bg-(--piece) pr-1.5">
				<Input
					aria-label={t("createProject.repoList.pastePlaceholder")}
					placeholder={t("createProject.repoList.pastePlaceholder")}
					value={pasted}
					disabled={disabled}
					onChange={(event) => setPasted(event.target.value)}
					onKeyDown={(event) => {
						if (event.key !== "Enter") return;
						event.preventDefault();
						addPasted();
					}}
					className="bg-transparent font-mono text-[13px]"
				/>
				<Button type="button" variant="ghost" size="sm" className="shrink-0" disabled={disabled || !pastedValid} onClick={addPasted}>
					{t("createProject.repoList.add")}
				</Button>
			</div>
		</div>
	);
}
