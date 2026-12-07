import { defaultRangeExtractor, measureElement, observeElementRect, useVirtualizer } from "@tanstack/react-virtual";
import { useCallback, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode, type UIEventHandler } from "react";

const ESTIMATED_CARD_HEIGHT = 84;
const INITIAL_VIEWPORT = { width: 0, height: 420 };
const ROW_SELECTOR = "[data-notification-row]";

export type NotificationHistoryPosition = {
	"aria-posinset": number;
	"aria-setsize": number;
	tabIndex: -1;
};

function tabStops(row: HTMLElement): HTMLElement[] {
	return Array.from(row.querySelectorAll<HTMLElement>('button:enabled, a[href], [tabindex="0"]'))
		.filter((element) => element.tabIndex >= 0);
}

export function NotificationHistory({ keys, renderRow, busy, onScroll, children }: {
	keys: string[];
	renderRow: (index: number, position: NotificationHistoryPosition) => ReactNode;
	busy: boolean;
	onScroll: UIEventHandler<HTMLDivElement>;
	children: ReactNode;
}) {
	const listRef = useRef<HTMLDivElement>(null);
	const [focusedKey, setFocusedKey] = useState<string>();
	const previousKeys = useRef(keys);
	const pendingFocus = useRef<{ key: string; last: boolean } | undefined>(undefined);
	const readingAnchor = useRef<{ key: string; offset: number } | undefined>(undefined);
	const anchorClamped = useRef(false);
	const indexes = useMemo(() => new Map(keys.map((key, index) => [key, index])), [keys]);
	const focusedIndex = focusedKey === undefined ? undefined : indexes.get(focusedKey);
	const getItemKey = useCallback((index: number) => keys[index]!, [keys]);
	const virtualizer = useVirtualizer({
		useFlushSync: false,
		count: keys.length,
		getScrollElement: () => listRef.current,
		getItemKey,
		estimateSize: () => ESTIMATED_CARD_HEIGHT,
		initialRect: INITIAL_VIEWPORT,
		observeElementRect: (instance, callback) => observeElementRect(instance, (rect) =>
			callback(rect.height ? rect : INITIAL_VIEWPORT)),
		measureElement: (element, entry, instance) =>
			measureElement(element, entry, instance) || ESTIMATED_CARD_HEIGHT,
		gap: 6,
		overscan: 3,
		// Preserve the reading position by key as the merged history grows in
		// either direction. At the top, keep new notifications visible.
		anchorTo: (listRef.current?.scrollTop ?? 0) > 0 ? "end" : "start",
		scrollEndThreshold: -1,
		rangeExtractor: (range) => {
			const visible = defaultRangeExtractor(range);
			if (focusedIndex === undefined || visible.includes(focusedIndex)) return visible;
			return [...visible, focusedIndex].sort((a, b) => a - b);
		},
	});
	const virtualItems = virtualizer.getVirtualItems();

	const renderedRow = (index: number | undefined) =>
		index === undefined ? null : listRef.current?.querySelector<HTMLElement>(`${ROW_SELECTOR}[data-index="${index}"]`);

	const focusRenderedRow = () => {
		const requested = pendingFocus.current;
		if (!requested) return;
		const row = renderedRow(indexes.get(requested.key));
		if (!row) return;
		pendingFocus.current = undefined;
		const stops = tabStops(row);
		const control = requested.last ? stops.at(-1) : stops[0];
		(control ?? row.querySelector<HTMLElement>('[role="listitem"]'))?.focus({ preventScroll: true });
	};

	const focusRow = (index: number, last: boolean) => {
		const key = keys[index];
		if (key === undefined) return;
		anchorClamped.current = false;
		pendingFocus.current = { key, last };
		setFocusedKey(key);
		virtualizer.scrollToIndex(index, { align: "auto" });
		focusRenderedRow();
	};

	const captureReadingPosition = () => {
		const list = listRef.current;
		// A live refresh can replace the last card while an older page is
		// loading. Keep the old reading position until there is room for it.
		if (anchorClamped.current && list && list.scrollHeight - list.clientHeight - list.scrollTop <= 1) return;
		anchorClamped.current = false;
		const item = list && list.scrollTop > 0 ? virtualizer.getVirtualItemForOffset(list.scrollTop) : undefined;
		readingAnchor.current = undefined;
		if (!list || !item) return;
		const rowRect = renderedRow(item.index)?.getBoundingClientRect();
		const offset = rowRect?.height
			? list.getBoundingClientRect().top - rowRect.top
			: list.scrollTop - item.start;
		readingAnchor.current = { key: String(item.key), offset };
	};

	useLayoutEffect(() => {
		const before = previousKeys.current;
		previousKeys.current = keys;
		const list = listRef.current;
		// Resolve the reading anchor after newly mounted cards have been
		// measured. This also covers replacements between unchanged edge keys.
		const anchor = readingAnchor.current;
		const index = anchor && (before !== keys || anchorClamped.current) ? indexes.get(anchor.key) : undefined;
		if (anchor && index !== undefined && list) {
			virtualizer.getTotalSize();
			const item = virtualizer.measurementsCache[index];
			if (item) {
				const target = item.start + anchor.offset;
				if (Math.abs(target - list.scrollTop) > 1) list.scrollTop = target;
				anchorClamped.current = target - list.scrollTop > 1;
			}
		} else {
			anchorClamped.current = false;
		}
		captureReadingPosition();
		if (focusedKey !== undefined && focusedIndex === undefined && list && list.ownerDocument.activeElement === list.ownerDocument.body) {
			// An optimistic clear can remove the currently focused button.
			focusRow(Math.min(before.indexOf(focusedKey), keys.length - 1), false);
		}
		focusRenderedRow();
	});

	const handleTab = (event: KeyboardEvent<HTMLDivElement>) => {
		if (event.key !== "Tab" || event.altKey || event.ctrlKey || event.metaKey) return;
		const target = event.target as HTMLElement;
		const row = target.closest<HTMLElement>(ROW_SELECTOR);
		if (!row) return;
		const stops = tabStops(row);
		const boundary = event.shiftKey ? stops[0] : stops.at(-1);
		if (target !== boundary && target.getAttribute("role") !== "listitem") return;

		const nextIndex = Number(row.dataset.index) + (event.shiftKey ? -1 : 1);
		if (nextIndex < 0 || nextIndex >= keys.length) return;
		event.preventDefault();
		focusRow(nextIndex, event.shiftKey);
	};

	return (
		<div
			ref={listRef}
			aria-busy={busy}
			className="board-scrollbar flex min-h-0 max-h-notification-max-height flex-col gap-1.5 overflow-x-hidden overflow-y-auto overscroll-contain px-2 pb-2 [overflow-anchor:none]"
			onScroll={(event) => {
				captureReadingPosition();
				onScroll(event);
			}}
			onKeyDownCapture={handleTab}
			onFocusCapture={(event) => {
				const row = (event.target as HTMLElement).closest<HTMLElement>(ROW_SELECTOR);
				setFocusedKey(row ? keys[Number(row.dataset.index)] : undefined);
			}}
			onBlurCapture={(event) => {
				if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) {
					pendingFocus.current = undefined;
					setFocusedKey(undefined);
				}
			}}
			role="list"
		>
			<div role="presentation" className="relative shrink-0" style={{ height: virtualizer.getTotalSize() }}>
				{virtualItems.map((item) => (
					<div
						key={item.key}
						ref={virtualizer.measureElement}
						data-index={item.index}
						data-notification-row=""
						role="presentation"
						className="absolute inset-x-0 top-0"
						style={{ transform: `translateY(${item.start}px)` }}
					>
						{renderRow(item.index, { "aria-posinset": item.index + 1, "aria-setsize": keys.length, tabIndex: -1 })}
					</div>
				))}
			</div>
			{children}
		</div>
	);
}
