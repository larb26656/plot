export const noteKeys = {
	all: ["notes"] as const,
	detail: (id: string) => ["notes", "detail", id] as const,
};
