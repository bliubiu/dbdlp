'use client';

/**
 * dbdlp 控制台 · 定时扫描计划卡片（运营闭环：周期调度）
 *
 * 列表展示 + 内联新建 + 启停/删除/立即触发；数据源复用数据源 store。
 */

import * as React from 'react';
import { AlarmClock, Plus, Trash2, X } from 'lucide-react';
import { Alert, Badge, Card, CardContent, CardDescription, CardHeader, CardTitle, Skeleton } from '@/components/ui/primitives';
import { Button } from '@/components/ui/button';
import {
  createSchedule,
  deleteSchedule,
  listSchedules,
  runSchedule,
  updateSchedule,
} from '@/services/schedules';
import { formatDateTime } from '@/lib/format';
import type { DataSource, ScanSchedule, ScheduleWriteInput } from '@/types/api';

const fieldClass =
  'w-full rounded-[var(--radius-md)] border border-[var(--border-soft)] bg-[var(--surface)] px-[var(--space-2)] py-[var(--space-1)] text-[length:var(--text-sm)] text-[var(--fg)]';

/** 定时扫描计划卡片：任务页底部挂载 */
export function ScheduleCard({ datasources }: { datasources: DataSource[] }) {
  const [plans, setPlans] = React.useState<ScanSchedule[]>([]);
  const [loading, setLoading] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [notice, setNotice] = React.useState<string | null>(null);
  const [creating, setCreating] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const [form, setForm] = React.useState({
    name: '',
    cronExpr: '02:00',
    parallel: 3,
    selected: new Set<string>(),
  });

  const load = React.useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setPlans(await listSchedules());
    } catch {
      setError('扫描计划加载失败，请稍后重试');
    } finally {
      setLoading(false);
    }
  }, []);

  React.useEffect(() => {
    void load();
  }, [load]);

  const toggleSelect = (id: string) => {
    setForm((prev) => {
      const next = new Set(prev.selected);
      if (next.has(id)) {
        next.delete(id);
      } else {
        next.add(id);
      }
      return { ...prev, selected: next };
    });
  };

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    setNotice(null);
    if (!form.name.trim()) {
      setError('计划名称不能为空');
      return;
    }
    if (form.selected.size === 0) {
      setError('至少选择一个数据源');
      return;
    }
    setSaving(true);
    try {
      const input: ScheduleWriteInput = {
        name: form.name.trim(),
        cronExpr: form.cronExpr.trim(),
        parallel: form.parallel,
        dataSourceIds: Array.from(form.selected),
        enabled: true,
      };
      await createSchedule(input);
      setNotice(`扫描计划「${input.name}」已创建，到期将自动发起扫描`);
      setCreating(false);
      setForm((prev) => ({ ...prev, name: '', selected: new Set() }));
      await load();
    } catch {
      setError('保存扫描计划失败，请检查周期表达式（支持 02:00／每 30 分钟／每 6 小时）');
    } finally {
      setSaving(false);
    }
  };

  const handleToggle = async (plan: ScanSchedule) => {
    setError(null);
    try {
      await updateSchedule(plan.id, { enabled: !plan.enabled });
      await load();
    } catch {
      setError('更新计划状态失败，请稍后重试');
    }
  };

  const handleDelete = async (plan: ScanSchedule) => {
    if (!window.confirm(`确定删除扫描计划「${plan.name}」？删除后不再自动触发。`)) return;
    setError(null);
    try {
      await deleteSchedule(plan.id);
      setNotice('扫描计划已删除');
      await load();
    } catch {
      setError('删除扫描计划失败，请稍后重试');
    }
  };

  const handleRun = async (plan: ScanSchedule) => {
    setError(null);
    setNotice(null);
    try {
      const result = await runSchedule(plan.id);
      setNotice(`已手动触发「${plan.name}」：${result.dataSourceCount} 个数据源的扫描任务正在发起`);
    } catch {
      setError('触发扫描计划失败，请稍后重试');
    }
  };

  const dsName = (id: string) => datasources.find((d) => d.id === id)?.name ?? id;

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-[var(--space-2)]">
          <AlarmClock size={16} aria-hidden="true" />
          定时扫描计划
        </CardTitle>
        <CardDescription>
          按周期自动发起批量扫描：每日时刻（02:00）或固定间隔（每 30 分钟／每 6 小时）
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-[var(--space-3)] p-[var(--card-padding)]">
        {error ? (
          <Alert tone="danger" title="操作失败">
            {error}
          </Alert>
        ) : null}
        {notice ? (
          <Alert tone="success" title="操作成功">
            {notice}
          </Alert>
        ) : null}

        {creating ? (
          <form onSubmit={handleSubmit} className="flex flex-col gap-[var(--space-3)] rounded-[var(--radius-md)] border border-[var(--border-soft)] p-[var(--space-3)]">
            <div className="grid grid-cols-1 gap-[var(--space-3)] sm:grid-cols-3">
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                计划名称 *
                <input className={fieldClass} value={form.name} placeholder="例如：夜间全量体检"
                  onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))} />
              </label>
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                周期表达式 *
                <input className={fieldClass} value={form.cronExpr} placeholder="02:00／每 30 分钟／每 6 小时"
                  onChange={(e) => setForm((p) => ({ ...p, cronExpr: e.target.value }))} />
              </label>
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                任务并发数（1~8）
                <input className={fieldClass} type="number" min={1} max={8} value={form.parallel}
                  onChange={(e) => setForm((p) => ({ ...p, parallel: Number(e.target.value) || 3 }))} />
              </label>
            </div>
            <div className="flex flex-col gap-[var(--space-1)]">
              <span className="text-[length:var(--text-xs)] text-[var(--muted)]">扫描数据源（已选 {form.selected.size} 个）</span>
              <div className="grid grid-cols-1 gap-[var(--space-1)] sm:grid-cols-2 lg:grid-cols-3">
                {datasources.map((ds) => (
                  <label key={ds.id} className="flex items-center gap-[var(--space-2)] text-[length:var(--text-sm)] text-[var(--fg-2)]">
                    <input type="checkbox" checked={form.selected.has(ds.id)} onChange={() => toggleSelect(ds.id)} />
                    {ds.displayName}
                  </label>
                ))}
              </div>
            </div>
            <div className="flex justify-end gap-[var(--space-2)]">
              <Button type="button" variant="ghost" onClick={() => setCreating(false)}>
                <X size={14} aria-hidden="true" />
                取消
              </Button>
              <Button type="submit" loading={saving}>
                <AlarmClock size={14} aria-hidden="true" />
                保存计划
              </Button>
            </div>
          </form>
        ) : null}

        {loading ? (
          <>
            <Skeleton className="h-[36px] w-full" />
            <Skeleton className="h-[36px] w-full" />
          </>
        ) : plans.length === 0 ? (
          <p className="text-[length:var(--text-sm)] text-[var(--muted)]">
            暂无扫描计划。点击下方按钮创建周期性自动扫描。
          </p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-[length:var(--text-sm)]">
              <thead>
                <tr className="bg-[var(--table-header-bg)]">
                  <th className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">名称</th>
                  <th className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">数据源</th>
                  <th className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">周期</th>
                  <th className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">状态</th>
                  <th className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">下次触发</th>
                  <th className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">最近触发</th>
                  <th className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-right text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">操作</th>
                </tr>
              </thead>
              <tbody>
                {plans.map((plan) => (
                  <tr key={plan.id} className="border-t border-[var(--border-soft)]">
                    <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)]">{plan.name}</td>
                    <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)]">
                      {(plan.dataSourceIds ?? []).map(dsName).join('、')}（并发 {plan.parallel}）
                    </td>
                    <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)]">{plan.cronExpr}</td>
                    <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)]">
                      {plan.enabled ? <Badge tone="success">已启用</Badge> : <Badge tone="neutral">已停用</Badge>}
                    </td>
                    <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)]">{plan.nextRunAt ? formatDateTime(plan.nextRunAt) : '—'}</td>
                    <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)]">{plan.lastRunAt ? formatDateTime(plan.lastRunAt) : '—'}</td>
                    <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-right">
                      <div className="flex justify-end gap-[var(--space-1)]">
                        <Button type="button" variant="secondary" size="sm" onClick={() => void handleRun(plan)}>
                          立即执行
                        </Button>
                        <Button type="button" variant="ghost" size="sm" onClick={() => void handleToggle(plan)}>
                          {plan.enabled ? '停用' : '启用'}
                        </Button>
                        <Button type="button" variant="ghost" size="sm" aria-label={`删除 ${plan.name}`} onClick={() => void handleDelete(plan)}>
                          <Trash2 size={14} aria-hidden="true" />
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        <div>
          <Button variant="primary" size="sm" onClick={() => setCreating((prev) => !prev)}>
            <Plus size={14} aria-hidden="true" />
            新建计划
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
