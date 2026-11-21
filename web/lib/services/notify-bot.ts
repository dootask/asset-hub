import type { DooTaskClient } from "@dootask/tools";
import { createDooTaskClientFromContext } from "@/lib/integrations/dootask-server-client";
import {
  getSystemSetting,
  upsertSystemSettings,
} from "@/lib/repositories/system-settings";

// 通知机器人：定时任务（逾期提醒）没有当前用户的应用令牌，借一个 DooTask 机器人的令牌调用 DooTask。
// 有用户操作时（登记借用、管理员手动触发提醒）用其应用令牌确保机器人存在：
// 复用同名机器人或新建，再私聊发送 /token 从机器人回复里取令牌，存进 system_settings。

const BOT_NAME = "资产管理";
const TOKEN_POLL_TIMES = 6;
const TOKEN_POLL_INTERVAL_MS = 1500;

let ensuring: Promise<void> | null = null;

const delay = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/** 通知机器人的客户端；还没有机器人时返回 null */
export function getNotifyBotClient(serverOrigin?: string | null): DooTaskClient | null {
  return createDooTaskClientFromContext({
    token: getSystemSetting("notifyBotToken"),
    serverOrigin,
  });
}

async function findOrCreateBot(client: DooTaskClient) {
  const { list } = await client.getBotList();
  const existing = list.find((bot) => bot.name === BOT_NAME);
  if (existing) return existing.id;
  const created = await client.createBot({ name: BOT_NAME });
  return created.id;
}

async function fetchBotToken(client: DooTaskClient, botId: number) {
  const sent = await client.sendMessageToUser<{ dialog_id?: number }>({
    userid: botId,
    text: "/token",
  });
  const dialogId = Number(sent?.dialog_id);
  if (!dialogId) return null;
  for (let i = 0; i < TOKEN_POLL_TIMES; i += 1) {
    await delay(TOKEN_POLL_INTERVAL_MS);
    const { list } = await client.getMessageList({ dialog_id: dialogId, take: 10 });
    const reply = list.find(
      (message) =>
        message.type === "template" &&
        message.msg?.type === "/token" &&
        message.msg?.data?.token,
    );
    if (reply) return String(reply.msg.data.token);
  }
  return null;
}

async function createNotifyBot(operator: DooTaskClient) {
  try {
    const botId = await findOrCreateBot(operator);
    const token = await fetchBotToken(operator, botId);
    if (!token) {
      console.error("[asset-hub] notify bot: failed to fetch bot token");
      return;
    }
    upsertSystemSettings({
      notifyBotUserId: String(botId),
      notifyBotToken: token,
    });
  } catch (error) {
    console.error("[asset-hub] notify bot: failed to ensure bot", error);
  }
}

/** 还没有通知机器人时，用操作人的应用令牌创建；失败只记日志 */
export async function ensureNotifyBot(operator: DooTaskClient | null) {
  if (!operator || getSystemSetting("notifyBotToken")) return;
  ensuring ??= createNotifyBot(operator).finally(() => {
    ensuring = null;
  });
  await ensuring;
}
