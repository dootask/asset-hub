import { NextResponse } from "next/server";
import {
  createDownloadLink,
  isDownloadablePath,
} from "@/lib/server/download-link";
import { resolveRequestUser } from "@/lib/utils/request-user";

/** 登记要下载的接口路径，返回 60 秒有效的下载链接（见 lib/server/download-link） */
export async function POST(request: Request) {
  const user = await resolveRequestUser(request);
  if (!user) {
    return NextResponse.json(
      { error: "UNAUTHORIZED", message: "缺少用户身份信息，请在 DooTask 中打开资产管理。" },
      { status: 401 },
    );
  }

  const body = (await request.json().catch(() => null)) as { path?: unknown } | null;
  const path = typeof body?.path === "string" ? body.path : "";
  if (!isDownloadablePath(path)) {
    return NextResponse.json(
      { error: "INVALID_PATH", message: "不支持下载该地址" },
      { status: 400 },
    );
  }

  return NextResponse.json({ data: { url: createDownloadLink(path, request) } });
}
