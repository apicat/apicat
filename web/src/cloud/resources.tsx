import { useEffect, useState } from 'react'
import { LoaderCircle } from 'lucide-react'
import { api } from '@/lib/api'
import { useI18n, asError } from '@/lib/i18n'
export function useResource<T>(path: string, refresh: number | string = 0, body?: string) {
  const [result, setResult] = useState<{
    path: string
    refresh: number | string
    body?: string
    data?: T
    error?: Error
  }>()
  useEffect(() => {
    const controller = new AbortController()
    api<T>(path, { signal: controller.signal, method: body ? 'POST' : 'GET', body }).then(
      (data) => {
        if (!controller.signal.aborted) setResult({ path, refresh, body, data })
      },
      (error) => {
        if (!controller.signal.aborted) setResult({ path, refresh, body, error: asError(error) })
      },
    )
    return () => controller.abort()
  }, [path, refresh, body])
  return result?.path === path && result.refresh === refresh && result.body === body
    ? result
    : undefined
}
export function useTeamOptions() {
  const result = useResource<{ id: string; name: string; owner: boolean }[]>('/cloud/teams')
  const counts = new Map<string, number>()
  for (const team of result?.data ?? []) {
    counts.set(team.name, (counts.get(team.name) ?? 0) + 1)
  }
  const teams = result?.data?.map((team) => ({
    ...team,
    label: counts.get(team.name) === 1 ? team.name : team.name + ' · ' + team.id.slice(0, 8),
  }))
  return { teams, error: result?.error }
}

export function Feedback({ error }: { error?: Error }) {
  const { t, errorText } = useI18n()
  return (
    <p
      role={error ? 'alert' : 'status'}
      className={
        error
          ? 'break-words rounded-md border border-destructive/20 bg-destructive/5 p-3 text-sm text-destructive'
          : 'flex items-center justify-center gap-2 py-10 text-sm text-muted-foreground'
      }
    >
      {error ? (
        errorText(error)
      ) : (
        <>
          <LoaderCircle size={16} className="animate-spin" />
          {t('正在加载…')}
        </>
      )}
    </p>
  )
}
