"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { ImageOff, LoaderCircle, Upload, X } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import { adminFetchPage, AdminApiError } from "../lib/api";
import { formatBytes, uploadFile, type MediaAsset, type UploadProgress } from "./upload";
import { inputClass } from "./fields";

/**
 * Pick an asset from the library, or upload one.
 *
 * The control's value is a media ID; the thumbnail and name are looked up for
 * display. That split matters: the form submits the ID, so a rename in the
 * library does not change what a project points at.
 */
export function MediaField({
  id,
  value,
  onChange,
  accept,
  disabled,
  describedBy,
}: {
  id: string;
  value: string | null;
  onChange: (next: string | null) => void;
  accept: "image" | "document";
  disabled?: boolean;
  describedBy?: string;
}) {
  const [open, setOpen] = React.useState(false);
  // Set when the picker returns one, so the thumbnail appears without waiting
  // for the library query to refetch.
  const [justPicked, setJustPicked] = React.useState<MediaAsset | null>(null);

  /*
   Resolve the value to an asset, so the field shows a thumbnail rather than a
   UUID. The query key is the whole library, not this value, so every media field
   on a form shares ONE request instead of making its own.
  */
  const library = useQuery({
    queryKey: ["/admin/media", "picker"],
    queryFn: () => adminFetchPage<MediaAsset>("/admin/media", { query: { per_page: 100 } }),
    enabled: Boolean(value),
  });

  const selected =
    justPicked?.id === value
      ? justPicked
      : (library.data?.items.find((item) => item.id === value) ?? null);

  return (
    <div className="space-y-2" aria-describedby={describedBy}>
      {selected ? (
        <div className="flex items-center gap-3 rounded-lg border border-border bg-card p-2">
          <Thumbnail asset={selected} />
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm text-foreground">{selected.original_name}</p>
            <p className="text-xs text-muted-foreground">
              {selected.width > 0
                ? `${selected.width}×${selected.height} · ${formatBytes(selected.size_bytes)}`
                : formatBytes(selected.size_bytes)}
            </p>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={() => onChange(null)}
            aria-label={`Remove ${selected.original_name}`}
          >
            <X aria-hidden="true" />
          </Button>
        </div>
      ) : null}

      <Button
        id={id}
        type="button"
        variant="secondary"
        size="sm"
        disabled={disabled}
        onClick={() => setOpen(true)}
      >
        <Upload aria-hidden="true" />
        {selected ? "Change" : "Choose or upload"}
      </Button>

      {open ? (
        <MediaPicker
          accept={accept}
          onSelect={(asset) => {
            onChange(asset.id);
            setJustPicked(asset);
            setOpen(false);
          }}
          onClose={() => setOpen(false)}
        />
      ) : null}
    </div>
  );
}

function Thumbnail({ asset }: { asset: MediaAsset }) {
  if (asset.kind !== "image") {
    return (
      <div className="flex size-12 shrink-0 items-center justify-center rounded bg-accent">
        <span className="text-[10px] font-medium uppercase text-muted-foreground">
          {asset.mime_type.split("/")[1]?.slice(0, 4) ?? "file"}
        </span>
      </div>
    );
  }
  return (
    // A plain <img>, not next/image. The source is a runtime URL from object
    // storage that the optimiser has no configured remote pattern for, and a
    // 48px admin thumbnail is not worth an optimisation round trip.
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={asset.url}
      alt=""
      width={48}
      height={48}
      loading="lazy"
      decoding="async"
      className="size-12 shrink-0 rounded object-cover"
    />
  );
}

/**
 * The picker dialog: browse the library, or upload a new file.
 *
 * A real `<dialog>` element, opened with showModal(). The browser then provides
 * the focus trap, the Escape handler and the inert backdrop — all three of which
 * are commonly reimplemented, and commonly reimplemented wrong.
 */
function MediaPicker({
  accept,
  onSelect,
  onClose,
}: {
  accept: "image" | "document";
  onSelect: (asset: MediaAsset) => void;
  onClose: () => void;
}) {
  const dialogRef = React.useRef<HTMLDialogElement>(null);

  React.useEffect(() => {
    dialogRef.current?.showModal();
  }, []);

  const query = useQuery({
    queryKey: ["/admin/media", "library", accept],
    queryFn: async () => {
      const page = await adminFetchPage<MediaAsset>("/admin/media", {
        query: { kind: accept, per_page: 60 },
      });
      // Unverified rows are in-flight or failed uploads: their bytes may not
      // exist. Offering one would attach an asset that renders as a broken image.
      return page.items.filter((item) => item.verified);
    },
  });

  const assets = query.data ?? null;
  const error = query.error
    ? query.error instanceof AdminApiError && query.error.isForbidden
      ? "Your role does not include media access."
      : "Could not load the media library."
    : null;

  return (
    <dialog
      ref={dialogRef}
      onClose={onClose}
      // The backdrop is a click target for dismissal. `onClick` on the dialog
      // fires for the backdrop too, so the target check is what distinguishes
      // "clicked outside" from "clicked a thumbnail".
      onClick={(e) => {
        if (e.target === dialogRef.current) dialogRef.current?.close();
      }}
      aria-labelledby="media-picker-title"
      className={cn(
        "m-auto w-[min(46rem,92vw)] rounded-xl border border-border bg-card p-0",
        "text-foreground backdrop:bg-background/70 backdrop:backdrop-blur-sm",
      )}
    >
      <div className="flex items-center justify-between border-b border-border px-4 py-3">
        <h2 id="media-picker-title" className="text-sm font-medium">
          Media library
        </h2>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => dialogRef.current?.close()}
          aria-label="Close the media library"
        >
          <X aria-hidden="true" />
        </Button>
      </div>

      <div className="max-h-[60vh] space-y-4 overflow-y-auto p-4">
        <UploadPanel accept={accept} onUploaded={(asset) => onSelect(asset)} />

        {error ? (
          <p role="alert" className="text-sm text-danger-fg">
            {error}
          </p>
        ) : assets === null ? (
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <LoaderCircle className="size-4 animate-spin" aria-hidden="true" />
            <span aria-live="polite">Loading the library…</span>
          </p>
        ) : assets.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            Nothing here yet. Upload a file to get started.
          </p>
        ) : (
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {assets.map((asset) => (
              <li key={asset.id}>
                <button
                  type="button"
                  onClick={() => onSelect(asset)}
                  className={cn(
                    "group w-full overflow-hidden rounded-lg border border-border text-left",
                    "transition-colors hover:border-brand-fg",
                    "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  )}
                >
                  <div className="flex aspect-4/3 items-center justify-center bg-background">
                    {asset.kind === "image" ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img
                        src={asset.url}
                        // The library's own alt text. Not empty: the picker is a
                        // list of choices, and "image" repeated twelve times
                        // tells a screen-reader user nothing about which to pick.
                        alt={asset.alt || asset.original_name}
                        loading="lazy"
                        decoding="async"
                        className="size-full object-cover"
                      />
                    ) : (
                      <ImageOff className="size-6 text-muted-foreground" aria-hidden="true" />
                    )}
                  </div>
                  <p className="truncate px-2 py-1.5 text-xs text-muted-foreground">
                    {asset.original_name}
                  </p>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </dialog>
  );
}

/** The upload half of the picker. */
function UploadPanel({
  accept,
  onUploaded,
}: {
  accept: "image" | "document";
  onUploaded: (asset: MediaAsset) => void;
}) {
  const inputRef = React.useRef<HTMLInputElement>(null);
  const [file, setFile] = React.useState<File | null>(null);
  const [alt, setAlt] = React.useState("");
  const [progress, setProgress] = React.useState<UploadProgress | null>(null);
  const [error, setError] = React.useState<string | null>(null);

  const acceptAttr =
    accept === "image" ? "image/png,image/jpeg,image/webp,image/avif,image/gif" : "application/pdf";

  async function start() {
    if (!file) return;
    setError(null);
    try {
      const asset = await uploadFile(file, { alt }, setProgress);
      onUploaded(asset);
    } catch (cause) {
      setProgress(null);
      setError(
        cause instanceof AdminApiError
          ? (cause.details[0]?.message ?? cause.message)
          : "The upload failed.",
      );
    }
  }

  const busy = progress !== null;
  // Alt text is required for images by the API, so the button is disabled until
  // there is some — better than letting somebody upload and then be refused.
  const ready = file !== null && (accept !== "image" || alt.trim().length > 0);

  return (
    <div className="space-y-3 rounded-lg border border-dashed border-border-control p-3">
      <div className="flex flex-wrap items-center gap-2">
        <input
          ref={inputRef}
          type="file"
          accept={acceptAttr}
          disabled={busy}
          onChange={(e) => {
            setFile(e.target.files?.[0] ?? null);
            setError(null);
          }}
          className={cn(
            "text-sm text-muted-foreground",
            "file:mr-3 file:rounded-md file:border-0 file:bg-accent file:px-3 file:py-1.5",
            "file:text-sm file:font-medium file:text-foreground",
          )}
          aria-label="Choose a file to upload"
        />
        {file ? (
          <span className="text-xs text-muted-foreground">{formatBytes(file.size)}</span>
        ) : null}
      </div>

      {accept === "image" ? (
        <div className="space-y-1.5">
          <label htmlFor="upload-alt" className="block text-xs font-medium text-foreground">
            Alt text <span className="text-danger-fg">*</span>
          </label>
          <input
            id="upload-alt"
            type="text"
            value={alt}
            disabled={busy}
            onChange={(e) => setAlt(e.target.value)}
            placeholder="What the image shows, for someone who cannot see it"
            className={inputClass}
          />
        </div>
      ) : null}

      {progress ? (
        <div className="space-y-1">
          {/*
            A real progressbar. `aria-valuenow` omitted when the total is unknown
            makes it indeterminate, which is the honest state for an upload whose
            length the browser could not report.
          */}
          <div
            role="progressbar"
            aria-label="Upload progress"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={
              progress.fraction === null ? undefined : Math.round(progress.fraction * 100)
            }
            className="h-1.5 overflow-hidden rounded-full bg-accent"
          >
            <div
              className="h-full bg-brand transition-[width] duration-150"
              style={{ width: `${(progress.fraction ?? 0.5) * 100}%` }}
            />
          </div>
          <p className="text-xs text-muted-foreground" aria-live="polite">
            {progress.stage === "verifying"
              ? "Verifying the file…"
              : progress.stage === "requesting"
                ? "Preparing…"
                : `Uploading… ${Math.round((progress.fraction ?? 0) * 100)}%`}
          </p>
        </div>
      ) : null}

      {error ? (
        <p role="alert" className="text-xs text-danger-fg">
          {error}
        </p>
      ) : null}

      <Button type="button" variant="primary" size="sm" disabled={!ready || busy} onClick={() => void start()}>
        {busy ? <LoaderCircle className="animate-spin" aria-hidden="true" /> : <Upload aria-hidden="true" />}
        Upload
      </Button>
    </div>
  );
}
