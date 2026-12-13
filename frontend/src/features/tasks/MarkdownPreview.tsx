import { Children, isValidElement } from "react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";

const PREVIEW_CLASS =
	"min-h-40 rounded-md border bg-background p-3 text-sm [&_a]:underline [&_blockquote]:border-l-2 [&_blockquote]:pl-3 [&_blockquote]:text-muted-foreground [&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_h1]:mb-2 [&_h1]:text-base [&_h1]:font-semibold [&_h2]:mb-2 [&_h2]:text-base [&_h2]:font-semibold [&_h3]:mb-1 [&_h3]:text-sm [&_h3]:font-semibold [&_h4]:mb-1 [&_h4]:text-sm [&_h4]:font-semibold [&_li[data-task]]:flex [&_li[data-task]]:items-baseline [&_li[data-task]]:gap-2 [&_li[data-task]]:list-none [&_li[data-task='done']]:line-through [&_li[data-task='done']]:text-muted-foreground [&_ol]:my-2 [&_ol]:list-decimal [&_ol]:pl-6 [&_p]:my-2 [&_pre]:overflow-x-auto [&_pre]:rounded [&_pre]:bg-muted [&_pre]:p-2 [&_ul]:my-2 [&_ul]:list-disc [&_ul]:pl-6";

type MarkdownInputProps = { type?: string; checked?: boolean };

/**
 * MarkdownPreview renders GitHub Flavored Markdown. Task-list checkboxes are
 * tickable; every toggle reports the checkbox's document-order index so the
 * caller can write `[x]` back into the source.
 */
export function MarkdownPreview({
	source,
	onToggleItem,
}: {
	source: string;
	onToggleItem?: (index: number, checked: boolean) => void;
}) {
	// The components object is created per render, so this counter maps each
	// checkbox to its document-order index within this render.
	let checkboxIndex = 0;
	const isCheckbox = (child: unknown) =>
		isValidElement<MarkdownInputProps>(child) &&
		child.props.type === "checkbox";
	return (
		<div className={PREVIEW_CLASS}>
			<ReactMarkdown
				remarkPlugins={[remarkGfm]}
				components={{
					input(props) {
						if (props.type !== "checkbox") {
							return <input {...props} />;
						}
						const index = checkboxIndex++;
						return (
							<input
								{...props}
								disabled={onToggleItem === undefined}
								onChange={(event) =>
									onToggleItem?.(index, event.target.checked)
								}
							/>
						);
					},
					li(props) {
						const hasCheckbox = Children.toArray(props.children).some(
							isCheckbox,
						);
						if (!hasCheckbox) {
							return <li {...props} />;
						}
						const checkbox = Children.toArray(props.children).find(isCheckbox);
						const checked = Boolean(
							isValidElement<MarkdownInputProps>(checkbox) &&
								checkbox.props.checked,
						);
						return (
							<li {...props} data-task={checked ? "done" : "open"}>
								{props.children}
							</li>
						);
					},
				}}
			>
				{source}
			</ReactMarkdown>
		</div>
	);
}
