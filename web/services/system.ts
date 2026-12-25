/**
 * dbdlp 控制台 · 报告 / 规则 / 概览 / 审计 / 配置服务（02 文档 §13.2 其余端点）
 */

import { request, requestPage } from './http';
import type {
  AppConfig,
  AuditLog,
  DashboardSummary,
  PageData,
  ReportArtifact,
  ReportCompareResult,
  ReportFormat,
  ReportGenerateResult,
  RuleListResult,
  RuleSnapshot,
  RuleWriteInput,
} from '@/types/api';

/* ---------------------------------------------------------------- 报告 */

/** 报告列表 */
export function listReports(
  query: { taskId?: string; page?: number; limit?: number },
  signal?: AbortSignal,
): Promise<PageData<ReportArtifact>> {
  return requestPage<ReportArtifact>('/reports', query, signal);
}

/** 生成报告（可多格式） */
export function generateReport(input: {
  taskId: string;
  formats: ReportFormat[];
}): Promise<ReportGenerateResult[]> {
  return request<ReportGenerateResult[]>('/reports', { method: 'POST', body: input });
}

/** 下载报告（记录审计），返回文件流 */
export function downloadReport(id: string): Promise<Blob> {
  return request<Blob>(`/reports/${encodeURIComponent(id)}/download`, { method: 'GET', raw: true });
}

/** 读取 HTML 报告原文（在线预览，与下载文件同源；不记录下载审计） */
export function getReportPreviewHtml(id: string): Promise<Blob> {
  return request<Blob>(`/reports/${encodeURIComponent(id)}/preview`, { method: 'GET', raw: true });
}

/** 删除报告产物（记录与磁盘文件一并清理） */
export function deleteReport(id: string): Promise<Record<string, never>> {
  return request<Record<string, never>>(`/reports/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** 基线对比（资产漂移）：diff 两次终态任务的字段台账 */
export function compareReports(
  baseTaskId: string,
  targetTaskId: string,
): Promise<ReportCompareResult> {
  return request<ReportCompareResult>('/reports/compare', {
    method: 'GET',
    query: { baseTaskId, targetTaskId },
  });
}

/* ---------------------------------------------------------------- 规则 */

/** 规则清单（当前或指定版本；P11 只读查看） */
export function listRules(version?: string, signal?: AbortSignal): Promise<RuleListResult> {
  return request<RuleListResult>('/rules', {
    method: 'GET',
    query: version ? { version } : undefined,
    signal,
  });
}

/** 规则版本快照列表 */
export function listRuleSnapshots(
  query: { page?: number; limit?: number },
  signal?: AbortSignal,
): Promise<PageData<RuleSnapshot>> {
  return requestPage<RuleSnapshot>('/rules/snapshots', query, signal);
}

/** 新增自定义规则 */
export function createRule(input: RuleWriteInput): Promise<RuleListResult> {
  return request<RuleListResult>('/rules', { method: 'POST', body: input });
}

/** 调整已有规则（启停、正则、阈值等） */
export function updateRule(ruleId: string, input: RuleWriteInput): Promise<RuleListResult> {
  return request<RuleListResult>(`/rules/${encodeURIComponent(ruleId)}`, {
    method: 'PATCH',
    body: input,
  });
}

/** 删除自定义规则 */
export function deleteRule(ruleId: string): Promise<RuleListResult> {
  return request<RuleListResult>(`/rules/${encodeURIComponent(ruleId)}`, { method: 'DELETE' });
}

/** 导入 rules.yaml 物料到数据库真源 */
export function importRules(content: string): Promise<RuleListResult> {
  return request<RuleListResult>('/rules/import', { method: 'POST', body: { content } });
}

/** 从数据库真源导出 rules.yaml 物料 */
export function exportRules(): Promise<Blob> {
  return request<Blob>('/rules/export', { method: 'GET', raw: true });
}

/** 列名关键词映射（敏感类型 → 关键词列表，列名吻合度判定真源） */
export function getColumnKeywords(): Promise<{ keywords: Record<string, string[]> }> {
  return request<{ keywords: Record<string, string[]> }>('/rules/keywords', { method: 'GET' });
}

/** 替换列名关键词映射（空对象恢复内置默认） */
export function setColumnKeywords(
  keywords: Record<string, string[]>,
): Promise<{ keywords: Record<string, string[]> }> {
  return request<{ keywords: Record<string, string[]> }>('/rules/keywords', {
    method: 'PUT',
    body: { keywords },
  });
}

/* ---------------------------------------------------------------- 概览 */

/** 概览聚合（ECharts 数据源） */
export function getDashboardSummary(
  taskId?: string,
  signal?: AbortSignal,
): Promise<DashboardSummary> {
  return request<DashboardSummary>('/dashboard/summary', {
    method: 'GET',
    query: taskId ? { taskId } : undefined,
    signal,
  });
}

/* ---------------------------------------------------------------- 审计 */

/** 审计日志（内容已脱敏） */
export function listAuditLogs(
  query: { page?: number; limit?: number; actor?: string; action?: string },
  signal?: AbortSignal,
): Promise<PageData<AuditLog>> {
  return requestPage<AuditLog>('/audit-logs', query, signal);
}

/* ---------------------------------------------------------------- 配置 */

/** 生效配置只读回显（不含密钥与 DSN） */
export function getConfig(signal?: AbortSignal): Promise<AppConfig> {
  return request<AppConfig>('/config', { method: 'GET', signal });
}
