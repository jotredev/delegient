import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { usePresence, usePresenceData, useReducedMotion } from "motion/react";
import gsap from "gsap";
import { Check, CircleAlert } from "@/components/app-icons";
import { useTranslation } from "react-i18next";
import { DelegientLogo } from "./DelegientLogo";
import { useAppVersion } from "../hooks/useCommandPaletteEnabled";
import { useSystemRequirementsGate } from "../hooks/useSystemRequirementsGate";
import { InstallDependencyDialog } from "./InstallDependencyDialog";
import { aoBridge } from "../lib/bridge";
import { useOnboardingStep } from "../lib/onboarding-telemetry";
import type { OnboardingMissing } from "../lib/onboarding-telemetry-schema";
import { Button } from "./ui/button";
import "./daemon-startup-loader.css";

/** Which blocking requirements are missing, as the funnel's closed names. */
const DEPENDENCY_MISSING: Record<string, OnboardingMissing> = { git: "git", tmux: "tmux", harness: "agent" };

/**
 * Whether first-run onboarding has not been seen yet. The dependency dialog
 * also shows long after onboarding (a tool removed later); only before it
 * does the dialog count toward the onboarding funnel. False until known.
 */
function useOnboardingPending(): boolean {
	const [pending, setPending] = useState(false);
	useEffect(() => {
		let mounted = true;
		// Inside the chain, so a bridge that can't answer (or throws) reads as not pending.
		void Promise.resolve()
			.then(() => aoBridge.appState.getFirstRunProjectPrompt())
			.then((status) => { if (mounted) setPending(status === "pending"); })
			.catch(() => undefined);
		return () => { mounted = false; };
	}, []);
	return pending;
}

const MILESTONES = [0, 38, 76, 100];
const FINAL_MILESTONE = MILESTONES.length - 1;
const STAGE_VISIBLE_MS = 650;
const FINAL_VISIBLE_MS = 500;

export function DaemonStartupLoader({ serviceReady = true, workspaceReady = true, agentsConfirmed = true }: {
	serviceReady?: boolean;
	workspaceReady?: boolean;
	agentsConfirmed?: boolean;
} = {}) {
	const { t, i18n } = useTranslation();
	const version = useAppVersion();
	const [isPresent, safeToRemove] = usePresence();
	const successfulExit = usePresenceData() === true;
	const reducedMotion = useReducedMotion();
	const { query, requirements, requirementsBlocked, ready, probeFailed } = useSystemRequirementsGate();
	const [presentation, setPresentation] = useState({ step: 0, shownAt: 0 });
	const screenRef = useRef<HTMLDivElement>(null);
	const remove = useRef(safeToRemove);
	useLayoutEffect(() => { remove.current = safeToRemove; }, [safeToRemove]);
	const onboardingPending = useOnboardingPending();
	const missing = requirements
		.filter((requirement) => requirement.required && !requirement.satisfied)
		.map((requirement) => DEPENDENCY_MISSING[requirement.id])
		.filter(Boolean)
		.join(",");
	useOnboardingStep("dependencies", requirementsBlocked && onboardingPending, { autoComplete: false, viewed: { missing } });

	const completed = !isPresent && successfulExit;
	const agentsReady = serviceReady && agentsConfirmed && ready;
	const confirmed = Number(serviceReady) + Number(agentsReady) + Number(agentsReady && workspaceReady);
	// The extra step allows the completed meter to settle before the reveal.
	const target = completed ? FINAL_MILESTONE + 1 : confirmed;
	const step = reducedMotion ? target : Math.min(presentation.step, target);
	const exiting = !isPresent && (!completed || step > FINAL_MILESTONE);
	const checked = Math.min(step, FINAL_MILESTONE);
	const serviceDone = checked >= 1;
	const agentsDone = checked >= 2;
	const workspaceDone = checked === FINAL_MILESTONE;
	const progress = MILESTONES[checked];
	const percent = new Intl.NumberFormat(i18n.resolvedLanguage, { style: "percent" }).format(progress / 100);
	const numeral = new Intl.NumberFormat(i18n.resolvedLanguage, { useGrouping: false });
	const steps = [
		{ id: "service", label: t("startup.stage.service"), state: serviceDone ? "done" : "active" },
		{ id: "agents", label: t("startup.stage.agents"), state: agentsDone ? "done" : requirementsBlocked || probeFailed ? "blocked" : serviceDone ? "active" : "waiting" },
		{ id: "setup", label: t("startup.stage.setup"), state: workspaceDone ? "done" : agentsDone ? "active" : "waiting" },
	];

	// Advance one verified milestone at a time. Time already spent waiting
	// on the next check counts toward the pause, so a slow check adds no delay.
	useEffect(() => {
		if (reducedMotion || exiting) return;
		if (presentation.step > target) {
			setPresentation({ step: target, shownAt: performance.now() });
			return;
		}
		if (step >= target) return;
		const visibleFor = step === FINAL_MILESTONE ? FINAL_VISIBLE_MS : STAGE_VISIBLE_MS;
		const remaining = step === 0 ? 0 : Math.max(0, visibleFor - (performance.now() - presentation.shownAt));
		const timer = window.setTimeout(() => setPresentation({ step: step + 1, shownAt: performance.now() }), remaining);
		return () => window.clearTimeout(timer);
	}, [exiting, presentation, reducedMotion, step, target]);

	// Motion registers the exit in its layout effect. Start afterwards and
	// keep one timeline even if an unrelated router update changes the callback.
	useEffect(() => {
		if (!exiting || !remove.current) return;
		const screen = screenRef.current;
		if (!screen?.offsetWidth || reducedMotion) {
			remove.current();
			return;
		}
		const context = gsap.context(() => {
			const reveal = gsap.timeline({ onComplete: () => remove.current?.() });
			if (!completed) {
				reveal.to(screen, { opacity: 0, duration: 0.15, ease: "power2.out" });
				return;
			}
			reveal
				.to("[data-startup-track]", { columnGap: 0, duration: 0.23, ease: "power2.inOut" }, 0.12)
				.to("[data-startup-track] > span", { borderRadius: 0, duration: 0.23, ease: "power2.inOut" }, 0.12)
				.to("[data-startup-copy]", { y: -12, opacity: 0, duration: 0.28, ease: "power2.inOut" }, 0.14)
				.to("[data-startup-track]", { scaleY: 0.16, duration: 0.24, ease: "power2.inOut" }, 0.17)
				.to('[data-startup-curtain="top"]', { yPercent: -100, duration: 0.48, ease: "power3.inOut" }, 0.35)
				.to('[data-startup-curtain="bottom"]', { yPercent: 100, duration: 0.48, ease: "power3.inOut" }, 0.35)
				.to("[data-startup-track]", { opacity: 0, duration: 0.19, ease: "power2.out" }, 0.39);
		}, screen);
		return () => context.revert();
	}, [completed, exiting, reducedMotion]);

	// The board lives inside a clipped center panel. Mount at the window level
	// so this also covers the sidebar while checking local requirements.
	return createPortal(
		<div
			aria-hidden={exiting || undefined}
			className="ao-startup-screen"
			data-checks-complete={checked}
			data-exiting={exiting || undefined}
			data-testid="daemon-startup-loader"
			ref={screenRef}
		>
			<div aria-hidden="true" className="ao-startup-curtain" data-startup-curtain="top" />
			<div aria-hidden="true" className="ao-startup-curtain" data-startup-curtain="bottom" />
			{version ? <span className="ao-startup-version" data-startup-copy="">{version}</span> : null}
			<div className="ao-startup-brand" data-startup-copy="">
				<DelegientLogo className="ao-startup-mascot" />
				<span>Delegient</span>
			</div>
			<div className="ao-startup-progress" style={{ "--ao-startup-progress": progress } as CSSProperties}>
				<div
					aria-label={t("startup.aria", { brand: "Delegient" })}
					aria-valuemin={0}
					aria-valuemax={100}
					aria-valuenow={progress}
					role="progressbar"
					className="ao-startup-percent"
					data-startup-copy=""
				>{percent}</div>
				<div aria-hidden="true" className="ao-startup-track" data-startup-track="">
					{steps.map(({ id, state }) => <span key={id} data-state={state}><span /></span>)}
				</div>
				<ol aria-label={t("startup.checkingSetup")} className="ao-startup-steps" data-startup-copy="">
					{steps.map(({ id, label, state }) => (
						<li key={id} aria-current={state === "active" ? "step" : undefined} data-state={state}>
							{state === "done" ? <Check aria-hidden="true" />
								: state === "blocked" ? <CircleAlert aria-hidden="true" /> : <i aria-hidden="true" />}
							{label}
						</li>
					))}
				</ol>
				{probeFailed && isPresent ? (
					<Button size="sm" variant="quiet" className="ao-startup-retry" onClick={() => void query.refetch()}>
						{t("startup.checkAgain")}
					</Button>
				) : null}
			</div>
			<div aria-hidden="true" className="ao-startup-counter" data-startup-copy="">
				{[100, 10, 1].map((place) => {
					const digit = Math.floor(progress / place) % 10;
					const leadingZero = place > 1 && progress < place;
					return (
						<span className="ao-startup-digit" data-blank={leadingZero || undefined} key={place}>
							<span style={{ transform: `translateY(${-digit * 10}%)` }}>
								{Array.from({ length: 10 }, (_, number) => <span key={number}>{numeral.format(number)}</span>)}
							</span>
						</span>
					);
				})}
				<span className="ao-startup-counter-mark">{percent.replace(/\p{Number}|\s|\p{Cf}/gu, "")}</span>
			</div>
			<span aria-busy={!exiting} aria-label={t("startup.aria", { brand: "Delegient" })} className="sr-only" role="status" />
			{requirementsBlocked && isPresent ? (
				<InstallDependencyDialog
					requirements={requirements}
					onRefetchRequirements={() => query.refetch()}
					reportToOnboarding={onboardingPending}
				/>
			) : null}
		</div>,
		document.body,
	);
}
