import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect } from "react";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";
import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from "#/components/ui/dialog";
import {
	Field,
	FieldError,
	FieldGroup,
	FieldLabel,
} from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Textarea } from "#/components/ui/textarea";
import type { Note } from "#/lib/api";

const noteSchema = z.object({
	title: z
		.string()
		.trim()
		.min(1, "Please enter a title")
		.max(200, "Titles are limited to 200 characters"),
	body: z.string(),
});

export type NoteFormValues = z.infer<typeof noteSchema>;

export function NoteDialog({
	open,
	onOpenChange,
	note,
	onSubmit,
}: {
	open: boolean;
	onOpenChange: (open: boolean) => void;
	/** Present when editing an existing note; absent when creating. */
	note?: Note;
	onSubmit: (values: NoteFormValues) => void;
}) {
	const form = useForm<NoteFormValues>({
		resolver: zodResolver(noteSchema),
		defaultValues: { title: "", body: "" },
	});

	useEffect(() => {
		if (!open) return;
		form.reset(
			note
				? { title: note.title, body: note.body ?? "" }
				: { title: "", body: "" },
		);
	}, [note, open, form.reset]);

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent>
				<DialogHeader>
					<DialogTitle>{note ? "Edit note" : "New note"}</DialogTitle>
					<DialogDescription>
						{note ? "Update this note." : "Capture a new note."}
					</DialogDescription>
				</DialogHeader>
				<form
					onSubmit={form.handleSubmit(onSubmit)}
					noValidate
					className="space-y-4"
				>
					<FieldGroup>
						<Controller
							name="title"
							control={form.control}
							render={({ field, fieldState }) => (
								<Field data-invalid={fieldState.invalid}>
									<FieldLabel htmlFor="note-title">Title</FieldLabel>
									<Input
										{...field}
										id="note-title"
										aria-invalid={fieldState.invalid}
										aria-describedby={
											fieldState.invalid ? "note-title-error" : undefined
										}
									/>
									{fieldState.invalid && (
										<FieldError
											id="note-title-error"
											errors={[fieldState.error]}
										/>
									)}
								</Field>
							)}
						/>
						<Controller
							name="body"
							control={form.control}
							render={({ field }) => (
								<Field>
									<FieldLabel htmlFor="note-body">Body</FieldLabel>
									<Textarea {...field} id="note-body" rows={6} />
								</Field>
							)}
						/>
					</FieldGroup>
					<DialogFooter>
						<Button
							variant="outline"
							nativeButton={false}
							onClick={() => onOpenChange(false)}
						>
							Cancel
						</Button>
						<Button type="submit" disabled={form.formState.isSubmitting}>
							{note ? "Save changes" : "Create note"}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	);
}
