import { useQuery } from "@tanstack/react-query";
import {
  ArrowLeft,
  ChevronRight,
  Download,
  FileImage,
  FileText,
  NotebookPen,
  Link2,
  ExternalLink,
  Pencil,
  Plus,
  Replace,
  Trash2,
  TriangleAlert,
  Upload,
} from "lucide-react";
import { useRef, useState } from "react";

import { ImagePreview } from "@components/assistant-ui/elements/attachment.aui";
import { AsyncButton } from "@components/async-button";
import { Busy, Failure } from "@components/common";
import { ConfirmDialog } from "@components/confirm-dialog";
import { Alert, AlertDescription } from "@components/ui/alert";
import {
  Attachment,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle,
  AttachmentTrigger,
} from "@components/ui/attachment";
import { Button } from "@components/ui/button";
import { Field, FieldLabel } from "@components/ui/field";
import { Input } from "@components/ui/input";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@components/ui/sheet";
import { Spinner } from "@components/ui/spinner";
import { Textarea } from "@components/ui/textarea";
import { libraryQuery, sourceQuery } from "@features/sets/queries";
import { UploadError, useSaveResource, useRemoveResource } from "@features/sets/resource-queries";
import { useOverlay } from "@hooks/use-overlay";
import type { Material, Resource, Set, Source } from "@lib/api";
import { resourceTypes } from "@lib/uploads";

export function ResourceSummary({ resource }: { resource: Resource }) {
  const Icon = resource.url
    ? Link2
    : resource.kind === "image"
      ? FileImage
      : resource.kind === "note"
        ? NotebookPen
        : FileText;
  return (
    <>
      {resource.kind === "image" && resource.object_id ? (
        <AttachmentMedia variant="image">
          <img loading="lazy" alt="" src={"/api/files/" + resource.object_id} />
        </AttachmentMedia>
      ) : (
        <AttachmentMedia>
          <Icon aria-hidden />
        </AttachmentMedia>
      )}
      <AttachmentContent>
        <AttachmentTitle>{resource.name}</AttachmentTitle>
        <AttachmentDescription>{resourceStatus(resource)}</AttachmentDescription>
      </AttachmentContent>
      {resource.warning && (
        <TriangleAlert className="size-4 text-muted-foreground" aria-label="Extraction warning" />
      )}
    </>
  );
}

export function resourceStatus(resource: Resource) {
  if (resource.url) return URL.parse(resource.url)?.host ?? "Link";
  if (!resource.readable) return "No readable text";
  if (resource.kind === "image") return "Image";
  const type =
    resource.kind === "note" ? "Note" : resource.kind === "pdf" ? "PDF text" : "Markdown";
  return (
    type +
    " · " +
    (resource.bytes < 1000 ? resource.bytes + " bytes" : (resource.bytes / 1000).toFixed(1) + " KB")
  );
}

type ResourceDraft = { name: string; content: string; link?: boolean };

export function Resources({
  set,
  resources: provided,
  initial,
  close,
  sources = false,
  onAdded,
}: {
  set: Set;
  resources?: Resource[];
  initial?: Resource;
  onAdded?: (resource: Resource) => void;
  close: () => void;
  sources?: boolean;
}) {
  const sheet = useOverlay(close);
  const [view, setView] = useState(initial);
  const [note, setNote] = useState<ResourceDraft>();
  const [discard, setDiscard] = useState<"back" | "close">();
  const [remove, setRemove] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const manage = set.manager && !sources;
  const library = useQuery(libraryQuery(provided ? 0 : set.id));
  const resources = provided ?? library.data?.resources;
  const source = useQuery(sourceQuery(view?.version_id ?? 0));
  const save = useSaveResource(set.id, view?.id, onAdded);
  const removeResource = useRemoveResource(set.id);
  function submit(input: Material | File[]) {
    save.mutate(input, {
      onSuccess: (resource) => {
        setNote(undefined);
        setView(resource);
      },
    });
  }
  const failed = save.error instanceof UploadError ? save.error.retry : [];
  function leave(action: "back" | "close", confirmed = false) {
    if (save.isPending) return;
    if (
      note &&
      !confirmed &&
      (note.name !== (source.data?.name ?? "") || note.content !== (source.data?.content ?? ""))
    ) {
      setDiscard(action);
      return;
    }
    save.reset();
    if (action === "close") sheet.onOpenChange(false);
    else if (note) setNote(undefined);
    else setView(undefined);
  }
  return (
    <Sheet
      {...sheet}
      onOpenChange={(open) => {
        if (!open) leave("close");
      }}
    >
      <SheetContent className="w-full! gap-0 overflow-hidden sm:max-w-lg!">
        <SheetHeader className="gap-1 border-b px-5 py-4 pr-12">
          <SheetTitle className="flex items-center gap-2">
            {(view || note) && (
              <Button
                type="button"
                aria-label="Back"
                size="icon-sm"
                variant="ghost"
                className="-ml-1"
                onClick={() => leave("back")}
                disabled={save.isPending}
              >
                <ArrowLeft />
              </Button>
            )}
            <span className="truncate">
              {note
                ? (view ? "Edit " : "New ") + (note.link ? "Link" : "Note")
                : (view?.name ?? (sources ? "Sources" : "Resources"))}
            </span>
          </SheetTitle>
          <SheetDescription className="wrap-anywhere">
            {note
              ? note.link
                ? set.name
                : "Use plain text or Markdown, up to 80 KB."
              : view
                ? resourceStatus(view)
                : set.name}
          </SheetDescription>
        </SheetHeader>
        <div
          key={note ? "note" : (view?.version_id ?? "list")}
          className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-5 motion-safe:animate-content-in"
        >
          {manage && (
            <input
              ref={fileInput}
              type="file"
              multiple={!view}
              className="hidden"
              aria-label={view ? "Replacement file" : "Upload resource"}
              accept={resourceTypes}
              onChange={(e) => {
                const files = Array.from(e.target.files ?? []);
                if (files.length) submit(files);
                e.target.value = "";
              }}
            />
          )}
          {save.error && (
            <div className="grid gap-2 whitespace-pre-line">
              <Failure error={save.error} />
              {failed.length > 0 && (
                <Button
                  className="justify-self-start"
                  variant="outline"
                  size="sm"
                  onClick={() => submit(failed)}
                >
                  Retry {failed.length === 1 ? "failed file" : failed.length + " failed files"}
                </Button>
              )}
            </div>
          )}
          {note ? (
            <ResourceEditor
              note={note}
              change={setNote}
              save={submit}
              saving={save.isPending}
              cancel={() => leave("back")}
            />
          ) : view ? (
            <>
              <Reader data={source.data} error={source.error} />
              {manage && (
                <div className="flex flex-wrap items-center gap-2 border-t pt-4">
                  {(view.kind === "note" || view.kind === "link") && (
                    <Button
                      variant="outline"
                      disabled={!source.data || save.isPending}
                      onClick={() =>
                        setNote({
                          name: view.name,
                          content: source.data?.content ?? "",
                          link: !!view.url,
                        })
                      }
                    >
                      <Pencil />
                      Edit
                    </Button>
                  )}
                  <Button
                    variant="outline"
                    disabled={save.isPending}
                    onClick={() => fileInput.current?.click()}
                  >
                    {save.isPending ? <Spinner /> : <Replace />}Replace file
                  </Button>
                  <Button
                    className="ml-auto"
                    variant="ghost"
                    disabled={save.isPending}
                    onClick={() => setRemove(true)}
                  >
                    <Trash2 />
                    Remove
                  </Button>
                  <p className="w-full text-xs/5 text-muted-foreground">
                    Replacements apply to new chats. Existing chats keep the version they started
                    with.
                  </p>
                </div>
              )}
            </>
          ) : (
            <>
              {manage && (
                <div className="space-y-3">
                  <div className="flex flex-wrap gap-2">
                    <Button onClick={() => fileInput.current?.click()} disabled={save.isPending}>
                      {save.isPending ? <Spinner /> : <Upload />}Upload Files
                    </Button>
                    <Button
                      variant="outline"
                      onClick={() => {
                        save.reset();
                        setNote({ name: "", content: "" });
                      }}
                      disabled={save.isPending}
                    >
                      <Plus />
                      New Note
                    </Button>
                    <Button
                      variant="outline"
                      onClick={() => {
                        save.reset();
                        setNote({ name: "", content: "", link: true });
                      }}
                      disabled={save.isPending}
                    >
                      <Link2 />
                      New Link
                    </Button>
                  </div>
                  <p className="text-xs/5 text-muted-foreground">
                    Markdown, text, PDF, PNG, JPEG or WebP. Up to 4 MB per file and 80 KB of
                    readable text.
                  </p>
                </div>
              )}
              {library.error ? (
                <Failure error={library.error} />
              ) : !resources ? (
                <Busy />
              ) : !resources.length ? (
                <p className="py-8 text-center text-sm text-muted-foreground">
                  {manage
                    ? "Add the first resource to this set."
                    : "There are no shared resources here yet."}
                </p>
              ) : (
                <div className="grid min-w-0 gap-2">
                  {resources.map((resource) => (
                    <Attachment
                      key={resource.id}
                      className="w-full min-w-0 flex-nowrap"
                      state={resource.readable ? "done" : "error"}
                    >
                      <ResourceSummary resource={resource} />
                      <ChevronRight
                        className="mr-1 size-4 shrink-0 text-muted-foreground"
                        aria-hidden
                      />
                      <AttachmentTrigger
                        aria-label={"View " + resource.name}
                        className="cursor-pointer rounded-[inherit] focus-visible:ring-2 focus-visible:ring-ring"
                        disabled={save.isPending}
                        onClick={() => {
                          save.reset();
                          setView(resource);
                        }}
                      />
                    </Attachment>
                  ))}
                </div>
              )}
            </>
          )}
        </div>
        <ConfirmDialog
          open={!!discard}
          onOpenChange={(open) => {
            if (!open) setDiscard(undefined);
          }}
          title="Discard Changes?"
          description="Your unsaved edits will be lost."
          confirmLabel="Discard"
          variant="destructive"
          onConfirm={() => {
            if (discard) leave(discard, true);
            setDiscard(undefined);
          }}
        />
        <ConfirmDialog
          open={remove && !!view}
          onOpenChange={setRemove}
          title={`Remove ${view?.name}?`}
          confirmLabel="Remove"
          description="This removes the source from every assistant in the set. Chats that used it become read-only."
          variant="destructive"
          pending={removeResource.isPending}
          onConfirm={() => {
            if (view)
              removeResource.mutate(view.id, {
                onSuccess: () => {
                  setRemove(false);
                  setView(undefined);
                },
              });
          }}
        />
      </SheetContent>
    </Sheet>
  );
}

function ResourceEditor({
  note,
  change,
  save,
  saving,
  cancel,
}: {
  note: ResourceDraft;
  change: (draft: ResourceDraft) => void;
  save: (value: Material) => void;
  saving: boolean;
  cancel: () => void;
}) {
  const { name, content: text } = note;
  return (
    <form
      className="flex min-h-80 flex-1 flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save(note.link ? { name, url: text.trim() } : { name, content: text });
      }}
    >
      <Field>
        <FieldLabel htmlFor="note-title">{note.link ? "Link Text" : "Title"}</FieldLabel>
        <Input
          id="note-title"
          value={name}
          onChange={(e) => change({ ...note, name: e.target.value })}
          required
          maxLength={240}
        />
      </Field>
      {note.link ? (
        <Field>
          <FieldLabel htmlFor="link-url">Address</FieldLabel>
          <Input
            id="link-url"
            type="url"
            value={text}
            onChange={(e) => change({ ...note, content: e.target.value })}
            placeholder="https://"
            maxLength={2048}
            required
          />
        </Field>
      ) : (
        <Field className="min-h-40 flex-1">
          <FieldLabel htmlFor="note-content">Note</FieldLabel>
          <Textarea
            id="note-content"
            value={text}
            onChange={(e) => change({ ...note, content: e.target.value })}
            className="field-sizing-fixed flex-1 resize-none leading-relaxed"
            required
            maxLength={80000}
          />
        </Field>
      )}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" disabled={saving} onClick={cancel}>
          Cancel
        </Button>
        <AsyncButton type="submit" disabled={!name.trim() || !text.trim()} isPending={saving}>
          Save
        </AsyncButton>
      </div>
    </form>
  );
}

function Reader({ data, error }: { data?: Source; error: Error | null }) {
  if (error) return <Failure error={error} />;
  if (!data) return <Busy />;
  return (
    <>
      {data.warning && (
        <Alert>
          <TriangleAlert />
          <AlertDescription>{data.warning}</AlertDescription>
        </Alert>
      )}
      {data.url ? (
        <a
          className="flex items-center gap-2 text-sm wrap-anywhere underline underline-offset-4"
          href={data.url}
          target="_blank"
          rel="noopener noreferrer"
        >
          {data.url}
          <ExternalLink className="size-4 shrink-0" />
        </a>
      ) : data.kind === "image" && data.object_id ? (
        <ImagePreview src={"/api/files/" + data.object_id} label={data.name} />
      ) : (
        <>
          <div className="flex items-center justify-between gap-2">
            <h3 className="font-medium">{data.kind === "pdf" ? "Extracted Text" : "Content"}</h3>
            {data.object_id && (
              <Button
                variant="ghost"
                size="sm"
                render={
                  <a
                    aria-label="Download original"
                    href={"/api/files/" + data.object_id}
                    download={data.name}
                  />
                }
                nativeButton={false}
              >
                <Download />
                Original
              </Button>
            )}
          </div>
          <pre className="min-h-24 flex-1 overflow-auto rounded-lg border bg-muted/40 p-4 font-sans text-sm/relaxed wrap-anywhere whitespace-pre-wrap">
            {data.content || "No readable text."}
          </pre>
        </>
      )}
    </>
  );
}
