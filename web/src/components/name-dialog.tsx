import { revalidateLogic, useForm } from "@tanstack/react-form";
import { useState, type ReactNode } from "react";

import { FormActions } from "@components/form-actions";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@components/ui/dialog";
import { FieldError, FieldGroup } from "@components/ui/field";
import { Input } from "@components/ui/input";
import { ValidatedFormField } from "@components/validated-form-field";
import { useOverlay } from "@hooks/use-overlay";
import { requiredString } from "@lib/form-validation";

export function NameDialog({
  title,
  label,
  initial = "",
  children,
  action,
  maxLength = 100,
  onSave,
  close,
}: {
  title: string;
  label: string;
  initial?: string;
  children?: ReactNode;
  action: string;
  maxLength?: number;
  onSave: (name: string) => Promise<unknown>;
  close: () => void;
}) {
  const dialog = useOverlay(close);
  const [error, setError] = useState<string>();
  const form = useForm({
    defaultValues: { name: initial },
    validationLogic: revalidateLogic({ mode: "submit", modeAfterSubmission: "change" }),
    onSubmit: async ({ value }) => {
      setError(undefined);
      try {
        await onSave(value.name.trim());
        dialog.onOpenChange(false);
      } catch (err) {
        setError(err instanceof Error ? err.message : "Could not save changes.");
      }
    },
  });
  return (
    <Dialog {...dialog}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] gap-5 overflow-y-auto overscroll-contain p-6">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <FieldGroup className="gap-5">
          <form
            noValidate
            onSubmit={(event) => {
              event.preventDefault();
              if (!form.state.isSubmitting) void form.handleSubmit();
            }}
          >
            <form.Field name="name" validators={{ onDynamic: requiredString(label) }}>
              {(field) => (
                <ValidatedFormField field={field} label={label} htmlFor="new-name" required>
                  {(control) => (
                    <>
                      <Input
                        {...control}
                        onFocus={(event) => event.currentTarget.select()}
                        required
                        maxLength={maxLength}
                        aria-invalid={error ? true : control["aria-invalid"]}
                        aria-describedby={error ? "name-error" : undefined}
                        value={field.state.value}
                        onBlur={field.handleBlur}
                        onChange={(event) => {
                          setError(undefined);
                          field.handleChange(event.target.value);
                        }}
                      />
                      {error && (
                        <FieldError id="name-error" className="first-letter:uppercase">
                          {error}
                        </FieldError>
                      )}
                    </>
                  )}
                </ValidatedFormField>
              )}
            </form.Field>
          </form>
          {children}
        </FieldGroup>
        <FormActions form={form} submitLabel={action} onCancel={() => dialog.onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  );
}
