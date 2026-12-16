import { useState, type ReactNode } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { ArrowLeft, Terminal } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Code } from '@/components/docs'
import { documentPath } from '@/lib/utils'
import { MessageError, useI18n } from '@/lib/i18n'
import { ProjectMark, type Project } from './Projects'
import { ProjectActions } from './ProjectActions'
import { Reader } from './Reader'
import { Feedback, useResource } from './resources'

function FirstPublication({ project }: { project: Project }) {
  const { t } = useI18n()
  const base = window.location.origin + documentPath(project.id)
  return (
    <section className="cloud-surface mx-auto mt-10 max-w-2xl p-5 sm:p-8">
      <div className="mb-5 grid size-11 place-items-center rounded-xl bg-selected text-brand-text">
        <Terminal size={22} />
      </div>
      <h2 className="text-xl font-semibold">
        {t(project.canPublish ? '发布第一份 API 文档' : '项目尚未发布文档')}
      </h2>
      {project.canReadHistory && (
        <div className="mt-2 grid gap-5 [&_pre]:whitespace-pre-wrap [&_pre]:break-all">
          <p className="text-muted-foreground">
            {t('在终端使用 apicat-cli login 登录当前实例，然后在本地项目根目录执行以下命令。')}
          </p>
          <Code label={t('绑定本地项目')} value={'apicat-cli bind ' + base} />
          {project.canPublish && <Code label={t('发布文档')} value="apicat-cli publish" />}
        </div>
      )}
    </section>
  )
}

export function ProjectPage({ login }: { login?: ReactNode }) {
  const { projectId, revision } = useParams()
  const { t } = useI18n()
  const { key } = useLocation()
  const [refresh, setRefresh] = useState(0)
  const [moved, setMoved] = useState<{ key: string; id: string; label: string }>()
  const [signingIn, setSigningIn] = useState(false)
  const details = useResource<Project>('/cloud/projects/' + projectId, key + ':' + refresh)
  const [search, setSearch] = useState({ projectId, revision, query: '' })
  if (
    login &&
    (signingIn ||
      (details?.error instanceof MessageError && details.error.key === '请登录或检查邮箱和密码'))
  )
    return login
  const destination = moved?.key === key ? moved : undefined
  if (
    destination &&
    details?.error instanceof MessageError &&
    details.error.key === '项目不存在或无权访问'
  ) {
    return (
      <section className="cloud-page">
        <p role="status" className="break-words text-success">
          {t('项目已转移到「{team}」', { team: destination.label })}
        </p>
        <Link className="cloud-back" to={'/teams/' + destination.id}>
          <ArrowLeft size={14} />
          {t('返回团队')}
        </Link>
      </section>
    )
  }
  if (!details?.data) return <Feedback error={details?.error} />
  const project = details.data
  const path = documentPath(project.id)
  return (
    <section className="pb-12">
      <header className="flex items-end justify-between gap-3 border-b py-5 sm:py-6">
        <div className="flex min-w-0 flex-wrap items-center gap-3">
          {project.teamId && (
            <Link className="cloud-back basis-full" to={'/teams/' + project.teamId}>
              <ArrowLeft size={14} className="shrink-0" />
              {project.teamName}
            </Link>
          )}
          <Link to={documentPath(project.id, revision)} className="flex min-w-0 items-center gap-3">
            <ProjectMark id={project.id} />
            <h1 className="min-w-0 break-words text-xl font-semibold tracking-tight">
              {project.name}
            </h1>
          </Link>
          {revision && <Badge variant="secondary">{t('第 {revision} 版', { revision })}</Badge>}
        </div>
        <div className="flex min-h-10 shrink-0 items-center gap-2">
          {login && (
            <Button variant="ghost" onClick={() => setSigningIn(true)}>
              {t('登录')}
            </Button>
          )}
          {revision && (
            <Button asChild size="sm">
              <Link to={path}>{t('查看最新版')}</Link>
            </Button>
          )}
          <ProjectActions
            project={project}
            signedIn={!login}
            onVisibilityChange={() => setRefresh((v) => v + 1)}
            onMoved={(team) => {
              setMoved({ key, id: team.id, label: team.label })
              setRefresh((v) => v + 1)
            }}
          />
        </div>
      </header>
      {destination && destination.id === project.teamId && (
        <p role="status" className="mt-4 break-words text-success">
          {t('项目已转移到「{team}」', { team: destination.label })}
        </p>
      )}
      {project.revision > 0 ? (
        <Reader
          project={project}
          query={search.projectId === projectId && search.revision === revision ? search.query : ''}
          onSearch={(query) => setSearch({ projectId, revision, query })}
        />
      ) : (
        <FirstPublication project={project} />
      )}
    </section>
  )
}
