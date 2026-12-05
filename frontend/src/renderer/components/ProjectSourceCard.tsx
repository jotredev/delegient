import type { ProjectSource } from "@aoagents/product-ui";
import { ChevronRight, Cloud, Code2, Download, FileCode2, GitBranch, GitFork, MessageSquarePlus, Workflow } from "@/components/app-icons";
import { useId } from "react";
import { FolderIllustration } from "./FolderIllustration";
import { Pressable, type PressableProps } from "./ui/pressable";
import "./illustrated-card.css";
import "./create-project-sources.css";

type ProjectSourceKind = ProjectSource | "standalone" | "cloud" | "orchestrator" | "direct-task";

const FOLDER_ICONS = {
	clone: GitFork,
	cloud: Cloud,
	local: Code2,
	workspace: Code2,
	orchestrator: Workflow,
	"direct-task": FileCode2,
};

function ProjectSourcePreview({ source }: { source: ProjectSourceKind }) {
	return (
		<span className="illustrated-card-stage illustrated-card-artwork project-source-preview" data-source={source} aria-hidden="true">
			{source === "standalone" ? (
				<span className="project-source-chat">
					<MessageSquarePlus className="size-6" />
				</span>
			) : (
				<FolderIllustration
					icon={FOLDER_ICONS[source]}
					secondaryIcon={source === "workspace" ? GitBranch : undefined}
					badgeIcon={source === "clone" ? Download : undefined}
				/>
			)}
		</span>
	);
}

type ProjectSourceCardProps = Pick<PressableProps, "aria-label" | "aria-busy" | "disabled"> & {
	source: ProjectSourceKind;
	label: string;
	hint: string;
	"data-telemetry-id"?: string;
	"data-testid"?: string;
	onClick: () => void;
};

export function ProjectSourceCard({ source, label, hint, "aria-label": accessibleLabel = label, ...buttonProps }: ProjectSourceCardProps) {
	const hintId = useId();
	return (
		<Pressable {...buttonProps} className="illustrated-card illustrated-card-body project-source-tile" aria-label={accessibleLabel} aria-describedby={hintId}>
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
