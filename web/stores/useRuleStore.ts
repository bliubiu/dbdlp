'use client';

/**
 * dbdlp 控制台 · 规则切片（04 文档 §2.5，P11）
 *
 * 职责：规则真源（DB）的列表、变更、导入导出与版本快照。
 */

import { create } from 'zustand';
import {
  createRule,
  deleteRule,
  exportRules,
  importRules,
  listRules,
  listRuleSnapshots,
  updateRule,
} from '@/services/system';
import { ApiError } from '@/services/http';
import type { RuleItem, RuleSnapshot, RuleWriteInput } from '@/types/api';

interface RuleState {
  rules: RuleItem[];
  version: string;
  snapshots: RuleSnapshot[];
  totalSnapshots: number;
  /** 选中的规则 id（右侧详情面板） */
  selectedId: string | null;
  loading: boolean;
  error: string | null;
  /** 操作反馈（中文） */
  notice: string | null;
  fetchRules: (version?: string) => Promise<void>;
  fetchSnapshots: () => Promise<void>;
  setSelected: (id: string | null) => void;
  saveRule: (input: RuleWriteInput, editing: boolean) => Promise<boolean>;
  removeRule: (ruleId: string) => Promise<boolean>;
  importYaml: (content: string) => Promise<boolean>;
  downloadYaml: () => Promise<void>;
  clearNotice: () => void;
}

export const useRuleStore = create<RuleState>((set) => ({
  rules: [],
  version: '',
  snapshots: [],
  totalSnapshots: 0,
  selectedId: null,
  loading: false,
  error: null,
  notice: null,

  fetchRules: async (version) => {
    set({ loading: true, error: null });
    try {
      const result = await listRules(version);
      set({
        rules: result.rules ?? [],
        version: result.version ?? '',
        loading: false,
      });
    } catch (error) {
      // 2002 规则加载失败 → 中文 Alert（§2.4）
      const message = error instanceof ApiError ? error.message : '规则清单加载失败，请稍后重试';
      set({ loading: false, error: message, rules: [] });
    }
  },

  fetchSnapshots: async () => {
    try {
      const result = await listRuleSnapshots({ page: 1, limit: 50 });
      set({ snapshots: result.items ?? [], totalSnapshots: result.total ?? 0 });
    } catch {
      /* 快照列表失败不阻断主表 */
    }
  },

  setSelected: (selectedId) => set({ selectedId }),

  saveRule: async (input, editing) => {
    set({ error: null, notice: null });
    try {
      const result = editing
        ? await updateRule(input.ruleId, input)
        : await createRule(input);
      set({ rules: result.rules ?? [], version: result.version ?? '', selectedId: input.ruleId });
      void useRuleStore.getState().fetchSnapshots();
      set({ notice: editing ? '规则已调整，新版本对新建任务即时生效' : '规则已新增，新版本对新建任务即时生效' });
      return true;
    } catch (error) {
      const message = error instanceof ApiError ? error.message : '保存规则失败，请稍后重试';
      set({ error: message });
      return false;
    }
  },

  removeRule: async (ruleId) => {
    set({ error: null, notice: null });
    try {
      const result = await deleteRule(ruleId);
      set({ rules: result.rules ?? [], version: result.version ?? '', selectedId: null });
      void useRuleStore.getState().fetchSnapshots();
      set({ notice: '规则已删除，新版本对新建任务即时生效' });
      return true;
    } catch (error) {
      const message = error instanceof ApiError ? error.message : '删除规则失败，请稍后重试';
      set({ error: message });
      return false;
    }
  },

  importYaml: async (content) => {
    set({ error: null, notice: null });
    try {
      const result = await importRules(content);
      set({ rules: result.rules ?? [], version: result.version ?? '', selectedId: null });
      void useRuleStore.getState().fetchSnapshots();
      set({ notice: '规则物料已导入数据库，新版本对新建任务即时生效' });
      return true;
    } catch (error) {
      const message = error instanceof ApiError ? error.message : '导入规则物料失败，请稍后重试';
      set({ error: message });
      return false;
    }
  },

  downloadYaml: async () => {
    set({ error: null });
    try {
      const blob = await exportRules();
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = 'rules.yaml';
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
      set({ notice: '已导出当前规则物料 rules.yaml' });
    } catch (error) {
      const message = error instanceof ApiError ? error.message : '导出规则物料失败';
      set({ error: message });
    }
  },

  clearNotice: () => set({ notice: null }),
}));
