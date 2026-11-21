import { NextRequest, NextResponse } from "next/server";
import { restoreBackup } from "@/lib/repositories/backups";
import { isAdminUser } from "@/lib/utils/permissions";
import { resolveRequestUser } from "@/lib/utils/request-user";

async function ensureAdmin(request: NextRequest) {
  const user = (await resolveRequestUser(request));
  if (!isAdminUser(user?.id)) {
    return NextResponse.json(
      { error: "FORBIDDEN", message: "只有系统管理员可以还原数据库。" },
      { status: 403 },
    );
  }
  return user;
}

export async function POST(
  request: NextRequest,
  { params }: { params: Promise<{ id: string }> },
) {
  const user = await ensureAdmin(request);
  if (user instanceof NextResponse) {
    return user;
  }
  const { id } = await params;
  if (!id) {
    return NextResponse.json(
      { error: "INVALID_ID", message: "缺少备份标识。" },
      { status: 400 },
    );
  }

  try {
    restoreBackup(id, { actor: user?.id });
    return NextResponse.json({ data: true });
  } catch (error) {
    return NextResponse.json(
      {
        error: "RESTORE_FAILED",
        message:
          error instanceof Error
            ? error.message
            : "还原失败，请稍后重试。",
      },
      { status: 500 },
    );
  }
}
