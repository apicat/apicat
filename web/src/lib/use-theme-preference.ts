import { useEffect, useState } from 'react'

export function useThemePreference() {
  const [theme, setTheme] = useState(() => {
    try {
      return localStorage.getItem('apicat-theme') || 'system'
    } catch {
      return 'system'
    }
  })
  useEffect(() => {
    const system = matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      document.documentElement.classList.toggle(
        'dark',
        theme === 'dark' || (theme === 'system' && system.matches),
      )
      const active = document.documentElement.classList.contains('dark') ? 'dark' : 'light'
      document.querySelectorAll<HTMLLinkElement>('[data-icon-theme]').forEach((icon) => {
        icon.media = icon.dataset.iconTheme === active ? 'all' : 'not all'
      })
    }
    apply()
    system.addEventListener('change', apply)
    try {
      localStorage.setItem('apicat-theme', theme)
    } catch {
      /* unavailable storage */
    }
    return () => system.removeEventListener('change', apply)
  }, [theme])
  return { theme, setTheme }
}
