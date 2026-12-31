import type { CodeToolFile } from "@/api/client/types.gen";

/** The toolset that reads and saves the workspace's files. */
export const FILES_TOOLSET = "agentarea/context";

/** Every file, read and saved; an agent that lists none has the same. */
export const ALL_FILES: CodeToolFile[] = [{ path: "/", access: "write" }];

const bare = (path: string) => path.replace(/\/$/, "");

/** Whether a grant on `grant` holds for `path`: itself, or a folder above it. */
export function covers(grant: string, path: string): boolean {
  const folder = bare(grant);
  return (
    folder === "" ||
    folder === bare(path) ||
    bare(path).startsWith(`${folder}/`)
  );
}

export const reachesAllFiles = (files?: CodeToolFile[] | null) =>
  !files ||
  files.some((file) => bare(file.path) === "" && file.access === "write");

/** The files of `paths` the agent reaches. */
export const reachedFiles = (files: CodeToolFile[], paths: string[]) =>
  paths.filter((path) => files.some((file) => covers(file.path, path)));

/**
 * `path` added, to read; a folder's ends in a slash. What it covers goes with
 * it, except where the agent may also save.
 */
export function withFile(files: CodeToolFile[], path: string): CodeToolFile[] {
  if (files.some((file) => covers(file.path, path))) return files;
  return [
    ...files.filter(
      (file) => !covers(path, file.path) || file.access === "write"
    ),
    { path, access: "read" },
  ];
}

/**
 * `path` taken away. Where a folder above it was given, the folder's other
 * files and folders among `paths` are given in its place, as it was.
 */
export function withoutFile(
  files: CodeToolFile[],
  path: string,
  paths: string[]
): CodeToolFile[] {
  const kept = files
    .filter((file) => !covers(file.path, path) && !covers(path, file.path))
    .map((file) => ({ ...file }));
  const above = files.filter(
    (file) => covers(file.path, path) && bare(file.path) !== bare(path)
  );
  for (const { path: given, access } of above) {
    const folder = bare(given);
    for (const listed of paths) {
      if (!covers(given, listed) || covers(path, listed)) continue;
      const beside = besideOf(folder, bare(path), listed);
      const same = kept.find((file) => bare(file.path) === bare(beside));
      if (!same) kept.push({ path: beside, access });
      else if (access === "write") same.access = "write";
    }
  }
  return kept;
}

/** The highest folder of `listed` under `folder` that `gone` is not in, or `listed`. */
function besideOf(folder: string, gone: string, listed: string): string {
  const parts = listed.split("/");
  const start = folder === "" ? 0 : folder.split("/").length;
  for (let depth = start + 1; depth < parts.length; depth++) {
    const candidate = parts.slice(0, depth).join("/");
    if (!covers(candidate, gone)) return `${candidate}/`;
  }
  return listed;
}
