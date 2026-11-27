import Link from "next/link";
import type { Metadata } from "next";
import ConsumableFilters from "@/components/consumables/ConsumableFilters";
import ConsumableTable from "@/components/consumables/ConsumableTable";
import ListPagination from "@/components/layout/ListPagination";
import PageHeader from "@/components/layout/PageHeader";
import { listConsumableCategories } from "@/lib/repositories/consumable-categories";
import AdminOnly from "@/components/auth/AdminOnly";
import {
  getConsumableStockStats,
  listConsumables,
  type ConsumableListResult,
} from "@/lib/repositories/consumables";
import { CONSUMABLE_STATUSES, type ConsumableStatus } from "@/lib/types/consumable";
import { listCompanies } from "@/lib/repositories/companies";

type PageParams = {
  locale: string;
};

type SearchParams = Record<string, string | string[] | undefined>;

interface PageProps {
  params: Promise<PageParams>;
  searchParams?: Promise<SearchParams>;
}

export const metadata: Metadata = {
  title: "耗材列表 - Asset Hub",
};

function ensureSingle(value?: string | string[] | null) {
  if (!value) return undefined;
  return Array.isArray(value) ? value[0] : value;
}

function parseStatus(value?: string | null) {
  if (!value) return undefined;
  const normalized = value.split(",").map((entry) => entry.trim());
  const filtered = normalized.filter(
    (entry): entry is ConsumableStatus =>
      CONSUMABLE_STATUSES.includes(entry as ConsumableStatus),
  );
  return filtered.length ? filtered : undefined;
}

export default async function ConsumableListPage({
  params,
  searchParams,
}: PageProps) {
  const [resolvedParams, resolvedSearchParams = {}] = await Promise.all([
    params,
    searchParams,
  ]);
  const { locale } = resolvedParams;
  const isChinese = locale === "zh";

  const categories = listConsumableCategories();
  const companies = listCompanies();
  const stockStats = getConsumableStockStats();
  const pageParam = Number(ensureSingle(resolvedSearchParams.page));
  const page = Number.isNaN(pageParam) ? 1 : Math.max(pageParam, 1);
  const query = {
    search: ensureSingle(resolvedSearchParams.search),
    category: ensureSingle(resolvedSearchParams.category),
    companyCode: ensureSingle(resolvedSearchParams.company),
    status: parseStatus(ensureSingle(resolvedSearchParams.status)),
    page,
    pageSize: 10,
  };
  const result: ConsumableListResult = listConsumables(query);
  const totalPages = Math.max(1, Math.ceil(result.total / result.pageSize));

  const buildPageLink = (target: number) => {
    const params = new URLSearchParams();
    Object.entries(resolvedSearchParams).forEach(([key, value]) => {
      if (Array.isArray(value)) {
        value.forEach((entry) => entry && params.append(key, entry));
      } else if (typeof value === "string" && value) {
        params.set(key, value);
      }
    });
    params.set("page", String(target));
    return `?${params.toString()}`;
  };

  const withLocale = (path: string) => `/${locale}${path}`;
  const lowStockTotal = stockStats.lowStock + stockStats.outOfStock;
  const lowStockFilterHref = withLocale("/consumables/alerts");
  const categoryLookup = new Map(
    categories.map((category) => [
      category.code,
      isChinese ? category.labelZh : category.labelEn,
    ]),
  );

  return (
    <div className="space-y-6">
      <PageHeader
        locale={locale}
        items={[
          {
            href: `/${locale}/consumables`,
            labelZh: "耗材管理",
            labelEn: "Consumables",
          },
          {
            labelZh: "耗材列表",
            labelEn: "Consumable List",
          },
        ]}
        title={isChinese ? "耗材列表" : "Consumable List"}
        description={
          isChinese
            ? "查看耗材库存、状态与安全库存情况。"
            : "Monitor consumable stock levels and status."
        }
        actions={
          <AdminOnly>
            <div className="flex flex-wrap items-center gap-2">
              <Link
                href={withLocale("/consumables/new")}
                className="inline-flex h-8 items-center justify-center whitespace-nowrap rounded-md px-4 text-sm font-medium transition-colors pointer-coarse:h-10 pointer-coarse:rounded-lg bg-primary text-primary-foreground hover:bg-brand-hover"
              >
                {isChinese ? "新增耗材" : "New Consumable"}
              </Link>
              <Link
                href={withLocale("/consumables/import-export")}
                className="inline-flex h-8 items-center justify-center whitespace-nowrap rounded-md px-4 text-sm font-medium transition-colors pointer-coarse:h-10 pointer-coarse:rounded-lg bg-fill-button text-foreground hover:bg-fill-button-hover"
              >
                {isChinese ? "导入 / 导出" : "Import / Export"}
              </Link>
              <Link
                href={withLocale("/consumables/settings")}
                className="inline-flex h-8 items-center justify-center whitespace-nowrap rounded-md px-4 text-sm font-medium transition-colors pointer-coarse:h-10 pointer-coarse:rounded-lg bg-fill-button text-foreground hover:bg-fill-button-hover"
              >
                {isChinese ? "类别管理" : "Categories"}
              </Link>
              <Link
                href={withLocale("/consumables/recycle-bin")}
                className="inline-flex h-8 items-center justify-center whitespace-nowrap rounded-md px-4 text-sm font-medium transition-colors pointer-coarse:h-10 pointer-coarse:rounded-lg bg-fill-button text-foreground hover:bg-fill-button-hover"
              >
                {isChinese ? "回收站" : "Recycle Bin"}
              </Link>
            </div>
          </AdminOnly>
        }
      />

      <ConsumableFilters locale={locale} categories={categories} companies={companies} />

      {lowStockTotal > 0 && (
        <div className="rounded-2xl bg-warning-soft px-4 py-4 text-sm text-warning-text">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <p className="text-base font-semibold">
                {isChinese ? "低库存预警" : "Low Stock Alert"}
              </p>
              <p>
                {isChinese
                  ? `有 ${lowStockTotal} 个耗材低于安全库存或缺货，请及时补货。`
                  : `${lowStockTotal} consumables are below safety stock or out of stock.`}
              </p>
            </div>
            <Link
              href={lowStockFilterHref}
              className="inline-flex h-7 items-center justify-center rounded-full bg-fill-button px-4 text-xs font-medium text-warning-text transition-colors hover:bg-fill-button-hover pointer-coarse:h-9"
            >
              {isChinese ? "查看明细" : "View items"}
            </Link>
          </div>
        </div>
      )}

      <ConsumableTable
        locale={locale}
        consumables={result.items}
        companyLookup={new Map(companies.map((company) => [company.code, company.name]))}
        categoryLookup={categoryLookup}
      />

      {result.total > 0 && (
        <div className="flex flex-col gap-3 p-4 text-sm text-muted-foreground md:flex-row md:items-center md:justify-between rounded-2xl bg-block">
          <p className="shrink-0">
            {isChinese ? `共 ${result.total} 条记录` : `${result.total} records total`}
          </p>
          <ListPagination
            currentPage={result.page}
            totalPages={totalPages}
            getHref={buildPageLink}
            locale={locale}
            className="md:justify-end"
          />
        </div>
      )}
    </div>
  );
}
