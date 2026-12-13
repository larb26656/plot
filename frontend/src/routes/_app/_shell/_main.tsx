import { createFileRoute, Outlet } from "@tanstack/react-router";
import { MobileNavigation } from "#/components/layout/MobileNavigation";

// Dock for the mobile Notes destination.
// The desktop sidebar and the <main> column live on `_shell`. This route is pathless.
export const Route = createFileRoute("/_app/_shell/_main")({
	component: DockLayout,
});

function DockLayout() {
	return (
		<>
			<div className="pb-[calc(6rem+env(safe-area-inset-bottom,0px))] md:pb-0">
				<Outlet />
			</div>
			<MobileNavigation />
		</>
	);
}
