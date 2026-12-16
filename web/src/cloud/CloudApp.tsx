import { useState, useEffect, type FormEvent } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { ArrowRight, Eye, EyeOff } from 'lucide-react'
import { Feedback, useResource } from './resources'
import { Projects } from './Projects'
import { ProjectPage } from './ProjectPage'
import { Teams, TeamPage } from './Teams'
import { RevisionHistory } from './RevisionHistory'
import { Members, AcceptInvite } from './Members'
import { Navigation } from './Navigation'
import { WorkspaceArt } from './WorkspaceArt'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { asError, useI18n } from '@/lib/i18n'

type Session = { account: { email: string } | null; registration: boolean }
const send = (data: unknown): RequestInit => ({ method: 'POST', body: JSON.stringify(data) })

function Login({ registration, invitation }: { registration: boolean; invitation?: string }) {
  const { t } = useI18n()
  const [showPassword, setShowPassword] = useState(false)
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
    <section className="cloud-auth grid items-center lg:grid-cols-2">
      <div className="mx-auto w-full max-w-[372px] py-10 sm:pb-24">
        <h1 className="cloud-title">{t(signup ? '创建账号' : '登录工作区')}</h1>
        <p className="mt-2.5 text-muted-foreground">
          {t(invitation ? '请使用受邀邮箱继续。' : '在一个地方管理和分享 API 文档。')}
        </p>
        <form className="mt-8 space-y-5" onSubmit={submit}>
          <label className="grid gap-2 font-medium">
            {t('邮箱')}
            <Input
              className="h-11 border-border-strong font-normal"
              type="email"
              name="email"
              required
              autoComplete="username"
              placeholder="you@example.com"
            />
          </label>
          <div className="grid gap-2">
            <label className="font-medium" htmlFor="auth-password">
              {t('密码')}
            </label>
            <div className="relative">
              <Input
                id="auth-password"
                className="h-11 border-border-strong pr-12"
                type={showPassword ? 'text' : 'password'}
                name="password"
                required
                minLength={signup ? 10 : undefined}
                autoComplete={signup ? 'new-password' : 'current-password'}
              />
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                className="absolute top-1.5 right-2 text-muted-foreground"
                onClick={() => setShowPassword(!showPassword)}
                aria-label={t(showPassword ? '隐藏密码' : '显示密码')}
              >
                {showPassword ? <EyeOff /> : <Eye />}
              </Button>
            </div>
            {signup && (
              <p className="text-xs text-muted-foreground">
                {t('密码至少 10 个字符，最多 72 字节。')}
              </p>
            )}
          </div>
          {error && <Feedback error={error} />}
          <Button className="mt-1 h-11 w-full" disabled={busy}>
            {t(signup ? '注册并登录' : '登录')}
            <ArrowRight />
          </Button>
        </form>
        {(registration || invitation) && (
          <div className="mt-6 text-center text-muted-foreground">
            {t(signup ? '已有账号？' : '还没有账号？')}
            <Button
              variant="link"
              className="h-auto px-1 py-0 font-semibold"
              onClick={() => {
                setSignup(!signup)
                setError(undefined)
                setShowPassword(false)
              }}
            >
              {t(signup ? '登录' : '创建账号')}
            </Button>
          </div>
        )}
      </div>
      <div className="cloud-illustration hidden place-items-center lg:grid">
        <WorkspaceArt />
      </div>
    </section>
  )
}
function Workspace() {
  const { t } = useI18n()
  const location = useLocation()
  useEffect(() => {
    window.scrollTo(0, 0)
  }, [location.pathname, location.search])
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
      <Navigation email={session?.data?.account?.email} logout={logout} />
      <main className="cloud-width">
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
                <Route path="/teams" element={<Teams />} />
                <Route path="/teams/:team" element={<TeamPage />} />
                <Route path="/teams/:team/members" element={<Members />} />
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
