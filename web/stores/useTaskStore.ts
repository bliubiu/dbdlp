'use client';

/**
 * dbdlp 控制台 · 扫描任务列表切片（04 文档 §2.5，P05）
 *
 * 职责：任务列表、筛选、轮询句柄、新建草稿。持久化：否。
 */

import { create } from 'zustand';
import { createTask, deleteTask, listTasks, type TaskQuery } from '@/services/tasks';
import { ApiError } from '@/services/http';
import { isTerminalStatus } from '@/lib/format';
import type { ScanTask, TaskCreateResult } from '@/types/api';

/** 新建任务提交结果：taskId 为单数据源同步执行的详情跳转依据 */
interface SubmitResult {
  taskId?: string;
  message?: string;
}

interface TaskState {
  items: ScanTask[];
  total: number;
  page: number;
  limit: number;
  hasMore: boolean;
  loading: boolean;
  error: string | null;
  /** 发起任务弹窗内的提交错误（与列表加载错误分开，避免弹窗误显示列表错误） */
  submitError: string | null;
  /** 筛选 */
  status: string;
  dataSourceId: string;
  /** 新建任务草稿（数据源多选；parallel 为任务并发数，默认 3） */
  draft: {
    dataSourceIds: string[];
    parallel: number;
    sampleRows: number;
    batchSize: number;
    concurrency: number;
    lowPeakWindow: string;
  };
  /** 轮询句柄（组件卸载时清理） */
  pollTimer: ReturnType<typeof setTimeout> | null;
  fetchList: (query?: Partial<TaskQuery>) => Promise<void>;
  setStatus: (status: string) => void;
  setDataSourceId: (dataSourceId: string) => void;
  setPage: (page: number) => void;
  setDraft: (draft: Partial<TaskState['draft']>) => void;
  resetDraftSelection: () => void;
  submitDraft: () => Promise<SubmitResult | null>;
  removeOne: (id: string) => Promise<string | null>;
  startPolling: (taskId: string) => void;
  stopPolling: () => void;
}

export const useTaskStore = create<TaskState>((set, get) => ({
  items: [],
  total: 0,
  page: 1,
  limit: 20,
  hasMore: false,
  loading: false,
  error: null,
  submitError: null,
  status: '',
  dataSourceId: '',
  draft: {
    dataSourceIds: [],
    parallel: 3,
    sampleRows: 20,
    batchSize: 200,
    concurrency: 2,
    lowPeakWindow: '',
  },
  pollTimer: null,

  fetchList: async (query) => {
    const state = get();
    const next = {
      page: query?.page ?? state.page,
      limit: query?.limit ?? state.limit,
      status: query?.status ?? state.status,
      dataSourceId: query?.dataSourceId ?? state.dataSourceId,
    };
    set({ loading: true, error: null });
    try {
      const result = await listTasks(next);
      set({
        items: result.items ?? [],
        total: result.total ?? 0,
        page: result.page ?? next.page,
        limit: result.limit ?? next.limit,
        hasMore: result.hasMore ?? false,
        loading: false,
      });
    } catch (error) {
      const message = error instanceof ApiError ? error.message : '任务列表加载失败，请稍后重试';
      set({ loading: false, error: message, items: [] });
    }
  },

  setStatus: (status) => set({ status, page: 1 }),
  setDataSourceId: (dataSourceId) => set({ dataSourceId, page: 1 }),
  setPage: (page) => set({ page }),

  setDraft: (draft) =>
    set({ draft: { ...get().draft, ...draft }, submitError: null }),
  resetDraftSelection: () =>
    set({ draft: { ...get().draft, dataSourceIds: [] }, submitError: null }),

  submitDraft: async () => {
    const draft = get().draft;
    if (draft.dataSourceIds.length === 0) {
      set({ submitError: '请选择要扫描的数据源' });
      return null;
    }
    set({ submitError: null });
    try {
      // 单选走单数据源路径（后台异步执行、立即返回任务 ID）；多选走批量路径（后台并发执行）
      const single = draft.dataSourceIds.length === 1;
      const result: TaskCreateResult = await createTask({
        ...(single
          ? { dataSourceId: draft.dataSourceIds[0] }
          : { dataSourceIds: draft.dataSourceIds, parallel: draft.parallel }),
        sampleRows: draft.sampleRows,
        batchSize: draft.batchSize,
        concurrency: draft.concurrency,
        lowPeakWindow: draft.lowPeakWindow || undefined,
      });
      await get().fetchList();
      // 提交成功后清空本次勾选，保留其余参数作为下次默认值
      set({ draft: { ...get().draft, dataSourceIds: [] } });
      return {
        taskId: result.taskId,
        message: result.message ?? (single ? '扫描任务已发起，正在执行' : '批量扫描任务已受理'),
      };
    } catch (error) {
      const message = error instanceof ApiError ? error.message : '任务发起失败，请稍后重试';
      set({ submitError: message });
      return null;
    }
  },

  removeOne: async (id) => {
    try {
      await deleteTask(id);
      set({
        items: get().items.filter((item) => item.id !== id),
        total: Math.max(0, get().total - 1),
      });
      return null;
    } catch (error) {
      // 原样回显后端中文 message（如「任务正在运行，请先暂停或等待任务结束后再删除」）
      return error instanceof ApiError ? error.message : '删除失败，请稍后重试';
    }
  },

  startPolling: (taskId) => {
    get().stopPolling();
    const tick = async () => {
      try {
        await get().fetchList();
        const current = get().items.find((t) => t.id === taskId);
        // 任务进入终态则停止轮询
        if (current && isTerminalStatus(current.status)) {
          get().stopPolling();
          return;
        }
      } catch {
        /* 轮询失败静默重试，不打断页面 */
      }
      const timer = setTimeout(tick, 5000);
      set({ pollTimer: timer });
    };
    const timer = setTimeout(tick, 5000);
    set({ pollTimer: timer });
  },

  stopPolling: () => {
    const timer = get().pollTimer;
    if (timer) clearTimeout(timer);
    set({ pollTimer: null });
  },
}));
