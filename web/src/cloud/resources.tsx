import { useEffect, useState } from 'react'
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
export function Feedback({ error }: { error?: Error }) {
  const { t, errorText } = useI18n()
  return (
    <p
      role={error ? 'alert' : 'status'}
      className={error ? 'text-sm text-destructive' : 'text-sm text-muted-foreground'}
    >
      {error ? errorText(error) : t('正在加载文档…')}
    </p>
  )
}
