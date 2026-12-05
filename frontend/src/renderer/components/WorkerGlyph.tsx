export const SLEEPING_EYE_TRANSFORM = "scale(1 0.12)";

export function WorkerGlyph({ size }: { size: "small" | "large" }) {
	if (size === "large") {
		return (
			<svg width="80" height="72" viewBox="0 0 80 72" fill="none" aria-hidden="true">
				<g className="bes-sbody">
					<line x1="40" y1="2" x2="40" y2="10" stroke="var(--bes-wk)" strokeWidth="3" strokeLinecap="round" />
					<rect x="10" y="10" width="60" height="46" rx="16" fill="var(--bes-wbody-fill)" stroke="var(--bes-wk)" strokeWidth="3" />
					<g className="bes-seyes">
						<g transform="translate(30 32)">
							<circle className="bes-eye" r="5" fill="var(--bes-weye-fill)" transform={SLEEPING_EYE_TRANSFORM} />
						</g>
						<g transform="translate(50 32)">
							<circle className="bes-eye" r="5" fill="var(--bes-weye-fill)" transform={SLEEPING_EYE_TRANSFORM} />
						</g>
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
			<g transform="translate(20 21)">
				<circle className="bes-eye" r="3.5" fill="var(--bes-weye-fill)" transform={SLEEPING_EYE_TRANSFORM} />
			</g>
			<g transform="translate(34 21)">
				<circle className="bes-eye" r="3.5" fill="var(--bes-weye-fill)" transform={SLEEPING_EYE_TRANSFORM} />
			</g>
			<path d="M22 30 q5 3 10 0" stroke="var(--bes-wk)" strokeWidth="2" strokeLinecap="round" />
		</svg>
	);
}
