export const noteKeys = {
	all: ["notes"] as const,
	detail: (id: string) => ["notes", "detail", id] as const,
};

export const projectKeys = {
	all: ["projects"] as const,
	board: (code: string) => ["projects", "board", code] as const,
};

export const taskKeys = {
	all: ["tasks"] as const,
	list: (filters: Record<string, unknown>) => ["tasks", filters] as const,
	detail: (ref: string) => ["tasks", "detail", ref] as const,
	comments: (ref: string) => ["tasks", "comments", ref] as const,
	activity: (ref: string) => ["tasks", "activity", ref] as const,
};
