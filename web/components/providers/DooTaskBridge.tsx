"use client";

import { useEffect } from "react";
import { useTheme } from "next-themes";
import { getTheme, getUserInfo, onThemeChange } from "@dootask/tools";
import { hosted } from "@/lib/dootask";
import {
  dispatchAuthEvent,
  setStoredAuth,
  setStoredLocale,
  type StoredAuth,
} from "@/lib/utils/auth-storage";

/** 在 DooTask 里时同步当前用户（供界面展示与权限判断），主题实时跟随 DooTask */
export default function DooTaskBridge({ locale }: { locale?: string } = {}) {
  const { setTheme } = useTheme();
  useEffect(() => {
    let cancelled = false;
    let offTheme: (() => void) | null = null;

    async function sync() {
      if (!(await hosted()) || cancelled) return;
      try {
        const [theme, user] = await Promise.all([getTheme(), getUserInfo()]);
        if (cancelled) return;
        setTheme(theme);
        offTheme = onThemeChange(setTheme);

        const authPayload: StoredAuth = {
          userId: String(user.userid),
          nickname: user.nickname,
          email: user.email,
          locale,
        };
        setStoredAuth(authPayload);
        setStoredLocale(locale ?? null);
        dispatchAuthEvent(authPayload);
      } catch (error) {
        console.error("Failed to sync with DooTask", error);
      }
    }

    void sync();
    return () => {
      cancelled = true;
      offTheme?.();
    };
  }, [setTheme, locale]);

  return null;
}
