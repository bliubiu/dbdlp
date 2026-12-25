'use client';

/**
 * dbdlp 控制台 · P05 扫描任务业务组件
 *
 * 包含：*TaskStatusBadge（六态）、*TaskFilterBar、*TaskTable、*NewTaskDialog
 *
 * 规范（04 文档 §4.5）：任务六态各有令牌组与徽章图标，附加中文编码；
 * 发起前提示业务低峰期；运行中按 tasks/{id}/progress 轮询。
 */

import * as React from 'react';
import Link from 'next/link';
import {
  CalendarClock,
  CircleCheck,
  CirclePause,
  CircleX,
  Clock,
  Database,
  GitBranch,
  ListFilter,
  LoaderCircle,
  Plus,
  RefreshCw,
  ScanSearch,
  Search,
  Table2,
  Trash,
  TriangleExclamationPoint,
} from 'lucide-react';
import { createColumnHelper, flexRender, getCoreRowModel, useReactTable } from '@tanstack/react-table';
import { Badge, Card, CardContent, CardDescription, CardHeader, CardTitle, Skeleton } from '@/components/ui/primitives';
import { Button } from '@/components/ui/button';
import { Input, Field } from '@/components/ui/input';
import {
  Checkbox,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  HintTooltip,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/overlays';
import { formatDateTime, TASK_STATUS_LABEL } from '@/lib/format';
import { cn } from '@/lib/utils';
import type { DataSource, ScanTask, TaskStatus } from '@/types/api';

/* ---------------------------------------------------------- *TaskStatusBadge */

/** 任务六态徽章：图标 + 中文文字（颜色非唯一线索） */
export function TaskStatusBadge({ status }: { status: TaskStatus | string }) {
  // 键为后端 port.TaskStatus；tone 名沿用 04 文档 §4.5 的 `--state-*` 令牌组语义。
  const map: Record<string, { tone: 'neutral' | 'info' | 'warning' | 'success' | 'danger'; Icon: typeof Clock }> = {
    pending: { tone: 'neutral', Icon: Clock },
    running: { tone: 'info', Icon: LoaderCircle },
    paused: { tone: 'warning', Icon: CirclePause },
    done: { tone: 'success', Icon: CircleCheck },
    partial: { tone: 'warning', Icon: TriangleExclamationPoint },
    failed: { tone: 'danger', Icon: CircleX },
  };
  const entry = map[status] ?? map.pending;
  const Icon = entry.Icon;
  return (
    <Badge tone={entry.tone}>
      <Icon
        size={12}
        aria-hidden="true"
        className={status === 'running' ? 'animate-spin' : undefined}
      />
      {TASK_STATUS_LABEL[status as TaskStatus] ?? '待执行'}
    </Badge>
  );
}

/* -------------------------------------------------------------- *TaskFilterBar */

/** 任务筛选栏：状态 + 数据源 */
export function TaskFilterBar({
  status,
  dataSourceId,
  datasources,
  onStatusChange,
  onDataSourceChange,
  onReset,
}: {
  status: string;
  dataSourceId: string;
  datasources: DataSource[];
  onStatusChange: (value: string) => void;
  onDataSourceChange: (value: string) => void;
  onReset: () => void;
}) {
  return (
    <Card>
      <CardContent className="flex flex-wrap items-end gap-[var(--space-3)] p-[var(--card-padding)]">
        <div className="flex min-w-[180px] flex-col gap-[var(--space-1)]">
          <label
            htmlFor="task-status"
            className="text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--fg)]"
          >
            任务状态
          </label>
          <Select value={status} onValueChange={onStatusChange}>
            <SelectTrigger id="task-status">
              <SelectValue placeholder="全部状态" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="">全部状态</SelectItem>
              <SelectItem value="pending">待执行</SelectItem>
              <SelectItem value="running">运行中</SelectItem>
              <SelectItem value="paused">已暂停</SelectItem>
              <SelectItem value="done">成功</SelectItem>
              <SelectItem value="partial">部分失败</SelectItem>
              <SelectItem value="failed">失败</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div className="flex min-w-[200px] flex-col gap-[var(--space-1)]">
          <label
            htmlFor="task-datasource"
            className="text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--fg)]"
          >
            数据源
          </label>
          <Select value={dataSourceId} onValueChange={onDataSourceChange}>
            <SelectTrigger id="task-datasource">
              <SelectValue placeholder="全部数据源" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="">全部数据源</SelectItem>
              {datasources.map((item) => (
                <SelectItem key={item.id} value={item.id}>
                  {item.displayName}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>

        <Button variant="secondary" size="sm" onClick={onReset}>
          <ListFilter size={16} aria-hidden="true" />
          重置筛选
        </Button>
      </CardContent>
    </Card>
  );
}

/* ---------------------------------------------------------------- *TaskTable */

const columnHelper = createColumnHelper<ScanTask>();

export function TaskTable({
  items,
  loading,
  onRefresh,
  onDelete,
}: {
  items: ScanTask[];
  loading?: boolean;
  onRefresh: () => void;
  onDelete: (item: ScanTask) => void;
}) {
  const columns = React.useMemo(
    () => [
      columnHelper.display({
        id: 'id',
        header: '任务编号',
        cell: ({ row }) => (
          <Link
            href={`/tasks/${row.original.id}`}
            className="font-[family-name:var(--font-mono)] text-[var(--fg)] underline-offset-2 hover:underline"
          >
            {row.original.id}
          </Link>
        ),
      }),
      columnHelper.display({
        id: 'dataSource',
        header: '数据源',
        cell: ({ row }) => (
          <span className="font-[family-name:var(--font-mono)] text-[var(--fg-2)]">
            {row.original.dataSourceName ?? row.original.dataSourceId}
          </span>
        ),
      }),
      columnHelper.accessor('status', {
        header: '状态',
        cell: (info) => <TaskStatusBadge status={info.getValue()} />,
      }),
      columnHelper.display({
        id: 'ruleVersion',
        header: '规则版本',
        cell: ({ row }) =>
          row.original.ruleVersion ? (
            <span className="inline-flex items-center gap-[var(--space-1)] font-[family-name:var(--font-mono)] text-[length:var(--text-xs)] text-[var(--fg-2)]">
              <GitBranch size={12} aria-hidden="true" />
              {row.original.ruleVersion}
            </span>
          ) : (
            <span className="text-[var(--meta)]">—</span>
          ),
      }),
      columnHelper.display({
        id: 'summary',
        header: '命中 / 总列',
        cell: ({ row }) => (
          <span className="font-[family-name:var(--font-mono)] tabular-nums text-[var(--fg-2)]">
            {row.original.summary?.hitColumns ?? 0} / {row.original.summary?.totalColumns ?? 0}
          </span>
        ),
      }),
      columnHelper.display({
        id: 'createdAt',
        header: '创建时间',
        cell: ({ row }) => (
          <span className="text-[var(--muted)]">{formatDateTime(row.original.createdAt)}</span>
        ),
      }),
      columnHelper.display({
        id: 'actions',
        header: '操作',
        cell: ({ row }) => {
          const running = row.original.status === 'running' || row.original.status === 'pending';
          return (
            <div className="flex items-center justify-end gap-[var(--space-1)]">
              <HintTooltip content="查看任务详情">
                <Button variant="ghost" size="icon" asChild aria-label={`查看任务 ${row.original.id} 详情`}>
                  <Link href={`/tasks/${row.original.id}`}>
                    <ScanSearch size={16} aria-hidden="true" />
                  </Link>
                </Button>
              </HintTooltip>
              <HintTooltip content="查看该任务台账">
                <Button variant="ghost" size="icon" asChild aria-label={`查看任务 ${row.original.id} 的台账`}>
                  <Link href={`/findings?taskId=${encodeURIComponent(row.original.id)}`}>
                    <Table2 size={16} aria-hidden="true" />
                  </Link>
                </Button>
              </HintTooltip>
              <HintTooltip content={running ? '任务运行中，暂停或结束后可删除' : '删除任务及其产出'}>
                <Button
                  variant="ghost"
                  size="icon"
                  disabled={running}
                  onClick={() => onDelete(row.original)}
                  aria-label={`删除任务 ${row.original.id}`}
                  className="text-[var(--danger)]"
                >
                  <Trash size={16} aria-hidden="true" />
                </Button>
              </HintTooltip>
            </div>
          );
        },
      }),
    ],
    [onDelete],
  );

  const table = useReactTable({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (row) => row.id,
  });

  if (loading) {
    return (
      <Card>
        <CardContent className="flex flex-col gap-[var(--space-2)] p-[var(--card-padding)]">
          <Skeleton className="h-[36px] w-full" />
          <Skeleton className="h-[36px] w-full" />
          <Skeleton className="h-[36px] w-full" />
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardContent className="p-0">
        <table className="w-full border-collapse text-[length:var(--text-sm)]">
          <thead className="sticky top-0 z-[var(--z-sticky)] bg-[var(--table-header-bg)]">
            {table.getHeaderGroups().map((headerGroup) => (
              <tr key={headerGroup.id}>
                {headerGroup.headers.map((header) => (
                  <th
                    key={header.id}
                    className="h-[var(--table-row-h)] px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left align-middle text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]"
                  >
                    {header.isPlaceholder
                      ? null
                      : flexRender(header.column.columnDef.header, header.getContext())}
                  </th>
                ))}
              </tr>
            ))}
          </thead>
          <tbody>
            {table.getRowModel().rows.length === 0 ? (
              <tr>
                <td colSpan={columns.length} className="h-[160px] text-center">
                  <div className="flex flex-col items-center gap-[var(--space-2)]">
                    <ScanSearch size={24} aria-hidden="true" className="text-[var(--meta)]" />
                    <p className="text-[length:var(--text-sm)] text-[var(--muted)]">还没有扫描任务</p>
                    <p className="text-[length:var(--text-xs)] text-[var(--meta)]">
                      发起任务前请先完成数据源配置与连接测试
                    </p>
                  </div>
                </td>
              </tr>
            ) : (
              table.getRowModel().rows.map((row) => (
                <tr
                  key={row.id}
                  className="bg-[var(--table-row-bg)] transition-colors duration-[var(--motion-fast)] hover:bg-[var(--table-row-bg-hover)]"
                >
                  {row.getVisibleCells().map((cell) => (
                    <td
                      key={cell.id}
                      className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] align-middle text-[var(--fg-2)]"
                    >
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </td>
                  ))}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </CardContent>
    </Card>
  );
}

/* -------------------------------------------------------------- *NewTaskDialog */

/** 发起扫描任务弹窗：数据源多选（后台并发执行，默认并发数 3）；参数缺省取后端配置 */
export function NewTaskDialog({
  open,
  onOpenChange,
  datasources,
  draft,
  pending,
  error,
  onDraftChange,
  onSubmit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  datasources: DataSource[];
  draft: {
    dataSourceIds: string[];
    parallel: number;
    sampleRows: number;
    batchSize: number;
    concurrency: number;
    lowPeakWindow: string;
  };
  pending: boolean;
  error: string | null;
  onDraftChange: (draft: Partial<{
    dataSourceIds: string[];
    parallel: number;
    sampleRows: number;
    batchSize: number;
    concurrency: number;
    lowPeakWindow: string;
  }>) => void;
  onSubmit: () => void;
}) {
  const [formError, setFormError] = React.useState<string | null>(null);
  const [keyword, setKeyword] = React.useState('');
  const [onlyOk, setOnlyOk] = React.useState(false);
  React.useEffect(() => {
    if (open) {
      setKeyword('');
      setOnlyOk(false);
      setFormError(null);
    }
  }, [open]);
  // 仅连接正常的数据源可发起扫描（未验证/连接异常需先到数据源管理完成测试连接）
  const okDatasources = React.useMemo(
    () => datasources.filter((item) => item.connectionState === 'ok'),
    [datasources],
  );
  // 数据源筛选：关键词匹配实例名称/实例标识/方言，可选仅看连接正常
  const filteredDatasources = React.useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return datasources.filter((item) => {
      if (onlyOk && item.connectionState !== 'ok') return false;
      if (!q) return true;
      return [item.displayName, item.name, item.id, item.dialect]
        .filter(Boolean)
        .some((value) => String(value).toLowerCase().includes(q));
    });
  }, [datasources, keyword, onlyOk]);
  const filteredOk = React.useMemo(
    () => filteredDatasources.filter((item) => item.connectionState === 'ok'),
    [filteredDatasources],
  );
  const allFilteredOkSelected =
    filteredOk.length > 0 && filteredOk.every((item) => draft.dataSourceIds.includes(item.id));
  const stateLabel = (state?: string) =>
    state === 'ok' ? '连接正常' : state === 'failed' ? '连接异常' : '未验证';

  const toggleDataSource = (id: string) => {
    if (pending) return;
    const target = datasources.find((item) => item.id === id);
    if (!target || target.connectionState !== 'ok') return;
    setFormError(null);
    const next = draft.dataSourceIds.includes(id)
      ? draft.dataSourceIds.filter((item) => item !== id)
      : [...draft.dataSourceIds, id];
    onDraftChange({ dataSourceIds: next });
  };

  const toggleFilteredOk = () => {
    if (pending) return;
    setFormError(null);
    const next = new Set(draft.dataSourceIds);
    if (allFilteredOkSelected) {
      for (const item of filteredOk) next.delete(item.id);
    } else {
      for (const item of filteredOk) next.add(item.id);
    }
    onDraftChange({ dataSourceIds: [...next] });
  };

  const handleSubmit = () => {
    if (pending) return;
    if (draft.dataSourceIds.length === 0) {
      setFormError('请选择要扫描的数据源');
      return;
    }
    if (draft.dataSourceIds.some((id) => !okDatasources.some((d) => d.id === id))) {
      setFormError('所选数据源中包含未验证或连接异常的项，请重新选择');
      return;
    }
    if (draft.parallel < 1 || draft.parallel > 8) {
      setFormError('任务并发数必须为 1 到 8 之间的整数');
      return;
    }
    if (draft.sampleRows < 1 || draft.sampleRows > 1000) {
      setFormError('采样行数必须为 1 到 1000 之间的整数');
      return;
    }
    setFormError(null);
    onSubmit();
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[calc(100dvh-24px)] w-[min(720px,calc(100vw-24px))] flex-col overflow-hidden p-[var(--space-5)]">
        <DialogHeader className="mb-[var(--space-3)] shrink-0 pr-8">
          <DialogTitle>发起扫描任务</DialogTitle>
          <DialogDescription>
            扫描按只读账号采样识别敏感字段；仅连接正常的数据源可选。单数据源同步执行并自动打开任务详情，多数据源后台并发执行；任务完成后均自动生成 HTML 审计报告。
          </DialogDescription>
        </DialogHeader>

        {pending ? (
          <div
            role="status"
            aria-live="polite"
            className="mb-[var(--space-3)] flex shrink-0 items-center gap-[var(--space-2)] rounded-[var(--radius-sm)] bg-[var(--accent-soft)] px-[var(--space-3)] py-[var(--space-2)] text-[length:var(--text-xs)] text-[var(--fg)]"
          >
            <LoaderCircle size={14} aria-hidden="true" className="shrink-0 animate-spin" />
            <span>
              {draft.dataSourceIds.length === 1
                ? '正在发起并同步执行扫描，预计数秒，请勿关闭窗口…'
                : '正在受理批量扫描任务，请稍候…'}
            </span>
          </div>
        ) : error ? (
          <p
            role="alert"
            className="mb-[var(--space-3)] shrink-0 rounded-[var(--radius-sm)] bg-[var(--surface-warm)] px-[var(--space-3)] py-[var(--space-2)] text-[length:var(--text-sm)] text-[var(--danger)]"
          >
            {error}
          </p>
        ) : null}

        <div className="min-h-0 flex-1 overflow-y-auto pr-[var(--space-1)]">
          <div className="flex flex-col gap-[var(--space-3)]">
            <Field
              label="数据源"
              htmlFor="new-task-datasource"
              required
              error={formError && draft.dataSourceIds.length === 0 ? formError : undefined}
              hint="支持按实例名称/标识/方言筛选；仅连接正常的数据源可选，未验证/连接异常请先到数据源管理完成测试连接"
            >
              <div className="flex flex-col gap-[var(--space-2)]">
                <div className="flex flex-wrap items-center gap-[var(--space-2)]">
                  <div className="relative min-w-[200px] flex-1">
                    <Search
                      size={14}
                      aria-hidden="true"
                      className="pointer-events-none absolute left-[var(--space-2)] top-1/2 -translate-y-1/2 text-[var(--meta)]"
                    />
                    <Input
                      id="new-task-datasource"
                      value={keyword}
                      onChange={(e) => setKeyword(e.target.value)}
                      placeholder="筛选数据源：实例名称 / 标识 / 方言"
                      disabled={pending}
                      className="pl-[28px]"
                    />
                  </div>
                  <label className="inline-flex cursor-pointer items-center gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--fg-2)]">
                    <Checkbox
                      checked={onlyOk}
                      disabled={pending}
                      onCheckedChange={(checked) => setOnlyOk(checked === true)}
                      aria-label="仅看连接正常的数据源"
                    />
                    仅看连接正常
                  </label>
                </div>

                <div className="max-h-[168px] overflow-y-auto rounded-[var(--radius-sm)] border border-[var(--border)] p-[var(--space-2)]">
                  {datasources.length === 0 ? (
                    <p className="py-[var(--space-2)] text-[length:var(--text-sm)] text-[var(--muted)]">
                      暂无数据源，请先在「数据源管理」创建
                    </p>
                  ) : filteredDatasources.length === 0 ? (
                    <div className="flex flex-col items-center gap-[var(--space-1)] py-[var(--space-3)] text-center">
                      <p className="text-[length:var(--text-sm)] text-[var(--muted)]">没有符合筛选条件的数据源</p>
                      <button
                        type="button"
                        className="text-[length:var(--text-xs)] text-[var(--accent)] underline underline-offset-2"
                        onClick={() => {
                          setKeyword('');
                          setOnlyOk(false);
                        }}
                      >
                        清空筛选条件
                      </button>
                    </div>
                  ) : (
                    <div className="flex flex-col gap-[var(--space-1)]">
                      {filteredDatasources.map((item) => {
                        const stateOk = item.connectionState === 'ok';
                        return (
                          <label
                            key={item.id}
                            className={cn(
                              'flex items-center justify-between gap-[var(--space-2)] rounded-[var(--radius-sm)] px-[var(--space-1)] py-[var(--space-1)]',
                              stateOk && !pending
                                ? 'cursor-pointer hover:bg-[var(--surface-warm)]'
                                : 'cursor-not-allowed opacity-60',
                            )}
                          >
                            <span className="flex min-w-0 items-center gap-[var(--space-2)]">
                              <Checkbox
                                checked={draft.dataSourceIds.includes(item.id)}
                                disabled={!stateOk || pending}
                                onCheckedChange={() => toggleDataSource(item.id)}
                                aria-label={`选择数据源 ${item.displayName}`}
                              />
                              <span className="truncate text-[length:var(--text-sm)] text-[var(--fg)]">
                                {item.displayName}
                              </span>
                            </span>
                            <Badge
                              tone={
                                item.connectionState === 'ok'
                                  ? 'success'
                                  : item.connectionState === 'failed'
                                    ? 'danger'
                                    : 'neutral'
                              }
                            >
                              {stateLabel(item.connectionState)}
                            </Badge>
                          </label>
                        );
                      })}
                    </div>
                  )}
                </div>

                <div className="flex flex-wrap items-center justify-between gap-[var(--space-2)]">
                  <span className="text-[length:var(--text-xs)] text-[var(--muted)]">
                    已选 {draft.dataSourceIds.length} 个数据源 · 当前筛选命中 {filteredDatasources.length} 个（可用{' '}
                    {okDatasources.length} 个）
                  </span>
                  <button
                    type="button"
                    disabled={pending || filteredOk.length === 0}
                    className="text-[length:var(--text-xs)] text-[var(--accent)] underline underline-offset-2 disabled:cursor-not-allowed disabled:opacity-50"
                    onClick={toggleFilteredOk}
                  >
                    {allFilteredOkSelected ? '取消全选当前可用' : `全选当前可用（${filteredOk.length}）`}
                  </button>
                </div>
              </div>
            </Field>

          <div className="grid grid-cols-1 gap-[var(--space-3)] sm:grid-cols-2">
            <Field
              label="采样行数"
              htmlFor="new-task-sample"
              required
              error={formError && draft.sampleRows < 1 ? formError : undefined}
              hint="每列采样行数，1~1000"
            >
              <Input
                id="new-task-sample"
                type="number"
                min={1}
                max={1000}
                value={draft.sampleRows}
                disabled={pending}
                onChange={(e) => onDraftChange({ sampleRows: Number(e.target.value) })}
              />
            </Field>
            <Field label="批大小" htmlFor="new-task-batch" hint="单批处理行数">
              <Input
                id="new-task-batch"
                type="number"
                min={1}
                value={draft.batchSize}
                disabled={pending}
                onChange={(e) => onDraftChange({ batchSize: Number(e.target.value) })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-[var(--space-3)] sm:grid-cols-2">
            <Field
              label="任务并发数"
              htmlFor="new-task-parallel"
              hint="同时执行的扫描任务数，1~8；默认 3（多选数据源时生效）"
            >
              <Input
                id="new-task-parallel"
                type="number"
                min={1}
                max={8}
                value={draft.parallel}
                disabled={pending}
                onChange={(e) => onDraftChange({ parallel: Number(e.target.value) })}
              />
            </Field>
            <Field label="表并发度" htmlFor="new-task-concurrency" hint="单任务内并发扫描的表数">
              <Input
                id="new-task-concurrency"
                type="number"
                min={1}
                value={draft.concurrency}
                disabled={pending}
                onChange={(e) => onDraftChange({ concurrency: Number(e.target.value) })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-[var(--space-3)] sm:grid-cols-2">
            <Field label="低峰窗口" htmlFor="new-task-window" hint="留空表示不限时段">
              <Input
                id="new-task-window"
                value={draft.lowPeakWindow}
                placeholder="例如 01:00-06:00"
                disabled={pending}
                onChange={(e) => onDraftChange({ lowPeakWindow: e.target.value })}
              />
            </Field>
          </div>

          <p className="text-[length:var(--text-xs)] text-[var(--muted)]">
            {draft.dataSourceIds.length === 1
              ? '单数据源：发起后同步执行扫描，自动生成 HTML 审计报告，完成后自动打开任务详情。'
              : draft.dataSourceIds.length > 1
                ? `多数据源：后台按任务并发数 ${draft.parallel || 1} 并发执行，单任务完成后自动生成 HTML 审计报告，可在任务列表观察进度。`
                : '选择 1 个数据源将同步执行并自动打开任务详情；选择多个将后台并发执行。'}
          </p>

          <p className="flex items-start gap-[var(--space-1)] rounded-[var(--radius-sm)] bg-[var(--surface-warm)] px-[var(--space-2)] py-[var(--space-2)] text-[length:var(--text-xs)] text-[var(--muted)]">
            <CalendarClock size={14} aria-hidden="true" className="mt-[2px] shrink-0" />
            建议在业务低峰期执行扫描任务，避免影响生产库读写。
          </p>
          </div>
        </div>

        <DialogFooter className="mt-[var(--space-3)] shrink-0 border-t border-[var(--border)] pt-[var(--space-3)]">
          <Button variant="secondary" onClick={() => onOpenChange(false)} disabled={pending}>
            取消
          </Button>
          <Button onClick={handleSubmit} loading={pending} disabled={pending}>
            {pending ? (
              <LoaderCircle size={16} aria-hidden="true" className="animate-spin" />
            ) : (
              <Plus size={16} aria-hidden="true" />
            )}
            {pending
              ? draft.dataSourceIds.length === 1
                ? '正在扫描，请稍候…'
                : '正在受理…'
              : '发起任务'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/* ------------------------------------------------------------ 低峰提示条 */

/** 低峰提示（页面顶部） */
export function TaskLowPeakHint() {
  return (
    <p className="flex items-start gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
      <CalendarClock size={14} aria-hidden="true" className="mt-[2px] shrink-0" />
      建议业务低峰期执行；采样行数默认 20，可在发起时覆盖。
    </p>
  );
}

/** 刷新按钮 */
export function TaskRefreshButton({ loading, onClick }: { loading: boolean; onClick: () => void }) {
  return (
    <Button variant="secondary" size="sm" loading={loading} onClick={onClick}>
      <RefreshCw size={16} aria-hidden="true" />
      刷新
    </Button>
  );
}

/** 删除任务二次确认对话框（危险操作） */
export function TaskDeleteDialog({
  open,
  onOpenChange,
  target,
  onConfirm,
  pending,
  error,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  target: ScanTask | null;
  onConfirm: () => void;
  pending: boolean;
  error: string | null;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>确认删除扫描任务</DialogTitle>
          <DialogDescription>
            将删除任务「{target?.id ?? ''}」及其产出：元数据、字段台账、命中明细、复核记录、断点与已生成的报告文件。
            该操作不可恢复；运行中的任务需先暂停或等待结束后再删除。
          </DialogDescription>
        </DialogHeader>
        {error ? (
          <p role="alert" className="mb-[var(--space-3)] text-[length:var(--text-sm)] text-[var(--danger)]">
            {error}
          </p>
        ) : null}
        <DialogFooter>
          <Button variant="secondary" onClick={() => onOpenChange(false)} disabled={pending}>
            取消
          </Button>
          <Button variant="destructive" onClick={onConfirm} loading={pending}>
            <Trash size={16} aria-hidden="true" />
            确认删除
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** 统计小卡（任务数量） */
export function TaskCountCard({
  label,
  value,
  Icon,
}: {
  label: string;
  value: number;
  Icon: typeof Database;
}) {
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between">
        <div className="flex flex-col gap-[var(--space-1)]">
          <CardTitle>{label}</CardTitle>
          <CardDescription>当前视图快照</CardDescription>
        </div>
        <Icon size={20} aria-hidden="true" className="text-[var(--muted)]" />
      </CardHeader>
      <CardContent>
        <span className="font-[family-name:var(--font-mono)] text-[length:var(--text-2xl)] font-[var(--weight-announce)] tabular-nums text-[var(--fg)]">
          {value}
        </span>
      </CardContent>
    </Card>
  );
}
