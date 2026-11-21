import { NextRequest, NextResponse } from "next/server";
import { deleteBackup } from "@/lib/repositories/backups";
import { isAdminUser } from "@/lib/utils/permissions";
import { resolveRequestUser } from "@/lib/utils/request-user";

async function ensureAdmin(request: NextRequest) {
  const user = (await resolveRequestUser(request));
  if (!isAdminUser(user?.id)) {
    return NextResponse.json(
      { error: "FORBIDDEN", message: "只有系统管理员可以管理数据库备份。" },
      { status: 403 },
    );
  }
  return null;
}

export async function DELETE(
  request: NextRequest,
  { params }: { params: Promise<{ id: string }> },
) {
  const forbidden = await ensureAdmin(request);
  if (forbidden) return forbidden;
  const { id } = await params;
  if (!id) {
    return NextResponse.json(
      { error: "INVALID_ID", message: "缺少备份标识。" },
      { status: 400 },
    );
  }

  try {
    deleteBackup(id);
    return NextResponse.json({ data: true });
  } catch (error) {
    return NextResponse.json(
      {
        error: "DELETE_FAILED",
        message:
          error instanceof Error
            ? error.message
            : "删除备份失败，请稍后重试。",
      },
      { status: 500 },
    );
  }
}
