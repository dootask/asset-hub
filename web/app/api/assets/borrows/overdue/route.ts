import { timingSafeEqual } from "node:crypto";
import { NextResponse } from "next/server";
import { appConfig } from "@/lib/config";
import { resolveServerFromRequest } from "@/lib/integrations/dootask-server-client";
import { listOverdueBorrowRecords } from "@/lib/repositories/borrow-records";
import { ensureAdminApiAccess } from "@/lib/server/api-guards";
import { sendBorrowOverdueNotifications } from "@/lib/services/borrow-overdue-notifications";
import { ensureNotifyBot } from "@/lib/services/notify-bot";
import { createDooTaskClientFromRequest } from "@/lib/utils/request-user";

export async function GET(request: Request) {
  const forbidden = await ensureAdminApiAccess(request);
  if (forbidden) return forbidden;
  const records = listOverdueBorrowRecords();
  return NextResponse.json({ data: records });
}

/** 定时任务（start.sh）带 x-cron-secret 调用 */
function isCronRequest(request: Request) {
  const expected = appConfig.cron.secret;
  const provided = request.headers.get("x-cron-secret");
  if (!expected || !provided) return false;
  const a = Buffer.from(provided);
  const b = Buffer.from(expected);
  return a.length === b.length && timingSafeEqual(a, b);
}

export async function POST(request: Request) {
  if (!isCronRequest(request)) {
    const forbidden = await ensureAdminApiAccess(
      request,
      "只有管理员可以触发逾期借用提醒。",
    );
    if (forbidden) return forbidden;
    await ensureNotifyBot(await createDooTaskClientFromRequest(request));
  }

  const { searchParams } = new URL(request.url);
  const referenceDate = searchParams.get("referenceDate") ?? undefined;

  const result = await sendBorrowOverdueNotifications({
    referenceDate,
    serverOrigin: resolveServerFromRequest(request),
  });

  return NextResponse.json({ data: result });
}
