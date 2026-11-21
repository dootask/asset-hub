import { normalizeLocale } from "@/lib/i18n";
import { sendSystemBotMessage } from "@/lib/integrations/dootask-notifications-server";
import {
  listOverdueBorrowRecords,
  markBorrowRecordOverdueNotified,
} from "@/lib/repositories/borrow-records";
import { getAssetById } from "@/lib/repositories/assets";
import { buildAssetCard } from "@/lib/services/message-cards";
import { getNotifyBotClient } from "@/lib/services/notify-bot";

type NotifyOptions = {
  referenceDate?: string;
  serverOrigin?: string | null;
};

/** 给逾期未还的借用登记人发提醒；用通知机器人的令牌发送（定时任务没有当前用户） */
export async function sendBorrowOverdueNotifications(options: NotifyOptions = {}) {
  const overdue = listOverdueBorrowRecords(options.referenceDate);
  const client = getNotifyBotClient(options.serverOrigin);

  let sent = 0;
  const skipped: string[] = [];
  const errors: Array<{ id: string; message: string }> = [];

  for (const record of overdue) {
    if (record.overdueNotifiedAt || !record.notifyUserId || !client) {
      skipped.push(record.id);
      continue;
    }

    try {
      const lang = normalizeLocale(record.notifyLocale ?? undefined);
      const asset = getAssetById(record.assetId);
      const assetNo = asset?.assetNo ?? record.assetId;
      const borrower = record.borrower ?? record.notifyUserId;
      const lines = [
        lang === "zh" ? "**借用逾期提醒**" : "**Borrow Overdue Reminder**",
        lang === "zh"
          ? `- 资产：${record.assetName} (#${assetNo})`
          : `- Asset: ${record.assetName} (#${assetNo})`,
        lang === "zh" ? `- 借用人：${borrower}` : `- Borrower: ${borrower}`,
        record.plannedReturnDate
          ? lang === "zh"
            ? `- 计划归还：${record.plannedReturnDate}`
            : `- Planned Return: ${record.plannedReturnDate}`
          : undefined,
        lang === "zh" ? `- 当前状态：未归还` : `- Current Status: Not Returned`,
        buildAssetCard(
          record.assetId,
          lang === "zh"
            ? "查看详情：打开资产以归还或续借"
            : "Details: Open asset to return or extend",
        ),
      ].filter(Boolean);

      await sendSystemBotMessage({
        client,
        userId: record.notifyUserId,
        text: lines.join("\n"),
      });

      markBorrowRecordOverdueNotified(record.id);
      sent += 1;
    } catch (error) {
      errors.push({
        id: record.id,
        message: error instanceof Error ? error.message : "未知错误",
      });
    }
  }

  return {
    total: overdue.length,
    sent,
    skipped,
    errors,
  };
}
