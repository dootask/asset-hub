import { NextResponse } from "next/server";
import { resolveRequestUser } from "@/lib/utils/request-user";
import { isAdminUser } from "@/lib/utils/permissions";

const DEFAULT_FORBIDDEN_MESSAGE = "只有系统管理员可以访问该接口。";

export async function ensureAdminApiAccess(
  request: Request,
  message: string = DEFAULT_FORBIDDEN_MESSAGE,
) {
  const user = await resolveRequestUser(request);
  if (!isAdminUser(user?.id)) {
    return NextResponse.json(
      {
        error: "FORBIDDEN",
        message,
      },
      { status: 403 },
    );
  }
  return null;
}
