import { useState } from 'react'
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
import { asError, MessageError, useI18n } from '@/lib/i18n'
import type { Project } from './Projects'
import { Feedback, useResource } from './resources'

type Account = { id: string; email: string }
type Ownership = { owner: Account; candidates: Account[] }

export function ProjectOwnership({
  project,
  teamId,
  onTransferred,
}: {
  project: Project
  teamId: string
  onTransferred: (project: string, email: string) => void
}) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const title = t('移交「{name}」的负责人', { name: project.name })
  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        if (!busy) setOpen(value)
      }}
    >
      <DialogTrigger asChild>
        <Button className="text-secondary-text" size="sm" variant="outline" aria-label={title}>
          {t('移交负责人')}
        </Button>
      </DialogTrigger>
      {open && (
        <DialogContent showCloseButton={!busy}>
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>
              {t('新负责人可以管理成员和项目可见性。原负责人保留发布权限。')}
            </DialogDescription>
          </DialogHeader>
          <OwnershipForm
            path={'/cloud/teams/' + teamId + '/projects/' + project.id + '/owner'}
            busy={busy}
            setBusy={setBusy}
            onCancel={() => setOpen(false)}
            onDone={(email) => {
              setOpen(false)
              onTransferred(project.name, email)
            }}
          />
        </DialogContent>
      )}
    </Dialog>
  )
}

function OwnershipForm({
  path,
  busy,
  setBusy,
  onCancel,
  onDone,
}: {
  path: string
  busy: boolean
  setBusy: (value: boolean) => void
  onCancel: () => void
  onDone: (email: string) => void
}) {
  const { t } = useI18n()
  const [refresh, setRefresh] = useState(0)
  const result = useResource<Ownership>(path, refresh)
  const [selected, setSelected] = useState('')
  const [error, setError] = useState<Error>()
  const data = result?.data
  const next = data?.candidates.find((candidate) => candidate.id === selected)
  async function confirm() {
    if (!data || !next) return
    setBusy(true)
    setError(undefined)
    try {
      await api(path, {
        method: 'PUT',
        body: JSON.stringify({ expectedOwnerId: data.owner.id, newOwnerId: next.id }),
      })
      onDone(next.email)
    } catch (e) {
      setError(asError(e))
      if (e instanceof MessageError && e.key === '项目负责人已变更，请重新确认移交') {
        setSelected('')
        setRefresh((value) => value + 1)
      }
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      {!data ? (
        <Feedback error={result?.error} />
      ) : (
        <>
          <p className="break-words text-sm">
            {t('当前负责人为 {email}', { email: data.owner.email })}
          </p>
          {data.candidates.length ? (
            <label className="grid gap-2 text-sm">
              {t('新负责人')}
              <select
                className="h-9 min-w-0 rounded-md border bg-background px-3"
                value={selected}
                disabled={busy}
                onChange={(e) => setSelected(e.target.value)}
              >
                <option value="" disabled>
                  {t('选择团队成员')}
                </option>
                {data.candidates.map((candidate) => (
                  <option key={candidate.id} value={candidate.id}>
                    {candidate.email}
                  </option>
                ))}
              </select>
            </label>
          ) : (
            <p className="text-sm text-muted-foreground">{t('请先邀请其他成员加入团队')}</p>
          )}
        </>
      )}
      {error && <Feedback error={error} />}
      <DialogFooter>
        <Button variant="outline" disabled={busy} onClick={onCancel}>
          {t('取消')}
        </Button>
        <Button disabled={!next || busy} onClick={confirm}>
          {t('确认移交')}
        </Button>
      </DialogFooter>
    </>
  )
}
