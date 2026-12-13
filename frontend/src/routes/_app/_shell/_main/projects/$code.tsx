import { createFileRoute } from "@tanstack/react-router";
import { BoardPage } from "#/features/board/BoardPage";

export const Route = createFileRoute("/_app/_shell/_main/projects/$code")({
	component: () => {
		const { code } = Route.useParams();
		return <BoardPage code={code} />;
	},
});
