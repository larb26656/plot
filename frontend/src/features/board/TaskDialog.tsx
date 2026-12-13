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
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Textarea } from "#/components/ui/textarea";

const STATUS_OPTIONS = [
	"BACKLOG",
	"TODO",
	"IN_PROGRESS",
	"NEEDS_REVIEW",
	"DONE",
	"NEEDS_INFO",
	"WONTFIX",
] as const;

const taskSchema = z.object({
	title: z
		.string()
		.trim()
		.min(1, "Please enter a title")
		.max(200, "Titles are limited to 200 characters"),
	description: z.string(),
	target: z.enum(["HUMAN", "AGENT"]),
	parent: z.string(),
});

export type TaskFormValues = z.infer<typeof taskSchema>;

export function TaskDialog({
	open,
	onOpenChange,
	projectCode,
	parentOptions,
	defaultParent = "",
	onSubmit,
}: {
	open: boolean;
	onOpenChange: (open: boolean) => void;
	projectCode: string;
	parentOptions: Array<{ identifier: string; title: string }>;
	defaultParent?: string;
	onSubmit: (values: TaskFormValues) => void;
}) {
	const form = useForm<TaskFormValues>({
		resolver: zodResolver(taskSchema),
		defaultValues: { title: "", description: "", target: "HUMAN", parent: "" },
	});

	useEffect(() => {
		if (!open) return;
		form.reset({
			title: "",
			description: "",
			target: "HUMAN",
			parent: defaultParent,
		});
	}, [open, form.reset, defaultParent]);

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent>
				<DialogHeader>
					<DialogTitle>New task in {projectCode}</DialogTitle>
					<DialogDescription>
						Created with the defaults BACKLOG / HUMAN / not ready.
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
									<FieldLabel htmlFor="task-title">Title</FieldLabel>
									<Input
										{...field}
										id="task-title"
										aria-invalid={fieldState.invalid}
										aria-describedby={
											fieldState.invalid ? "task-title-error" : undefined
										}
									/>
									{fieldState.invalid && (
										<FieldError
											id="task-title-error"
											errors={[fieldState.error]}
										/>
									)}
								</Field>
							)}
						/>
						<Controller
							name="description"
							control={form.control}
							render={({ field }) => (
								<Field>
									<FieldLabel htmlFor="task-description">
										Description
									</FieldLabel>
									<Textarea
										{...field}
										id="task-description"
										rows={5}
										placeholder="Markdown supported"
									/>
								</Field>
							)}
						/>
						<div className="grid grid-cols-2 gap-3">
							<Controller
								name="target"
								control={form.control}
								render={({ field }) => (
									<Field>
										<FieldLabel>Target</FieldLabel>
										<Select value={field.value} onValueChange={field.onChange}>
											<SelectTrigger aria-label="Execution target">
												<SelectValue />
											</SelectTrigger>
											<SelectContent>
												<SelectItem value="HUMAN">HUMAN</SelectItem>
												<SelectItem value="AGENT">AGENT</SelectItem>
											</SelectContent>
										</Select>
									</Field>
								)}
							/>
							<Controller
								name="parent"
								control={form.control}
								render={({ field }) => (
									<Field>
										<FieldLabel>Parent</FieldLabel>
										<Select value={field.value} onValueChange={field.onChange}>
											<SelectTrigger aria-label="Parent task">
												<SelectValue placeholder="Top-level" />
											</SelectTrigger>
											<SelectContent>
												<SelectItem value="none">Top-level</SelectItem>
												{parentOptions.map((option) => (
													<SelectItem
														key={option.identifier}
														value={option.identifier}
													>
														{option.identifier} — {option.title}
													</SelectItem>
												))}
											</SelectContent>
										</Select>
									</Field>
								)}
							/>
						</div>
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
							Create task
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	);
}

export { STATUS_OPTIONS };
