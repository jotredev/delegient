import { Fragment, useCallback, useEffect, useId, useMemo, useRef, type PointerEvent } from "react";
import { useTranslation } from "react-i18next";
import { motion, useReducedMotion } from "motion/react";
import gsap from "gsap";
import { MotionPathPlugin } from "gsap/MotionPathPlugin";
import { formatRelativeTime } from "../lib/usage-format";
import { useOrchestratorPreview, type OrchestratorPreviewMessage } from "../hooks/useOrchestratorPreview";
import type { WorkspaceSession } from "../types/workspace";
import "./board-empty-stage.css";

gsap.registerPlugin(MotionPathPlugin);

const ENTRANCE_SPEED = 1.6;
const HALF_SPEED: readonly [number, number] = [3.1, 2.7];
const WITH_ORCH_SPEED = 1.25;
const CARD_PRESS_SPRING = { type: "spring", stiffness: 320, damping: 20 } as const;

const WORKER_BRANCHES = ["feat/login-ui", "feat/google-oauth", "test/login"] as const;
const WORKER_PRS = ["12", "13", "14"] as const;
const DIRECT_BRANCH = "fix/menu-scroll";
const DIRECT_FILE = "src/menu/Scroll.tsx";
const DIRECT_PR = "15";
const CODE_LINE_WIDTHS = ["72%", "54%", "80%", "40%", "66%", "58%"] as const;
const SLEEP_GLYPHS = ["z", "z", "Z"] as const;
const MUSIC_NOTES = ["♪", "♫", "♪", "♫", "♪", "♫"] as const;

function safePathLength(el: Element | null): number {
	if (!el) return 220;
	const candidate = el as Partial<SVGGeometryElement>;
	if (typeof candidate.getTotalLength === "function") {
		try {
			const len = candidate.getTotalLength();
			if (Number.isFinite(len) && len > 0) return len;
		} catch {
			return 220;
		}
	}
	return 220;
}

function sceneBox(el: HTMLElement) {
	const scene = el.closest<HTMLElement>(".bes-scene");
	let x = 0;
	let y = 0;
	let node: HTMLElement | null = el;
	while (node && node !== scene) {
		x += node.offsetLeft;
		y += node.offsetTop;
		node = node.offsetParent as HTMLElement | null;
	}
	const w = el.offsetWidth;
	const h = el.offsetHeight;
	return { x, y, w, h, cx: x + w / 2, cy: y + h / 2 };
}

function setTrailStep(half: HTMLElement, activeStep: number) {
	const steps = half.querySelectorAll<HTMLElement>(".bes-trail-step");
	steps.forEach((el, index) => {
		el.classList.toggle("done", index < activeStep - 1);
		el.classList.toggle("on", index === activeStep - 1);
	});
}

function typeText(el: HTMLElement | null, text: string, duration: number) {
	return gsap.to({}, {
		duration,
		ease: "none",
		onUpdate() {
			if (!el) return;
			el.textContent = text.slice(0, Math.round(this.progress() * text.length));
		},
	});
}

function SplitWords({ text }: { text: string }) {
	const words = useMemo(() => text.trim().split(/\s+/).filter(Boolean), [text]);
	return (
		<>
			<span className="sr-only">{text}</span>
			<span aria-hidden="true">
				{words.map((word, index) => (
					<span className="w" key={`${word}-${index}`}>
						<span>{word}</span>
					</span>
				))}
			</span>
		</>
	);
}

function WorkerGlyph({ size }: { size: "small" | "large" }) {
	if (size === "large") {
		return (
			<svg width="80" height="72" viewBox="0 0 80 72" fill="none" aria-hidden="true">
				<g className="bes-sbody">
					<line x1="40" y1="2" x2="40" y2="10" stroke="var(--bes-wk)" strokeWidth="3" strokeLinecap="round" />
					<rect x="10" y="10" width="60" height="46" rx="16" fill="var(--bes-wbody-fill)" stroke="var(--bes-wk)" strokeWidth="3" />
					<g className="bes-seyes">
						<circle className="bes-eye" cx="30" cy="32" r="5" fill="var(--bes-weye-fill)" />
						<circle className="bes-eye" cx="50" cy="32" r="5" fill="var(--bes-weye-fill)" />
					</g>
					<path d="M31 44 q9 6 18 0" stroke="var(--bes-wk)" strokeWidth="2.5" strokeLinecap="round" />
				</g>
			</svg>
		);
	}
	return (
		<svg width="54" height="48" viewBox="0 0 54 48" fill="none" aria-hidden="true">
			<line x1="27" y1="1" x2="27" y2="6" stroke="var(--bes-wk)" strokeWidth="2.5" strokeLinecap="round" />
			<rect x="7" y="6" width="40" height="32" rx="11" fill="var(--bes-wbody-fill)" stroke="var(--bes-wk)" strokeWidth="2.5" />
			<circle className="bes-eye" cx="20" cy="21" r="3.5" fill="var(--bes-weye-fill)" />
			<circle className="bes-eye" cx="34" cy="21" r="3.5" fill="var(--bes-weye-fill)" />
			<path d="M22 30 q5 3 10 0" stroke="var(--bes-wk)" strokeWidth="2" strokeLinecap="round" />
		</svg>
	);
}

function SleepZzz({ className }: { className?: string }) {
	return (
		<div className={className ? `bes-zzz ${className}` : "bes-zzz"} aria-hidden="true">
			{SLEEP_GLYPHS.map((glyph, index) => (
				<b key={index}>{glyph}</b>
			))}
		</div>
	);
}

export interface BoardEmptyStageProps {
	orchestrator?: WorkspaceSession;
	orchestratorStarted: boolean;
	hostId?: string;
	orchestratorAriaLabel: string;
	newTaskAriaLabel: string;
	orchestratorDisabled?: boolean;
	orchestratorBusy?: boolean;
	newTaskDisabled?: boolean;
	onOpenOrchestrator: () => void;
	onOpenNewTask: () => void;
}

export function BoardEmptyStage({
	orchestrator,
	orchestratorStarted,
	hostId,
	orchestratorAriaLabel,
	newTaskAriaLabel,
	orchestratorDisabled = false,
	orchestratorBusy = false,
	newTaskDisabled = false,
	onOpenOrchestrator,
	onOpenNewTask,
}: BoardEmptyStageProps) {
	const { t, i18n } = useTranslation();
	const prefersReducedMotion = useReducedMotion() ?? false;
	const gradientId = useId();

	const stageRef = useRef<HTMLDivElement>(null);
	const orqHalfRef = useRef<HTMLButtonElement>(null);
	const wkHalfRef = useRef<HTMLButtonElement>(null);
	const readyRef = useRef(false);
	const ctxRef = useRef<[gsap.Context | null, gsap.Context | null]>([null, null]);
	const genRef = useRef<[number, number]>([0, 0]);

	const { messages: liveMessages, lastActivityAt } = useOrchestratorPreview(
		orchestratorStarted ? orchestrator : undefined,
		hostId,
	);

	const threadMessages = useMemo<OrchestratorPreviewMessage[]>(() => {
		if (liveMessages.length > 0) return liveMessages;
		return [
			{ id: "sample-1", role: "user", text: t("board.empty.sampleThreadUser") },
			{ id: "sample-2", role: "assistant", text: t("board.empty.sampleThreadReply1") },
			{ id: "sample-3", role: "assistant", text: t("board.empty.sampleThreadReply2") },
		];
	}, [liveMessages, t]);

	const threadRelativeTime = useMemo(() => {
		if (!lastActivityAt) return "";
		return formatRelativeTime(lastActivityAt, new Date(), i18n.language || "en");
	}, [i18n.language, lastActivityAt]);

	const threadStatusLabel = threadRelativeTime
		? t("board.empty.activeThreadWithTime", { time: threadRelativeTime })
		: t("board.empty.activeThread");

	const orqSteps = useMemo(
		() =>
			orchestratorStarted
				? [
					t("board.empty.stepOpenConversation"),
					t("board.empty.stepLastMessage"),
					t("board.empty.stepYourTurn"),
				]
				: [
					t("board.empty.stepAsk"),
					t("board.empty.stepPlan"),
					t("board.empty.stepAssign"),
					t("board.empty.stepParallel"),
					t("board.empty.stepPrsReady"),
				],
		[orchestratorStarted, t],
	);

	const wkSteps = useMemo(
		() => [
			t("board.empty.stepDirectDescribe"),
			t("board.empty.stepDirectBranch"),
			t("board.empty.stepDirectPr"),
		],
		[t],
	);

	const orqPromptSample = t("board.empty.sampleOrqPrompt");
	const directPromptSample = t("board.empty.sampleDirectPrompt");

	const buildOrqTimeline = useCallback(
		(half: HTMLElement): gsap.core.Timeline => {
			const conductor = half.querySelector<HTMLElement>(".bes-conductor");
			const workers = Array.from(half.querySelectorAll<HTMLElement>(".bes-musician"));
			if (!conductor || workers.length < 3) return gsap.timeline();

			const C = sceneBox(conductor);
			const head = { x: C.x + 62, y: C.y + 58 };
			const tip = { x: C.x + 86, y: C.y + 104 };
			const M = workers.map(sceneBox);
			const mEyes = workers.flatMap((m) => Array.from(m.querySelectorAll<Element>(".bes-eye")));
			const mZzz = workers.map((m) => Array.from(m.querySelectorAll<Element>(".bes-zzz b")));
			const czzz = half.querySelectorAll(".bes-czzz b");
			const ceyes = half.querySelector(".bes-ceyes");
			const ceyeList = half.querySelectorAll(".bes-conductor .bes-eye");
			const cbody = half.querySelector(".bes-cbody");
			const antenna = half.querySelector(".bes-antenna");
			const baton = half.querySelector(".bes-baton");
			const oglow = half.querySelector(".bes-oglow");

			if (baton) gsap.set(baton, { svgOrigin: "84 104" });

			const intro = gsap.timeline();
			intro
				.to(czzz, { y: -14, opacity: 0, stagger: 0.05, duration: 0.35, ease: "power2.in" })
				.to(ceyeList, { scaleY: 1, transformOrigin: "50% 50%", duration: 0.25, ease: "back.out(3)" }, "<.1")
				.to(cbody, { scaleY: 1.07, scaleX: 0.95, transformOrigin: "50% 100%", duration: 0.2, yoyo: true, repeat: 1, ease: "sine.inOut" }, "<")
				.to(antenna, { fill: "#ffffff", duration: 0.1, yoyo: true, repeat: 3 }, "<")
				.to(oglow, { opacity: 1, scale: 1.15, duration: 0.6, ease: "sine.out" }, "<");

			const tl = gsap.timeline({ repeat: -1, repeatDelay: 0.5, defaults: { ease: "power3.out" } });

			if (orchestratorStarted) {
				const thread = half.querySelector<HTMLElement>(".bes-thread");
				const bubbles = Array.from(half.querySelectorAll<HTMLElement>(".bes-thread .bes-tb:not(.reply)"));
				const reply = half.querySelector<HTMLElement>(".bes-thread .bes-tb.reply");
				const caret = half.querySelector<HTMLElement>(".bes-thread .bes-tcaret");
				const pitWires = Array.from(half.querySelectorAll<SVGPathElement>(".bes-wires .bes-wire"));

				gsap.set(pitWires, {
					attr: {
						d: (i: number) => {
							const m = M[i];
							if (!m) return "";
							const x = m.x + m.w / 2;
							const y = m.y + 2;
							return `M${tip.x} ${tip.y} C ${tip.x + 40} ${tip.y + 70} ${x - 30} ${y - 60} ${x} ${y}`;
						},
					},
					opacity: 0,
					strokeDasharray: "4 7",
				});

				const popVars = (origin: string) => ({
					from: { opacity: 0, y: 14, scale: 0.9, transformOrigin: origin },
					to: { opacity: 1, y: 0, scale: 1, duration: 0.35, ease: "back.out(1.8)" },
				});

				tl.call(() => setTrailStep(half, 1));
				if (thread) tl.fromTo(thread, { opacity: 0.45 }, { opacity: 1, duration: 0.3 });
				if (ceyes) tl.to(ceyes, { x: 6, y: -2, duration: 0.25 }, "<");

				if (bubbles[0]) {
					const p = popVars(bubbles[0].classList.contains("you") ? "100% 100%" : "0% 100%");
					tl.fromTo(bubbles[0], p.from, p.to, "<.05");
				}

				tl.call(() => setTrailStep(half, 2), undefined, "+=.15");
				if (bubbles[1]) {
					const p = popVars(bubbles[1].classList.contains("you") ? "100% 100%" : "0% 100%");
					tl.fromTo(bubbles[1], p.from, p.to, "<");
				}
				if (cbody) {
					tl.to(cbody, { rotate: 4, transformOrigin: "50% 100%", duration: 0.18, yoyo: true, repeat: 1, ease: "sine.inOut" }, "<");
				}
				if (bubbles[2]) {
					const p = popVars(bubbles[2].classList.contains("you") ? "100% 100%" : "0% 100%");
					tl.fromTo(bubbles[2], p.from, p.to, "+=.2");
				}
				if (antenna) tl.to(antenna, { fill: "#ffffff", duration: 0.08, yoyo: true, repeat: 3 }, "<");

				tl.call(() => setTrailStep(half, 3), undefined, "+=.2");
				if (ceyes) tl.to(ceyes, { x: 0, y: 3, duration: 0.25 }, "<");
				if (baton) tl.to(baton, { rotate: -48, duration: 0.35, ease: "back.out(2.2)" }, "<");
				if (antenna) tl.to(antenna, { fill: "var(--bes-ok)", duration: 0.25 }, "<");
				if (reply) {
					const p = popVars("100% 100%");
					tl.fromTo(reply, p.from, p.to, "<.1");
				}
				tl.fromTo(pitWires, { opacity: 0, strokeDashoffset: 60 }, { opacity: 1, strokeDashoffset: 0, duration: 0.6, stagger: 0.08, ease: "power2.out" }, "<");
				if (reply) {
					tl.fromTo(
						reply,
						{ boxShadow: "0 0 0 0 rgba(var(--bes-orq-rgb), 0.55)" },
						{ boxShadow: "0 0 0 12px rgba(var(--bes-orq-rgb), 0)", duration: 0.9, ease: "power2.out" },
						"<.2",
					);
				}
				if (caret) tl.fromTo(caret, { opacity: 1 }, { opacity: 0, duration: 0.25, repeat: 5, yoyo: true, ease: "steps(1)" }, "<");
				tl.to(mZzz.flat(), { opacity: 0, y: -8, duration: 0.2, stagger: 0.03 }, "<")
					.to(mEyes, { scaleY: 1, transformOrigin: "50% 50%", duration: 0.18, stagger: 0.05, ease: "back.out(3)" }, "<")
					.to(workers, { opacity: 1, duration: 0.25 }, "<")
					.to(workers, { y: -8, duration: 0.16, yoyo: true, repeat: 1, stagger: 0.06, ease: "power2.out" }, "<.1")
					.to({}, { duration: 1 })
					.call(() => setTrailStep(half, 0))
					.to([...bubbles, ...(reply ? [reply] : [])], { opacity: 0, y: -6, duration: 0.25, stagger: 0.03 })
					.to(pitWires, { opacity: 0, duration: 0.25 }, "<")
					.to(mEyes, { scaleY: 0.12, duration: 0.2 }, "<")
					.to(mZzz.flat(), { opacity: 1, y: 0, duration: 0.25, stagger: 0.02 }, "<")
					.to(workers, { opacity: 0.55, duration: 0.3 }, "<")
					.to(baton, { rotate: 0, duration: 0.3 }, "<")
					.to(antenna, { fill: "var(--bes-orq-soft)", duration: 0.25 }, "<")
					.to(ceyes, { x: 0, y: 0, duration: 0.25 }, "<");

				const story = gsap.timeline().add(intro).add(tl);
				story.timeScale(WITH_ORCH_SPEED);
				return story;
			}

			// Story 1: no orchestrator yet.
			const req = half.querySelector<HTMLElement>(".bes-oreq");
			const reqTyped = half.querySelector<HTMLElement>(".bes-oreq .bes-typed");
			const caret = half.querySelector<HTMLElement>(".bes-oreq .bes-caret");
			const plan = half.querySelector<HTMLElement>(".bes-plan");
			const planSpans = half.querySelectorAll(".bes-plan .bes-ln span");
			const planChecks = half.querySelectorAll(".bes-plan .bes-ln em");
			const tasks = Array.from(half.querySelectorAll<HTMLElement>(".bes-task"));
			const wires = Array.from(half.querySelectorAll<SVGPathElement>(".bes-wires .bes-wire"));
			const flows = Array.from(half.querySelectorAll<SVGPathElement>(".bes-wires .bes-flow"));
			const bars = workers.map((m) => m.querySelector<HTMLElement>(".bes-bar b"));
			const barTracks = workers.map((m) => m.querySelector<HTMLElement>(".bes-bar"));
			const prs = workers.map((m) => m.querySelector<HTMLElement>(".bes-pr"));
			const bursts = Array.from(half.querySelectorAll<HTMLElement>(".bes-burst"));
			const notes = Array.from(half.querySelectorAll<HTMLElement>(".bes-note"));

			if (!req || !plan) return gsap.timeline();
			const R = sceneBox(req);
			const P = { x: C.cx + 76, y: C.y - 6 };
			const anchor = M.map((m) => ({ x: m.x + 33, y: m.y + 24 }));
			const wirePaths = anchor.map((a) => `M${tip.x} ${tip.y} C ${tip.x + 70} ${tip.y} ${a.x - 80} ${a.y} ${a.x - 8} ${a.y}`);

			gsap.set([...wires, ...flows], { attr: { d: (i: number) => wirePaths[i % 3] ?? "" } });
			gsap.set(wires, { opacity: 0 });
			wires.forEach((w) => {
				const len = safePathLength(w);
				gsap.set(w, { strokeDasharray: len, strokeDashoffset: len });
			});

			const prTargets = M.map((m) => ({ cx: m.cx, cy: m.y + 100 }));

			tl.call(() => setTrailStep(half, 1))
				.fromTo(req, { opacity: 0, y: 16, scale: 0.85, transformOrigin: "0% 100%" }, { opacity: 1, y: 0, scale: 1, duration: 0.5, ease: "back.out(2)" })
				.set(caret, { opacity: 1 })
				.to(ceyes, { x: -5, y: -3, duration: 0.35 }, "<")
				.add(typeText(reqTyped, orqPromptSample, 0.6))
				.set(caret, { opacity: 0 })
				.to(req, {
					motionPath: {
						path: [
							{ x: 0, y: 0 },
							{ x: (head.x - R.cx) * 0.55, y: head.y - R.cy - 70 },
							{ x: head.x - R.cx, y: head.y - R.cy },
						],
						curviness: 1.3,
					},
					scale: 0.12,
					opacity: 0,
					duration: 0.75,
					ease: "power2.in",
				})
				.to(ceyes, { x: 0, y: 0, duration: 0.2 }, "<.45")
				.to(cbody, { scaleY: 0.9, scaleX: 1.08, transformOrigin: "50% 100%", duration: 0.12, ease: "power2.out" }, ">-.05")
				.to(cbody, { scaleY: 1, scaleX: 1, duration: 0.8, ease: "elastic.out(1.1,.35)" })
				.to(antenna, { fill: "#ffffff", duration: 0.08, yoyo: true, repeat: 5 }, "<")
				.to(oglow, { scale: 1.45, duration: 0.5, yoyo: true, repeat: 1, ease: "sine.inOut" }, "<")
				.call(() => setTrailStep(half, 2))
				.fromTo(plan, { x: head.x, y: head.y, scale: 0.15, opacity: 0, rotate: -10 }, { x: P.x, y: P.y, scale: 1, opacity: 1, rotate: 0, duration: 0.6, ease: "back.out(1.6)" }, "<.15")
				.fromTo(planSpans, { clipPath: "inset(0 100% 0 0)" }, { clipPath: "inset(0 0% 0 0)", duration: 0.3, stagger: 0.12, ease: "power2.out" })
				.fromTo(planChecks, { scale: 0, rotate: -45 }, { scale: 1, rotate: 0, duration: 0.25, stagger: 0.12, ease: "back.out(3)" }, "<.1")
				.set(tasks, { x: P.x, y: (i: number) => P.y - 12 + i * 21, opacity: 1, scale: 0.92 }, "+=.1")
				.to(plan, { opacity: 0, scale: 0.9, duration: 0.2 }, "<")
				.to(tasks, { x: P.x + 18, y: (i: number) => P.y - 46 + i * 46, scale: 1, rotate: (i: number) => [-4, 2, 5][i] ?? 0, duration: 0.45, stagger: 0.06, ease: "back.out(2)" }, "<")
				.call(() => setTrailStep(half, 3));

			workers.forEach((m, i) => {
				const a = anchor[i];
				const task = tasks[i];
				const wire = wires[i];
				if (!a || !task || !wire) return;
				const s = { x: P.x + 18, y: P.y - 46 + i * 46 };
				tl.to(baton, { rotate: [-40, -8, 24][i] ?? 0, duration: 0.22, ease: "power2.inOut" }, i ? "<+.3" : ">")
					.to(task, {
						motionPath: {
							path: [s, { x: (s.x + a.x) / 2, y: Math.min(s.y, a.y) - 46 }, { x: a.x + 20, y: a.y - 6 }],
							curviness: 1.2,
						},
						rotate: 0,
						duration: 0.6,
						ease: "power2.inOut",
					}, "<")
					.set(wire, { opacity: 1 }, "<")
					.to(wire, { strokeDashoffset: 0, duration: 0.6, ease: "power2.inOut" }, "<")
					.to(task, { opacity: 0, scale: 0.5, duration: 0.16 }, ">-.05")
					.to(mZzz[i], { y: -12, opacity: 0, duration: 0.25, stagger: 0.04 }, "<")
					.to(m, { opacity: 1, duration: 0.25 }, "<")
					.to(m.querySelectorAll(".bes-eye"), { scaleY: 1, transformOrigin: "50% 50%", duration: 0.2, ease: "back.out(3)" }, "<")
					.to(m, { y: -12, duration: 0.18, yoyo: true, repeat: 1, ease: "power2.out" }, "<");
			});

			tl.addLabel("work", "+=.05")
				.call(() => setTrailStep(half, 4), undefined, "work")
				.to(flows, { opacity: 0.9, duration: 0.3 }, "work")
				.fromTo(flows, { strokeDashoffset: 0 }, { strokeDashoffset: -40, duration: 1.45, ease: "none" }, "work")
				.to(bars[0], { width: "100%", duration: 1.05, ease: "power1.inOut" }, "work")
				.to(bars[1], { width: "100%", duration: 1.4, ease: "power1.inOut" }, "work")
				.to(bars[2], { width: "100%", duration: 1.2, ease: "power1.inOut" }, "work")
				.to(baton, { rotate: -32, duration: 0.24, yoyo: true, repeat: 5, ease: "sine.inOut" }, "work")
				.to(cbody, { rotate: -3, transformOrigin: "50% 100%", duration: 0.24, yoyo: true, repeat: 5, ease: "sine.inOut" }, "work")
				.to(workers, { y: -4, duration: 0.16, yoyo: true, repeat: 7, stagger: 0.08, ease: "sine.inOut" }, "work");

			notes.forEach((n, k) => {
				const m = M[k % 3];
				if (!m) return;
				tl.fromTo(
					n,
					{ x: m.cx + 14, y: m.y + 10, opacity: 0, scale: 0.5, rotate: -20 },
					{ x: m.cx + 34 + (k % 2 ? 10 : -6), y: m.y - 26, opacity: 1, scale: 1, rotate: 12, duration: 0.7, ease: "power1.out" },
					`work+=${0.05 + k * 0.17}`,
				).to(n, { opacity: 0, duration: 0.25 }, ">-.2");
			});

			tl.call(() => setTrailStep(half, 5), undefined, "work+=1.45")
				.to(flows, { opacity: 0, duration: 0.3 }, "work+=1.45")
				.to(barTracks, { opacity: 0, duration: 0.2 }, "work+=1.45")
				.fromTo(prs, { opacity: 0, y: 8, scale: 0.5 }, { opacity: 1, y: 0, scale: 1, duration: 0.45, stagger: 0.15, ease: "back.out(2.6)" }, "work+=1.45")
				.fromTo(bursts, { x: (i: number) => prTargets[i]?.cx ?? 0, y: (i: number) => prTargets[i]?.cy ?? 0, scale: 0, opacity: 0.8 }, { scale: 2.4, opacity: 0, duration: 0.7, stagger: 0.15, ease: "power2.out" }, "<")
				.to(workers, { y: -12, duration: 0.2, yoyo: true, repeat: 1, stagger: 0.15, ease: "power2.out" }, "<")
				.to(baton, { rotate: 50, duration: 0.4, ease: "back.out(3)" }, "<")
				.to(cbody, { rotate: -9, transformOrigin: "50% 100%", duration: 0.35, yoyo: true, repeat: 1, ease: "power2.inOut" }, "<.25")
				.to({}, { duration: 1 })
				.call(() => setTrailStep(half, 0))
				.to([...prs, ...wires], { opacity: 0, duration: 0.35 })
				.to(bars, { opacity: 0, duration: 0.3 }, "<")
				.to(mEyes, { scaleY: 0.12, duration: 0.2, stagger: 0.04 }, "<")
				.to(mZzz.flat(), { y: 0, opacity: 1, duration: 0.3, stagger: 0.03 }, "<.1")
				.to(workers, { opacity: 0.55, duration: 0.4 }, "<")
				.to(baton, { rotate: 0, duration: 0.4 }, "<");

			const story = gsap.timeline().add(intro).add(tl);
			story.timeScale(HALF_SPEED[0]);
			return story;
		},
		[orchestratorStarted, orqPromptSample],
	);

	const buildWkTimeline = useCallback(
		(half: HTMLElement): gsap.core.Timeline => {
			const solo = half.querySelector<HTMLElement>(".bes-solo");
			const wpr = half.querySelector<HTMLElement>(".bes-wpr");
			const wire = half.querySelector<SVGPathElement>(".bes-wwire");
			const wt = half.querySelector<HTMLElement>(".bes-wtask");
			const wtTyped = half.querySelector<HTMLElement>(".bes-wtask .bes-typed");
			const sbody = half.querySelector(".bes-sbody");
			const seyes = half.querySelector(".bes-seyes");
			const soloEyes = half.querySelectorAll(".bes-solo .bes-eye");
			const szzz = half.querySelectorAll(".bes-szzz b");
			const spotwrap = half.querySelector(".bes-spotwrap");
			const editor = half.querySelector(".bes-editor");
			const codeLines = half.querySelectorAll<HTMLElement>(".bes-editor .bes-code i");
			const soloBar = half.querySelector(".bes-solo .bes-bar b");
			const sparks = half.querySelector(".bes-sparks");
			const wburst = half.querySelector(".bes-wburst");

			if (!solo || !wpr || !wire || !wt) return gsap.timeline();

			const S = sceneBox(solo);
			const head = { x: S.cx, y: S.y + 8 };
			const PR = sceneBox(wpr);
			gsap.set(wire, {
				attr: {
					d: `M${S.x + S.w - 22} ${S.y + 40} C ${S.x + S.w + 40} ${S.y + 60} ${PR.x - 60} ${PR.cy} ${PR.x - 6} ${PR.cy}`,
				},
			});
			const len = safePathLength(wire);
			gsap.set(wire, { strokeDasharray: len, strokeDashoffset: len, opacity: 0 });

			const intro = gsap.timeline();
			intro
				.to(szzz, { y: -14, opacity: 0, stagger: 0.05, duration: 0.35, ease: "power2.in" })
				.to(soloEyes, { scaleY: 1, transformOrigin: "50% 50%", duration: 0.25, ease: "back.out(3)" }, "<.1")
				.to(sbody, { scaleY: 1.08, scaleX: 0.94, transformOrigin: "50% 100%", duration: 0.2, yoyo: true, repeat: 1, ease: "sine.inOut" }, "<")
				.to(solo, { opacity: 1, duration: 0.3 }, "<")
				.to(spotwrap, { keyframes: [{ opacity: 0.9, duration: 0.07 }, { opacity: 0.35, duration: 0.07 }, { opacity: 1, duration: 0.3 }] }, "<");

			const tl = gsap.timeline({ repeat: -1, repeatDelay: 0.5, defaults: { ease: "power3.out" } });
			tl.call(() => setTrailStep(half, 1))
				.fromTo(wt, { x: head.x, y: 28, opacity: 0, scale: 0.7 }, { opacity: 1, scale: 1, duration: 0.45, ease: "back.out(2)" })
				.to(seyes, { y: -4, duration: 0.3 }, "<")
				.add(typeText(wtTyped, directPromptSample, 0.55))
				.to(wt, { y: head.y - 16, rotate: 4, duration: 0.5, ease: "power2.in" }, "+=.2")
				.to(wt, { opacity: 0, scale: 0.35, duration: 0.14 })
				.to(sbody, { scaleY: 0.84, scaleX: 1.12, transformOrigin: "50% 100%", duration: 0.1 }, "<")
				.to(sbody, { scaleY: 1, scaleX: 1, duration: 0.7, ease: "elastic.out(1.2,.35)" })
				.to(seyes, { y: 0, duration: 0.2 }, "<")
				.call(() => setTrailStep(half, 2), undefined, "<")
				.fromTo(editor, { opacity: 0, scale: 0.55, x: -40, transformOrigin: "0% 60%" }, { opacity: 1, scale: 1, x: 0, duration: 0.5, ease: "back.out(1.7)" }, "<.1")
				.to(seyes, { x: 4, duration: 0.25 }, "<")
				.fromTo(codeLines, { width: 0 }, { width: (_i: number, el: HTMLElement) => el.dataset.w ?? "60%", duration: 0.28, stagger: 0.16, ease: "power1.out" })
				.to(soloBar, { width: "100%", duration: 1.7, ease: "power1.inOut" }, "<")
				.to(solo, { y: -4, duration: 0.16, yoyo: true, repeat: 9, ease: "sine.inOut" }, "<")
				.fromTo(sparks, { opacity: 0, scale: 0.6, rotate: 0, transformOrigin: "50% 50%" }, { opacity: 1, scale: 1.1, rotate: 25, duration: 0.2, yoyo: true, repeat: 7, ease: "power1.inOut" }, "<")
				.call(() => setTrailStep(half, 3))
				.to(seyes, { x: 2, y: 2, duration: 0.25 })
				.set(wire, { opacity: 1 }, "<")
				.to(wire, { strokeDashoffset: 0, duration: 0.6, ease: "power2.inOut" }, "<")
				.fromTo(wpr, { opacity: 0, scale: 0.5 }, { opacity: 1, scale: 1, duration: 0.45, ease: "back.out(2.6)" }, ">-.1")
				.fromTo(wburst, { x: PR.cx, y: PR.cy, scale: 0, opacity: 0.8 }, { scale: 3, opacity: 0, duration: 0.8, ease: "power2.out" }, "<")
				.to(solo, { y: -18, duration: 0.22, yoyo: true, repeat: 1, ease: "power2.out" }, "<")
				.to(sbody, { rotate: 8, transformOrigin: "50% 100%", duration: 0.15, yoyo: true, repeat: 3, ease: "sine.inOut" }, "<.2")
				.to({}, { duration: 1 })
				.call(() => setTrailStep(half, 0))
				.to([editor, wpr, wire], { opacity: 0, duration: 0.35 })
				.to(soloBar, { opacity: 0, duration: 0.3 }, "<")
				.to(seyes, { x: 0, y: 0, duration: 0.3 }, "<");

			const story = gsap.timeline().add(intro).add(tl);
			story.timeScale(HALF_SPEED[1]);
			return story;
		},
		[directPromptSample],
	);

	const pulseRing = useCallback((half: HTMLElement, coords?: { clientX: number; clientY: number }) => {
		const ring = half.querySelector<HTMLElement>(".bes-ring");
		if (!ring) return;
		const rect = half.getBoundingClientRect();
		const x = coords ? coords.clientX - rect.left : rect.width / 2;
		const y = coords ? coords.clientY - rect.top : rect.height / 2;
		gsap.fromTo(ring, { x, y, xPercent: -50, yPercent: -50, scale: 0, opacity: 0.9 }, { scale: 16, opacity: 0, duration: 1.2, ease: "power2.out" });
	}, []);

	const wake = useCallback(
		(index: 0 | 1, coords?: { clientX: number; clientY: number }) => {
			if (!readyRef.current) return;
			const half = index === 0 ? orqHalfRef.current : wkHalfRef.current;
			if (!half) return;
			const cast = half.querySelector<HTMLElement>(".bes-cast");
			if (!cast) return;

			genRef.current[index] += 1;
			gsap.killTweensOf(cast);
			if (ctxRef.current[index]) {
				ctxRef.current[index]?.revert();
				ctxRef.current[index] = null;
			}
			gsap.set(cast, { opacity: 1 });
			half.classList.remove("asleep");
			if (!prefersReducedMotion) pulseRing(half, coords);

			ctxRef.current[index] = gsap.context(() => {
				if (prefersReducedMotion) {
					gsap.set(half.querySelectorAll(".bes-eye"), { scaleY: 1 });
					gsap.set(half.querySelectorAll(".bes-zzz"), { opacity: 0 });
					return;
				}
				if (index === 0) buildOrqTimeline(half);
				else buildWkTimeline(half);
			}, half);
		},
		[buildOrqTimeline, buildWkTimeline, prefersReducedMotion, pulseRing],
	);

	const rest = useCallback((index: 0 | 1) => {
		if (!readyRef.current) return;
		const half = index === 0 ? orqHalfRef.current : wkHalfRef.current;
		if (!half) return;
		const cast = half.querySelector<HTMLElement>(".bes-cast");
		const generation = ++genRef.current[index];
		half.classList.add("asleep");
		if (!ctxRef.current[index] || !cast) return;

		gsap.to(cast, {
			opacity: 0,
			duration: 0.25,
			ease: "power1.in",
			onComplete() {
				if (generation !== genRef.current[index]) return;
				ctxRef.current[index]?.revert();
				ctxRef.current[index] = null;
				half.querySelectorAll<HTMLElement>(".bes-typed").forEach((el) => {
					el.textContent = "";
				});
				setTrailStep(half, 0);
				gsap.to(cast, { opacity: 1, duration: 0.45, ease: "power1.out" });
			},
		});
	}, []);

	// Boot entrance animation whenever state (without/with orchestrator) or reduced motion changes.
	useEffect(() => {
		const root = stageRef.current;
		const halves = [orqHalfRef.current, wkHalfRef.current].filter((el): el is HTMLButtonElement => Boolean(el));
		if (!root || halves.length === 0) return;

		readyRef.current = false;
		ctxRef.current.forEach((ctx, i) => {
			ctx?.revert();
			ctxRef.current[i as 0 | 1] = null;
			genRef.current[i as 0 | 1] += 1;
		});

		const entranceCtx = gsap.context(() => {
			halves.forEach((h) => {
				h.classList.remove("asleep");
				setTrailStep(h, 0);
				h.querySelectorAll<HTMLElement>(".bes-typed").forEach((e) => {
					e.textContent = "";
				});
			});

			gsap.set(".bes-task, .bes-plan, .bes-note, .bes-burst", { xPercent: -50, yPercent: -50 });
			gsap.set(".bes-musician .bes-pr", { xPercent: -50 });
			gsap.set(".bes-task, .bes-plan, .bes-note, .bes-burst, .bes-oreq, .bes-pr, .bes-editor, .bes-caret", { opacity: 0 });

			if (prefersReducedMotion) {
				gsap.set(".bes-eye", { scaleY: 0.12, transformOrigin: "50% 50%" });
				gsap.set(".bes-musician", { opacity: 0.55 });
				halves.forEach((h) => h.classList.add("asleep"));
				readyRef.current = true;
				return;
			}

			const shapes = Array.from(root.querySelectorAll<Element>(".bes-draw svg :is(path,line,rect,circle,ellipse)[stroke]"));
			const fills = Array.from(root.querySelectorAll<Element>(".bes-draw svg :is(path,rect,circle,ellipse)[fill]:not([fill='none'])"));
			shapes.forEach((el) => {
				const len = safePathLength(el);
				gsap.set(el, { strokeDasharray: len, strokeDashoffset: len });
			});

			const entranceTl = gsap
				.timeline({
					defaults: { ease: "expo.out" },
					onComplete() {
						readyRef.current = true;
						halves.forEach((h, i) => {
							const hovered = typeof h.matches === "function" && (() => {
								try {
									return h.matches(":hover");
								} catch {
									return false;
								}
							})();
							if (hovered || h === document.activeElement) wake(i as 0 | 1);
						});
					},
				})
				.timeScale(ENTRANCE_SPEED);

			entranceTl
				.from(halves, { y: 44, opacity: 0, scale: 0.965, duration: 1.1, stagger: 0.12 })
				.from(".bes-heading .w > span", { yPercent: 110, duration: 0.9, stagger: 0.035 }, 0.35)
				.from(".bes-desc", { y: 10, opacity: 0, duration: 0.7, stagger: 0.08 }, 0.5)
				.from(".bes-trail-step, .bes-trail-arrow", { y: 8, opacity: 0, duration: 0.5, stagger: 0.04 }, 0.55)
				.from(".bes-go", { scale: 0.4, opacity: 0, rotate: -45, duration: 0.7, stagger: 0.1, ease: "back.out(2)" }, 0.65)
				.from(".bes-glow, .bes-spotwrap", { opacity: 0, scale: 0.6, duration: 1.4, ease: "power2.out" }, 0.3)
				.to(shapes, { strokeDashoffset: 0, duration: 1.2, ease: "power2.inOut", stagger: 0.025 }, 0.35)
				.from(fills, { fillOpacity: 0, duration: 0.6, stagger: 0.015, ease: "power1.out" }, 0.95)
				.from(".bes-actor", { y: 16, duration: 1.1, ease: "elastic.out(1,.55)", stagger: 0.07 }, 0.4)
				.set(shapes, { clearProps: "strokeDasharray,strokeDashoffset" })
				.to(".bes-eye", { scaleY: 0.1, transformOrigin: "50% 50%", duration: 0.1, yoyo: true, repeat: 1, stagger: 0.03 }, "+=.15")
				.to(".bes-eye", { scaleY: 0.12, duration: 0.35, ease: "power2.in", stagger: 0.03 }, "+=.25")
				.from(".bes-zzz b", { opacity: 0, y: 8, scale: 0.4, duration: 0.45, stagger: 0.05, ease: "back.out(2)" }, "<.15")
				.to(".bes-musician", { opacity: 0.55, duration: 0.6, ease: "power1.out" }, "<")
				.add(() => halves.forEach((h) => h.classList.add("asleep")), "<");
		}, root);

		return () => {
			readyRef.current = false;
			ctxRef.current.forEach((ctx, i) => {
				ctx?.revert();
				ctxRef.current[i as 0 | 1] = null;
				genRef.current[i as 0 | 1] += 1;
			});
			entranceCtx.revert();
		};
	}, [orchestratorStarted, prefersReducedMotion, wake]);

	const handlePointerMove = useCallback((event: PointerEvent<HTMLButtonElement>) => {
		const el = event.currentTarget;
		const rect = el.getBoundingClientRect();
		el.style.setProperty("--mx", `${event.clientX - rect.left}px`);
		el.style.setProperty("--my", `${event.clientY - rect.top}px`);
	}, []);

	const orqTitle = orchestratorStarted ? t("board.empty.orqWithTitle") : t("board.empty.orqTitle");
	const orqBody = orchestratorStarted ? t("board.empty.orqWithBody") : t("board.empty.orqBody");
	const directTitle = t("board.empty.directTitle");
	const directBody = t("board.empty.directBody");
	const roleOrchestrator = t("board.empty.roleOrchestrator");
	const roleWorker = t("board.empty.roleWorker");
	const roleYou = t("board.empty.roleYou");
	const planItems = [
		t("board.empty.samplePlan1"),
		t("board.empty.samplePlan2"),
		t("board.empty.samplePlan3"),
	];

	return (
		<div
			ref={stageRef}
			className={`board-empty-stage ${orchestratorStarted ? "state-with" : "state-without"}`}
			data-testid="board-empty-stage"
		>
			{/* LEFT HALF: ORCHESTRATOR */}
			<motion.button
				ref={orqHalfRef}
				type="button"
				className="bes-half bes-orq"
				aria-label={orchestratorAriaLabel}
				aria-busy={orchestratorBusy}
				disabled={orchestratorDisabled}
				data-telemetry-id="topbar.open_orchestrator"
				data-testid="board-empty-orchestrator-card"
				whileTap={prefersReducedMotion || orchestratorDisabled ? undefined : { scale: 0.985 }}
				transition={CARD_PRESS_SPRING}
				onClick={onOpenOrchestrator}
				onMouseEnter={(e) => wake(0, { clientX: e.clientX, clientY: e.clientY })}
				onMouseLeave={() => rest(0)}
				onFocus={() => wake(0)}
				onBlur={() => rest(0)}
				onPointerMove={handlePointerMove}
			>
				<i className="bes-ring" aria-hidden="true" />
				<div className="bes-light" aria-hidden="true" />

				<div className="bes-scene" aria-hidden="true">
					<div className="bes-cast">
						<div className="bes-glow bes-oglow" />
						<svg className="bes-wires">
							<path className="bes-wire" />
							<path className="bes-wire" />
							<path className="bes-wire" />
							<path className="bes-flow" />
							<path className="bes-flow" />
							<path className="bes-flow" />
						</svg>

						{!orchestratorStarted ? (
							<div className="bes-abs bes-bubble bes-oreq">
								<small>{roleYou}</small>
								<span className="bes-typed" />
								<i className="bes-caret" />
							</div>
						) : (
							<div className="bes-abs bes-thread">
								<div className="bes-th">
									<i className="bes-dot" />
									<span>{threadStatusLabel}</span>
								</div>
								{threadMessages.map((msg, idx) => {
									const prevRole = idx > 0 ? threadMessages[idx - 1]?.role : undefined;
									const showAuthor = msg.role !== prevRole;
									return (
										<div className={`bes-tb ${msg.role === "user" ? "you" : "bot"}`} key={msg.id}>
											{showAuthor ? <small>{msg.role === "user" ? roleYou : roleOrchestrator}</small> : null}
											<span>{msg.text}</span>
										</div>
									);
								})}
								<div className="bes-tb reply">
									<span>{t("board.empty.yourTurn")}</span>
									<i className="bes-tcaret" />
								</div>
							</div>
						)}

						<div className="bes-abs bes-actor bes-draw bes-conductor">
							<svg width="150" height="150" viewBox="0 0 150 150" fill="none">
								<rect x="22" y="122" width="106" height="22" rx="7" fill="var(--bes-podium-fill)" stroke="var(--bes-podium-stroke)" strokeWidth="2" />
								<g className="bes-cbody">
									<line x1="62" y1="12" x2="62" y2="28" stroke="var(--bes-orq-soft)" strokeWidth="3" strokeLinecap="round" />
									<circle className="bes-antenna" cx="62" cy="9" r="5" fill="var(--bes-orq-soft)" />
									<rect x="22" y="28" width="80" height="62" rx="22" fill="var(--bes-cbody-fill)" stroke="var(--bes-orq-soft)" strokeWidth="3" />
									<g className="bes-ceyes">
										<ellipse className="bes-eye" cx="48" cy="57" rx="6" ry="8" fill="var(--bes-ceye-fill)" />
										<ellipse className="bes-eye" cx="76" cy="57" rx="6" ry="8" fill="var(--bes-ceye-fill)" />
									</g>
									<path d="M51 74 q11 7 22 0" stroke="var(--bes-orq-soft)" strokeWidth="3" strokeLinecap="round" />
									<rect x="40" y="92" width="44" height="30" rx="9" fill="var(--bes-cbody-fill)" stroke="var(--bes-orq-soft)" strokeWidth="3" />
									<path d="M52 97 l10 5 l-10 5 z M72 97 l-10 5 l10 5 z" fill="var(--bes-orq-soft)" />
									<g className="bes-baton">
										<line x1="84" y1="104" x2="132" y2="70" stroke="var(--bes-baton-stroke)" strokeWidth="3" strokeLinecap="round" />
										<circle cx="134" cy="68" r="4" fill="var(--bes-baton-tip)" />
									</g>
								</g>
							</svg>
							<div className="bes-name bes-oname">{roleOrchestrator}</div>
							<SleepZzz className="bes-czzz" />
						</div>

						{!orchestratorStarted ? (
							<div className="bes-abs bes-plan">
								<b>{t("board.empty.planHeading")}</b>
								{planItems.map((item, idx) => (
									<div className="bes-ln" key={idx}>
										<em>✓</em>
										<span>{item}</span>
									</div>
								))}
							</div>
						) : null}

						{WORKER_BRANCHES.map((branch, idx) => (
							<div className={`bes-abs bes-musician bes-actor bes-draw bes-w${idx + 1}`} key={branch}>
								<WorkerGlyph size="small" />
								<div className="bes-name bes-wname">{roleWorker}</div>
								<div className="bes-label">{branch}</div>
								<div className="bes-bar">
									<b />
								</div>
								<div className="bes-pr">{t("board.empty.prBadge", { number: WORKER_PRS[idx] })}</div>
								<SleepZzz />
							</div>
						))}

						{!orchestratorStarted
							? planItems.map((item, idx) => (
								<div className="bes-abs bes-task" key={`task-${idx}`}>
									{item}
								</div>
							))
							: null}

						{MUSIC_NOTES.map((note, idx) => (
							<i className="bes-abs bes-note" key={`note-${idx}`}>
								{note}
							</i>
						))}
						{[0, 1, 2].map((idx) => (
							<i className="bes-abs bes-burst" key={`burst-${idx}`} />
						))}
					</div>

					<div className="bes-trail">
						{orqSteps.map((label, idx) => (
							<Fragment key={label}>
								{idx > 0 ? <i className="bes-trail-arrow">→</i> : null}
								<span className="bes-trail-step">
									<b>{idx + 1}</b>
									{label}
								</span>
							</Fragment>
						))}
					</div>
				</div>

				<div className="bes-copy">
					<span className="bes-heading">
						<SplitWords text={orqTitle} />
					</span>
					<p className="bes-desc">{orqBody}</p>
				</div>

				<span className="bes-go" aria-hidden="true">
					<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
						<path d="M5 12h14M13 6l6 6-6 6" />
					</svg>
				</span>
			</motion.button>

			{/* RIGHT HALF: DIRECT TASK */}
			<motion.button
				ref={wkHalfRef}
				type="button"
				className="bes-half bes-wk"
				aria-label={newTaskAriaLabel}
				disabled={newTaskDisabled}
				data-telemetry-id="topbar.new_task"
				data-testid="board-empty-task-card"
				whileTap={prefersReducedMotion || newTaskDisabled ? undefined : { scale: 0.985 }}
				transition={CARD_PRESS_SPRING}
				onClick={onOpenNewTask}
				onMouseEnter={(e) => wake(1, { clientX: e.clientX, clientY: e.clientY })}
				onMouseLeave={() => rest(1)}
				onFocus={() => wake(1)}
				onBlur={() => rest(1)}
				onPointerMove={handlePointerMove}
			>
				<i className="bes-ring" aria-hidden="true" />
				<div className="bes-light" aria-hidden="true" />

				<div className="bes-scene" aria-hidden="true">
					<div className="bes-cast">
						<div className="bes-abs bes-spotwrap">
							<svg width="300" height="380" viewBox="0 0 300 400">
								<defs>
									<linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
										<stop offset="0" stopColor="var(--bes-wk)" stopOpacity="0.32" />
										<stop offset="1" stopColor="var(--bes-wk)" stopOpacity="0" />
									</linearGradient>
								</defs>
								<path d="M128 0 L172 0 L272 400 L28 400 Z" fill={`url(#${gradientId})`} />
								<ellipse cx="150" cy="330" rx="92" ry="16" fill="var(--bes-wk)" fillOpacity="0.08" />
							</svg>
						</div>

						<svg className="bes-wires">
							<path className="bes-wwire" />
						</svg>

						<div className="bes-abs bes-task bes-wtask">
							<span className="bes-typed" />
						</div>

						<div className="bes-abs bes-editor">
							<div className="bes-editor-dots">
								<i />
								<i />
								<i />
							</div>
							<div className="bes-editor-file">{DIRECT_FILE}</div>
							<div className="bes-code">
								{CODE_LINE_WIDTHS.map((width, idx) => (
									<i data-w={width} key={idx} />
								))}
							</div>
						</div>

						<div className="bes-abs bes-musician bes-actor bes-draw bes-solo">
							<WorkerGlyph size="large" />
							<div className="bes-name bes-wname">{roleWorker}</div>
							<div className="bes-label">{DIRECT_BRANCH}</div>
							<div className="bes-bar">
								<b />
							</div>
							<SleepZzz className="bes-szzz" />
						</div>

						<svg className="bes-abs bes-sparks" viewBox="0 0 60 60">
							<g stroke="var(--bes-wk)" strokeWidth="2.5" strokeLinecap="round">
								<line x1="12" y1="34" x2="3" y2="34" />
								<line x1="30" y1="14" x2="30" y2="4" />
								<line x1="44" y1="20" x2="51" y2="13" />
								<line x1="16" y1="20" x2="9" y2="13" />
							</g>
						</svg>

						<div className="bes-abs bes-pr bes-wpr">{t("board.empty.prReadyBadge", { number: DIRECT_PR })}</div>
						<i className="bes-abs bes-burst bes-wburst" />
					</div>

					<div className="bes-trail">
						{wkSteps.map((label, idx) => (
							<Fragment key={label}>
								{idx > 0 ? <i className="bes-trail-arrow">→</i> : null}
								<span className="bes-trail-step">
									<b>{idx + 1}</b>
									{label}
								</span>
							</Fragment>
						))}
					</div>
				</div>

				<div className="bes-copy">
					<span className="bes-heading">
						<SplitWords text={directTitle} />
					</span>
					<p className="bes-desc">{directBody}</p>
				</div>

				<span className="bes-go" aria-hidden="true">
					<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
						<path d="M5 12h14M13 6l6 6-6 6" />
					</svg>
				</span>
			</motion.button>
		</div>
	);
}
