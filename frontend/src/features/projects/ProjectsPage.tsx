import { Link } from "@tanstack/react-router";
import { FolderKanban, Plus } from "lucide-react";
import { useState } from "react";
import { EmptyState } from "#/components/EmptyState";
import { ErrorState } from "#/components/ErrorState";
import { AppBar, AppBarButton } from "#/components/layout/AppBar";
import { AppMenuButton } from "#/components/layout/AppMenuButton";
import { Button } from "#/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "#/components/ui/card";
import { useCreateProject, useProjects } from "#/hooks/queries";
import type { Project } from "#/lib/api";
import { formatDate } from "#/lib/date";
import { ProjectDialog, type ProjectFormValues } from "./ProjectDialog";

export function ProjectsPage() {
	const query = useProjects();
	const createProject = useCreateProject();
	const [dialogOpen, setDialogOpen] = useState(false);

	const submit = (values: ProjectFormValues) => {
		createProject
			.mutateAsync({ code: values.code, name: values.name })
			.then(() => setDialogOpen(false))
			.catch(() => {
				// Keep the dialog open so the user can retry after the error toast.
			});
	};

	return (
		<>
			<AppBar
				title="Projects"
				left={<AppMenuButton />}
				right={
					<AppBarButton
						aria-label="New project"
						onClick={() => setDialogOpen(true)}
					>
						<Plus />
					</AppBarButton>
				}
			/>
			<section className="mx-auto max-w-3xl space-y-3 p-4 sm:px-6 md:py-7">
				<h1 className="sr-only">Projects</h1>
				<div className="flex justify-end">
					<Button onClick={() => setDialogOpen(true)}>
						<Plus data-icon="inline-start" />
						New project
					</Button>
				</div>
				{query.isError ? (
					<ErrorState
						error={query.error}
						title="Could not load projects"
						message="We could not reach the server for your projects"
						action={
							<Button variant="outline" onClick={() => void query.refetch()}>
								Try again
							</Button>
						}
					/>
				) : query.data && query.data.length === 0 ? (
					<EmptyState
						illustration="sleeping"
						title="No projects yet"
						description="Create your first project to start a board"
						action={
							<Button onClick={() => setDialogOpen(true)}>
								<Plus data-icon="inline-start" />
								New project
							</Button>
						}
					/>
				) : (
					<ul className="space-y-3">
						{query.data?.map((project) => (
							<li key={project.id}>
								<ProjectRow project={project} />
							</li>
						))}
					</ul>
				)}
			</section>
			<ProjectDialog
				open={dialogOpen}
				onOpenChange={setDialogOpen}
				onSubmit={submit}
			/>
		</>
	);
}

function ProjectRow({ project }: { project: Project }) {
	return (
		<Card>
			<CardHeader>
				<CardTitle className="flex items-center gap-2">
					<FolderKanban
						data-icon="inline-start"
						className="size-4 text-muted-foreground"
					/>
					<Link
						to="/projects/$code"
						params={{ code: project.code ?? "" }}
						className="truncate hover:underline"
					>
						<span className="font-mono text-base font-semibold">
							{project.code ?? ""}
						</span>
						<span className="text-muted-foreground"> — {project.name}</span>
					</Link>
				</CardTitle>
			</CardHeader>
			<CardContent>
				<p className="text-xs text-muted-foreground">
					Created {project.created_at ? formatDate(project.created_at) : ""}
				</p>
			</CardContent>
		</Card>
	);
}
