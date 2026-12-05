import { appConfig } from "@/lib/config";
import { normalizeUserId } from "@/lib/utils/user-id";

export type AdminCheckTarget =
  | string
  | number
  | { id?: string | number | null; isSystemAdmin?: boolean }
  | null
  | undefined;

export function isAdminUser(
  target?: AdminCheckTarget,
  isSystemAdmin?: boolean,
) {
  const whitelist = appConfig.permissions.adminUserIds;
  const userId = target && typeof target === "object" ? target.id : target;
  const normalized = normalizeUserId(userId);
  if (normalized === null) {
    return false;
  }
  // 配置了管理员名单时仅名单内为管理员；留空时回退 DooTask 系统管理员。
  if (whitelist.length > 0) {
    return whitelist.includes(normalized);
  }
  if (typeof isSystemAdmin === "boolean") {
    return isSystemAdmin;
  }
  return Boolean(target && typeof target === "object" && target.isSystemAdmin);
}

export function isApproverUser(userId?: string | number | null) {
  const whitelist = appConfig.permissions.approverUserIds;
  if (!whitelist || whitelist.length === 0) {
    return false;
  }
  const normalized = normalizeUserId(userId);
  if (normalized === null) {
    return false;
  }
  return whitelist.includes(normalized);
}

export function canApproveUser(
  target?: AdminCheckTarget,
  isSystemAdmin?: boolean,
) {
  if (isAdminUser(target, isSystemAdmin)) {
    return true;
  }
  const userId = target && typeof target === "object" ? target.id : target;
  return isApproverUser(userId);
}
