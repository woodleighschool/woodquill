import { digest, upload } from "@woodleighschool/bloby-client";

import { createUpload, unwrap } from "@lib/api";

const maxBytes = 4 * 1024 * 1024;
export const maxAttachments = 4;
export const maxMessageLength = 8000;
export const maxDocumentBytes = 80_000;
export const documentTypes = ".md,.markdown,.txt,.pdf";
export const imageTypes = "image/jpeg,image/png,image/webp";
export const resourceTypes = documentTypes + "," + imageTypes;

export function isChatImage(file: File) {
  return file.type.startsWith("image/") || /\.(jpe?g|png|webp)$/i.test(file.name);
}

export function messageTooLong(text: string) {
  return text.length > maxMessageLength && Array.from(text).length > maxMessageLength;
}

export function validFileSize(file: File) {
  return file.size > 0 && file.size <= maxBytes;
}

export async function uploadFile(setId: number, file: File, signal?: AbortSignal) {
  if (!validFileSize(file)) throw new Error("Choose a non-empty file up to 4 MB.");
  const content = await digest(file, { signal });
  const item = await unwrap(
    createUpload({ path: { set_id: setId }, body: { filename: file.name, content }, signal }),
  );
  if (item.upload.strategy !== "direct-put") throw new Error("This upload method is unavailable.");
  if (import.meta.env.DEV) {
    // Keep the session cookie and the signed transfer on the Vite origin.
    const { pathname, search } = new URL(item.upload.target.url);
    item.upload.target.url = pathname + search;
  }
  await upload({ ...item.upload, blob: file, signal });
  return item.id;
}

// Keep source files verbatim. A chat photo can be a smaller copy when the
// camera exceeds the server's size or pixel limits.
export async function chatImage(file: File): Promise<File> {
  const bitmap = await createImageBitmap(file).catch(() => {
    throw new Error(`Could not read ${file.name}. Choose a PNG, JPEG or WebP image.`);
  });
  try {
    const { width, height } = bitmap;
    const longest = Math.max(width, height);
    if (file.size <= maxBytes && longest <= 4096 && width * height <= 12_500_000) return file;
    const scale = Math.min(1, 2048 / longest);
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, Math.round(width * scale));
    canvas.height = Math.max(1, Math.round(height * scale));
    const context = canvas.getContext("2d");
    if (!context) throw new Error(`Could not resize ${file.name}.`);
    context.fillStyle = "white";
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
    const blob = await new Promise<Blob | null>((resolve) =>
      canvas.toBlob(resolve, "image/jpeg", 0.9),
    );
    if (!blob || blob.size > maxBytes) throw new Error(`Choose a smaller copy of ${file.name}.`);
    return new File([blob], file.name.replace(/\.[^.]+$/u, "") + ".jpg", { type: blob.type });
  } finally {
    bitmap.close();
  }
}
