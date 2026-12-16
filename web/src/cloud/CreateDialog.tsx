import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { Globe2, LockKeyhole, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { api } from '@/lib/api'
import { asError, useI18n } from '@/lib/i18n'
import { Feedback, useResource } from './resources'

function WorkspacePicker() {
  const { t } = useI18n()
  const result = useResource<{ id: string; name: string }[]>('/cloud/teams')
  const counts = new Map<string, number>()
  for (const team of result?.data ?? []) {
    counts.set(team.name, (counts.get(team.name) ?? 0) + 1)
  }
  return (
    <>
      <label className="grid gap-2 font-medium">
        {t('所属工作区')}
        <select
          name="teamId"
          className="h-10 w-full min-w-0 rounded-md border bg-card px-3 font-normal"
        >
          <option value="">{t('个人工作区')}</option>
          {result?.data?.map((team) => (
            <option value={team.id} key={team.id}>
              {counts.get(team.name) === 1 ? team.name : team.name + ' · ' + team.id.slice(0, 8)}
            </option>
          ))}
        </select>
      </label>
      {result?.error && <Feedback error={result.error} />}
    </>
  )
}

export function CreateDialog({
  teamId,
  createTeam = false,
}: {
  teamId?: string
  createTeam?: boolean
}) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [error, setError] = useState<Error>()
  const [busy, setBusy] = useState(false)
  const title = t(createTeam ? '创建团队' : teamId ? '创建团队项目' : '创建项目')

  async function create(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    const name = data.get('name')
    const path = createTeam ? '/teams' : '/projects'
    setBusy(true)
    setError(undefined)
    try {
      const result = await api<{ id: string }>('/cloud' + path, {
        method: 'POST',
        body: JSON.stringify(
          createTeam
            ? { name }
            : {
                name,
                visibility: data.get('visibility'),
                teamId: teamId || data.get('teamId') || undefined,
              },
        ),
      })
      setOpen(false)
      navigate(path + '/' + result.id)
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
        if (!busy) {
          setOpen(value)
          setError(undefined)
        }
      }}
    >
      <DialogTrigger asChild>
        <Button>
          <Plus />
          {title}
        </Button>
      </DialogTrigger>
      <DialogContent showCloseButton={!busy} className="sm:max-w-[440px]">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className="sr-only">
            {t(createTeam ? '团队名称' : '项目名称')}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={create} className="grid gap-5">
          <label className="grid gap-2 font-medium">
            {t(createTeam ? '团队名称' : '项目名称')}
            <Input required name="name" maxLength={180} className="font-normal" />
          </label>
          {!createTeam && (
            <>
              {!teamId && <WorkspacePicker />}
              <fieldset className="grid gap-2">
                <legend className="mb-2 font-medium">{t('项目可见性')}</legend>
                {(['private', 'public'] as const).map((value) => {
                  const locked = value === 'private'
                  const Icon = locked ? LockKeyhole : Globe2
                  return (
                    <label
                      key={value}
                      className="flex cursor-pointer items-center gap-3 rounded-lg border p-3 hover:bg-hover has-checked:border-primary has-checked:bg-selected/60"
                    >
                      <Icon size={18} className="shrink-0 text-secondary-text" />
                      <span className="flex-1 font-medium">
                        {t(locked ? '私有项目' : '公开项目')}
                        <span className="mt-0.5 block text-xs font-normal text-muted-foreground">
                          {t(locked ? '仅授权用户可访问' : '任何持有链接的人都能查看最新版')}
                        </span>
                      </span>
                      <input
                        type="radio"
                        name="visibility"
                        className="size-4 accent-foreground"
                        value={value}
                        defaultChecked={locked}
                      />
                    </label>
                  )
                })}
              </fieldset>
            </>
          )}
          {error && <Feedback error={error} />}
          <DialogFooter>
            <DialogClose asChild>
              <Button type="button" variant="outline" disabled={busy}>
                {t('取消')}
              </Button>
            </DialogClose>
            <Button disabled={busy}>{title}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
