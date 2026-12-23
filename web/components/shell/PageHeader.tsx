'use client';

/**
 * dbdlp 控制台 · 应用壳层 · 页头（P01 ~ P12 共用）
 *
 * 统一「标题 + 说明 + 可选提示 + 右侧操作区」的页头结构与节奏：
 * 底部 1px 细线分隔，让每页首屏形成清晰的版面锚点。
 */

import * as React from 'react';
import { cn } from '@/lib/utils';

export function PageHeader({
  title,
  description,
  eyebrow,
  hint,
  actions,
  className,
}: {
  title: string;
  description?: string;
  /** 标题上方的辅助导航（如返回链接） */
  eyebrow?: React.ReactNode;
  /** 标题下方的附加说明（如低峰提示、脱敏提示） */
  hint?: React.ReactNode;
  /** 右侧操作按钮组 */
  actions?: React.ReactNode;
  className?: string;
}) {
  return (
    <header
      className={cn(
        'flex flex-wrap items-end justify-between gap-x-[var(--space-4)] gap-y-[var(--space-3)] border-b border-[var(--border-soft)] pb-[var(--space-4)]',
        className,
      )}
    >
      <div className="flex min-w-0 flex-col gap-[var(--space-1)]">
        {eyebrow ? <div className="mb-[var(--space-1)] flex items-center">{eyebrow}</div> : null}
        <h1 className="text-balance">{title}</h1>
        {description ? (
          <p className="max-w-[76ch] text-[length:var(--text-sm)] text-[var(--muted)]">{description}</p>
        ) : null}
        {hint ? <div className="flex flex-wrap items-center gap-[var(--space-2)]">{hint}</div> : null}
      </div>
      {actions ? (
        <div className="flex flex-wrap items-center gap-[var(--space-2)]">{actions}</div>
      ) : null}
    </header>
  );
}