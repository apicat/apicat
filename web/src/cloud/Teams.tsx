import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, ArrowUpRight, Users } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { useI18n } from '@/lib/i18n'
import { ProjectGroups, ProjectMark, type Project } from './Projects'
import { CreateDialog } from './CreateDialog'
import { Feedback, useResource } from './resources'
import { WorkspaceArt } from './WorkspaceArt'

type Team = { id: string; name: string; owner: boolean }

export function Teams() {
  const { t } = useI18n()
  const teams = useResource<Team[]>('/cloud/teams')
  return (
    <section className="cloud-page">
      <div className="flex items-center justify-between gap-3">
        <h1 className="cloud-title">{t('我的团队')}</h1>
        {!!teams?.data?.length && <CreateDialog createTeam />}
      </div>
      {!teams?.data ? (
        <Feedback error={teams?.error} />
      ) : !teams.data.length ? (
        <section className="cloud-surface flex flex-col items-center px-4 py-16 text-center">
          <WorkspaceArt compact />
          <h2 className="mt-4 text-xl font-semibold">{t('尚无团队')}</h2>
          <p className="mt-2 mb-6 text-muted-foreground">{t('创建团队，邀请成员一起管理项目。')}</p>
          <CreateDialog createTeam />
        </section>
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {teams.data.map((team) => (
            <li key={team.id}>
              <Link
                className="cloud-surface flex h-full items-center gap-4 p-5 transition-colors hover:border-border-strong hover:shadow-sm"
                to={'/teams/' + team.id}
              >
                <ProjectMark id={team.id} team />
                <span className="min-w-0 flex-1">
                  <span className="block break-words text-base font-semibold">{team.name}</span>
                  <span className="text-[13px] text-muted-foreground">
                    {t(team.owner ? '团队负责人' : '成员')}
                  </span>
                </span>
                <ArrowUpRight size={16} className="shrink-0 text-muted-foreground" />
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
    <section className="cloud-page">
      <Link className="cloud-back" to="/teams">
        <ArrowLeft size={15} />
        {t('我的团队')}
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="cloud-title">{team.name}</h1>
        <div className="flex flex-wrap items-center gap-2">
          {team.owner && (
            <Button asChild variant="outline">
              <Link to={'/teams/' + team.id + '/members'}>
                <Users />
                {t('管理团队成员')}
              </Link>
            </Button>
          )}
          {projects.length > 0 && <CreateDialog teamId={team.id} />}
        </div>
      </div>
      {transfer && (
        <p role="status" className="break-words text-success">
          {t('已将「{project}」移交给 {email}', transfer)}
        </p>
      )}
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
