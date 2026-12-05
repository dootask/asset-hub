import type { DooTaskClient } from "@dootask/tools";
import { appConfig } from "@/lib/config";
import {
  createDooTaskClientFromContext,
  resolveServerFromRequest,
} from "@/lib/integrations/dootask-server-client";

export interface RequestUser {
  id: string;
  nickname?: string;
  email?: string;
  /** 是否为 DooTask 系统管理员（users/info 的 identity 含 admin） */
  isSystemAdmin?: boolean;
  /** DooTask 签发的应用令牌，用于以当前用户身份调用 DooTask */
  token?: string;
  locale?: string;
}

const CACHE_TTL_MS = 60_000;
const verified = new Map<
  string,
  {
    user: Pick<RequestUser, "id" | "nickname" | "email" | "isSystemAdmin">;
    expiresAt: number;
  }
>();

function bearerToken(request: Request) {
  const header = request.headers.get("authorization") ?? "";
  const match = /^Bearer\s+(.+)$/i.exec(header.trim());
  return match ? match[1].trim() : null;
}

function sweep(now: number) {
  for (const [token, entry] of verified) {
    if (entry.expiresAt <= now) verified.delete(token);
  }
}

/**
 * 当前请求的用户：前端在 DooTask 里请求时带 `Authorization: Bearer <应用令牌>`，
 * 这里向 DooTask 验证令牌得到用户（60 秒缓存），不信任客户端自报的用户 ID。
 * 非生产环境没带令牌时（本地直接打开）回退到第一个管理员，便于开发调试。
 */
export async function resolveRequestUser(
  request: Request,
): Promise<RequestUser | null> {
  const locale = request.headers.get("x-user-locale")?.trim() || undefined;
  const token = bearerToken(request);
  if (!token) {
    const fallback = appConfig.permissions.adminUserIds[0];
    if (process.env.NODE_ENV !== "production" && fallback !== undefined) {
      return { id: String(fallback), isSystemAdmin: true, locale };
    }
    return null;
  }

  const now = Date.now();
  sweep(now);
  const cached = verified.get(token);
  if (cached) {
    return { ...cached.user, token, locale };
  }

  const client = createDooTaskClientFromContext({
    token,
    serverOrigin: resolveServerFromRequest(request),
  });
  if (!client) return null;
  try {
    const info = await client.getUserInfo();
    if (!info?.userid) return null;
    const identity = (info as { identity?: unknown }).identity;
    const user = {
      id: String(info.userid),
      nickname: info.nickname,
      email: info.email,
      isSystemAdmin: Array.isArray(identity) && identity.includes("admin"),
    };
    verified.set(token, { user, expiresAt: now + CACHE_TTL_MS });
    return { ...user, token, locale };
  } catch {
    return null;
  }
}

/** 以当前请求用户身份调用 DooTask 的客户端；请求没带有效令牌时返回 null */
export async function createDooTaskClientFromRequest(
  request: Request,
): Promise<DooTaskClient | null> {
  const user = await resolveRequestUser(request);
  return createDooTaskClientFromContext({
    token: user?.token,
    serverOrigin: resolveServerFromRequest(request),
  });
}
