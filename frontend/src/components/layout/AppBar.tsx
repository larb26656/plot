import { Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { Button } from "#/components/ui/button";
import { cn } from "#/lib/utils";

export function AppBarButton(props: ComponentProps<typeof Button>) {
	return <Button variant="ghost" size="icon" {...props} />;
}

export function AppBarBackButton({ to }: { to: string }) {
	return (
		<AppBarButton
			nativeButton={false}
			render={<Link to={to} />}
			aria-label="Go back"
		>
			<ArrowLeft />
		</AppBarButton>
	);
}

export function AppBar({
	title,
	left,
	right,
	persistent = false,
	className,
}: {
	title?: string;
	left?: ReactNode;
	right?: ReactNode;
	persistent?: boolean;
	className?: string;
}) {
	return (
		<header
			className={cn(
				"z-30 border-b bg-card pt-[env(safe-area-inset-top,0px)]",
				persistent ? "sticky top-0" : "md:hidden",
				className,
			)}
		>
			<div className="mx-auto flex h-16 w-full max-w-3xl items-center gap-2 px-4 sm:px-6">
				{left}
				{title && (
					<h1 className="min-w-0 flex-1 truncate text-lg font-semibold">
						{title}
					</h1>
				)}
				{right && (
					<div className="ml-auto flex shrink-0 items-center gap-1">
						{right}
					</div>
				)}
			</div>
		</header>
	);
}
