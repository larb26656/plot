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

const projectSchema = z.object({
	code: z
		.string()
		.trim()
		.min(2, "Codes need at least 2 characters")
		.max(16, "Codes are limited to 16 characters")
		.regex(/^[A-Z][A-Z0-9]*$/, "Use uppercase letters and digits, e.g. PLOT"),
	name: z.string().trim().min(1, "Please enter a name"),
});

export type ProjectFormValues = z.infer<typeof projectSchema>;

export function ProjectDialog({
	open,
	onOpenChange,
	onSubmit,
}: {
	open: boolean;
	onOpenChange: (open: boolean) => void;
	onSubmit: (values: ProjectFormValues) => void;
}) {
	const form = useForm<ProjectFormValues>({
		resolver: zodResolver(projectSchema),
		defaultValues: { code: "", name: "" },
	});

	useEffect(() => {
		if (!open) return;
		form.reset({ code: "", name: "" });
	}, [open, form.reset]);

	// The code is set once: once submission starts it cannot change.
	const codeLocked = form.formState.isSubmitting;

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent>
				<DialogHeader>
					<DialogTitle>New project</DialogTitle>
					<DialogDescription>
						The code prefixes every task identifier and is set once.
					</DialogDescription>
				</DialogHeader>
				<form
					onSubmit={form.handleSubmit(onSubmit)}
					noValidate
					className="space-y-4"
				>
					<FieldGroup>
						<Controller
							name="code"
							control={form.control}
							render={({ field, fieldState }) => (
								<Field data-invalid={fieldState.invalid}>
									<FieldLabel htmlFor="project-code">Code</FieldLabel>
									<Input
										{...field}
										id="project-code"
										disabled={codeLocked}
										aria-invalid={fieldState.invalid}
										aria-describedby={
											fieldState.invalid ? "project-code-error" : undefined
										}
									/>
									{fieldState.invalid && (
										<FieldError
											id="project-code-error"
											errors={[fieldState.error]}
										/>
									)}
								</Field>
							)}
						/>
						<Controller
							name="name"
							control={form.control}
							render={({ field, fieldState }) => (
								<Field data-invalid={fieldState.invalid}>
									<FieldLabel htmlFor="project-name">Name</FieldLabel>
									<Input
										{...field}
										id="project-name"
										aria-invalid={fieldState.invalid}
										aria-describedby={
											fieldState.invalid ? "project-name-error" : undefined
										}
									/>
									{fieldState.invalid && (
										<FieldError
											id="project-name-error"
											errors={[fieldState.error]}
										/>
									)}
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
							Create project
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	);
}
