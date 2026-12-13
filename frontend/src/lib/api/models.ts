import type { components } from "./schema";

type Schemas = components["schemas"];

export type Note = Schemas["internal_modules_notes_adapter_http.noteResponse"];

export type NoteInput =
	Schemas["internal_modules_notes_adapter_http.noteRequest"];

export type Project =
	Schemas["internal_modules_board_adapter_http.projectResponse"];

export type ProjectInput =
	Schemas["internal_modules_board_adapter_http.createProjectRequest"];

export type Task = Schemas["internal_modules_board_adapter_http.taskResponse"];

export type TaskBlocker =
	Schemas["internal_modules_board_adapter_http.taskBlockerResponse"];

export type CreateTaskInput =
	Schemas["internal_modules_board_adapter_http.createTaskRequest"];

export type PatchTaskInput =
	Schemas["internal_modules_board_adapter_http.patchTaskRequest"];

export type TaskSummary =
	Schemas["internal_modules_board_adapter_http.taskSummaryResponse"];

export type TaskDetail =
	Schemas["internal_modules_board_adapter_http.taskDetailResponse"];

export type Comment =
	Schemas["internal_modules_board_adapter_http.commentResponse"];

export type CreateCommentInput =
	Schemas["internal_modules_board_adapter_http.createCommentRequest"];

export type ActivityEvent =
	Schemas["internal_modules_board_adapter_http.activityEventResponse"];
