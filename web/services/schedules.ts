/**
 * dbdlp 控制台 · 定时扫描计划服务（02 文档 §13.2 schedules 端点）
 */

import { request } from './http';
import type { ScanSchedule, ScheduleWriteInput } from '@/types/api';

/** 计划列表 */
export function listSchedules(): Promise<ScanSchedule[]> {
  return request<ScanSchedule[]>('/schedules', { method: 'GET' });
}

/** 新建计划 */
export function createSchedule(input: ScheduleWriteInput): Promise<ScanSchedule> {
  return request<ScanSchedule>('/schedules', { method: 'POST', body: input });
}

/** 调整计划（含启停） */
export function updateSchedule(id: string, input: Partial<ScheduleWriteInput>): Promise<ScanSchedule> {
  return request<ScanSchedule>(`/schedules/${encodeURIComponent(id)}`, { method: 'PATCH', body: input });
}

/** 删除计划 */
export function deleteSchedule(id: string): Promise<{ deleted: string }> {
  return request<{ deleted: string }>(`/schedules/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** 立即触发一次计划 */
export function runSchedule(id: string): Promise<{ triggered: string; dataSourceCount: number }> {
  return request<{ triggered: string; dataSourceCount: number }>(
    `/schedules/${encodeURIComponent(id)}/run`,
    { method: 'POST' },
  );
}
