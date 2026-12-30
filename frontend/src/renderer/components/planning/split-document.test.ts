import { describe, expect, it } from "vitest";
import { splitDocument } from "./split-document";

describe("splitDocument", () => {
	it("cuts out the pending section the daemon put before the closing one", () => {
		const body = "# Idea\n\n## Por qué\n\nÑandú.\n\n## Cómo se sabrá\n\n- Sí";
		const document = "# Idea\n\n## Por qué\n\nÑandú.\n\n## Falta decidir\n\n- ¿Borrar?\n\n## Cómo se sabrá\n\n- Sí\n";
		expect(splitDocument(body, document)).toEqual({
			before: "# Idea\n\n## Por qué\n\nÑandú.\n\n",
			heading: "## Falta decidir",
			after: "## Cómo se sabrá\n\n- Sí",
		});
	});

	it("takes the section at the end when the body has no closing one", () => {
		expect(splitDocument("Hola\n", "Hola\n\n## Still to decide\n\n- A?\n")).toEqual({
			before: "Hola",
			heading: "## Still to decide",
			after: "",
		});
	});

	it("is the whole body when nothing is pending", () => {
		expect(splitDocument("## A\n\n## B\n", "## A\n\n## B\n")).toEqual({ before: "## A\n\n## B\n", heading: "", after: "" });
	});

	it("handles a document that is only questions", () => {
		expect(splitDocument("", "## Falta decidir\n\n- A\n")).toEqual({ before: "", heading: "## Falta decidir", after: "" });
	});
});
