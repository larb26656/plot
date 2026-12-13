import { Dialog as DialogPrimitive } from "@base-ui/react/dialog";
import { Menu } from "lucide-react";
import { useState } from "react";
import { AppBarButton } from "./AppBar";
import { AppSidebar } from "./AppSidebar";

export function AppMenuButton() {
	const [open, setOpen] = useState(false);
	return (
		<DialogPrimitive.Root open={open} onOpenChange={setOpen}>
			<DialogPrimitive.Trigger render={<AppBarButton aria-label="Open menu" />}>
				<Menu />
			</DialogPrimitive.Trigger>
			<DialogPrimitive.Portal>
				<DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-black/40 transition-opacity duration-200 ease-out data-starting-style:opacity-0 data-ending-style:opacity-0 motion-reduce:transition-none" />
				<DialogPrimitive.Popup className="fixed inset-y-0 left-0 z-50 w-[min(280px,85vw)] bg-card shadow-xl outline-none transition-transform duration-300 ease-out data-starting-style:-translate-x-full data-ending-style:-translate-x-full data-ending-style:duration-200 motion-reduce:transition-none">
					<DialogPrimitive.Title className="sr-only">
						Navigation menu
					</DialogPrimitive.Title>
					<AppSidebar onClose={() => setOpen(false)} />
				</DialogPrimitive.Popup>
			</DialogPrimitive.Portal>
		</DialogPrimitive.Root>
	);
}
