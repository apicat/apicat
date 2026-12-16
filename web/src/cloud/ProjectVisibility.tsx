import { useState } from 'react'
import { ChevronDown, Globe2, LockKeyhole } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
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
  onChange,
}: {
  id: string
  visibility: Visibility
  onChange: () => void
}) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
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
      setOpen(false)
      onChange()
    } catch (e) {
      setError(asError(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        setOpen(value)
        setError(undefined)
      }}
    >
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" aria-label={label} title={label}>
          <VisibilityLabel visibility={visibility} />
          <ChevronDown className="size-3.5 text-muted-foreground" />
        </Button>
      </DialogTrigger>
      <DialogContent>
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
          <Button variant="outline" disabled={busy} onClick={() => setOpen(false)}>
            {t('取消')}
          </Button>
          <Button disabled={busy} onClick={confirm}>
            {label}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
