import { Component, createRef, type ReactNode, type RefObject } from "react";

/** The narrowest a column gets (15rem) and the space between cards. */
const MIN_COLUMN = 240;
export const GAP = 12;
const SETTLE = { duration: 220, easing: "cubic-bezier(0.22, 1, 0.36, 1)" };

export const reducedMotion = () => window.matchMedia?.("(prefers-reduced-motion: reduce)").matches === true;

export const cardsIn = (list: HTMLElement) => [...list.querySelectorAll<HTMLElement>(":scope > [data-idea-id]")];

export const columnCount = (width: number) => Math.max(1, Math.floor((width + GAP) / (MIN_COLUMN + GAP)));

/**
 * Cards are dealt to the columns in turn, so the order reads by rows and a
 * card's column depends only on its place, never on anyone's height.
 */
export function deal(heights: number[], columns: number) {
	const feet = Array.from({ length: columns }, () => 0);
	const slots = heights.map((height, index) => {
		const column = index % columns;
		const top = feet[column];
		feet[column] += height + GAP;
		return { column, top };
	});
	return { slots, height: Math.max(0, Math.max(...feet) - GAP) };
}

/**
 * Puts each card where the deal says. The cards stay one flat list in the DOM,
 * so reading, tabbing and announcing all follow the order. Widths are CSS, so
 * a card already has its height when it is measured.
 */
function place(list: HTMLElement) {
	const columns = columnCount(list.clientWidth);
	const cards = cardsIn(list);
	const width = `(100% - ${(columns - 1) * GAP}px) / ${columns}`;
	for (const card of cards) card.style.width = `calc(${width})`;
	const { slots, height } = deal(cards.map((card) => card.offsetHeight), columns);
	cards.forEach((card, index) => {
		const { column, top } = slots[index];
		card.style.left = `calc((${width} + ${GAP}px) * ${column})`;
		card.style.top = `${top}px`;
	});
	list.style.height = `${height}px`;
}

type Rects = Map<string, DOMRect>;
type Props = { order: string[]; listRef?: RefObject<HTMLDivElement | null>; children: ReactNode };

/**
 * The wall of cards. When the same cards change order each one glides from
 * where it was on screen, even halfway through an earlier glide. It reads the
 * screen right before React moves the nodes, which only a class can do.
 */
export class IdeaColumns extends Component<Props> {
	private readonly own = createRef<HTMLDivElement>();
	private observer: ResizeObserver | null = null;
	private columns = 0;
	private frame = 0;

	private get list() {
		return (this.props.listRef ?? this.own).current;
	}

	private layout = () => {
		const list = this.list;
		if (!list) return;
		place(list);
		this.columns = columnCount(list.clientWidth);
		// Observing a node twice does nothing, so new cards are picked up here.
		for (const card of cardsIn(list)) this.observer?.observe(card);
	};

	componentDidMount() {
		if (typeof ResizeObserver !== "undefined") {
			this.observer = new ResizeObserver(() => {
				const list = this.list;
				if (!list) return;
				// A new column count resizes the observed cards, which the observer
				// may only do on the next frame.
				if (columnCount(list.clientWidth) !== this.columns) {
					cancelAnimationFrame(this.frame);
					this.frame = requestAnimationFrame(this.layout);
				} else this.layout();
			});
		}
		this.layout();
		// The sentinel changes size with the wall's width and never with its height.
		const sentinel = this.list?.lastElementChild;
		if (sentinel) this.observer?.observe(sentinel);
	}

	componentWillUnmount() {
		cancelAnimationFrame(this.frame);
		this.observer?.disconnect();
	}

	getSnapshotBeforeUpdate(previous: Props): Rects | null {
		const { order } = this.props;
		const list = this.list;
		if (!list || reducedMotion() || previous.order.join() === order.join()) return null;
		// Only a reorder moves; a filter or a new idea just changes what is there.
		if (previous.order.length !== order.length || !order.every((id) => previous.order.includes(id))) return null;
		return new Map(cardsIn(list).map((card) => [card.dataset.ideaId!, card.getBoundingClientRect()]));
	}

	componentDidUpdate(_props: unknown, _state: unknown, before: Rects | null) {
		this.layout();
		const list = this.list;
		if (!before || !list) return;
		for (const card of cardsIn(list)) {
			const was = before.get(card.dataset.ideaId!);
			if (!was || !card.animate) continue;
			for (const animation of card.getAnimations?.() ?? []) animation.cancel();
			const now = card.getBoundingClientRect();
			// A card can cross thousands of pixels from one column's foot to another's
			// head. It enters and leaves at the edge of the window instead, so the
			// glide shows for its whole length.
			const near = (top: number) => Math.min(Math.max(top, -now.height), window.innerHeight);
			const x = was.left - now.left;
			const from = near(was.top) - now.top;
			const to = near(now.top) - now.top;
			if (x || from !== to) card.animate([{ transform: `translate(${x}px, ${from}px)` }, { transform: `translate(0px, ${to}px)` }], SETTLE);
		}
	}

	render() {
		return (
			<div ref={this.props.listRef ?? this.own} className="relative">
				{this.props.children}
				<div aria-hidden="true" className="h-0 w-full" />
			</div>
		);
	}
}
