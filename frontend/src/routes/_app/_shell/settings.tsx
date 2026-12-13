import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { AppBar } from "#/components/layout/AppBar";
import { AppMenuButton } from "#/components/layout/AppMenuButton";
import { PageContainer } from "#/components/layout/PageContainer";
import { Button } from "#/components/ui/button";
import { logout } from "#/lib/auth/session";

export const Route = createFileRoute("/_app/_shell/settings")({
	component: Settings,
});

function Settings() {
	const navigate = useNavigate();
	const [busy, setBusy] = useState(false);

	const signOut = async () => {
		setBusy(true);
		try {
			await logout();
			await navigate({ to: "/login" });
		} finally {
			setBusy(false);
		}
	};

	return (
		<div className="pb-[env(safe-area-inset-bottom,0px)]">
			<AppBar className="sticky top-0" left={<AppMenuButton />} />
			<PageContainer>
				<section className="space-y-4">
					<h1 className="text-xl font-semibold tracking-tight">Settings</h1>
					<p className="text-sm text-muted-foreground">
						Sign out of this browser Session. Other devices stay signed in.
					</p>
					<Button variant="outline" onClick={signOut} disabled={busy}>
						{busy ? "Signing out…" : "Sign out"}
					</Button>
				</section>
			</PageContainer>
		</div>
	);
}
