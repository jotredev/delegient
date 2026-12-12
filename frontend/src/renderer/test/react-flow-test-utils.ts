/**
 * jsdom has no layout engine, so React Flow cannot measure nodes or read SVG
 * geometry. These stubs give it fixed answers. Idempotent; call from a test
 * file or a `beforeEach`.
 */
let installed = false;

export const MOCK_NODE_WIDTH = 226;
export const MOCK_NODE_HEIGHT = 120;

export function installReactFlowDomMocks(): void {
	if (installed) return;
	installed = true;

	if (typeof globalThis.DOMMatrixReadOnly === "undefined") {
		class DOMMatrixReadOnlyStub {
			m22: number;
			constructor(transform?: string) {
				const scale = transform?.match(/scale\(([\d.]+)\)/)?.[1];
				this.m22 = scale ? Number(scale) : 1;
			}
		}
		Object.defineProperty(globalThis, "DOMMatrixReadOnly", {
			configurable: true,
			writable: true,
			value: DOMMatrixReadOnlyStub,
		});
	}

	Object.defineProperties(HTMLElement.prototype, {
		offsetWidth: { configurable: true, get: () => MOCK_NODE_WIDTH },
		offsetHeight: { configurable: true, get: () => MOCK_NODE_HEIGHT },
	});

	(SVGElement.prototype as unknown as { getBBox: () => DOMRect }).getBBox = () =>
		({ x: 0, y: 0, width: 0, height: 0 }) as DOMRect;

	Element.prototype.animate = (() => ({ cancel() {}, pause() {} })) as unknown as typeof Element.prototype.animate;

	// jsdom has no SVGPathElement; SVGElement.prototype covers every path element.
	const path = SVGElement.prototype as unknown as {
		getTotalLength: () => number;
		getPointAtLength: (length: number) => { x: number; y: number };
	};
	path.getTotalLength = () => 100;
	path.getPointAtLength = (length: number) => ({ x: length, y: 0 });
}
