import { useState } from 'react'
import { Globe2, LockKeyhole } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DialogClose,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { api } from '@/lib/api'
import { asError, useI18n } from '@/lib/i18n'
import { Feedback } from './resources'

export type Visibility = 'private' | 'public'

export function VisibilityLabel({ visibility }: { visibility: Visibility }) {
  const { t } = useI18n()
  const isPublic = visibility === 'public'
  const Icon = isPublic ? Globe2 : LockKeyhole
  return (
    <span className="inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap text-xs font-medium text-secondary-text">
      <Icon size={13} />
      {t(isPublic ? '公开' : '私有')}
    </span>
  )
}

export function ProjectVisibility({
  id,
  visibility,
  busy,
  setBusy,
  onChange,
}: {
  id: string
  visibility: Visibility
  busy: boolean
  setBusy: (value: boolean) => void
  onChange: () => void
}) {
  const { t } = useI18n()
  const [error, setError] = useState<Error>()
  const makePublic = visibility === 'private'
  const label = t(makePublic ? '设为公开' : '设为私有')

  async function confirm() {
    setBusy(true)
    setError(undefined)
    try {
      await api('/cloud/projects/' + id + '/visibility', {
        method: 'PATCH',
        body: JSON.stringify({ visibility: makePublic ? 'public' : 'private' }),
      })
      onChange()
    } catch (e) {
      setError(asError(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <DialogHeader>
        <DialogTitle>{label}</DialogTitle>
        <DialogDescription>
          {t(
            makePublic
              ? '任何持有链接的人都可以免登录查看最新版文档和 OpenAPI 源文件。历史版本仅项目成员可见。'
              : '保存后，项目外的访客将失去对文档及其源文件的访问权限。',
          )}
        </DialogDescription>
      </DialogHeader>
      {error && <Feedback error={error} />}
      <DialogFooter>
        <DialogClose asChild>
          <Button variant="outline" disabled={busy}>
            {t('取消')}
          </Button>
        </DialogClose>
        <Button disabled={busy} onClick={confirm}>
          {label}
        </Button>
      </DialogFooter>
    </>
  )
}
