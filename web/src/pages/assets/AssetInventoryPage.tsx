import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import AssetInventoryPageClient from "@/components/assets/AssetInventoryPageClient";
import { useRefreshCounter } from "@/lib/compat/navigation";
import { getApiClient } from "@/lib/http/client";
import type { InventoryTask } from "@/lib/types/inventory";

export default function AssetInventoryPage() {
  const { locale = "en" } = useParams();
  const isChinese = locale === "zh";
  const refreshTick = useRefreshCounter();
  const [tasks, setTasks] = useState<InventoryTask[]>([]);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      try {
        const client = await getApiClient();
        const res = await client.get<{ data: InventoryTask[] }>(
          "/apps/asset-hub/api/assets/inventory-tasks",
          { headers: { "Cache-Control": "no-cache" } },
        );
        if (!cancelled) setTasks(res.data.data ?? []);
      } catch {
        if (!cancelled) setTasks([]);
      } finally {
        if (!cancelled) setLoaded(true);
      }
    }
    void load();
    return () => {
      cancelled = true;
    };
  }, [refreshTick]);

  if (!loaded) {
    return (
      <div className="p-12 text-center text-sm text-muted-foreground rounded-2xl bg-block">
        {isChinese ? "加载中..." : "Loading..."}
      </div>
    );
  }
  return <AssetInventoryPageClient locale={locale} tasks={tasks} />;
}
