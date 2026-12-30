import {
	DndContext,
	DragOverlay,
	KeyboardSensor,
	PointerSensor,
	useDraggable,
	useSensor,
	useSensors,
	type DragStartEvent,
	type DropAnimation,
	type KeyboardCoordinateGetter,
	type Modifier,
} from "@dnd-kit/core";
import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type PointerEvent } from "react";
import { createPortal, flushSync } from "react-dom";
import { useTranslation } from "react-i18next";
import type { MessageKey } from "../../i18n";
import { IdeaCard } from "./IdeaCard";
import { cardsIn, columnCount, deal, GAP, IdeaColumns, reducedMotion } from "./IdeaColumns";
import { inOrder, type IdeaMove, type PlanningIdea } from "./usePlanning";

const SETTLE = { duration: 220, easing: "cubic-bezier(0.22, 1, 0.36, 1)" };

/** Where a card sits in the layout, whatever animation is moving it right now. */
function slot(list: HTMLElement, card: HTMLElement) {
	const box = list.getBoundingClientRect();
	return { left: box.left + card.offsetLeft, top: box.top + card.offsetTop };
}

/**
 * The index where the carried card would sit closest to the pointer. It tries
 * each place with the real heights, so what is under the pointer is what a drop
 * there shows, and it stays put while the pointer is over it.
 */
function placeUnder(list: HTMLElement, id: string, x: number, y: number) {
	const cards = cardsIn(list);
	const from = cards.findIndex((card) => card.dataset.ideaId === id);
	if (from < 0) return null;
	const box = list.getBoundingClientRect();
	const columns = columnCount(list.clientWidth);
	const width = (list.clientWidth - (columns - 1) * GAP) / columns;
	const heights = cards.map((card) => card.offsetHeight);
	const height = heights[from];
	heights.splice(from, 1);
	const away = (to: number) => {
		const { column, top } = deal([...heights.slice(0, to), height, ...heights.slice(to)], columns).slots[to];
		const dx = x - box.left - column * (width + GAP);
		const dy = y - box.top - top;
		return {
			to,
			gap: Math.hypot(Math.max(-dx, 0, dx - width), Math.max(-dy, 0, dy - height)),
			centre: Math.hypot(dx - width / 2, dy - height / 2),
		};
	};
	if (away(from).gap === 0) return from;
	return cards.map((_, to) => away(to)).sort((a, b) => a.gap - b.gap || a.centre - b.centre)[0].to;
}

/**
 * A press on a card picks it up; one in a text field, on the menu button or in
 * a dialog the card opened does not.
 */
class CardPointerSensor extends PointerSensor {
	static activators = [
		{
			eventName: "onPointerDown" as const,
			handler: ({ nativeEvent: event, currentTarget }: PointerEvent) => {
				const target = event.target as Element;
				return event.isPrimary && event.button === 0 && currentTarget.contains(target) && !target.closest("input, textarea, [aria-haspopup='menu']");
			},
		},
	];
}

// Module constants: useSensor memoizes on the options object.
const POINTER_OPTIONS = { activationConstraint: { distance: 6 } };

function SortableCard({ idea, lifted }: { idea: PlanningIdea; lifted: boolean }) {
	const { t } = useTranslation();
	const { setNodeRef, setActivatorNodeRef, listeners, attributes } = useDraggable({ id: idea.id });
	// dnd-kit renders every draggable again on each pointer move. The card itself
	// only changes with its idea, and redrawing thirty of them drops frames.
	const content = useMemo(() => <IdeaCard idea={idea} />, [idea]);
	return (
		<div
			ref={(node) => {
				setNodeRef(node);
				setActivatorNodeRef(node);
			}}
			{...listeners}
			data-idea-id={idea.id}
			role="group"
			tabIndex={0}
			aria-label={idea.title}
			aria-roledescription={t("planning.panel.order.sortable")}
			aria-describedby={attributes["aria-describedby"]}
			// The lifted card leaves its gap behind.
			className={`absolute select-none rounded-xl [&>article]:mb-0 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring ${lifted ? "opacity-0" : ""}`}
		>
			{content}
		</div>
	);
}

/** An exact picture of the card being carried, typed text included. */
function CarriedCard({ source }: { source: HTMLElement }) {
	const ref = useRef<HTMLDivElement>(null);
	useLayoutEffect(() => {
		const host = ref.current;
		const card = source.firstElementChild?.cloneNode(true) as HTMLElement | undefined;
		if (!host || !card) return;
		card.style.marginBottom = "0";
		for (const node of card.querySelectorAll("[id]")) node.removeAttribute("id");
		host.replaceChildren(card);
		if (!reducedMotion()) {
			host.animate?.(
				[
					{ transform: "scale(1)", boxShadow: "0 0 0 0 transparent" },
					{ transform: "scale(1.02)", boxShadow: "var(--shadow-flyout)" },
				],
				{ duration: 150, easing: "ease-out", fill: "forwards" },
			);
		} else host.style.boxShadow = "var(--shadow-flyout)";
	}, [source]);
	return <div ref={ref} data-drag-ghost aria-hidden="true" inert className="cursor-grabbing rounded-xl" />;
}

/** The card slides to its place and sets down as it goes. */
const DROP: DropAnimation = {
	...SETTLE,
	sideEffects: ({ active, dragOverlay }) => {
		const ghost = dragOverlay.node.querySelector<HTMLElement>("[data-drag-ghost]");
		ghost?.animate([{ transform: "scale(1)", boxShadow: "0 0 0 0 transparent" }], { ...SETTLE, fill: "forwards" });
		active.node.style.opacity = "0";
		return () => {
			active.node.style.opacity = "";
		};
	},
};

type Drag = {
	id: string;
	source: HTMLElement;
	/** The order on screen while carrying, and the one it was lifted from. */
	order: string[];
	from: string[];
	/** With the keyboard, how far the carried card sits from where it started. */
	keyboard: { x: number; y: number } | null;
	start: { left: number; top: number };
};

function moved(order: string[], id: string, to: number) {
	const next = order.filter((other) => other !== id);
	next.splice(to, 0, id);
	return next;
}

export function SortableIdeas({ ideas, visible, onMove }: { ideas: PlanningIdea[]; visible: (idea: PlanningIdea) => boolean; onMove: (move: IdeaMove) => void }) {
	const { t } = useTranslation();
	const dndId = useId();
	const listRef = useRef<HTMLDivElement>(null);
	const [drag, setDragState] = useState<Drag | null>(null);
	const [announcement, setAnnouncement] = useState("");
	// The sensors and window listeners read the drag as it is now.
	const dragRef = useRef<Drag | null>(null);
	const setDrag = (next: Drag | null) => {
		dragRef.current = next;
		setDragState(next);
	};
	const listed = ideas.filter((idea) => visible(idea) || idea.id === drag?.id);
	const shown = drag ? inOrder(listed, drag.order) : listed;
	const shownRef = useRef(shown);
	shownRef.current = shown;

	const announce = (key: MessageKey, id: string, order: string[]) => {
		const title = ideas.find((idea) => idea.id === id)?.title ?? "";
		setAnnouncement(t(key, { title, position: order.indexOf(id) + 1, total: order.length }));
	};

	/** Moves the carried card to an index of what is on screen. */
	const carryTo = (to: number) => {
		const current = dragRef.current;
		if (!current) return false;
		const order = shownRef.current.map((idea) => idea.id);
		if (to < 0 || to >= order.length || order[to] === current.id) return false;
		const next = moved(order, current.id, to);
		setDrag({ ...current, order: next });
		announce("planning.panel.order.moved", current.id, next);
		return true;
	};

	const keyboardMove: KeyboardCoordinateGetter = (event) => {
		const current = dragRef.current;
		const list = listRef.current;
		if (!current || !list || !event.code.startsWith("Arrow")) return undefined;
		event.preventDefault();
		const cards = cardsIn(list);
		const at = cards.findIndex((card) => card.dataset.ideaId === current.id);
		if (at < 0) return undefined;
		// The order reads by rows: sideways is one place, up and down a whole row.
		const row = columnCount(list.clientWidth);
		const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -row, ArrowDown: row }[event.code] ?? 0;
		const to = at + step;
		let changed = false;
		flushSync(() => (changed = carryTo(to)));
		const card = cardsIn(list).find((node) => node.dataset.ideaId === current.id);
		if (changed && card) {
			card.scrollIntoView?.({ block: "nearest" });
			const now = slot(list, card);
			setDrag({ ...dragRef.current!, keyboard: { x: now.left - current.start.left, y: now.top - current.start.top } });
		}
		// The position is set above, so dnd-kit has nothing of its own to move.
		return undefined;
	};
	const keyboardMoveRef = useRef(keyboardMove);
	keyboardMoveRef.current = keyboardMove;
	const [keyboardOptions] = useState(() => ({
		coordinateGetter: ((event, args) => keyboardMoveRef.current(event, args)) as KeyboardCoordinateGetter,
		// Space only, as in the sidebar, so Enter stays with the card's buttons.
		keyboardCodes: { start: ["Space"], cancel: ["Escape"], end: ["Space"] },
	}));
	const sensors = useSensors(useSensor(CardPointerSensor, POINTER_OPTIONS), useSensor(KeyboardSensor, keyboardOptions));

	// Pointer drags: whichever card the pointer enters gives up its place.
	const carrying = drag?.id;
	const carryRef = useRef(carryTo);
	carryRef.current = carryTo;
	useEffect(() => {
		if (!carrying || dragRef.current?.keyboard) return;
		let pointer: { x: number; y: number } | null = null;
		const follow = () => {
			const list = listRef.current;
			if (!pointer || !list) return;
			const to = placeUnder(list, carrying, pointer.x, pointer.y);
			if (to !== null) carryRef.current(to);
		};
		const track = (event: globalThis.PointerEvent) => {
			pointer = { x: event.clientX, y: event.clientY };
			follow();
		};
		window.addEventListener("pointermove", track, true);
		window.addEventListener("scroll", follow, true);
		return () => {
			window.removeEventListener("pointermove", track, true);
			window.removeEventListener("scroll", follow, true);
		};
		// eslint-disable-next-line react-hooks/exhaustive-deps -- one listener per lift
	}, [carrying]);

	const lift = ({ active, activatorEvent }: DragStartEvent) => {
		const list = listRef.current;
		const source = list && cardsIn(list).find((card) => card.dataset.ideaId === active.id);
		if (!list || !source) return;
		const id = String(active.id);
		const order = shown.map((idea) => idea.id);
		setDrag({ id, source, order, from: order, keyboard: activatorEvent.type === "keydown" ? { x: 0, y: 0 } : null, start: slot(list, source) });
		announce("planning.panel.order.lifted", id, order);
	};

	const drop = () => {
		const current = dragRef.current;
		if (!current) return;
		const order = shownRef.current.map((idea) => idea.id);
		const at = order.indexOf(current.id);
		announce("planning.panel.order.dropped", current.id, order);
		setDrag(null);
		// Deleted while carried, or set down where it was: nothing to save.
		if (at < 0 || order.length < 2 || current.from.indexOf(current.id) === at) return;
		onMove(at > 0 ? { ideaId: current.id, afterIdeaId: order[at - 1] } : { ideaId: current.id, beforeIdeaId: order[1] });
	};

	const cancel = () => {
		const current = dragRef.current;
		if (!current) return;
		announce("planning.panel.order.cancelled", current.id, current.from);
		setDrag(null);
	};

	const followKeyboard: Modifier = ({ transform }) => (drag?.keyboard ? { ...transform, ...drag.keyboard } : transform);
	const still = reducedMotion();

	return (
		<DndContext
			id={dndId}
			sensors={sensors}
			// The cards move under the pointer; dnd-kit must not scroll to chase them.
			autoScroll={{ layoutShiftCompensation: false, threshold: { x: 0, y: 0.12 } }}
			// Announced here instead: positions change without a droppable to name.
			accessibility={{
				announcements: { onDragStart: () => undefined, onDragOver: () => undefined, onDragEnd: () => undefined, onDragCancel: () => undefined },
				screenReaderInstructions: { draggable: t("planning.panel.order.instructions") },
			}}
			onDragStart={lift}
			onDragEnd={drop}
			onDragCancel={cancel}
		>
			{shown.length === 0 ? <p className="text-sm text-muted-foreground">{t("planning.panel.noMatches")}</p> : null}
			<IdeaColumns order={shown.map((idea) => idea.id)} listRef={listRef}>
				{shown.map((idea) => (
					<SortableCard key={idea.id} idea={idea} lifted={idea.id === drag?.id} />
				))}
			</IdeaColumns>
			<div aria-live="assertive" aria-atomic="true" className="sr-only">
				{announcement}
			</div>
			{createPortal(
				<DragOverlay dropAnimation={still ? null : DROP} modifiers={[followKeyboard]} transition={drag?.keyboard && !still ? "transform 220ms cubic-bezier(0.22, 1, 0.36, 1)" : undefined}>
					{drag ? (
						<div>
							<CarriedCard source={drag.source} />
						</div>
					) : null}
				</DragOverlay>,
				document.body,
			)}
		</DndContext>
	);
}
