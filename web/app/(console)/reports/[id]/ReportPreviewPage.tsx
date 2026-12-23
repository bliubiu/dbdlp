'use client';

/**
 * dbdlp 控制台 · P10 报告预览（客户端部分）
 *
 * 报告居中（--container-report），左侧章节锚点 + 右侧正文；
 * 章节顺序对齐 HTML 审计报告八章节结构。
 */

import * as React from 'react';
import { usePathId } from '@/lib/route';
import { Alert, Skeleton } from '@/components/ui/primitives';
import { useReportPreviewStore } from '@/stores/useReportPreviewStore';
import { useReportStore } from '@/stores/useReportStore';
import { getDashboardSummary, listReports } from '@/services/system';
import { getTask } from '@/services/tasks';
import { listFindings } from '@/services/findings';
import {
  PrintToolbar,
  ReportAnchorNav,
  ReportAppendix,
  ReportChartSet,
  ReportSummaryKpis,
  RiskListTable,
} from '@/components/business/report-preview';
import type { ColumnFinding, DashboardSummary, ReportArtifact, ScanTask } from '@/types/api';

/** 分页拉取上限（后端 limit 最大 200） */
const PAGE_LIMIT = 200;

/** 报告产物下载扩展名映射 */
const REPORT_EXT: Record<string, string> = { html: 'html', excel: 'xlsx', json: 'json' };

/** 按产物 ID 分页查找报告产物，避免报告总数超过单页上限时误报「报告不存在」。 */
async function findReportArtifact(id: string): Promise<ReportArtifact | null> {
  for (let page = 1; ; page += 1) {
    const data = await listReports({ page, limit: PAGE_LIMIT });
    const items = data.items ?? [];
    const found = items.find((item) => item.id === id);
    if (found) return found;
    if (!data.hasMore || items.length === 0) return null;
  }
}

/** 分页拉取任务全量台账，避免单页 100 条截断高风险清单与统计。 */
async function fetchAllFindings(taskId: string): Promise<{ items: ColumnFinding[]; total: number }> {
  const items: ColumnFinding[] = [];
  let total = 0;
  for (let page = 1; ; page += 1) {
    const data = await listFindings({ taskId, page, limit: PAGE_LIMIT });
    const pageItems = data.items ?? [];
    items.push(...pageItems);
    total = data.total ?? items.length;
    if (!data.hasMore || pageItems.length === 0) break;
  }
  return { items, total };
}

export function ReportPreviewPage() {
  const { id, resolved } = usePathId(0);
  const preview = useReportPreviewStore();
  const reportStore = useReportStore();

  const [artifact, setArtifact] = React.useState<ReportArtifact | null>(null);
  const [summary, setSummary] = React.useState<DashboardSummary | null>(null);
  const [task, setTask] = React.useState<ScanTask | null>(null);
  const [findings, setFindings] = React.useState<ColumnFinding[]>([]);
  const [findingsTotal, setFindingsTotal] = React.useState(0);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (!resolved || !id) return;
    let cancelled = false;
    setLoading(true);
    setError(null);

    void (async () => {
      try {
        // 先按 ID 分页定位报告产物，再取汇总与全量台账。
        const found = await findReportArtifact(id);
        if (cancelled) return;
        if (!found) {
          setArtifact(null);
          setError('指定报告不存在或已过期，请返回报告中心重新选择。');
          setLoading(false);
          return;
        }
        const [summaryData, taskData, findingsData] = await Promise.all([
          getDashboardSummary(found.taskId),
          getTask(found.taskId),
          fetchAllFindings(found.taskId),
        ]);
        if (cancelled) return;
        setArtifact(found);
        setSummary(summaryData);
        setTask(taskData);
        setFindings(findingsData.items);
        setFindingsTotal(findingsData.total);
        setLoading(false);
      } catch {
        if (cancelled) return;
        setError('报告数据加载失败，请稍后重试或返回报告中心。');
        setLoading(false);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [resolved, id]);

  const handlePrint = () => {
    preview.setPrinting(true);
    window.setTimeout(() => {
      window.print();
      preview.setPrinting(false);
    }, 100);
  };

  const handleDownload = () => {
    const ext = (artifact ? REPORT_EXT[artifact.format] ?? artifact.format : 'html') || 'html';
    void reportStore.download(id, `敏感数据扫描报告-${id}.${ext}`);
  };

  const handleSelectSection = (sectionId: string) => {
    preview.setActiveSection(sectionId);
    document.getElementById(sectionId)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  if (!resolved) {
    return (
      <div className="flex flex-col gap-[var(--space-3)]">
        <Skeleton className="h-[100px] w-full" />
        <Skeleton className="h-[280px] w-full" />
        <Skeleton className="h-[200px] w-full" />
      </div>
    );
  }

  if (!id) {
    return (
      <Alert tone="danger" title="报告编号缺失">
        地址不完整，请从报告中心重新进入。
      </Alert>
    );
  }

  if (loading) {
    return (
      <div className="flex flex-col gap-[var(--space-3)]">
        <Skeleton className="h-[100px] w-full" />
        <Skeleton className="h-[280px] w-full" />
        <Skeleton className="h-[200px] w-full" />
      </div>
    );
  }

  if (error) {
    return (
      <Alert tone="warning" title="无法打开报告">
        {error}
      </Alert>
    );
  }

  return (
    <div className="flex flex-col gap-[var(--space-4)]">
      <PrintToolbar
        onPrint={handlePrint}
        onDownload={handleDownload}
        downloading={reportStore.downloadingId === id}
      />

      <div className="mx-auto w-full max-w-[var(--container-report)]">
        <div className="grid grid-cols-1 gap-[var(--gutter-desktop)] lg:grid-cols-12">
          {/* 章节锚点 */}
          <div className="lg:col-span-3">
            <ReportAnchorNav
              activeSection={preview.activeSection}
              onSelect={handleSelectSection}
            />
          </div>

          {/* 正文 */}
          <div className="flex flex-col gap-[var(--space-6)] lg:col-span-9">
            <section id="overview" className="flex flex-col gap-[var(--space-3)]">
              <h2>一、扫描概况</h2>
              <ReportSummaryKpis summary={summary} task={task} />
            </section>

            <section id="risk" className="flex flex-col gap-[var(--space-3)]">
              <h2>二、风险汇总</h2>
              <RiskListTable findings={findings} levels={['high']} />
            </section>

            <section id="type" className="flex flex-col gap-[var(--space-3)]">
              <h2>三、敏感类型分布</h2>
              <ReportChartSet summary={summary} />
            </section>

            <section id="schema" className="flex flex-col gap-[var(--space-3)]">
              <h2>四、模式分布</h2>
              <p className="text-[length:var(--text-sm)] text-[var(--muted)]">
                模式分布见上一节图表，按模式聚合的字段数用于判断敏感数据集中在哪些模式。
              </p>
            </section>

            <section id="ledger" className="flex flex-col gap-[var(--space-3)]">
              <h2>五、字段台账</h2>
              <p className="text-[length:var(--text-sm)] text-[var(--muted)]">
                字段台账共 {findingsTotal || findings.length} 条，完整清单可在结果台账页按任务筛选后分页浏览，
                或在报告中心下载 Excel 台账（含概览、字段台账、命中明细、复核记录、规则清单、任务记录六个 Sheet）。
              </p>
            </section>

            <section id="hit" className="flex flex-col gap-[var(--space-3)]">
              <h2>六、命中明细</h2>
              <p className="text-[length:var(--text-sm)] text-[var(--muted)]">
                命中明细仅包含掩码值，可在字段明细页按字段逐条查看。
              </p>
            </section>

            <section id="review" className="flex flex-col gap-[var(--space-3)]">
              <h2>七、复核记录</h2>
              <p className="text-[length:var(--text-sm)] text-[var(--muted)]">
                复核结论与原始识别结论分开留存；导出时随 Excel 台账的「复核记录」Sheet 一并给出。
              </p>
            </section>

            <section id="appendix" className="flex flex-col gap-[var(--space-3)]">
              <h2>八、附录</h2>
              <ReportAppendix />
            </section>
          </div>
        </div>
      </div>
    </div>
  );
}
