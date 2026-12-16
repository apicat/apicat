import { useState, type FormEvent } from 'react'
import { CircleCheck } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { api } from '@/lib/api'
import { asError, MessageError, useI18n } from '@/lib/i18n'
import { PasswordField } from './PasswordField'
import { Feedback } from './resources'

export function ChangePassword({
  email,
  onClose,
  restoreFocus,
}: {
  email: string
  onClose: () => void
  restoreFocus: () => void
}) {
  const { t } = useI18n()
  const [status, setStatus] = useState<'editing' | 'saving' | 'done'>('editing')
  const [error, setError] = useState<Error>()
  const busy = status === 'saving'

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const data = new FormData(event.currentTarget)
    const currentPassword = String(data.get('currentPassword'))
    const newPassword = String(data.get('newPassword'))
    if (Array.from(newPassword).length < 10 || new TextEncoder().encode(newPassword).length > 72) {
      setError(new MessageError('密码至少 10 个字符，最多 72 字节。'))
      return
    }
    if (currentPassword === newPassword) {
      setError(new MessageError('新密码不能与当前密码相同'))
      return
    }
    if (newPassword !== data.get('confirmPassword')) {
      setError(new MessageError('两次输入的新密码不一致'))
      return
    }
    setStatus('saving')
    setError(undefined)
    try {
      await api('/cloud/password', {
        method: 'PUT',
        body: JSON.stringify({ currentPassword, newPassword }),
      })
      setStatus('done')
    } catch (e) {
      setError(asError(e))
      setStatus('editing')
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) onClose()
      }}
    >
      <DialogContent
        className="max-h-[90dvh] overflow-y-auto sm:max-w-[440px]"
        showCloseButton={!busy}
        onCloseAutoFocus={(event) => {
          event.preventDefault()
          restoreFocus()
        }}
      >
        {status === 'done' ? (
          <>
            <DialogHeader role="status">
              <DialogTitle className="flex items-center gap-2">
                <CircleCheck className="size-5 text-success" />
                {t('密码已修改')}
              </DialogTitle>
              <DialogDescription>
                {t('当前浏览器仍保持登录。请用新密码重新登录其他浏览器和 CLI。')}
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <DialogClose asChild>
                <Button autoFocus>{t('完成')}</Button>
              </DialogClose>
            </DialogFooter>
          </>
        ) : (
          <>
            <DialogHeader>
              <DialogTitle>{t('修改密码')}</DialogTitle>
              <DialogDescription className="break-all">{email}</DialogDescription>
            </DialogHeader>
            <form className="grid gap-4" onSubmit={submit} onInput={() => setError(undefined)}>
              <input type="hidden" name="username" autoComplete="username" value={email} />
              <fieldset className="grid min-w-0 gap-4" disabled={busy}>
                <PasswordField
                  name="currentPassword"
                  label={t('当前密码')}
                  autoComplete="current-password"
                />
                <PasswordField
                  name="newPassword"
                  label={t('新密码')}
                  autoComplete="new-password"
                  hint={t('密码至少 10 个字符，最多 72 字节。')}
                />
                <PasswordField
                  name="confirmPassword"
                  label={t('确认新密码')}
                  autoComplete="new-password"
                />
              </fieldset>
              <p className="text-sm text-muted-foreground">
                {t('修改后，其他浏览器和 CLI 需要重新登录。')}
              </p>
              {error && <Feedback error={error} />}
              <DialogFooter>
                <DialogClose asChild>
                  <Button type="button" variant="outline" disabled={busy}>
                    {t('取消')}
                  </Button>
                </DialogClose>
                <Button type="submit" disabled={busy}>
                  {t(busy ? '保存中…' : '保存密码')}
                </Button>
              </DialogFooter>
            </form>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
