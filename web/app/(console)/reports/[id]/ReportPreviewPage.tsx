'use client';

/**
 * dbdlp 控制台 · P10 报告预览（客户端部分）
 *
 * 预览直接展示服务端生成的报告产物原文（HTML），保证与下载文件内容一致；
 * 非 HTML 报告提示下载查看。
 */

import * as React from 'react';
import { usePathId } from '@/lib/route';
import { Alert, Skeleton } from '@/components/ui/primitives';
import { useReportStore } from '@/stores/useReportStore';
import { getReportPreviewHtml, listReports } from '@/services/system';
import { PrintToolbar } from '@/components/business/report-preview';
import type { ReportArtifact } from '@/types/api';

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

export function ReportPreviewPage() {
  const { id, resolved } = usePathId(0);
  const reportStore = useReportStore();
  const iframeRef = React.useRef<HTMLIFrameElement | null>(null);

  const [artifact, setArtifact] = React.useState<ReportArtifact | null>(null);
  const [html, setHtml] = React.useState<string | null>(null);
  const [frameHeight, setFrameHeight] = React.useState(900);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (!resolved || !id) return;
    let cancelled = false;
    setLoading(true);
    setError(null);
    setHtml(null);

    void (async () => {
      try {
        // 先按 ID 分页定位报告产物，再读取产物原文作为预览内容。
        const found = await findReportArtifact(id);
        if (cancelled) return;
        if (!found) {
          setArtifact(null);
          setError('指定报告不存在或已过期，请返回报告中心重新选择。');
          setLoading(false);
          return;
        }
        setArtifact(found);
        if (found.format === 'html') {
          const blob = await getReportPreviewHtml(id);
          if (cancelled) return;
          setHtml(await blob.text());
        }
        setLoading(false);
      } catch {
        if (cancelled) return;
        setError('报告内容加载失败，请稍后重试或返回报告中心重新生成。');
        setLoading(false);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [resolved, id]);

  const handlePrint = () => {
    const frame = iframeRef.current;
    if (frame?.contentWindow) {
      frame.contentWindow.focus();
      frame.contentWindow.print();
      return;
    }
    window.print();
  };

  const handleDownload = () => {
    const ext = (artifact ? REPORT_EXT[artifact.format] ?? artifact.format : 'html') || 'html';
    void reportStore.download(id, `敏感数据扫描报告-${id}.${ext}`);
  };

  const handleFrameLoad = () => {
    const doc = iframeRef.current?.contentDocument;
    const h = doc?.documentElement?.scrollHeight ?? doc?.body?.scrollHeight ?? 0;
    if (h > 0) {
      setFrameHeight(Math.max(600, h));
    }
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
        {artifact && artifact.format !== 'html' ? (
          <Alert tone="info" title="该格式报告不支持在线预览">
            请点击右上角「下载报告」查看 {artifact.format === 'excel' ? 'Excel 台账' : 'JSON 明细'} 文件，内容以下载产物为准。
          </Alert>
        ) : html ? (
          <iframe
            ref={iframeRef}
            title="报告预览"
            srcDoc={html}
            onLoad={handleFrameLoad}
            style={{ height: frameHeight }}
            className="w-full rounded-[var(--radius-md)] border border-[var(--border)] bg-white"
          />
        ) : (
          <Alert tone="warning" title="报告内容为空">
            未读取到报告内容，请返回报告中心重新生成或下载查看。
          </Alert>
        )}
      </div>
    </div>
  );
}
