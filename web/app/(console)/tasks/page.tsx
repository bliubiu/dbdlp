'use client';

/**
 * dbdlp 控制台 · P05 扫描任务列表页（04 文档 §2.3）
 *
 * 顶部「发起扫描」+ 筛选栏 + 任务表格 + 分页；运行中任务按进度轮询刷新。
 */

import * as React from 'react';
import { useRouter } from 'next/navigation';
import { Plus, ScanSearch } from 'lucide-react';
import { useTaskStore } from '@/stores/useTaskStore';
import { useDataSourceStore } from '@/stores/useDataSourceStore';
import { useUIStore } from '@/stores/useUIStore';
import { Button } from '@/components/ui/button';
import { Alert } from '@/components/ui/primitives';
import {
  NewTaskDialog,
  TaskCountCard,
  TaskDeleteDialog,
  TaskFilterBar,
  TaskLowPeakHint,
  TaskRefreshButton,
  TaskTable,
} from '@/components/business/tasks';
import { PageDensity } from '@/components/shell/PageDensity';
import { PageHeader } from '@/components/shell/PageHeader';
import { ScheduleCard } from '@/components/business/schedules';
import type { ScanTask } from '@/types/api';

export default function TasksPage() {
  const router = useRouter();
  const store = useTaskStore();
  const dataSourceStore = useDataSourceStore();
  const pushToast = useUIStore((s) => s.pushToast);
  const [dialogOpen, setDialogOpen] = React.useState(false);
  const [submitting, setSubmitting] = React.useState(false);
  const [deleteTarget, setDeleteTarget] = React.useState<ScanTask | null>(null);
  const [deletePending, setDeletePending] = React.useState(false);
  const [deleteError, setDeleteError] = React.useState<string | null>(null);

  React.useEffect(() => {
    void store.fetchList({ page: 1 });
    void dataSourceStore.fetchList({ page: 1, limit: 100 });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 有运行中任务时开启轮询（终态自动停止）
  const hasRunning = store.items.some((item) => item.status === 'running');
  React.useEffect(() => {
    if (!hasRunning) return;
    store.startPolling(store.items.find((item) => item.status === 'running')?.id ?? '');
    return () => store.stopPolling();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hasRunning]);

  const handleSubmit = async () => {
    if (submitting) return;
    setSubmitting(true);
    try {
      const result = await store.submitDraft();
      if (!result) return;
      setDialogOpen(false);
      if (result.taskId) {
        pushToast('扫描任务已完成，正在打开任务详情', 'success');
        router.push(`/tasks/${result.taskId}`);
        return;
      }
      // 批量发起：任务后台并发执行，留在列表页轮询观察
      pushToast(result.message ?? '批量扫描任务已受理', 'success');
      void store.fetchList();
      // 批量任务在后台异步创建，稍后再刷新一次确保新任务出现在列表
      window.setTimeout(() => void store.fetchList(), 1200);
    } finally {
      setSubmitting(false);
    }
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
    pushToast(`任务「${deleteTarget.id}」及其产出已删除`, 'success');
    setDeleteTarget(null);
  };

  const totalPages = Math.max(1, Math.ceil(store.total / store.limit));

  return (
    <div className="page-enter flex flex-col gap-[var(--section-y-desktop)]">
      <PageDensity density="compact" />
      <PageHeader
        title="扫描任务"
        description="按数据源发起敏感字段识别任务，失败对象支持单任务重试"
        hint={<TaskLowPeakHint />}
        actions={
          <>
            <TaskRefreshButton
              loading={store.loading}
              onClick={() => void store.fetchList()}
            />
            <Button
              size="sm"
              onClick={() => {
                store.setDraft({});
                setDialogOpen(true);
              }}
            >
              <Plus size={16} aria-hidden="true" />
              发起扫描
            </Button>
          </>
        }
      />

      {store.error ? (
        <Alert tone="danger" title="任务列表加载失败">
          {store.error}
        </Alert>
      ) : null}

      {/* 概览 */}
      <div className="grid grid-cols-1 gap-[var(--gutter-desktop)] sm:grid-cols-3">
        <TaskCountCard label="任务总数" value={store.total} Icon={ScanSearch} />
        <TaskCountCard
          label="运行中"
          value={store.items.filter((t) => t.status === 'running').length}
          Icon={ScanSearch}
        />
        <TaskCountCard
          label="失败 / 部分失败"
          value={store.items.filter((t) => t.status === 'failed' || t.status === 'partial').length}
          Icon={ScanSearch}
        />
      </div>

      <TaskFilterBar
        status={store.status}
        dataSourceId={store.dataSourceId}
        datasources={dataSourceStore.items}
        onStatusChange={(value) => {
          store.setStatus(value);
          void store.fetchList({ page: 1, status: value });
        }}
        onDataSourceChange={(value) => {
          store.setDataSourceId(value);
          void store.fetchList({ page: 1, dataSourceId: value });
        }}
        onReset={() => {
          store.setStatus('');
          store.setDataSourceId('');
          void store.fetchList({ page: 1, status: '', dataSourceId: '' });
        }}
      />

      <TaskTable
        items={store.items}
        loading={store.loading}
        onRefresh={() => void store.fetchList()}
        onDelete={(item) => {
          setDeleteTarget(item);
          setDeleteError(null);
        }}
      />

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

      <NewTaskDialog
        open={dialogOpen}
        onOpenChange={(open) => {
          if (submitting) return;
          setDialogOpen(open);
        }}
        datasources={dataSourceStore.items}
        draft={store.draft}
        pending={submitting}
        error={store.submitError}
        onDraftChange={(draft) => store.setDraft(draft)}
        onSubmit={() => void handleSubmit()}
      />

      <ScheduleCard datasources={dataSourceStore.items} />

      <TaskDeleteDialog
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
