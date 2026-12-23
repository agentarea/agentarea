/** Whether a name can be one segment of a stored path. */
export function isFileName(name: string): boolean {
  return (
    name !== "" &&
    name !== "." &&
    name !== ".." &&
    !/[/\\\x00-\x1f\x7f]/.test(name)
  );
}

/** A file's name without its folder or its extension: what a page calls itself. */
export function fileTitle(path: string): string {
  const name = path.split("/").pop() ?? path;
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(0, dot) : name;
}

/**
 * The path a file moves to when its title is changed: same folder, same
 * extension. Null when the title is unchanged or cannot be a file name.
 */
export function retitledPath(path: string, title: string): string | null {
  const next = title.trim();
  if (next === fileTitle(path)) return null;
  const parts = path.split("/");
  const name = parts.pop() ?? path;
  const dot = name.lastIndexOf(".");
  const extension = dot > 0 ? name.slice(dot) : "";
  const renamed = `${next}${extension}`;
  if (!next || !isFileName(renamed)) return null;
  return [...parts, renamed].join("/");
}

/** A free path for a new note in a folder: "Untitled.md", then "Untitled 2.md". */
export function untitledPath(
  folder: string,
  title: string,
  existing: Iterable<string>
): string {
  const taken = new Set(existing);
  const at = (name: string) => (folder ? `${folder}/${name}` : name);
  for (let n = 1; ; n++) {
    const path = at(n === 1 ? `${title}.md` : `${title} ${n}.md`);
    if (!taken.has(path)) return path;
  }
}
