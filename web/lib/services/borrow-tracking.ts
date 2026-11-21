import type { AssetOperation } from "@/lib/types/operation";
import { upsertBorrowRecord, markBorrowRecordReturned } from "@/lib/repositories/borrow-records";
import { extractOwnerFromOperationMetadata } from "@/lib/utils/asset-state";
import { extractOperationTemplateMetadata } from "@/lib/utils/operation-template";

export type BorrowOperationContext = {
  /** 逾期提醒的接收人（登记借用的用户）及其界面语言 */
  notifyUserId?: string | null;
  notifyLocale?: string | null;
};

function extractPlannedReturnDate(operation: AssetOperation) {
  const templateMetadata = extractOperationTemplateMetadata(
    operation.metadata ?? undefined,
  );
  const raw = templateMetadata?.values?.returnPlan;
  return typeof raw === "string" && raw.trim() ? raw.trim() : null;
}

export function handleBorrowOperationCreated(
  assetId: string,
  operation: AssetOperation,
  context?: BorrowOperationContext,
) {
  upsertBorrowRecord({
    assetId,
    borrowOperationId: operation.id,
    borrower:
      extractOwnerFromOperationMetadata(operation.metadata ?? undefined) ?? null,
    plannedReturnDate: extractPlannedReturnDate(operation),
    notifyUserId: context?.notifyUserId ?? null,
    notifyLocale: context?.notifyLocale ?? null,
  });
}

export function handleReturnOperationCreated(
  assetId: string,
  operation: AssetOperation,
) {
  markBorrowRecordReturned(assetId, operation.id);
}

