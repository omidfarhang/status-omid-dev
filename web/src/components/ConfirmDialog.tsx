import * as Dialog from "@radix-ui/react-dialog";
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

type Confirm = (message: string, options?: { action?: string; opener?: HTMLElement | null }) => Promise<boolean>;
const ConfirmContext = createContext<Confirm | null>(null);

export function useConfirm() {
  const confirm = useContext(ConfirmContext);
  if (!confirm) throw new Error("Confirmation requires ConfirmDialogProvider");
  return confirm;
}

export function ConfirmDialogProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [request, setRequest] = useState<{ message: string; action?: string } | null>(null);
  const pending = useRef<((accepted: boolean) => void) | null>(null);
  const opener = useRef<HTMLElement | null>(null);
  const cancelButton = useRef<HTMLButtonElement>(null);

  useEffect(() => () => {
    pending.current?.(false);
    pending.current = null;
  }, []);

  const confirm: Confirm = (message, options) => {
    if (pending.current) return Promise.resolve(false);
    opener.current = options?.opener ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null);
    return new Promise((resolve) => {
      pending.current = resolve;
      setRequest({ message, action: options?.action });
    });
  };

  function settle(accepted: boolean) {
    const resolve = pending.current;
    pending.current = null;
    setRequest(null);
    resolve?.(accepted);
  }

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      {request ? (
        <Dialog.Root open onOpenChange={(open) => { if (!open) settle(false); }}>
          <Dialog.Portal>
            <Dialog.Overlay className="ui-dialog-overlay" />
            <Dialog.Content
              className="ui-dialog p-4"
              role="alertdialog"
              onPointerDownOutside={(event) => event.preventDefault()}
              onOpenAutoFocus={(event) => {
                event.preventDefault();
                cancelButton.current?.focus();
              }}
              onCloseAutoFocus={(event) => {
                event.preventDefault();
                const target = opener.current;
                if (target?.isConnected && target !== document.body) target.focus();
                else document.querySelector<HTMLElement>("main h1[tabindex='-1']")?.focus();
              }}
            >
              <Dialog.Title className="text-base font-semibold">{request.action ?? t("dialogs.delete")}</Dialog.Title>
              <Dialog.Description className="mt-2 text-sm text-[var(--fg-muted)]">{request.message}</Dialog.Description>
              <div className="mt-4 flex flex-wrap justify-end gap-2">
                <Dialog.Close asChild>
                  <button ref={cancelButton} type="button" className="ui-button">{t("assignment.cancel")}</button>
                </Dialog.Close>
                <button type="button" className={`ui-button ${request.action ? "ui-button-primary" : "ui-button-danger"}`} onClick={() => settle(true)}>
                  {request.action ?? t("dialogs.delete")}
                </button>
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
      ) : null}
    </ConfirmContext.Provider>
  );
}
