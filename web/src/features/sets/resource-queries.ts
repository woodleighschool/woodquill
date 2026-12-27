import { useMutation, useQueryClient } from "@tanstack/react-query";

import { chatKeys } from "@features/chat/queries";
import { libraryQuery } from "@features/sets/queries";
import {
  ApiError,
  createResource,
  removeResource,
  replaceResource,
  unwrap,
  type Material,
  type Resource,
} from "@lib/api";
import { uploadFile, validFileSize } from "@lib/uploads";

export class UploadError extends Error {
  readonly retry: File[];

  constructor(message: string, retry: File[]) {
    super(message);
    this.retry = retry;
  }
}

export function useSaveResource(
  setId: number,
  id?: number,
  onAdded?: (resource: Resource) => void,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: Material | File[]) => {
      const items = Array.isArray(input) ? input : [input];
      let latest: Resource | undefined;
      const failures: File[] = [];
      const errors: string[] = [];
      for (const item of items) {
        try {
          const body = item instanceof File ? { upload_id: await uploadFile(setId, item) } : item;
          latest = id
            ? await unwrap(replaceResource({ path: { set_id: setId, id }, body }))
            : await unwrap(createResource({ path: { set_id: setId }, body }));
          if (!id && latest.readable) onAdded?.(latest);
        } catch (error) {
          if (!(item instanceof File)) throw error;
          if (
            validFileSize(item) &&
            (!(error instanceof ApiError) || error.status >= 500 || error.status === 429)
          ) {
            failures.push(item);
          }
          errors.push(
            item.name + " - " + (error instanceof Error ? error.message : "Upload failed."),
          );
        }
      }
      if (errors.length) {
        const summary =
          items.length > 1
            ? `Added ${items.length - errors.length} of ${items.length} files.\n`
            : "";
        throw new UploadError(summary + errors.join("\n"), failures);
      }
      return items.length === 1 ? latest : undefined;
    },
    meta: { inlineError: true },
    // A batch can include both successful uploads and retryable failures.
    onSettled: () => queryClient.invalidateQueries(libraryQuery(setId)),
  });
}

export function useRemoveResource(setId: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => unwrap(removeResource({ path: { set_id: setId, id } })),
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries(libraryQuery(setId)),
        queryClient.invalidateQueries({ queryKey: chatKeys.details }),
      ]);
    },
  });
}
