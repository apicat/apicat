import { useState, type FormEvent, type ReactNode } from 'react'
import {
  BrowserRouter,
  Link,
  Navigate,
  Route,
  Routes,
  useNavigate,
  useLocation,
  useParams,
  useSearchParams,
} from 'react-router-dom'
import { BookOpen, ChevronRight, Globe, History, LockKeyhole, Plus, Search } from 'lucide-react'
import { Feedback, useResource } from './resources'
import { RevisionHistory } from './RevisionHistory'
import { ProjectVisibility, type Visibility } from './ProjectVisibility'
import { documentPath } from '@/lib/utils'
import { Members, AcceptInvite } from './Members'
import { Brand } from '@/components/brand'
import { LanguageSwitcher } from '@/components/language-switcher'
import { CopyableCode } from '@/components/copyable-code'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { AvailableSchemas, EndpointDoc, Markdown, Method, SchemaTree } from '@/components/docs'
import { api } from '@/lib/api'
import { asError, MessageError, useI18n } from '@/lib/i18n'
import type { APIDoc, Endpoint } from '@/lib/types'

type Session = { account: { email: string } | null; registration: boolean }
type Project = {
  id: string
  name: string
  revision: number
  visibility: Visibility
  canReadHistory: boolean
  canManage: boolean
  canPublish: boolean
  publishedAt?: string
}
const send = (data: unknown): RequestInit => ({ method: 'POST', body: JSON.stringify(data) })

function Login({ registration, invitation }: { registration: boolean; invitation?: string }) {
  const { t } = useI18n()
  const [signup, setSignup] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Error>()
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = Object.fromEntries(new FormData(event.currentTarget))
    setBusy(true)
    setError(undefined)
    try {
      if (signup) await api('/cloud/register', send({ ...values, invitation }))
      await api('/cloud/login', send(values))
      window.location.reload()
    } catch (e) {
      setError(asError(e))
      setBusy(false)
    }
  }
  return (
    <section className="mx-auto mt-14 max-w-sm rounded-xl border bg-card p-7 shadow-panel">
      <h1 className="mb-6 text-2xl font-semibold">{t(signup ? '创建账号' : '登录工作区')}</h1>
      <form className="space-y-4" onSubmit={submit}>
        <label className="grid gap-1.5 text-sm">
          {t('邮箱')}
          <Input type="email" name="email" required autoComplete="username" />
        </label>
        <label className="grid gap-1.5 text-sm">
          {t('密码')}
          <Input
            type="password"
            name="password"
            required
            minLength={signup ? 10 : undefined}
            autoComplete={signup ? 'new-password' : 'current-password'}
          />
        </label>
        {signup && (
          <p className="text-xs text-muted-foreground">{t('密码至少 10 个字符，最多 72 字节。')}</p>
        )}
        {error && <Feedback error={error} />}
        <Button className="w-full" disabled={busy}>
          {t(signup ? '注册并登录' : '登录')}
        </Button>
      </form>
      {(registration || invitation) && (
        <Button
          variant="link"
          className="mt-3 px-0"
          onClick={() => {
            setSignup(!signup)
            setError(undefined)
          }}
        >
          {t(signup ? '已有账号，去登录' : '创建账号')}
        </Button>
      )}
    </section>
  )
}
function Projects() {
  const { t } = useI18n()
  const list = useResource<Project[]>('/cloud/projects')
  const navigate = useNavigate()
  const [error, setError] = useState<Error>()
  const [busy, setBusy] = useState(false)
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError(undefined)
    setBusy(true)
    try {
      const project = await api<Project>(
        '/cloud/projects',
        send(Object.fromEntries(new FormData(event.currentTarget))),
      )
      navigate('/projects/' + project.id)
    } catch (e) {
      setError(asError(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="mx-auto max-w-4xl space-y-6">
      <h1 className="text-3xl font-semibold">{t('我的项目')}</h1>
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
          {t('创建项目')}
        </Button>
        {error && <Feedback error={error} />}
      </form>
      {!list?.data ? (
        <Feedback error={list?.error} />
      ) : list.data.length === 0 ? (
        <p className="text-muted-foreground">{t('尚无项目')}</p>
      ) : (
        <ul className="divide-y rounded-xl border bg-card">
          {list.data.map((p) => (
            <li key={p.id}>
              <Link className="flex items-center gap-3 p-4 hover:bg-hover" to={'/projects/' + p.id}>
                {p.visibility === 'public' ? (
                  <Globe size={16} aria-label={t('公开项目')} />
                ) : (
                  <LockKeyhole size={16} aria-label={t('私有项目')} />
                )}
                <span className="flex-1 font-medium">{p.name}</span>
                <span className="text-sm text-muted-foreground">
                  {p.revision ? t('第 {revision} 版', { revision: p.revision }) : t('尚未发布')}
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
function Reader({ project }: { project: Project }) {
  const { t, locale } = useI18n()
  const { operationId, revision } = useParams()
  const base = documentPath(project.id, revision)
  const [query, setQuery] = useState('')
  const [params] = useSearchParams()
  const response = useResource<{ document: APIDoc; project: Project }>(
    '/cloud/projects/' +
      project.id +
      '/document' +
      (revision ? '?revision=' + encodeURIComponent(revision) : ''),
  )
  if (!response?.data) return <Feedback error={response?.error} />
  const { document: doc, project: published } = response.data
  const endpoints = new Map<string, Endpoint>()
  for (const group of doc.TagGroups ?? [])
    for (const ep of group.Endpoints ?? []) endpoints.set(ep.RouteID, ep)
  const selected = operationId ? endpoints.get(operationId) : undefined
  const schemaName = params.get('name')
  const schemas = doc.ComponentGroups?.find((g) => g.Kind === 'schemas')?.Definitions ?? []
  const schema = schemas.find((d) => d.Name === schemaName)
  return (
    <div className="grid gap-6 md:grid-cols-[minmax(14rem,19rem)_1fr]">
      <aside className="min-w-0 space-y-3 rounded-xl border bg-card p-4 self-start">
        <div className="flex items-center gap-2">
          <Search size={16} />
          <Input
            aria-label={t('搜索接口和组件')}
            placeholder={t('搜索接口和组件')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <nav className="max-h-[60vh] space-y-1 overflow-auto">
          {Array.from(endpoints.values())
            .filter((ep) =>
              [ep.Method, ep.Path, ep.Summary, ep.OperationID]
                .join(' ')
                .toLowerCase()
                .includes(query.toLowerCase()),
            )
            .map((ep) => (
              <Link
                key={ep.RouteID}
                to={base + '/endpoints/' + ep.RouteID}
                aria-current={selected === ep ? 'page' : undefined}
                className="flex items-start gap-2 rounded-md p-2 text-sm hover:bg-hover aria-[current=page]:bg-hover"
              >
                <Method method={ep.Method} />
                <span className="min-w-0 break-all">{ep.Summary || ep.Path}</span>
              </Link>
            ))}
        </nav>
        {schemas.length > 0 && (
          <details open={query || schemaName ? true : undefined} className="border-t pt-3 text-sm">
            <summary className="cursor-pointer font-medium">{t('公共组件')}</summary>
            <ul className="mt-2 max-h-56 overflow-auto">
              {schemas
                .filter((s) => s.Name.toLowerCase().includes(query.toLowerCase()))
                .map((s) => (
                  <li key={s.Name}>
                    <Link
                      className="block break-all rounded-md p-2 hover:bg-hover aria-[current=page]:bg-hover"
                      aria-current={!operationId && schemaName === s.Name ? 'page' : undefined}
                      to={base + '/components?type=schemas&name=' + encodeURIComponent(s.Name)}
                    >
                      {s.Name}
                    </Link>
                  </li>
                ))}
            </ul>
          </details>
        )}
      </aside>
      <AvailableSchemas.Provider value={new Set(schemas.map((s) => s.Name))}>
        <article className="min-w-0 space-y-5">
          {schemaName && !operationId ? (
            <>
              <h2 className="text-xl font-semibold">{schemaName}</h2>
              {schema ? <SchemaTree schema={schema.Schema} /> : t('公共组件不存在')}
            </>
          ) : operationId ? (
            selected ? (
              <>
                <h2 className="text-xl font-semibold">
                  {selected.Summary || selected.OperationID}
                </h2>
                <div className="flex items-center gap-2">
                  <Method method={selected.Method} />
                  <code className="break-all">{selected.Path}</code>
                </div>
                <EndpointDoc endpoint={selected} />
              </>
            ) : (
              <p>{t('接口不存在')}</p>
            )
          ) : (
            <>
              <div className="flex flex-wrap items-center gap-2">
                <BookOpen size={20} />
                <h2 className="text-xl font-semibold">{doc.Title}</h2>
                {!revision && (
                  <Badge variant="outline">
                    {t('第 {revision} 版', { revision: published.revision })}
                  </Badge>
                )}
              </div>
              {published.publishedAt && (
                <time className="text-sm text-muted-foreground">
                  {new Date(published.publishedAt).toLocaleString(locale)}
                </time>
              )}
              <Markdown>{doc.Description}</Markdown>
              {!endpoints.size && <p>{t('文档中没有接口')}</p>}
            </>
          )}
        </article>
      </AvailableSchemas.Provider>
    </div>
  )
}
function ProjectPage({ login }: { login?: ReactNode }) {
  const { projectId, operationId, revision } = useParams()
  const { t } = useI18n()
  const { key } = useLocation()
  const [refresh, setRefresh] = useState(0)
  const [signingIn, setSigningIn] = useState(false)
  const details = useResource<Project>('/cloud/projects/' + projectId, key + ':' + refresh)
  if (
    login &&
    (signingIn ||
      (details?.error instanceof MessageError && details.error.key === '请登录或检查邮箱和密码'))
  )
    return login
  if (!details?.data) return <Feedback error={details?.error} />
  const project = details.data
  const isPublic = project.visibility === 'public'
  const rawURL = window.location.origin + '/api/cloud/projects/' + project.id + '/raw/openapi'
  return (
    <section className="space-y-6">
      <div className="flex flex-wrap items-center gap-3">
        <Link to={documentPath(project.id, revision)}>
          <h1 className="text-2xl font-semibold">{project.name}</h1>
        </Link>
        <Badge variant="outline">
          {isPublic ? <Globe size={12} /> : <LockKeyhole size={12} />}
          {t(isPublic ? '公开项目' : '私有项目')}
        </Badge>
        {revision && <Badge variant="secondary">{t('第 {revision} 版', { revision })}</Badge>}
        {project.canReadHistory && (
          <Link
            className="ml-auto inline-flex items-center gap-1.5 text-sm underline"
            to={'/projects/' + project.id + '/history'}
          >
            <History size={15} />
            {t('版本历史')}
          </Link>
        )}
        {revision && (
          <Link className="text-sm underline" to={'/projects/' + project.id}>
            {t('查看最新版')}
          </Link>
        )}
        {login && (
          <Button className="ml-auto" variant="ghost" onClick={() => setSigningIn(true)}>
            {t('登录')}
          </Button>
        )}
        {project.canManage && !revision && (
          <ProjectVisibility
            id={project.id}
            visibility={project.visibility}
            onChange={() => setRefresh((v) => v + 1)}
          />
        )}
        {project.canManage && !revision && (
          <Link className="text-sm underline" to={'/projects/' + project.id + '/members'}>
            {t('管理成员')}
          </Link>
        )}
      </div>
      {project.canReadHistory && !operationId && !revision && (
        <div className="space-y-1 rounded-lg border bg-card p-4 text-sm">
          <p className="font-medium">{t('绑定本地项目')}</p>
          <CopyableCode
            value={'apicat-cli bind ' + window.location.origin + '/projects/' + project.id}
          />
        </div>
      )}
      {isPublic && project.revision > 0 && !revision && (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <a className="underline" href={rawURL}>
            {t('原始 OpenAPI 文档')}
          </a>
          <CopyableCode value={rawURL} />
        </div>
      )}
      {!login && project.revision > 0 && !revision && (
        <div className="space-y-1 text-sm">
          <span className="mr-2 text-muted-foreground">{t('给 Agent 的读取命令')}</span>
          <CopyableCode
            value={
              'apicat-cli read ' +
              window.location.origin +
              '/projects/' +
              project.id +
              (operationId ? '/endpoints/' + operationId : '')
            }
          />
        </div>
      )}
      {project.revision ? (
        <Reader project={project} />
      ) : (
        <p className="text-muted-foreground">{t('项目尚未发布文档')}</p>
      )}
    </section>
  )
}
function Workspace() {
  const { t } = useI18n()
  const location = useLocation()
  const invitation = location.pathname === '/invite' ? location.hash.slice(1) : undefined
  const session = useResource<Session>('/cloud/session')
  const [error, setError] = useState<Error>()
  const login =
    session?.data && !session.data.account ? (
      <Login registration={session.data.registration} invitation={invitation} />
    ) : undefined
  async function logout() {
    try {
      await api('/cloud/logout', send({}))
      if (invitation) window.location.reload()
      else window.location.assign('/')
    } catch (e) {
      setError(asError(e))
    }
  }
  return (
    <>
      <header className="border-b bg-card">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-3 px-5 py-3">
          <Link to="/" aria-label={t('apicat 首页')}>
            <Brand />
          </Link>
          <div className="ml-auto flex flex-wrap items-center gap-3">
            <LanguageSwitcher />
            {session?.data?.account && (
              <Button variant="ghost" onClick={logout}>
                {t('退出登录')}
              </Button>
            )}
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-6xl p-5 sm:p-8">
        {error && <Feedback error={error} />}
        {!session?.data ? (
          <Feedback error={session?.error} />
        ) : (
          <Routes>
            <Route path="/projects/:projectId" element={<ProjectPage login={login} />} />
            <Route
              path="/projects/:projectId/endpoints/:operationId"
              element={<ProjectPage login={login} />}
            />
            <Route path="/projects/:projectId/components" element={<ProjectPage login={login} />} />
            {session.data.account ? (
              <>
                <Route path="/" element={<Projects />} />
                <Route
                  path="/invite"
                  element={
                    <AcceptInvite token={invitation ?? ''} email={session.data.account.email} />
                  }
                />
                <Route path="/projects/:projectId/members" element={<Members />} />
                <Route path="/login" element={<Navigate to="/" replace />} />
                <Route path="/projects/:projectId/history" element={<RevisionHistory />} />
                <Route path="/projects/:projectId/revisions/:revision" element={<ProjectPage />} />
                <Route
                  path="/projects/:projectId/revisions/:revision/endpoints/:operationId"
                  element={<ProjectPage />}
                />
                <Route
                  path="/projects/:projectId/revisions/:revision/components"
                  element={<ProjectPage />}
                />
              </>
            ) : (
              <Route path="*" element={login} />
            )}
          </Routes>
        )}
      </main>
    </>
  )
}
export default function CloudApp() {
  return (
    <BrowserRouter>
      <Workspace />
    </BrowserRouter>
  )
}
