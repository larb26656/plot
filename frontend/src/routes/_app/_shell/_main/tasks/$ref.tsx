import { createFileRoute } from "@tanstack/react-router";
import { TaskDetailView } from "#/features/tasks/TaskDetailView";

export const Route = createFileRoute("/_app/_shell/_main/tasks/$ref")({
	component: () => {
		const { ref } = Route.useParams();
		return <TaskDetailView taskRef={ref} />;
	},
});
