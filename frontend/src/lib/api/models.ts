import type { components } from "./schema";

type Schemas = components["schemas"];

export type Note = Schemas["internal_modules_notes_adapter_http.noteResponse"];

export type NoteInput =
	Schemas["internal_modules_notes_adapter_http.noteRequest"];
