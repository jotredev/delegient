import type { ProjectSource } from "@aoagents/product-ui";
import { ChevronRight, Cloud, Code2, Download, GitBranch, GitFork, MessageSquarePlus } from "@/components/app-icons";
import { useId } from "react";
import { FolderIllustration } from "./FolderIllustration";
import { Pressable } from "./ui/pressable";
import "./illustrated-card.css";
import "./create-project-sources.css";

type ProjectSourceKind = ProjectSource | "standalone" | "cloud";

function ProjectSourcePreview({ source }: { source: ProjectSourceKind }) {
	const DocumentIcon = source === "clone" ? GitFork : source === "cloud" ? Cloud : Code2;
	return (
		<span className="illustrated-card-stage illustrated-card-artwork project-source-preview" data-source={source} aria-hidden="true">
			{source === "standalone" ? (
				<span className="project-source-chat">
					<MessageSquarePlus className="size-6" />
				</span>
			) : (
				<FolderIllustration
					icon={DocumentIcon}
					secondaryIcon={source === "workspace" ? GitBranch : undefined}
					badgeIcon={source === "clone" ? Download : undefined}
				/>
			)}
		</span>
	);
}

export function ProjectSourceCard({ source, label, hint, disabled, onClick }: {
	source: ProjectSourceKind;
	label: string;
	hint: string;
	disabled?: boolean;
	onClick: () => void;
}) {
	const hintId = useId();
	return (
		<Pressable className="illustrated-card illustrated-card-body project-source-tile" aria-label={label} aria-describedby={hintId} disabled={disabled} onClick={onClick}>
			<ProjectSourcePreview source={source} />
			<span className="illustrated-card-copy">
				<span className="illustrated-card-title">
					{label}
					<ChevronRight className="illustrated-card-chevron size-icon-sm shrink-0 rtl:rotate-180" aria-hidden="true" />
				</span>
				<span id={hintId} className="illustrated-card-hint">{hint}</span>
			</span>
		</Pressable>
	);
}
