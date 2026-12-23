'use client';

/**
 * dbdlp 控制台 · P11 规则管理页
 *
 * 数据库为唯一真源：支持新增/调整/启停/删除规则与 rules.yaml 物料导入导出。
 * 规则变更后自动生成新版本，对新建扫描任务即时生效。
 */

import * as React from 'react';
import { Download, Plus, RefreshCw, Upload } from 'lucide-react';
import { useRuleStore } from '@/stores/useRuleStore';
import { Button } from '@/components/ui/button';
import { Alert, Badge } from '@/components/ui/primitives';
import {
  ColumnKeywordsCard,
  RuleDetailPanel,
  RuleFormDialog,
  RuleSnapshotList,
  RuleTable,
  RuleVersionBadge,
} from '@/components/business/rules';
import { PageDensity } from '@/components/shell/PageDensity';
import type { RuleItem, RuleWriteInput } from '@/types/api';

export default function RulesPage() {
  const store = useRuleStore();
  const fileInputRef = React.useRef<HTMLInputElement | null>(null);
  /** undefined=关闭，null=新增，RuleItem=编辑 */
  const [formRule, setFormRule] = React.useState<RuleItem | null | undefined>(undefined);

  React.useEffect(() => {
    void store.fetchRules();
    void store.fetchSnapshots();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const selected = store.rules.find((rule) => rule.ruleId === store.selectedId) ?? null;

  const toInput = (rule: RuleItem): RuleWriteInput => ({
    ruleId: rule.ruleId,
    sensitiveType: rule.sensitiveType,
    enabled: rule.enabled,
    regex: rule.regex,
    verifier: rule.verifier,
    threshold: rule.threshold,
    bytescan: rule.bytescan,
    dictionary: rule.dictionary,
    dictKind: rule.dictKind,
  });

  const handleToggle = (rule: RuleItem) => {
    void store.saveRule({ ...toInput(rule), enabled: !rule.enabled }, true);
  };

  const handleDelete = (rule: RuleItem) => {
    if (window.confirm(`确定删除自定义规则 ${rule.ruleId}？删除后新建任务将不再使用该规则。`)) {
      void store.removeRule(rule.ruleId);
    }
  };

  const handleImportFile = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    const content = await file.text();
    await store.importYaml(content);
  };

  return (
    <div className="flex flex-col gap-[var(--section-y-desktop)]">
      <PageDensity density="compact" />
      <div className="flex flex-wrap items-center justify-between gap-[var(--space-3)]">
        <div className="flex flex-col gap-[var(--space-1)]">
          <h1>规则管理</h1>
          <p className="text-[var(--text-sm)] text-[var(--muted)]">
            数据库为唯一真源，变更规则后自动生成新版本，对新建扫描任务即时生效
          </p>
          <p className="text-[var(--text-xs)] text-[var(--muted)]">
            rules.yaml 仅作为物料导入/导出载体，不再作为运行期规则来源
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-[var(--space-2)]">
          {store.version ? <RuleVersionBadge version={store.version} /> : null}
          <input
            ref={fileInputRef}
            type="file"
            accept=".yaml,.yml,text/yaml"
            className="hidden"
            onChange={handleImportFile}
          />
          <Button variant="primary" size="sm" onClick={() => setFormRule(null)}>
            <Plus size={16} aria-hidden="true" />
            新增规则
          </Button>
          <Button variant="secondary" size="sm" onClick={() => fileInputRef.current?.click()}>
            <Upload size={16} aria-hidden="true" />
            导入物料
          </Button>
          <Button variant="secondary" size="sm" onClick={() => void store.downloadYaml()}>
            <Download size={16} aria-hidden="true" />
            导出物料
          </Button>
          <Button
            variant="secondary"
            size="sm"
            loading={store.loading}
            onClick={() => {
              void store.fetchRules();
              void store.fetchSnapshots();
            }}
          >
            <RefreshCw size={16} aria-hidden="true" />
            刷新
          </Button>
        </div>
      </div>

      {store.error ? (
        <Alert tone="danger" title="规则操作失败">
          {store.error}
        </Alert>
      ) : null}
      {store.notice ? (
        <Alert tone="success" title="操作成功">
          {store.notice}
        </Alert>
      ) : null}

      <div className="grid grid-cols-1 gap-[var(--gutter-desktop)] lg:grid-cols-12">
        <div className="flex flex-col gap-[var(--gutter-desktop)] lg:col-span-8">
          <RuleTable
            rules={store.rules}
            loading={store.loading}
            selectedId={store.selectedId}
            onSelect={(id) => store.setSelected(id)}
            onEdit={(rule) => setFormRule(rule)}
            onToggle={handleToggle}
            onDelete={handleDelete}
          />
          <RuleSnapshotList
            snapshots={store.snapshots}
            currentVersion={store.version}
            onSelect={(version) => void store.fetchRules(version)}
          />
          <ColumnKeywordsCard onChanged={() => void store.fetchRules()} />
        </div>
        <div className="lg:col-span-4">
          <RuleDetailPanel rule={selected} onEdit={(rule) => setFormRule(rule)} />
        </div>
      </div>

      {formRule !== undefined ? (
        <RuleFormDialog
          rule={formRule}
          onClose={() => setFormRule(undefined)}
          onSubmit={(input, editing) => store.saveRule(input, editing)}
        />
      ) : null}
      {/* 历史版本查看提示 */}
      {store.version && store.rules.length > 0 && store.rules[0].version !== store.version ? (
        <Badge tone="neutral">当前查看历史版本快照，正则正文不落库</Badge>
      ) : null}
    </div>
  );
}
