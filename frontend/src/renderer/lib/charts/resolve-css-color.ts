const RGB = /^rgba?\(/i;

/** Draws one pixel of `color` and reads it back, so any CSS colour syntax the canvas understands becomes `rgb()`/`rgba()`. */
function rasterize(color: string): string {
	const canvas = document.createElement("canvas");
	canvas.width = 1;
	canvas.height = 1;
	const context = canvas.getContext("2d", { willReadFrequently: true });
	if (!context || typeof context.getImageData !== "function") return color;
	context.fillStyle = color;
	context.fillRect(0, 0, 1, 1);
	const [r = 0, g = 0, b = 0, a = 255] = context.getImageData(0, 0, 1, 1).data;
	return a === 255 ? `rgb(${r}, ${g}, ${b})` : `rgba(${r}, ${g}, ${b}, ${Number((a / 255).toFixed(3))})`;
}

/**
 * Turns a CSS colour expression (`var(--token)`, `color-mix(...)`, `oklch(...)`) into a concrete `rgb()`/`rgba()` string.
 * A canvas does not know CSS variables, and a computed style can answer `color(srgb ...)` or `oklch(...)`, which
 * zrender cannot parse; so the value is resolved by a probe element first and rasterized when it is not already RGB.
 * `scope` is where the probe sits, so tokens defined on a subtree (such as the workflow map's `--sb-*`) resolve.
 */
export function resolveCssColor(value: string, scope: Element = document.documentElement): string {
	const probe = document.createElement("span");
	probe.style.color = value;
	probe.style.display = "none";
	scope.appendChild(probe);
	const computed = getComputedStyle(probe).color;
	probe.remove();
	const source = computed || value;
	return RGB.test(source) ? source : rasterize(source);
}
