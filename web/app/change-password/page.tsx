import type { Metadata } from 'next';
import { ChangePasswordForm } from './ChangePasswordForm';

export const metadata: Metadata = {
  title: '首次登录修改密码 · 数据库敏感数据扫描发现平台',
};

export default function ChangePasswordPage() {
  return <ChangePasswordForm />;
}
