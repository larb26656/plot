import { createFileRoute } from "@tanstack/react-router";
import { ProjectsPage } from "#/features/projects/ProjectsPage";

export const Route = createFileRoute("/_app/_shell/_main/projects/")({
	component: ProjectsPage,
});
