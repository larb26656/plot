import { createFileRoute, Navigate } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/_shell/_main/")({
	component: () => <Navigate to="/projects" />,
});
