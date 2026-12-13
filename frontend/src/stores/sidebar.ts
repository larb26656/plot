import { create } from "zustand";
import { persist } from "zustand/middleware";

type SidebarState = {
	collapsed: boolean;
	toggle: () => void;
};

export const useSidebarStore = create<SidebarState>()(
	persist(
		(set) => ({
			collapsed: false,
			toggle: () => set((state) => ({ collapsed: !state.collapsed })),
		}),
		{
			name: "plot-sidebar",
			partialize: ({ collapsed }) => ({ collapsed }),
		},
	),
);
