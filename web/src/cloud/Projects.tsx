import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ChevronRight, Globe, LockKeyhole, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { asError, useI18n } from '@/lib/i18n'
import { Feedback, useResource } from './resources'
import type { Visibility } from './ProjectVisibility'
import { ProjectOwnership } from './ProjectOwnership'

export type Project = {
  id: string
  name: string
  teamId?: string
  teamName?: string
  revision: number
  visibility: Visibility
  canReadHistory: boolean
  canManage: boolean
  canPublish: boolean
  publishedAt?: string
}
export function CreateProject({ teamId }: { teamId?: string }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [error, setError] = useState<Error>()
  const [busy, setBusy] = useState(false)
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError(undefined)
    setBusy(true)
    try {
      const project = await api<Project>('/cloud/projects', {
        method: 'POST',
        body: JSON.stringify({ ...Object.fromEntries(new FormData(event.currentTarget)), teamId }),
      })
      navigate('/projects/' + project.id)
    } catch (e) {
      setError(asError(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form
      onSubmit={create}
      className="flex flex-wrap items-end gap-3 rounded-xl border bg-card p-5"
    >
      <label className="grid flex-1 gap-2 text-sm">
        {t('项目名称')}
        <Input name="name" required maxLength={180} />
      </label>
      <label className="grid gap-2 text-sm">
        {t('项目可见性')}
        <select
          name="visibility"
          defaultValue="private"
          className="h-9 rounded-md border bg-background px-3"
        >
          <option value="private">{t('私有项目')}</option>
          <option value="public">{t('公开项目')}</option>
        </select>
      </label>
      <Button disabled={busy}>
        <Plus size={16} />
        {t(teamId ? '创建团队项目' : '创建个人项目')}
      </Button>
      {error && <Feedback error={error} />}
    </form>
  )
}

type ProjectListProps = {
  projects: Project[]
  onTransferred?: (project: string, email: string) => void
}

function ProjectList({ projects, onTransferred }: ProjectListProps) {
  const { team } = useParams()
  const { t } = useI18n()
  return (
    <ul className="divide-y rounded-xl border bg-card">
      {projects.map((p) => (
        <li key={p.id} className="flex flex-wrap items-center">
          <Link
            className="flex min-w-0 flex-1 items-center gap-3 p-4 hover:bg-hover"
            to={'/projects/' + p.id}
          >
            {p.visibility === 'public' ? (
              <Globe size={16} aria-label={t('公开项目')} />
            ) : (
              <LockKeyhole size={16} aria-label={t('私有项目')} />
            )}
            <span className="min-w-0 flex-1 break-words font-medium">
              {p.name}
              {p.teamName && p.teamId !== team && (
                <span className="ml-2 text-xs font-normal text-muted-foreground">{p.teamName}</span>
              )}
            </span>
            <span className="text-sm text-muted-foreground">
              {p.revision ? t('第 {revision} 版', { revision: p.revision }) : t('尚未发布')}
            </span>
            <ChevronRight size={16} />
          </Link>
          {onTransferred && p.teamId && (
            <ProjectOwnership project={p} teamId={p.teamId} onTransferred={onTransferred} />
          )}
        </li>
      ))}
    </ul>
  )
}

export function ProjectGroups({ projects, onTransferred }: ProjectListProps) {
  const { t } = useI18n()
  const joined = projects.filter((p) => p.canReadHistory)
  const other = projects.filter((p) => !p.canReadHistory)
  if (!projects.length) return <p className="text-muted-foreground">{t('尚无项目')}</p>
  if (!other.length) return <ProjectList projects={joined} onTransferred={onTransferred} />
  return (
    <>
      {joined.length > 0 && (
        <section>
          <h2 className="mb-3 font-semibold">{t('我参与的项目')}</h2>
          <ProjectList projects={joined} onTransferred={onTransferred} />
        </section>
      )}
      <section>
        <h2 className="mb-3 font-semibold">{t('团队其他项目')}</h2>
        <ProjectList projects={other} onTransferred={onTransferred} />
      </section>
    </>
  )
}

export function Projects() {
  const { t } = useI18n()
  const list = useResource<Project[]>('/cloud/projects')
  return (
    <section className="mx-auto max-w-4xl space-y-6">
      <h1 className="text-3xl font-semibold">{t('我的项目')}</h1>
      <CreateProject />
      {list?.data ? <ProjectGroups projects={list.data} /> : <Feedback error={list?.error} />}
    </section>
  )
}
