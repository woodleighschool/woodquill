import {
  AttachmentPrimitive,
  ComposerPrimitive,
  useAui,
  useAuiState,
  type AttachmentAdapter,
} from "@assistant-ui/react";
import { FileText, Plus, X } from "lucide-react";
import { useCallback, useState } from "react";

import {
  Attachment,
  AttachmentGroup,
  AttachmentMedia,
  AttachmentContent,
  AttachmentTitle,
  AttachmentDescription,
} from "@components/ui/attachment";
import { Button } from "@components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogTrigger,
  DialogFooter,
  DialogClose,
} from "@components/ui/dialog";
import { Textarea } from "@components/ui/textarea";
import { toast } from "@components/ui/toast";
import {
  documentTypes,
  isChatImage,
  maxAttachments,
  maxDocumentBytes,
  resourceTypes,
} from "@lib/uploads";
import { cn } from "@lib/utils";

// Keep the original file in assistant-ui until a submit has been acknowledged.
// A failed upload or request can return the whole draft to the composer.
export const chatAttachments: AttachmentAdapter = {
  accept: resourceTypes,
  async add({ file }) {
    return {
      id: crypto.randomUUID(),
      type: isChatImage(file) ? "image" : "document",
      name: file.name,
      contentType: file.type,
      file,
      status: { type: "requires-action", reason: "composer-send" },
    };
  },
  async send(attachment) {
    return { ...attachment, status: { type: "complete" }, content: [] };
  },
  async remove() {},
};

export const documents: AttachmentAdapter = { ...chatAttachments, accept: documentTypes };

export function DocumentPreview({ name, bytes, id }: { name: string; bytes: number; id?: number }) {
  const label = (
    <>
      <FileText className="size-4 shrink-0" />
      <AttachmentContent>
        <AttachmentTitle>{name}</AttachmentTitle>
        <AttachmentDescription>
          {bytes < 1000 ? bytes + " B" : Math.ceil(bytes / 1000) + " KB"}
        </AttachmentDescription>
      </AttachmentContent>
    </>
  );
  return (
    <Attachment size="sm" className="relative w-fit max-w-full gap-2 text-left text-sm">
      {id ? (
        <a
          download
          href={"/api/files/" + id}
          className="flex min-w-0 items-center gap-2 hover:underline"
        >
          {label}
        </a>
      ) : (
        label
      )}
    </Attachment>
  );
}

function EditableDocument({ file }: { file: File }) {
  const aui = useAui();
  const [text, setText] = useState<string>();
  const [saving, setSaving] = useState(false);
  const chip = <DocumentPreview name={file.name} bytes={file.size} />;
  if (!/\.(md|markdown|txt)$/i.test(file.name) || file.size > maxDocumentBytes) return chip;
  const tooLong = text !== undefined && new Blob([text]).size > maxDocumentBytes;
  return (
    <Dialog
      onOpenChange={(open) => {
        if (open) void file.text().then(setText);
        else setText(undefined);
      }}
    >
      <DialogTrigger
        className="max-w-full rounded-lg outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
        aria-label={"Edit " + file.name}
      >
        {chip}
      </DialogTrigger>
      <DialogContent className="sm:max-w-2xl">
        <DialogTitle className="truncate pr-8">{file.name}</DialogTitle>
        <Textarea
          aria-label="File contents"
          value={text ?? ""}
          disabled={text === undefined || saving}
          onChange={(event) => setText(event.target.value)}
          className="h-[min(50dvh,30rem)] resize-none font-mono text-sm"
        />
        {tooLong && (
          <p role="alert" className="text-sm text-destructive">
            Shorten the file to 80 KB or less.
          </p>
        )}
        <DialogFooter>
          <DialogClose render={<Button variant="outline" />}>Cancel</DialogClose>
          <Button
            disabled={!text?.trim() || tooLong || saving}
            onClick={async () => {
              if (!text) return;
              setSaving(true);
              try {
                await aui.composer.addAttachment(new File([text], file.name, { type: file.type }));
                await aui.attachment.remove();
              } catch {
                setSaving(false);
                toast.add({ type: "error", title: "Could not update the file." });
              }
            }}
          >
            Apply
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Picture({
  src,
  label,
  className,
}: {
  src: string | File;
  label: string;
  className: string;
}) {
  const bind = useCallback(
    (node: HTMLImageElement | null) => {
      if (!node || typeof src === "string") return undefined;
      const url = URL.createObjectURL(src);
      node.src = url;
      return () => URL.revokeObjectURL(url);
    },
    [src],
  );
  return (
    <img
      ref={bind}
      src={typeof src === "string" ? src : undefined}
      alt={label}
      className={className}
    />
  );
}

export function ImagePreview({
  src,
  label,
  small = false,
}: {
  src: string | File;
  label: string;
  small?: boolean;
}) {
  return (
    <Dialog>
      <DialogTrigger
        aria-label={"Open " + label}
        className="block max-w-full cursor-zoom-in overflow-hidden rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Picture
          src={src}
          label={label}
          className={cn(
            "max-h-96 w-auto max-w-full rounded-xl border object-contain",
            small && "size-16 rounded-lg object-cover",
          )}
        />
      </DialogTrigger>
      <DialogContent className="w-fit max-w-[95vw] p-3 pt-10 sm:max-w-[95vw]">
        <DialogTitle className="sr-only">{label}</DialogTitle>
        <Picture
          label={label}
          src={src}
          className="mx-auto max-h-[72dvh] max-w-[85vw] rounded-lg object-contain"
        />
        {typeof src === "string" && (
          <Button
            variant="outline"
            size="sm"
            render={<a aria-label="Download image" href={src} download={label} />}
            nativeButton={false}
          >
            Download image
          </Button>
        )}
      </DialogContent>
    </Dialog>
  );
}

function ComposerAttachment() {
  const file = useAuiState((s) => s.attachment.file);
  if (!file) return null;
  return (
    <AttachmentPrimitive.Root
      render={
        <Attachment
          orientation="vertical"
          className="w-fit max-w-full rounded-lg border-0 bg-transparent p-0!"
        />
      }
    >
      {isChatImage(file) ? (
        <AttachmentMedia className="w-auto! overflow-visible bg-transparent">
          <ImagePreview src={file} label={file.name} small />
        </AttachmentMedia>
      ) : (
        <EditableDocument file={file} />
      )}
      <AttachmentPrimitive.Remove
        render={
          <Button
            type="button"
            size="icon-xs"
            className="absolute -top-2 -right-2 rounded-full bg-card shadow-sm"
            variant="outline"
            aria-label={"Remove " + file.name}
          />
        }
      >
        <X />
      </AttachmentPrimitive.Remove>
    </AttachmentPrimitive.Root>
  );
}

export function ComposerAttachments() {
  const count = useAuiState((s) => s.composer.attachments.length);
  if (!count) return null;
  return (
    <AttachmentGroup className="flex max-h-36 flex-wrap gap-3 overflow-y-auto p-2">
      <ComposerPrimitive.Attachments>{() => <ComposerAttachment />}</ComposerPrimitive.Attachments>
    </AttachmentGroup>
  );
}

export function ComposerAddAttachment() {
  const count = useAuiState((s) => s.composer.attachments.length);
  return (
    <ComposerPrimitive.AddAttachment
      disabled={count >= maxAttachments}
      multiple
      render={
        <Button
          type="button"
          variant="ghost"
          size="icon-lg"
          className="rounded-full"
          aria-label="Attach files"
          title="Attach files"
        />
      }
    >
      <Plus className="size-5" />
    </ComposerPrimitive.AddAttachment>
  );
}
