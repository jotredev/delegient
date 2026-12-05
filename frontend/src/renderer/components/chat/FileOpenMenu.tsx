import { useState, type ComponentProps, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Columns2, FileText } from "@/components/app-icons";
import { useChatPathMenuEntries } from "../ChatPathMenu";
import { dropdownMenuKit, MenuEntries, MenuKitContext, type MenuEntry } from "../menu-model";
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "../ui/dropdown-menu";

/**
 * What a click on a workspace file in the chat offers, as in the earlier Delegient
 * desktop's file links: the file's name and path, then open it in a new tab or beside
 * the chat, then the path's own actions (copy, show in the file manager, open in each
 * editor). The menu's rows mount only while it is open, so editors are looked up then.
 */
export function FileOpenMenu({
	path,
	onOpenTab,
	onOpenBeside,
	children,
	...triggerProps
}: Omit<ComponentProps<typeof DropdownMenuTrigger>, "children" | "asChild"> & {
	/** The workspace path shown in the header and given to the path actions. */
	path: string;
	onOpenTab: () => void;
	/** Absent where the file cannot open beside the chat (no split host). */
	onOpenBeside?: () => void;
	children: ReactNode;
}) {
	const [open, setOpen] = useState(false);
	return (
		<DropdownMenu modal={false} open={open} onOpenChange={setOpen}>
			{/* A right-click menu around this one (ChatPathMenu) hands its trigger props and ref
			    through here, so both menus land on the same element. */}
			<DropdownMenuTrigger asChild {...triggerProps}>{children}</DropdownMenuTrigger>
			<DropdownMenuContent align="start" className="min-w-64 max-w-96" data-testid="file-open-menu">
				{open ? <FileOpenMenuBody path={path} onOpenTab={onOpenTab} onOpenBeside={onOpenBeside} /> : null}
			</DropdownMenuContent>
		</DropdownMenu>
	);
}

function FileOpenMenuBody({ path, onOpenTab, onOpenBeside }: { path: string; onOpenTab: () => void; onOpenBeside?: () => void }) {
	const { t } = useTranslation();
	const pathEntries = useChatPathMenuEntries(path);
	const name = path.split(/[\\/]/).filter(Boolean).pop() ?? path;
	const entries: MenuEntry[] = [
		{ kind: "item", id: "file-open-tab", icon: <FileText aria-hidden="true" />, label: t("fileMenu.openInTab"), onSelect: onOpenTab },
		...(onOpenBeside
			? [{ kind: "item", id: "file-open-beside", icon: <Columns2 aria-hidden="true" />, label: t("fileMenu.openBeside"), onSelect: onOpenBeside } satisfies MenuEntry]
			: []),
		{ kind: "separator", id: "file-open-sep" },
		...pathEntries,
	];
	return (
		<MenuKitContext.Provider value={dropdownMenuKit}>
			<div className="px-3 pt-1.5 pb-2">
				<p className="truncate text-sm font-medium text-foreground">{name}</p>
				<p className="truncate font-mono text-xs text-muted-foreground" title={path}>{path}</p>
			</div>
			<MenuEntries entries={entries} />
		</MenuKitContext.Provider>
	);
}
