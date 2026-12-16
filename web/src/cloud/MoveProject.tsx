import { useState } from 'react'
import { Info } from 'lucide-react'
import { Link } from 'react-router-dom'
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
import type { Project } from './Projects'
import { Feedback, useTeamOptions } from './resources'

type MoveProps = {
  project: Project
  onMoved: (team: { id: string; label: string }) => void
  busy: boolean
  setBusy: (value: boolean) => void
}

export function MoveProject({ project, onMoved, busy, setBusy }: MoveProps) {
  const { t } = useI18n()
  const { teams, error } = useTeamOptions()
  const [selected, setSelected] = useState('')
  const [failure, setFailure] = useState<Error>()
  const current = teams?.find((team) => team.id === project.teamId)
  const options = teams?.filter((team) => team.id !== project.teamId)
  const target = options?.find((team) => team.id === selected)

  async function move() {
    if (!target || busy) return
    setBusy(true)
    setFailure(undefined)
    try {
      await api('/cloud/projects/' + project.id + '/workspace', {
        method: 'PUT',
        body: JSON.stringify({ expectedTeamId: project.teamId ?? null, teamId: target.id }),
      })
      onMoved(target)
    } catch (e) {
      setFailure(asError(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <DialogHeader className="min-w-0">
        <DialogTitle>{t('转移项目')}</DialogTitle>
        <DialogDescription className="break-words">
          {t('「{project}」当前属于「{workspace}」。', {
            project: project.name,
            workspace: current?.label ?? project.teamName ?? t('个人工作区'),
          })}
        </DialogDescription>
      </DialogHeader>
      {!options ? (
        <Feedback error={error} />
      ) : !options.length ? (
        <p className="text-sm">
          {t('暂无可选团队，请先创建或加入其他团队。')}{' '}
          <Link className="text-brand-text hover:underline" to="/teams">
            {t('我的团队')}
          </Link>
        </p>
      ) : (
        <>
          <label className="grid min-w-0 gap-2 font-medium">
            {t('目标团队')}
            <select
              className="h-10 w-full min-w-0 rounded-md border bg-card px-3 font-normal"
              value={selected}
              disabled={busy}
              onChange={(e) => {
                setSelected(e.target.value)
                setFailure(undefined)
              }}
            >
              <option value="" disabled>
                {t('选择目标团队')}
              </option>
              {options.map((team) => (
                <option key={team.id} value={team.id}>
                  {team.label}
                </option>
              ))}
            </select>
          </label>
          <div className="flex gap-2.5 rounded-lg bg-muted p-3 text-sm leading-relaxed text-secondary-text">
            <Info className="mt-1 size-4 shrink-0" />
            <div className="space-y-2">
              <p>
                {t(
                  '项目负责人、成员、邀请和可见性保持不变。历史版本、文档链接和 CLI 绑定继续有效。',
                )}
              </p>
              <p>{t('目标团队负责人可查看最新版、更换项目负责人和再次转移项目。')}</p>
              {!project.canManage && <p>{t('转移前，项目负责人也需加入目标团队。')}</p>}
              {target &&
                !target.owner &&
                !project.canReadHistory &&
                project.visibility === 'private' && (
                  <p className="font-medium text-foreground">
                    {t('你未加入此私有项目，转移后将无法继续查看。')}
                  </p>
                )}
            </div>
          </div>
        </>
      )}
      {failure && <Feedback error={failure} />}
      <DialogFooter>
        <DialogClose asChild>
          <Button variant="outline" disabled={busy}>
            {t('取消')}
          </Button>
        </DialogClose>
        <Button disabled={!target || busy} onClick={move}>
          {t('确认转移')}
        </Button>
      </DialogFooter>
    </>
  )
}
