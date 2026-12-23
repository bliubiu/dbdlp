import type { Metadata, Viewport } from 'next';
import { Archivo, Inter, JetBrains_Mono } from 'next/font/google';
import './globals.css';
import { ToastContainer } from '@/components/shell/ToastContainer';
import { DensityProvider } from '@/components/shell/DensityProvider';
import { CommandPalette } from '@/components/shell/CommandPalette';
import { TooltipProvider } from '@/components/ui/overlays';

// 04 文档 §5.4 字体契约：Archivo（展示）/ Inter（正文）/ JetBrains Mono（数字与代码），
// 构建期自托管为静态资源；中文回退见 tokens.css 的系统 CJK 字体栈。
const fontDisplay = Archivo({
  subsets: ['latin'],
  variable: '--font-archivo',
  display: 'swap',
});

const fontBody = Inter({
  subsets: ['latin'],
  variable: '--font-inter',
  display: 'swap',
});

const fontMono = JetBrains_Mono({
  subsets: ['latin'],
  variable: '--font-jetbrains',
  display: 'swap',
});

export const metadata: Metadata = {
  title: '数据库敏感数据扫描发现平台',
  description: '资产数据源管理、扫描任务、字段台账与报告中心',
};

export const viewport: Viewport = {
  width: 'device-width',
  initialScale: 1,
  // 允许 200% 缩放不丢内容（§8.5）
  maximumScale: 2,
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html
      lang="zh-CN"
      data-theme="light"
      data-density="default"
      suppressHydrationWarning
      className={`${fontDisplay.variable} ${fontBody.variable} ${fontMono.variable}`}
    >
      <body className="min-h-screen bg-[var(--bg)] text-[var(--fg)] antialiased">
        <DensityProvider>
          <TooltipProvider delayDuration={300} skipDelayDuration={200}>
            {children}
          </TooltipProvider>
          <ToastContainer />
          <CommandPalette />
        </DensityProvider>
      </body>
    </html>
  );
}
