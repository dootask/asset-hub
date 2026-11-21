import { useEffect } from "react"
import { onBeforeClose } from "@dootask/tools"

// 弹窗打开时登记一个「关闭器」：DooTask 要关闭窗口（移动端返回 / 滑动手势 / 关闭按钮）时
// 先关栈顶弹窗并阻止关闭；没有弹窗时放行。多弹窗叠加按后进先出关闭。
const handlers: (() => void)[] = []
let registered = false

function ensureRegistered() {
  if (registered || typeof window === "undefined") return
  registered = true
  onBeforeClose(() => {
    const handler = handlers.pop()
    if (!handler) return true
    handler()
    return false
  })
}

export function useInterceptBack(handler?: () => void) {
  useEffect(() => {
    if (!handler) return
    ensureRegistered()
    handlers.push(handler)
    return () => {
      const index = handlers.indexOf(handler)
      if (index >= 0) handlers.splice(index, 1)
    }
  }, [handler])
}
