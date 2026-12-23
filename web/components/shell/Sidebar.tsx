'use client';

/**
 * dbdlp 控制台 · 应用壳层 · 侧栏（04 文档 §2.2）
 *
 * 结构：品牌区（56px，与顶栏同高）→ 总览工作台顶层入口 → 4 组业务导航
 * （资产 / 识别 / 结果 / 交付）→ 底部固定「系统设置 / 只读状态 / 折叠开关」。
 * 激活态用半透明强调蓝底 + 纯白文字 + 浅蓝图标，**不用侧边条纹或彩色左边框**。
 * 图标统一 20px 并置于 20x20 定宽容器内，图标与文字间距 12px，条目高度 44px。
 */

import * as React from 'react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import {
  ChevronDown,
  Database,
  FileText,
  FileUp,
  LayoutDashboard,
  PanelLeftClose,
  PanelLeftOpen,
  ScanSearch,
  Settings,
  ShieldCheck,
  Table2,
} from 'lucide-react';
import { useUIStore } from '@/stores/useUIStore';
import { cn } from '@/lib/utils';

interface NavItem {
  href: string;
  label: string;
  icon: typeof LayoutDashboard;
}

interface NavGroup {
  label: string;
  items: NavItem[];
}

/** 总览工作台作为顶层入口，不单独占一个分组 */
export const HOME_ITEM: NavItem = { href: '/', label: '总览工作台', icon: LayoutDashboard };

/** 4 组业务导航（系统设置固定在侧栏底部，与低频设置区一起） */
export const NAV_GROUPS: NavGroup[] = [
  {
    label: '资产',
    items: [
      { href: '/datasources', label: '数据源管理', icon: Database },
      { href: '/datasources/import', label: '批量导入', icon: FileUp },
    ],
  },
  {
    label: '识别',
    items: [
      { href: '/tasks', label: '扫描任务', icon: ScanSearch },
      { href: '/rules', label: '规则管理', icon: ShieldCheck },
    ],
  },
  {
    label: '结果',
    items: [{ href: '/findings', label: '结果台账', icon: Table2 }],
  },
  {
    label: '交付',
    items: [{ href: '/reports', label: '报告中心', icon: FileText }],
  },
];

/** 固定于侧栏底部的低频入口 */
export const BOTTOM_ITEM: NavItem = { href: '/config', label: '系统设置', icon: Settings };

/** 判断某路径是否命中当前导航项 */
function isActive(pathname: string, href: string): boolean {
  if (href === '/') return pathname === '/';
  return pathname === href || pathname.startsWith(`${href}/`);
}

/** 单个导航项：定宽图标容器 + 12px 间距 + 44px 统一行高 */
function SidebarLink({
  item,
  active,
  collapsed,
}: {
  item: NavItem;
  active: boolean;
  collapsed: boolean;
}) {
  const Icon = item.icon;
  return (
    <Link
      href={item.href}
      aria-current={active ? 'page' : undefined}
      title={collapsed ? item.label : undefined}
      className={cn(
        'flex min-h-[var(--touch-target-min)] items-center gap-[var(--space-3)] rounded-[var(--radius-md)] px-[var(--space-3)] py-[var(--space-2)] text-[length:var(--text-sm)] leading-[var(--leading-compact)] transition-colors duration-[var(--motion-fast)] ease-[var(--ease-standard)] focus-visible:outline-none focus-visible:shadow-[var(--focus-ring)]',
        collapsed ? 'justify-center gap-0 px-0' : '',
        active
          ? 'bg-[var(--sidebar-item-active-bg)] font-[var(--weight-emphasize)] text-[var(--sidebar-item-active-fg)]'
          : 'text-[var(--sidebar-item-fg)] hover:bg-[var(--sidebar-item-hover)] hover:text-[var(--sidebar-item-active-fg)]',
      )}
    >
      <span
        className={cn(
          'flex h-[20px] w-[20px] shrink-0 items-center justify-center',
          active ? 'text-[var(--sidebar-item-active-icon)]' : 'text-current',
        )}
      >
        <Icon size={20} aria-hidden="true" />
      </span>
      {collapsed ? (
        <span className="sr-only">{item.label}</span>
      ) : (
        <span className="truncate">{item.label}</span>
      )}
    </Link>
  );
}

export function Sidebar() {
  const pathname = usePathname() ?? '/';
  const collapsed = useUIStore((s) => s.sidebarCollapsed);
  const toggleSidebar = useUIStore((s) => s.toggleSidebar);
  const [openGroups, setOpenGroups] = React.useState<Record<string, boolean>>({});

  return (
    <aside
      className={cn(
        'no-print flex shrink-0 flex-col border-r border-[var(--sidebar-divider)] bg-[var(--surface-brand)] transition-[width] duration-[var(--motion-base)] ease-[var(--ease-standard)]',
        collapsed ? 'w-[var(--sidebar-w-collapsed)]' : 'w-[var(--sidebar-w)]',
      )}
      aria-label="主导航"
    >
      {/* 品牌区：高度与顶栏一致（--topbar-h），双行字标紧凑组合 */}
      <div
        className={cn(
          'flex h-[var(--topbar-h)] shrink-0 items-center gap-[var(--space-3)] border-b border-[var(--sidebar-divider)] px-[var(--space-3)]',
          collapsed ? 'justify-center px-0' : '',
        )}
      >
        <span className="flex h-[30px] w-[30px] shrink-0 items-center justify-center rounded-[var(--radius-md)] border border-[var(--sidebar-divider)] bg-[var(--sidebar-mark-bg)]">
          <ShieldCheck size={18} className="text-[var(--fg-on-brand)]" aria-hidden="true" />
        </span>
        {collapsed ? null : (
          <span className="flex min-w-0 flex-col gap-[1px] leading-[var(--leading-tight)]">
            <span className="font-[family-name:var(--font-mono)] text-[length:var(--text-base)] font-[var(--weight-announce)] tracking-[0.08em] text-[var(--fg-on-brand)]">
              dbdlp
            </span>
            <span className="truncate text-[11px] font-[var(--weight-read)] leading-[var(--leading-compact)] text-[var(--sidebar-label)]">
              敏感数据扫描平台
            </span>
          </span>
        )}
      </div>

      {/* 导航区 */}
      <nav className="flex-1 overflow-y-auto px-[var(--space-2)] py-[var(--space-3)]">
        {/* 总览工作台：顶层入口，与业务分组用细线分隔 */}
        <div className="mb-[var(--space-3)] border-b border-[var(--sidebar-divider)] pb-[var(--space-3)]">
          <SidebarLink item={HOME_ITEM} active={isActive(pathname, HOME_ITEM.href)} collapsed={collapsed} />
        </div>

        {NAV_GROUPS.map((group) => {
          const open = openGroups[group.label] ?? true;
          return (
            <div key={group.label} className="mb-[var(--space-5)] last:mb-0">
              {collapsed ? (
                <div className="mb-[var(--space-1)] text-center text-[10px] text-[var(--sidebar-label)]">
                  {group.label.slice(0, 1)}
                </div>
              ) : (
                <button
                  type="button"
                  onClick={() => setOpenGroups((prev) => ({ ...prev, [group.label]: !open }))}
                  aria-expanded={open}
                  className="flex w-full items-center justify-between rounded-[var(--radius-sm)] px-[var(--space-3)] py-[var(--space-1)] text-[length:var(--text-xs)] font-[var(--weight-emphasize)] text-[var(--sidebar-label)] transition-colors duration-[var(--motion-fast)] hover:text-[var(--fg-on-brand)] focus-visible:outline-none focus-visible:shadow-[var(--focus-ring)]"
                >
                  <span>{group.label}</span>
                  <ChevronDown
                    size={14}
                    aria-hidden="true"
                    className={cn(
                      'opacity-70 transition-transform duration-[var(--motion-fast)]',
                      open ? '' : '-rotate-90',
                    )}
                  />
                </button>
              )}

              {open || collapsed ? (
                <ul className="mt-[2px] flex flex-col gap-[2px]">
                  {group.items.map((item) => (
                    <li key={item.href}>
                      <SidebarLink item={item} active={isActive(pathname, item.href)} collapsed={collapsed} />
                    </li>
                  ))}
                </ul>
              ) : null}
            </div>
          );
        })}
      </nav>

      {/* 底部固定区：系统设置（低频）+ 只读状态 + 折叠开关 */}
      <div className="flex shrink-0 flex-col gap-[var(--space-2)] border-t border-[var(--sidebar-divider)] p-[var(--space-2)]">
        <SidebarLink item={BOTTOM_ITEM} active={isActive(pathname, BOTTOM_ITEM.href)} collapsed={collapsed} />
        {collapsed ? null : (
          <div className="flex items-center gap-[var(--space-2)] px-[var(--space-3)] py-[var(--space-1)]">
            <span aria-hidden="true" className="h-[6px] w-[6px] shrink-0 rounded-full bg-[var(--c-green-200)]" />
            <span className="truncate text-[11px] text-[var(--sidebar-label)]">只读采集 · 本地部署</span>
          </div>
        )}
        <button
          type="button"
          onClick={toggleSidebar}
          aria-label={collapsed ? '展开侧栏' : '收起侧栏'}
          className={cn(
            'flex min-h-[var(--touch-target-min)] w-full items-center gap-[var(--space-3)] rounded-[var(--radius-md)] px-[var(--space-3)] text-[length:var(--text-sm)] text-[var(--sidebar-label)] transition-colors duration-[var(--motion-fast)] hover:bg-[var(--sidebar-item-hover)] hover:text-[var(--fg-on-brand)] focus-visible:outline-none focus-visible:shadow-[var(--focus-ring)]',
            collapsed ? 'justify-center gap-0 px-0' : '',
          )}
        >
          <span className="flex h-[20px] w-[20px] shrink-0 items-center justify-center">
            {collapsed ? (
              <PanelLeftOpen size={20} aria-hidden="true" />
            ) : (
              <PanelLeftClose size={20} aria-hidden="true" />
            )}
          </span>
          {collapsed ? null : <span>收起侧栏</span>}
        </button>
      </div>
    </aside>
  );
}