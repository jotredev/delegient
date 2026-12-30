import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Plus, X } from "@/components/app-icons";
import { apiErrorMessage } from "../../lib/api-client";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import {
	useAddPlanningQuestion,
	useAnswerPlanningQuestion,
	useDeletePlanningQuestion,
	type PlanningIdeaDetail,
} from "./usePlanning";

/** One line of text sent with Enter; it stays written if the daemon refuses it. */
function TextLine({ label, pending, onSubmit, autoFocus }: { label: string; pending: boolean; onSubmit: (text: string) => Promise<unknown>; autoFocus?: boolean }) {
	const [text, setText] = useState("");
	const submit = (event: FormEvent) => {
		event.preventDefault();
		const value = text.trim();
		if (!value || pending) return;
		void onSubmit(value).then(() => setText(""), () => undefined);
	};
	return (
		<form onSubmit={submit} className="min-w-0 flex-1">
			<Input aria-label={label} placeholder={label} value={text} autoFocus={autoFocus} onChange={(event) => setText(event.target.value)} />
		</form>
	);
}

/** The pending questions of an idea: answered, removed or added, never typed over as text. */
export function PendingQuestions({ idea }: { idea: PlanningIdeaDetail }) {
	const { t } = useTranslation();
	const answer = useAnswerPlanningQuestion(idea.id);
	const remove = useDeletePlanningQuestion(idea.id);
	const add = useAddPlanningQuestion(idea.id);
	const [adding, setAdding] = useState(false);
	const pending = idea.questions.filter((question) => !question.answeredAt);
	const failure = answer.error ?? remove.error ?? add.error;
	return (
		<div className="flex flex-col gap-4">
			{pending.length > 0 ? (
				<ul className="flex flex-col gap-4">
					{pending.map((question) => (
						<li key={question.id} className="flex flex-col gap-2">
							<div className="flex items-start gap-2">
								<p className="min-w-0 flex-1 text-base text-foreground">{question.text}</p>
								<Button type="button" variant="quiet" size="icon-sm" aria-label={t("planning.chat.removeQuestion")} disabled={remove.isPending} onClick={() => remove.mutate(question.id)}>
									<X aria-hidden="true" />
								</Button>
							</div>
							<div className="flex flex-wrap items-center gap-2">
								{question.options.map((option) => (
									<Button key={option} type="button" variant="outline" size="sm" disabled={answer.isPending} onClick={() => answer.mutate({ questionId: question.id, answer: option })}>
										{option}
									</Button>
								))}
								<TextLine label={t("planning.chat.answerPlaceholder")} pending={answer.isPending} onSubmit={(value) => answer.mutateAsync({ questionId: question.id, answer: value })} />
							</div>
						</li>
					))}
				</ul>
			) : null}
			{adding ? (
				<TextLine label={t("planning.chat.newQuestion")} pending={add.isPending} autoFocus onSubmit={async (text) => {
					await add.mutateAsync({ text });
					setAdding(false);
				}} />
			) : (
				<Button type="button" variant="quiet" size="sm" className="self-start text-muted-foreground" onClick={() => setAdding(true)}>
					<Plus aria-hidden="true" />
					{t("planning.chat.addQuestion")}
				</Button>
			)}
			{failure ? <p role="alert" className="text-sm text-destructive">{t("planning.chat.questionFailed")}: {apiErrorMessage(failure)}</p> : null}
		</div>
	);
}
