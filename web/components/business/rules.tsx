'use client';

/**
 * dbdlp 控制台 · P11 规则管理业务组件
 *
 * 包含：*RuleTable、*RuleDetailPanel、*RuleVersionBadge、*RuleSnapshotList、*RuleFormDialog
 * 规则真源为数据库，rules.yaml 仅作导入导出物料。
 */

import * as React from 'react';
import {
  BadgeCheck,
  Braces,
  CircleCheck,
  CircleSlash2,
  Gauge,
  GitBranch,
  Info,
  Pencil,
  Plus,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react';
import { Alert, Badge, Card, CardContent, CardDescription, CardHeader, CardTitle, Skeleton } from '@/components/ui/primitives';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableEmptyRow, TableHead, TableHeader, TableRow, NumericCell } from '@/components/ui/table';
import { getColumnKeywords, setColumnKeywords } from '@/services/system';
import { formatDateTime } from '@/lib/format';
import type { RuleItem, RuleSnapshot, RuleWriteInput } from '@/types/api';

const VERIFIERS = [
  '',
  'id_card_checksum',
  'luhn',
  'mobile_segment',
  'email_format',
  'social_credit_code',
  'passport',
  'plate',
  'postcode',
  'ipv4',
];

const DICT_KINDS = ['', 'person', 'company', 'address'];

const fieldClass =
  'w-full rounded-[var(--radius-md)] border border-[var(--border-soft)] bg-[var(--surface)] px-[var(--space-2)] py-[var(--space-1)] text-[length:var(--text-sm)] text-[var(--fg)]';

/* ----------------------------------------------------------- *RuleVersionBadge */

/** 规则版本徽章 */
export function RuleVersionBadge({ version }: { version: string }) {
  return (
    <Badge tone="accent">
      <GitBranch size={12} aria-hidden="true" />
      {version || '—'}
    </Badge>
  );
}

/* ------------------------------------------------------------------ *RuleTable */

/** 规则清单表（支持启停、编辑、删除） */
export function RuleTable({
  rules,
  loading,
  selectedId,
  onSelect,
  onEdit,
  onToggle,
  onDelete,
}: {
  rules: RuleItem[];
  loading?: boolean;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onEdit: (rule: RuleItem) => void;
  onToggle: (rule: RuleItem) => void;
  onDelete: (rule: RuleItem) => void;
}) {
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
        <div className="w-full overflow-x-auto">
        <table className="w-full border-collapse text-[length:var(--text-sm)]">
          <thead className="sticky top-0 z-[var(--z-sticky)] bg-[var(--table-header-bg)]">
            <tr>
              <th className="h-[var(--table-row-h)] px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left align-middle text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">
                规则标识
              </th>
              <th className="h-[var(--table-row-h)] px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left align-middle text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">
                敏感类型
              </th>
              <th className="h-[var(--table-row-h)] px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left align-middle text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">
                匹配模式
              </th>
              <th className="h-[var(--table-row-h)] px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-right align-middle text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">
                阈值
              </th>
              <th className="h-[var(--table-row-h)] px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left align-middle text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">
                状态
              </th>
              <th className="h-[var(--table-row-h)] px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-left align-middle text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">
                来源
              </th>
              <th className="h-[var(--table-row-h)] px-[var(--table-cell-px)] py-[var(--table-cell-py)] text-right align-middle text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--table-header-fg)]">
                操作
              </th>
            </tr>
          </thead>
          <tbody>
            {rules.length === 0 ? (
              <tr>
                <td colSpan={7} className="h-[160px] text-center">
                  <div className="flex flex-col items-center gap-[var(--space-2)]">
                    <ShieldCheck size={24} aria-hidden="true" className="text-[var(--meta)]" />
                    <p className="text-[length:var(--text-sm)] text-[var(--muted)]">暂无规则，可点击「新增规则」或导入物料</p>
                  </div>
                </td>
              </tr>
            ) : (
              rules.map((rule) => (
                <tr
                  key={rule.ruleId}
                  onClick={() => onSelect(rule.ruleId)}
                  aria-selected={selectedId === rule.ruleId}
                  className={
                    'cursor-pointer bg-[var(--table-row-bg)] transition-colors duration-[var(--motion-fast)] hover:bg-[var(--table-row-bg-hover)] ' +
                    (selectedId === rule.ruleId ? 'bg-[var(--table-row-bg-selected)]' : '')
                  }
                >
                  <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] align-middle font-[family-name:var(--font-mono)] text-[length:var(--text-xs)] text-[var(--fg)]">
                    {rule.ruleId}
                  </td>
                  <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] align-middle text-[var(--fg-2)]">
                    {rule.sensitiveType}
                  </td>
                  <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] align-middle">
                    <span className="block max-w-[260px] truncate font-[family-name:var(--font-mono)] text-[length:var(--text-xs)] text-[var(--fg-2)]">
                      {rule.regex || (rule.dictionary?.length ? `词典：${rule.dictKind}` : '—')}
                    </span>
                  </td>
                  <NumericCell className="text-[length:var(--text-xs)]">{rule.threshold}</NumericCell>
                  <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] align-middle">
                    {rule.enabled ? (
                      <Badge tone="success">
                        <CircleCheck size={12} aria-hidden="true" />
                        启用
                      </Badge>
                    ) : (
                      <Badge tone="neutral">
                        <CircleSlash2 size={12} aria-hidden="true" />
                        停用
                      </Badge>
                    )}
                  </td>
                  <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] align-middle">
                    <Badge tone={rule.custom ? 'info' : 'neutral'}>{rule.custom ? '自定义' : '内置'}</Badge>
                  </td>
                  <td className="px-[var(--table-cell-px)] py-[var(--table-cell-py)] align-middle text-right">
                    <div className="inline-flex items-center gap-[var(--space-1)]" onClick={(e) => e.stopPropagation()}>
                      <Button variant="ghost" size="sm" onClick={() => onToggle(rule)}>
                        {rule.enabled ? '停用' : '启用'}
                      </Button>
                      <Button variant="ghost" size="icon" aria-label={`编辑规则 ${rule.ruleId}`} onClick={() => onEdit(rule)}>
                        <Pencil size={14} aria-hidden="true" />
                      </Button>
                      {rule.custom ? (
                        <Button variant="ghost" size="icon" aria-label={`删除规则 ${rule.ruleId}`} onClick={() => onDelete(rule)}>
                          <Trash2 size={14} aria-hidden="true" />
                        </Button>
                      ) : null}
                    </div>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
        </div>
      </CardContent>
    </Card>
  );
}

/* ------------------------------------------------------------- *RuleDetailPanel */

/** 规则详情面板 */
export function RuleDetailPanel({ rule, onEdit }: { rule: RuleItem | null; onEdit: (rule: RuleItem) => void }) {
  if (!rule) {
    return (
      <Card className="sticky top-[var(--space-3)]">
        <CardHeader>
          <CardTitle className="flex items-center gap-[var(--space-2)]">
            <Info size={20} aria-hidden="true" />
            规则详情
          </CardTitle>
        </CardHeader>
        <CardContent>
          <p className="text-[length:var(--text-sm)] text-[var(--muted)]">在左侧清单中选择一条规则查看或调整。</p>
        </CardContent>
      </Card>
    );
  }

  const rows = [
    { label: '规则标识', value: rule.ruleId, mono: true },
    { label: '敏感类型', value: rule.sensitiveType },
    { label: '匹配模式', value: rule.regex || '词典规则', mono: true },
    { label: '校验器', value: rule.verifier || '无' },
    { label: '命中阈值', value: String(rule.threshold) },
    { label: '启用状态', value: rule.enabled ? '启用' : '停用' },
    { label: '规则来源', value: rule.custom ? '自定义' : '内置' },
    { label: '词典类型', value: rule.dictKind || '—' },
    { label: '词典词条', value: rule.dictionary?.length ? rule.dictionary.join('、') : '—' },
  ];

  return (
    <Card className="sticky top-[var(--space-3)]">
      <CardHeader>
        <CardTitle className="flex items-center gap-[var(--space-2)]">
          <ShieldCheck size={20} aria-hidden="true" />
          规则详情
        </CardTitle>
        <CardDescription className="flex items-center justify-between gap-[var(--space-2)]">
          <span>数据库为唯一真源，变更后新建任务即时生效</span>
          <Button variant="secondary" size="sm" onClick={() => onEdit(rule)}>
            <Pencil size={14} aria-hidden="true" />
            编辑
          </Button>
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-[var(--space-2)]">
        {rows.map((row) => (
          <div
            key={row.label}
            className="flex flex-col gap-[2px] border-b border-[var(--border-soft)] pb-[var(--space-2)] last:border-b-0"
          >
            <span className="flex items-center gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
              {row.label === '匹配模式' ? (
                <Braces size={12} aria-hidden="true" />
              ) : row.label === '命中阈值' ? (
                <Gauge size={12} aria-hidden="true" />
              ) : null}
              {row.label}
            </span>
            <span
              className={
                'break-all text-[length:var(--text-sm)] text-[var(--fg-2)]' +
                (row.mono ? ' font-[family-name:var(--font-mono)] text-[length:var(--text-xs)]' : '')
              }
            >
              {row.value}
            </span>
          </div>
        ))}
      </CardContent>
    </Card>
  );
}

/* ----------------------------------------------------------- *RuleSnapshotList */

/** 规则版本快照列表 */
export function RuleSnapshotList({
  snapshots,
  currentVersion,
  onSelect,
}: {
  snapshots: RuleSnapshot[];
  currentVersion: string;
  onSelect: (version: string) => void;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-[var(--space-2)]">
          <GitBranch size={20} aria-hidden="true" />
          版本快照
        </CardTitle>
        <CardDescription>选择历史版本查看当时的规则摘要；当前版本始终取自数据库真源</CardDescription>
      </CardHeader>
      <CardContent className="p-0">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>版本</TableHead>
              <TableHead className="w-[100px] text-right">规则数</TableHead>
              <TableHead className="w-[160px]">生成时间</TableHead>
              <TableHead className="w-[100px] text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {snapshots.length === 0 ? (
              <TableEmptyRow colSpan={4} message="暂无版本快照" />
            ) : (
              snapshots.map((snapshot) => (
                <TableRow key={snapshot.version}>
                  <TableCell className="font-[family-name:var(--font-mono)] text-[length:var(--text-xs)]">
                    {snapshot.version}
                    {snapshot.version === currentVersion ? (
                      <span className="ml-[var(--space-1)]">
                        <Badge tone="accent">当前</Badge>
                      </span>
                    ) : null}
                  </TableCell>
                  <NumericCell className="text-[length:var(--text-xs)]">{snapshot.ruleCount}</NumericCell>
                  <TableCell className="text-[var(--muted)]">
                    {formatDateTime(snapshot.createdAt)}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => onSelect(snapshot.version)}
                      disabled={snapshot.version === currentVersion}
                    >
                      查看
                    </Button>
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  );
}

/* ----------------------------------------------------------- *RuleFormDialog */

/** 新增/编辑规则表单弹窗 */
export function RuleFormDialog({
  rule,
  onClose,
  onSubmit,
}: {
  rule: RuleItem | null;
  onClose: () => void;
  onSubmit: (input: RuleWriteInput, editing: boolean) => Promise<boolean>;
}) {
  const editing = rule !== null;
  const [ruleId, setRuleId] = React.useState(rule?.ruleId ?? '');
  const [sensitiveType, setSensitiveType] = React.useState(rule?.sensitiveType ?? '');
  const [regex, setRegex] = React.useState(rule?.regex ?? '');
  const [verifier, setVerifier] = React.useState(rule?.verifier ?? '');
  const [threshold, setThreshold] = React.useState(String(rule?.threshold ?? 0.5));
  const [enabled, setEnabled] = React.useState(rule?.enabled ?? true);
  const [dictKind, setDictKind] = React.useState(rule?.dictKind ?? '');
  const [dictionary, setDictionary] = React.useState((rule?.dictionary ?? []).join('\n'));
  const [minLen, setMinLen] = React.useState(String(rule?.bytescan?.minLen ?? 0));
  const [maxLen, setMaxLen] = React.useState(String(rule?.bytescan?.maxLen ?? 0));
  const [prefixBytes, setPrefixBytes] = React.useState((rule?.bytescan?.prefixBytes ?? []).join(','));
  const [saving, setSaving] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    const th = Number(threshold);
    if (!Number.isFinite(th) || th <= 0 || th > 1) {
      setError('命中阈值须为 0 到 1 之间的数值');
      return;
    }
    setSaving(true);
    const ok = await onSubmit(
      {
        ruleId: ruleId.trim().toUpperCase(),
        sensitiveType: sensitiveType.trim() || ruleId.trim().toUpperCase(),
        enabled,
        regex: regex.trim(),
        verifier,
        threshold: th,
        dictKind,
        dictionary: dictionary.split('\n').map((s) => s.trim()).filter(Boolean),
        bytescan: {
          minLen: Number(minLen) || 0,
          maxLen: Number(maxLen) || 0,
          digitsOnly: rule?.bytescan?.digitsOnly ?? false,
          prefixBytes: prefixBytes.split(',').map((s) => s.trim()).filter(Boolean),
        },
      },
      editing,
    );
    setSaving(false);
    if (ok) onClose();
  };

  return (
    <div className="fixed inset-0 z-[var(--z-modal)] flex items-center justify-center bg-black/40 p-[var(--space-4)]">
      <Card className="max-h-[90vh] w-full max-w-[640px] overflow-auto">
        <CardHeader>
          <CardTitle className="flex items-center gap-[var(--space-2)]">
            <Plus size={18} aria-hidden="true" />
            {editing ? `编辑规则 ${rule?.ruleId}` : '新增规则'}
          </CardTitle>
          <CardDescription>规则保存后立即生成新版本，对新建扫描任务生效</CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className="flex flex-col gap-[var(--space-3)]">
            {error ? <Alert tone="danger" title="校验未通过">{error}</Alert> : null}
            <div className="grid grid-cols-1 gap-[var(--space-3)] sm:grid-cols-2">
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                规则标识（必填，大写字母/数字/下划线）
                <input className={fieldClass} value={ruleId} disabled={editing} required onChange={(e) => setRuleId(e.target.value)} placeholder="CUSTOM_EMP_NO" />
              </label>
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                敏感类型
                <input className={fieldClass} value={sensitiveType} onChange={(e) => setSensitiveType(e.target.value)} placeholder="EMPLOYEE_NO" />
              </label>
            </div>
            <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
              正则表达式（词典规则可留空）
              <input className={fieldClass} value={regex} onChange={(e) => setRegex(e.target.value)} placeholder="^EMP[0-9]{8}$" />
            </label>
            <div className="grid grid-cols-1 gap-[var(--space-3)] sm:grid-cols-3">
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                校验器
                <select className={fieldClass} value={verifier} onChange={(e) => setVerifier(e.target.value)}>
                  {VERIFIERS.map((v) => <option key={v} value={v}>{v || '无'}</option>)}
                </select>
              </label>
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                命中阈值（0~1）
                <input className={fieldClass} type="number" step="0.05" min="0.05" max="1" value={threshold} onChange={(e) => setThreshold(e.target.value)} />
              </label>
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                词典类型
                <select className={fieldClass} value={dictKind} onChange={(e) => setDictKind(e.target.value)}>
                  {DICT_KINDS.map((v) => <option key={v} value={v}>{v || '无'}</option>)}
                </select>
              </label>
            </div>
            <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
              词典词条（每行一条，选填）
              <textarea className={fieldClass} rows={3} value={dictionary} onChange={(e) => setDictionary(e.target.value)} />
            </label>
            <div className="grid grid-cols-1 gap-[var(--space-3)] sm:grid-cols-3">
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                字节扫描最小长度
                <input className={fieldClass} type="number" min="0" value={minLen} onChange={(e) => setMinLen(e.target.value)} />
              </label>
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                字节扫描最大长度
                <input className={fieldClass} type="number" min="0" value={maxLen} onChange={(e) => setMaxLen(e.target.value)} />
              </label>
              <label className="flex flex-col gap-[var(--space-1)] text-[length:var(--text-xs)] text-[var(--muted)]">
                前缀字节（逗号分隔）
                <input className={fieldClass} value={prefixBytes} onChange={(e) => setPrefixBytes(e.target.value)} />
              </label>
            </div>
            <label className="flex items-center gap-[var(--space-2)] text-[length:var(--text-sm)] text-[var(--fg-2)]">
              <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
              启用该规则
            </label>
            <div className="flex justify-end gap-[var(--space-2)]">
              <Button type="button" variant="ghost" onClick={onClose}>
                <X size={14} aria-hidden="true" />
                取消
              </Button>
              <Button type="submit" loading={saving}>
                <BadgeCheck size={14} aria-hidden="true" />
                保存规则
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}

/* -------------------------------------------------------- *ColumnKeywordsCard */

/** 列名关键词编辑卡片：按敏感类型维护关键词（逗号分隔），整体替换保存 */
export function ColumnKeywordsCard({ onChanged }: { onChanged?: () => void }) {
  const [entries, setEntries] = React.useState<Array<{ type: string; keywords: string }>>([]);
  const [loading, setLoading] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const [message, setMessage] = React.useState<string | null>(null);
  const [error, setError] = React.useState<string | null>(null);

  const load = React.useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const result = await getColumnKeywords();
      setEntries(
        Object.entries(result.keywords)
          .sort(([a], [b]) => a.localeCompare(b))
          .map(([type, keywords]) => ({ type, keywords: keywords.join(', ') })),
      );
    } catch {
      setError('列名关键词加载失败，请稍后重试');
    } finally {
      setLoading(false);
    }
  }, []);

  React.useEffect(() => {
    void load();
  }, [load]);

  const collect = () => {
    const map: Record<string, string[]> = {};
    for (const e of entries) {
      const type = e.type.trim();
      const kws = e.keywords
        .split(/[,，]/)
        .map((k) => k.trim())
        .filter(Boolean);
      if (type && kws.length > 0) {
        map[type] = kws;
      }
    }
    return map;
  };

  const handleSave = async () => {
    setSaving(true);
    setError(null);
    setMessage(null);
    try {
      const keywords = collect();
      if (Object.keys(keywords).length === 0) {
        setError('至少保留一个敏感类型的关键词；如需恢复内置默认请使用「恢复默认」按钮');
        return;
      }
      await setColumnKeywords(keywords);
      setMessage('列名关键词已保存，对新建扫描任务即时生效');
      onChanged?.();
    } catch {
      setError('保存列名关键词失败，请稍后重试');
    } finally {
      setSaving(false);
    }
  };

  const handleReset = async () => {
    setSaving(true);
    setError(null);
    setMessage(null);
    try {
      await setColumnKeywords({});
      setMessage('已恢复内置默认关键词');
      await load();
      onChanged?.();
    } catch {
      setError('恢复默认失败，请稍后重试');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-[var(--space-2)]">
          <Braces size={16} aria-hidden="true" />
          列名关键词
        </CardTitle>
        <CardDescription>
          列名/注释含关键词时提升对应敏感类型的列级判定吻合度；保存后对新建扫描任务即时生效
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-[var(--space-3)] p-[var(--card-padding)]">
        {error ? (
          <Alert tone="danger" title="操作失败">
            {error}
          </Alert>
        ) : null}
        {message ? (
          <Alert tone="success" title="操作成功">
            {message}
          </Alert>
        ) : null}
        {loading ? (
          <>
            <Skeleton className="h-[36px] w-full" />
            <Skeleton className="h-[36px] w-full" />
          </>
        ) : (
          <div className="flex flex-col gap-[var(--space-2)]">
            {entries.map((entry, idx) => (
              <div key={idx} className="grid grid-cols-1 items-center gap-[var(--space-2)] sm:grid-cols-[minmax(140px,220px)_1fr_auto]">
                <input
                  className={fieldClass}
                  value={entry.type}
                  aria-label="敏感类型"
                  placeholder="敏感类型"
                  onChange={(e) =>
                    setEntries((prev) => prev.map((item, i) => (i === idx ? { ...item, type: e.target.value } : item)))
                  }
                />
                <input
                  className={fieldClass}
                  value={entry.keywords}
                  aria-label={`${entry.type || '未命名类型'} 的关键词`}
                  placeholder="关键词，逗号分隔，如：证件号码, 证件号"
                  onChange={(e) =>
                    setEntries((prev) => prev.map((item, i) => (i === idx ? { ...item, keywords: e.target.value } : item)))
                  }
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  aria-label={`移除 ${entry.type || '未命名类型'}`}
                  onClick={() => setEntries((prev) => prev.filter((_, i) => i !== idx))}
                >
                  <X size={14} aria-hidden="true" />
                </Button>
              </div>
            ))}
          </div>
        )}
        <div className="flex flex-wrap items-center justify-between gap-[var(--space-2)]">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setEntries((prev) => [...prev, { type: '', keywords: '' }])}
          >
            <Plus size={14} aria-hidden="true" />
            添加类型
          </Button>
          <div className="flex items-center gap-[var(--space-2)]">
            <Button type="button" variant="ghost" size="sm" loading={saving} onClick={() => void handleReset()}>
              恢复默认
            </Button>
            <Button type="button" variant="primary" size="sm" loading={saving} onClick={() => void handleSave()}>
              <ShieldCheck size={14} aria-hidden="true" />
              保存关键词
            </Button>
          </div>
        </div>
      </CardContent>
    </Card>
  );
}
