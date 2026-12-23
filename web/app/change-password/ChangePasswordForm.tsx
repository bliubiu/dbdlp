'use client';

/**
 * dbdlp 控制台 · 首次登录强制改密表单
 *
 * 默认 admin/admin 账号首次登录必须修改初始口令；改密成功后服务端注销全部会话，
 * 前端跳回登录页，必须使用新口令重新登录才能访问控制台。
 */

import * as React from 'react';
import { useRouter } from 'next/navigation';
import { CircleX, Info, KeyRound, LoaderCircle, ShieldCheck } from 'lucide-react';
import { useAuthStore } from '@/stores/useAuthStore';
import { Button } from '@/components/ui/button';
import { Field, Input } from '@/components/ui/input';
import { Alert } from '@/components/ui/primitives';

interface FieldErrors {
  oldPassword?: string;
  newPassword?: string;
  confirmPassword?: string;
}

export function ChangePasswordForm() {
  const router = useRouter();
  const changePassword = useAuthStore((s) => s.changePassword);
  const pending = useAuthStore((s) => s.pending);
  const error = useAuthStore((s) => s.error);
  const clearError = useAuthStore((s) => s.clearError);

  const [oldPassword, setOldPassword] = React.useState('');
  const [newPassword, setNewPassword] = React.useState('');
  const [confirmPassword, setConfirmPassword] = React.useState('');
  const [fieldErrors, setFieldErrors] = React.useState<FieldErrors>({});

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    clearError();
    const errors: FieldErrors = {};
    if (!oldPassword) errors.oldPassword = '请输入当前密码';
    if (!newPassword) {
      errors.newPassword = '请输入新密码';
    } else if (newPassword.length < 8 || newPassword.length > 64) {
      errors.newPassword = '新密码长度必须为 8~64 个字符';
    } else if (newPassword === oldPassword) {
      errors.newPassword = '新密码不能与当前密码相同';
    }
    if (!confirmPassword) {
      errors.confirmPassword = '请再次输入新密码';
    } else if (confirmPassword !== newPassword) {
      errors.confirmPassword = '两次输入的新密码不一致';
    }
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) {
      const first = errors.oldPassword ? 'old-password' : errors.newPassword ? 'new-password' : 'confirm-password';
      document.getElementById(first)?.focus();
      return;
    }

    const ok = await changePassword(oldPassword, newPassword);
    if (ok) {
      router.replace('/login/?changed=1');
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] px-[var(--gutter-phone)]">
      <div className="w-full max-w-[420px]">
        <div className="mb-[var(--space-6)] flex flex-col items-center gap-[var(--space-2)] text-center">
          <span className="inline-flex h-[48px] w-[48px] items-center justify-center rounded-[var(--radius-lg)] bg-[var(--surface-brand)]">
            <ShieldCheck size={24} className="text-[var(--fg-on-brand)]" aria-hidden="true" />
          </span>
          <h1 className="text-[length:var(--text-lg)] font-[var(--weight-announce)] text-[var(--fg)]">首次登录安全设置</h1>
          <p className="text-[length:var(--text-xs)] text-[var(--muted)]">请先修改初始密码，再使用新密码登录控制台</p>
        </div>

        <form
          onSubmit={handleSubmit}
          className="flex flex-col gap-[var(--space-4)] rounded-[var(--card-radius)] border border-[var(--card-border)] bg-[var(--surface)] p-[var(--space-6)]"
          noValidate
        >
          {error ? (
            <Alert tone="danger" title="修改未通过">
              <span className="flex items-center gap-[var(--space-1)]">
                <CircleX size={16} aria-hidden="true" />
                {error}
              </span>
            </Alert>
          ) : null}

          <Field label="当前密码" htmlFor="old-password" error={fieldErrors.oldPassword} required>
            <div className="relative">
              <KeyRound
                size={16}
                aria-hidden="true"
                className="pointer-events-none absolute left-[var(--space-3)] top-1/2 -translate-y-1/2 text-[var(--meta)]"
              />
              <Input
                id="old-password"
                name="oldPassword"
                type="password"
                autoComplete="current-password"
                value={oldPassword}
                onChange={(e) => setOldPassword(e.target.value)}
                aria-invalid={fieldErrors.oldPassword ? 'true' : undefined}
                aria-describedby={fieldErrors.oldPassword ? 'old-password-error' : undefined}
                placeholder="请输入当前密码"
                className="pl-[var(--space-8)]"
              />
            </div>
          </Field>

          <Field label="新密码" htmlFor="new-password" error={fieldErrors.newPassword} required>
            <div className="relative">
              <KeyRound
                size={16}
                aria-hidden="true"
                className="pointer-events-none absolute left-[var(--space-3)] top-1/2 -translate-y-1/2 text-[var(--meta)]"
              />
              <Input
                id="new-password"
                name="newPassword"
                type="password"
                autoComplete="new-password"
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                aria-invalid={fieldErrors.newPassword ? 'true' : undefined}
                aria-describedby={fieldErrors.newPassword ? 'new-password-error' : undefined}
                placeholder="8~64 个字符"
                className="pl-[var(--space-8)]"
              />
            </div>
          </Field>

          <Field label="确认新密码" htmlFor="confirm-password" error={fieldErrors.confirmPassword} required>
            <div className="relative">
              <KeyRound
                size={16}
                aria-hidden="true"
                className="pointer-events-none absolute left-[var(--space-3)] top-1/2 -translate-y-1/2 text-[var(--meta)]"
              />
              <Input
                id="confirm-password"
                name="confirmPassword"
                type="password"
                autoComplete="new-password"
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                aria-invalid={fieldErrors.confirmPassword ? 'true' : undefined}
                aria-describedby={fieldErrors.confirmPassword ? 'confirm-password-error' : undefined}
                placeholder="请再次输入新密码"
                className="pl-[var(--space-8)]"
              />
            </div>
          </Field>

          <Button type="submit" size="md" loading={pending} className="w-full">
            {pending ? (
              <>
                <LoaderCircle size={20} aria-hidden="true" className="animate-spin" />
                正在修改…
              </>
            ) : (
              <>
                <KeyRound size={20} aria-hidden="true" />
                修改并重新登录
              </>
            )}
          </Button>

          <p className="flex items-start gap-[var(--space-2)] text-[length:var(--text-xs)] leading-[var(--leading-compact)] text-[var(--muted)]">
            <Info size={14} aria-hidden="true" className="mt-[2px] shrink-0" />
            <span>修改成功后当前会话立即失效，请使用新密码重新登录。</span>
          </p>
        </form>
      </div>
    </div>
  );
}
