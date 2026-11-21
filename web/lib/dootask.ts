"use client";

import { isHosted } from "@dootask/tools";

// @dootask/tools（2.x）适配：在 DooTask 里以微应用窗口运行时 isHosted() 为 true；
// 直接用浏览器打开（本地开发）时为 false，请求不带应用令牌。

let hostedPromise: Promise<boolean> | null = null;

/** 是否运行在 DooTask 里（结果缓存，只握手一次；服务端渲染阶段恒为 false） */
export function hosted(): Promise<boolean> {
  if (typeof window === "undefined") return Promise.resolve(false);
  hostedPromise ??= isHosted().catch(() => false);
  return hostedPromise;
}
