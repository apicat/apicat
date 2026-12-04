import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ChevronRight, Plus, Users } from 'lucide-react'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { asError, useI18n } from '@/lib/i18n'
import { CreateProject, ProjectGroups, type Project } from './Projects'
import { Feedback, useResource } from './resources'

type Team = { id: string; name: string; owner: boolean }

export function Teams() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const teams = useResource<Team[]>('/cloud/teams')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Error>()
  async function create(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    setError(undefined)
    try {
      const team = await api<Team>('/cloud/teams', {
        method: 'POST',
        body: JSON.stringify(Object.fromEntries(new FormData(e.currentTarget))),
      })
      navigate('/teams/' + team.id)
    } catch (e) {
      setError(asError(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="mx-auto max-w-4xl space-y-6">
      <Link to="/" className="text-sm text-muted-foreground underline">
        {t('我的项目')}
      </Link>
      <h1 className="text-3xl font-semibold">{t('我的团队')}</h1>
      <form
        onSubmit={create}
        className="flex flex-wrap items-end gap-3 rounded-xl border bg-card p-5"
      >
        <label className="grid flex-1 gap-2 text-sm">
          {t('团队名称')}
          <Input name="name" required maxLength={180} />
        </label>
        <Button disabled={busy}>
          <Plus size={16} />
          {t('创建团队')}
        </Button>
      </form>
      {error && <Feedback error={error} />}
      {!teams?.data ? (
        <Feedback error={teams?.error} />
      ) : !teams.data.length ? (
        <p className="text-muted-foreground">{t('尚无团队')}</p>
      ) : (
        <ul className="divide-y rounded-xl border bg-card">
          {teams.data.map((team) => (
            <li key={team.id}>
              <Link className="flex items-center gap-3 p-4 hover:bg-hover" to={'/teams/' + team.id}>
                <Users size={16} />
                <span className="flex-1 font-medium">{team.name}</span>
                <span className="text-sm text-muted-foreground">
                  {t(team.owner ? '团队负责人' : '成员')}
                </span>
                <ChevronRight size={16} />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

export function TeamPage() {
  const { team: id } = useParams()
  return <TeamDetails key={id} id={id!} />
}

function TeamDetails({ id }: { id: string }) {
  const { t } = useI18n()
  const [refresh, setRefresh] = useState(0)
  const [transfer, setTransfer] = useState<{ project: string; email: string }>()
  const data = useResource<{ team: Team; projects: Project[] }>('/cloud/teams/' + id, refresh)
  if (!data?.data) return <Feedback error={data?.error} />
  const { team, projects } = data.data
  return (
    <section className="mx-auto max-w-4xl space-y-6">
      <Link className="text-sm text-muted-foreground underline" to="/teams">
        {t('我的团队')}
      </Link>
      <div className="flex items-center gap-4">
        <h1 className="flex-1 text-3xl font-semibold">{team.name}</h1>
        {team.owner && (
          <Link className="text-sm underline" to={'/teams/' + team.id + '/members'}>
            {t('管理团队成员')}
          </Link>
        )}
      </div>
      <CreateProject teamId={team.id} />
      {transfer && <p role="status">{t('已将「{project}」移交给 {email}', transfer)}</p>}
      <ProjectGroups
        projects={projects}
        onTransferred={
          team.owner
            ? (project, email) => {
                setTransfer({ project, email })
                setRefresh((v) => v + 1)
              }
            : undefined
        }
      />
    </section>
  )
}
