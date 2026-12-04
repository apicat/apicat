import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { CopyableCode } from '@/components/copyable-code'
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
    <section className="mx-auto max-w-3xl space-y-6">
      <Link className="text-sm text-muted-foreground underline" to={base}>
        {t(team ? '返回团队' : '返回项目')}
      </Link>
      <h1 className="text-2xl font-semibold">{t(team ? '管理团队成员' : '管理成员')}</h1>
      {error && <Feedback error={error} />}
      {!roster?.data ? (
        <Feedback error={roster?.error} />
      ) : (
        <>
          <form onSubmit={invite} className="space-y-4 rounded-xl border bg-card p-5">
            <div className="flex flex-wrap items-end gap-3">
              <label className="grid flex-1 gap-2 text-sm">
                {t('受邀邮箱')}
                <Input required type="email" name="email" autoComplete="off" />
              </label>
              <Button disabled={busy}>{t('生成邀请链接')}</Button>
            </div>
            <p className="text-xs text-muted-foreground">
              {t(
                team
                  ? '团队邀请 7 天内有效。私有项目需单独邀请。'
                  : '接受邀请后默认为只读。邀请链接 7 天内有效。',
              )}
            </p>
            {invitation && (
              <div role="status" className="space-y-1 text-sm">
                <p>{t('将链接发给 {email}', { email: invitation.email })}</p>
                <CopyableCode value={invitation.url} />
              </div>
            )}
          </form>
          <section>
            <h2 className="mb-3 font-semibold">{t(team ? '团队成员' : '项目成员')}</h2>
            <ul className="divide-y rounded-xl border bg-card">
              {roster.data.members.map((m) => (
                <li key={m.id} className="flex flex-wrap items-center gap-3 p-3 text-sm">
                  <span className="min-w-0 flex-1 break-all">{m.email}</span>
                  {m.owner ? (
                    <span>{t(team ? '团队负责人' : '项目负责人')}</span>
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
                          <p className="basis-full text-muted-foreground">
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
              <ul className="divide-y rounded-xl border bg-card">
                {roster.data.invitations.map((i) => (
                  <li key={i.id} className="flex flex-wrap items-center gap-3 p-3 text-sm">
                    <span className="min-w-0 flex-1 break-all">{i.email}</span>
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
    <section className="mx-auto mt-12 max-w-md space-y-4 rounded-xl border bg-card p-6">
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
          <Button onClick={accept} disabled={busy}>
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
