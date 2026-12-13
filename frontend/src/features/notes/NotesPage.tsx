import { NotebookPen, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { EmptyState } from "#/components/EmptyState";
import { ErrorState } from "#/components/ErrorState";
import { AppBar, AppBarButton } from "#/components/layout/AppBar";
import { AppMenuButton } from "#/components/layout/AppMenuButton";
import { Button } from "#/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "#/components/ui/card";
import {
	useCreateNote,
	useDeleteNote,
	useNotes,
	useUpdateNote,
} from "#/hooks/queries";
import type { Note } from "#/lib/api";
import { formatDate } from "#/lib/date";
import { NoteDialog, type NoteFormValues } from "./NoteDialog";

export function NotesPage() {
	const query = useNotes();
	const createNote = useCreateNote();
	const updateNote = useUpdateNote();
	const deleteNote = useDeleteNote();

	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<Note | undefined>(undefined);

	const openCreate = () => {
		setEditing(undefined);
		setDialogOpen(true);
	};

	const openEdit = (note: Note) => {
		setEditing(note);
		setDialogOpen(true);
	};

	const submit = (values: NoteFormValues) => {
		const action = editing
			? updateNote.mutateAsync({ id: editing.id ?? "", values })
			: createNote.mutateAsync(values);
		void action
			.then(() => setDialogOpen(false))
			.catch(() => {
				// Keep the dialog open so the user can retry after the error toast.
			});
	};

	const remove = (note: Note) => void deleteNote.mutateAsync(note.id ?? "");

	return (
		<>
			<AppBar
				title="Notes"
				left={<AppMenuButton />}
				right={
					<AppBarButton aria-label="New note" onClick={openCreate}>
						<Plus />
					</AppBarButton>
				}
			/>
			<section className="mx-auto max-w-3xl space-y-3 p-4 sm:px-6 md:py-7">
				<h1 className="sr-only">Notes</h1>
				{query.isError ? (
					<ErrorState
						error={query.error}
						title="Could not load notes"
						message="We could not reach the server for your notes"
						action={
							<Button variant="outline" onClick={() => void query.refetch()}>
								Try again
							</Button>
						}
					/>
				) : query.data && query.data.length === 0 ? (
					<EmptyState
						illustration="sleeping"
						title="No notes yet"
						description="Capture your first note to get started"
						action={
							<Button onClick={openCreate}>
								<Plus data-icon="inline-start" />
								Create a note
							</Button>
						}
					/>
				) : (
					<ul className="space-y-3">
						{query.data?.map((note) => (
							<li key={note.id}>
								<Card>
									<CardHeader>
										<CardTitle className="flex items-center gap-1">
											<NotebookPen
												data-icon="inline-start"
												className="size-4 text-muted-foreground"
											/>
											<span className="truncate">{note.title}</span>
										</CardTitle>
									</CardHeader>
									<CardContent className="space-y-3">
										{note.body ? (
											<p className="line-clamp-4 text-sm whitespace-pre-wrap text-muted-foreground">
												{note.body}
											</p>
										) : null}
										<div className="flex items-center justify-between gap-2">
											<p className="text-xs text-muted-foreground">
												{note.updated_at
													? `Updated ${formatDate(note.updated_at)}`
													: null}
											</p>
											<div className="flex gap-1">
												<Button
													variant="ghost"
													size="icon-sm"
													aria-label={`Edit ${note.title}`}
													onClick={() => openEdit(note)}
												>
													<Pencil />
												</Button>
												<Button
													variant="ghost"
													size="icon-sm"
													aria-label={`Delete ${note.title}`}
													onClick={() => remove(note)}
												>
													<Trash2 />
												</Button>
											</div>
										</div>
									</CardContent>
								</Card>
							</li>
						))}
					</ul>
				)}
			</section>
			<NoteDialog
				open={dialogOpen}
				onOpenChange={setDialogOpen}
				note={editing}
				onSubmit={submit}
			/>
		</>
	);
}
