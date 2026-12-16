import { useState, type ReactNode } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { ArrowLeft, ExternalLink, History, Link2, Terminal, Users } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Code } from '@/components/docs'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogTrigger,
} from '@/components/ui/dialog'
import { documentPath } from '@/lib/utils'
import { MessageError, useI18n } from '@/lib/i18n'
import { ProjectMark, type Project } from './Projects'
import { ProjectVisibility, VisibilityLabel } from './ProjectVisibility'
import { Reader } from './Reader'
import { Feedback, useResource } from './resources'

function Connection({ project, signedIn }: { project: Project; signedIn: boolean }) {
  const { t } = useI18n()
  const { operationId } = useParams()
  const base = window.location.origin + documentPath(project.id)
  const target = base + (operationId ? '/endpoints/' + encodeURIComponent(operationId) : '')
  const raw = window.location.origin + '/api/cloud/projects/' + project.id + '/raw/openapi'
  const publicSpec = project.visibility === 'public' && project.revision > 0
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button className="h-9">
          <Link2 />
          {t('连接与分享')}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-xl [&_pre]:whitespace-pre-wrap [&_pre]:break-all">
        <DialogHeader>
          <DialogTitle>{t('连接与分享')}</DialogTitle>
          <DialogDescription>
            {t(
              project.visibility === 'public'
                ? '任何持有链接的人都能查看最新版'
                : '仅授权用户可访问',
            )}
          </DialogDescription>
        </DialogHeader>
        <Code label={t(operationId ? '接口链接' : '项目链接')} value={target} />
        {project.canReadHistory && (
          <Code label={t('绑定本地项目')} value={'apicat-cli bind ' + base} />
        )}
        {signedIn && project.revision > 0 && (
          <Code label={t('给 Agent 的读取命令')} value={'apicat-cli read ' + target} />
        )}
        {publicSpec && (
          <div className="grid min-w-0 gap-2">
            <Code label={t('原始 OpenAPI 文档')} value={raw} />
            <a
              href={raw}
              className="inline-flex w-fit items-center gap-1 text-xs font-medium text-brand-text hover:underline"
              target="_blank"
              rel="noreferrer"
            >
              {t('打开源文件')}
              <ExternalLink size={13} />
            </a>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}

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
  const [signingIn, setSigningIn] = useState(false)
  const details = useResource<Project>('/cloud/projects/' + projectId, key + ':' + refresh)
  const [search, setSearch] = useState({ projectId, revision, query: '' })
  if (
    login &&
    (signingIn ||
      (details?.error instanceof MessageError && details.error.key === '请登录或检查邮箱和密码'))
  )
    return login
  if (!details?.data) return <Feedback error={details?.error} />
  const project = details.data
  const path = documentPath(project.id)
  return (
    <section className="pb-12">
      <header className="flex flex-wrap items-center justify-between gap-4 border-b py-5 sm:py-6">
        <div className="flex min-w-0 flex-wrap items-center gap-3">
          {project.teamId && (
            <Link className="cloud-back basis-full" to={'/teams/' + project.teamId}>
              <ArrowLeft size={14} />
              {project.teamName}
            </Link>
          )}
          <Link to={documentPath(project.id, revision)} className="flex min-w-0 items-center gap-3">
            <ProjectMark id={project.id} />
            <h1 className="min-w-0 break-words text-xl font-semibold tracking-tight">
              {project.name}
            </h1>
          </Link>
          {project.canManage && !revision ? (
            <ProjectVisibility
              id={project.id}
              visibility={project.visibility}
              onChange={() => setRefresh((v) => v + 1)}
            />
          ) : (
            <VisibilityLabel visibility={project.visibility} />
          )}
          {revision && <Badge variant="secondary">{t('第 {revision} 版', { revision })}</Badge>}
        </div>
        <div className="flex flex-wrap items-center gap-2 self-end sm:min-h-10">
          {project.canReadHistory && (
            <Button asChild variant="ghost" size="sm">
              <Link to={path + '/history'}>
                <History />
                {t('版本历史')}
              </Link>
            </Button>
          )}
          {project.canManage && !revision && (
            <Button asChild variant="ghost" size="sm">
              <Link to={path + '/members'}>
                <Users />
                {t('管理成员')}
              </Link>
            </Button>
          )}
          {login && (
            <Button variant="ghost" onClick={() => setSigningIn(true)}>
              {t('登录')}
            </Button>
          )}
          {revision ? (
            <Button asChild>
              <Link to={path}>{t('查看最新版')}</Link>
            </Button>
          ) : (
            <Connection project={project} signedIn={!login} />
          )}
        </div>
      </header>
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
