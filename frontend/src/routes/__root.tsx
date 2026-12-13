import { createRootRoute, Link, Outlet } from "@tanstack/react-router";

import { EmptyState } from "#/components/EmptyState";
import { ErrorState } from "#/components/ErrorState";
import { Button } from "#/components/ui/button";

import "../styles.css";

export const Route = createRootRoute({
	component: RootComponent,
	notFoundComponent: NotFound,
	errorComponent: GlobalError,
});

function RootComponent() {
	return <Outlet />;
}

function NotFound() {
	return (
		<main className="bg-background text-foreground">
			<EmptyState
				size="screen"
				imageSrc="/empty-states/confused.png"
				imageAlt="Curious mascot"
				title="Page not found"
				description="The page you are looking for may have been moved or deleted"
				action={
					<Link to="/" className="text-primary underline underline-offset-4">
						Back to notes
					</Link>
				}
			/>
		</main>
	);
}

function GlobalError({ error, reset }: { error: unknown; reset: () => void }) {
	return (
		<main className="bg-background text-foreground">
			<ErrorState
				size="screen"
				error={error instanceof Error ? error : String(error)}
				title="Unexpected error"
				message="We could not display this page. Try again or return to your notes"
				action={
					<div className="flex flex-wrap justify-center gap-3">
						<Button onClick={reset}>Try again</Button>
						<Button
							variant="outline"
							nativeButton={false}
							render={<Link to="/" />}
						>
							Back to notes
						</Button>
					</div>
				}
			/>
		</main>
	);
}
