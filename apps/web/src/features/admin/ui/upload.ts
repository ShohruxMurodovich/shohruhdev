import { adminFetch, AdminApiError } from "../lib/api";

/**
 * Direct-to-storage upload, in three steps.
 *
 *   1. POST /admin/media/upload      → the API validates and returns a presigned PUT
 *   2. PUT  <presigned URL>          → THE BROWSER uploads straight to storage
 *   3. POST /admin/media/{id}/complete → the API reads the bytes back and verifies
 *
 * Step 2 never touches the API, which is the point: a 10 MiB image would
 * otherwise occupy an API worker for the whole of somebody's upstream.
 */

/** What the API hands back in step 1. */
type Grant = {
  media: MediaAsset;
  url: string;
  headers: Record<string, string>;
  expires_in_seconds: number;
  complete_url: string;
};

/** An asset in the library. */
export type MediaAsset = {
  id: string;
  key: string;
  url: string;
  original_name: string;
  mime_type: string;
  kind: string;
  size_bytes: number;
  width: number;
  height: number;
  alt: string;
  caption: string;
  blur_data_url?: string;
  verified: boolean;
  created_at: string;
};

export type UploadProgress = {
  /** 0–1, or null when the browser could not report a total. */
  fraction: number | null
  loaded: number;
  total: number;
  stage: "requesting" | "uploading" | "verifying";
};

/**
 * Upload a file, reporting progress.
 *
 * ── WHY XMLHttpRequest AND NOT fetch ──
 *
 * fetch cannot report UPLOAD progress. `Response.body` streams the download; the
 * request side has no equivalent event, and the ReadableStream request bodies
 * that would allow it require HTTP/2, full duplex, and are unsupported in Safari.
 *
 * XMLHttpRequest has had `upload.onprogress` since 2008. For a ten-megabyte file
 * on a slow connection the difference is a progress bar versus a page that looks
 * frozen for ninety seconds — so this one call stays on the older API, and says
 * why, because it looks like an oversight otherwise.
 */
export async function uploadFile(
  file: File,
  meta: { alt: string; caption?: string },
  onProgress?: (progress: UploadProgress) => void,
): Promise<MediaAsset> {
  onProgress?.({ fraction: 0, loaded: 0, total: file.size, stage: "requesting" });

  // Step 1. The API validates the type and size before any object exists, so a
  // rejected upload never occupies the bucket.
  const grant = await adminFetch<Grant>("/admin/media/upload", {
    method: "POST",
    body: {
      filename: file.name,
      content_type: file.type,
      size_bytes: file.size,
      alt: meta.alt,
      caption: meta.caption ?? "",
    },
  });

  // Step 2.
  await putWithProgress(grant, file, (loaded, total) =>
    onProgress?.({
      fraction: total > 0 ? loaded / total : null,
      loaded,
      total,
      stage: "uploading",
    }),
  );

  onProgress?.({ fraction: 1, loaded: file.size, total: file.size, stage: "verifying" });

  /*
   Step 3, and the one that decides whether the upload is real.

   Until this succeeds the row is unverified and the picker will not offer it.
   The API reads the bytes back and sniffs them: a file whose content does not
   match its declared type is refused here, and both the object and the row are
   destroyed. A 400 from this call means the upload is GONE, not that it needs
   retrying.
  */
  return adminFetch<MediaAsset>(`/admin/media/${grant.media.id}/complete`, {
    method: "POST",
  });
}

function putWithProgress(
  grant: Grant,
  file: File,
  onProgress: (loaded: number, total: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest();
    request.open("PUT", grant.url, true);

    /*
     The signed headers are replayed VERBATIM.

     Content-Type is part of what was signed into the presigned URL. Sending a
     different one — or letting the browser infer it — produces a different
     signature and storage answers SignatureDoesNotMatch, which reads as a
     permissions problem and is not one.
    */
    for (const [name, value] of Object.entries(grant.headers)) {
      request.setRequestHeader(name, value);
    }

    request.upload.onprogress = (event) => {
      // lengthComputable is false for a chunked or unknown-length body. The
      // caller renders an indeterminate bar rather than a wrong percentage.
      onProgress(event.loaded, event.lengthComputable ? event.total : 0);
    };

    request.onload = () => {
      if (request.status >= 200 && request.status < 300) {
        resolve();
        return;
      }
      reject(
        new AdminApiError(
          request.status,
          "upload_failed",
          `Storage refused the upload (${request.status}). ` +
            "The grant may have expired — try again.",
        ),
      );
    };

    request.onerror = () =>
      reject(
        new AdminApiError(
          0,
          "upload_network",
          "The upload could not reach storage. Check your connection.",
        ),
      );

    request.onabort = () =>
      reject(new AdminApiError(0, "upload_aborted", "The upload was cancelled."));

    /*
     No timeout is set, deliberately.

     XMLHttpRequest's `timeout` is wall-clock for the whole request, so any value
     large enough for a 10 MiB file on a slow connection is too large to catch a
     stall — and any value small enough to catch a stall would abort legitimate
     slow uploads. The presigned grant expires in fifteen minutes, which is the
     real bound, and `onprogress` is what tells the user it is still moving.
    */
    request.send(file);
  });
}

/** Human-readable size, for the library and the picker. */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB"];
  let value = bytes / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  // One decimal below 10, none above: "9.4 MB" is useful, "412.7 KB" is noise.
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[unit]}`;
}
