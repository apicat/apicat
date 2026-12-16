import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ArrowLeft, Crown, Mail, MailPlus, UserPlus } from 'lucide-react'
import { Code } from '@/components/docs'
import {
  Dialog,
  DialogTrigger,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from '@/components/ui/dialog'
import { api } from '@/lib/api'
import { asError, useI18n } from '@/lib/i18n'
import { Feedback, useResource } from './resources'

type Member = { id: string; email: string; owner: boolean; canPublish: boolean }
type Invitation = { id: string; email: string; expiresAt: string }
type Roster = { members: Member[]; invitations: Invitation[] }

export function Members() {
  const { projectId, team } = useParams()
  const base = team ? '/teams/' + team : '/projects/' + projectId
  return <MemberRoster key={base} base={base} team={Boolean(team)} />
}
function MemberRoster({ base, team }: { base: string; team: boolean }) {
  const { t, locale } = useI18n()
  const [refresh, setRefresh] = useState(0)
  const path = '/cloud' + base
  const roster = useResource<Roster>(path + '/members', refresh)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Error>()
  const [invitation, setInvitation] = useState<{ url: string; email: string }>()
  const [inviting, setInviting] = useState(false)
  const [removing, setRemoving] = useState('')
  async function change(action: () => Promise<void>) {
    setBusy(true)
    setError(undefined)
    try {
      await action()
      setRefresh((n) => n + 1)
      setRemoving('')
    } catch (e) {
      setError(asError(e))
    } finally {
      setBusy(false)
    }
  }
  function invite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const email = String(new FormData(form).get('email')).trim()
    void change(async () => {
      const result = await api<{ path: string }>(path + '/invitations', {
        method: 'POST',
        body: JSON.stringify({ email }),
      })
      setInvitation({ email, url: window.location.origin + result.path })
      form.reset()
    })
  }
  return (
    <section className="mx-auto max-w-4xl space-y-7 py-8 sm:py-12">
      <Link className="cloud-back" to={base}>
        <ArrowLeft size={15} />
        {t(team ? '返回团队' : '返回项目')}
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="cloud-title">{t(team ? '管理团队成员' : '管理成员')}</h1>
        <Dialog
          open={inviting}
          onOpenChange={(open) => {
            if (busy) return
            setError(undefined)
            setInvitation(undefined)
            setInviting(open)
          }}
        >
          <DialogTrigger asChild>
            <Button disabled={busy || !roster?.data}>
              <UserPlus />
              {t('邀请成员')}
            </Button>
          </DialogTrigger>
          <DialogContent className="sm:max-w-md" showCloseButton={!busy}>
            <DialogHeader>
              <DialogTitle>{t('邀请成员')}</DialogTitle>
              <DialogDescription>
                {t(
                  team
                    ? '团队邀请 7 天内有效。私有项目需单独邀请。'
                    : '接受邀请后默认为只读。邀请链接 7 天内有效。',
                )}
              </DialogDescription>
            </DialogHeader>
            {invitation ? (
              <div
                role="status"
                className="grid min-w-0 gap-3 [&_pre]:whitespace-pre-wrap [&_pre]:break-all"
              >
                <Code
                  label={t('将链接发给 {email}', { email: invitation.email })}
                  value={invitation.url}
                />
              </div>
            ) : (
              <form onSubmit={invite} className="grid gap-5">
                <label className="grid gap-2 font-medium">
                  {t('受邀邮箱')}
                  <Input
                    required
                    type="email"
                    name="email"
                    autoComplete="off"
                    placeholder="name@example.com"
                  />
                </label>
                {error && <Feedback error={error} />}
                <Button disabled={busy}>
                  <MailPlus />
                  {t('生成邀请链接')}
                </Button>
              </form>
            )}
          </DialogContent>
        </Dialog>
      </div>
      {error && !inviting && <Feedback error={error} />}
      {!roster?.data ? (
        <Feedback error={roster?.error} />
      ) : (
        <>
          <section>
            <h2 className="mb-3 font-semibold">{t(team ? '团队成员' : '项目成员')}</h2>
            <ul className="cloud-surface divide-y">
              {roster.data.members.map((m) => (
                <li
                  key={m.id}
                  className="flex flex-wrap items-center gap-x-3 gap-y-2 p-4 text-sm sm:px-5"
                >
                  <div className="flex min-w-0 basis-full items-center gap-3 sm:flex-1">
                    <span
                      className="grid size-8 shrink-0 place-items-center rounded-full bg-muted font-semibold text-secondary-text"
                      aria-hidden="true"
                    >
                      {Array.from(m.email)[0]?.toUpperCase()}
                    </span>
                    <span className="break-all">{m.email}</span>
                  </div>
                  {m.owner ? (
                    <span className="inline-flex items-center gap-1.5 rounded-md bg-selected px-2.5 py-1.5 text-xs text-brand-text">
                      <Crown size={14} />
                      {t(team ? '团队负责人' : '项目负责人')}
                    </span>
                  ) : team ? (
                    <span>{t('成员')}</span>
                  ) : (
                    <select
                      aria-label={t('设置 {email} 的权限', { email: m.email })}
                      className="rounded-md border bg-card px-2 py-1.5"
                      disabled={busy}
                      value={m.canPublish ? 'publish' : 'read'}
                      onChange={(e) => {
                        const canPublish = e.target.value === 'publish'
                        void change(async () => {
                          await api(path + '/members/' + m.id, {
                            method: 'PATCH',
                            body: JSON.stringify({ canPublish }),
                          })
                        })
                      }}
                    >
                      <option value="read">{t('只读')}</option>
                      <option value="publish">{t('可发布')}</option>
                    </select>
                  )}
                  {!m.owner &&
                    (removing === m.id ? (
                      <>
                        {team && (
                          <p className="basis-full break-words bg-muted p-3 text-secondary-text">
                            {t(
                              '移出 {email} 后，将收回该成员在本团队所有项目的权限，发给该成员的旧邀请也将失效。其负责的团队项目将由你接管。',
                              { email: m.email },
                            )}
                          </p>
                        )}
                        <Button
                          size="sm"
                          variant="destructive"
                          disabled={busy}
                          onClick={() =>
                            change(async () => {
                              await api(path + '/members/' + m.id, { method: 'DELETE' })
                              if (invitation?.email.toLowerCase() === m.email.toLowerCase()) {
                                setInvitation(undefined)
                              }
                            })
                          }
                        >
                          {t('确认移除')}
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={busy}
                          onClick={() => setRemoving('')}
                        >
                          {t('取消')}
                        </Button>
                      </>
                    ) : (
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-muted-foreground hover:bg-danger/5 hover:text-danger"
                        disabled={busy}
                        onClick={() => setRemoving(m.id)}
                      >
                        {t(team ? '移出团队' : '移除成员')}
                      </Button>
                    ))}
                </li>
              ))}
            </ul>
          </section>
          {roster.data.invitations.length > 0 && (
            <section>
              <h2 className="mb-3 font-semibold">{t('待接受的邀请')}</h2>
              <ul className="cloud-surface divide-y">
                {roster.data.invitations.map((i) => (
                  <li
                    key={i.id}
                    className="flex flex-wrap items-center gap-x-3 gap-y-2 p-4 text-sm sm:px-5"
                  >
                    <span className="flex min-w-0 basis-full items-center gap-3 break-all sm:flex-1">
                      <Mail className="shrink-0 text-muted-foreground" size={16} />
                      {i.email}
                    </span>
                    <span className="text-muted-foreground">
                      {t('{date} 到期', { date: new Date(i.expiresAt).toLocaleDateString(locale) })}
                    </span>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={busy}
                      onClick={() =>
                        change(async () => {
                          await api(path + '/invitations/' + i.id, { method: 'DELETE' })
                          setInvitation(undefined)
                        })
                      }
                    >
                      {t('撤销邀请')}
                    </Button>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </>
      )}
    </section>
  )
}
export function AcceptInvite({ token, email }: { token: string; email: string }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const preview = useResource<{ name: string; kind: 'project' | 'team' }>(
    '/cloud/invitations/preview',
    email,
    JSON.stringify({ invitation: token }),
  )
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Error>()
  async function accept() {
    setBusy(true)
    setError(undefined)
    try {
      const result = await api<{ projectId: string } | { teamId: string }>(
        '/cloud/invitations/accept',
        {
          method: 'POST',
          body: JSON.stringify({ invitation: token }),
        },
      )
      navigate('teamId' in result ? '/teams/' + result.teamId : '/projects/' + result.projectId, {
        replace: true,
      })
    } catch (e) {
      setError(asError(e))
      setBusy(false)
    }
  }
  return (
    <section className="cloud-surface mx-auto mt-16 max-w-md space-y-4 break-words p-8">
      <span className="grid size-12 place-items-center rounded-xl bg-selected text-brand-text">
        <MailPlus />
      </span>
      <h1 className="text-xl font-semibold">
        {t(preview?.data?.kind === 'team' ? '团队邀请' : preview?.data ? '项目邀请' : '邀请')}
      </h1>
      {!preview?.data ? (
        <Feedback error={preview?.error} />
      ) : token ? (
        <>
          <p className="text-sm">
            {t('以 {email} 的身份加入「{project}」', { email, project: preview.data.name })}
          </p>
          {preview.data.kind === 'team' && (
            <p className="text-sm text-muted-foreground">
              {t('加入团队后可创建项目。访问其他私有项目需单独邀请。')}
            </p>
          )}
          <Button className="w-full" onClick={accept} disabled={busy}>
            {t('接受邀请')}
          </Button>
        </>
      ) : (
        <p>{t('邀请无效、已过期或与当前邮箱不符')}</p>
      )}
      {error && <Feedback error={error} />}
    </section>
  )
}
