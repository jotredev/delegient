import type { AppIcon } from "@/components/app-icons";

export function FolderIllustration({ icon: Icon, secondaryIcon: SecondaryIcon, badgeIcon: BadgeIcon }: {
	icon: AppIcon;
	secondaryIcon?: AppIcon;
	badgeIcon?: AppIcon;
}) {
	return (
		<span className="folder-illustration" aria-hidden="true">
			<span className="folder-illustration-back" />
			<span className="folder-illustration-document"><Icon className="size-4" /></span>
			{SecondaryIcon ? (
				<span className="folder-illustration-document folder-illustration-document--second"><SecondaryIcon className="size-4" /></span>
			) : null}
			<span className="folder-illustration-front" />
			{BadgeIcon ? <span className="folder-illustration-badge"><BadgeIcon className="size-4" /></span> : null}
		</span>
	);
}
