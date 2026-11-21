import { NextResponse } from "next/server";
import { resolveRequestUser } from "@/lib/utils/request-user";

export async function GET(request: Request) {
  const user = await resolveRequestUser(request);
  if (!user) {
    return NextResponse.json(
      {
        error: "UNAUTHORIZED",
        message: "缺少用户身份信息，请在 DooTask 中打开资产管理。",
      },
      { status: 401 },
    );
  }

  return NextResponse.json({
    data: {
      id: Number(user.id),
      nickname: user.nickname ?? "",
      email: user.email ?? "",
    },
  });
}
