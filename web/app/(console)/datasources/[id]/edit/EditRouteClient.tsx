'use client';

/**
 * 数据源编辑路由客户端入口：静态导出下以地址栏真实 id 为准（占位页 params 为 sample）。
 */

import { usePathId } from '@/lib/route';
import { Skeleton } from '@/components/ui/primitives';
import { DataSourceFormPage } from '../../DataSourceFormPage';

export function EditRouteClient() {
  const { id, resolved } = usePathId(1);
  if (!resolved) {
    return <Skeleton className="h-[320px] w-full" />;
  }
  return <DataSourceFormPage id={id} />;
}