// 消息里的应用卡片：DooTask 点击后打开资产管理的首页入口并带上 query，
// proxy.ts 再按 ?asset= / ?approval= 转到对应详情页。

function escapeAttribute(value: string) {
  return value.replace(/&/g, "&amp;").replace(/'/g, "&#39;");
}

function buildCard(query: Record<string, string>, label: string) {
  const json = escapeAttribute(JSON.stringify(query));
  return `> <div class="open-micro-app" data-app-id="asset-hub" data-app-key="home" data-app-query='${json}'>${label}</div>`;
}

export function buildAssetCard(assetId: string | number, label: string) {
  return buildCard({ asset: String(assetId) }, label);
}

export function buildApprovalCard(approvalId: string | number, label: string) {
  return buildCard({ approval: String(approvalId) }, label);
}
