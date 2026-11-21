import { NextResponse } from "next/server";
import { serveDownloadLink } from "@/lib/server/download-link";

type RouteContext = { params: Promise<{ id: string }> };

export async function GET(_request: Request, { params }: RouteContext) {
  const { id } = await params;
  const response = await serveDownloadLink(id);
  if (response) return response;
  return NextResponse.json(
    { error: "NOT_FOUND", message: "下载链接已失效，请重新下载" },
    { status: 404 },
  );
}
