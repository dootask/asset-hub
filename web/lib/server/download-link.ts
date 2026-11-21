import { randomUUID } from "node:crypto";

// 一次性下载链接：宿主（DooTask 各端原生下载）请求文件时不带应用令牌，
// 所以先由带令牌的请求登记要下载的接口路径，换回 60 秒有效的随机链接；
// 访问链接时服务端以登记时的身份在本机代为请求原接口并转发文件，原接口照常校验身份。

const TTL_MS = 60_000;
const API_PREFIX = "/apps/asset-hub/api/";
const LINK_PREFIX = `${API_PREFIX}downloads/`;

type Entry = {
  path: string;
  authorization: string | null;
  locale: string | null;
  expiresAt: number;
};

const links = new Map<string, Entry>();

function sweep(now: number) {
  for (const [id, entry] of links) {
    if (entry.expiresAt <= now) links.delete(id);
  }
}

/** 只允许本插件的接口（不含下载链接自身），避免被用来请求任意地址 */
export function isDownloadablePath(path: string) {
  return (
    path.startsWith(API_PREFIX) &&
    !path.startsWith(LINK_PREFIX) &&
    !path.includes("..") &&
    !path.includes("//")
  );
}

export function createDownloadLink(path: string, request: Request) {
  const now = Date.now();
  sweep(now);
  const id = randomUUID();
  links.set(id, {
    path,
    authorization: request.headers.get("authorization"),
    locale: request.headers.get("x-user-locale"),
    expiresAt: now + TTL_MS,
  });
  return `${LINK_PREFIX}${id}`;
}

const FORWARDED_HEADERS = [
  "content-type",
  "content-disposition",
  "content-length",
] as const;

export async function serveDownloadLink(id: string): Promise<Response | null> {
  const now = Date.now();
  sweep(now);
  const entry = links.get(id);
  if (!entry) return null;

  const headers = new Headers();
  if (entry.authorization) headers.set("authorization", entry.authorization);
  if (entry.locale) headers.set("x-user-locale", entry.locale);
  const origin = `http://127.0.0.1:${process.env.PORT ?? 3000}`;
  const upstream = await fetch(`${origin}${entry.path}`, { headers });

  const out = new Headers();
  for (const name of FORWARDED_HEADERS) {
    const value = upstream.headers.get(name);
    if (value) out.set(name, value);
  }
  return new Response(upstream.body, { status: upstream.status, headers: out });
}
