import type { PlannedUpload } from "@/api/client/types.gen";

/** The API's cap on entries in one upload plan. */
export const MAX_UPLOADS_PER_PLAN = 100;

export type FileDigest = { hex: string; base64: string };

/** SHA-256 of a file, as the hex the API plans with and the base64 the store checks. */
export async function digestFile(file: Blob): Promise<FileDigest> {
  const bytes = new Uint8Array(
    await crypto.subtle.digest("SHA-256", await file.arrayBuffer())
  );
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return {
    hex: Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join(
      ""
    ),
    base64: btoa(binary),
  };
}

/** Send a file's bytes straight to the object store with a presigned request. */
export async function putPlanned(
  planned: Pick<PlannedUpload, "path" | "upload_url" | "method" | "headers">,
  file: Blob
): Promise<void> {
  const { upload_url, method, headers } = planned;
  if (!upload_url || !method || !headers) {
    throw new Error(`No presigned upload was planned for ${planned.path}`);
  }
  const response = await fetch(upload_url, { method, headers, body: file });
  if (!response.ok) {
    const errorBody = await response.text();
    throw new Error(
      errorBody || `File upload failed with status ${response.status}`
    );
  }
}

/** One file to send: its bytes and where it goes. */
export type UploadItem = { file: Blob; path: string; label: string };

type PlanResult = {
  data?: { uploads: PlannedUpload[] } | null;
  error?: unknown;
};

/** Plan and send files in batches the API accepts; a failure costs only its
 * own file. Answers each failed file's label with the reason. */
export async function uploadAll(
  items: UploadItem[],
  plan: (
    entries: { path: string; sha256: string; content_type: string | null }[]
  ) => Promise<PlanResult>,
  describe: (error: unknown) => string
): Promise<string[]> {
  const failed: string[] = [];
  const digested: (UploadItem & { sha256: string })[] = [];
  for (const item of items) {
    try {
      digested.push({ ...item, sha256: (await digestFile(item.file)).hex });
    } catch (err) {
      failed.push(`${item.label} (${describe(err)})`);
    }
  }
  for (let start = 0; start < digested.length; start += MAX_UPLOADS_PER_PLAN) {
    const batch = digested.slice(start, start + MAX_UPLOADS_PER_PLAN);
    try {
      const { data, error } = await plan(
        batch.map(({ file, path, sha256 }) => ({
          path,
          sha256,
          content_type: file.type || null,
        }))
      );
      if (error || !data) {
        for (const { label } of batch)
          failed.push(`${label} (${describe(error)})`);
        continue;
      }
      for (const [index, planned] of data.uploads.entries()) {
        const { file, label } = batch[index];
        if (planned.status === "unchanged") continue;
        if (planned.status === "error") {
          failed.push(`${label} (${describe(planned.error)})`);
          continue;
        }
        try {
          await putPlanned(planned, file);
        } catch (err) {
          failed.push(`${label} (${describe(err)})`);
        }
      }
    } catch (err) {
      for (const { label } of batch) failed.push(`${label} (${describe(err)})`);
    }
  }
  return failed;
}
