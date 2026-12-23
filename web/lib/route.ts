'use client';

/**
 * 静态导出动态路由的真实 id 解析。
 *
 * Next.js 静态导出下动态路由只会预生成 sample 占位页（generateStaticParams），
 * 直接打开 /tasks/<真实id>/ 时框架 params 可能仍是构建期烘焙的 sample，
 * 因此统一以浏览器地址栏路径为准；仅在客户端挂载后可用（resolved 为 true 后再取数）。
 */

import * as React from 'react';
import { usePathname } from 'next/navigation';

export interface RouteIdState {
  id: string;
  resolved: boolean;
}

/**
 * 读取地址栏路径中的动态段。
 * @param indexFromEnd 从末尾数第几段：/tasks/<id>/ 为 0；/datasources/<id>/edit/ 为 1。
 */
export function usePathId(indexFromEnd = 0): RouteIdState {
  const pathname = usePathname();
  const [state, setState] = React.useState<RouteIdState>({ id: '', resolved: false });

  React.useEffect(() => {
    // effect 仅在客户端执行：直接以地址栏为准，避免使用静态占位页烘焙的 params。
    const segs = window.location.pathname.split('/').filter(Boolean);
    const raw = segs[segs.length - 1 - indexFromEnd] ?? '';
    let id = raw;
    try {
      id = decodeURIComponent(raw);
    } catch {
      /* 非法转义时保留原始值 */
    }
    setState({ id, resolved: true });
  }, [pathname, indexFromEnd]);

  return state;
}