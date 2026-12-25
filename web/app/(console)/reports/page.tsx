'use client';

/**
 * dbdlp 控制台 · P09 报告中心页（04 文档 §2.3、§4.7）
 *
 * 顶部「生成报告」+ 报告列表 + 生成状态徽章；下载走服务端文件流并记审计。
 */

import * as React from 'react';
import { useRouter } from 'next/navigation';
import { Plus, RefreshCw } from 'lucide-react';
import { useReportStore } from '@/stores/useReportStore';
import { useTaskStore } from '@/stores/useTaskStore';
import { useUIStore } from '@/stores/useUIStore';
import { Button } from '@/components/ui/button';
import { Alert } from '@/components/ui/primitives';
import {
  GenerateReportDialog,
  ReportCompareCard,
  ReportDeleteDialog,
  ReportMaskingHint,
  ReportTable,
} from '@/components/business/reports';
import { PageHeader } from '@/components/shell/PageHeader';
import type { ReportArtifact, ReportFormat } from '@/types/api';

export default function ReportsPage() {
  const router = useRouter();
  const store = useReportStore();
  const taskStore = useTaskStore();
  const pushToast = useUIStore((s) => s.pushToast);
  const [dialogOpen, setDialogOpen] = React.useState(false);
  const [taskId, setTaskId] = React.useState('');
  const [formats, setFormats] = React.useState<ReportFormat[]>(['excel', 'html']);
  const [deleteTarget, setDeleteTarget] = React.useState<ReportArtifact | null>(null);
  const [deletePending, setDeletePending] = React.useState(false);
  const [deleteError, setDeleteError] = React.useState<string | null>(null);

  React.useEffect(() => {
    void store.fetchList({ page: 1 });
    void taskStore.fetchList({ page: 1, limit: 100 });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleGenerate = async () => {
    const ok = await store.generate(taskId, formats);
    if (ok) {
      setDialogOpen(false);
      pushToast('报告已生成，可在本页下载；生成中可离开本页', 'success');
    }
  };

  const handleDownload = (item: { id: string; format: string }) => {
    const ext = item.format === 'excel' ? 'xlsx' : item.format === 'json' ? 'json' : 'html';
    void store.download(item.id, `敏感数据扫描报告-${item.id}.${ext}`);
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeletePending(true);
    setDeleteError(null);
    const error = await store.removeOne(deleteTarget.id);
    setDeletePending(false);
    if (error) {
      setDeleteError(error);
      return;
    }
    pushToast(`报告「${deleteTarget.id}」已删除`, 'success');
    setDeleteTarget(null);
  };

  const totalPages = Math.max(1, Math.ceil(store.total / store.limit));

  return (
    <div className="page-enter flex flex-col gap-[var(--section-y-desktop)]">
      <PageHeader
        title="报告中心"
        description="按扫描任务生成 Excel 台账、HTML 审计报告与 JSON 明细"
        hint={<ReportMaskingHint />}
        actions={
          <>
            <Button
              variant="secondary"
              size="sm"
              loading={store.loading}
              onClick={() => void store.fetchList()}
            >
              <RefreshCw size={16} aria-hidden="true" />
              刷新
            </Button>
            <Button size="sm" onClick={() => setDialogOpen(true)}>
              <Plus size={16} aria-hidden="true" />
              生成报告
            </Button>
          </>
        }
      />

      {store.error ? (
        <Alert tone="danger" title="报告列表加载失败">
          {store.error}
        </Alert>
      ) : null}
      {store.notice ? <Alert tone="info">{store.notice}</Alert> : null}
      {store.generating ? (
        <Alert tone="warning" title="报告生成中">
          报告正在服务端生成，可以离开本页；回到本页后会看到最新状态。
        </Alert>
      ) : null}

      <ReportTable
        items={store.items}
        loading={store.loading}
        downloadingId={store.downloadingId}
        onDownload={handleDownload}
        onPreview={(item) => router.push(`/reports/${item.id}`)}
        onDelete={(item) => {
          setDeleteTarget(item);
          setDeleteError(null);
        }}
      />

      <ReportCompareCard tasks={taskStore.items} />

      {/* 分页 */}
      <div className="flex flex-wrap items-center justify-between gap-[var(--space-3)]">
        <span className="text-[length:var(--text-xs)] text-[var(--muted)]">
          共 {store.total} 条，当前第 {store.page} / {totalPages} 页
        </span>
        <div className="flex items-center gap-[var(--space-2)]">
          <Button
            variant="secondary"
            size="sm"
            disabled={store.page <= 1}
            onClick={() => {
              const next = store.page - 1;
              store.setPage(next);
              void store.fetchList({ page: next });
            }}
          >
            上一页
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={!store.hasMore}
            onClick={() => {
              const next = store.page + 1;
              store.setPage(next);
              void store.fetchList({ page: next });
            }}
          >
            下一页
          </Button>
        </div>
      </div>

      <GenerateReportDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        tasks={taskStore.items}
        taskId={taskId}
        formats={formats}
        generating={store.generating}
        error={store.notice}
        onTaskIdChange={setTaskId}
        onFormatsChange={setFormats}
        onSubmit={() => void handleGenerate()}
      />

      <ReportDeleteDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null);
            setDeleteError(null);
          }
        }}
        target={deleteTarget}
        onConfirm={() => void handleDelete()}
        pending={deletePending}
        error={deleteError}
      />
    </div>
  );
}
